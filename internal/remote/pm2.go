package remote

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

type Pm2Process struct {
	ID               int     `json:"id"`
	Name             string  `json:"name"`
	PID              int     `json:"pid"`
	Status           string  `json:"status"`
	CPU              float64 `json:"cpu"`
	Memory           string  `json:"memory"`
	MemoryBytes      uint64  `json:"memoryBytes"`
	Uptime           string  `json:"uptime"`
	Restarts         int     `json:"restarts"`
	UnstableRestarts int     `json:"unstableRestarts"`
	Mode             string  `json:"mode"`
	Interpreter      string  `json:"interpreter"`
	Script           string  `json:"script"`
	Cwd              string  `json:"cwd"`
	Args             string  `json:"args"`
	Namespace        string  `json:"namespace"`
	Watch            bool    `json:"watch"`
}

type Pm2Status struct {
	Installed bool         `json:"installed"`
	Version   string       `json:"version"`
	Runtime   string       `json:"runtime"`
	Saved     bool         `json:"saved"`
	Processes []Pm2Process `json:"processes"`
}

type Pm2ActionInput struct {
	Action string `json:"action"`
	Name   string `json:"name"`
	Runner string `json:"runner"`
	Script string `json:"script"`
	Args   string `json:"args"`
	Cwd    string `json:"cwd"`
}

const pm2Resolve = `BUN="$(command -v bun 2>/dev/null || true)"
if [ -z "$BUN" ]; then
  for p in "${BUN_INSTALL:-$HOME/.bun}/bin/bun" "$HOME/.bun/bin/bun" /usr/local/bin/bun /usr/bin/bun; do
    if [ -x "$p" ]; then BUN="$p"; break; fi
  done
fi
PM2="$(command -v pm2 2>/dev/null || true)"
if [ -z "$PM2" ]; then
  for p in "${BUN_INSTALL:-$HOME/.bun}/bin/pm2" "$HOME/.bun/bin/pm2" /usr/local/bin/pm2 /usr/bin/pm2 "$HOME/.local/bin/pm2" "$HOME/.npm-global/bin/pm2"; do
    if [ -x "$p" ]; then PM2="$p"; break; fi
  done
fi
if [ -z "$PM2" ] && [ -d "$HOME/.nvm/versions/node" ]; then
  for p in "$HOME"/.nvm/versions/node/*/bin/pm2; do
    if [ -x "$p" ]; then PM2="$p"; fi
  done
fi
PM2_REAL=""
if [ -n "$PM2" ]; then
  PM2_REAL="$(readlink -f "$PM2" 2>/dev/null || echo "$PM2")"
fi
BUN_HOME="${BUN_INSTALL:-$HOME/.bun}"
IS_BUN_PM2=0
case "$PM2 $PM2_REAL" in
  */.bun/*|*/bun/install/*) IS_BUN_PM2=1 ;;
esac
if [ -n "$PM2_REAL" ]; then
  case "$PM2_REAL" in "$BUN_HOME"/*) IS_BUN_PM2=1 ;; esac
fi
if [ -n "$PM2" ] && [ "$IS_BUN_PM2" = "1" ] && [ -n "$BUN" ]; then
  pm2_run() { "$BUN" "$PM2_REAL" "$@"; }
else
  pm2_run() { "$PM2" "$@"; }
fi
`

const pm2StatusScript = pm2Resolve + `
if [ -z "$PM2" ]; then
  printf 'INSTALLED\t0\n'
  exit 0
fi
printf 'INSTALLED\t1\n'
if [ "$IS_BUN_PM2" = "1" ]; then printf 'RUNTIME\tbun\n'; else printf 'RUNTIME\tnode\n'; fi
printf 'VERSION\t%s\n' "$(pm2_run --version 2>/dev/null | head -1)"
if [ -s "$HOME/.pm2/dump.pm2" ]; then printf 'SAVED\t1\n'; else printf 'SAVED\t0\n'; fi
printf 'JSON_BEGIN\n'
pm2_run jlist 2>/dev/null
printf '\nJSON_END\n'
`

func pm2InstallScript(runner string) string {
	if runner == "bun" {
		return pm2Resolve + `if [ -n "$PM2" ]; then
  echo 'PM2 is already installed.'
  exit 0
fi
if [ -z "$BUN" ]; then
  echo 'Bun is required to install PM2 with Bun. Install Bun first from Runtimes.' >&2
  exit 1
fi
export BUN_INSTALL="${BUN_INSTALL:-$HOME/.bun}"
"$BUN" add -g pm2
if [ ! -f "$BUN_INSTALL/install/global/node_modules/pm2/bin/pm2" ]; then
  echo 'PM2 installed, but the pm2 package was not found under Bun.' >&2
  exit 1
fi
echo 'PM2 installed with Bun.'`
	}
	return pm2Resolve + `if [ -n "$PM2" ]; then
  echo 'PM2 is already installed.'
  exit 0
fi
NPM="$(command -v npm 2>/dev/null || true)"
if [ -z "$NPM" ] && [ -d "$HOME/.nvm/versions/node" ]; then
  for p in "$HOME"/.nvm/versions/node/*/bin/npm; do
    if [ -x "$p" ]; then NPM="$p"; fi
  done
fi
if [ -z "$NPM" ]; then
  echo 'npm is required to install PM2 with Node.js. Install Node.js first from Runtimes, or install with Bun.' >&2
  exit 1
fi
$SUDO "$NPM" install -g pm2
echo 'PM2 installed with Node.js.'`
}

func pm2UninstallScript() string {
	return pm2Resolve + `if [ -z "$PM2" ]; then
  echo 'PM2 is not installed.' >&2
  exit 1
fi
if [ "$IS_BUN_PM2" = "1" ]; then
  if [ -z "$BUN" ]; then
    echo 'Bun is required to uninstall Bun-installed PM2.' >&2
    exit 1
  fi
else
  if [ "$(id -u)" = "0" ]; then SUDO=""; elif command -v sudo >/dev/null 2>&1 && sudo -n true 2>/dev/null; then SUDO="sudo -n"; else echo 'Uninstalling Node.js PM2 needs root or passwordless sudo, or uninstall with Bun.' >&2; exit 1; fi
fi
pm2_run kill >/dev/null 2>&1 || true
if [ "$IS_BUN_PM2" = "1" ]; then
  export BUN_INSTALL="${BUN_INSTALL:-$HOME/.bun}"
  "$BUN" remove -g pm2 || exit 1
else
  NPM="$(command -v npm 2>/dev/null || true)"
  if [ -z "$NPM" ] && [ -d "$HOME/.nvm/versions/node" ]; then
    for p in "$HOME"/.nvm/versions/node/*/bin/npm; do
      if [ -x "$p" ]; then NPM="$p"; fi
    done
  fi
  if [ -z "$NPM" ]; then
    echo 'npm is required to uninstall Node.js-installed PM2.' >&2
    exit 1
  fi
  $SUDO "$NPM" uninstall -g pm2 || exit 1
fi
rm -rf "$HOME/.pm2" "${PM2_HOME:-$HOME/.pm2}"
echo 'PM2 uninstalled.'`
}

var (
	safePm2Target = regexp.MustCompile(`^[A-Za-z0-9_.@/:][A-Za-z0-9_.@/: _-]{0,79}$`)
	safePm2Name   = regexp.MustCompile(`^[A-Za-z0-9_.@/:][A-Za-z0-9_.@/:_-]{0,79}$`)
	safePm2Arg    = regexp.MustCompile(`^[A-Za-z0-9_./:@%+=,-]+$`)
	safePm2Script = regexp.MustCompile(`^[A-Za-z0-9_.:@-]{1,80}$`)
)

func normalizePm2Interpreter(raw string) string {
	value := strings.TrimSpace(raw)
	if value == "" || value == "none" {
		return ""
	}
	base := filepath.Base(value)
	if base == "." || base == "/" {
		return value
	}
	return base
}

type pm2StringList []string

func (a *pm2StringList) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" || trimmed == "null" {
		return nil
	}
	if strings.HasPrefix(trimmed, "[") {
		var list []string
		if err := json.Unmarshal(data, &list); err != nil {
			return err
		}
		*a = list
		return nil
	}
	var single string
	if err := json.Unmarshal(data, &single); err != nil {
		return err
	}
	*a = strings.Fields(single)
	return nil
}

type pm2RawProcess struct {
	Name  string `json:"name"`
	PmID  *int   `json:"pm_id"`
	PID   *int   `json:"pid"`
	Monit struct {
		Memory float64 `json:"memory"`
		CPU    float64 `json:"cpu"`
	} `json:"monit"`
	PM2Env struct {
		Status           string        `json:"status"`
		PMUptime         float64       `json:"pm_uptime"`
		RestartTime      int           `json:"restart_time"`
		UnstableRestarts int           `json:"unstable_restarts"`
		ExecMode         string        `json:"exec_mode"`
		ExecInterpreter  string        `json:"exec_interpreter"`
		PmCwd            string        `json:"pm_cwd"`
		PmExecPath       string        `json:"pm_exec_path"`
		Args             pm2StringList `json:"args"`
		Watch            bool          `json:"watch"`
		Namespace        string        `json:"namespace"`
	} `json:"pm2_env"`
}

func (s *Service) Pm2Status(ctx context.Context, serverID string) (Pm2Status, error) {
	out, _, err := s.run(ctx, serverID, pm2StatusScript)
	if err != nil {
		return Pm2Status{}, err
	}
	return parsePm2Status(out), nil
}

func parsePm2Status(out string) Pm2Status {
	status := Pm2Status{Processes: []Pm2Process{}}
	header := out
	if idx := strings.Index(header, "JSON_BEGIN"); idx >= 0 {
		header = header[:idx]
	}
	for _, raw := range strings.Split(header, "\n") {
		line := strings.TrimRight(raw, "\r")
		switch {
		case strings.HasPrefix(line, "INSTALLED\t"):
			status.Installed = strings.TrimSpace(strings.TrimPrefix(line, "INSTALLED\t")) == "1"
		case strings.HasPrefix(line, "VERSION\t"):
			status.Version = strings.TrimSpace(strings.TrimPrefix(line, "VERSION\t"))
		case strings.HasPrefix(line, "RUNTIME\t"):
			status.Runtime = strings.TrimSpace(strings.TrimPrefix(line, "RUNTIME\t"))
		case strings.HasPrefix(line, "SAVED\t"):
			status.Saved = strings.TrimSpace(strings.TrimPrefix(line, "SAVED\t")) == "1"
		}
	}
	if !status.Installed {
		return status
	}
	payload := out
	if start := strings.Index(payload, "JSON_BEGIN"); start >= 0 {
		payload = payload[start+len("JSON_BEGIN"):]
	}
	if end := strings.Index(payload, "JSON_END"); end >= 0 {
		payload = payload[:end]
	}
	payload = strings.TrimSpace(payload)
	if first := strings.Index(payload, "["); first >= 0 {
		if last := strings.LastIndex(payload, "]"); last > first {
			payload = payload[first : last+1]
		}
	}
	if payload == "" {
		return status
	}
	var rawList []pm2RawProcess
	if err := json.Unmarshal([]byte(payload), &rawList); err != nil {
		return status
	}
	now := time.Now()
	for _, raw := range rawList {
		process := Pm2Process{
			Name:             raw.Name,
			Status:           strings.TrimSpace(raw.PM2Env.Status),
			CPU:              raw.Monit.CPU,
			Restarts:         raw.PM2Env.RestartTime,
			UnstableRestarts: raw.PM2Env.UnstableRestarts,
			Mode:             strings.TrimSuffix(raw.PM2Env.ExecMode, "_mode"),
			Interpreter:      normalizePm2Interpreter(raw.PM2Env.ExecInterpreter),
			Script:           strings.TrimSpace(raw.PM2Env.PmExecPath),
			Cwd:              strings.TrimSpace(raw.PM2Env.PmCwd),
			Args:             strings.Join(raw.PM2Env.Args, " "),
			Namespace:        strings.TrimSpace(raw.PM2Env.Namespace),
			Watch:            raw.PM2Env.Watch,
		}
		if raw.PmID != nil {
			process.ID = *raw.PmID
		}
		if raw.PID != nil {
			process.PID = *raw.PID
		}
		if process.Status == "" {
			process.Status = "unknown"
		}
		if process.Mode == "" {
			process.Mode = "fork"
		}
		if raw.Monit.Memory > 0 {
			process.MemoryBytes = uint64(raw.Monit.Memory)
			process.Memory = humanBytes(process.MemoryBytes)
		} else {
			process.Memory = "—"
		}
		if raw.PM2Env.PMUptime > 0 && (process.Status == "online" || process.Status == "launching") {
			var started time.Time
			if raw.PM2Env.PMUptime > 1e12 {
				started = time.UnixMilli(int64(raw.PM2Env.PMUptime))
			} else {
				started = time.Unix(int64(raw.PM2Env.PMUptime), 0)
			}
			seconds := int(now.Sub(started).Seconds())
			if seconds < 0 {
				seconds = 0
			}
			process.Uptime = formatProcessDuration(seconds)
		} else {
			process.Uptime = "—"
		}
		status.Processes = append(status.Processes, process)
	}
	sort.SliceStable(status.Processes, func(i, j int) bool {
		return status.Processes[i].ID < status.Processes[j].ID
	})
	return status
}

func (s *Service) Pm2Action(ctx context.Context, serverID string, in Pm2ActionInput) (SystemActionResult, error) {
	script, message, err := buildPm2ActionScript(in)
	if err != nil {
		return SystemActionResult{}, err
	}
	return s.runSystemAction(ctx, serverID, script, message)
}

func buildPm2ActionScript(in Pm2ActionInput) (string, string, error) {
	action := strings.ToLower(strings.TrimSpace(in.Action))
	switch action {
	case "install":
		runner := strings.ToLower(strings.TrimSpace(in.Runner))
		if runner == "" {
			runner = "node"
		}
		switch runner {
		case "bun":
			return pm2InstallScript("bun"), "PM2 installed with Bun", nil
		case "node":
			return sudoPreamble + pm2InstallScript("node"), "PM2 installed with Node.js", nil
		default:
			return "", "", fmt.Errorf("unknown PM2 install runtime %q", in.Runner)
		}
	case "uninstall":
		return pm2UninstallScript(), "PM2 uninstalled", nil
	case "save":
		return pm2Resolve + `if [ -z "$PM2" ]; then echo 'PM2 is not installed.' >&2; exit 1; fi
pm2_run save
echo 'Process list saved.'`, "Process list saved", nil
	case "start-new":
		return buildPm2StartScript(in)
	case "start", "stop", "restart", "reload", "delete", "logs":
		target := strings.TrimSpace(in.Name)
		if target == "" || strings.HasPrefix(target, "-") || !safePm2Target.MatchString(target) {
			return "", "", fmt.Errorf("invalid PM2 process name %q", in.Name)
		}
		if action == "logs" {
			script := pm2Resolve + `if [ -z "$PM2" ]; then echo 'PM2 is not installed.' >&2; exit 1; fi
pm2_run logs ` + quote(target) + ` --lines 200 --nostream 2>&1`
			return script, "Logs · " + target, nil
		}
		past := map[string]string{
			"start":   "started",
			"stop":    "stopped",
			"restart": "restarted",
			"reload":  "reloaded",
			"delete":  "removed",
		}[action]
		script := pm2Resolve + `if [ -z "$PM2" ]; then echo 'PM2 is not installed.' >&2; exit 1; fi
pm2_run ` + action + ` ` + quote(target) + `
echo ` + quote(target+" "+past+".")
		return script, target + " " + past, nil
	default:
		return "", "", fmt.Errorf("unknown PM2 action %q", in.Action)
	}
}

func buildPm2StartScript(in Pm2ActionInput) (string, string, error) {
	runner := strings.ToLower(strings.TrimSpace(in.Runner))
	if runner == "" {
		runner = "node"
	}
	switch runner {
	case "node", "bun", "npm", "bun-script":
	default:
		return "", "", fmt.Errorf("unknown PM2 runtime %q", in.Runner)
	}
	packageScript := runner == "npm" || runner == "bun-script"

	name := strings.TrimSpace(in.Name)
	if name != "" && !safePm2Name.MatchString(name) {
		return "", "", errors.New("process name may only contain letters, numbers, dots, dashes, underscores, @ and /")
	}
	scriptValue := strings.TrimSpace(in.Script)
	if packageScript {
		if scriptValue == "" {
			return "", "", errors.New("enter the package.json script to run")
		}
		if !safePm2Script.MatchString(scriptValue) {
			return "", "", errors.New("enter a valid script name, for example start or dev")
		}
	} else {
		if scriptValue == "" {
			return "", "", errors.New("enter the script to start")
		}
		if len(scriptValue) > 500 || strings.HasPrefix(scriptValue, "-") || strings.ContainsAny(scriptValue, "\r\n\x00") {
			return "", "", errors.New("enter a valid script path")
		}
	}
	cwd := strings.TrimSpace(in.Cwd)
	if packageScript && cwd == "" {
		return "", "", errors.New("enter the folder that contains package.json")
	}
	if cwd != "" {
		if !safeAbsFolder.MatchString(cwd) || strings.Contains(cwd, "..") {
			return "", "", errors.New("enter an absolute working directory without ..")
		}
	}
	var argTokens []string
	for _, token := range strings.Fields(in.Args) {
		if !safePm2Arg.MatchString(token) {
			return "", "", fmt.Errorf("invalid argument %q", token)
		}
		argTokens = append(argTokens, quote(token))
	}

	var b strings.Builder
	b.WriteString(pm2Resolve)
	b.WriteString("if [ -z \"$PM2\" ]; then echo 'PM2 is not installed.' >&2; exit 1; fi\n")
	if runner == "bun" || runner == "bun-script" {
		b.WriteString("if [ -z \"$BUN\" ]; then echo 'Bun is not installed on this server.' >&2; exit 1; fi\n")
	}
	if cwd != "" {
		b.WriteString("cd " + quote(cwd) + " || exit 1\n")
	}
	switch runner {
	case "npm":
		b.WriteString("pm2_run start npm")
		if name != "" {
			b.WriteString(" --name " + quote(name))
		}
		b.WriteString(" -- run " + quote(scriptValue))
		if len(argTokens) > 0 {
			b.WriteString(" -- " + strings.Join(argTokens, " "))
		}
	case "bun-script":
		b.WriteString("export PATH=\"$(dirname \"$BUN\"):$PATH\"\n")
		b.WriteString("pm2_run start bun")
		if name != "" {
			b.WriteString(" --name " + quote(name))
		}
		b.WriteString(" -- run " + quote(scriptValue))
		if len(argTokens) > 0 {
			b.WriteString(" -- " + strings.Join(argTokens, " "))
		}
	case "bun":
		b.WriteString("pm2_run start " + quote(scriptValue))
		if name != "" {
			b.WriteString(" --name " + quote(name))
		}
		b.WriteString(" --interpreter \"$BUN\"")
		if len(argTokens) > 0 {
			b.WriteString(" -- " + strings.Join(argTokens, " "))
		}
	default:
		b.WriteString("pm2_run start " + quote(scriptValue))
		if name != "" {
			b.WriteString(" --name " + quote(name))
		}
		if len(argTokens) > 0 {
			b.WriteString(" -- " + strings.Join(argTokens, " "))
		}
	}
	b.WriteString("\necho 'Process started.'")
	message := "Process started"
	if name != "" {
		message = name + " started"
	} else if packageScript {
		message = runner + " script " + scriptValue + " started"
	}
	return b.String(), message, nil
}
