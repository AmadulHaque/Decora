package remote

import (
	"context"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type StorageEntry struct {
	Name      string  `json:"name"`
	Path      string  `json:"path"`
	Kind      string  `json:"kind"`
	SizeBytes uint64  `json:"sizeBytes"`
	Human     string  `json:"human"`
	Percent   float64 `json:"percent"`
	Reason    string  `json:"reason"`
	Protected bool    `json:"protected"`
	Deletable bool    `json:"deletable"`
}

type StorageCrumb struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

type StorageDetail struct {
	Mount          string         `json:"mount"`
	Path           string         `json:"path"`
	Parent         string         `json:"parent"`
	Crumbs         []StorageCrumb `json:"crumbs"`
	Entries        []StorageEntry `json:"entries"`
	TotalBytes     uint64         `json:"totalBytes"`
	TotalHuman     string         `json:"totalHuman"`
	Filesystem     string         `json:"filesystem"`
	MountSize      string         `json:"mountSize"`
	MountUsed      string         `json:"mountUsed"`
	MountAvailable string         `json:"mountAvailable"`
	MountPercent   string         `json:"mountPercent"`
	ScannedAt      string         `json:"scannedAt"`
	Warning        string         `json:"warning"`
}

type StorageDeleteResult struct {
	Deleted []string `json:"deleted"`
	Failed  []string `json:"failed"`
	Message string   `json:"message"`
}

type HealthProcess struct {
	PID     int     `json:"pid"`
	User    string  `json:"user"`
	CPU     float64 `json:"cpu"`
	Mem     float64 `json:"mem"`
	RSS     string  `json:"rss"`
	Name    string  `json:"name"`
	Command string  `json:"command"`
}

type HealthAlert struct {
	Resource string `json:"resource"`
	Severity string `json:"severity"`
	Title    string `json:"title"`
	Detail   string `json:"detail"`
}

type HealthDetail struct {
	SampledAt       string          `json:"sampledAt"`
	Uptime          string          `json:"uptime"`
	Cores           string          `json:"cores"`
	CPUModel        string          `json:"cpuModel"`
	Load            string          `json:"load"`
	CPUPercent      float64         `json:"cpuPercent"`
	MemoryTotal     string          `json:"memoryTotal"`
	MemoryUsed      string          `json:"memoryUsed"`
	MemoryAvailable string          `json:"memoryAvailable"`
	MemoryPercent   float64         `json:"memoryPercent"`
	SwapTotal       string          `json:"swapTotal"`
	SwapUsed        string          `json:"swapUsed"`
	SwapPercent     float64         `json:"swapPercent"`
	Swappiness      int             `json:"swappiness"`
	ProcessCount    int             `json:"processCount"`
	TopCPU          []HealthProcess `json:"topCpu"`
	TopMemory       []HealthProcess `json:"topMemory"`
	Alerts          []HealthAlert   `json:"alerts"`
}

var storagePathRe = regexp.MustCompile(`^[A-Za-z0-9._@+ /-]+$`)

const storageDetailScript = `
TARGET=__TARGET__
MOUNT=__MOUNT__
printf 'FILESYSTEM\t%s\n' "$(df -Pk -- "$MOUNT" 2>/dev/null | awk 'NR==2{print $1}')"
printf 'DF\t%s\n' "$(df -Pk -- "$MOUNT" 2>/dev/null | awk 'NR==2{print $2"\t"$3"\t"$4"\t"$5}')"
printf 'PATH\t%s\n' "$TARGET"
if [ ! -d "$TARGET" ]; then
  printf 'ERROR\tThis folder could not be opened or does not exist.\n'
  exit 0
fi
find "$TARGET" -mindepth 1 -maxdepth 1 -print 2>/dev/null | head -n 300 | while IFS= read -r p; do
  [ -e "$p" ] || [ -L "$p" ] || continue
  if [ -L "$p" ]; then
    printf 'ENTRY\t0\tlink\t%s\n' "$p"
  elif [ -d "$p" ]; then
    kb=$(du -sk -- "$p" 2>/dev/null | awk 'NR==1{print $1}')
    b=$(( ${kb:-0} * 1024 ))
    printf 'ENTRY\t%s\tfolder\t%s\n' "$b" "$p"
  elif [ -f "$p" ]; then
    b=$(stat -c %s -- "$p" 2>/dev/null || stat -f %z -- "$p" 2>/dev/null || echo 0)
    printf 'ENTRY\t%s\tfile\t%s\n' "$b" "$p"
  fi
done
`

const healthDetailScript = `
printf 'UPTIME\t%s\n' "$(uptime -p 2>/dev/null || uptime 2>/dev/null)"
printf 'CORES\t%s\n' "$(nproc 2>/dev/null || sysctl -n hw.ncpu 2>/dev/null)"
printf 'CPU_MODEL\t%s\n' "$(awk -F: '/model name/{gsub(/^ +/,"",$2); print $2; exit}' /proc/cpuinfo 2>/dev/null || sysctl -n machdep.cpu.brand_string 2>/dev/null)"
printf 'CPU\t%s\n' "$(top -bn1 2>/dev/null | grep -E 'Cpu|CPU' | head -1 || true)"
if [ -z "$(top -bn1 2>/dev/null | grep -E 'Cpu|CPU' | head -1)" ]; then
  printf 'CPU_MAC\t%s\n' "$(top -l 1 -n 0 2>/dev/null | grep 'CPU usage' | head -1)"
fi
printf 'LOAD\t%s\n' "$(cut -d' ' -f1-3 /proc/loadavg 2>/dev/null || sysctl -n vm.loadavg 2>/dev/null)"
printf 'MEM\t%s\n' "$(free -b 2>/dev/null | awk '/^Mem:/{print $2"\t"$3"\t"$4"\t"$7}')"
printf 'SWAP\t%s\n' "$(free -b 2>/dev/null | awk '/^Swap:/{print $2"\t"$3}')"
printf 'SWAPPINESS\t%s\n' "$(cat /proc/sys/vm/swappiness 2>/dev/null)"
printf 'PROC_TOTAL\t%s\n' "$(ps -e 2>/dev/null | wc -l | tr -d ' ')"
{ ps -eo pid=,user=,pcpu=,pmem=,rss=,comm=,args= 2>/dev/null || ps -axo pid=,user=,%cpu=,%mem=,rss=,comm=,args= 2>/dev/null; } | while IFS= read -r line; do
  [ -n "$line" ] && printf 'PROC\t%s\n' "$line"
done
`

func (s *Service) detailShell(ctx context.Context, serverID, script string) (string, error) {
	run, done, err := s.quickRunner(ctx, serverID)
	if err != nil {
		return "", err
	}
	defer done()
	out, _, runErr := run(script)
	if runErr != nil && strings.TrimSpace(out) == "" {
		return "", runErr
	}
	return out, nil
}

func quickRunnerFor(string, context.Context) (func(string) (string, int, error), func(), error) {
	return nil, nil, fmt.Errorf("unused")
}

func cleanStorageTarget(mount, target string) (string, string, error) {
	cleanMount := strings.TrimSpace(mount)
	if cleanMount == "" {
		cleanMount = "/"
	}
	if !strings.HasPrefix(cleanMount, "/") || strings.Contains(cleanMount, "..") || strings.ContainsAny(cleanMount, "\x00\n\r\t") {
		return "", "", fmt.Errorf("invalid mount path")
	}
	cleanMount = path.Clean(cleanMount)
	if !storagePathRe.MatchString(cleanMount) {
		return "", "", fmt.Errorf("mount path contains unsupported characters")
	}
	cleanTarget := strings.TrimSpace(target)
	if cleanTarget == "" {
		cleanTarget = cleanMount
	}
	if !strings.HasPrefix(cleanTarget, "/") || strings.Contains(cleanTarget, "..") || strings.ContainsAny(cleanTarget, "\x00\n\r\t") {
		return "", "", fmt.Errorf("invalid folder path")
	}
	cleanTarget = path.Clean(cleanTarget)
	if !storagePathRe.MatchString(cleanTarget) {
		return "", "", fmt.Errorf("folder path contains unsupported characters")
	}
	if cleanMount == "/" {
		if !strings.HasPrefix(cleanTarget, "/") {
			return "", "", fmt.Errorf("folder must be inside the mount")
		}
	} else if cleanTarget != cleanMount && !strings.HasPrefix(cleanTarget, cleanMount+"/") {
		return "", "", fmt.Errorf("folder must be inside the selected mount")
	}
	return cleanMount, cleanTarget, nil
}

func storageProtected(mount, target string) bool {
	if target == "/" || target == path.Clean(mount) {
		return true
	}
	protectedPrefixes := []string{"/etc", "/usr", "/bin", "/sbin", "/lib", "/lib64", "/boot", "/proc", "/sys", "/dev", "/var/lib"}
	for _, prefix := range protectedPrefixes {
		if target == prefix || strings.HasPrefix(target, prefix+"/") {
			return true
		}
	}
	protectedExact := map[string]bool{"/var": true, "/home": true, "/root": true, "/opt": true, "/srv": true, "/tmp": false, "/": true}
	if protectedExact[target] {
		return true
	}
	return false
}

func storageReason(mount, target, kind string) string {
	lower := strings.ToLower(target)
	base := strings.ToLower(path.Base(target))
	has := func(parts ...string) bool {
		for _, part := range parts {
			if strings.Contains(lower, part) {
				return true
			}
		}
		return false
	}
	switch {
	case has("/var/log/") || strings.HasSuffix(base, ".log") || base == "log":
		return "Logs — rotate or trim old entries"
	case has("/var/cache/") || strings.Contains(base, "cache"):
		return "Caches — regenerated on demand"
	case target == "/tmp" || target == "/var/tmp" || has("/var/tmp/"):
		return "Temporary files — safe to remove when unused"
	case has("/var/lib/docker", "/var/lib/containers", "containerd"):
		return "Container data — images, layers and volumes"
	case has("/var/lib/postgresql", "/var/lib/mysql", "/var/lib/mongodb", "/var/lib/redis"):
		return "Database data — back up before changes"
	case target == "/etc" || strings.HasPrefix(target, "/etc/"):
		return "System configuration — protected"
	case target == "/usr" || strings.HasPrefix(target, "/usr/") || target == "/lib" || strings.HasPrefix(target, "/lib/"):
		return "System packages and libraries — protected"
	case target == "/var/lib" || strings.HasPrefix(target, "/var/lib/"):
		return "System service data — protected"
	case has("/var/backups", "/backup"):
		return "Backups — review retention before deleting"
	case has("/var/www", "/srv/www", "/htdocs"):
		return "Website and application files"
	case target == "/home" || strings.HasPrefix(target, "/home/") || target == "/root" || strings.HasPrefix(target, "/root/"):
		return "User files — review before deleting"
	case target == "/opt" || strings.HasPrefix(target, "/opt/") || target == "/srv" || strings.HasPrefix(target, "/srv/"):
		return "Application files"
	case has("/var/spool"):
		return "Mail and print spool data"
	case has("/tmp/"):
		return "Temporary files"
	case kind == "link":
		return "Symbolic link — removing it leaves the target intact"
	case kind == "folder":
		return "Folder data — open to review contents before deleting"
	}
	switch {
	case strings.HasSuffix(base, ".log"):
		return "Log file"
	case strings.HasSuffix(base, ".gz"), strings.HasSuffix(base, ".zip"), strings.HasSuffix(base, ".tar"), strings.HasSuffix(base, ".tgz"), strings.HasSuffix(base, ".zst"), strings.HasSuffix(base, ".xz"):
		return "Archive or compressed data"
	case strings.HasSuffix(base, ".sql"), strings.HasSuffix(base, ".db"), strings.HasSuffix(base, ".sqlite"), strings.HasSuffix(base, ".sqlite3"):
		return "Database dump or database file"
	case strings.HasSuffix(base, ".jpg"), strings.HasSuffix(base, ".jpeg"), strings.HasSuffix(base, ".png"), strings.HasSuffix(base, ".webp"), strings.HasSuffix(base, ".gif"):
		return "Image files"
	case strings.HasSuffix(base, ".mp4"), strings.HasSuffix(base, ".mov"), strings.HasSuffix(base, ".mkv"), strings.HasSuffix(base, ".webm"):
		return "Media files"
	case strings.HasSuffix(base, ".env"), strings.HasSuffix(base, ".conf"), strings.HasSuffix(base, ".yml"), strings.HasSuffix(base, ".yaml"), strings.HasSuffix(base, ".json"), strings.HasSuffix(base, ".ini"):
		return "Configuration or structured data"
	case kind == "file":
		return "File data — review before deleting"
	}
	return "Folder data"
}

func storageCrumbs(mount, target string) []StorageCrumb {
	crumbs := []StorageCrumb{{Name: mount, Path: mount}}
	if target == mount {
		return crumbs
	}
	rel := strings.TrimPrefix(target, strings.TrimSuffix(mount, "/")+"/")
	parts := strings.Split(rel, "/")
	current := mount
	for _, part := range parts {
		if part == "" {
			continue
		}
		if current == "/" {
			current = "/" + part
		} else {
			current = current + "/" + part
		}
		crumbs = append(crumbs, StorageCrumb{Name: part, Path: current})
	}
	return crumbs
}

func parseStorageDetail(out, mount, target string) StorageDetail {
	detail := StorageDetail{
		Mount:          mount,
		Path:           target,
		Crumbs:         storageCrumbs(mount, target),
		Entries:        []StorageEntry{},
		ScannedAt:      time.Now().Format(time.RFC3339),
		MountSize:      "—",
		MountUsed:      "—",
		MountAvailable: "—",
		MountPercent:   "—",
		Filesystem:     "—",
	}
	if target != mount {
		parent := path.Dir(target)
		if parent == "/" && mount != "/" {
			parent = mount
		}
		if parent != target && strings.HasPrefix(parent, mount) {
			detail.Parent = parent
		} else {
			detail.Parent = mount
		}
	}
	var entries []StorageEntry
	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimRight(raw, "\r")
		key, rest, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		switch key {
		case "FILESYSTEM":
			if strings.TrimSpace(rest) != "" {
				detail.Filesystem = strings.TrimSpace(rest)
			}
		case "DF":
			fields := strings.Split(rest, "\t")
			if len(fields) >= 3 {
				totalKB := parseIntUint(fields[0])
				usedKB := parseIntUint(fields[1])
				availKB := parseIntUint(fields[2])
				detail.MountSize = humanBytes(totalKB * 1024)
				detail.MountUsed = humanBytes(usedKB * 1024)
				detail.MountAvailable = humanBytes(availKB * 1024)
				if len(fields) >= 4 && strings.TrimSpace(fields[3]) != "" {
					detail.MountPercent = strings.TrimSpace(fields[3])
				} else if totalKB > 0 {
					detail.MountPercent = fmt.Sprintf("%.0f%%", float64(usedKB)/float64(totalKB)*100)
				}
			}
		case "ERROR":
			detail.Warning = strings.TrimSpace(rest)
		case "ENTRY":
			fields := strings.Split(rest, "\t")
			if len(fields) < 3 {
				continue
			}
			size := parseIntUint(fields[0])
			kind := fields[1]
			entryPath := strings.Join(fields[2:], "\t")
			protected := storageProtected(mount, entryPath)
			entries = append(entries, StorageEntry{
				Name:      path.Base(entryPath),
				Path:      entryPath,
				Kind:      kind,
				SizeBytes: size,
				Human:     humanBytes(size),
				Reason:    storageReason(mount, entryPath, kind),
				Protected: protected,
				Deletable: !protected,
			})
		}
	}
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].SizeBytes == entries[j].SizeBytes {
			return entries[i].Name < entries[j].Name
		}
		return entries[i].SizeBytes > entries[j].SizeBytes
	})
	var total uint64
	for i := range entries {
		total += entries[i].SizeBytes
	}
	detail.TotalBytes = total
	detail.TotalHuman = humanBytes(total)
	for i := range entries {
		if total > 0 {
			detail.Entries = append(detail.Entries, entries[i])
			detail.Entries[i].Percent = float64(entries[i].SizeBytes) / float64(total) * 100
		} else {
			detail.Entries = append(detail.Entries, entries[i])
		}
	}
	return detail
}

func parseIntUint(value string) uint64 {
	n, err := strconv.ParseUint(strings.TrimSpace(value), 10, 64)
	if err != nil {
		return 0
	}
	return n
}

// StorageDetail returns a folder-wise root map for a mount and optional folder
// inside it. Clicking a folder in the UI calls this again with that folder.
func (s *Service) StorageDetail(ctx context.Context, serverID, mount, target string) (StorageDetail, error) {
	cleanMount, cleanTarget, err := cleanStorageTarget(mount, target)
	if err != nil {
		return StorageDetail{}, err
	}
	script := strings.ReplaceAll(storageDetailScript, "__TARGET__", quote(cleanTarget))
	script = strings.ReplaceAll(script, "__MOUNT__", quote(cleanMount))
	out, err := s.detailShell(ctx, serverID, script)
	if err != nil {
		return StorageDetail{}, err
	}
	return parseStorageDetail(out, cleanMount, cleanTarget), nil
}

// StorageDelete removes selected entries after validating that every path is
// inside the mount and is not a protected system path.
func (s *Service) StorageDelete(ctx context.Context, serverID, mount string, paths []string) (StorageDeleteResult, error) {
	cleanMount, _, err := cleanStorageTarget(mount, mount)
	if err != nil {
		return StorageDeleteResult{}, err
	}
	if len(paths) == 0 {
		return StorageDeleteResult{}, fmt.Errorf("select at least one folder or file")
	}
	if len(paths) > 100 {
		return StorageDeleteResult{}, fmt.Errorf("delete at most 100 entries at a time")
	}
	seen := map[string]bool{}
	var script strings.Builder
	script.WriteString(sudoMaybePreamble)
	for _, raw := range paths {
		_, clean, err := cleanStorageTarget(cleanMount, raw)
		if err != nil {
			return StorageDeleteResult{}, err
		}
		if seen[clean] {
			continue
		}
		seen[clean] = true
		if storageProtected(cleanMount, clean) {
			return StorageDeleteResult{}, fmt.Errorf("%s is protected and cannot be deleted here", clean)
		}
		quoted := quote(clean)
		fmt.Fprintf(&script, "if $SUDO rm -rf -- %s 2>/dev/null; then printf 'DELETED\\t%%s\\n' %s; else printf 'FAILED\\t%%s\\n' %s; fi\n", quoted, quoted, quoted)
	}
	out, err := s.detailShell(ctx, serverID, script.String())
	if err != nil {
		return StorageDeleteResult{}, err
	}
	return parseStorageDelete(out, len(seen))
}

func parseStorageDelete(out string, requested int) (StorageDeleteResult, error) {
	result := StorageDeleteResult{Deleted: []string{}, Failed: []string{}}
	for _, raw := range strings.Split(out, "\n") {
		key, rest, ok := strings.Cut(strings.TrimRight(raw, "\r"), "\t")
		if !ok {
			continue
		}
		switch key {
		case "DELETED":
			result.Deleted = append(result.Deleted, rest)
		case "FAILED":
			result.Failed = append(result.Failed, rest)
		}
	}
	if len(result.Deleted) == 0 && len(result.Failed) > 0 {
		return result, fmt.Errorf("could not delete the selected entries — check permissions")
	}
	if len(result.Failed) > 0 {
		result.Message = fmt.Sprintf("Deleted %d of %d entries; %d failed", len(result.Deleted), requested, len(result.Failed))
	} else {
		result.Message = fmt.Sprintf("Deleted %d entr%s", len(result.Deleted), map[bool]string{true: "y", false: "ies"}[len(result.Deleted) == 1])
	}
	return result, nil
}

// HealthDetail returns a live sample for the CPU / memory / swap detail views.
// The UI polls this while a detail card is open.
func (s *Service) HealthDetail(ctx context.Context, serverID string) (HealthDetail, error) {
	out, err := s.detailShell(ctx, serverID, healthDetailScript)
	if err != nil {
		return HealthDetail{}, err
	}
	detail := parseHealthDetail(out)
	if strings.TrimSpace(serverID) == "" && detail.MemoryTotal == "—" {
		if ov, localErr := s.LocalOverview(); localErr == nil {
			detail.CPUModel = firstNonEmpty(detail.CPUModel, ov.CPUModel)
			detail.Cores = firstNonEmpty(detail.Cores, ov.Cores)
			detail.Load = firstNonEmpty(detail.Load, ov.Load)
			detail.Uptime = firstNonEmpty(detail.Uptime, ov.Uptime)
			if detail.CPUPercent == 0 {
				detail.CPUPercent = ov.CPUPercent
			}
			detail.MemoryTotal = firstNonEmpty(detail.MemoryTotal, ov.MemoryTotal)
			detail.MemoryUsed = firstNonEmpty(detail.MemoryUsed, ov.MemoryUsed)
			detail.MemoryPercent = ov.MemoryPercent
			detail.SwapTotal = firstNonEmpty(detail.SwapTotal, ov.SwapTotal)
			detail.SwapUsed = firstNonEmpty(detail.SwapUsed, ov.SwapUsed)
			detail.SwapPercent = ov.SwapPercent
			detail.Alerts = healthAlerts(detail)
		}
	}
	return detail, nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" && value != "—" {
			return value
		}
	}
	return "—"
}

func parseHealthDetail(out string) HealthDetail {
	detail := HealthDetail{
		SampledAt:       time.Now().Format(time.RFC3339),
		Uptime:          "—",
		Cores:           "—",
		CPUModel:        "—",
		Load:            "—",
		MemoryTotal:     "—",
		MemoryUsed:      "—",
		MemoryAvailable: "—",
		SwapTotal:       "—",
		SwapUsed:        "—",
		TopCPU:          []HealthProcess{},
		TopMemory:       []HealthProcess{},
		Alerts:          []HealthAlert{},
	}
	rawProcs := []HealthProcess{}
	procTotal := 0
	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimRight(raw, "\r")
		key, rest, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		rest = strings.TrimSpace(rest)
		switch key {
		case "UPTIME":
			if rest != "" {
				detail.Uptime = rest
			}
		case "CORES":
			if rest != "" {
				detail.Cores = rest
			}
		case "CPU_MODEL":
			if rest != "" {
				detail.CPUModel = rest
			}
		case "CPU":
			if rest != "" {
				detail.CPUPercent = parseCPUPercent(rest)
			}
		case "CPU_MAC":
			if detail.CPUPercent == 0 && rest != "" {
				detail.CPUPercent = parseCPUPercent(rest)
			}
		case "LOAD":
			if rest != "" {
				detail.Load = strings.Trim(rest, "{}")
			}
		case "MEM":
			fields := strings.Split(rest, "\t")
			if len(fields) >= 2 {
				total := parseIntUint(fields[0])
				used := parseIntUint(fields[1])
				available := uint64(0)
				if len(fields) >= 4 && strings.TrimSpace(fields[3]) != "" {
					available = parseIntUint(fields[3])
				} else {
					if len(fields) >= 3 {
						available = parseIntUint(fields[2])
					}
					if available == 0 && total >= used {
						available = total - used
					}
				}
				detail.MemoryTotal = humanBytes(total)
				detail.MemoryUsed = humanBytes(used)
				detail.MemoryAvailable = humanBytes(available)
				detail.MemoryPercent = percent(used, total)
			}
		case "SWAP":
			fields := strings.Split(rest, "\t")
			if len(fields) >= 2 {
				total := parseIntUint(fields[0])
				used := parseIntUint(fields[1])
				detail.SwapTotal = humanBytes(total)
				detail.SwapUsed = humanBytes(used)
				detail.SwapPercent = percent(used, total)
			}
		case "SWAPPINESS":
			if n, err := strconv.Atoi(rest); err == nil {
				detail.Swappiness = n
			}
		case "PROC_TOTAL":
			if n, err := strconv.Atoi(rest); err == nil {
				procTotal = n
			}
		case "PROC":
			fields := strings.Fields(rest)
			if len(fields) < 6 {
				continue
			}
			pid, _ := strconv.Atoi(fields[0])
			cpu, _ := strconv.ParseFloat(fields[2], 64)
			mem, _ := strconv.ParseFloat(fields[3], 64)
			rssKB := parseIntUint(fields[4])
			name := fields[5]
			command := strings.Join(fields[6:], " ")
			if command == "" {
				command = name
			}
			rawProcs = append(rawProcs, HealthProcess{
				PID:     pid,
				User:    fields[1],
				CPU:     cpu,
				Mem:     mem,
				RSS:     humanBytes(rssKB * 1024),
				Name:    name,
				Command: command,
			})
		}
	}
	if procTotal == 0 {
		procTotal = len(rawProcs)
	}
	detail.ProcessCount = procTotal
	byCPU := append([]HealthProcess(nil), rawProcs...)
	sort.SliceStable(byCPU, func(i, j int) bool { return byCPU[i].CPU > byCPU[j].CPU })
	if len(byCPU) > 8 {
		byCPU = byCPU[:8]
	}
	byMem := append([]HealthProcess(nil), rawProcs...)
	sort.SliceStable(byMem, func(i, j int) bool { return byMem[i].Mem > byMem[j].Mem })
	if len(byMem) > 6 {
		byMem = byMem[:6]
	}
	detail.TopCPU = byCPU
	detail.TopMemory = byMem
	detail.Alerts = healthAlerts(detail)
	return detail
}

func healthAlerts(detail HealthDetail) []HealthAlert {
	alerts := []HealthAlert{}
	add := func(resource, severity, title, detail string) {
		alerts = append(alerts, HealthAlert{Resource: resource, Severity: severity, Title: title, Detail: detail})
	}
	switch {
	case detail.CPUPercent >= 90:
		add("cpu", "high", "CPU is near saturation", fmt.Sprintf("CPU usage is %.0f%% — processes may be waiting for CPU time.", detail.CPUPercent))
	case detail.CPUPercent >= 75:
		add("cpu", "medium", "CPU usage is elevated", fmt.Sprintf("CPU usage is %.0f%% — watch running processes.", detail.CPUPercent))
	}
	switch {
	case detail.MemoryPercent >= 90:
		add("memory", "high", "Memory is almost full", fmt.Sprintf("Memory usage is %.0f%% — the OOM killer may free processes soon.", detail.MemoryPercent))
	case detail.MemoryPercent >= 75:
		add("memory", "medium", "Memory usage is elevated", fmt.Sprintf("Memory usage is %.0f%% — check the top memory processes.", detail.MemoryPercent))
	}
	if detail.SwapTotal != "—" && detail.SwapTotal != "0 B" && detail.SwapPercent >= 80 {
		add("swap", "medium", "Swap is heavily used", fmt.Sprintf("Swap usage is %.0f%% — the server may be under memory pressure.", detail.SwapPercent))
	}
	return alerts
}
