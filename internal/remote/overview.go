package remote

import (
	"context"
	"fmt"
	"os/exec"
	goruntime "runtime"
	"strconv"
	"strings"
)

type DiskInfo struct {
	Filesystem string `json:"filesystem"`
	Mount      string `json:"mount"`
	Size       string `json:"size"`
	Used       string `json:"used"`
	Available  string `json:"available"`
	Percent    string `json:"percent"`
}

type NetInfo struct {
	Name    string `json:"name"`
	Address string `json:"address"`
}

type ServiceInfo struct {
	Name   string `json:"name"`
	Active bool   `json:"active"`
}

type Overview struct {
	Hostname      string        `json:"hostname"`
	OS            string        `json:"os"`
	Kernel        string        `json:"kernel"`
	Arch          string        `json:"arch"`
	Uptime        string        `json:"uptime"`
	Load          string        `json:"load"`
	Cores         string        `json:"cores"`
	CPUModel      string        `json:"cpuModel"`
	CPUPercent    float64       `json:"cpuPercent"`
	MemoryTotal   string        `json:"memoryTotal"`
	MemoryUsed    string        `json:"memoryUsed"`
	MemoryPercent float64       `json:"memoryPercent"`
	SwapTotal     string        `json:"swapTotal"`
	SwapUsed      string        `json:"swapUsed"`
	SwapPercent   float64       `json:"swapPercent"`
	Disks         []DiskInfo    `json:"disks"`
	Network       []NetInfo     `json:"network"`
	Services      []ServiceInfo `json:"services"`
}

const serviceProbe = `for svc in nginx apache2 httpd caddy postgresql mysql mariadb mongod redis-server docker ufw firewalld nftables ssh cron; do systemctl cat "$svc.service" >/dev/null 2>&1 || continue; a=$(systemctl is-active "$svc" 2>/dev/null); printf '%s=%s\n' "$svc" "$a"; done`

func (s *Service) Overview(ctx context.Context, serverID string) (Overview, error) {
	client, err := s.dial(ctx, serverID)
	if err != nil {
		return Overview{}, err
	}
	defer client.Close()

	cmd := func(script string) string {
		out, _, err := runScript(client, script)
		if err != nil {
			return ""
		}
		return strings.TrimSpace(out)
	}

	out := Overview{
		Hostname:   cmd(`hostname`),
		OS:         cmd(`. /etc/os-release 2>/dev/null; printf '%s' "$PRETTY_NAME"`),
		Kernel:     cmd(`uname -r`),
		Arch:       cmd(`uname -m`),
		Uptime:     cmd(`uptime -p 2>/dev/null || uptime`),
		Load:       cmd(`cut -d' ' -f1-3 /proc/loadavg 2>/dev/null`),
		Cores:      cmd(`nproc 2>/dev/null`),
		CPUModel:   cmd(`awk -F: '/model name/{gsub(/^ +/,"",$2); print $2; exit}' /proc/cpuinfo`),
		CPUPercent: parseCPUPercent(cmd(`top -bn1 2>/dev/null | grep -E 'Cpu|CPU' | head -1`)),
	}
	if out.Load == "" {
		out.Load = cmd(`cat /proc/loadavg 2>/dev/null | cut -d' ' -f1-3`)
	}

	memTotal, memUsed, swapTotal, swapUsed := parseFree(cmd(`free -b 2>/dev/null`))
	out.MemoryTotal = humanBytes(memTotal)
	out.MemoryUsed = humanBytes(memUsed)
	out.MemoryPercent = percent(memUsed, memTotal)
	out.SwapTotal = humanBytes(swapTotal)
	out.SwapUsed = humanBytes(swapUsed)
	out.SwapPercent = percent(swapUsed, swapTotal)

	out.Disks = parseDisks(cmd(`df -P -h -x tmpfs -x devtmpfs 2>/dev/null || df -P -h 2>/dev/null`))
	networkOut := cmd(`ip -o -4 addr show 2>/dev/null || ifconfig -a 2>/dev/null`)
	out.Network = parseNetwork(networkOut)
	out.Services = parseServices(cmd(serviceProbe))
	if out.Disks == nil {
		out.Disks = []DiskInfo{}
	}
	if out.Network == nil {
		out.Network = []NetInfo{}
	}
	if out.Services == nil {
		out.Services = []ServiceInfo{}
	}
	return out, nil
}

// LocalOverview inspects the machine daystack is running on.
func (s *Service) LocalOverview() (Overview, error) {
	cmd := func(script string) string {
		out, _ := localShell(script)
		return strings.TrimSpace(out)
	}

	out := Overview{
		Hostname: cmd(`hostname`),
		Kernel:   cmd(`uname -r`),
		Arch:     cmd(`uname -m`),
		Uptime:   cmd(`uptime`),
		Load:     cmd(`cut -d' ' -f1-3 /proc/loadavg 2>/dev/null || sysctl -n vm.loadavg 2>/dev/null`),
		Cores:    cmd(`nproc 2>/dev/null || sysctl -n hw.ncpu 2>/dev/null`),
		CPUModel: cmd(`awk -F: '/model name/{gsub(/^ +/,"",$2); print $2; exit}' /proc/cpuinfo 2>/dev/null || sysctl -n machdep.cpu.brand_string 2>/dev/null`),
	}
	out.Load = strings.Trim(strings.TrimSpace(out.Load), "{}")

	if goruntime.GOOS == "darwin" {
		out.OS = strings.TrimSpace(cmd(`sw_vers -productName 2>/dev/null`) + " " + cmd(`sw_vers -productVersion 2>/dev/null`))
		out.CPUPercent = parseCPUPercent(cmd(`top -l 1 -n 0 2>/dev/null | grep "CPU usage"`))
	} else {
		out.OS = cmd(`. /etc/os-release 2>/dev/null; printf '%s' "$PRETTY_NAME"`)
		out.CPUPercent = parseCPUPercent(cmd(`top -bn1 2>/dev/null | grep -E 'Cpu|CPU' | head -1`))
	}

	memTotal, memUsed, swapTotal, swapUsed := parseFree(cmd(`free -b 2>/dev/null`))
	if memTotal == 0 && goruntime.GOOS == "darwin" {
		if n, err := strconv.ParseUint(strings.TrimSpace(cmd(`sysctl -n hw.memsize 2>/dev/null`)), 10, 64); err == nil {
			memTotal = n
		}
		memUsed = parseVMStat(cmd(`vm_stat 2>/dev/null`), memTotal)
		swapTotal, swapUsed = parseSwapUsage(cmd(`sysctl -n vm.swapusage 2>/dev/null`))
	}
	out.MemoryTotal = humanBytes(memTotal)
	out.MemoryUsed = humanBytes(memUsed)
	out.MemoryPercent = percent(memUsed, memTotal)
	out.SwapTotal = humanBytes(swapTotal)
	out.SwapUsed = humanBytes(swapUsed)
	out.SwapPercent = percent(swapUsed, swapTotal)

	out.Disks = parseDisks(cmd(`df -P -h 2>/dev/null`))
	out.Network = parseNetwork(cmd(`ip -o -4 addr show 2>/dev/null || ifconfig -a 2>/dev/null`))
	out.Services = parseServices(cmd(serviceProbe))
	if out.Disks == nil {
		out.Disks = []DiskInfo{}
	}
	if out.Network == nil {
		out.Network = []NetInfo{}
	}
	if out.Services == nil {
		out.Services = []ServiceInfo{}
	}
	return out, nil
}

func localShell(script string) (string, int) {
	var command *exec.Cmd
	if goruntime.GOOS == "windows" {
		command = exec.Command("cmd", "/C", script)
	} else {
		command = exec.Command("sh", "-c", script)
	}
	out, err := command.CombinedOutput()
	code := 0
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			code = exitErr.ExitCode()
		} else {
			code = -1
		}
	}
	return string(out), code
}

func humanBytes(n uint64) string {
	if n == 0 {
		return "—"
	}
	units := []string{"B", "KiB", "MiB", "GiB", "TiB"}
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

func percent(used, total uint64) float64 {
	if total == 0 {
		return 0
	}
	return float64(used) / float64(total) * 100
}

func parseFree(out string) (memTotal, memUsed, swapTotal, swapUsed uint64) {
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		total, err1 := strconv.ParseUint(fields[1], 10, 64)
		used, err2 := strconv.ParseUint(fields[2], 10, 64)
		if err1 != nil || err2 != nil {
			continue
		}
		switch strings.TrimSuffix(fields[0], ":") {
		case "Mem":
			memTotal, memUsed = total, used
		case "Swap":
			swapTotal, swapUsed = total, used
		}
	}
	return
}

func parseVMStat(out string, total uint64) uint64 {
	pageSize := uint64(4096)
	pages := map[string]uint64{}
	for _, line := range strings.Split(out, "\n") {
		if i := strings.Index(line, "page size of"); i >= 0 {
			fields := strings.Fields(line[i+len("page size of"):])
			if len(fields) > 0 {
				pageSize, _ = strconv.ParseUint(fields[0], 10, 64)
			}
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		n, err := strconv.ParseUint(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(value), ".")), 10, 64)
		if err == nil {
			pages[key] = n
		}
	}
	free := (pages["Pages free"] + pages["Pages inactive"] + pages["Pages speculative"]) * pageSize
	if free >= total {
		return 0
	}
	return total - free
}

func parseSwapUsage(out string) (total, used uint64) {
	fields := strings.Fields(out)
	for i := 0; i+2 < len(fields); i += 3 {
		key := strings.TrimSuffix(fields[i], "=")
		value := strings.TrimSuffix(fields[i+2], "=")
		switch key {
		case "total":
			total = parseSize(value)
		case "used":
			used = parseSize(value)
		}
	}
	return
}

func parseSize(value string) uint64 {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	multiplier := uint64(1)
	switch value[len(value)-1] {
	case 'K', 'k':
		multiplier = 1024
		value = value[:len(value)-1]
	case 'M', 'm':
		multiplier = 1024 * 1024
		value = value[:len(value)-1]
	case 'G', 'g':
		multiplier = 1024 * 1024 * 1024
		value = value[:len(value)-1]
	case 'T', 't':
		multiplier = 1024 * 1024 * 1024 * 1024
		value = value[:len(value)-1]
	}
	if f, err := strconv.ParseFloat(value, 64); err == nil {
		return uint64(f) * multiplier
	}
	return 0
}

func parseDisks(out string) []DiskInfo {
	disks := []DiskInfo{}
	for i, line := range strings.Split(out, "\n") {
		if i == 0 {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 6 {
			continue
		}
		disks = append(disks, DiskInfo{
			Filesystem: fields[0],
			Size:       fields[1],
			Used:       fields[2],
			Available:  fields[3],
			Percent:    fields[4],
			Mount:      strings.Join(fields[5:], " "),
		})
	}
	return disks
}

func parseNetwork(out string) []NetInfo {
	networks := []NetInfo{}
	if strings.Contains(out, " inet ") {
		// ip -o -4 addr show: "2: eth0    inet 10.0.0.2/24 brd ..."
		for _, line := range strings.Split(out, "\n") {
			fields := strings.Fields(line)
			if len(fields) >= 4 && fields[2] == "inet" {
				networks = append(networks, NetInfo{
					Name:    strings.TrimSuffix(fields[1], ":"),
					Address: fields[3],
				})
			}
		}
		if len(networks) > 0 {
			return networks
		}
	}

	// ifconfig -a: interface line at column zero, inet on indented lines.
	iface := ""
	for _, line := range strings.Split(out, "\n") {
		if line == "" {
			continue
		}
		if line[0] != ' ' && line[0] != '\t' {
			if idx := strings.Index(line, ":"); idx > 0 {
				iface = line[:idx]
			}
			continue
		}
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "inet ") {
			fields := strings.Fields(trimmed)
			if len(fields) >= 2 {
				networks = append(networks, NetInfo{Name: iface, Address: fields[1]})
			}
		}
	}
	return networks
}

func parseCPUPercent(out string) float64 {
	for _, line := range strings.Split(out, "\n") {
		if !strings.Contains(strings.ToLower(line), "cpu") {
			continue
		}
		fields := strings.FieldsFunc(line, func(r rune) bool {
			return r == ' ' || r == '\t' || r == ','
		})
		for i, field := range fields {
			key := strings.ToLower(strings.TrimSuffix(field, "%"))
			if key != "id" && key != "idle" {
				continue
			}
			if i == 0 {
				continue
			}
			value, err := strconv.ParseFloat(strings.TrimSuffix(fields[i-1], "%"), 64)
			if err != nil {
				continue
			}
			if value > 100 {
				value = 100
			}
			if value < 0 {
				value = 0
			}
			return 100 - value
		}
	}
	return 0
}

func parseServices(out string) []ServiceInfo {
	services := []ServiceInfo{}
	for _, line := range strings.Split(out, "\n") {
		name, status, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok || name == "" {
			continue
		}
		services = append(services, ServiceInfo{Name: name, Active: status == "active"})
	}
	return services
}
