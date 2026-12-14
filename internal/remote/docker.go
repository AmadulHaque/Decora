package remote

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

type DockerContainer struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Image     string `json:"image"`
	State     string `json:"state"`
	Status    string `json:"status"`
	Ports     string `json:"ports"`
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

type DockerStatus struct {
	Installed  bool              `json:"installed"`
	Version    string            `json:"version"`
	Active     bool              `json:"active"`
	Containers []DockerContainer `json:"containers"`
	Images     []DockerImage     `json:"images"`
	Volumes    []DockerVolume    `json:"volumes"`
	Networks   []DockerNetwork   `json:"networks"`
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
    $DOCKER ps -a --format 'CTR	{{.ID}}	{{.Names}}	{{.Image}}	{{.State}}	{{.Status}}	{{.Ports}}	{{.CreatedAt}}' 2>/dev/null
    $DOCKER images --format 'IMG	{{.ID}}	{{.Repository}}	{{.Tag}}	{{.Size}}	{{.CreatedSince}}' 2>/dev/null
    $DOCKER volume ls --format 'VOL	{{.Name}}	{{.Driver}}	{{.Mountpoint}}' 2>/dev/null
    $DOCKER network ls --format 'NET	{{.ID}}	{{.Name}}	{{.Driver}}	{{.Scope}}' 2>/dev/null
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
	}
	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimRight(raw, "\r")
		switch {
		case strings.HasPrefix(line, "INSTALLED\t"):
			status.Installed = strings.TrimSpace(strings.TrimPrefix(line, "INSTALLED\t")) == "1"
		case strings.HasPrefix(line, "ACTIVE\t"):
			status.Active = strings.TrimSpace(strings.TrimPrefix(line, "ACTIVE\t")) == "1"
		case strings.HasPrefix(line, "VERSION\t"):
			status.Version = strings.TrimSpace(strings.TrimPrefix(line, "VERSION\t"))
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
	default:
		return "", "", fmt.Errorf("unknown docker action %q", in.Action)
	}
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
