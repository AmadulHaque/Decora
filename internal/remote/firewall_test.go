package remote

import (
	"strings"
	"testing"
)

func sampleFirewallStatus() string {
	lines := []string{
		"UFW\tinstalled",
		"UFW\tStatus: active",
		"UFW\tLogging: on (low)",
		"UFW\tDefault: deny (incoming), allow (outgoing), disabled (routed)",
		"UFW\t",
		"UFW\t     To                         Action      From",
		"UFW\t     --                         ------      ----",
		"UFW\t[ 1] 22/tcp                     ALLOW IN    Anywhere",
		"UFW\t[ 2] 80/tcp                     ALLOW IN    Anywhere                   (Nginx)",
		"UFW\t[ 3] 443/tcp                    ALLOW IN    Anywhere",
		"UFW\t[ 4] 5432/tcp                   ALLOW OUT   Anywhere                   (out)",
		"UFW\t[ 5] 22/tcp (v6)                ALLOW IN    Anywhere (v6)",
		"UFW\t[ 6] 443/tcp (v6)               ALLOW IN    Anywhere (v6)",
		"UFW\t[ 7] 5432/tcp (v6)              ALLOW OUT   Anywhere (v6)              (out)",
		"IPT\tinstalled",
		"IPT\t-P INPUT DROP",
		"IPT\t-P FORWARD DROP",
		"IPT\t-P OUTPUT ACCEPT",
		"IPT\t-N DOCKER",
		"IPT\t-A INPUT -s 10.0.0.0/8 -p tcp -m tcp --dport 22 -j ACCEPT",
		"IPT\t-A INPUT -m comment --comment \"web traffic\" -p tcp --dport 443 -j ACCEPT",
		"IPT\t-A OUTPUT -p tcp -m tcp --dport 5432 -j DROP",
	}
	return strings.Join(lines, "\n") + "\n"
}

func TestParseFirewallStatus(t *testing.T) {
	status := parseFirewallStatus(sampleFirewallStatus())

	if status.Backend != "ufw" {
		t.Fatalf("backend = %q", status.Backend)
	}
	if !status.UFW.Installed || !status.UFW.Active {
		t.Fatalf("ufw state = %+v", status.UFW)
	}
	if status.UFW.DefaultIncoming != "deny" || status.UFW.DefaultOutgoing != "allow" || status.UFW.DefaultRouted != "disabled" {
		t.Fatalf("ufw defaults = %+v", status.UFW)
	}
	if status.UFW.Logging != "on (low)" {
		t.Fatalf("ufw logging = %q", status.UFW.Logging)
	}
	if len(status.UFW.Rules) != 7 {
		t.Fatalf("ufw rules = %d", len(status.UFW.Rules))
	}
	second := status.UFW.Rules[1]
	if second.Index != 2 || second.To != "80/tcp" || second.Action != "ALLOW IN" || second.Comment != "(Nginx)" {
		t.Fatalf("unexpected second rule: %+v", second)
	}
	out := status.UFW.Rules[3]
	if out.Index != 4 || out.Direction != "out" || out.Comment != "" || out.To != "5432/tcp" {
		t.Fatalf("unexpected outgoing rule: %+v", out)
	}
	v6 := status.UFW.Rules[4]
	if !v6.V6 || v6.To != "22/tcp (v6)" {
		t.Fatalf("unexpected ipv6 rule: %+v", v6)
	}

	if !status.Iptables.Installed || !status.Iptables.Active {
		t.Fatalf("iptables state = %+v", status.Iptables)
	}
	if status.Iptables.DefaultIncoming != "drop" || status.Iptables.DefaultOutgoing != "accept" {
		t.Fatalf("iptables defaults = %+v", status.Iptables)
	}
	if len(status.Iptables.Rules) != 3 {
		t.Fatalf("iptables rules = %d", len(status.Iptables.Rules))
	}
	rule := status.Iptables.Rules[0]
	if rule.To != "22/tcp" || rule.From != "10.0.0.0/8" || rule.Action != "ALLOW IN" {
		t.Fatalf("unexpected iptables rule: %+v", rule)
	}
	if status.Iptables.Rules[1].Comment != "web traffic" {
		t.Fatalf("iptables comment = %q", status.Iptables.Rules[1].Comment)
	}
	if status.Iptables.Rules[2].Action != "DENY OUT" {
		t.Fatalf("iptables drop = %+v", status.Iptables.Rules[2])
	}
}

func TestFirewallAddScript(t *testing.T) {
	script, message, err := buildFirewallActionScript(FirewallActionInput{
		Action:    "add",
		Rule:      "allow",
		Direction: "in",
		Port:      "8000:8100",
		Protocol:  "tcp",
		From:      "203.0.113.0/24",
		Comment:   "app range",
	})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if message != "Rule added" {
		t.Fatalf("message = %q", message)
	}
	want := "$SUDO ufw allow in from 203.0.113.0/24 to any port 8000:8100 proto tcp comment 'app range'"
	if !strings.Contains(script, want) {
		t.Fatalf("script missing %q:\n%s", want, script)
	}
}

func TestFirewallAddSimpleRule(t *testing.T) {
	script, _, err := buildFirewallActionScript(FirewallActionInput{
		Action:   "add",
		Rule:     "allow",
		Port:     "22",
		Protocol: "tcp",
	})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if !strings.Contains(script, "$SUDO ufw allow in 22/tcp") {
		t.Fatalf("script = %s", script)
	}
}

func TestFirewallAddValidation(t *testing.T) {
	cases := []FirewallActionInput{
		{Action: "add", Rule: "allow", Port: "not-a-port"},
		{Action: "add", Rule: "allow", Port: "8000:8100"},
		{Action: "add", Rule: "allow", From: "1.2.3.4;rm -rf /"},
		{Action: "add", Rule: "allow", Protocol: "icmp"},
		{Action: "add", Rule: "bogus"},
		{Action: "add", Rule: "allow", Comment: "line one\nline two"},
	}
	for _, in := range cases {
		if _, _, err := buildFirewallActionScript(in); err == nil {
			t.Fatalf("expected error for %+v", in)
		}
	}
}

func TestFirewallDefaultsAndDelete(t *testing.T) {
	script, _, err := buildFirewallActionScript(FirewallActionInput{
		Action:   "defaults",
		Incoming: "deny",
		Outgoing: "allow",
		Routed:   "reject",
	})
	if err != nil {
		t.Fatalf("defaults: %v", err)
	}
	for _, want := range []string{
		"$SUDO ufw default deny incoming",
		"$SUDO ufw default allow outgoing",
		"$SUDO ufw default reject routed",
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("defaults script missing %q:\n%s", want, script)
		}
	}
	if _, _, err := buildFirewallActionScript(FirewallActionInput{Action: "defaults", Incoming: "maybe"}); err == nil {
		t.Fatal("expected invalid policy error")
	}

	script, _, err = buildFirewallActionScript(FirewallActionInput{Action: "delete", Index: 3})
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	if !strings.Contains(script, "$SUDO ufw --force delete 3") {
		t.Fatalf("delete script = %s", script)
	}
	if _, _, err := buildFirewallActionScript(FirewallActionInput{Action: "delete"}); err == nil {
		t.Fatal("expected missing index error")
	}
}
