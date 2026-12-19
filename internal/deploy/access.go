package deploy

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	AccessPortMin = 8000
	AccessPortMax = 8999
)

type DeployAccess struct {
	ProjectID    string `json:"projectId"`
	ServerID     string `json:"serverId"`
	Mode         string `json:"mode"` // auto, port, domain
	Port         int    `json:"port"`
	Domain       string `json:"domain,omitempty"`
	URL          string `json:"url,omitempty"`
	FirewallNote string `json:"firewallNote,omitempty"`
	Success      bool   `json:"success"`
	Message      string `json:"message,omitempty"`
	Error        string `json:"error,omitempty"`
	VhostPath    string `json:"vhostPath,omitempty"`
	UpdatedAt    string `json:"updatedAt,omitempty"`
}

type DeployAccessInput struct {
	Mode        string `json:"mode"` // auto, port, domain
	Port        int    `json:"port,omitempty"`
	Domain      string `json:"domain,omitempty"`
	AppPort     int    `json:"appPort,omitempty"`
	DisablePort bool   `json:"disablePort,omitempty"`
}

var safeAccessDomain = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$`)

func NormalizeAccessInput(in DeployAccessInput, existingPort int) (DeployAccessInput, error) {
	mode := strings.ToLower(strings.TrimSpace(in.Mode))
	if mode == "" {
		mode = "auto"
	}
	if mode != "auto" && mode != "port" && mode != "domain" {
		return in, errors.New("access mode must be auto, port or domain")
	}
	in.Mode = mode
	in.Domain = strings.ToLower(strings.TrimSpace(in.Domain))
	in.Domain = strings.TrimPrefix(strings.TrimPrefix(in.Domain, "https://"), "http://")
	in.Domain = strings.TrimSuffix(in.Domain, "/")
	if mode == "domain" && (in.Domain == "" || !safeAccessDomain.MatchString(in.Domain)) {
		return in, errors.New("enter a valid domain name, for example app.example.com")
	}
	if mode == "port" {
		if in.Port < AccessPortMin || in.Port > AccessPortMax {
			return in, fmt.Errorf("port must be between %d and %d", AccessPortMin, AccessPortMax)
		}
	}
	if mode == "domain" && in.DisablePort {
		in.Port = 0
	} else if mode == "domain" && in.Port == 0 {
		in.Port = existingPort
	}
	if in.AppPort != 0 && (in.AppPort < 1 || in.AppPort > 65535) {
		return in, errors.New("app port must be between 1 and 65535")
	}
	return in, nil
}

// ChooseFreePort picks the first free port in 8000-8999, skipping both ports
// already used by Decora projects and ports reported listening on the server.
func ChooseFreePort(used map[int]bool) int {
	for port := AccessPortMin; port <= AccessPortMax; port++ {
		if !used[port] {
			return port
		}
	}
	return 0
}

func ParseListeningPorts(out string) map[int]bool {
	used := map[int]bool{}
	re := regexp.MustCompile(`:(\d{4,5})\b`)
	for _, line := range strings.Split(out, "\n") {
		for _, match := range re.FindAllStringSubmatch(line, -1) {
			if n, err := strconv.Atoi(match[1]); err == nil {
				used[n] = true
			}
		}
	}
	return used
}

func BuildVhostName(rootFolder string) string {
	return "decora-" + slugify(rootFolder)
}

func BuildNginxVhost(rootFolder, stack, domain string, port int, docroot, phpSocket, appPort string) string {
	var listen string
	listens := []string{}
	if port > 0 {
		listens = append(listens, fmt.Sprintf("    listen %d;", port))
	}
	if strings.TrimSpace(domain) != "" {
		listens = append(listens, "    listen 80;")
	}
	if len(listens) == 0 {
		listens = append(listens, "    listen 80;")
	}
	listen = strings.Join(listens, "\n")
	var b strings.Builder
	b.WriteString("# Managed by Decora Deploy — " + rootFolder + "\n")
	b.WriteString("server {\n" + listen + "\n")
	if strings.TrimSpace(domain) != "" {
		b.WriteString("    server_name " + domain + ";\n")
	} else {
		b.WriteString("    server_name _;\n")
	}
	proxy := strings.TrimSpace(appPort)
	if proxy != "" && stack != "laravel" && stack != "wordpress" && stack != "php" && stack != "static" {
		b.WriteString("    location / {\n        proxy_pass http://127.0.0.1:" + proxy + ";\n        proxy_set_header Host $host;\n        proxy_set_header X-Real-IP $remote_addr;\n        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;\n        proxy_set_header X-Forwarded-Proto $scheme;\n    }\n")
		b.WriteString("}\n")
		return b.String()
	}
	b.WriteString("    root " + docroot + ";\n")
	b.WriteString("    index index.html index.php;\n")
	if stack == "laravel" {
		b.WriteString("    location / {\n        try_files $uri $uri/ /index.php?$query_string;\n    }\n")
	} else if stack == "static" {
		b.WriteString("    location / {\n        try_files $uri $uri/ =404;\n    }\n")
	} else {
		b.WriteString("    location / {\n        try_files $uri $uri/ /index.php?$query_string;\n    }\n")
	}
	if stack == "laravel" || stack == "wordpress" || stack == "php" {
		socket := strings.TrimSpace(phpSocket)
		if socket == "" {
			socket = "/run/php/php-fpm.sock"
		}
		b.WriteString("    location ~ \\.php$ {\n        include fastcgi_params;\n        fastcgi_param SCRIPT_FILENAME $document_root$fastcgi_script_name;\n        fastcgi_pass unix:" + socket + ";\n    }\n")
	}
	b.WriteString("}\n")
	return b.String()
}

func BuildAccessURL(ip string, port int, domain string) string {
	if strings.TrimSpace(domain) != "" {
		return "http://" + strings.TrimSpace(domain)
	}
	return fmt.Sprintf("http://%s:%d", strings.TrimSpace(ip), port)
}

func (s *Service) checkExternalHTTP(url string) error {
	client := s.httpClient
	if client == nil {
		client = &http.Client{Timeout: 12 * time.Second}
	}
	var last string
	for attempt := 0; attempt < 4; attempt++ {
		resp, err := client.Get(url)
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return nil
			}
			last = fmt.Sprintf("HTTP %d", resp.StatusCode)
		} else {
			last = err.Error()
		}
		time.Sleep(1500 * time.Millisecond)
	}
	return fmt.Errorf("external check %s did not return HTTP 200 (%s)", url, last)
}

// ExposeProject assigns an access URL to an existing deployed project without
// redeploying: writes nginx vhost, reloads nginx, checks external HTTP 200.
func (s *Service) ExposeProject(ctx context.Context, serverID, projectID string, in DeployAccessInput) (DeployAccess, error) {
	project, err := s.GetDeployProject(ctx, projectID)
	if err != nil {
		return DeployAccess{}, err
	}
	if project.ServerID != serverID {
		return DeployAccess{}, errors.New("project belongs to another server")
	}
	existing := s.getAccess(ctx, projectID)
	norm, err := NormalizeAccessInput(in, existing.Port)
	if err != nil {
		return DeployAccess{}, err
	}
	if norm.Mode == "domain" && existing.Mode == "port" && existing.Port > 0 && !norm.DisablePort {
		norm.Port = existing.Port
	}
	if s.remote == nil {
		return DeployAccess{}, errors.New("remote service is unavailable")
	}
	if norm.Mode == "auto" || (norm.Mode == "port" && norm.Port == 0) {
		used := s.usedAccessPorts(ctx, serverID)
		out, _ := s.remote.Exec(ctx, serverID, "ss -ltn 2>/dev/null || netstat -ltn 2>/dev/null || true")
		for p := range ParseListeningPorts(out.Output) {
			used[p] = true
		}
		norm.Port = ChooseFreePort(used)
		if norm.Port == 0 {
			return DeployAccess{}, errors.New("no free port left in 8000–8999; free a port or choose a domain")
		}
	} else if norm.Mode == "port" {
		used := s.usedAccessPorts(ctx, serverID)
		if used[norm.Port] {
			return DeployAccess{}, fmt.Errorf("port %d is already assigned to another Decora project; choose a free port", norm.Port)
		}
		if out, _ := s.remote.Exec(ctx, serverID, "ss -ltn 2>/dev/null || netstat -ltn 2>/dev/null || true"); out.Output != "" {
			if ParseListeningPorts(out.Output)[norm.Port] {
				return DeployAccess{}, fmt.Errorf("port %d is already in use by another service on this server; choose a free port", norm.Port)
			}
		}
	}
	base := deployBasePath(project.TargetPath, project.RootFolder)
	docroot := base
	if project.Mode == "managed" {
		docroot = base + "/current"
	}
	if project.Stack == "laravel" || project.Stack == "wordpress" || project.Stack == "php" {
		docroot = strings.TrimRight(docroot, "/") + "/public"
		if project.Mode == "managed" && project.Stack == "static" {
			docroot = base + "/current"
		}
	}
	phpSocket := ""
	if project.Stack == "laravel" || project.Stack == "wordpress" || project.Stack == "php" {
		if out, err := s.remote.Exec(ctx, serverID, `ls /run/php/php*-fpm.sock 2>/dev/null | head -n 1`); err == nil {
			phpSocket = strings.TrimSpace(out.Output)
		}
	}
	appPort := ""
	if norm.AppPort > 0 {
		appPort = strconv.Itoa(norm.AppPort)
	}
	if project.Stack == "docker" && appPort == "" {
		if out, err := s.remote.Exec(ctx, serverID, "cat "+shQuote(base+"/shared/decora-docker-port")+" 2>/dev/null"); err == nil {
			appPort = strings.TrimSpace(out.Output)
		}
		if appPort == "" {
			return DeployAccess{}, errors.New("this Docker project has no published app port yet; deploy it with Docker first")
		}
	}
	vhost := BuildNginxVhost(project.RootFolder, project.Stack, norm.Domain, norm.Port, docroot, phpSocket, appPort)
	vhostName := BuildVhostName(project.RootFolder)
	vhostPath := "/etc/nginx/sites-available/" + vhostName
	script := "set -e\n" + deployPermissionsPreamble() +
		"NGINX_TEST=\"nginx -t\"\n" +
		"cat > " + shQuote(vhostPath) + " <<'DECORA_VHOST'\n" + vhost + "DECORA_VHOST\n" +
		"$SUDO ln -sf " + shQuote(vhostPath) + " " + shQuote("/etc/nginx/sites-enabled/"+vhostName) + "\n" +
		"$SUDO nginx -t\n" +
		"$SUDO systemctl reload nginx\n"
	fwNote := ""
	if norm.Port > 0 {
		fw := "if command -v ufw >/dev/null 2>&1 && ufw status 2>/dev/null | grep -q 'Status: active'; then ufw allow " + strconv.Itoa(norm.Port) + "/tcp >/dev/null 2>&1 || true; echo 'firewall: ufw allowed " + strconv.Itoa(norm.Port) + "/tcp'; fi"
		fwNote = fmt.Sprintf("If UFW is active, allow %d/tcp (attempted automatically when sudo is available).", norm.Port)
		if out, err := s.remote.Exec(ctx, serverID, fw); err == nil {
			fwNote = strings.TrimSpace(out.Output)
			if fwNote == "" {
				fwNote = fmt.Sprintf("Port %d allowed in UFW if active.", norm.Port)
			}
		}
	}
	if out, err := s.remote.Exec(ctx, serverID, script); err != nil {
		return DeployAccess{}, fmt.Errorf("nginx vhost could not be applied: %w", err)
	} else if out.ExitCode != 0 {
		return DeployAccess{}, fmt.Errorf("nginx vhost failed: %s", strings.TrimSpace(out.Output))
	}
	ipOut, _ := s.remote.Exec(ctx, serverID, `hostname -I 2>/dev/null | awk '{print $1}'`)
	ip := strings.TrimSpace(ipOut.Output)
	url := BuildAccessURL(ip, norm.Port, norm.Domain)
	access := DeployAccess{ProjectID: projectID, ServerID: serverID, Mode: norm.Mode, Port: norm.Port, Domain: norm.Domain, URL: url, FirewallNote: fwNote, VhostPath: vhostPath, UpdatedAt: s.timestamp()}
	if err := s.checkExternalHTTP(url); err != nil {
		access.Error = err.Error()
		access.Message = "nginx vhost written, but external HTTP 200 check failed."
		return access, err
	}
	access.Success = true
	access.Message = "Live: " + url
	if err := s.saveAccess(ctx, access); err != nil {
		return access, err
	}
	return access, nil
}

func (s *Service) usedAccessPorts(ctx context.Context, serverID string) map[int]bool {
	used := map[int]bool{}
	rows, err := s.db.QueryContext(ctx, `SELECT port FROM deploy_access WHERE server_id = ? AND port > 0`, serverID)
	if err != nil {
		return used
	}
	defer rows.Close()
	for rows.Next() {
		var port int
		if rows.Scan(&port) == nil {
			used[port] = true
		}
	}
	return used
}

func (s *Service) getAccess(ctx context.Context, projectID string) DeployAccess {
	var a DeployAccess
	_ = s.db.QueryRowContext(ctx, `SELECT project_id, server_id, mode, port, domain, url, firewall_note, updated_at FROM deploy_access WHERE project_id = ?`, projectID).
		Scan(&a.ProjectID, &a.ServerID, &a.Mode, &a.Port, &a.Domain, &a.URL, &a.FirewallNote, &a.UpdatedAt)
	return a
}

func (s *Service) saveAccess(ctx context.Context, a DeployAccess) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO deploy_access (project_id, server_id, mode, port, domain, url, firewall_note, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(project_id) DO UPDATE SET mode=excluded.mode, port=excluded.port, domain=excluded.domain,
		url=excluded.url, firewall_note=excluded.firewall_note, updated_at=excluded.updated_at`,
		a.ProjectID, a.ServerID, a.Mode, a.Port, a.Domain, a.URL, a.FirewallNote, a.UpdatedAt)
	return err
}

func (s *Service) AccessForProject(ctx context.Context, serverID, projectID string) (DeployAccess, error) {
	project, err := s.GetDeployProject(ctx, projectID)
	if err != nil {
		return DeployAccess{}, err
	}
	if project.ServerID != serverID {
		return DeployAccess{}, errors.New("project belongs to another server")
	}
	access := s.getAccess(ctx, projectID)
	access.ServerID = serverID
	access.ProjectID = projectID
	return access, nil
}
