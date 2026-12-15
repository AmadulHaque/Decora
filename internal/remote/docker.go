package remote

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

type DockerContainer struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Image     string `json:"image"`
	State     string `json:"state"`
	Status    string `json:"status"`
	Ports     string `json:"ports"`
	CPU       string `json:"cpu"`
	Mem       string `json:"mem"`
	CreatedAt string `json:"createdAt"`
}

type DockerImage struct {
	ID         string `json:"id"`
	Repository string `json:"repository"`
	Tag        string `json:"tag"`
	Size       string `json:"size"`
	Created    string `json:"created"`
}

type DockerVolume struct {
	Name       string `json:"name"`
	Driver     string `json:"driver"`
	Mountpoint string `json:"mountpoint"`
}

type DockerNetwork struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Driver string `json:"driver"`
	Scope  string `json:"scope"`
}

type DockerDiskUsage struct {
	Type        string `json:"type"`
	Total       string `json:"total"`
	Active      string `json:"active"`
	Size        string `json:"size"`
	Reclaimable string `json:"reclaimable"`
}

type DockerInstalledApp struct {
	ID    string `json:"id"`
	Port  int    `json:"port"`
	State string `json:"state"`
}

type DockerStatus struct {
	Installed  bool                 `json:"installed"`
	Version    string               `json:"version"`
	Active     bool                 `json:"active"`
	Compose    bool                 `json:"compose"`
	Containers []DockerContainer    `json:"containers"`
	Images     []DockerImage        `json:"images"`
	Volumes    []DockerVolume       `json:"volumes"`
	Networks   []DockerNetwork      `json:"networks"`
	DiskUsage  []DockerDiskUsage    `json:"diskUsage"`
	Apps       []DockerInstalledApp `json:"apps"`
}

type DockerActionInput struct {
	Action  string `json:"action"`
	ID      string `json:"id"`
	Image   string `json:"image"`
	Name    string `json:"name"`
	Ports   string `json:"ports"`
	Env     string `json:"env"`
	Command string `json:"command"`
	Restart string `json:"restart"`
	App     string `json:"app"`
	Port    int    `json:"port"`
	Prune   string `json:"prune"`
	Driver  string `json:"driver"`
}

const dockerStatusScript = `
if command -v docker >/dev/null 2>&1; then
  printf 'INSTALLED\t1\n'
  printf 'VERSION\t%s\n' "$(docker --version 2>/dev/null | head -1)"
  DOCKER=""
  if docker info >/dev/null 2>&1; then
    DOCKER="docker"
  elif command -v sudo >/dev/null 2>&1 && sudo -n docker info >/dev/null 2>&1; then
    DOCKER="sudo -n docker"
  fi
  if [ -n "$DOCKER" ]; then
    printf 'ACTIVE\t1\n'
    if $DOCKER compose version >/dev/null 2>&1; then printf 'COMPOSE\t1\n'; else printf 'COMPOSE\t0\n'; fi
    $DOCKER ps -a --format 'CTR	{{.ID}}	{{.Names}}	{{.Image}}	{{.State}}	{{.Status}}	{{.Ports}}	{{.CreatedAt}}' 2>/dev/null
    $DOCKER images --format 'IMG	{{.ID}}	{{.Repository}}	{{.Tag}}	{{.Size}}	{{.CreatedSince}}' 2>/dev/null
    $DOCKER volume ls --format 'VOL	{{.Name}}	{{.Driver}}	{{.Mountpoint}}' 2>/dev/null
    $DOCKER network ls --format 'NET	{{.ID}}	{{.Name}}	{{.Driver}}	{{.Scope}}' 2>/dev/null
    $DOCKER system df --format 'DF	{{.Type}}	{{.TotalCount}}	{{.Active}}	{{.Size}}	{{.Reclaimable}}' 2>/dev/null
    $DOCKER stats --no-stream --format 'STAT	{{.ID}}	{{.CPUPerc}}	{{.MemUsage}}' 2>/dev/null
    APPS_ROOT=/opt/daystack-apps
    if [ -d "$APPS_ROOT" ]; then
      for dir in "$APPS_ROOT"/*; do
        [ -d "$dir" ] || continue
        app=$(basename "$dir")
        port=$(cat "$dir/.port" 2>/dev/null || true)
        states=$($DOCKER ps -a --filter "label=com.docker.compose.project=daystack-$app" --format '{{.State}}' 2>/dev/null)
        if echo "$states" | grep -q '^running$'; then
          state=running
        elif [ -n "$states" ]; then
          state=stopped
        else
          state=missing
        fi
        printf 'APP\t%s\t%s\t%s\n' "$app" "$port" "$state"
      done
    fi
  else
    printf 'ACTIVE\t0\n'
  fi
else
  printf 'INSTALLED\t0\n'
fi
`

const dockerInstallScript = `if command -v docker >/dev/null 2>&1; then
  echo 'Docker is already installed.'
  exit 0
fi
if command -v curl >/dev/null 2>&1; then
  curl -fsSL https://get.docker.com -o /tmp/daystack-docker-install.sh
elif command -v wget >/dev/null 2>&1; then
  wget -qO /tmp/daystack-docker-install.sh https://get.docker.com
else
  echo 'curl or wget is required to download the Docker installer.' >&2
  exit 1
fi
$SUDO sh /tmp/daystack-docker-install.sh
rm -f /tmp/daystack-docker-install.sh
if command -v systemctl >/dev/null 2>&1; then
  $SUDO systemctl enable --now docker >/dev/null 2>&1 || true
fi
echo 'Docker installed.'`

const dockerUninstallScript = `if command -v systemctl >/dev/null 2>&1; then
  $SUDO systemctl disable --now docker docker.socket containerd >/dev/null 2>&1 || true
fi
if command -v apt-get >/dev/null 2>&1; then
  $SUDO apt-get purge -y docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin docker.io docker-doc docker-compose docker-compose-v2 podman-docker containerd runc >/dev/null 2>&1 || true
  $SUDO apt-get autoremove -y >/dev/null 2>&1 || true
elif command -v dnf >/dev/null 2>&1; then
  $SUDO dnf remove -y docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin docker docker-client docker-client-latest docker-common docker-latest docker-latest-logrotate docker-logrotate docker-engine podman-docker containerd runc >/dev/null 2>&1 || true
elif command -v yum >/dev/null 2>&1; then
  $SUDO yum remove -y docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin docker docker-client docker-client-latest docker-common docker-latest docker-latest-logrotate docker-logrotate docker-engine podman-docker containerd runc >/dev/null 2>&1 || true
elif command -v apk >/dev/null 2>&1; then
  $SUDO apk del docker docker-cli containerd >/dev/null 2>&1 || true
fi
$SUDO rm -rf /var/lib/docker /var/lib/containerd /etc/docker
echo 'Docker removed.'`

const dockerPreamble = `if docker info >/dev/null 2>&1; then DOCKER="docker"; elif [ "$(id -u)" = "0" ]; then DOCKER="docker"; elif command -v sudo >/dev/null 2>&1 && sudo -n docker info >/dev/null 2>&1; then DOCKER="sudo -n docker"; else echo "Docker is not reachable. Start the daemon or grant the SSH user access to Docker." >&2; exit 77; fi
`

var (
	safeDockerID      = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)
	safeDockerImage   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/:@-]{0,254}$`)
	safeDockerImageID = regexp.MustCompile(`^(sha256:)?[A-Fa-f0-9]{12,64}$`)
	safeDockerName    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)
	safeDockerPort    = regexp.MustCompile(`^\d{1,5}:\d{1,5}(/(tcp|udp))?$`)
	safeDockerEnv     = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=.+$`)
	safeDockerCmd     = regexp.MustCompile(`^[A-Za-z0-9_./:@%+=, -]{1,300}$`)
)

func (s *Service) DockerStatus(ctx context.Context, serverID string) (DockerStatus, error) {
	out, _, err := s.run(ctx, serverID, dockerStatusScript)
	if err != nil {
		return DockerStatus{}, err
	}
	return parseDockerStatus(out), nil
}

func parseDockerStatus(out string) DockerStatus {
	status := DockerStatus{
		Containers: []DockerContainer{},
		Images:     []DockerImage{},
		Volumes:    []DockerVolume{},
		Networks:   []DockerNetwork{},
		DiskUsage:  []DockerDiskUsage{},
		Apps:       []DockerInstalledApp{},
	}
	stats := map[string][2]string{}
	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimRight(raw, "\r")
		switch {
		case strings.HasPrefix(line, "INSTALLED\t"):
			status.Installed = strings.TrimSpace(strings.TrimPrefix(line, "INSTALLED\t")) == "1"
		case strings.HasPrefix(line, "ACTIVE\t"):
			status.Active = strings.TrimSpace(strings.TrimPrefix(line, "ACTIVE\t")) == "1"
		case strings.HasPrefix(line, "COMPOSE\t"):
			status.Compose = strings.TrimSpace(strings.TrimPrefix(line, "COMPOSE\t")) == "1"
		case strings.HasPrefix(line, "VERSION\t"):
			status.Version = strings.TrimSpace(strings.TrimPrefix(line, "VERSION\t"))
		case strings.HasPrefix(line, "DF\t"):
			fields := strings.Split(strings.TrimPrefix(line, "DF\t"), "\t")
			if len(fields) < 5 {
				continue
			}
			status.DiskUsage = append(status.DiskUsage, DockerDiskUsage{
				Type:        fields[0],
				Total:       fields[1],
				Active:      fields[2],
				Size:        fields[3],
				Reclaimable: fields[4],
			})
		case strings.HasPrefix(line, "STAT\t"):
			fields := strings.Split(strings.TrimPrefix(line, "STAT\t"), "\t")
			if len(fields) < 3 {
				continue
			}
			stats[fields[0]] = [2]string{fields[1], fields[2]}
		case strings.HasPrefix(line, "APP\t"):
			fields := strings.Split(strings.TrimPrefix(line, "APP\t"), "\t")
			if len(fields) < 3 {
				continue
			}
			port, _ := strconv.Atoi(strings.TrimSpace(fields[1]))
			status.Apps = append(status.Apps, DockerInstalledApp{
				ID:    fields[0],
				Port:  port,
				State: fields[2],
			})
		case strings.HasPrefix(line, "CTR\t"):
			fields := strings.Split(strings.TrimPrefix(line, "CTR\t"), "\t")
			if len(fields) < 7 {
				continue
			}
			status.Containers = append(status.Containers, DockerContainer{
				ID:        fields[0],
				Name:      fields[1],
				Image:     fields[2],
				State:     strings.ToLower(fields[3]),
				Status:    fields[4],
				Ports:     fields[5],
				CreatedAt: fields[6],
			})
		case strings.HasPrefix(line, "IMG\t"):
			fields := strings.Split(strings.TrimPrefix(line, "IMG\t"), "\t")
			if len(fields) < 5 {
				continue
			}
			status.Images = append(status.Images, DockerImage{
				ID:         fields[0],
				Repository: fields[1],
				Tag:        fields[2],
				Size:       fields[3],
				Created:    fields[4],
			})
		case strings.HasPrefix(line, "VOL\t"):
			fields := strings.Split(strings.TrimPrefix(line, "VOL\t"), "\t")
			if len(fields) < 3 {
				continue
			}
			status.Volumes = append(status.Volumes, DockerVolume{
				Name:       fields[0],
				Driver:     fields[1],
				Mountpoint: fields[2],
			})
		case strings.HasPrefix(line, "NET\t"):
			fields := strings.Split(strings.TrimPrefix(line, "NET\t"), "\t")
			if len(fields) < 4 {
				continue
			}
			status.Networks = append(status.Networks, DockerNetwork{
				ID:     fields[0],
				Name:   fields[1],
				Driver: fields[2],
				Scope:  fields[3],
			})
		}
	}
	for i := range status.Containers {
		id := status.Containers[i].ID
		for key, value := range stats {
			if strings.HasPrefix(id, key) || strings.HasPrefix(key, id) {
				status.Containers[i].CPU = value[0]
				status.Containers[i].Mem = value[1]
				break
			}
		}
	}
	return status
}

func (s *Service) DockerAction(ctx context.Context, serverID string, in DockerActionInput) (SystemActionResult, error) {
	script, message, err := buildDockerActionScript(in)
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

func buildDockerActionScript(in DockerActionInput) (string, string, error) {
	action := strings.ToLower(strings.TrimSpace(in.Action))
	switch action {
	case "install":
		return sudoPreamble + dockerInstallScript, "Docker installed", nil
	case "uninstall":
		return sudoPreamble + dockerUninstallScript, "Docker removed", nil
	case "daemon-start":
		return sudoPreamble + `if command -v systemctl >/dev/null 2>&1; then
  $SUDO systemctl enable --now docker
else
  $SUDO service docker start
fi
echo 'Docker started.'`, "Docker started", nil
	case "daemon-stop":
		return sudoPreamble + `if command -v systemctl >/dev/null 2>&1; then
  $SUDO systemctl disable --now docker
else
  $SUDO service docker stop
fi
echo 'Docker stopped.'`, "Docker stopped", nil
	case "daemon-restart":
		return sudoPreamble + `if command -v systemctl >/dev/null 2>&1; then
  $SUDO systemctl enable docker >/dev/null 2>&1 || true
  $SUDO systemctl restart docker
else
  $SUDO service docker restart
fi
echo 'Docker restarted.'`, "Docker restarted", nil
	case "start", "stop", "restart":
		id, err := dockerID(in.ID)
		if err != nil {
			return "", "", err
		}
		past := map[string]string{"start": "started", "stop": "stopped", "restart": "restarted"}[action]
		return dockerPreamble + "$DOCKER " + action + " " + quote(id) +
			"\necho 'Container " + past + ".'", "Container " + past, nil
	case "remove":
		id, err := dockerID(in.ID)
		if err != nil {
			return "", "", err
		}
		return dockerPreamble + "$DOCKER rm -f " + quote(id) +
			"\necho 'Container removed.'", "Container removed", nil
	case "logs":
		id, err := dockerID(in.ID)
		if err != nil {
			return "", "", err
		}
		return dockerPreamble + "$DOCKER logs --tail 300 --timestamps " + quote(id) +
			" 2>&1", "Container logs", nil
	case "run":
		return dockerRunScript(in)
	case "pull":
		image, err := dockerImage(in.Image)
		if err != nil {
			return "", "", err
		}
		return dockerPreamble + "$DOCKER pull " + quote(image) +
			"\necho 'Image pulled.'", "Image pulled", nil
	case "image-remove":
		id := strings.TrimSpace(in.ID)
		if !safeDockerImageID.MatchString(id) {
			return "", "", fmt.Errorf("invalid Docker image id %q", in.ID)
		}
		return dockerPreamble + "$DOCKER rmi " + quote(id) +
			"\necho 'Image removed.'", "Image removed", nil
	case "volume-remove":
		name, err := dockerID(in.ID)
		if err != nil {
			return "", "", err
		}
		return dockerPreamble + "$DOCKER volume rm " + quote(name) +
			"\necho 'Volume removed.'", "Volume removed", nil
	case "network-remove":
		name, err := dockerID(in.ID)
		if err != nil {
			return "", "", err
		}
		switch name {
		case "bridge", "host", "none":
			return "", "", errors.New("default Docker networks cannot be removed")
		}
		return dockerPreamble + "$DOCKER network rm " + quote(name) +
			"\necho 'Network removed.'", "Network removed", nil
	case "network-create":
		return dockerNetworkCreateScript(in)
	case "inspect":
		return dockerInspectScript(in)
	case "prune", "remove-stopped":
		return dockerPruneScript(in)
	case "apps-install":
		return dockerAppInstallScript(in)
	case "apps-start", "apps-stop", "apps-update", "apps-logs", "apps-uninstall":
		return dockerAppActionScript(action, in)
	default:
		return "", "", fmt.Errorf("unknown docker action %q", in.Action)
	}
}

const dockerAppsRoot = "/opt/daystack-apps"

var safeDockerNetwork = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)

func randomDockerSecret() (string, error) {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func dockerAppProject(id string) string {
	return "daystack-" + id
}

func dockerAppPort(port int) (int, error) {
	if port < 1 || port > 65535 {
		return 0, errors.New("port must be between 1 and 65535")
	}
	return port, nil
}

func dockerAppCompose(app DockerApp, port int) (string, error) {
	compose := buildDockerAppCompose(app, port, "${APP_SECRET}")
	if strings.TrimSpace(compose) == "" {
		return "", fmt.Errorf("no compose recipe for app %q", app.ID)
	}
	return compose, nil
}

func dockerAppInstallScript(in DockerActionInput) (string, string, error) {
	app, ok := findDockerApp(strings.TrimSpace(in.App))
	if !ok {
		return "", "", fmt.Errorf("unknown app %q", in.App)
	}
	port, err := dockerAppPort(in.Port)
	if err != nil {
		return "", "", err
	}
	secret, err := randomDockerSecret()
	if err != nil {
		return "", "", err
	}
	compose, err := dockerAppCompose(app, port)
	if err != nil {
		return "", "", err
	}
	project := dockerAppProject(app.ID)
	script := sudoPreamble + dockerPreamble + fmt.Sprintf(`
if ! $DOCKER compose version >/dev/null 2>&1; then
  if command -v apt-get >/dev/null 2>&1; then
    $SUDO apt-get update -qq >/dev/null 2>&1 || true
    $SUDO apt-get install -y -qq docker-compose-plugin >/dev/null 2>&1 || true
  fi
fi
if ! $DOCKER compose version >/dev/null 2>&1; then
  echo 'Docker Compose is required. Install the docker-compose-plugin package.' >&2
  exit 1
fi
APPS_ROOT=%s
APP_DIR="$APPS_ROOT/%s"
$SUDO mkdir -p "$APP_DIR"
if [ ! -f "$APP_DIR/.env" ]; then
  printf 'APP_SECRET=%%s\n' '%s' | $SUDO tee "$APP_DIR/.env" >/dev/null
fi
cat <<'DAYSTACK_COMPOSE' | $SUDO tee "$APP_DIR/compose.yml" >/dev/null
%s
DAYSTACK_COMPOSE
printf '%%d\n' %d | $SUDO tee "$APP_DIR/.port" >/dev/null
$SUDO chmod 755 "$APPS_ROOT" "$APP_DIR"
$SUDO chmod 644 "$APP_DIR/compose.yml" "$APP_DIR/.port"
$SUDO chown "root:$(id -gn)" "$APP_DIR/.env" 2>/dev/null || true
$SUDO chmod 640 "$APP_DIR/.env" 2>/dev/null || true
cd "$APP_DIR" && $DOCKER compose -p %s up -d
echo 'App installed.'
`, dockerAppsRoot, app.ID, secret, compose, port, quote(project))
	return script, app.Name + " installed", nil
}

func dockerAppActionScript(action string, in DockerActionInput) (string, string, error) {
	app, ok := findDockerApp(strings.TrimSpace(in.App))
	if !ok {
		return "", "", fmt.Errorf("unknown app %q", in.App)
	}
	project := dockerAppProject(app.ID)
	dir := dockerAppsRoot + "/" + app.ID
	compose := `cd ` + quote(dir) + ` && $DOCKER compose -p ` + quote(project)
	switch action {
	case "apps-start":
		return sudoPreamble + dockerPreamble + `if [ ! -f ` + quote(dir+"/compose.yml") + ` ]; then
  echo 'App is not installed.' >&2
  exit 1
fi
` + compose + ` up -d
echo 'App started.'`, app.Name + " started", nil
	case "apps-stop":
		return sudoPreamble + dockerPreamble + compose + ` stop
echo 'App stopped.'`, app.Name + " stopped", nil
	case "apps-update":
		return sudoPreamble + dockerPreamble + compose + ` pull
` + compose + ` up -d
echo 'App updated.'`, app.Name + " updated", nil
	case "apps-logs":
		return sudoPreamble + dockerPreamble + compose + ` logs --tail 300 --no-color 2>&1`, app.Name + " logs", nil
	case "apps-uninstall":
		return sudoPreamble + dockerPreamble + compose + ` down --volumes
$SUDO rm -rf ` + quote(dir) + `
echo 'App and its data removed.'`, app.Name + " removed", nil
	default:
		return "", "", fmt.Errorf("unknown app action %q", action)
	}
}

func dockerNetworkCreateScript(in DockerActionInput) (string, string, error) {
	name := strings.TrimSpace(in.Name)
	if !safeDockerNetwork.MatchString(name) {
		return "", "", fmt.Errorf("invalid network name %q", in.Name)
	}
	driver := strings.ToLower(strings.TrimSpace(in.Driver))
	if driver == "" {
		driver = "bridge"
	}
	switch driver {
	case "bridge", "overlay", "macvlan", "ipvlan":
	default:
		return "", "", fmt.Errorf("invalid network driver %q", in.Driver)
	}
	return dockerPreamble + "$DOCKER network create --driver " + quote(driver) + " " + quote(name) +
		"\necho 'Network created.'", "Network created", nil
}

func dockerInspectScript(in DockerActionInput) (string, string, error) {
	name := strings.TrimSpace(in.ID)
	if !safeDockerNetwork.MatchString(name) {
		return "", "", fmt.Errorf("invalid network name %q", in.ID)
	}
	return dockerPreamble + "$DOCKER network inspect " + quote(name) + " 2>&1", "Network inspect", nil
}

func dockerPruneScript(in DockerActionInput) (string, string, error) {
	target := strings.ToLower(strings.TrimSpace(in.Prune))
	if in.Action == "remove-stopped" {
		target = "containers"
	}
	commands := map[string]string{
		"containers": "container prune -f",
		"images":     "image prune -f",
		"images-all": "image prune -a -f",
		"volumes":    "volume prune -f",
		"networks":   "network prune -f",
		"builder":    "builder prune -f",
		"system":     "system prune -f",
		"system-all": "system prune -a --volumes -f",
	}
	command, ok := commands[target]
	if !ok {
		return "", "", fmt.Errorf("unknown prune target %q", in.Prune)
	}
	return dockerPreamble + "$DOCKER " + command +
		"\necho 'Prune complete.'", "Prune complete", nil
}

func dockerID(value string) (string, error) {
	value = strings.TrimSpace(value)
	if !safeDockerID.MatchString(value) {
		return "", fmt.Errorf("invalid Docker identifier %q", value)
	}
	return value, nil
}

func dockerImage(value string) (string, error) {
	value = strings.TrimSpace(value)
	if !safeDockerImage.MatchString(value) {
		return "", fmt.Errorf("invalid Docker image %q", value)
	}
	return value, nil
}

func dockerRunScript(in DockerActionInput) (string, string, error) {
	image, err := dockerImage(in.Image)
	if err != nil {
		return "", "", err
	}
	name := strings.TrimSpace(in.Name)
	if name != "" && !safeDockerName.MatchString(name) {
		return "", "", fmt.Errorf("invalid container name %q", in.Name)
	}
	restart := strings.ToLower(strings.TrimSpace(in.Restart))
	switch restart {
	case "", "no", "always", "unless-stopped", "on-failure":
	default:
		return "", "", fmt.Errorf("invalid restart policy %q", in.Restart)
	}

	args := []string{"$DOCKER", "run", "-d"}
	if name != "" {
		args = append(args, "--name", quote(name))
	}
	if restart != "" && restart != "no" {
		args = append(args, "--restart", restart)
	}
	if ports := strings.TrimSpace(in.Ports); ports != "" {
		for _, port := range strings.Split(ports, ",") {
			port = strings.TrimSpace(port)
			if !safeDockerPort.MatchString(port) {
				return "", "", fmt.Errorf("invalid port mapping %q (use host:container)", port)
			}
			args = append(args, "-p", port)
		}
	}
	env := strings.TrimSpace(in.Env)
	if env != "" {
		for _, entry := range strings.Split(strings.ReplaceAll(env, "\r\n", "\n"), "\n") {
			entry = strings.TrimSpace(entry)
			if entry == "" {
				continue
			}
			if !safeDockerEnv.MatchString(entry) {
				return "", "", fmt.Errorf("invalid environment entry %q (use KEY=value)", entry)
			}
			args = append(args, "-e", quote(entry))
		}
	}
	args = append(args, quote(image))

	command := strings.TrimSpace(in.Command)
	if command != "" {
		if !safeDockerCmd.MatchString(command) {
			return "", "", errors.New("command may only contain letters, numbers and basic punctuation")
		}
		args = append(args, command)
	}

	script := dockerPreamble + strings.Join(args, " ") + "\necho 'Container started.'"
	return script, "Container started", nil
}
