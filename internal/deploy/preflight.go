package deploy

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

type PermissionCheck struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Status string `json:"status"` // ok, missing, warning
	Detail string `json:"detail"`
}

type DeployPreflight struct {
	ServerID   string            `json:"serverId"`
	TargetPath string            `json:"targetPath"`
	RootFolder string            `json:"rootFolder"`
	User       string            `json:"user"`
	Checks     []PermissionCheck `json:"checks"`
	Missing    []string          `json:"missing"`
	FixScript  string            `json:"fixScript"`
	CanApply   bool              `json:"canApply"`
	Summary    string            `json:"summary"`
}

const preflightScript = `USER_NAME=$(id -un)
if [ "$(id -u)" = "0" ]; then SUDO_OK=1; SUDO_LABEL="root"; elif command -v sudo >/dev/null 2>&1 && sudo -n true 2>/dev/null; then SUDO_OK=1; SUDO_LABEL="passwordless sudo"; else SUDO_OK=0; SUDO_LABEL="none"; fi
BASE=__BASE__
PARENT=$(dirname "$BASE")
printf 'USER\t%s\n' "$USER_NAME"
printf 'SUDO\t%s\t%s\n' "$SUDO_OK" "$SUDO_LABEL"
if [ -d "$BASE" ]; then
  if [ -w "$BASE" ]; then printf 'BASE_DIR\tdir-writable\t%s\n' "$BASE"; else printf 'BASE_DIR\texists-not-writable\t%s\n' "$BASE"; fi
elif [ -d "$PARENT" ] && [ -w "$PARENT" ]; then printf 'BASE_DIR\tparent-writable\t%s\n' "$PARENT"
elif [ "$SUDO_OK" = "1" ]; then printf 'BASE_DIR\tsudo-creatable\t%s\n' "$BASE"
else printf 'BASE_DIR\tmissing-no-access\t%s\n' "$BASE"; fi
if command -v nginx >/dev/null 2>&1; then
  if systemctl is-active --quiet nginx 2>/dev/null || pgrep -x nginx >/dev/null 2>&1; then printf 'NGINX\tactive\tnginx running\n'; else printf 'NGINX\tstopped\tnginx is installed but not running\n'; fi
  if [ -w /etc/nginx/sites-available ] 2>/dev/null || [ "$SUDO_OK" = "1" ]; then printf 'NGINX_CONFIG\tok\tnginx config writable via %s\n' "$USER_NAME"; else printf 'NGINX_CONFIG\tdenied\tnginx config directory is not writable by %s\n' "$USER_NAME"; fi
  if [ "$SUDO_OK" = "1" ] || sudo -n systemctl reload nginx >/dev/null 2>&1; then printf 'NGINX_RELOAD\tok\tnginx reload available\n'; else printf 'NGINX_RELOAD\tdenied\tnginx reload requires root or sudoers permission\n'; fi
else printf 'NGINX\tmissing\tnginx is not installed\n'; printf 'NGINX_CONFIG\tmissing\tnginx not installed\n'; printf 'NGINX_RELOAD\tmissing\tnginx not installed\n'; fi
if [ "$SUDO_OK" = "1" ]; then printf 'OWNERSHIP\tok\nownership can be set via sudo/root\n'; else printf 'OWNERSHIP\twarning\townership cannot be changed without root/sudo; existing writable folder is used\n'; fi
`

func parsePreflight(out, user, targetPath, rootFolder string) DeployPreflight {
	result := DeployPreflight{
		TargetPath: targetPath, RootFolder: rootFolder, User: user,
		Checks: []PermissionCheck{}, Missing: []string{},
	}
	base := deployBasePath(targetPath, rootFolder)
	seenUser := ""
	baseStatus := ""
	sudoOK := false
	sudoLabel := ""
	for _, raw := range strings.Split(out, "\n") {
		fields := strings.Split(strings.TrimSpace(raw), "\t")
		if len(fields) < 2 {
			continue
		}
		switch fields[0] {
		case "USER":
			seenUser = fields[1]
		case "SUDO":
			sudoOK = fields[1] == "1"
			if len(fields) > 2 {
				sudoLabel = fields[2]
			}
		case "BASE_DIR":
			baseStatus = fields[1]
		case "NGINX":
			status, detail := fields[1], strings.Join(fields[1:], " ")
			if len(fields) > 2 {
				detail = strings.Join(fields[2:], " ")
			}
			if status == "active" {
				result.Checks = append(result.Checks, PermissionCheck{ID: "nginx", Label: "Web server", Status: "ok", Detail: detail})
			} else {
				result.Checks = append(result.Checks, PermissionCheck{ID: "nginx", Label: "Web server", Status: "missing", Detail: detail})
				result.Missing = append(result.Missing, "Web server (nginx) is not running: "+detail)
			}
		case "NGINX_CONFIG":
			if fields[1] == "ok" {
				result.Checks = append(result.Checks, PermissionCheck{ID: "nginx_config", Label: "nginx configuration", Status: "ok", Detail: strings.Join(fields[2:], " ")})
			} else {
				result.Checks = append(result.Checks, PermissionCheck{ID: "nginx_config", Label: "nginx configuration", Status: "missing", Detail: strings.Join(fields[2:], " ")})
				result.Missing = append(result.Missing, "Cannot write nginx site configuration for "+seenUser+": "+strings.Join(fields[2:], " "))
			}
		case "NGINX_RELOAD":
			if fields[1] == "ok" {
				result.Checks = append(result.Checks, PermissionCheck{ID: "nginx_reload", Label: "nginx reload", Status: "ok", Detail: strings.Join(fields[2:], " ")})
			} else {
				result.Checks = append(result.Checks, PermissionCheck{ID: "nginx_reload", Label: "nginx reload", Status: "missing", Detail: strings.Join(fields[2:], " ")})
				result.Missing = append(result.Missing, "Cannot reload nginx as "+seenUser+": "+strings.Join(fields[2:], " "))
			}
		case "OWNERSHIP":
			if fields[1] == "ok" {
				result.Checks = append(result.Checks, PermissionCheck{ID: "ownership", Label: "Folder ownership", Status: "ok", Detail: strings.Join(fields[2:], " ")})
			} else {
				result.Checks = append(result.Checks, PermissionCheck{ID: "ownership", Label: "Folder ownership", Status: "warning", Detail: strings.Join(fields[2:], " ")})
			}
		}
	}
	if seenUser != "" && result.User == "" {
		result.User = seenUser
	}
	if result.User == "" {
		result.User = user
	}
	switch baseStatus {
	case "dir-writable", "parent-writable":
		result.Checks = append(result.Checks, PermissionCheck{ID: "base_dir", Label: "Deployment folder", Status: "ok", Detail: "Writable: " + base})
	case "sudo-creatable":
		result.Checks = append(result.Checks, PermissionCheck{ID: "base_dir", Label: "Deployment folder", Status: "ok", Detail: "Will be created with sudo/root: " + base})
		result.CanApply = sudoOK
	default:
		result.Checks = append(result.Checks, PermissionCheck{ID: "base_dir", Label: "Deployment folder", Status: "missing", Detail: "Cannot create or write " + base + " as " + result.User})
		result.Missing = append(result.Missing, "Cannot create or write "+base+" as "+result.User+" (permission denied)")
	}
	if sudoOK {
		result.CanApply = true
		result.Checks = append(result.Checks, PermissionCheck{ID: "sudo", Label: "Elevated permissions", Status: "ok", Detail: "Available: " + sudoLabel})
	} else {
		result.Checks = append(result.Checks, PermissionCheck{ID: "sudo", Label: "Elevated permissions", Status: "missing", Detail: "No root or passwordless sudo available"})
		if len(result.Missing) > 0 {
			result.Missing = append(result.Missing, "No root or passwordless sudo: Decora cannot create /var/www folders or reload nginx automatically")
		}
	}
	result.FixScript = BuildPermissionFixScript(result.User, targetPath, rootFolder)
	if len(result.Missing) == 0 {
		result.Summary = "All deploy permissions look good."
	} else {
		result.Summary = fmt.Sprintf("%d permission issue(s) found. Generate/Apply fix before deploying.", len(result.Missing))
	}
	return result
}

// BuildPermissionFixScript produces exact root/admin commands to create the
// deployment folder, set deploy:www-data ownership/modes and grant nginx reload.
func BuildPermissionFixScript(user, targetPath, rootFolder string) string {
	user = strings.TrimSpace(user)
	if user == "" {
		user = "deploy"
	}
	base := deployBasePath(targetPath, rootFolder)
	return fmt.Sprintf(`# Run as root/admin for Decora Deploy (%s)
mkdir -p %s %s
chown -R %s %s
chmod -R ug+rwX,o+rX %s
chmod -R ug+rwX,o+rX %s
# Optional: let %s reload nginx without a full sudo shell
cat > /etc/sudoers.d/decora-deploy-%s <<'SUDOERS'
%s ALL=(root) NOPASSWD: /usr/bin/systemctl reload nginx, /usr/sbin/nginx -t
SUDOERS
chmod 440 /etc/sudoers.d/decora-deploy-%s
`, user, shQuote(base+"/releases"), shQuote(base+"/shared/storage"), shQuote(user+":www-data"), shQuote(base), shQuote(base), shQuote(base+"/shared/storage"), user, slugify(user), user, slugify(user))
}

func (s *Service) Preflight(ctx context.Context, serverID string, project DeployProject) (DeployPreflight, error) {
	serverID = strings.TrimSpace(serverID)
	if serverID == "" {
		return DeployPreflight{}, errors.New("server is required")
	}
	target, err := normalizeTargetPath(project.TargetPath)
	if err != nil {
		return DeployPreflight{}, err
	}
	root, err := normalizeRootFolder(project.RootFolder)
	if err != nil {
		return DeployPreflight{}, err
	}
	if s.remote == nil {
		return DeployPreflight{}, errors.New("remote service is unavailable")
	}
	script := strings.ReplaceAll(preflightScript, "__BASE__", shQuote(deployBasePath(target, root)))
	result, err := s.remote.Exec(ctx, serverID, script)
	if err != nil {
		return DeployPreflight{}, fmt.Errorf("preflight check failed: %w", err)
	}
	pre := parsePreflight(result.Output, "", target, root)
	pre.ServerID = serverID
	if strings.EqualFold(strings.TrimSpace(project.Stack), "docker") {
		if err := s.dockerPreflight(ctx, serverID, &pre); err != nil {
			return DeployPreflight{}, fmt.Errorf("docker preflight check failed: %w", err)
		}
	}
	if strings.EqualFold(strings.TrimSpace(project.Stack), "python") {
		if err := s.pythonPreflight(ctx, serverID, &pre); err != nil {
			return DeployPreflight{}, fmt.Errorf("python preflight check failed: %w", err)
		}
	}
	return pre, nil
}

// DockerFixCommands returns admin commands for Docker deploy prerequisites.
// They are appended only for Docker projects when preflight finds a gap.
func DockerFixCommands(user string) string {
	user = strings.TrimSpace(user)
	if user == "" {
		user = "deploy"
	}
	return fmt.Sprintf(`
# Docker: make sure the daemon is running and the deploy user can use it
systemctl enable --now docker
if command -v usermod >/dev/null 2>&1; then usermod -aG docker %s; fi
`, shQuote(user))
}

const dockerPreflightScript = `if ! command -v docker >/dev/null 2>&1; then
  printf 'DOCKER	missing	Docker is not installed\n'
else
  printf 'DOCKER	ok	Docker is installed\n'
  if docker info >/dev/null 2>&1; then printf 'DOCKER_DAEMON	ok	Docker daemon is running\n'; else printf 'DOCKER_DAEMON	denied	Docker daemon is not running or this user cannot access it\n'; fi
  if docker compose version >/dev/null 2>&1; then printf 'DOCKER_COMPOSE	ok	Docker Compose is available\n'; else printf 'DOCKER_COMPOSE	missing	Docker Compose plugin is not installed\n'; fi
fi
`

func (s *Service) dockerPreflight(ctx context.Context, serverID string, pre *DeployPreflight) error {
	res, err := s.remote.Exec(ctx, serverID, dockerPreflightScript)
	if err != nil {
		return err
	}
	installed := false
	daemonOK := false
	composeOK := false
	for _, raw := range strings.Split(res.Output, "\n") {
		fields := strings.Split(strings.TrimSpace(raw), "\t")
		if len(fields) < 2 {
			continue
		}
		switch fields[0] {
		case "DOCKER":
			installed = fields[1] == "ok"
			if installed {
				pre.Checks = append(pre.Checks, PermissionCheck{ID: "docker", Label: "Docker", Status: "ok", Detail: "Docker is installed"})
			} else {
				pre.Checks = append(pre.Checks, PermissionCheck{ID: "docker", Label: "Docker", Status: "missing", Detail: "Docker is not installed"})
				pre.Missing = append(pre.Missing, "Docker is not installed on this server. Install Docker Engine and the Compose plugin before deploying with Docker.")
			}
		case "DOCKER_DAEMON":
			daemonOK = fields[1] == "ok"
			if installed {
				if daemonOK {
					pre.Checks = append(pre.Checks, PermissionCheck{ID: "docker_daemon", Label: "Docker daemon", Status: "ok", Detail: "Docker daemon is running"})
				} else {
					pre.Checks = append(pre.Checks, PermissionCheck{ID: "docker_daemon", Label: "Docker daemon", Status: "missing", Detail: "Docker daemon is not running or not accessible"})
					pre.Missing = append(pre.Missing, "Docker daemon is not running or not accessible for "+pre.User+": start Docker and allow the deploy user in the docker group.")
				}
			}
		case "DOCKER_COMPOSE":
			composeOK = fields[1] == "ok"
			if installed {
				if composeOK {
					pre.Checks = append(pre.Checks, PermissionCheck{ID: "docker_compose", Label: "Docker Compose", Status: "ok", Detail: "Docker Compose is available"})
				} else {
					pre.Checks = append(pre.Checks, PermissionCheck{ID: "docker_compose", Label: "Docker Compose", Status: "missing", Detail: "Docker Compose plugin is missing"})
					pre.Missing = append(pre.Missing, "Docker Compose plugin is missing on this server. Install docker-compose-plugin, then press Re-check.")
				}
			}
		}
	}
	if installed && (!daemonOK || !composeOK) {
		pre.FixScript += DockerFixCommands(pre.User)
	}
	if len(pre.Missing) == 0 {
		pre.Summary = "All deploy permissions look good."
	} else {
		pre.Summary = fmt.Sprintf("%d permission issue(s) found. Generate/Apply fix before deploying.", len(pre.Missing))
	}
	return nil
}

// BuildApplyPreflightScript wraps the generated fix script so it runs only
// when the signed-in session already has root or passwordless sudo.
func BuildApplyPreflightScript(user, targetPath, rootFolder string) string {
	return buildApplyScript(BuildPermissionFixScript(user, targetPath, rootFolder))
}

func buildApplyScript(fix string) string {
	return fmt.Sprintf(`if [ "$(id -u)" = "0" ]; then
  bash -c %s
elif command -v sudo >/dev/null 2>&1 && sudo -n true 2>/dev/null; then
  sudo -n bash -c %s
else
  echo 'Decora cannot apply this fix: no root or passwordless sudo is available. Copy the fix commands and run them as an administrator.' >&2
  exit 1
fi
`, shQuote(fix), shQuote(fix))
}

func (s *Service) ApplyPreflightFix(ctx context.Context, serverID string, project DeployProject) (string, error) {
	serverID = strings.TrimSpace(serverID)
	if serverID == "" {
		return "", errors.New("server is required")
	}
	target, err := normalizeTargetPath(project.TargetPath)
	if err != nil {
		return "", err
	}
	root, err := normalizeRootFolder(project.RootFolder)
	if err != nil {
		return "", err
	}
	if s.remote == nil {
		return "", errors.New("remote service is unavailable")
	}
	pre, err := s.Preflight(ctx, serverID, project)
	if err != nil {
		return "", err
	}
	if !pre.CanApply {
		return "", errors.New("Decora cannot apply this fix on this connection: no root or passwordless sudo. Copy the generated commands and run them as an administrator.")
	}
	fix := BuildPermissionFixScript(pre.User, target, root)
	if strings.EqualFold(strings.TrimSpace(project.Stack), "docker") {
		fix += DockerFixCommands(pre.User)
	}
	if strings.EqualFold(strings.TrimSpace(project.Stack), "python") {
		fix += PythonFixCommands(pre.User)
	}
	script := buildApplyScript(fix)
	result, err := s.remote.Exec(ctx, serverID, script)
	if err != nil {
		return "", fmt.Errorf("permission fix failed: %w", err)
	}
	if result.ExitCode != 0 {
		return result.Output, errors.New("permission fix failed; review the output or run the copied commands as an administrator")
	}
	return result.Output, nil
}
