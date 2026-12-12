package remote

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const sampleQuickFacts = `uname=Linux
systemd=1
pm=apt
hostname=my-server
timezone=Etc/UTC
ntp=yes
swappiness=60
open_files=1024
file_watches=61287
ping_ignore=0
congestion=cubic
qdisc=fq_codel
swap_bytes=2147483648
swapfile_bytes=2147483648
auto_updates=1
oomd=1
oomd_enabled=0
journal_bytes=167772160
journal_cfg=
disk_total=107374182400
disk_free=95126814720
updates_count=18
updates_security=5
pkg=linux-image-generic	6.8.0-45.46	6.8.0-49.53	1
pkg=curl	8.5.0-2ubuntu10.4	8.5.0-2ubuntu10.5	0
failed_count=2
svc=nginx
svc=postgresql
svc=nginx
firewall_backend=ufw
firewall_state=active
port 22
permitrootlogin prohibit-password
passwordauthentication yes
fail2ban_installed=1
fail2ban_running=1
jail=sshd;0;12
fail2ban_banned=0
malware_installed=1
malware_last=2026-12-11T10:00:00Z
cache_bytes=293601280
unused_pkgs=0
rotated_bytes=13421772
temp_bytes=0
crash_bytes=0
`

func TestParseQuickFacts(t *testing.T) {
	facts, updates, services, jails := parseQuickFacts(sampleQuickFacts)

	if facts["hostname"] != "my-server" || facts["pm"] != "apt" || facts["systemd"] != "1" {
		t.Fatalf("facts = %+v", facts)
	}
	if facts["ssh_port"] != "22" || facts["permit_root_login"] != "prohibit-password" {
		t.Errorf("ssh facts = %+v", facts)
	}
	if facts["password_auth"] != "yes" || facts["firewall_backend"] != "ufw" {
		t.Errorf("ssh/firewall facts = %+v", facts)
	}
	if len(updates) != 2 {
		t.Fatalf("updates = %+v", updates)
	}
	if updates[0].Name != "linux-image-generic" || !updates[0].Security || updates[0].Current != "6.8.0-45.46" {
		t.Errorf("first update = %+v", updates[0])
	}
	if updates[1].Security {
		t.Errorf("curl should not be flagged as security: %+v", updates[1])
	}
	if len(services) != 2 || services[0] != "nginx" || services[1] != "postgresql" {
		t.Errorf("services = %v (duplicates should be removed)", services)
	}
	if len(jails) != 1 || jails[0].Name != "sshd" || jails[0].Banned != 0 || jails[0].Total != 12 {
		t.Errorf("jails = %+v", jails)
	}
}

func TestBuildQuickActions(t *testing.T) {
	facts, updates, services, jails := parseQuickFacts(sampleQuickFacts)
	status := QuickActionsStatus{Actions: map[string]QuickActionInfo{}}
	status.Details.Updates = updates
	status.Details.FailedServices = services
	status.Details.Fail2banJails = jails
	buildQuickActions(&status, facts)

	if got := status.Actions["updates"]; got.Value != "18 pending" || got.Detail != "5 security updates" || got.Tone != "warn" {
		t.Errorf("updates = %+v", got)
	}
	if got := status.Actions["auto_updates"]; got.Value != "On" || !got.Enabled {
		t.Errorf("auto_updates = %+v", got)
	}
	if got := status.Actions["services"]; got.Value != "2 need restart" {
		t.Errorf("services = %+v", got)
	}
	if got := status.Actions["firewall"]; got.Value != "On (UFW)" || !got.Enabled {
		t.Errorf("firewall = %+v", got)
	}
	if got := status.Actions["ssh_login"]; got.Value != "Root login allowed" || got.Detail != "Password logins allowed" || got.Tone != "warn" {
		t.Errorf("ssh_login = %+v", got)
	}
	if got := status.Actions["ssh_port"]; got.Value != "22" {
		t.Errorf("ssh_port = %+v", got)
	}
	if got := status.Actions["fail2ban"]; got.Value != "Active" || got.Detail != "0 IPs banned" {
		t.Errorf("fail2ban = %+v", got)
	}
	if got := status.Actions["swap"]; !strings.Contains(got.Value, "2.0 GB") || got.Detail != "Swappiness 60" {
		t.Errorf("swap = %+v", got)
	}
	if got := status.Actions["open_files"]; got.Value != "1,024 per process" {
		t.Errorf("open_files = %+v", got)
	}
	if got := status.Actions["file_watch"]; got.Value != "61,287" {
		t.Errorf("file_watch = %+v", got)
	}
	if got := status.Actions["log_size"]; got.Value != "Default" || !strings.Contains(got.Detail, "160.0 MB") {
		t.Errorf("log_size = %+v", got)
	}
	if len(status.Details.Cleanup) != 6 || status.Details.Cleanup[0].Human != "280.0 MB" {
		t.Errorf("cleanup = %+v", status.Details.Cleanup)
	}
	if status.Details.RootFree != "88.6 GB" {
		t.Errorf("root free = %q", status.Details.RootFree)
	}
	if status.Details.SwapSizeMB != 2048 || status.Details.Swappiness != 60 {
		t.Errorf("swap details = %+v", status.Details)
	}
	if got := status.Actions["hostname"]; got.Value != "my-server" {
		t.Errorf("hostname = %+v", got)
	}
}

func TestBuildQuickActionsUnavailableOnUnsupportedHost(t *testing.T) {
	facts, _, _, _ := parseQuickFacts("uname=Darwin\nsystemd=0\npm=\nupdates_count=0\nupdates_security=0\n")
	status := QuickActionsStatus{Actions: map[string]QuickActionInfo{}}
	buildQuickActions(&status, facts)

	for _, key := range []string{"updates", "swap", "cleanup", "hostname", "open_files", "ping", "power"} {
		got := status.Actions[key]
		if got.Available {
			t.Errorf("%s should be unavailable on this host: %+v", key, got)
		}
	}
}

func TestRunQuickActionScriptValidation(t *testing.T) {
	if _, _, err := RunQuickActionScript("nope", nil); err == nil {
		t.Error("unknown action accepted")
	}
	if _, _, err := RunQuickActionScript("ssh_port", map[string]string{"port": "70000"}); err == nil {
		t.Error("invalid SSH port accepted")
	}
	if _, _, err := RunQuickActionScript("restart_services", map[string]string{"services": "nginx;rm -rf /"}); err == nil {
		t.Error("invalid service name accepted")
	}
	if _, _, err := RunQuickActionScript("cleanup", map[string]string{"items": "cache,etc"}); err == nil {
		t.Error("invalid cleanup item accepted")
	}
	if _, _, err := RunQuickActionScript("hostname", map[string]string{"hostname": "bad host!"}); err == nil {
		t.Error("invalid hostname accepted")
	}
	if _, _, err := RunQuickActionScript("log_size", map[string]string{"size": "1G;reboot"}); err == nil {
		t.Error("invalid journal size accepted")
	}
	if _, _, err := RunQuickActionScript("open_files", map[string]string{"limit": "1"}); err == nil {
		t.Error("invalid open files limit accepted")
	}
}

func TestRunQuickActionScripts(t *testing.T) {
	script, message, err := RunQuickActionScript("swap_configure", map[string]string{
		"size_mb": "2048", "swappiness": "10",
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"mkswap /swapfile", "vm.swappiness=$swappiness", "size=2048"} {
		if !strings.Contains(script, want) {
			t.Errorf("swap script missing %q:\n%s", want, script)
		}
	}
	if !strings.Contains(message, "2048") {
		t.Errorf("message = %q", message)
	}

	script, _, err = RunQuickActionScript("ssh_config", map[string]string{
		"permit_root_login": "1", "password_auth": "0",
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"PermitRootLogin yes", "PasswordAuthentication no", "sshd -t"} {
		if !strings.Contains(script, want) {
			t.Errorf("ssh script missing %q:\n%s", want, script)
		}
	}

	script, _, err = RunQuickActionScript("cleanup", map[string]string{"items": "cache,journal"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"apt-get clean", "journalctl --vacuum-size=200M"} {
		if !strings.Contains(script, want) {
			t.Errorf("cleanup script missing %q:\n%s", want, script)
		}
	}
	if strings.Contains(script, "autoremove") {
		t.Errorf("cleanup script ran an unselected item:\n%s", script)
	}
}

func TestQuickFactsScriptRunsLocally(t *testing.T) {
	out, code := localShell(quickFactsScript)
	if code != 0 {
		t.Fatalf("facts script exited with %d:\n%s", code, out)
	}
	facts, _, _, _ := parseQuickFacts(out)
	if facts["uname"] == "" {
		t.Fatalf("script did not report uname:\n%s", out)
	}
	if facts["systemd"] == "" || facts["updates_count"] == "" {
		t.Errorf("missing core facts: %+v", facts)
	}
}

func TestQuickActionScriptsParse(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sh is not available on Windows")
	}
	cases := []struct {
		action string
		params map[string]string
	}{
		{"install_updates", nil},
		{"auto_updates", map[string]string{"enabled": "1"}},
		{"auto_updates", map[string]string{"enabled": "0"}},
		{"restart_services", map[string]string{"services": "nginx,postgresql"}},
		{"power", map[string]string{"mode": "reboot"}},
		{"power", map[string]string{"mode": "shutdown"}},
		{"firewall", map[string]string{"enabled": "1"}},
		{"firewall", map[string]string{"enabled": "0"}},
		{"ssh_config", map[string]string{"permit_root_login": "1", "password_auth": "1"}},
		{"ssh_port", map[string]string{"port": "2222"}},
		{"fail2ban_install", nil},
		{"fail2ban_unban", map[string]string{"jail": "all"}},
		{"fail2ban_unban", map[string]string{"jail": "sshd"}},
		{"malware_scan", nil},
		{"swap_configure", map[string]string{"size_mb": "2048", "swappiness": "10"}},
		{"swap_configure", map[string]string{"size_mb": "0", "swappiness": "60"}},
		{"oom", map[string]string{"enabled": "1"}},
		{"network", map[string]string{"enabled": "1"}},
		{"network", map[string]string{"enabled": "0"}},
		{"open_files", map[string]string{"limit": "65535"}},
		{"file_watch", map[string]string{"watches": "524288"}},
		{"cleanup", map[string]string{"items": "cache,unused,journal,rotated,temp,crash"}},
		{"log_size", map[string]string{"size": "default"}},
		{"log_size", map[string]string{"size": "200M"}},
		{"hostname", map[string]string{"hostname": "prod-01"}},
		{"timezone", map[string]string{"timezone": "Asia/Dhaka"}},
		{"ntp", map[string]string{"enabled": "1"}},
	}
	for _, tc := range cases {
		script, _, err := RunQuickActionScript(tc.action, tc.params)
		if err != nil {
			t.Fatalf("%s: %v", tc.action, err)
		}
		file := filepath.Join(t.TempDir(), "action.sh")
		if err := os.WriteFile(file, []byte(script), 0o600); err != nil {
			t.Fatal(err)
		}
		if out, err := exec.Command("sh", "-n", file).CombinedOutput(); err != nil {
			t.Errorf("%s with %v failed sh -n: %v\n%s\n%s", tc.action, tc.params, err, out, script)
		}
	}
}

func TestGroupDigitsAndSizeLabel(t *testing.T) {
	cases := map[int]string{0: "0", 22: "22", 1024: "1,024", 61287: "61,287", 1048576: "1,048,576"}
	for input, want := range cases {
		if got := groupDigits(input); got != want {
			t.Errorf("groupDigits(%d) = %q, want %q", input, got, want)
		}
	}
	if got := sizeLabel(0); got != "0 B" {
		t.Errorf("sizeLabel(0) = %q", got)
	}
	if got := sizeLabel(293601280); got != "280.0 MB" {
		t.Errorf("sizeLabel = %q", got)
	}
}
