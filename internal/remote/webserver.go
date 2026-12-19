package remote

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type WebServerInfo struct {
	Name          string `json:"name"`
	Label         string `json:"label"`
	Version       string `json:"version"`
	Active        bool   `json:"active"`
	BootEnabled   bool   `json:"bootEnabled"`
	BootState     string `json:"bootState"`
	ConfigDir     string `json:"configDir"`
	LogAccess     string `json:"logAccess"`
	LogError      string `json:"logError"`
	Description   string `json:"description"`
	Package       string `json:"package,omitempty"`
	PackageStatus string `json:"packageStatus,omitempty"`
	PackageDetail string `json:"packageDetail,omitempty"`
	Kind          string `json:"kind,omitempty"`
	Unit          string `json:"unit,omitempty"`
	Configured    bool   `json:"configured,omitempty"`
	Port          int    `json:"port,omitempty"`
	Workers       int    `json:"workers,omitempty"`
	App           string `json:"app,omitempty"`
	WorkDir       string `json:"workDir,omitempty"`
	StartCommand  string `json:"startCommand,omitempty"`
	ConfigFile    string `json:"configFile,omitempty"`
}

type WebServerConfigureInput struct {
	Name    string `json:"name"`
	Port    int    `json:"port"`
	Workers int    `json:"workers"`
	App     string `json:"app"`
	WorkDir string `json:"workDir"`
}

type WebServerPrerequisite struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}

type WebServerCertificate struct {
	Path    string `json:"path"`
	Subject string `json:"subject"`
	Expires string `json:"expires"`
	Days    int    `json:"days"`
}

type WebServerSite struct {
	Name        string                `json:"name"`
	Domains     []string              `json:"domains"`
	Kind        string                `json:"kind"`
	Default     bool                  `json:"default"`
	Enabled     bool                  `json:"enabled"`
	Folder      string                `json:"folder"`
	ConfigPath  string                `json:"configPath"`
	Lines       string                `json:"lines"`
	ProxyTarget string                `json:"proxyTarget"`
	HTTPS       bool                  `json:"https"`
	Certificate *WebServerCertificate `json:"certificate,omitempty"`
	LogAccess   string                `json:"logAccess"`
	LogError    string                `json:"logError"`
	SharedLogs  bool                  `json:"sharedLogs"`
	ServerIP    string                `json:"serverIp"`
}

type ListeningPort struct {
	Proto   string `json:"proto"`
	Local   string `json:"local"`
	Process string `json:"process"`
	Raw     string `json:"raw"`
}

type WebServerStatus struct {
	Installed     []WebServerInfo         `json:"installed"`
	Sites         []WebServerSite         `json:"sites"`
	Ports         []ListeningPort         `json:"ports"`
	Available     []WebServerInfo         `json:"available"`
	ConfigFiles   []string                `json:"configFiles"`
	ServerIP      string                  `json:"serverIp"`
	Prerequisites []WebServerPrerequisite `json:"prerequisites"`
}

type WebServerActionResult struct {
	Output   string `json:"output"`
	Message  string `json:"message"`
	ExitCode int    `json:"exitCode"`
}

type WebServerAddSiteInput struct {
	Domain string `json:"domain"`
	Kind   string `json:"kind"`
	Folder string `json:"folder"`
	Target string `json:"target"`
}

const sudoMaybePreamble = `if [ "$(id -u)" = "0" ]; then SUDO=""; elif command -v sudo >/dev/null 2>&1 && sudo -n true 2>/dev/null; then SUDO="sudo -n"; else SUDO=""; fi
`

const webServerStatusScript = `
printf 'IP\t%s\n' "$(hostname -I 2>/dev/null | awk '{print $1}')"
if [ "$(id -u)" = "0" ]; then
  printf 'PREREQ\tsudo\tok\tRunning as root\n'
elif command -v sudo >/dev/null 2>&1 && sudo -n true 2>/dev/null; then
  printf 'PREREQ\tsudo\tok\tPasswordless sudo is available\n'
else
  printf 'PREREQ\tsudo\tmissing\tRoot or passwordless sudo is required to install and manage web servers.\n'
fi
PKG_MANAGER=""
for pm in apt-get dnf yum apk; do
  if command -v "$pm" >/dev/null 2>&1; then PKG_MANAGER="$pm"; break; fi
done
if [ -n "$PKG_MANAGER" ]; then
  printf 'PREREQ\tpackage_manager\tok\tUsing %s\n' "$PKG_MANAGER"
else
  printf 'PREREQ\tpackage_manager\tmissing\tNo supported package manager (apt-get, dnf, yum, apk) was found.\n'
fi
if command -v systemctl >/dev/null 2>&1; then
  printf 'PREREQ\tservice_manager\tok\tUsing systemd (systemctl)\n'
elif command -v service >/dev/null 2>&1; then
  printf 'PREREQ\tservice_manager\twarning\tsystemd not found; falling back to SysV service commands.\n'
else
  printf 'PREREQ\tservice_manager\tmissing\tNo systemctl or service command was found.\n'
fi
PHP_FPM=""
if command -v php-fpm >/dev/null 2>&1; then
  PHP_FPM=1
else
  for p in /usr/sbin/php-fpm* /usr/sbin/php*fpm; do
    if [ -x "$p" ]; then PHP_FPM=1; break; fi
  done
fi
if [ -n "$PHP_FPM" ]; then
  printf 'PREREQ\tphp_fpm\tok\tPHP-FPM is ready for PHP sites\n'
else
  printf 'PREREQ\tphp_fpm\tmissing\tPHP-FPM is required before adding PHP sites.\n'
fi
if command -v python3 >/dev/null 2>&1; then
  printf 'PREREQ\tpython\tok\tPython %s\n' "$(python3 --version 2>&1 | awk '{print $2}')"
else
  printf 'PREREQ\tpython\tmissing\tPython 3 is required to install and configure Uvicorn or Gunicorn.\n'
fi
if command -v python3 >/dev/null 2>&1 && python3 -m pip --version >/dev/null 2>&1; then
  printf 'PREREQ\tpip\tok\t%s\n' "$(python3 -m pip --version 2>/dev/null | awk '{print $1" "$2}')"
elif command -v pip3 >/dev/null 2>&1; then
  printf 'PREREQ\tpip\tok\t%s\n' "$(pip3 --version 2>/dev/null | awk '{print $1" "$2}')"
else
  printf 'PREREQ\tpip\tmissing\tpip is required for Python to install Uvicorn and Gunicorn.\n'
fi
for name in nginx apache2 httpd caddy openlitespeed lighttpd; do
  if command -v "$name" >/dev/null 2>&1 || systemctl cat "$name.service" >/dev/null 2>&1; then
    ver=""
    case "$name" in
      nginx) ver=$(nginx -v 2>&1 | head -1) ;;
      apache2|httpd) ver=$("$name" -v 2>&1 | head -1) ;;
      caddy) ver=$(caddy version 2>&1 | head -1) ;;
      openlitespeed) ver=$(/usr/local/lsws/bin/openlitespeed -v 2>&1 | head -1) ;;
      lighttpd) ver=$(lighttpd -v 2>&1 | head -1) ;;
    esac
    active=$(systemctl is-active "$name" 2>/dev/null)
    enabled=$(systemctl is-enabled "$name" 2>/dev/null)
    printf 'SRV\t%s\t%s\t%s\t%s\n' "$name" "$ver" "$active" "$enabled"
  fi
done
for name in apache2 caddy openlitespeed lighttpd nginx; do
  if command -v "$name" >/dev/null 2>&1 || systemctl cat "$name.service" >/dev/null 2>&1; then continue; fi
  pkg="$name"
  if [ "$name" = "apache2" ]; then
    case "$PKG_MANAGER" in dnf|yum|apk) pkg="httpd" ;; esac
  fi
  if [ "$PKG_MANAGER" = "apt-get" ]; then
    cand="$(apt-cache policy "$pkg" 2>/dev/null | awk '/Candidate:/ {print $2; exit}')"
    if [ -n "$cand" ] && [ "$cand" != "(none)" ]; then
      printf 'PKG\t%s\tavailable\t%s %s is available from configured apt sources.\n' "$name" "$pkg" "$cand"
    else
      printf 'PKG\t%s\tmissing\t%s is not in configured apt sources. Add the vendor repository, then refresh package lists.\n' "$name" "$pkg"
    fi
  elif [ -n "$PKG_MANAGER" ]; then
    printf 'PKG\t%s\tunknown\tPackage %s will be resolved by %s during install.\n' "$name" "$pkg" "$PKG_MANAGER"
  else
    printf 'PKG\t%s\tmissing\tCannot check package %s without a supported package manager.\n' "$name" "$pkg"
  fi
done
for name in uvicorn gunicorn; do
  found=0
  ver=""
  if command -v "$name" >/dev/null 2>&1; then
    found=1
    ver=$("$name" --version 2>&1 | head -1)
  elif command -v python3 >/dev/null 2>&1 && python3 -c "import $name" >/dev/null 2>&1; then
    found=1
    ver=$(python3 -m "$name" --version 2>&1 | head -1)
  fi
  [ "$found" = "1" ] || continue
  unit="decora-$name"
  active=""
  enabled=""
  if command -v systemctl >/dev/null 2>&1; then
    active=$(systemctl is-active "$unit" 2>/dev/null)
    enabled=$(systemctl is-enabled "$unit" 2>/dev/null)
  fi
  port=""; workers=""; app=""; workdir=""; configured=0; unitpath=""
  if [ -f "/etc/decora/$name.env" ]; then
    configured=1
    port=$(sed -n 's/^PORT=//p' "/etc/decora/$name.env" 2>/dev/null | head -1)
    workers=$(sed -n 's/^WORKERS=//p' "/etc/decora/$name.env" 2>/dev/null | head -1)
    app=$(sed -n 's/^APP=//p' "/etc/decora/$name.env" 2>/dev/null | head -1)
    workdir=$(sed -n 's/^WORKDIR=//p' "/etc/decora/$name.env" 2>/dev/null | head -1)
  fi
  if systemctl cat "$unit" >/dev/null 2>&1 || [ -f "/etc/systemd/system/$unit.service" ]; then
    unitpath="/etc/systemd/system/$unit.service"
  fi
  printf 'PYSRV\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n' "$name" "$ver" "$active" "$enabled" "$port" "$workers" "$app" "$workdir" "$configured" "$unitpath"
done
if command -v nginx >/dev/null 2>&1; then
  for f in /etc/nginx/sites-available/* /etc/nginx/conf.d/*.conf; do
    [ -f "$f" ] || continue
    base=$(basename "$f")
    enabled=0
    case "$f" in
      /etc/nginx/sites-available/*)
        [ -e "/etc/nginx/sites-enabled/$base" ] && enabled=1
        ;;
      *) enabled=1 ;;
    esac
    printf 'SITE\t%s\t%s\t%s\n' "$f" "$base" "$enabled"
    while IFS= read -r line || [ -n "$line" ]; do printf 'C\t%s\n' "$line"; done < "$f"
    printf 'END\n'
  done
  nginx -T 2>/dev/null | sed -n 's/^# configuration file \(.*\):$/CFG\t\1/p'
  nginx -T 2>/dev/null | sed -n 's/^[[:space:]]*ssl_certificate[[:space:]]\{1,\}\([^;]*\);.*/\1/p' | sort -u | while IFS= read -r cert; do
    [ -f "$cert" ] || continue
    subject=$(openssl x509 -in "$cert" -noout -subject -nameopt RFC2253 2>/dev/null | sed 's/^subject=//')
    enddate=$(openssl x509 -in "$cert" -noout -enddate 2>/dev/null | sed 's/^notAfter=//')
    printf 'CERT\t%s\t%s\t%s\n' "$cert" "$subject" "$enddate"
  done
fi
if command -v ss >/dev/null 2>&1; then
  ss -tlnp 2>/dev/null | while IFS= read -r line; do printf 'PORT\t%s\n' "$line"; done
elif command -v netstat >/dev/null 2>&1; then
  netstat -tlnp 2>/dev/null | while IFS= read -r line; do printf 'PORT\t%s\n' "$line"; done
fi
`

var (
	nginxVersionRe    = regexp.MustCompile(`nginx/([0-9][0-9A-Za-z._-]*)`)
	apacheVersionRe   = regexp.MustCompile(`Apache/([0-9][0-9A-Za-z._-]*)`)
	lighttpdVersionRe = regexp.MustCompile(`lighttpd/([0-9][0-9A-Za-z._-]*)`)
	pythonVersionRe   = regexp.MustCompile(`([0-9]+\.[0-9]+(?:\.[0-9]+)?)`)

	safePythonApp     = regexp.MustCompile(`^[A-Za-z0-9_./:-]+$`)
	safePythonModule  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)*$`)
	safePythonAttr    = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	safePythonWorkDir = regexp.MustCompile(`^/[A-Za-z0-9._/-]*$`)

	serverNameRe  = regexp.MustCompile(`server_name\s+([^;]+);`)
	listenRe      = regexp.MustCompile(`listen\s+([^;]+);`)
	rootRe        = regexp.MustCompile(`\broot\s+([^;]+);`)
	proxyPassRe   = regexp.MustCompile(`proxy_pass\s+([^;]+);`)
	sslCertRe     = regexp.MustCompile(`ssl_certificate\s+([^;]+);`)
	fastcgiPassRe = regexp.MustCompile(`fastcgi_pass\s+([^;]+);`)
	includeRe     = regexp.MustCompile(`include\s+([^;]+);`)
	accessLogRe   = regexp.MustCompile(`access_log\s+([^;\s]+)`)
	errorLogRe    = regexp.MustCompile(`error_log\s+([^;\s]+)`)
	listenSSLRe   = regexp.MustCompile(`\bssl\b`)
	serverBlockRe = regexp.MustCompile(`^\s*server\s*\{`)

	safeWebServiceName = regexp.MustCompile(`^[A-Za-z0-9_.@:-]+$`)
	safeWebDomain      = regexp.MustCompile(`^(\*\.)?([A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?\.)+[A-Za-z]{2,63}$`)
	safeSiteName       = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
	safeAbsFolder      = regexp.MustCompile(`^/[A-Za-z0-9._/-]*$`)
	safeProxyTarget    = regexp.MustCompile(`^https?://[A-Za-z0-9._-]+(:[0-9]{1,5})?(/[A-Za-z0-9._~:/?#@!$&()*+,=%-]*)?$`)
)

var webServicePackages = map[string]string{
	"nginx":         "nginx",
	"apache2":       "apache2",
	"httpd":         "httpd",
	"caddy":         "caddy",
	"openlitespeed": "openlitespeed",
	"lighttpd":      "lighttpd",
}

var pythonWebServers = map[string]bool{
	"uvicorn":  true,
	"gunicorn": true,
}

var webProcessNames = []string{"nginx", "apache", "httpd", "caddy", "litespeed", "lighttpd", "uvicorn", "gunicorn"}

var availableWebServerOrder = []struct {
	name string
}{
	{"apache2"},
	{"caddy"},
	{"openlitespeed"},
	{"lighttpd"},
	{"nginx"},
	{"uvicorn"},
	{"gunicorn"},
}

func isPythonWebServer(name string) bool {
	return pythonWebServers[name]
}

func pythonWebUnit(name string) string {
	return "decora-" + name
}

func webSpecFor(name string) (label, description, configDir, logAccess, logError string) {
	switch name {
	case "nginx":
		return "Nginx", "High-performance web server and reverse proxy", "/etc/nginx", "/var/log/nginx/access.log", "/var/log/nginx/error.log"
	case "apache2":
		return "Apache HTTP Server", "The classic, module-rich web server", "/etc/apache2", "/var/log/apache2/access.log", "/var/log/apache2/error.log"
	case "httpd":
		return "Apache HTTP Server", "The classic, module-rich web server", "/etc/httpd", "/var/log/httpd/access_log", "/var/log/httpd/error_log"
	case "caddy":
		return "Caddy", "Modern web server with automatic HTTPS", "/etc/caddy", "", ""
	case "openlitespeed":
		return "OpenLiteSpeed", "Event-driven server with built-in caching and web admin", "/usr/local/lsws/conf", "/usr/local/lsws/logs/access.log", "/usr/local/lsws/logs/error.log"
	case "lighttpd":
		return "Lighttpd", "Lightweight server for low-resource machines", "/etc/lighttpd", "/var/log/lighttpd/access.log", "/var/log/lighttpd/error.log"
	case "uvicorn":
		return "Uvicorn", "ASGI server for FastAPI and Starlette apps", "/etc/decora", "", "journal"
	case "gunicorn":
		return "Gunicorn", "WSGI server for Flask and Django apps", "/etc/decora", "", "journal"
	default:
		return name, "", "", "", ""
	}
}

func labelFor(name string) string {
	label, _, _, _, _ := webSpecFor(name)
	if label == "" {
		return name
	}
	return label
}

func webLogPath(name, kind string) string {
	_, _, _, logAccess, logError := webSpecFor(name)
	if kind == "access" {
		return logAccess
	}
	return logError
}

func (s *Service) WebServerStatus(ctx context.Context, serverID string) (WebServerStatus, error) {
	out, _, err := s.run(ctx, serverID, webServerStatusScript)
	if err != nil {
		return WebServerStatus{}, err
	}
	return parseWebServerStatus(out), nil
}

type siteDraft struct {
	path    string
	name    string
	enabled bool
	lines   []string
}

func parseWebServerStatus(out string) WebServerStatus {
	status := WebServerStatus{
		Installed:     []WebServerInfo{},
		Sites:         []WebServerSite{},
		Ports:         []ListeningPort{},
		Available:     []WebServerInfo{},
		ConfigFiles:   []string{},
		Prerequisites: []WebServerPrerequisite{},
	}
	type packageCheck struct {
		status string
		detail string
	}
	pkgChecks := map[string]packageCheck{}
	certs := map[string]WebServerCertificate{}
	installedNames := map[string]bool{}
	drafts := []siteDraft{}
	var current *siteDraft
	portLines := []string{}

	flush := func() {
		if current != nil {
			drafts = append(drafts, *current)
			current = nil
		}
	}

	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimRight(raw, "\r")
		switch {
		case strings.HasPrefix(line, "IP\t"):
			status.ServerIP = strings.TrimSpace(strings.TrimPrefix(line, "IP\t"))
		case strings.HasPrefix(line, "PREREQ\t"):
			fields := strings.Split(line, "\t")
			if len(fields) >= 3 {
				detail := ""
				if len(fields) > 3 {
					detail = strings.TrimSpace(strings.Join(fields[3:], "\t"))
				}
				status.Prerequisites = append(status.Prerequisites, WebServerPrerequisite{
					Key:    strings.TrimSpace(fields[1]),
					Label:  prerequisiteLabel(strings.TrimSpace(fields[1])),
					Status: strings.TrimSpace(fields[2]),
					Detail: detail,
				})
			}
		case strings.HasPrefix(line, "PKG\t"):
			fields := strings.Split(line, "\t")
			if len(fields) >= 4 {
				pkgChecks[strings.TrimSpace(fields[1])] = packageCheck{
					status: strings.TrimSpace(fields[2]),
					detail: strings.TrimSpace(fields[3]),
				}
			}
		case strings.HasPrefix(line, "SRV\t"):
			fields := strings.Split(line, "\t")
			if len(fields) >= 5 {
				info := buildWebServerInfo(fields[1], fields[2], fields[3], fields[4])
				status.Installed = append(status.Installed, info)
				installedNames[fields[1]] = true
			}
		case strings.HasPrefix(line, "PYSRV\t"):
			fields := strings.Split(line, "\t")
			if len(fields) >= 11 {
				info := buildPythonWebServerInfo(fields)
				status.Installed = append(status.Installed, info)
				installedNames[info.Name] = true
			}
		case strings.HasPrefix(line, "SITE\t"):
			flush()
			fields := strings.Split(line, "\t")
			if len(fields) >= 4 {
				current = &siteDraft{path: fields[1], name: fields[2], enabled: fields[3] == "1"}
			}
		case strings.HasPrefix(line, "C\t"):
			if current != nil {
				current.lines = append(current.lines, strings.TrimPrefix(line, "C\t"))
			}
		case line == "END":
			flush()
		case strings.HasPrefix(line, "CFG\t"):
			status.ConfigFiles = append(status.ConfigFiles, strings.TrimSpace(strings.TrimPrefix(line, "CFG\t")))
		case strings.HasPrefix(line, "CERT\t"):
			fields := strings.Split(line, "\t")
			if len(fields) >= 4 {
				cert := buildCertificate(fields[1], fields[2], fields[3])
				certs[cert.Path] = cert
			}
		case strings.HasPrefix(line, "PORT\t"):
			portLines = append(portLines, strings.TrimPrefix(line, "PORT\t"))
		}
	}
	flush()

	for _, draft := range drafts {
		status.Sites = append(status.Sites, buildWebServerSite(draft, certs, status.ServerIP))
	}
	status.Ports = parseListeningPorts(portLines)
	status.Available = availableWebServers(installedNames)
	pythonReady := true
	pipReady := true
	for _, prereq := range status.Prerequisites {
		if prereq.Key == "python" && prereq.Status != "ok" {
			pythonReady = false
		}
		if prereq.Key == "pip" && prereq.Status != "ok" {
			pipReady = false
		}
	}
	for i := range status.Available {
		name := status.Available[i].Name
		if isPythonWebServer(name) {
			switch {
			case pythonReady && pipReady:
				pkgChecks[name] = packageCheck{status: "available", detail: "Installed with pip using Python 3."}
			case !pythonReady:
				pkgChecks[name] = packageCheck{status: "missing", detail: "Python 3 is required before installing " + labelFor(name) + "."}
			default:
				pkgChecks[name] = packageCheck{status: "missing", detail: "pip is required before installing " + labelFor(name) + "."}
			}
		}
		if check, ok := pkgChecks[name]; ok {
			status.Available[i].PackageStatus = check.status
			status.Available[i].PackageDetail = check.detail
		} else {
			status.Available[i].PackageStatus = "unknown"
			status.Available[i].PackageDetail = "Package availability is checked during install."
		}
	}
	return status
}

func buildPythonWebServerInfo(fields []string) WebServerInfo {
	name := strings.TrimSpace(fields[1])
	label, description, configDir, logAccess, logError := webSpecFor(name)
	state := strings.TrimSpace(fields[4])
	port := parsePortNumber(fields[5])
	workers := parsePortNumber(fields[6])
	if workers <= 0 {
		workers = 1
	}
	app := strings.TrimSpace(fields[7])
	workDir := strings.TrimSpace(fields[8])
	configured := strings.TrimSpace(fields[9]) == "1"
	unit := strings.TrimSpace(fields[10])
	if unit == "" {
		unit = "/etc/systemd/system/" + pythonWebUnit(name) + ".service"
	}
	if configured && app == "" {
		app = "main:app"
	}
	return WebServerInfo{
		Name:         name,
		Label:        label,
		Version:      normalizeWebServerVersion(name, fields[2]),
		Active:       strings.TrimSpace(fields[3]) == "active",
		BootEnabled:  isEnabledState(state),
		BootState:    state,
		ConfigDir:    configDir,
		LogAccess:    logAccess,
		LogError:     logError,
		Description:  description,
		Package:      name,
		Kind:         "python",
		Unit:         unit,
		Configured:   configured,
		Port:         port,
		Workers:      workers,
		App:          app,
		WorkDir:      workDir,
		StartCommand: pythonStartCommand(name, app, port, workers),
		ConfigFile:   "/etc/decora/" + name + ".env",
	}
}

func parsePortNumber(raw string) int {
	value, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || value < 0 || value > 65535 {
		return 0
	}
	return value
}

func pythonStartCommand(name, app string, port, workers int) string {
	if port <= 0 || workers <= 0 || strings.TrimSpace(app) == "" {
		return ""
	}
	if name == "gunicorn" {
		return "gunicorn --bind 127.0.0.1:" + strconv.Itoa(port) + " --workers " + strconv.Itoa(workers) + " " + app
	}
	return "uvicorn " + app + " --host 127.0.0.1 --port " + strconv.Itoa(port) + " --workers " + strconv.Itoa(workers)
}

func prerequisiteLabel(key string) string {
	switch key {
	case "sudo":
		return "Privileged access"
	case "package_manager":
		return "Package manager"
	case "service_manager":
		return "Service manager"
	case "php_fpm":
		return "PHP-FPM"
	case "python":
		return "Python 3"
	case "pip":
		return "pip"
	default:
		return key
	}
}

func webPackageFor(name string) string {
	if pkg, ok := webServicePackages[name]; ok {
		return pkg
	}
	return name
}

func buildWebServerInfo(name, rawVersion, active, enabled string) WebServerInfo {
	label, description, configDir, logAccess, logError := webSpecFor(name)
	state := strings.TrimSpace(enabled)
	return WebServerInfo{
		Name:        name,
		Label:       label,
		Version:     normalizeWebServerVersion(name, rawVersion),
		Active:      strings.TrimSpace(active) == "active",
		BootEnabled: isEnabledState(state),
		BootState:   state,
		ConfigDir:   configDir,
		LogAccess:   logAccess,
		LogError:    logError,
		Description: description,
	}
}

func isEnabledState(state string) bool {
	return state == "enabled" || state == "enabled-runtime"
}

func normalizeWebServerVersion(name, raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	raw = strings.TrimSpace(strings.Split(raw, "\n")[0])
	switch name {
	case "nginx":
		if m := nginxVersionRe.FindStringSubmatch(raw); len(m) == 2 {
			if i := strings.Index(raw, "("); i >= 0 {
				return "v" + m[1] + " " + strings.TrimSpace(raw[i:])
			}
			return "v" + m[1]
		}
	case "apache2", "httpd":
		if m := apacheVersionRe.FindStringSubmatch(raw); len(m) == 2 {
			if i := strings.Index(raw, "("); i >= 0 {
				return "Apache/" + m[1] + " " + strings.TrimSpace(raw[i:])
			}
			return "Apache/" + m[1]
		}
	case "lighttpd":
		if m := lighttpdVersionRe.FindStringSubmatch(raw); len(m) == 2 {
			return "lighttpd/" + m[1]
		}
	case "caddy":
		if fields := strings.Fields(raw); len(fields) > 0 {
			return fields[0]
		}
	case "uvicorn", "gunicorn":
		if m := pythonVersionRe.FindStringSubmatch(raw); len(m) == 2 {
			return "v" + m[1]
		}
	}
	if len(raw) > 60 {
		return raw[:60]
	}
	return raw
}

func buildCertificate(path, subject, enddate string) WebServerCertificate {
	cert := WebServerCertificate{
		Path:    strings.TrimSpace(path),
		Subject: strings.TrimSpace(subject),
		Expires: strings.TrimSpace(enddate),
	}
	if cert.Expires != "" {
		if parsed, err := time.Parse("Jan _2 15:04:05 2006 MST", cert.Expires); err == nil {
			cert.Days = int(time.Until(parsed).Hours() / 24)
		}
	}
	return cert
}

func buildWebServerSite(draft siteDraft, certs map[string]WebServerCertificate, serverIP string) WebServerSite {
	site := WebServerSite{
		Name:       draft.name,
		ConfigPath: draft.path,
		Enabled:    draft.enabled,
		Domains:    []string{},
		ServerIP:   serverIP,
	}

	lines := make([]string, 0, len(draft.lines))
	for _, line := range draft.lines {
		clean := stripDirectiveComment(line)
		if strings.TrimSpace(clean) == "" {
			continue
		}
		lines = append(lines, clean)
	}
	joined := strings.Join(lines, " ")

	for _, match := range serverNameRe.FindAllStringSubmatch(joined, -1) {
		for _, domain := range strings.Fields(match[1]) {
			domain = strings.Trim(strings.TrimSpace(domain), `"'`)
			if domain == "" || domain == "_" {
				continue
			}
			if !containsString(site.Domains, domain) {
				site.Domains = append(site.Domains, domain)
			}
		}
	}

	for _, listen := range allMatches(listenRe, joined) {
		if strings.Contains(listen, "443") || listenSSLRe.MatchString(listen) {
			site.HTTPS = true
		}
		if strings.Contains(listen, "default_server") {
			site.Default = true
		}
	}
	if draft.name == "default" {
		site.Default = true
	}

	if roots := allMatches(rootRe, joined); len(roots) > 0 {
		site.Folder = strings.TrimSpace(roots[0])
	}
	if proxies := allMatches(proxyPassRe, joined); len(proxies) > 0 {
		site.ProxyTarget = strings.TrimSpace(proxies[0])
	}

	site.Kind = "static"
	if site.ProxyTarget != "" {
		site.Kind = "proxy"
	} else if len(allMatches(fastcgiPassRe, joined)) > 0 || containsPhpInclude(allMatches(includeRe, joined)) {
		site.Kind = "php"
	}

	if certPaths := allMatches(sslCertRe, joined); len(certPaths) > 0 {
		if cert, ok := certs[strings.TrimSpace(certPaths[0])]; ok {
			value := cert
			site.Certificate = &value
			site.HTTPS = true
		}
	}

	site.LogAccess, site.LogError = nginxLogPaths(joined)
	if site.LogAccess == "/var/log/nginx/access.log" || site.LogError == "/var/log/nginx/error.log" {
		site.SharedLogs = true
	}
	site.Lines = serverBlockRanges(draft.lines)
	return site
}

func stripDirectiveComment(line string) string {
	if i := strings.Index(line, "#"); i >= 0 {
		return line[:i]
	}
	return line
}

func serverBlockRanges(lines []string) string {
	ranges := []string{}
	depth := 0
	start := 0
	for i, line := range lines {
		clean := stripDirectiveComment(line)
		if start == 0 && serverBlockRe.MatchString(clean) {
			start = i + 1
		}
		if start != 0 {
			depth += strings.Count(clean, "{") - strings.Count(clean, "}")
			if depth <= 0 {
				ranges = append(ranges, fmt.Sprintf("%d-%d", start, i+1))
				start = 0
				depth = 0
			}
		}
	}
	return strings.Join(ranges, ", ")
}

func allMatches(re *regexp.Regexp, value string) []string {
	matches := re.FindAllStringSubmatch(value, -1)
	out := make([]string, 0, len(matches))
	for _, match := range matches {
		if len(match) > 1 {
			out = append(out, match[1])
		}
	}
	return out
}

func containsPhpInclude(includes []string) bool {
	for _, include := range includes {
		if strings.Contains(include, "php") || strings.Contains(include, "fastcgi") {
			return true
		}
	}
	return false
}

func nginxLogPaths(joined string) (access, errorLog string) {
	access = "/var/log/nginx/access.log"
	errorLog = "/var/log/nginx/error.log"
	if values := allMatches(accessLogRe, joined); len(values) > 0 {
		access = strings.TrimSpace(values[0])
	}
	if values := allMatches(errorLogRe, joined); len(values) > 0 {
		errorLog = strings.TrimSpace(values[0])
	}
	return access, errorLog
}

func parseListeningPorts(lines []string) []ListeningPort {
	matched := []ListeningPort{}
	fallback := []ListeningPort{}
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || !strings.Contains(trimmed, ":") {
			continue
		}
		if strings.HasPrefix(trimmed, "State") || strings.HasPrefix(trimmed, "Recv-Q") || strings.HasPrefix(trimmed, "Active") || strings.HasPrefix(trimmed, "Proto") {
			continue
		}
		port := webPortFromLine(trimmed)
		if hasWebProcess(trimmed) {
			matched = append(matched, port)
		} else if strings.Contains(trimmed, ":80 ") || strings.Contains(trimmed, ":443 ") {
			fallback = append(fallback, port)
		}
	}
	if len(matched) > 0 {
		return matched
	}
	return fallback
}

func webPortFromLine(line string) ListeningPort {
	fields := strings.Fields(line)
	port := ListeningPort{Raw: line, Proto: "tcp"}
	if len(fields) >= 4 {
		port.Local = fields[3]
	}
	if i := strings.Index(line, "users:("); i >= 0 {
		port.Process = strings.TrimSpace(line[i:])
	} else if len(fields) > 0 {
		port.Process = fields[len(fields)-1]
	}
	return port
}

func hasWebProcess(line string) bool {
	lower := strings.ToLower(line)
	for _, name := range webProcessNames {
		if strings.Contains(lower, name) {
			return true
		}
	}
	return false
}

func availableWebServers(installed map[string]bool) []WebServerInfo {
	out := []WebServerInfo{}
	apacheInstalled := installed["apache2"] || installed["httpd"]
	for _, spec := range availableWebServerOrder {
		if installed[spec.name] || (spec.name == "apache2" && apacheInstalled) {
			continue
		}
		label, description, configDir, logAccess, logError := webSpecFor(spec.name)
		info := WebServerInfo{
			Name:        spec.name,
			Label:       label,
			Description: description,
			ConfigDir:   configDir,
			LogAccess:   logAccess,
			LogError:    logError,
			Package:     webPackageFor(spec.name),
		}
		if isPythonWebServer(spec.name) {
			info.Kind = "python"
			info.Unit = "decora-" + spec.name + ".service"
			info.ConfigFile = "/etc/decora/" + spec.name + ".env"
		}
		out = append(out, info)
	}
	return out
}

func containsString(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

func webConfigTestCommand(name string) string {
	switch name {
	case "nginx":
		return "$SUDO nginx -t 2>&1"
	case "apache2":
		return "if command -v apache2ctl >/dev/null 2>&1; then $SUDO apache2ctl configtest 2>&1; else $SUDO apachectl configtest 2>&1; fi"
	case "httpd":
		return "$SUDO httpd -t 2>&1"
	case "caddy":
		return "$SUDO caddy validate --config /etc/caddy/Caddyfile 2>&1"
	case "lighttpd":
		return "$SUDO lighttpd -t -f /etc/lighttpd/lighttpd.conf 2>&1"
	case "openlitespeed":
		return "$SUDO /usr/local/lsws/bin/openlitespeed -t 2>&1"
	default:
		return ""
	}
}

var webBinaryPaths = map[string][]string{
	"nginx":         {"/usr/sbin/nginx", "/usr/local/sbin/nginx"},
	"apache2":       {"/usr/sbin/apache2", "/usr/sbin/httpd"},
	"httpd":         {"/usr/sbin/httpd", "/usr/sbin/apache2"},
	"caddy":         {"/usr/bin/caddy", "/usr/local/bin/caddy"},
	"openlitespeed": {"/usr/local/lsws/bin/openlitespeed"},
	"lighttpd":      {"/usr/sbin/lighttpd", "/usr/local/sbin/lighttpd"},
}

func webNotInstalledCondition(name string) string {
	cond := fmt.Sprintf("! command -v %s >/dev/null 2>&1 && ! systemctl cat %s >/dev/null 2>&1", quote(name), quote(name+".service"))
	for _, path := range webBinaryPaths[name] {
		cond += " && [ ! -x " + quote(path) + " ]"
	}
	return cond
}

func webActionPreamble(name string, requireInstalled bool) string {
	script := sudoPreamble +
		`if [ "$(id -u)" != "0" ] && [ -z "$SUDO" ]; then echo 'Root or passwordless sudo is required to manage web servers on this server.' >&2; exit 1; fi` + "\n"
	if requireInstalled {
		script += "if " + webNotInstalledCondition(name) + "; then echo " + quote(labelFor(name)+" is not installed on this server. Install it first.") + " >&2; exit 1; fi\n"
	}
	return script
}

func webInstallHint(name string) string {
	switch name {
	case "caddy":
		return "Caddy needs the official Caddy package repository on Debian/Ubuntu. Add the repository, refresh package lists, then try again."
	case "openlitespeed":
		return "OpenLiteSpeed needs the LiteSpeed package repository configured for this distribution. Add the repository, refresh package lists, then try again."
	default:
		return "Check the package sources and network connection, then try again."
	}
}

func installWebServerScript(name string) string {
	pkg := webServicePackages[name]
	rpmPkg := pkg
	if name == "apache2" {
		rpmPkg = "httpd"
	}
	label := labelFor(name)
	failure := "Could not install " + label + ". " + webInstallHint(name)
	return `if command -v apt-get >/dev/null 2>&1; then
$SUDO env DEBIAN_FRONTEND=noninteractive apt-get -y install ` + quote(pkg) + ` || { echo ` + quote(failure) + ` >&2; exit 1; }
elif command -v dnf >/dev/null 2>&1; then $SUDO dnf -y install ` + quote(rpmPkg) + ` || { echo ` + quote(failure) + ` >&2; exit 1; }
elif command -v yum >/dev/null 2>&1; then $SUDO yum -y install ` + quote(rpmPkg) + ` || { echo ` + quote(failure) + ` >&2; exit 1; }
elif command -v apk >/dev/null 2>&1; then $SUDO apk add ` + quote(pkg) + ` || { echo ` + quote(failure) + ` >&2; exit 1; }
else echo "No supported package manager found." >&2; exit 1
fi
if ` + webNotInstalledCondition(name) + `; then echo ` + quote(label+" package installed, but no command or service was found.") + ` >&2; exit 1; fi
if command -v systemctl >/dev/null 2>&1; then
  $SUDO systemctl enable ` + quote(name) + ` >/dev/null 2>&1 || true
  $SUDO systemctl start ` + quote(name) + ` >/dev/null 2>&1 || true
elif command -v service >/dev/null 2>&1; then
  $SUDO service ` + quote(name) + ` start >/dev/null 2>&1 || true
fi
echo ` + quote(label+" installed.") + `
`
}

func uninstallWebServerScript(name string) string {
	pkg := webServicePackages[name]
	rpmPkg := pkg
	if name == "apache2" {
		rpmPkg = "httpd"
	}
	label := labelFor(name)
	failure := "Could not uninstall " + label + ". Check the package manager output, then try again."
	return `$SUDO systemctl stop ` + quote(name) + ` >/dev/null 2>&1 || $SUDO service ` + quote(name) + ` stop >/dev/null 2>&1 || true
$SUDO systemctl disable ` + quote(name) + ` >/dev/null 2>&1 || true
if command -v apt-get >/dev/null 2>&1; then
$SUDO env DEBIAN_FRONTEND=noninteractive apt-get -y purge ` + quote(pkg) + ` || { echo ` + quote(failure) + ` >&2; exit 1; }
elif command -v dnf >/dev/null 2>&1; then $SUDO dnf -y remove ` + quote(rpmPkg) + ` || { echo ` + quote(failure) + ` >&2; exit 1; }
elif command -v yum >/dev/null 2>&1; then $SUDO yum -y remove ` + quote(rpmPkg) + ` || { echo ` + quote(failure) + ` >&2; exit 1; }
elif command -v apk >/dev/null 2>&1; then $SUDO apk del ` + quote(pkg) + ` || { echo ` + quote(failure) + ` >&2; exit 1; }
else echo "No supported package manager found." >&2; exit 1
fi
echo ` + quote(label+" removed.") + `
`
}

func pythonInstalledCondition(name string) string {
	return fmt.Sprintf("! command -v %s >/dev/null 2>&1 && ! python3 -c 'import %s' >/dev/null 2>&1", quote(name), name)
}

func pythonActionPreamble(name string, requireConfigured bool) string {
	script := sudoPreamble +
		`if [ "$(id -u)" != "0" ] && [ -z "$SUDO" ]; then echo 'Root or passwordless sudo is required to manage Python app servers on this server.' >&2; exit 1; fi` + "\n" +
		"if ! command -v python3 >/dev/null 2>&1; then echo 'Python 3 is required. Install it first, then try again.' >&2; exit 1; fi\n" +
		"if ! { python3 -m pip --version >/dev/null 2>&1 || command -v pip3 >/dev/null 2>&1; }; then echo 'pip is required. Install it first, then try again.' >&2; exit 1; fi\n"
	if requireConfigured {
		unit := pythonWebUnit(name)
		script += "if [ ! -f " + quote("/etc/decora/"+name+".env") + " ] || [ ! -f " + quote("/etc/systemd/system/"+unit+".service") + " ]; then echo " + quote(labelFor(name)+" is not configured yet. Configure it first.") + " >&2; exit 1; fi\n"
	}
	return script
}

func installPythonWebServerScript(name string) string {
	label := labelFor(name)
	return `pip_install() {
  if command -v python3 >/dev/null 2>&1 && python3 -m pip --version >/dev/null 2>&1; then
    $SUDO env PIP_BREAK_SYSTEM_PACKAGES=1 python3 -m pip install --upgrade ` + quote(name) + ` >/dev/null 2>&1 || \
    $SUDO python3 -m pip install --upgrade --break-system-packages ` + quote(name) + ` >/dev/null 2>&1 || \
    $SUDO python3 -m pip install --upgrade ` + quote(name) + ` >/dev/null 2>&1
  elif command -v pip3 >/dev/null 2>&1; then
    $SUDO env PIP_BREAK_SYSTEM_PACKAGES=1 pip3 install --upgrade ` + quote(name) + ` >/dev/null 2>&1 || $SUDO pip3 install --upgrade --break-system-packages ` + quote(name) + ` >/dev/null 2>&1 || $SUDO pip3 install --upgrade ` + quote(name) + ` >/dev/null 2>&1
  else
    return 1
  fi
}
if command -v ` + quote(name) + ` >/dev/null 2>&1 || python3 -c 'import ` + name + `' >/dev/null 2>&1; then
  echo ` + quote(label+" is already installed.") + `
  exit 0
fi
if ! pip_install; then
  echo ` + quote("Could not install "+label+" with pip. Check the network connection and Python pip setup, then try again.") + ` >&2
  exit 1
fi
if ` + pythonInstalledCondition(name) + `; then
  echo ` + quote(label+" package installed, but the module could not be imported.") + ` >&2
  exit 1
fi
echo ` + quote(label+" installed.") + `
`
}

func uninstallPythonWebServerScript(name string) string {
	label := labelFor(name)
	unit := pythonWebUnit(name)
	return `$SUDO systemctl stop ` + quote(unit) + ` >/dev/null 2>&1 || true
$SUDO systemctl disable ` + quote(unit) + ` >/dev/null 2>&1 || true
$SUDO rm -f ` + quote("/etc/systemd/system/"+unit+".service") + ` ` + quote("/etc/decora/"+name+".env") + `
if command -v systemctl >/dev/null 2>&1; then $SUDO systemctl daemon-reload >/dev/null 2>&1 || true; fi
if command -v python3 >/dev/null 2>&1 && python3 -m pip --version >/dev/null 2>&1; then
  $SUDO env PIP_BREAK_SYSTEM_PACKAGES=1 python3 -m pip uninstall -y ` + quote(name) + ` >/dev/null 2>&1 || $SUDO python3 -m pip uninstall -y --break-system-packages ` + quote(name) + ` >/dev/null 2>&1 || $SUDO python3 -m pip uninstall -y ` + quote(name) + ` >/dev/null 2>&1 || true
elif command -v pip3 >/dev/null 2>&1; then
  $SUDO env PIP_BREAK_SYSTEM_PACKAGES=1 pip3 uninstall -y ` + quote(name) + ` >/dev/null 2>&1 || $SUDO pip3 uninstall -y ` + quote(name) + ` >/dev/null 2>&1 || true
fi
echo ` + quote(label+" removed.") + `
`
}

func RunWebServerConfigureScript(in WebServerConfigureInput) (string, string, error) {
	name := strings.ToLower(strings.TrimSpace(in.Name))
	if !isPythonWebServer(name) {
		return "", "", fmt.Errorf("configure is only supported for uvicorn and gunicorn")
	}
	if in.Port < 1 || in.Port > 65535 {
		return "", "", errors.New("port must be between 1 and 65535")
	}
	if in.Workers < 1 || in.Workers > 32 {
		return "", "", errors.New("workers must be between 1 and 32")
	}
	rawApp := strings.TrimSpace(in.App)
	if rawApp == "" {
		return "", "", errors.New("enter the app module, for example main:app")
	}
	if !safePythonApp.MatchString(rawApp) || strings.Contains(rawApp, "..") {
		return "", "", errors.New("enter a valid app module or file path, for example main:app")
	}
	workDir := strings.TrimSpace(in.WorkDir)
	if workDir == "" {
		workDir = "/var/www"
	}
	if !safePythonWorkDir.MatchString(workDir) || strings.Contains(workDir, "..") {
		return "", "", errors.New("enter an absolute working folder without ..")
	}
	moduleTarget, normalizedDir, err := normalizePythonAppTarget(rawApp, workDir, name)
	if err != nil {
		return "", "", err
	}
	workDir = normalizedDir
	label := labelFor(name)
	unit := pythonWebUnit(name)
	var execStart string
	if name == "gunicorn" {
		execStart = "/usr/bin/env python3 -m gunicorn --bind 127.0.0.1:" + strconv.Itoa(in.Port) + " --workers " + strconv.Itoa(in.Workers) + " " + moduleTarget
	} else {
		execStart = "/usr/bin/env python3 -m uvicorn " + moduleTarget + " --host 127.0.0.1 --port " + strconv.Itoa(in.Port) + " --workers " + strconv.Itoa(in.Workers)
	}
	envContent := "PORT=" + strconv.Itoa(in.Port) + "\nWORKERS=" + strconv.Itoa(in.Workers) + "\nAPP=" + moduleTarget + "\nWORKDIR=" + workDir + "\n"
	unitContent := "[Unit]\nDescription=Decora " + label + " app server\nAfter=network.target\n\n" +
		"[Service]\nType=simple\n$UNIT_USER\nWorkingDirectory=" + workDir + "\nExecStart=" + execStart + "\nRestart=always\nRestartSec=3\n\n" +
		"[Install]\nWantedBy=multi-user.target\n"
	script := sudoPreamble +
		`if [ "$(id -u)" != "0" ] && [ -z "$SUDO" ]; then echo 'Root or passwordless sudo is required to configure Python app servers on this server.' >&2; exit 1; fi` + "\n" +
		"if ! command -v python3 >/dev/null 2>&1; then echo 'Python 3 is required. Install it first, then try again.' >&2; exit 1; fi\n" +
		"if ! { python3 -m pip --version >/dev/null 2>&1 || command -v pip3 >/dev/null 2>&1; }; then echo 'pip is required. Install it first, then try again.' >&2; exit 1; fi\n" +
		"if " + pythonInstalledCondition(name) + "; then echo " + quote(label+" is not installed on this server. Install it first.") + " >&2; exit 1; fi\n" +
		"if [ ! -d " + quote(workDir) + " ]; then echo " + quote("Working folder does not exist: "+workDir) + " >&2; exit 1; fi\n" +
		"if [ \"$(id -u)\" = \"0\" ]; then UNIT_USER=\"\"; else UNIT_USER=\"User=$(id -un)\"; fi\n" +
		"$SUDO mkdir -p /etc/decora\n" +
		"$SUDO tee " + quote("/etc/decora/"+name+".env") + " >/dev/null <<'DECORA_ENV'\n" + envContent + "DECORA_ENV\n" +
		"$SUDO tee " + quote("/etc/systemd/system/"+unit+".service") + " >/dev/null <<DECORA_UNIT\n" + unitContent + "DECORA_UNIT\n" +
		"$SUDO systemctl daemon-reload\n" +
		"$SUDO systemctl enable " + quote(unit) + " >/dev/null 2>&1 || true\n" +
		"if ! $SUDO systemctl restart " + quote(unit) + " >/dev/null 2>&1; then echo " + quote(label+" did not start. Check the app module, working folder and installed packages.") + " >&2; exit 1; fi\n" +
		"sleep 1\n" +
		"if ! $SUDO systemctl is-active --quiet " + quote(unit) + "; then echo " + quote(label+" did not stay running. Check the app module, working folder and installed packages.") + " >&2; $SUDO journalctl -u " + quote(unit) + " -n 20 --no-pager >&2 2>/dev/null || true; exit 1; fi\n" +
		"echo " + quote(fmt.Sprintf("%s is running on 127.0.0.1:%d with %d worker(s).", label, in.Port, in.Workers)) + "\n"
	return script, label + " configured", nil
}

func normalizePythonAppTarget(rawApp, workDir, engine string) (string, string, error) {
	app := rawApp
	attr := ""
	if i := strings.LastIndex(app, ":"); i >= 0 {
		attr = app[i+1:]
		app = app[:i]
	}
	if strings.Contains(app, "/") || strings.HasSuffix(app, ".py") {
		file := app
		if !strings.HasPrefix(file, "/") {
			file = strings.TrimRight(workDir, "/") + "/" + strings.TrimLeft(file, "/")
		}
		if strings.Contains(file, "..") || !safePythonWorkDir.MatchString(file) {
			return "", "", errors.New("enter a valid Python file path")
		}
		dir := file
		base := ""
		if i := strings.LastIndex(file, "/"); i >= 0 {
			dir = file[:i]
			if dir == "" {
				dir = "/"
			}
			base = file[i+1:]
		} else {
			base = file
			dir = "."
		}
		if dir != "/" {
			if dir == "." {
				dir = workDir
			}
		}
		base = strings.TrimSuffix(base, ".py")
		if base == "__init__" {
			if j := strings.LastIndex(strings.TrimRight(dir, "/"), "/"); j >= 0 {
				base = strings.TrimRight(dir, "/")[j+1:]
			}
		}
		if base == "" || !safePythonModule.MatchString(base) {
			return "", "", errors.New("the Python file name cannot be used as a module")
		}
		if attr == "" {
			if engine == "gunicorn" && (base == "wsgi" || strings.HasSuffix(file, "wsgi.py")) {
				attr = "application"
			} else {
				attr = "app"
			}
		}
		if !safePythonAttr.MatchString(attr) {
			return "", "", errors.New("enter a valid app attribute, for example app or application")
		}
		return base + ":" + attr, dir, nil
	}
	if !safePythonModule.MatchString(app) {
		return "", "", errors.New("enter a valid app module, for example main:app")
	}
	if attr == "" {
		if engine == "gunicorn" && strings.HasSuffix(app, ".wsgi") {
			attr = "application"
		} else {
			attr = "app"
		}
	}
	if !safePythonAttr.MatchString(attr) {
		return "", "", errors.New("enter a valid app attribute, for example app or application")
	}
	return app + ":" + attr, workDir, nil
}

func (s *Service) WebServerConfigure(ctx context.Context, serverID string, in WebServerConfigureInput) (WebServerActionResult, error) {
	script, message, err := RunWebServerConfigureScript(in)
	if err != nil {
		return WebServerActionResult{}, err
	}
	out, code, err := s.run(ctx, serverID, script)
	if err != nil {
		return WebServerActionResult{}, err
	}
	result := WebServerActionResult{Output: strings.TrimSpace(out), Message: message, ExitCode: code}
	if code != 0 {
		return result, errors.New(outputTail(out))
	}
	return result, nil
}

func RunWebServerActionScript(action, name string) (string, string, error) {
	name = strings.TrimSpace(name)
	if !safeWebServiceName.MatchString(name) {
		return "", "", fmt.Errorf("invalid web server name %q", name)
	}
	if _, known := webServicePackages[name]; !known && !isPythonWebServer(name) {
		return "", "", fmt.Errorf("unknown web server %q", name)
	}
	action = strings.ToLower(strings.TrimSpace(action))
	if isPythonWebServer(name) {
		return runPythonWebServerActionScript(action, name)
	}

	switch action {
	case "reload", "restart", "start", "stop":
		past := map[string]string{"reload": "Reloaded", "restart": "Restarted", "start": "Started", "stop": "Stopped"}[action]
		script := webActionPreamble(name, true) + fmt.Sprintf(
			"if $SUDO systemctl %s %s 2>/dev/null; then :; else $SUDO service %s %s; fi\necho %s",
			action, quote(name), quote(name), action, quote(past+" "+name),
		)
		return script, past + " " + name, nil
	case "enable", "disable":
		past := "Enabled"
		if action == "disable" {
			past = "Disabled"
		}
		script := webActionPreamble(name, true) + fmt.Sprintf("$SUDO systemctl %s %s\necho %s", action, quote(name), quote(past+" "+name))
		return script, past + " " + name, nil
	case "test":
		command := webConfigTestCommand(name)
		if command == "" {
			return "", "", fmt.Errorf("configuration test is not supported for %q", name)
		}
		return webActionPreamble(name, true) + command, "Configuration tested", nil
	case "install":
		return webActionPreamble(name, false) + installWebServerScript(name), labelFor(name) + " installed", nil
	case "uninstall":
		return webActionPreamble(name, true) + uninstallWebServerScript(name), labelFor(name) + " removed", nil
	default:
		return "", "", fmt.Errorf("unknown action %q", action)
	}
}

func runPythonWebServerActionScript(action, name string) (string, string, error) {
	label := labelFor(name)
	unit := pythonWebUnit(name)
	switch action {
	case "install":
		return pythonActionPreamble(name, false) + installPythonWebServerScript(name), label + " installed", nil
	case "uninstall":
		return pythonActionPreamble(name, false) + uninstallPythonWebServerScript(name), label + " removed", nil
	case "start", "restart", "reload", "stop":
		past := map[string]string{"start": "Started", "restart": "Restarted", "reload": "Reloaded", "stop": "Stopped"}[action]
		script := pythonActionPreamble(name, true) +
			"if ! $SUDO systemctl " + action + " " + quote(unit) + " >/dev/null 2>&1; then echo " +
			quote(label+" did not "+map[string]string{"start": "start", "restart": "restart", "reload": "reload", "stop": "stop"}[action]+". Check the service log and its configuration.") + " >&2; exit 1; fi\n" +
			"echo " + quote(past+" "+label) + "\n"
		return script, past + " " + label, nil
	case "enable", "disable":
		past := "Enabled"
		if action == "disable" {
			past = "Disabled"
		}
		script := pythonActionPreamble(name, true) + "$SUDO systemctl " + action + " " + quote(unit) + "\necho " + quote(past+" "+label) + "\n"
		return script, past + " " + label, nil
	case "test":
		script := pythonActionPreamble(name, true) +
			"python3 -c 'import " + name + "'\n" +
			"if command -v " + quote(name) + " >/dev/null 2>&1; then " + quote(name) + " --version; else python3 -m " + name + " --version; fi 2>&1\n" +
			"echo " + quote("Configuration tested") + "\n"
		return script, "Configuration tested", nil
	default:
		return "", "", fmt.Errorf("unknown action %q", action)
	}
}

func (s *Service) WebServerAction(ctx context.Context, serverID, action, name string) (WebServerActionResult, error) {
	script, message, err := RunWebServerActionScript(action, name)
	if err != nil {
		return WebServerActionResult{}, err
	}
	out, code, err := s.run(ctx, serverID, script)
	if err != nil {
		return WebServerActionResult{}, err
	}
	result := WebServerActionResult{Output: strings.TrimSpace(out), Message: message, ExitCode: code}
	if code != 0 {
		return result, errors.New(outputTail(out))
	}
	return result, nil
}

func (s *Service) WebServerLogs(ctx context.Context, serverID, name, kind string) (string, error) {
	name = strings.TrimSpace(name)
	if _, ok := webServicePackages[name]; !ok && !isPythonWebServer(name) {
		return "", fmt.Errorf("unknown web server %q", name)
	}
	kind = strings.ToLower(strings.TrimSpace(kind))
	if kind != "access" && kind != "error" {
		return "", fmt.Errorf("unknown log kind %q", kind)
	}
	if isPythonWebServer(name) {
		script := sudoMaybePreamble + "journalctl -u " + quote(pythonWebUnit(name)) + " -n 300 --no-pager 2>&1 | tail -n 300"
		out, _, err := s.run(ctx, serverID, script)
		if err != nil {
			return "", err
		}
		out = strings.TrimSpace(out)
		if out == "" {
			return "No log output yet.", nil
		}
		return out, nil
	}

	script := sudoMaybePreamble
	if path := webLogPath(name, kind); path != "" {
		script += "if [ -f " + quote(path) + " ]; then\n" +
			"if [ -r " + quote(path) + " ]; then tail -n 300 " + quote(path) + "; else $SUDO tail -n 300 " + quote(path) + " 2>&1; fi\n" +
			"else journalctl -u " + quote(name) + " -n 300 --no-pager 2>&1 | tail -n 300; fi"
	} else {
		script += "journalctl -u " + quote(name) + " -n 300 --no-pager 2>&1 | tail -n 300"
	}

	out, _, err := s.run(ctx, serverID, script)
	if err != nil {
		return "", err
	}
	out = strings.TrimSpace(out)
	if out == "" {
		return "No log output yet.", nil
	}
	return out, nil
}

func normalizeAddSiteInput(in WebServerAddSiteInput) (WebServerAddSiteInput, string, error) {
	in.Domain = strings.TrimSpace(in.Domain)
	in.Kind = strings.ToLower(strings.TrimSpace(in.Kind))
	in.Folder = strings.TrimSpace(in.Folder)
	in.Target = strings.TrimSpace(in.Target)

	if in.Kind == "" {
		in.Kind = "static"
	}
	if in.Kind != "static" && in.Kind != "php" && in.Kind != "proxy" {
		return in, "", errors.New("choose what the site serves")
	}
	if !safeWebDomain.MatchString(in.Domain) {
		return in, "", errors.New("enter a valid domain, for example example.com")
	}

	name := siteNameFor(in.Domain)
	if !safeSiteName.MatchString(name) {
		return in, "", errors.New("the domain cannot be used as a site name")
	}

	if in.Kind == "proxy" {
		if in.Target == "" {
			return in, "", errors.New("enter the address the site forwards to")
		}
		if !strings.Contains(in.Target, "://") {
			in.Target = "http://" + in.Target
		}
		if !safeProxyTarget.MatchString(in.Target) {
			return in, "", errors.New("enter a valid address, for example http://127.0.0.1:3000")
		}
	} else {
		if in.Folder == "" {
			in.Folder = "/var/www/" + name
		}
		if !safeAbsFolder.MatchString(in.Folder) || strings.Contains(in.Folder, "..") {
			return in, "", errors.New("enter an absolute folder path without ..")
		}
	}
	return in, name, nil
}

func siteNameFor(domain string) string {
	name := strings.TrimPrefix(domain, "*.")
	if strings.HasPrefix(domain, "*.") {
		name = "wildcard-" + name
	}
	return name
}

func (s *Service) AddWebServerSite(ctx context.Context, serverID string, in WebServerAddSiteInput) (WebServerActionResult, error) {
	in, name, err := normalizeAddSiteInput(in)
	if err != nil {
		return WebServerActionResult{}, err
	}

	configPath := "/etc/nginx/sites-available/" + name
	enabledPath := "/etc/nginx/sites-enabled/" + name
	config := nginxSiteConfig(in.Domain, in.Kind, in.Folder, in.Target)

	script := sudoPreamble
	if in.Kind != "proxy" {
		welcome := welcomePage(in.Domain)
		script += "$SUDO mkdir -p " + quote(in.Folder) + "\n"
		script += "if [ ! -e " + quote(in.Folder+"/index.html") + " ]; then printf '%s' " + quote(welcome) + " | $SUDO tee " + quote(in.Folder+"/index.html") + " >/dev/null; fi\n"
	}
	script += "cat > /tmp/decora-site.conf <<'DECORA_SITE_EOF'\n" + config + "\nDECORA_SITE_EOF\n"
	script += "if [ -e " + quote(configPath) + " ]; then site_existed=1; else site_existed=0; fi\n"
	script += "$SUDO cp /tmp/decora-site.conf " + quote(configPath) + "\n"
	script += "rm -f /tmp/decora-site.conf\n"
	script += "$SUDO ln -sf " + quote(configPath) + " " + quote(enabledPath) + "\n"
	script += "if $SUDO nginx -t >/tmp/decora-nginx-test 2>&1; then\n"
	script += "  $SUDO systemctl reload nginx 2>/dev/null || $SUDO service nginx reload 2>/dev/null || true\n"
	script += "  cat /tmp/decora-nginx-test\n"
	script += "  rm -f /tmp/decora-nginx-test\n"
	script += "  echo " + quote("Site "+in.Domain+" created.") + "\n"
	script += "else\n"
	script += "  cat /tmp/decora-nginx-test\n"
	script += "  rm -f /tmp/decora-nginx-test\n"
	script += "  $SUDO rm -f " + quote(enabledPath) + "\n"
	script += "  if [ \"$site_existed\" = \"0\" ]; then $SUDO rm -f " + quote(configPath) + "; fi\n"
	script += "  echo 'The configuration test failed, so the site was not enabled.' >&2\n"
	script += "  exit 1\n"
	script += "fi"

	out, code, err := s.run(ctx, serverID, script)
	if err != nil {
		return WebServerActionResult{}, err
	}
	result := WebServerActionResult{Output: strings.TrimSpace(out), Message: "Site " + in.Domain + " added", ExitCode: code}
	if code != 0 {
		return result, errors.New(outputTail(out))
	}
	return result, nil
}

func buildUpdateWebServerSiteScript(name string, in WebServerAddSiteInput) (string, string, error) {
	name = strings.TrimSpace(name)
	if !safeSiteName.MatchString(name) {
		return "", "", fmt.Errorf("invalid site name %q", name)
	}
	in, _, err := normalizeAddSiteInput(in)
	if err != nil {
		return "", "", err
	}

	configPath := "/etc/nginx/sites-available/" + name
	enabledPath := "/etc/nginx/sites-enabled/" + name
	config := nginxSiteConfig(in.Domain, in.Kind, in.Folder, in.Target)

	var b strings.Builder
	b.WriteString(sudoPreamble)
	if in.Kind != "proxy" {
		welcome := welcomePage(in.Domain)
		b.WriteString("$SUDO mkdir -p " + quote(in.Folder) + "\n")
		b.WriteString("if [ ! -e " + quote(in.Folder+"/index.html") + " ]; then printf '%s' " + quote(welcome) + " | $SUDO tee " + quote(in.Folder+"/index.html") + " >/dev/null; fi\n")
	}
	b.WriteString("BACKUP=/tmp/decora-site-backup-$$\n")
	b.WriteString("if [ -e " + quote(configPath) + " ]; then $SUDO cp " + quote(configPath) + " \"$BACKUP\"; had_config=1; else had_config=0; fi\n")
	b.WriteString("if [ -e " + quote(enabledPath) + " ]; then was_enabled=1; else was_enabled=0; fi\n")
	b.WriteString("cat > /tmp/decora-site-$$.conf <<'DECORA_SITE_EOF'\n" + config + "\nDECORA_SITE_EOF\n")
	b.WriteString("$SUDO cp /tmp/decora-site-$$.conf " + quote(configPath) + "\n")
	b.WriteString("rm -f /tmp/decora-site-$$.conf\n")
	b.WriteString("if $SUDO nginx -t >/tmp/decora-nginx-test 2>&1; then\n")
	b.WriteString("  if [ \"$was_enabled\" = \"1\" ]; then $SUDO systemctl reload nginx 2>/dev/null || $SUDO service nginx reload 2>/dev/null || true; fi\n")
	b.WriteString("  cat /tmp/decora-nginx-test\n")
	b.WriteString("  rm -f /tmp/decora-nginx-test \"$BACKUP\"\n")
	b.WriteString("  echo " + quote("Site "+in.Domain+" updated.") + "\n")
	b.WriteString("else\n")
	b.WriteString("  cat /tmp/decora-nginx-test\n")
	b.WriteString("  rm -f /tmp/decora-nginx-test\n")
	b.WriteString("  if [ \"$had_config\" = \"1\" ]; then $SUDO cp \"$BACKUP\" " + quote(configPath) + "; else $SUDO rm -f " + quote(configPath) + "; fi\n")
	b.WriteString("  rm -f \"$BACKUP\"\n")
	b.WriteString("  echo 'The configuration test failed, so the site was not changed.' >&2\n")
	b.WriteString("  exit 1\n")
	b.WriteString("fi")
	return b.String(), "Site " + in.Domain + " updated", nil
}

func (s *Service) UpdateWebServerSite(ctx context.Context, serverID, name string, in WebServerAddSiteInput) (WebServerActionResult, error) {
	script, message, err := buildUpdateWebServerSiteScript(name, in)
	if err != nil {
		return WebServerActionResult{}, err
	}
	out, code, err := s.run(ctx, serverID, script)
	if err != nil {
		return WebServerActionResult{}, err
	}
	result := WebServerActionResult{Output: strings.TrimSpace(out), Message: message, ExitCode: code}
	if code != 0 {
		return result, errors.New(outputTail(out))
	}
	return result, nil
}

func (s *Service) DeleteWebServerSite(ctx context.Context, serverID, name string) (WebServerActionResult, error) {
	name = strings.TrimSpace(name)
	if !safeSiteName.MatchString(name) {
		return WebServerActionResult{}, fmt.Errorf("invalid site name %q", name)
	}

	script := sudoPreamble +
		"$SUDO rm -f " + quote("/etc/nginx/sites-enabled/"+name) + " " + quote("/etc/nginx/sites-available/"+name) + "\n" +
		"if $SUDO nginx -t >/tmp/decora-nginx-test 2>&1; then\n" +
		"  $SUDO systemctl reload nginx 2>/dev/null || $SUDO service nginx reload 2>/dev/null || true\n" +
		"fi\n" +
		"cat /tmp/decora-nginx-test 2>/dev/null\n" +
		"rm -f /tmp/decora-nginx-test\n" +
		"echo " + quote("Site "+name+" removed.")

	out, code, err := s.run(ctx, serverID, script)
	if err != nil {
		return WebServerActionResult{}, err
	}
	result := WebServerActionResult{Output: strings.TrimSpace(out), Message: "Site " + name + " removed", ExitCode: code}
	if code != 0 {
		return result, errors.New(outputTail(out))
	}
	return result, nil
}

func (s *Service) PreviewWebServerSite(in WebServerAddSiteInput) (string, error) {
	in, _, err := normalizeAddSiteInput(in)
	if err != nil {
		return "", err
	}
	return nginxSiteConfig(in.Domain, in.Kind, in.Folder, in.Target), nil
}

func nginxSiteConfig(domain, kind, folder, target string) string {
	listen := "    listen 80;\n    listen [::]:80;\n"
	switch kind {
	case "proxy":
		return "server {\n" + listen + "    server_name " + domain + ";\n\n" +
			"    location / {\n" +
			"        proxy_pass " + target + ";\n" +
			"        proxy_http_version 1.1;\n" +
			"        proxy_set_header Host $host;\n" +
			"        proxy_set_header X-Real-IP $remote_addr;\n" +
			"        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;\n" +
			"        proxy_set_header X-Forwarded-Proto $scheme;\n" +
			"    }\n" +
			"}\n"
	case "php":
		return "server {\n" + listen + "    server_name " + domain + ";\n\n" +
			"    root " + folder + ";\n" +
			"    index index.php index.html index.htm;\n\n" +
			"    location / {\n" +
			"        try_files $uri $uri/ /index.php?$query_string;\n" +
			"    }\n\n" +
			"    location ~ \\.php$ {\n" +
			"        include snippets/fastcgi-php.conf;\n" +
			"        fastcgi_pass unix:/run/php/php-fpm.sock;\n" +
			"    }\n" +
			"}\n"
	default:
		return "server {\n" + listen + "    server_name " + domain + ";\n\n" +
			"    root " + folder + ";\n" +
			"    index index.html index.htm;\n\n" +
			"    location / {\n" +
			"        try_files $uri $uri/ =404;\n" +
			"    }\n" +
			"}\n"
	}
}

func welcomePage(domain string) string {
	return "<!doctype html>\n<html lang=\"en\">\n<head>\n<meta charset=\"utf-8\">\n<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n<title>" + domain + "</title>\n<style>body{font-family:system-ui,sans-serif;margin:0;display:grid;place-items:center;min-height:100vh;background:#f6f7f9;color:#1d232b}main{text-align:center;padding:32px}h1{margin:0 0 8px;font-size:28px}p{color:#667085}</style>\n</head>\n<body>\n<main>\n<h1>" + domain + "</h1>\n<p>Your site is ready.</p>\n</main>\n</body>\n</html>\n"
}

func outputTail(out string) string {
	out = strings.TrimSpace(out)
	if out == "" {
		return "the command failed"
	}
	if len(out) > 4000 {
		return "…" + out[len(out)-4000:]
	}
	return out
}
