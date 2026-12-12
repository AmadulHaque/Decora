package remote

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type ProcessInfo struct {
	PID     int     `json:"pid"`
	User    string  `json:"user"`
	CPU     float64 `json:"cpu"`
	Mem     float64 `json:"mem"`
	RSS     string  `json:"rss"`
	Uptime  string  `json:"uptime"`
	Name    string  `json:"name"`
	Command string  `json:"command"`
	Kernel  bool    `json:"kernel"`
}

type ProcessesStatus struct {
	Processes []ProcessInfo `json:"processes"`
	Total     int           `json:"total"`
	Load      string        `json:"load"`
}

type SystemService struct {
	Name        string `json:"name"`
	Unit        string `json:"unit"`
	State       string `json:"state"`
	Active      bool   `json:"active"`
	Failed      bool   `json:"failed"`
	Boot        string `json:"boot"`
	Description string `json:"description"`
}

type ServicesStatus struct {
	Services []SystemService `json:"services"`
	Failed   int             `json:"failed"`
}

type ListeningPortInfo struct {
	Proto   string `json:"proto"`
	Port    int    `json:"port"`
	Address string `json:"address"`
	Process string `json:"process"`
	PID     int    `json:"pid"`
}

const processesScript = `
printf 'LOAD\t%s\n' "$(cat /proc/loadavg 2>/dev/null)"
ps -eo pid=,user:32=,pcpu=,pmem=,rss=,etimes=,comm=,args= --sort=-pcpu 2>/dev/null | awk '{pid=$1; user=$2; cpu=$3; mem=$4; rss=$5; up=$6; comm=$7; $1=$2=$3=$4=$5=$6=$7=""; sub(/^[ \t]+/,""); printf "PROC\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n", pid, user, cpu, mem, rss, up, comm, $0}'
`

const servicesScript = `
printf 'FAILED\t%s\n' "$(systemctl list-units --type=service --state=failed --no-legend --plain --no-pager 2>/dev/null | wc -l | tr -d ' ')"
systemctl list-unit-files --type=service --no-legend --plain --no-pager 2>/dev/null | while read -r unit state rest; do
  case "$unit" in UNIT|UNIT\ FILE|\#*) continue ;; esac
  printf 'FILE\t%s\t%s\n' "$unit" "$state"
done
systemctl list-units --type=service --all --no-legend --plain --no-pager 2>/dev/null | while read -r unit load active sub rest; do
  case "$unit" in UNIT|*"LOAD"*) continue ;; esac
  printf 'UNIT\t%s\t%s\t%s\t%s\n' "$unit" "$active" "$sub" "$rest"
done
`

var portProcessRe = regexp.MustCompile(`\("([^"]+)",pid=(\d+)`)

func (s *Service) ProcessesStatus(ctx context.Context, serverID string) (ProcessesStatus, error) {
	out, _, err := s.run(ctx, serverID, processesScript)
	if err != nil {
		return ProcessesStatus{}, err
	}
	return parseProcessesStatus(out), nil
}

func parseProcessesStatus(out string) ProcessesStatus {
	status := ProcessesStatus{Processes: []ProcessInfo{}}
	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimRight(raw, "\r")
		switch {
		case strings.HasPrefix(line, "LOAD\t"):
			fields := strings.Fields(strings.TrimPrefix(line, "LOAD\t"))
			if len(fields) >= 4 {
				status.Load = strings.Join(fields[:3], " ")
				if _, total, ok := strings.Cut(fields[3], "/"); ok {
					if value, err := strconv.Atoi(total); err == nil {
						status.Total = value
					}
				}
			}
		case strings.HasPrefix(line, "PROC\t"):
			fields := strings.SplitN(line, "\t", 9)
			if len(fields) < 9 {
				continue
			}
			pid, err := strconv.Atoi(strings.TrimSpace(fields[1]))
			if err != nil {
				continue
			}
			cpu, _ := strconv.ParseFloat(strings.TrimSpace(fields[3]), 64)
			mem, _ := strconv.ParseFloat(strings.TrimSpace(fields[4]), 64)
			rssKB, _ := strconv.ParseUint(strings.TrimSpace(fields[5]), 10, 64)
			upSeconds, _ := strconv.Atoi(strings.TrimSpace(fields[6]))
			name := strings.TrimSpace(fields[7])
			command := strings.TrimSpace(fields[8])
			if command == "" {
				command = name
			}
			status.Processes = append(status.Processes, ProcessInfo{
				PID:     pid,
				User:    strings.TrimSpace(fields[2]),
				CPU:     cpu,
				Mem:     mem,
				RSS:     formatProcessRSS(rssKB),
				Uptime:  formatProcessDuration(upSeconds),
				Name:    name,
				Command: command,
				Kernel:  strings.HasPrefix(command, "[") || strings.HasPrefix(name, "["),
			})
		}
	}
	if len(status.Processes) == 0 {
		status.Processes = []ProcessInfo{}
	}
	sort.SliceStable(status.Processes, func(i, j int) bool {
		if status.Processes[i].CPU == status.Processes[j].CPU {
			return status.Processes[i].PID < status.Processes[j].PID
		}
		return status.Processes[i].CPU > status.Processes[j].CPU
	})
	if status.Total == 0 {
		status.Total = len(status.Processes)
	}
	return status
}

func formatProcessDuration(seconds int) string {
	if seconds < 0 {
		return "—"
	}
	days := seconds / 86400
	hours := (seconds % 86400) / 3600
	minutes := (seconds % 3600) / 60
	secs := seconds % 60
	switch {
	case days > 0:
		return fmt.Sprintf("%dd %dh", days, hours)
	case hours > 0:
		return fmt.Sprintf("%dh %dm", hours, minutes)
	case minutes > 0:
		return fmt.Sprintf("%dm %ds", minutes, secs)
	default:
		return fmt.Sprintf("%ds", secs)
	}
}

func formatProcessRSS(kb uint64) string {
	bytes := float64(kb) * 1024
	switch {
	case bytes >= 1024*1024*1024:
		return fmt.Sprintf("%.1f GB", bytes/(1024*1024*1024))
	case bytes >= 1024*1024:
		return fmt.Sprintf("%.1f MB", bytes/(1024*1024))
	default:
		return fmt.Sprintf("%.0f KB", bytes/1024)
	}
}

func (s *Service) ProcessDetails(ctx context.Context, serverID string, pid int) (string, error) {
	if pid <= 1 {
		return "", errors.New("invalid process id")
	}
	script := sudoMaybePreamble + "ps -p " + strconv.Itoa(pid) + " -o pid,ppid,user,group,stat,pcpu,pmem,rss,vsz,etime,comm,args --no-headers 2>&1"
	out, _, err := s.run(ctx, serverID, script)
	if err != nil {
		return "", err
	}
	out = strings.TrimSpace(out)
	if out == "" {
		return "No such process.", nil
	}
	return out, nil
}

func (s *Service) ProcessAction(ctx context.Context, serverID string, pid int, action string) (SystemActionResult, error) {
	if pid <= 1 {
		return SystemActionResult{}, errors.New("invalid process id")
	}
	signal := map[string]string{"term": "TERM", "kill": "KILL", "stop": "STOP", "cont": "CONT"}[strings.ToLower(strings.TrimSpace(action))]
	if signal == "" {
		return SystemActionResult{}, fmt.Errorf("unknown process action %q", action)
	}
	script := sudoPreamble + "$SUDO kill -" + signal + " " + strconv.Itoa(pid) + "\necho " + quote("Sent "+signal+" to process "+strconv.Itoa(pid))
	return s.runSystemAction(ctx, serverID, script, strings.ToUpper(signal)+" sent to process "+strconv.Itoa(pid))
}

func (s *Service) ServicesStatus(ctx context.Context, serverID string) (ServicesStatus, error) {
	out, _, err := s.run(ctx, serverID, servicesScript)
	if err != nil {
		return ServicesStatus{}, err
	}
	return parseServicesStatus(out), nil
}

func parseServicesStatus(out string) ServicesStatus {
	boot := map[string]string{}
	units := map[string]SystemService{}
	failed := 0
	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimRight(raw, "\r")
		switch {
		case strings.HasPrefix(line, "FAILED\t"):
			if value, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "FAILED\t"))); err == nil {
				failed = value
			}
		case strings.HasPrefix(line, "FILE\t"):
			fields := strings.Split(line, "\t")
			if len(fields) >= 3 {
				boot[fields[1]] = fields[2]
			}
		case strings.HasPrefix(line, "UNIT\t"):
			fields := strings.SplitN(line, "\t", 5)
			if len(fields) < 5 {
				continue
			}
			unit := fields[1]
			active := strings.TrimSpace(fields[2])
			sub := strings.TrimSpace(fields[3])
			units[unit] = SystemService{
				Unit:        unit,
				Name:        strings.TrimSuffix(unit, ".service"),
				Active:      active == "active",
				Failed:      active == "failed" || sub == "failed",
				State:       sub,
				Description: strings.TrimSpace(fields[4]),
			}
		}
	}
	status := ServicesStatus{Services: []SystemService{}, Failed: failed}
	seen := map[string]bool{}
	for unit, entry := range units {
		seen[unit] = true
		entry.Boot = normalizeBootState(boot[unit])
		if entry.Description == "" {
			entry.Description = unit
		}
		if entry.State == "" {
			entry.State = "unknown"
		}
		status.Services = append(status.Services, entry)
	}
	for unit, state := range boot {
		if seen[unit] {
			continue
		}
		status.Services = append(status.Services, SystemService{
			Unit:        unit,
			Name:        strings.TrimSuffix(unit, ".service"),
			State:       "dead",
			Boot:        normalizeBootState(state),
			Description: unit,
		})
	}
	sort.SliceStable(status.Services, func(i, j int) bool {
		return status.Services[i].Name < status.Services[j].Name
	})
	if status.Failed == 0 {
		for _, service := range status.Services {
			if service.Failed {
				status.Failed++
			}
		}
	}
	return status
}

func normalizeBootState(state string) string {
	state = strings.TrimSpace(state)
	switch state {
	case "":
		return "—"
	case "enabled-runtime", "enabled":
		return "enabled"
	case "generated", "indirect", "alias", "transient":
		return "static"
	default:
		return state
	}
}

func (s *Service) ServiceAction(ctx context.Context, serverID, name, action string) (SystemActionResult, error) {
	name = strings.TrimSpace(name)
	action = strings.ToLower(strings.TrimSpace(action))
	switch action {
	case "start", "stop", "restart", "reload", "enable", "disable":
		script, message, err := serviceControlScript(action, name)
		if err != nil {
			return SystemActionResult{}, err
		}
		return s.runSystemAction(ctx, serverID, script, message)
	case "status", "logs", "unit":
		if !safeServiceName.MatchString(name) {
			return SystemActionResult{}, fmt.Errorf("invalid service name %q", name)
		}
		var script string
		switch action {
		case "status":
			script = sudoMaybePreamble + "systemctl status " + quote(name) + " --no-pager -l 2>&1 | head -100"
		case "logs":
			script = sudoMaybePreamble + "journalctl -u " + quote(name) + " -n 300 --no-pager 2>&1 | tail -n 300"
		case "unit":
			script = sudoMaybePreamble + "systemctl cat " + quote(name) + " 2>&1"
		}
		out, _, err := s.run(ctx, serverID, script)
		if err != nil {
			return SystemActionResult{}, err
		}
		out = strings.TrimSpace(out)
		if out == "" {
			out = "No output."
		}
		return SystemActionResult{Output: out, Message: "Service " + action, ExitCode: 0}, nil
	default:
		return SystemActionResult{}, fmt.Errorf("unknown service action %q", action)
	}
}

const listeningPortsScript = sudoMaybePreamble + `if command -v ss >/dev/null 2>&1; then
  $SUDO ss -tulnp 2>/dev/null
elif command -v netstat >/dev/null 2>&1; then
  $SUDO netstat -tulnp 2>/dev/null
fi
`

func (s *Service) ListeningPorts(ctx context.Context, serverID string) ([]ListeningPortInfo, error) {
	out, _, err := s.run(ctx, serverID, listeningPortsScript)
	if err != nil {
		return nil, err
	}
	return parseListeningPortInfos(out), nil
}

func parseListeningPortInfos(out string) []ListeningPortInfo {
	ports := []ListeningPortInfo{}
	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimSpace(strings.TrimRight(raw, "\r"))
		if line == "" || line == "BEGIN" {
			continue
		}
		if strings.HasPrefix(line, "Netid") || strings.HasPrefix(line, "State") || strings.HasPrefix(line, "Proto") || strings.HasPrefix(line, "Active") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		proto := fields[0]
		var local, process string
		if fields[1] == "LISTEN" || fields[1] == "UNCONN" {
			if len(fields) < 5 {
				continue
			}
			local = fields[4]
			if len(fields) > 6 {
				process = strings.Join(fields[6:], " ")
			}
		} else {
			local = fields[3]
			process = fields[len(fields)-1]
		}
		index := strings.LastIndex(local, ":")
		if index < 0 {
			continue
		}
		port, err := strconv.Atoi(local[index+1:])
		if err != nil || port < 0 || port > 65535 {
			continue
		}
		entry := ListeningPortInfo{Proto: proto, Port: port, Address: local[:index]}
		if match := portProcessRe.FindStringSubmatch(process); len(match) == 3 {
			entry.Process = match[1]
			entry.PID, _ = strconv.Atoi(match[2])
		} else if slash := strings.Index(process, "/"); slash > 0 {
			entry.PID, _ = strconv.Atoi(process[:slash])
			entry.Process = process[slash+1:]
		}
		ports = append(ports, entry)
	}
	sort.SliceStable(ports, func(i, j int) bool {
		if ports[i].Port == ports[j].Port {
			return ports[i].Proto < ports[j].Proto
		}
		return ports[i].Port < ports[j].Port
	})
	return ports
}
