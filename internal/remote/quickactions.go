package remote

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// QuickActionInfo is the live state of one row on the Quick actions page.
type QuickActionInfo struct {
	Value     string `json:"value"`
	Detail    string `json:"detail"`
	Tone      string `json:"tone"`
	Enabled   bool   `json:"enabled"`
	Available bool   `json:"available"`
}

type PackageUpdate struct {
	Name      string `json:"name"`
	Current   string `json:"current"`
	Candidate string `json:"candidate"`
	Security  bool   `json:"security"`
}

type Fail2banJail struct {
	Name   string `json:"name"`
	Banned int    `json:"banned"`
	Total  int    `json:"total"`
}

type CleanupItem struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Detail string `json:"detail"`
	Bytes  uint64 `json:"bytes"`
	Human  string `json:"human"`
	Count  int    `json:"count"`
}

type QuickActionDetails struct {
	Updates         []PackageUpdate `json:"updates"`
	FailedServices  []string        `json:"failedServices"`
	Fail2banJails   []Fail2banJail  `json:"fail2banJails"`
	Cleanup         []CleanupItem   `json:"cleanup"`
	RootFree        string          `json:"rootFree"`
	SwapSizeMB      int             `json:"swapSizeMb"`
	Swappiness      int             `json:"swappiness"`
	OpenFiles       int             `json:"openFiles"`
	FileWatches     int             `json:"fileWatches"`
	JournalMaxUse   string          `json:"journalMaxUse"`
	Hostname        string          `json:"hostname"`
	Timezone        string          `json:"timezone"`
	SSHPort         int             `json:"sshPort"`
	PermitRootLogin bool            `json:"permitRootLogin"`
	PasswordAuth    bool            `json:"passwordAuth"`
	PackageManager  string          `json:"packageManager"`
	FirewallBackend string          `json:"firewallBackend"`
}

type QuickActionsStatus struct {
	Actions map[string]QuickActionInfo `json:"actions"`
	Details QuickActionDetails         `json:"details"`
}

type QuickActionResult struct {
	Output   string `json:"output"`
	Message  string `json:"message"`
	ExitCode int    `json:"exitCode"`
}

type quickShell func(script string) (string, int, error)

// quickRunner returns a command runner for a saved server, or the local
// machine when serverID is empty.
func (s *Service) quickRunner(ctx context.Context, serverID string) (quickShell, func(), error) {
	if strings.TrimSpace(serverID) == "" {
		return func(script string) (string, int, error) {
			out, code := localShell(script)
			return out, code, nil
		}, func() {}, nil
	}
	client, err := s.dial(ctx, serverID)
	if err != nil {
		return nil, nil, err
	}
	return func(script string) (string, int, error) {
		return runScript(client, script)
	}, func() { client.Close() }, nil
}

func safeQuickRun(run quickShell, script string) string {
	out, _, err := run(script)
	if err != nil {
		return ""
	}
	return out
}

const quickFactsScript = `
uname=$(uname -s 2>/dev/null)
printf 'uname=%s\n' "$uname"
if command -v systemctl >/dev/null 2>&1; then printf 'systemd=1\n'; else printf 'systemd=0\n'; fi
pm=""
if command -v apt-get >/dev/null 2>&1; then pm=apt
elif command -v dnf >/dev/null 2>&1; then pm=dnf
elif command -v yum >/dev/null 2>&1; then pm=yum
elif command -v apk >/dev/null 2>&1; then pm=apk
fi
printf 'pm=%s\n' "$pm"
printf 'hostname=%s\n' "$(hostname 2>/dev/null)"
printf 'timezone=%s\n' "$(timedatectl show -p Timezone --value 2>/dev/null || cat /etc/timezone 2>/dev/null)"
printf 'ntp=%s\n' "$(timedatectl show -p NTP --value 2>/dev/null)"
printf 'swappiness=%s\n' "$(sysctl -n vm.swappiness 2>/dev/null)"
printf 'open_files=%s\n' "$(ulimit -n 2>/dev/null)"
printf 'file_watches=%s\n' "$(sysctl -n fs.inotify.max_user_watches 2>/dev/null)"
printf 'ping_ignore=%s\n' "$(sysctl -n net.ipv4.icmp_echo_ignore_all 2>/dev/null)"
printf 'congestion=%s\n' "$(sysctl -n net.ipv4.tcp_congestion_control 2>/dev/null)"
printf 'qdisc=%s\n' "$(sysctl -n net.core.default_qdisc 2>/dev/null)"
printf 'swap_bytes=%s\n' "$(swapon --show --bytes --noheadings 2>/dev/null | awk '{s+=$3} END{print s+0}')"
if [ -f /swapfile ]; then printf 'swapfile_bytes=%s\n' "$(stat -c %s /swapfile 2>/dev/null)"; else printf 'swapfile_bytes=0\n'; fi
auto=0
if grep -rqsE 'Unattended-Upgrade[[:space:]]+"1"' /etc/apt/apt.conf.d/ 2>/dev/null; then auto=1
elif systemctl is-enabled --quiet unattended-upgrades 2>/dev/null; then auto=1
elif systemctl is-enabled --quiet dnf-automatic.timer 2>/dev/null; then auto=1
fi
printf 'auto_updates=%s\n' "$auto"
if systemctl list-unit-files --no-legend systemd-oomd.service 2>/dev/null | grep -q .; then
  printf 'oomd=1\n'
  if systemctl is-enabled --quiet systemd-oomd 2>/dev/null || systemctl is-active --quiet systemd-oomd 2>/dev/null; then printf 'oomd_enabled=1\n'; else printf 'oomd_enabled=0\n'; fi
else
  printf 'oomd=0\noomd_enabled=0\n'
fi
printf 'journal_bytes=%s\n' "$(du -sb /var/log/journal /run/log/journal 2>/dev/null | awk '{s+=$1} END{print s+0}')"
printf 'journal_cfg=%s\n' "$(grep -rhs '^SystemMaxUse=' /etc/systemd/journald.conf /etc/systemd/journald.conf.d/*.conf 2>/dev/null | tail -1 | cut -d= -f2 | tr -d ' ')"
printf 'disk_total=%s\n' "$(df -P -B1 / 2>/dev/null | awk 'NR==2{print $2}')"
printf 'disk_free=%s\n' "$(df -P -B1 / 2>/dev/null | awk 'NR==2{print $4}')"

if [ "$pm" = apt ]; then
  sim=$(apt-get -s -o Debug::NoLocking=1 upgrade 2>/dev/null)
  printf 'updates_count=%s\n' "$(printf '%s\n' "$sim" | grep -c '^Inst ')"
  printf 'updates_security=%s\n' "$(printf '%s\n' "$sim" | grep '^Inst ' | grep -ci security)"
  printf '%s\n' "$sim" | awk '/^Inst /{name=$2;cur="";cand="";s=0;for(i=3;i<=NF;i++){if($i=="["){cur=$(i+1)};if($i=="("){cand=$(i+1)}};if($0 ~ /[Ss]ecurity/)s=1;printf "pkg=%s\t%s\t%s\t%d\n",name,cur,cand,s}' | head -80
elif [ "$pm" = dnf ] || [ "$pm" = yum ]; then
  out=$($pm -q check-update 2>/dev/null)
  printf 'updates_count=%s\n' "$(printf '%s\n' "$out" | grep -cE '^[[:alnum:]_.+-]+[[:space:]]+[[:alnum:]]')"
  printf 'updates_security=%s\n' "$($pm -q updateinfo list security 2>/dev/null | grep -cE '^[[:alnum:]_.+-]+[[:space:]]+[[:alnum:]]')"
  printf '%s\n' "$out" | awk 'NF>=3 && $1 !~ /^(Last|Obsoleting|Security)/{printf "pkg=%s\t\t%s\t0\n", $1, $2}' | head -80
elif [ "$pm" = apk ]; then
  out=$(apk version -l '<' 2>/dev/null | tail -n +2)
  printf 'updates_count=%s\n' "$(printf '%s\n' "$out" | grep -c .)"
  printf 'updates_security=0\n'
  printf '%s\n' "$out" | awk 'NF>=5{printf "pkg=%s\t%s\t%s\t0\n",$1,$3,$5}' | head -80
else
  printf 'updates_count=0\nupdates_security=0\n'
fi

if [ "$systemd" = 1 ]; then
  failed=$(systemctl list-units --state=failed --no-legend --plain 2>/dev/null | awk '{print $1}')
  printf 'failed_count=%s\n' "$(printf '%s\n' "$failed" | grep -c .)"
  printf '%s\n' "$failed" | sed 's/\.service$//' | grep . | head -40 | sed 's/^/svc=/'
  if command -v needrestart >/dev/null 2>&1; then
    needrestart -b 2>/dev/null | sed -n 's/^NEEDRESTART-SVC:[[:space:]]*//p' | grep . | head -40 | sed 's/^/svc=/'
  fi
else
  printf 'failed_count=0\n'
fi

if command -v ufw >/dev/null 2>&1; then
  printf 'firewall_backend=ufw\n'
  ufwout=$(ufw status 2>/dev/null)
  [ -z "$ufwout" ] && ufwout=$(sudo -n ufw status 2>/dev/null)
  printf 'firewall_state=%s\n' "$(printf '%s\n' "$ufwout" | awk 'NR==1{print $2}')"
elif command -v firewall-cmd >/dev/null 2>&1; then
  printf 'firewall_backend=firewalld\n'
  state=$(firewall-cmd --state 2>/dev/null)
  [ -z "$state" ] && state=inactive
  printf 'firewall_state=%s\n' "$state"
elif command -v nft >/dev/null 2>&1 && nft list ruleset 2>/dev/null | grep -q .; then
  printf 'firewall_backend=nft\nfirewall_state=active\n'
else
  printf 'firewall_backend=none\nfirewall_state=inactive\n'
fi

if command -v sshd >/dev/null 2>&1 && sshd -T >/tmp/daystack-sshd 2>/dev/null; then
  grep -Ei '^(port|permitrootlogin|passwordauthentication) ' /tmp/daystack-sshd
  rm -f /tmp/daystack-sshd
else
  for f in /etc/ssh/sshd_config /etc/ssh/sshd_config.d/*.conf; do
    [ -f "$f" ] && grep -Eih '^[[:space:]]*(port|permitrootlogin|passwordauthentication)[[:space:]]' "$f"
  done | tail -30
fi

f2b_sudo=""
if [ "$(id -u)" != "0" ] && command -v sudo >/dev/null 2>&1 && sudo -n true 2>/dev/null; then f2b_sudo="sudo -n"; fi
if command -v fail2ban-client >/dev/null 2>&1; then
  printf 'fail2ban_installed=1\n'
  if $f2b_sudo fail2ban-client ping 2>/dev/null | grep -q pong; then printf 'fail2ban_running=1\n'; else printf 'fail2ban_running=0\n'; fi
  jails=$($f2b_sudo fail2ban-client status 2>/dev/null | sed -n 's/.*Jail list:[[:space:]]*//p' | tr ',' ' ')
  all=0
  for j in $jails; do
    j=$(printf '%s' "$j" | tr -d ' ')
    [ -z "$j" ] && continue
    out=$($f2b_sudo fail2ban-client status "$j" 2>/dev/null)
    cur=$(printf '%s\n' "$out" | sed -n 's/.*Currently banned:[[:space:]]*//p' | head -1)
    tot=$(printf '%s\n' "$out" | sed -n 's/.*Total banned:[[:space:]]*//p' | head -1)
    [ -z "$cur" ] && cur=0
    [ -z "$tot" ] && tot=0
    printf 'jail=%s;%s;%s\n' "$j" "$cur" "$tot"
    all=$((all + cur))
  done
  printf 'fail2ban_banned=%s\n' "$all"
else
  printf 'fail2ban_installed=0\nfail2ban_running=0\nfail2ban_banned=0\n'
fi

if command -v rkhunter >/dev/null 2>&1; then printf 'malware_installed=1\n'; else printf 'malware_installed=0\n'; fi
printf 'malware_last=%s\n' "$(cat /var/lib/daystack/last-malware-scan 2>/dev/null)"

printf 'cache_bytes=%s\n' "$(du -sb /var/cache/apt/archives 2>/dev/null | cut -f1)"
unused=0
if command -v apt-get >/dev/null 2>&1; then
  unused=$(apt-get -s autoremove --purge 2>/dev/null | grep -c '^Remv ')
fi
printf 'unused_pkgs=%s\n' "${unused:-0}"
printf 'rotated_bytes=%s\n' "$(find /var/log -xdev -type f \( -name '*.gz' -o -name '*.1' -o -name '*.old' \) -printf '%s\n' 2>/dev/null | awk '{s+=$1} END{print s+0}')"
printf 'temp_bytes=%s\n' "$(find /tmp /var/tmp -xdev -type f -atime +7 -printf '%s\n' 2>/dev/null | awk '{s+=$1} END{print s+0}')"
printf 'crash_bytes=%s\n' "$(du -sb /var/crash 2>/dev/null | cut -f1)"
`

func (s *Service) QuickActionsStatus(ctx context.Context, serverID string) (QuickActionsStatus, error) {
	run, done, err := s.quickRunner(ctx, serverID)
	if err != nil {
		return QuickActionsStatus{}, err
	}
	defer done()

	status := QuickActionsStatus{
		Actions: map[string]QuickActionInfo{},
		Details: QuickActionDetails{
			Updates:        []PackageUpdate{},
			FailedServices: []string{},
			Fail2banJails:  []Fail2banJail{},
			Cleanup:        []CleanupItem{},
		},
	}
	facts, updates, services, jails := parseQuickFacts(safeQuickRun(run, quickFactsScript))
	status.Details.Updates = updates
	status.Details.FailedServices = services
	status.Details.Fail2banJails = jails

	buildQuickActions(&status, facts)
	return status, nil
}

func parseQuickFacts(out string) (map[string]string, []PackageUpdate, []string, []Fail2banJail) {
	facts := map[string]string{}
	updates := []PackageUpdate{}
	services := []string{}
	jails := []Fail2banJail{}
	seenServices := map[string]bool{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" {
			continue
		}
		lower := strings.ToLower(line)
		switch {
		case strings.HasPrefix(line, "pkg="):
			fields := strings.Split(strings.TrimPrefix(line, "pkg="), "\t")
			if len(fields) >= 4 {
				updates = append(updates, PackageUpdate{
					Name:      fields[0],
					Current:   fields[1],
					Candidate: fields[2],
					Security:  fields[3] == "1",
				})
			}
		case strings.HasPrefix(line, "svc="):
			name := strings.TrimSpace(strings.TrimPrefix(line, "svc="))
			if name != "" && !seenServices[name] {
				seenServices[name] = true
				services = append(services, name)
			}
		case strings.HasPrefix(line, "jail="):
			fields := strings.Split(strings.TrimPrefix(line, "jail="), ";")
			if len(fields) >= 3 {
				jails = append(jails, Fail2banJail{
					Name:   fields[0],
					Banned: atoiField(fields[1]),
					Total:  atoiField(fields[2]),
				})
			}
		case strings.HasPrefix(lower, "port "):
			facts["ssh_port"] = strings.TrimSpace(line[len("port "):])
		case strings.HasPrefix(lower, "permitrootlogin "):
			facts["permit_root_login"] = strings.TrimSpace(line[len("permitrootlogin "):])
		case strings.HasPrefix(lower, "passwordauthentication "):
			facts["password_auth"] = strings.TrimSpace(line[len("passwordauthentication "):])
		default:
			if key, value, ok := strings.Cut(line, "="); ok {
				facts[strings.TrimSpace(key)] = strings.TrimSpace(value)
			}
		}
	}
	return facts, updates, services, jails
}

func buildQuickActions(status *QuickActionsStatus, f map[string]string) {
	linux := f["uname"] == "Linux"
	systemd := f["systemd"] == "1"
	pm := f["pm"]
	packages := pm != ""

	updates := atoiField(f["updates_count"])
	security := atoiField(f["updates_security"])
	switch {
	case !packages:
		status.Actions["updates"] = QuickActionInfo{Value: "Unavailable", Detail: "No supported package manager", Available: false}
	case updates > 0:
		status.Actions["updates"] = QuickActionInfo{
			Value:     fmt.Sprintf("%d pending", updates),
			Detail:    fmt.Sprintf("%d security updates", security),
			Tone:      "warn",
			Available: true,
		}
	default:
		status.Actions["updates"] = QuickActionInfo{Value: "Up to date", Detail: "No pending package updates", Tone: "ok", Available: true}
	}

	autoUpdates := f["auto_updates"] == "1"
	switch {
	case !packages || !systemd:
		status.Actions["auto_updates"] = QuickActionInfo{Value: "Unavailable", Detail: "Needs a systemd server", Available: false}
	case autoUpdates:
		status.Actions["auto_updates"] = QuickActionInfo{Value: "On", Detail: "Security updates install daily", Enabled: true, Available: true}
	default:
		status.Actions["auto_updates"] = QuickActionInfo{Value: "Off", Detail: "Updates are installed manually", Available: true}
	}

	serviceCount := atoiField(f["failed_count"])
	if serviceCount < len(status.Details.FailedServices) {
		serviceCount = len(status.Details.FailedServices)
	}
	switch {
	case !systemd:
		status.Actions["services"] = QuickActionInfo{Value: "Unavailable", Detail: "Needs systemd", Available: false}
	case serviceCount > 0:
		status.Actions["services"] = QuickActionInfo{
			Value:     fmt.Sprintf("%d need restart", serviceCount),
			Detail:    "Failed or outdated units",
			Tone:      "warn",
			Enabled:   true,
			Available: true,
		}
	default:
		status.Actions["services"] = QuickActionInfo{Value: "None needed", Detail: "Services run the latest installed code", Available: true}
	}

	status.Actions["power"] = QuickActionInfo{Value: "Running", Detail: "Reboot or shut down", Tone: "ok", Enabled: true, Available: systemd}
	if !systemd {
		status.Actions["power"] = QuickActionInfo{Value: "Running", Detail: "Power actions need systemd", Available: false}
	}

	backend := f["firewall_backend"]
	state := strings.ToLower(f["firewall_state"])
	firewallOn := state == "active" || state == "running"
	switch {
	case backend == "" || backend == "none":
		status.Actions["firewall"] = QuickActionInfo{Value: "Not installed", Detail: "Install ufw or firewalld to manage ports", Available: false}
	case backend == "ufw":
		status.Actions["firewall"] = QuickActionInfo{Value: firewallLabel("UFW", firewallOn), Detail: firewallDetail(firewallOn), Enabled: firewallOn, Available: true}
	case backend == "firewalld":
		status.Actions["firewall"] = QuickActionInfo{Value: firewallLabel("firewalld", firewallOn), Detail: firewallDetail(firewallOn), Enabled: firewallOn, Available: true}
	default:
		status.Actions["firewall"] = QuickActionInfo{Value: firewallLabel("nftables", firewallOn), Detail: "nftables rules are managed manually", Available: false}
	}

	permitRootValue := strings.ToLower(f["permit_root_login"])
	passwordValue := strings.ToLower(f["password_auth"])
	permitRoot := permitRootValue != "" && permitRootValue != "no" && permitRootValue != "forced-commands-only"
	passwordAuth := passwordValue == "" || passwordValue == "yes"
	sshAvailable := f["ssh_port"] != ""
	if !sshAvailable {
		status.Actions["ssh_login"] = QuickActionInfo{Value: "Unavailable", Detail: "No sshd configuration found", Available: false}
		status.Actions["ssh_port"] = QuickActionInfo{Value: "Unavailable", Detail: "No sshd configuration found", Available: false}
	} else {
		tone := ""
		if permitRoot && passwordAuth {
			tone = "warn"
		}
		status.Actions["ssh_login"] = QuickActionInfo{
			Value:     rootLoginLabel(permitRoot),
			Detail:    passwordLabel(passwordAuth),
			Tone:      tone,
			Enabled:   passwordAuth,
			Available: true,
		}
		status.Actions["ssh_port"] = QuickActionInfo{
			Value:     f["ssh_port"],
			Detail:    "sshd listens on this port",
			Available: true,
		}
	}

	fail2banInstalled := f["fail2ban_installed"] == "1"
	fail2banRunning := f["fail2ban_running"] == "1"
	banned := atoiField(f["fail2ban_banned"])
	switch {
	case fail2banInstalled && fail2banRunning:
		tone := "ok"
		if banned > 0 {
			tone = "warn"
		}
		status.Actions["fail2ban"] = QuickActionInfo{
			Value:     "Active",
			Detail:    fmt.Sprintf("%d IPs banned", banned),
			Tone:      tone,
			Enabled:   true,
			Available: true,
		}
	case fail2banInstalled:
		status.Actions["fail2ban"] = QuickActionInfo{Value: "Inactive", Detail: "fail2ban is installed but not running", Available: true}
	default:
		status.Actions["fail2ban"] = QuickActionInfo{Value: "Not installed", Detail: "Installs fail2ban with a default jail", Available: pm != ""}
	}

	malwareInstalled := f["malware_installed"] == "1"
	lastScan := f["malware_last"]
	switch {
	case !malwareInstalled:
		status.Actions["malware"] = QuickActionInfo{Value: "Never scanned", Detail: "Installs rkhunter on the first scan", Available: pm != ""}
	case lastScan == "":
		status.Actions["malware"] = QuickActionInfo{Value: "Installed · never scanned", Detail: "Installs rkhunter on the first scan", Available: true}
	default:
		status.Actions["malware"] = QuickActionInfo{Value: "Last scan " + lastScan, Detail: "rkhunter rootkit check", Tone: "ok", Available: true}
	}

	pingValue := f["ping_ignore"]
	pingAvailable := pingValue != "" && linux
	pingOn := pingValue != "1"
	switch {
	case !pingAvailable:
		status.Actions["ping"] = QuickActionInfo{Value: "Unavailable", Detail: "ICMP settings are not exposed", Available: false}
	case pingOn:
		status.Actions["ping"] = QuickActionInfo{Value: "On", Detail: "Visible to ping and network scans", Enabled: true, Available: true}
	default:
		status.Actions["ping"] = QuickActionInfo{Value: "Off", Detail: "ICMP echo requests are ignored", Available: true}
	}

	swapBytes := uint64(atoiField(f["swap_bytes"]))
	swapFileBytes := uint64(atoiField(f["swapfile_bytes"]))
	swappiness := atoiField(f["swappiness"])
	status.Details.SwapSizeMB = int(swapFileBytes / (1024 * 1024))
	if status.Details.SwapSizeMB == 0 {
		status.Details.SwapSizeMB = int(swapBytes / (1024 * 1024))
	}
	status.Details.Swappiness = swappiness
	if !linux {
		status.Actions["swap"] = QuickActionInfo{Value: "Unavailable", Detail: "Swap tuning needs Linux", Available: false}
	} else if swapBytes == 0 {
		status.Actions["swap"] = QuickActionInfo{Value: "No swap", Detail: "Add a swap file to survive memory spikes", Tone: "warn", Available: true}
	} else {
		status.Actions["swap"] = QuickActionInfo{Value: sizeLabel(swapBytes), Detail: fmt.Sprintf("Swappiness %d", swappiness), Enabled: true, Available: true}
	}

	oomAvailable := f["oomd"] == "1"
	oomEnabled := f["oomd_enabled"] == "1"
	switch {
	case oomEnabled:
		status.Actions["oom"] = QuickActionInfo{Value: "On", Detail: "Kills cgroups before memory pressure freezes the server", Enabled: true, Available: true}
	case oomAvailable:
		status.Actions["oom"] = QuickActionInfo{Value: "Off", Detail: "The server can freeze when memory runs out", Available: true}
	case pm != "":
		status.Actions["oom"] = QuickActionInfo{Value: "Off", Detail: "Installs systemd-oomd when turned on", Available: true}
	default:
		status.Actions["oom"] = QuickActionInfo{Value: "Unavailable", Detail: "systemd-oomd is not installed", Available: false}
	}

	congestion := f["congestion"]
	switch {
	case congestion == "":
		status.Actions["network"] = QuickActionInfo{Value: "Unavailable", Detail: "TCP settings are not exposed", Available: false}
	case congestion == "bbr":
		status.Actions["network"] = QuickActionInfo{Value: "BBR", Detail: "Speeds up long-distance transfers", Enabled: true, Available: true}
	case congestion == "cubic":
		status.Actions["network"] = QuickActionInfo{Value: "Standard (cubic)", Detail: "Enable BBR for faster transfers", Available: true}
	default:
		status.Actions["network"] = QuickActionInfo{Value: congestion, Detail: "Enable BBR for faster transfers", Available: true}
	}

	openFiles := atoiField(f["open_files"])
	status.Details.OpenFiles = openFiles
	switch {
	case !linux || openFiles <= 0:
		status.Actions["open_files"] = QuickActionInfo{Value: "Unavailable", Detail: "File limits need Linux", Available: false}
	default:
		detail := "Raised for busy web and database servers"
		if openFiles < 65535 {
			detail = "Low for busy web and database servers"
		}
		status.Actions["open_files"] = QuickActionInfo{Value: groupDigits(openFiles) + " per process", Detail: detail, Enabled: openFiles >= 65535, Available: true}
	}

	watches := atoiField(f["file_watches"])
	status.Details.FileWatches = watches
	switch {
	case !linux || watches <= 0:
		status.Actions["file_watch"] = QuickActionInfo{Value: "Unavailable", Detail: "inotify limits need Linux", Available: false}
	default:
		status.Actions["file_watch"] = QuickActionInfo{Value: groupDigits(watches), Detail: "For dev servers, sync and backup tools", Available: true}
	}

	journalBytes := uint64(atoiField(f["journal_bytes"]))
	journalCfg := f["journal_cfg"]
	status.Details.JournalMaxUse = journalCfg
	diskTotal := uint64(atoiField(f["disk_total"]))
	journalDetail := ""
	if journalCfg != "" {
		journalDetail = fmt.Sprintf("%s used, limit %s", sizeLabel(journalBytes), journalCfg)
	} else {
		journalDetail = fmt.Sprintf("%s used, up to %s of the disk", sizeLabel(journalBytes), sizeLabel(diskTotal/10))
	}
	if systemd {
		value := "Default"
		if journalCfg != "" {
			value = journalCfg
		}
		status.Actions["log_size"] = QuickActionInfo{Value: value, Detail: journalDetail, Available: true}
	} else {
		status.Actions["log_size"] = QuickActionInfo{Value: "Unavailable", Detail: "Needs systemd-journald", Available: false}
	}

	status.Details.RootFree = sizeLabel(uint64(atoiField(f["disk_free"])))
	status.Details.Cleanup = cleanupItems(f)
	if linux {
		status.Actions["cleanup"] = QuickActionInfo{Value: "Caches, logs, old packages", Detail: "Shows sizes before deleting", Available: true}
	} else {
		status.Actions["cleanup"] = QuickActionInfo{Value: "Unavailable", Detail: "Disk cleanup needs Linux", Available: false}
	}

	status.Details.Hostname = f["hostname"]
	status.Details.Timezone = f["timezone"]
	status.Details.SSHPort = atoiField(f["ssh_port"])
	status.Details.PermitRootLogin = permitRoot
	status.Details.PasswordAuth = passwordAuth
	status.Details.PackageManager = pm
	status.Details.FirewallBackend = backend

	if systemd {
		status.Actions["hostname"] = QuickActionInfo{Value: fallback(f["hostname"], "Unknown"), Detail: "System hostname", Available: true}
		status.Actions["timezone"] = QuickActionInfo{Value: fallback(f["timezone"], "Unknown"), Detail: "System time zone", Available: true}
	} else {
		status.Actions["hostname"] = QuickActionInfo{Value: "Unavailable", Detail: "Needs hostnamectl", Available: false}
		status.Actions["timezone"] = QuickActionInfo{Value: "Unavailable", Detail: "Needs timedatectl", Available: false}
	}

	ntp := strings.ToLower(f["ntp"])
	switch {
	case !systemd || ntp == "":
		status.Actions["ntp"] = QuickActionInfo{Value: "Unavailable", Detail: "Needs timedatectl", Available: false}
	case ntp == "yes":
		status.Actions["ntp"] = QuickActionInfo{Value: "On", Detail: "Clock is synchronized automatically", Enabled: true, Available: true}
	default:
		status.Actions["ntp"] = QuickActionInfo{Value: "Off", Detail: "Clock is not synchronized", Available: true}
	}
}

func cleanupItems(f map[string]string) []CleanupItem {
	items := []CleanupItem{
		{Key: "cache", Label: "Package cache", Detail: "Downloaded package files; re-downloaded if needed", Bytes: uint64(atoiField(f["cache_bytes"]))},
		{Key: "unused", Label: "Unused packages & old kernels", Detail: "apt-get autoremove --purge", Count: atoiField(f["unused_pkgs"])},
		{Key: "journal", Label: "System journal", Detail: "Shrink to the newest 200 MB", Bytes: uint64(atoiField(f["journal_bytes"]))},
		{Key: "rotated", Label: "Rotated log files", Detail: "Old compressed / numbered logs in /var/log", Bytes: uint64(atoiField(f["rotated_bytes"]))},
		{Key: "temp", Label: "Old temporary files", Detail: "Files in /tmp and /var/tmp not used for 7 days", Bytes: uint64(atoiField(f["temp_bytes"]))},
		{Key: "crash", Label: "Crash reports", Detail: "/var/crash", Bytes: uint64(atoiField(f["crash_bytes"]))},
	}
	for i := range items {
		if items[i].Key == "unused" {
			items[i].Human = fmt.Sprintf("%d pkg", items[i].Count)
			continue
		}
		items[i].Human = sizeLabel(items[i].Bytes)
	}
	return items
}

func firewallLabel(name string, on bool) string {
	if on {
		return "On (" + name + ")"
	}
	return "Off (" + name + ")"
}

func firewallDetail(on bool) string {
	if on {
		return "Only allowed ports are reachable"
	}
	return "All ports are reachable"
}

func rootLoginLabel(allowed bool) string {
	if allowed {
		return "Root login allowed"
	}
	return "Root login disabled"
}

func passwordLabel(allowed bool) string {
	if allowed {
		return "Password logins allowed"
	}
	return "Key-based logins only"
}

func atoiField(value string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(value))
	return n
}

func groupDigits(n int) string {
	if n < 0 {
		return "-" + groupDigits(-n)
	}
	raw := strconv.Itoa(n)
	var b strings.Builder
	for i := 0; i < len(raw); i++ {
		if i > 0 && (len(raw)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteByte(raw[i])
	}
	return b.String()
}

func sizeLabel(n uint64) string {
	if n == 0 {
		return "0 B"
	}
	units := []string{"B", "KB", "MB", "GB", "TB"}
	value := float64(n)
	unit := 0
	for value >= 1024 && unit < len(units)-1 {
		value /= 1024
		unit++
	}
	if unit == 0 {
		return fmt.Sprintf("%d B", n)
	}
	return fmt.Sprintf("%.1f %s", value, units[unit])
}

func fallback(value, other string) string {
	if strings.TrimSpace(value) == "" {
		return other
	}
	return value
}

const sudoPreamble = `if [ "$(id -u)" = "0" ]; then SUDO=""; elif command -v sudo >/dev/null 2>&1 && sudo -n true 2>/dev/null; then SUDO="sudo -n"; else echo "This action needs root or passwordless sudo on the server." >&2; exit 77; fi
`

var (
	safeServiceName = regexp.MustCompile(`^[A-Za-z0-9_.@:-]+$`)
	safeHostname    = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,61}[A-Za-z0-9])?$`)
	safeTimezone    = regexp.MustCompile(`^[A-Za-z0-9_+\-/]+$`)
	safeJournalSize = regexp.MustCompile(`^[0-9]+[KMG]?$`)
)

func quickParam(params map[string]string, key string) string {
	if params == nil {
		return ""
	}
	return strings.TrimSpace(params[key])
}

func quickParamInt(params map[string]string, key string) int {
	return atoiField(quickParam(params, key))
}

func quickParamBool(params map[string]string, key string) bool {
	value := strings.ToLower(quickParam(params, key))
	return value == "1" || value == "true" || value == "on" || value == "yes"
}

func RunQuickActionScript(action string, params map[string]string) (string, string, error) {
	switch action {
	case "install_updates":
		script := sudoPreamble + `if command -v apt-get >/dev/null 2>&1; then
$SUDO env DEBIAN_FRONTEND=noninteractive apt-get -y -o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold upgrade
elif command -v dnf >/dev/null 2>&1; then $SUDO dnf -y upgrade
elif command -v yum >/dev/null 2>&1; then $SUDO yum -y update
elif command -v apk >/dev/null 2>&1; then $SUDO apk -U upgrade
else echo "No supported package manager found." >&2; exit 1
fi`
		return script, "Package updates installed", nil

	case "auto_updates":
		enabled := quickParamBool(params, "enabled")
		script := sudoPreamble
		if enabled {
			script += `if command -v apt-get >/dev/null 2>&1; then
$SUDO env DEBIAN_FRONTEND=noninteractive apt-get -y install unattended-upgrades >/dev/null
printf '%s\n' 'APT::Periodic::Update-Package-Lists "1";' 'APT::Periodic::Unattended-Upgrade "1";' > /tmp/daystack-auto-upgrades
$SUDO cp /tmp/daystack-auto-upgrades /etc/apt/apt.conf.d/20auto-upgrades
rm -f /tmp/daystack-auto-upgrades
$SUDO systemctl enable --now unattended-upgrades 2>/dev/null || true
elif command -v dnf >/dev/null 2>&1; then
$SUDO dnf -y install dnf-automatic >/dev/null
$SUDO systemctl enable --now dnf-automatic.timer
else echo "Automatic updates are not available for this package manager." >&2; exit 1
fi
echo 'Automatic updates enabled.'`
			return script, "Automatic updates enabled", nil
		}
		script += `if [ -f /etc/apt/apt.conf.d/20auto-upgrades ]; then
printf '%s\n' 'APT::Periodic::Update-Package-Lists "0";' 'APT::Periodic::Unattended-Upgrade "0";' > /tmp/daystack-auto-upgrades
$SUDO cp /tmp/daystack-auto-upgrades /etc/apt/apt.conf.d/20auto-upgrades
rm -f /tmp/daystack-auto-upgrades
$SUDO systemctl disable --now unattended-upgrades 2>/dev/null || true
fi
if command -v systemctl >/dev/null 2>&1; then $SUDO systemctl disable --now dnf-automatic.timer 2>/dev/null || true; fi
echo 'Automatic updates disabled.'`
		return script, "Automatic updates disabled", nil

	case "restart_services":
		raw := strings.Split(quickParam(params, "services"), ",")
		names := make([]string, 0, len(raw))
		for _, name := range raw {
			name = strings.TrimSpace(name)
			if name == "" {
				continue
			}
			if !safeServiceName.MatchString(name) {
				return "", "", fmt.Errorf("invalid service name %q", name)
			}
			names = append(names, name)
		}
		if len(names) == 0 {
			return "", "", errors.New("select at least one service")
		}
		script := sudoPreamble + "failed=0\n"
		for _, name := range names {
			script += fmt.Sprintf("$SUDO systemctl restart %s || failed=1\n", quote(name))
		}
		script += "exit $failed"
		return script, fmt.Sprintf("Restarted %d service(s)", len(names)), nil

	case "power":
		mode := strings.ToLower(quickParam(params, "mode"))
		command := "systemctl --no-block reboot"
		message := "Reboot requested — this session will disconnect"
		if mode == "shutdown" {
			command = "systemctl --no-block poweroff"
			message = "Shut down requested — this session will disconnect"
		}
		script := sudoPreamble + "$SUDO " + command + "\necho 'Request sent.'"
		return script, message, nil

	case "firewall":
		enabled := quickParamBool(params, "enabled")
		verb := "disable --now"
		label := "Firewall disabled"
		if enabled {
			verb = "enable --now"
			label = "Firewall enabled"
		}
		script := sudoPreamble + `if command -v ufw >/dev/null 2>&1; then
`
		if enabled {
			script += `$SUDO ufw --force enable
`
		} else {
			script += `$SUDO ufw disable
`
		}
		script += `elif command -v firewall-cmd >/dev/null 2>&1; then
$SUDO systemctl ` + verb + ` firewalld
elif command -v nft >/dev/null 2>&1; then
echo "nftables has no service to toggle; add rules with nft." >&2; exit 1
else echo "No supported firewall found." >&2; exit 1
fi
echo '` + label + `.'`
		return script, label, nil

	case "ssh_config":
		permitRoot := "no"
		if quickParamBool(params, "permit_root_login") {
			permitRoot = "yes"
		}
		passwordAuth := "no"
		if quickParamBool(params, "password_auth") {
			passwordAuth = "yes"
		}
		script := sudoPreamble + `drop=/etc/ssh/sshd_config.d/99-daystack.conf
conf=/etc/ssh/sshd_config
$SUDO mkdir -p /etc/ssh/sshd_config.d
printf 'PermitRootLogin ` + permitRoot + `\nPasswordAuthentication ` + passwordAuth + `\n' > /tmp/daystack-sshd.conf
$SUDO cp /tmp/daystack-sshd.conf "$drop"
rm -f /tmp/daystack-sshd.conf
if ! $SUDO grep -qF "Include ` + "$drop" + `" "$conf" 2>/dev/null; then
  tmp=$(mktemp)
  { printf 'Include %s\n' "$drop"; cat "$conf" 2>/dev/null; } > "$tmp"
  $SUDO cp "$tmp" "$conf"
  rm -f "$tmp"
fi
if ! $SUDO sshd -t 2>/tmp/daystack-sshd-test; then
  cat /tmp/daystack-sshd-test >&2
  $SUDO rm -f "$drop" /tmp/daystack-sshd-test
  echo "sshd rejected the configuration; the change was reverted." >&2
  exit 1
fi
rm -f /tmp/daystack-sshd-test
if $SUDO systemctl reload ssh 2>/dev/null; then :; elif $SUDO systemctl reload sshd 2>/dev/null; then :; else $SUDO service ssh reload 2>/dev/null || true; fi
echo 'SSH login policy updated.'`
		return script, "SSH login policy updated", nil

	case "ssh_port":
		port := quickParamInt(params, "port")
		if port < 1 || port > 65535 {
			return "", "", errors.New("SSH port must be between 1 and 65535")
		}
		portText := strconv.Itoa(port)
		script := sudoPreamble + `if command -v ufw >/dev/null 2>&1 && $SUDO ufw status 2>/dev/null | grep -qi active; then
  $SUDO ufw allow ` + portText + `/tcp >/dev/null
fi
if command -v firewall-cmd >/dev/null 2>&1 && $SUDO firewall-cmd --state >/dev/null 2>&1; then
  $SUDO firewall-cmd --permanent --add-port=` + portText + `/tcp >/dev/null
  $SUDO firewall-cmd --reload >/dev/null
fi
drop=/etc/ssh/sshd_config.d/99-daystack.conf
conf=/etc/ssh/sshd_config
$SUDO mkdir -p /etc/ssh/sshd_config.d
if [ -f "$drop" ]; then
  printf 'Port ` + portText + `\n' > /tmp/daystack-sshd-port
  $SUDO sed -i '/^Port /d' "$drop"
  $SUDO tee -a "$drop" < /tmp/daystack-sshd-port >/dev/null
  rm -f /tmp/daystack-sshd-port
else
  printf 'Port ` + portText + `\n' > /tmp/daystack-sshd-port
  $SUDO cp /tmp/daystack-sshd-port "$drop"
  rm -f /tmp/daystack-sshd-port
fi
if ! $SUDO grep -qF "Include $drop" "$conf" 2>/dev/null; then
  tmp=$(mktemp)
  { printf 'Include %s\n' "$drop"; cat "$conf" 2>/dev/null; } > "$tmp"
  $SUDO cp "$tmp" "$conf"
  rm -f "$tmp"
fi
if ! $SUDO sshd -t 2>/tmp/daystack-sshd-test; then
  cat /tmp/daystack-sshd-test >&2
  $SUDO rm -f "$drop" /tmp/daystack-sshd-test
  echo "sshd rejected the configuration; the change was reverted." >&2
  exit 1
fi
rm -f /tmp/daystack-sshd-test
if $SUDO systemctl reload ssh 2>/dev/null; then :; elif $SUDO systemctl reload sshd 2>/dev/null; then :; else $SUDO service ssh reload 2>/dev/null || true; fi
echo 'sshd now listens on port ` + portText + `.'`
		return script, fmt.Sprintf("SSH port changed to %d", port), nil

	case "fail2ban_install":
		script := sudoPreamble + `if command -v apt-get >/dev/null 2>&1; then
$SUDO env DEBIAN_FRONTEND=noninteractive apt-get -y install fail2ban
elif command -v dnf >/dev/null 2>&1; then $SUDO dnf -y install fail2ban
elif command -v yum >/dev/null 2>&1; then $SUDO yum -y install fail2ban
elif command -v apk >/dev/null 2>&1; then $SUDO apk add fail2ban
else echo "No supported package manager found." >&2; exit 1
fi
$SUDO systemctl enable --now fail2ban 2>/dev/null || true
$SUDO fail2ban-client ping 2>/dev/null || true
echo 'fail2ban installed and started.'`
		return script, "fail2ban installed", nil

	case "fail2ban_unban":
		jail := quickParam(params, "jail")
		script := sudoPreamble
		if jail == "" || jail == "all" {
			script += `jails=$($SUDO fail2ban-client status 2>/dev/null | sed -n 's/.*Jail list:[[:space:]]*//p' | tr ',' ' ')
for j in $jails; do $SUDO fail2ban-client set "$j" unbanip --all 2>/dev/null || true; done
echo 'All bans cleared.'`
		} else {
			if !safeServiceName.MatchString(jail) {
				return "", "", fmt.Errorf("invalid jail name %q", jail)
			}
			script += "$SUDO fail2ban-client set " + quote(jail) + " unbanip --all\necho 'Bans cleared for " + jail + ".'"
		}
		return script, "Bans cleared", nil

	case "malware_scan":
		script := sudoPreamble + `if ! command -v rkhunter >/dev/null 2>&1; then
  if command -v apt-get >/dev/null 2>&1; then $SUDO env DEBIAN_FRONTEND=noninteractive apt-get -y install rkhunter
  elif command -v dnf >/dev/null 2>&1; then $SUDO dnf -y install rkhunter
  elif command -v yum >/dev/null 2>&1; then $SUDO yum -y install rkhunter
  elif command -v apk >/dev/null 2>&1; then $SUDO apk add rkhunter
  fi
fi
if ! command -v rkhunter >/dev/null 2>&1; then echo "rkhunter could not be installed." >&2; exit 1; fi
$SUDO rkhunter --update >/dev/null 2>&1 || true
if command -v timeout >/dev/null 2>&1; then
  $SUDO timeout 240 rkhunter --check --sk --nocolors --report-warnings-only
else
  $SUDO rkhunter --check --sk --nocolors --report-warnings-only
fi
code=$?
$SUDO mkdir -p /var/lib/daystack
date -u +%Y-%m-%dT%H:%M:%SZ | $SUDO tee /var/lib/daystack/last-malware-scan >/dev/null
echo "Scan finished with status $code."
exit 0`
		return script, "Malware scan finished", nil

	case "swap_configure":
		sizeMB := quickParamInt(params, "size_mb")
		swappiness := quickParamInt(params, "swappiness")
		if sizeMB < 0 {
			return "", "", errors.New("invalid swap size")
		}
		if swappiness < 0 || swappiness > 100 {
			return "", "", errors.New("swappiness must be between 0 and 100")
		}
		script := sudoPreamble + `swappiness=` + strconv.Itoa(swappiness) + `
printf 'vm.swappiness=%s\n' "$swappiness" > /tmp/daystack-swap.conf
$SUDO cp /tmp/daystack-swap.conf /etc/sysctl.d/99-daystack-swap.conf
rm -f /tmp/daystack-swap.conf
$SUDO sysctl -w "vm.swappiness=$swappiness" >/dev/null
`
		if sizeMB > 0 {
			sizeText := strconv.Itoa(sizeMB)
			script += `size=` + sizeText + `
if [ -f /swapfile ] && swapon --show=NAME --noheadings 2>/dev/null | grep -qx /swapfile; then
  $SUDO swapoff /swapfile
fi
if command -v fallocate >/dev/null 2>&1; then
  $SUDO fallocate -l ${size}M /swapfile 2>/dev/null || $SUDO dd if=/dev/zero of=/swapfile bs=1M count=$size status=none
else
  $SUDO dd if=/dev/zero of=/swapfile bs=1M count=$size status=none
fi
$SUDO chmod 600 /swapfile
$SUDO mkswap /swapfile >/dev/null
$SUDO swapon /swapfile
if ! $SUDO grep -qs '^/swapfile[[:space:]]' /etc/fstab; then
  printf '/swapfile none swap sw 0 0\n' > /tmp/daystack-fstab
  $SUDO tee -a /etc/fstab < /tmp/daystack-fstab >/dev/null
  rm -f /tmp/daystack-fstab
fi
echo "Swap file set to ${size} MB."`
			return script, fmt.Sprintf("Swap set to %d MB", sizeMB), nil
		}
		return script, fmt.Sprintf("Swappiness set to %d", swappiness), nil

	case "oom":
		enabled := quickParamBool(params, "enabled")
		verb := "disable --now"
		label := "Out-of-memory guard disabled"
		script := sudoPreamble
		if enabled {
			verb = "enable --now"
			label = "Out-of-memory guard enabled"
			script += `if ! systemctl list-unit-files --no-legend systemd-oomd.service 2>/dev/null | grep -q .; then
  if command -v apt-get >/dev/null 2>&1; then $SUDO env DEBIAN_FRONTEND=noninteractive apt-get -y install systemd-oomd
  elif command -v dnf >/dev/null 2>&1; then $SUDO dnf -y install systemd-oomd-defaults
  elif command -v yum >/dev/null 2>&1; then $SUDO yum -y install systemd-oomd-defaults
  fi
fi
`
		}
		script += `if systemctl list-unit-files --no-legend systemd-oomd.service 2>/dev/null | grep -q .; then
  $SUDO systemctl ` + verb + ` systemd-oomd
  echo '` + label + `.'
else
  echo "systemd-oomd is not installed." >&2
  exit 1
fi`
		return script, label, nil

	case "network":
		enabled := quickParamBool(params, "enabled")
		if enabled {
			script := sudoPreamble + `$SUDO modprobe tcp_bbr 2>/dev/null || true
printf 'net.core.default_qdisc=fq\nnet.ipv4.tcp_congestion_control=bbr\n' > /tmp/daystack-bbr.conf
$SUDO cp /tmp/daystack-bbr.conf /etc/sysctl.d/99-daystack-bbr.conf
rm -f /tmp/daystack-bbr.conf
$SUDO sysctl -w net.core.default_qdisc=fq >/dev/null
$SUDO sysctl -w net.ipv4.tcp_congestion_control=bbr >/dev/null
$SUDO sysctl net.ipv4.tcp_congestion_control`
			return script, "BBR enabled", nil
		}
		script := sudoPreamble + `$SUDO rm -f /etc/sysctl.d/99-daystack-bbr.conf
printf 'net.core.default_qdisc=fq_codel\nnet.ipv4.tcp_congestion_control=cubic\n' > /tmp/daystack-bbr.conf
$SUDO cp /tmp/daystack-bbr.conf /etc/sysctl.d/99-daystack-bbr.conf
rm -f /tmp/daystack-bbr.conf
$SUDO sysctl -w net.core.default_qdisc=fq_codel >/dev/null
$SUDO sysctl -w net.ipv4.tcp_congestion_control=cubic >/dev/null
$SUDO sysctl net.ipv4.tcp_congestion_control`
		return script, "Standard TCP congestion control restored", nil

	case "open_files":
		limit := quickParamInt(params, "limit")
		if limit < 64 || limit > 1073741824 {
			return "", "", errors.New("invalid open files limit")
		}
		limitText := strconv.Itoa(limit)
		fsMax := limit * 2
		if fsMax < 2097152 {
			fsMax = 2097152
		}
		fsMaxText := strconv.Itoa(fsMax)
		script := sudoPreamble + `printf '* soft nofile ` + limitText + `\n* hard nofile ` + limitText + `\nroot soft nofile ` + limitText + `\nroot hard nofile ` + limitText + `\n' > /tmp/daystack-limits.conf
$SUDO cp /tmp/daystack-limits.conf /etc/security/limits.d/99-daystack.conf
rm -f /tmp/daystack-limits.conf
printf 'fs.file-max=` + fsMaxText + `\n' > /tmp/daystack-files.conf
$SUDO cp /tmp/daystack-files.conf /etc/sysctl.d/99-daystack-files.conf
rm -f /tmp/daystack-files.conf
$SUDO sysctl -w fs.file-max=` + fsMaxText + ` >/dev/null || true
echo 'Open file limit set to ` + limitText + ` per process. New sessions pick it up.'`
		return script, fmt.Sprintf("Open files limit set to %s", groupDigits(limit)), nil

	case "file_watch":
		watches := quickParamInt(params, "watches")
		if watches < 1024 || watches > 1073741824 {
			return "", "", errors.New("invalid file watch limit")
		}
		watchesText := strconv.Itoa(watches)
		script := sudoPreamble + `printf 'fs.inotify.max_user_watches=` + watchesText + `\n' > /tmp/daystack-inotify.conf
$SUDO cp /tmp/daystack-inotify.conf /etc/sysctl.d/99-daystack-inotify.conf
rm -f /tmp/daystack-inotify.conf
$SUDO sysctl -w fs.inotify.max_user_watches=` + watchesText + ` >/dev/null
echo 'File watch limit set to ` + watchesText + `.'`
		return script, fmt.Sprintf("File watch limit set to %s", groupDigits(watches)), nil

	case "cleanup":
		items := strings.Split(quickParam(params, "items"), ",")
		allowed := map[string]bool{"cache": true, "unused": true, "journal": true, "rotated": true, "temp": true, "crash": true}
		selected := map[string]bool{}
		for _, item := range items {
			item = strings.TrimSpace(item)
			if item == "" {
				continue
			}
			if !allowed[item] {
				return "", "", fmt.Errorf("invalid cleanup item %q", item)
			}
			selected[item] = true
		}
		if len(selected) == 0 {
			return "", "", errors.New("select at least one item to clean")
		}
		script := sudoPreamble
		if selected["cache"] {
			script += `if command -v apt-get >/dev/null 2>&1; then $SUDO apt-get clean
elif command -v dnf >/dev/null 2>&1; then $SUDO dnf clean all
fi
`
		}
		if selected["unused"] {
			script += `if command -v apt-get >/dev/null 2>&1; then $SUDO env DEBIAN_FRONTEND=noninteractive apt-get -y autoremove --purge
elif command -v dnf >/dev/null 2>&1; then $SUDO dnf -y autoremove
fi
`
		}
		if selected["journal"] {
			script += `$SUDO journalctl --vacuum-size=200M 2>/dev/null || true
`
		}
		if selected["rotated"] {
			script += `$SUDO find /var/log -xdev -type f \( -name '*.gz' -o -name '*.1' -o -name '*.old' \) -delete 2>/dev/null || true
`
		}
		if selected["temp"] {
			script += `$SUDO find /tmp /var/tmp -xdev -type f -atime +7 -delete 2>/dev/null || true
`
		}
		if selected["crash"] {
			script += `$SUDO rm -rf /var/crash/* 2>/dev/null || true
`
		}
		script += "echo 'Cleanup finished.'"
		return script, fmt.Sprintf("Cleaned %d item(s)", len(selected)), nil

	case "log_size":
		size := strings.TrimSpace(quickParam(params, "size"))
		if size != "" && size != "default" && !safeJournalSize.MatchString(size) {
			return "", "", errors.New("invalid journal size")
		}
		script := sudoPreamble
		if size == "" || size == "default" {
			script += `$SUDO rm -f /etc/systemd/journald.conf.d/99-daystack.conf
echo 'Journal size limit reset to the default.'`
		} else {
			script += `$SUDO mkdir -p /etc/systemd/journald.conf.d
printf '[Journal]\nSystemMaxUse=` + size + `\n' > /tmp/daystack-journal.conf
$SUDO cp /tmp/daystack-journal.conf /etc/systemd/journald.conf.d/99-daystack.conf
rm -f /tmp/daystack-journal.conf
echo 'Journal size limit set to ` + size + `.'`
		}
		script += `
$SUDO systemctl restart systemd-journald 2>/dev/null || true`
		return script, "Journal size limit updated", nil

	case "hostname":
		hostname := quickParam(params, "hostname")
		if !safeHostname.MatchString(hostname) {
			return "", "", errors.New("invalid hostname")
		}
		script := sudoPreamble + "$SUDO hostnamectl set-hostname " + quote(hostname) + "\necho 'Hostname set to " + hostname + ".'"
		return script, "Hostname updated", nil

	case "timezone":
		timezone := quickParam(params, "timezone")
		if !safeTimezone.MatchString(timezone) {
			return "", "", errors.New("invalid time zone")
		}
		script := sudoPreamble + "$SUDO timedatectl set-timezone " + quote(timezone) + "\necho 'Time zone set to " + timezone + ".'"
		return script, "Time zone updated", nil

	case "ntp":
		enabled := quickParamBool(params, "enabled")
		value := "false"
		label := "Automatic clock sync disabled"
		if enabled {
			value = "true"
			label = "Automatic clock sync enabled"
		}
		script := sudoPreamble + "$SUDO timedatectl set-ntp " + value + "\necho '" + label + ".'"
		return script, label, nil
	}
	return "", "", fmt.Errorf("unknown quick action %q", action)
}

func (s *Service) QuickAction(ctx context.Context, serverID, action string, params map[string]string) (QuickActionResult, error) {
	script, message, err := RunQuickActionScript(action, params)
	if err != nil {
		return QuickActionResult{}, err
	}
	run, done, err := s.quickRunner(ctx, serverID)
	if err != nil {
		return QuickActionResult{}, err
	}
	defer done()

	out, code, err := run(script)
	result := QuickActionResult{Output: strings.TrimSpace(out), Message: message, ExitCode: code}
	if err != nil {
		return result, err
	}
	if code != 0 {
		message := result.Output
		if message == "" {
			message = fmt.Sprintf("%s exited with code %d", action, code)
		}
		if len(message) > 4000 {
			message = "…" + message[len(message)-4000:]
		}
		return result, errors.New(message)
	}
	return result, nil
}
