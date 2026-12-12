package remote

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// SystemActionResult is the common shape for remote maintenance actions that
// are not specific to one feature page.
type SystemActionResult struct {
	Output   string `json:"output"`
	Message  string `json:"message"`
	ExitCode int    `json:"exitCode"`
}

const maxSystemFileRead = 262144

// ReadSystemFile reads a remote file, using sudo when the SSH user cannot read
// it directly. The output is capped so a huge log cannot exhaust the bridge.
func (s *Service) ReadSystemFile(ctx context.Context, serverID, path string) (string, error) {
	path = strings.TrimSpace(path)
	if !safeAbsFolder.MatchString(path) || strings.Contains(path, "..") {
		return "", fmt.Errorf("invalid path %q", path)
	}
	limit := strconv.Itoa(maxSystemFileRead)
	script := sudoMaybePreamble +
		"if [ -f " + quote(path) + " ]; then\n" +
		"  if [ -r " + quote(path) + " ]; then head -c " + limit + " " + quote(path) + "; else $SUDO head -c " + limit + " " + quote(path) + " 2>&1; fi\n" +
		"else echo " + quote("File not found: "+path) + "; fi"
	out, _, err := s.run(ctx, serverID, script)
	if err != nil {
		return "", err
	}
	out = strings.TrimSpace(out)
	if out == "" {
		return "File is empty.", nil
	}
	return out, nil
}

// serviceControlScript builds a restart/start/stop/enable/disable script for a
// systemd unit, with a SysV `service` fallback.
func serviceControlScript(action, service string) (string, string, error) {
	action = strings.ToLower(strings.TrimSpace(action))
	service = strings.TrimSpace(service)
	if !safeServiceName.MatchString(service) {
		return "", "", fmt.Errorf("invalid service name %q", service)
	}
	switch action {
	case "reload", "restart", "start", "stop":
		past := map[string]string{"reload": "Reloaded", "restart": "Restarted", "start": "Started", "stop": "Stopped"}[action]
		script := sudoPreamble + fmt.Sprintf(
			"if $SUDO systemctl %s %s 2>/dev/null; then :; else $SUDO service %s %s; fi\necho %s",
			action, quote(service), quote(service), action, quote(past+" "+service),
		)
		return script, past + " " + service, nil
	case "enable", "disable":
		past := "Enabled"
		if action == "disable" {
			past = "Disabled"
		}
		script := sudoPreamble + fmt.Sprintf("$SUDO systemctl %s %s\necho %s", action, quote(service), quote(past+" "+service))
		return script, past + " " + service, nil
	default:
		return "", "", fmt.Errorf("unknown action %q", action)
	}
}

// packageManagerScript installs or removes a package with whichever package
// manager the server has. Each package argument is validated before use.
func packageManagerScript(mode string, packages ...string) (string, error) {
	clean := make([]string, 0, len(packages))
	for _, pkg := range packages {
		pkg = strings.TrimSpace(pkg)
		if !safeServiceName.MatchString(pkg) {
			return "", fmt.Errorf("invalid package name %q", pkg)
		}
		clean = append(clean, quote(pkg))
	}
	if len(clean) == 0 {
		return "", fmt.Errorf("no packages supplied")
	}
	list := strings.Join(clean, " ")
	switch mode {
	case "install":
		return `if command -v apt-get >/dev/null 2>&1; then
$SUDO env DEBIAN_FRONTEND=noninteractive apt-get -y install ` + list + `
elif command -v dnf >/dev/null 2>&1; then $SUDO dnf -y install ` + list + `
elif command -v yum >/dev/null 2>&1; then $SUDO yum -y install ` + list + `
elif command -v apk >/dev/null 2>&1; then $SUDO apk add ` + list + `
else echo "No supported package manager found." >&2; exit 1
fi
`, nil
	case "uninstall":
		return `if command -v apt-get >/dev/null 2>&1; then
$SUDO env DEBIAN_FRONTEND=noninteractive apt-get -y purge ` + list + `
elif command -v dnf >/dev/null 2>&1; then $SUDO dnf -y remove ` + list + `
elif command -v yum >/dev/null 2>&1; then $SUDO yum -y remove ` + list + `
elif command -v apk >/dev/null 2>&1; then $SUDO apk del ` + list + `
else echo "No supported package manager found." >&2; exit 1
fi
`, nil
	default:
		return "", fmt.Errorf("unknown package mode %q", mode)
	}
}
