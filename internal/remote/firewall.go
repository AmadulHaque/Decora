package remote

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// FirewallRule is one row of the firewall rules table. UFW numbers rules for
// deletion; iptables rules are numbered as they appear in `iptables -S`.
type FirewallRule struct {
	Index     int    `json:"index"`
	To        string `json:"to"`
	Action    string `json:"action"`
	From      string `json:"from"`
	Comment   string `json:"comment"`
	Direction string `json:"direction"`
	Proto     string `json:"proto"`
	Port      string `json:"port"`
	V6        bool   `json:"v6"`
}

// FirewallBackend describes one firewall engine (ufw or iptables).
type FirewallBackend struct {
	Name            string         `json:"name"`
	Label           string         `json:"label"`
	Installed       bool           `json:"installed"`
	Active          bool           `json:"active"`
	DefaultIncoming string         `json:"defaultIncoming"`
	DefaultOutgoing string         `json:"defaultOutgoing"`
	DefaultRouted   string         `json:"defaultRouted"`
	Logging         string         `json:"logging"`
	Rules           []FirewallRule `json:"rules"`
}

type FirewallStatus struct {
	Backend  string          `json:"backend"`
	UFW      FirewallBackend `json:"ufw"`
	Iptables FirewallBackend `json:"iptables"`
}

// FirewallActionInput is the single payload for every firewall mutation.
type FirewallActionInput struct {
	Action    string `json:"action"`
	Index     int    `json:"index"`
	Rule      string `json:"rule"`
	Direction string `json:"direction"`
	Port      string `json:"port"`
	Protocol  string `json:"protocol"`
	From      string `json:"from"`
	Comment   string `json:"comment"`
	Incoming  string `json:"incoming"`
	Outgoing  string `json:"outgoing"`
	Routed    string `json:"routed"`
}

const firewallStatusScript = `
if command -v ufw >/dev/null 2>&1; then
  printf 'UFW\tinstalled\n'
  ufwout=$(ufw status numbered 2>&1)
  if ! printf '%s\n' "$ufwout" | grep -q '^Status:'; then
    ufwout=$(sudo -n ufw status numbered 2>&1)
  fi
  printf '%s\n' "$ufwout" | while IFS= read -r line; do printf 'UFW\t%s\n' "$line"; done
else
  printf 'UFW\tmissing\n'
fi
if command -v iptables >/dev/null 2>&1; then
  printf 'IPT\tinstalled\n'
  iptout=$(iptables -S 2>&1)
  if printf '%s\n' "$iptout" | grep -qiE 'permission denied|must be root|operation not permitted'; then
    iptout=$(sudo -n iptables -S 2>&1)
  fi
  printf '%s\n' "$iptout" | while IFS= read -r line; do printf 'IPT\t%s\n' "$line"; done
else
  printf 'IPT\tmissing\n'
fi
`

var (
	ufwRuleNumberRe = regexp.MustCompile(`^\[\s*(\d+)\]\s+(.*)$`)
	ufwRuleActionRe = regexp.MustCompile(`^(.*?)\s{2,}(ALLOW|DENY|REJECT|LIMIT)\s+(IN|OUT|FWD)\s{2,}(.*)$`)
	ufwDefaultRe    = regexp.MustCompile(`^([A-Za-z]+)\s+\((incoming|outgoing|routed)\)$`)
	multiSpaceRe    = regexp.MustCompile(`\s{2,}`)
	iptablesComment = regexp.MustCompile(`--comment\s+(?:"([^"]*)"|'([^']*)'|(\S+))`)

	safeFirewallPort = regexp.MustCompile(`^\d{1,5}(:\d{1,5})?(,\d{1,5}(:\d{1,5})?)*$`)
	safeFirewallFrom = regexp.MustCompile(`^[0-9A-Za-z:._/-]{1,64}$`)
)

func (s *Service) FirewallStatus(ctx context.Context, serverID string) (FirewallStatus, error) {
	out, _, err := s.run(ctx, serverID, firewallStatusScript)
	if err != nil {
		return FirewallStatus{}, err
	}
	return parseFirewallStatus(out), nil
}

func parseFirewallStatus(out string) FirewallStatus {
	status := FirewallStatus{
		UFW: FirewallBackend{
			Name:  "ufw",
			Label: "UFW",
			Rules: []FirewallRule{},
		},
		Iptables: FirewallBackend{
			Name:  "iptables",
			Label: "iptables",
			Rules: []FirewallRule{},
		},
	}

	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimRight(raw, "\r")
		switch {
		case strings.HasPrefix(line, "UFW\t"):
			payload := strings.TrimPrefix(line, "UFW\t")
			switch payload {
			case "installed":
				status.UFW.Installed = true
			case "missing":
				continue
			default:
				status.UFW.Installed = true
				parseUFWLine(&status.UFW, payload)
			}
		case strings.HasPrefix(line, "IPT\t"):
			payload := strings.TrimPrefix(line, "IPT\t")
			switch payload {
			case "installed":
				status.Iptables.Installed = true
			case "missing":
				continue
			default:
				status.Iptables.Installed = true
				parseIptablesLine(&status.Iptables, payload)
			}
		}
	}

	switch {
	case status.UFW.Installed:
		status.Backend = "ufw"
	case status.Iptables.Installed:
		status.Backend = "iptables"
	default:
		status.Backend = "none"
	}
	return status
}

func parseUFWLine(backend *FirewallBackend, line string) {
	trimmed := strings.TrimSpace(line)
	switch {
	case strings.HasPrefix(trimmed, "Status:"):
		state := strings.TrimSpace(strings.TrimPrefix(trimmed, "Status:"))
		backend.Active = strings.EqualFold(state, "active")
	case strings.HasPrefix(trimmed, "Logging:"):
		backend.Logging = strings.TrimSpace(strings.TrimPrefix(trimmed, "Logging:"))
	case strings.HasPrefix(trimmed, "Default:"):
		for _, part := range strings.Split(strings.TrimPrefix(trimmed, "Default:"), ",") {
			match := ufwDefaultRe.FindStringSubmatch(strings.TrimSpace(part))
			if len(match) != 3 {
				continue
			}
			policy := strings.ToLower(match[1])
			switch match[2] {
			case "incoming":
				backend.DefaultIncoming = policy
			case "outgoing":
				backend.DefaultOutgoing = policy
			case "routed":
				backend.DefaultRouted = policy
			}
		}
	case strings.HasPrefix(trimmed, "["):
		if rule, ok := parseUFWRule(trimmed); ok {
			backend.Rules = append(backend.Rules, rule)
		}
	}
}

func parseUFWRule(line string) (FirewallRule, bool) {
	numberMatch := ufwRuleNumberRe.FindStringSubmatch(line)
	if len(numberMatch) != 3 {
		return FirewallRule{}, false
	}
	index, err := strconv.Atoi(numberMatch[1])
	if err != nil {
		return FirewallRule{}, false
	}
	actionMatch := ufwRuleActionRe.FindStringSubmatch(strings.TrimSpace(numberMatch[2]))
	if len(actionMatch) != 5 {
		return FirewallRule{}, false
	}

	to := strings.TrimSpace(actionMatch[1])
	action := strings.ToUpper(actionMatch[2] + " " + actionMatch[3])
	restParts := multiSpaceRe.Split(strings.TrimSpace(actionMatch[4]), 2)
	from := strings.TrimSpace(restParts[0])
	comment := ""
	if len(restParts) > 1 {
		comment = strings.TrimSpace(restParts[1])
	}
	if comment == "(out)" {
		comment = ""
	}
	comment = strings.TrimSpace(strings.TrimPrefix(comment, "(out)"))
	from = strings.TrimSpace(strings.ReplaceAll(from, "(out)", ""))

	direction := strings.ToLower(actionMatch[3])
	port := to
	if i := strings.Index(port, " ("); i >= 0 {
		port = strings.TrimSpace(port[:i])
	}
	proto := ""
	if i := strings.LastIndex(port, "/"); i >= 0 {
		proto = strings.ToLower(strings.TrimSpace(port[i+1:]))
		port = strings.TrimSpace(port[:i])
	}

	return FirewallRule{
		Index:     index,
		To:        to,
		Action:    action,
		From:      from,
		Comment:   comment,
		Direction: direction,
		Proto:     proto,
		Port:      port,
		V6:        strings.Contains(to, "(v6)") || strings.Contains(from, "(v6)"),
	}, true
}

func parseIptablesLine(backend *FirewallBackend, line string) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return
	}
	if strings.HasPrefix(trimmed, "-P ") {
		fields := strings.Fields(trimmed)
		if len(fields) < 3 {
			return
		}
		policy := strings.ToLower(fields[2])
		switch fields[1] {
		case "INPUT":
			backend.DefaultIncoming = policy
		case "OUTPUT":
			backend.DefaultOutgoing = policy
		case "FORWARD":
			backend.DefaultRouted = policy
		}
		backend.Active = true
		return
	}
	if !strings.HasPrefix(trimmed, "-A ") {
		return
	}

	fields := strings.Fields(trimmed)
	chain := ""
	if len(fields) > 1 {
		chain = fields[1]
	}
	target := iptablesField(fields, "-j")
	proto := strings.ToLower(iptablesField(fields, "-p"))
	dport := iptablesField(fields, "--dport")
	source := iptablesField(fields, "-s")
	dest := iptablesField(fields, "-d")

	action := strings.ToUpper(target)
	switch action {
	case "ACCEPT":
		action = "ALLOW"
	case "DROP", "REJECT":
		action = "DENY"
	}
	if action == "" {
		action = "RULE"
	}
	switch chain {
	case "INPUT":
		action += " IN"
	case "OUTPUT":
		action += " OUT"
	case "FORWARD":
		action += " FORWARD"
	}

	to := "any"
	if dport != "" {
		to = dport
		if proto != "" {
			to += "/" + proto
		}
	} else if dest != "" {
		to = dest
	}
	from := "Anywhere"
	if source != "" && source != "0.0.0.0/0" && source != "::/0" {
		from = source
	}

	comment := ""
	if match := iptablesComment.FindStringSubmatch(trimmed); len(match) > 0 {
		comment = strings.TrimSpace(match[1] + match[2] + match[3])
	}
	if comment == "" {
		comment = chain
	}

	direction := ""
	switch chain {
	case "INPUT":
		direction = "in"
	case "OUTPUT":
		direction = "out"
	}

	backend.Active = true
	backend.Rules = append(backend.Rules, FirewallRule{
		Index:     len(backend.Rules) + 1,
		To:        to,
		Action:    action,
		From:      from,
		Comment:   comment,
		Direction: direction,
		Proto:     proto,
		Port:      dport,
	})
}

func iptablesField(fields []string, flag string) string {
	for i := 0; i < len(fields)-1; i++ {
		if fields[i] == flag {
			return strings.Trim(fields[i+1], `"'`)
		}
	}
	return ""
}

const firewallUFWGuard = `if ! command -v ufw >/dev/null 2>&1; then echo 'ufw is not installed on this server.' >&2; exit 1; fi
`

func (s *Service) FirewallAction(ctx context.Context, serverID string, in FirewallActionInput) (SystemActionResult, error) {
	script, message, err := buildFirewallActionScript(in)
	if err != nil {
		return SystemActionResult{}, err
	}
	out, code, err := s.run(ctx, serverID, script)
	if err != nil {
		return SystemActionResult{}, err
	}
	result := SystemActionResult{Output: strings.TrimSpace(out), Message: message, ExitCode: code}
	if code != 0 {
		return result, errors.New(outputTail(out))
	}
	return result, nil
}

func buildFirewallActionScript(in FirewallActionInput) (string, string, error) {
	switch strings.ToLower(strings.TrimSpace(in.Action)) {
	case "enable":
		return sudoPreamble + firewallUFWGuard +
			"$SUDO ufw --force enable\necho 'Firewall enabled.'", "Firewall enabled", nil
	case "disable":
		return sudoPreamble + firewallUFWGuard +
			"$SUDO ufw disable\necho 'Firewall disabled.'", "Firewall disabled", nil
	case "add":
		return firewallAddScript(in)
	case "delete":
		if in.Index <= 0 {
			return "", "", errors.New("rule number must be positive")
		}
		return sudoPreamble + firewallUFWGuard +
			"$SUDO ufw --force delete " + strconv.Itoa(in.Index) + "\necho 'Rule deleted.'", "Rule deleted", nil
	case "defaults":
		return firewallDefaultsScript(in)
	default:
		return "", "", fmt.Errorf("unknown firewall action %q", in.Action)
	}
}

func firewallAddScript(in FirewallActionInput) (string, string, error) {
	rule := strings.ToLower(strings.TrimSpace(in.Rule))
	switch rule {
	case "allow", "deny", "reject", "limit":
	default:
		return "", "", fmt.Errorf("unknown rule action %q", in.Rule)
	}

	direction := strings.ToLower(strings.TrimSpace(in.Direction))
	if direction != "out" {
		direction = "in"
	}

	port := strings.TrimSpace(in.Port)
	if port != "" && !safeFirewallPort.MatchString(port) {
		return "", "", errors.New("port must be a number, a range like 8000:8100, or a comma-separated list")
	}
	protocol := strings.ToLower(strings.TrimSpace(in.Protocol))
	if protocol != "" && protocol != "tcp" && protocol != "udp" {
		return "", "", fmt.Errorf("unknown protocol %q", in.Protocol)
	}
	if strings.Contains(port, ":") && protocol == "" {
		return "", "", errors.New("port ranges need a protocol")
	}
	from := strings.TrimSpace(in.From)
	if from == "" {
		from = "any"
	}
	if !strings.EqualFold(from, "any") && !safeFirewallFrom.MatchString(from) {
		return "", "", fmt.Errorf("invalid source address %q", in.From)
	}

	comment := strings.TrimSpace(in.Comment)
	if len(comment) > 120 {
		comment = comment[:120]
	}
	if strings.ContainsAny(comment, "\x00\r\n") {
		return "", "", errors.New("comment must be a single line")
	}

	command := "$SUDO ufw " + rule + " " + direction
	switch {
	case !strings.EqualFold(from, "any") && port != "":
		command += " from " + from + " to any port " + port
		if protocol != "" {
			command += " proto " + protocol
		}
	case !strings.EqualFold(from, "any"):
		command += " from " + from
	case port != "":
		command += " " + port
		if protocol != "" {
			command += "/" + protocol
		}
	}
	if comment != "" {
		command += " comment " + quote(comment)
	}

	script := sudoPreamble + firewallUFWGuard + command + "\necho 'Rule added.'"
	return script, "Rule added", nil
}

func firewallDefaultsScript(in FirewallActionInput) (string, string, error) {
	policies := []struct {
		name  string
		value string
	}{
		{"incoming", in.Incoming},
		{"outgoing", in.Outgoing},
		{"routed", in.Routed},
	}
	script := sudoPreamble + firewallUFWGuard
	applied := 0
	for _, policy := range policies {
		value := strings.ToLower(strings.TrimSpace(policy.value))
		if value == "" {
			continue
		}
		if value != "allow" && value != "deny" && value != "reject" {
			return "", "", fmt.Errorf("invalid %s policy %q", policy.name, policy.value)
		}
		script += "$SUDO ufw default " + value + " " + policy.name + "\n"
		applied++
	}
	if applied == 0 {
		return "", "", errors.New("choose at least one default policy")
	}
	script += "echo 'Default policies updated.'"
	return script, "Default policies updated", nil
}
