package deploy

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	DockerHostPortMin = 17000
	DockerHostPortMax = 17999
)

var dockerSafeSlug = regexp.MustCompile(`[^a-z0-9-]+`)

func dockerSlug(rootFolder string) string {
	slug := dockerSafeSlug.ReplaceAllString(strings.ToLower(strings.TrimSpace(rootFolder)), "-")
	slug = strings.Trim(slug, "-")
	if len(slug) > 48 {
		slug = strings.Trim(slug[:48], "-")
	}
	if slug == "" {
		slug = "app"
	}
	return slug
}

func dockerProjectName(rootFolder string) string {
	return "decora-" + dockerSlug(rootFolder)
}

func dockerComposeCandidatesScript() string {
	return `for candidate in docker-compose.yml docker-compose.yaml compose.yml compose.yaml; do
  if [ -f "$candidate" ]; then echo "$candidate"; exit 0; fi
done
exit 0
`
}

// dockerEnvPrelude creates/updates the shared env file, links it into the
// release, and configures env vars. Secrets are generated on the server and
// never printed to the deploy log.
func dockerEnvPrelude(base, workDir string) string {
	return fmt.Sprintf(`BASE=%s
WORKDIR=%s
SHARED="$BASE/shared"
ENV_FILE="$SHARED/.env"
mkdir -p "$SHARED"
NEED_SEED=0
if [ ! -f "$ENV_FILE" ]; then
  NEED_SEED=1
elif ! grep -q '^APP_KEY=' "$ENV_FILE" 2>/dev/null && [ "$(wc -l < "$ENV_FILE" 2>/dev/null || echo 0)" -lt 5 ]; then
  NEED_SEED=1
fi
if [ "$NEED_SEED" = "1" ]; then
  SRC=""
  for candidate in "$WORKDIR/.env.production.example" "$WORKDIR/.env.example"; do
    if [ -f "$candidate" ]; then SRC="$candidate"; break; fi
  done
  if [ -n "$SRC" ]; then cp "$SRC" "$ENV_FILE"; else : > "$ENV_FILE"; fi
  PUBLIC_IP=$(hostname -I 2>/dev/null | awk '{print $1}')
  python3 - "$ENV_FILE" "$PUBLIC_IP" <<'DECORA_DOCKER_ENV_PY'
import sys, re, secrets, base64
path, host = sys.argv[1], (sys.argv[2] if len(sys.argv) > 2 else "")
lines = open(path, encoding="utf-8").read().splitlines()
def set_key(key, value):
    global lines
    lines = [line for line in lines if not line.startswith(key + "=")]
    lines.append(f"{key}={value}")
out = []
for line in lines:
    m = re.match(r"^([A-Za-z0-9_]+)=(.*)$", line)
    if m:
        key, value = m.group(1), m.group(2).strip().strip('"').lower()
        if value.startswith("change-me") or value in ("changeme", "secret", "password"):
            line = f"{key}={secrets.token_urlsafe(24)}"
    out.append(line)
lines = out
has_key = any(line.startswith("APP_KEY=") and len(line.split("=", 1)[1].strip()) > 0 for line in lines)
if not has_key:
    set_key("APP_KEY", "base64:" + base64.b64encode(secrets.token_bytes(32)).decode())
set_key("APP_ENV", "production")
set_key("APP_DEBUG", "false")
if host:
    current_url = next((line.split("=", 1)[1] for line in lines if line.startswith("APP_URL=")), "")
    if current_url == "" or "example.com" in current_url or "localhost" in current_url or "127.0.0.1" in current_url:
        set_key("APP_URL", "http://" + host)
open(path, "w", encoding="utf-8").write("\n".join(lines) + "\n")
DECORA_DOCKER_ENV_PY
  chmod 600 "$ENV_FILE"
  echo "Created shared .env on the server (secrets generated, not shown)."
fi
ln -sfn "$ENV_FILE" "$WORKDIR/.env"
set_docker_app_port() {
  python3 - "$ENV_FILE" "$1" <<'DECORA_DOCKER_PORT_PY'
import sys
path, port = sys.argv[1], sys.argv[2]
lines = open(path, encoding="utf-8").read().splitlines()
lines = [line for line in lines if not line.startswith("APP_PORT=")]
lines.append("APP_PORT=" + port)
open(path, "w", encoding="utf-8").write("\n".join(lines) + "\n")
DECORA_DOCKER_PORT_PY
  chmod 600 "$ENV_FILE"
}
port_for_project() {
  PORT_FILE="$SHARED/decora-docker-port"
  HOST_PORT=""
  if [ -f "$PORT_FILE" ]; then
    CANDIDATE=$(cat "$PORT_FILE" 2>/dev/null | tr -dc '0-9')
    if [ -n "$CANDIDATE" ] && [ "$CANDIDATE" -ge %d ] && [ "$CANDIDATE" -le %d ]; then
      HOST_PORT="$CANDIDATE"
    fi
  fi
  if [ -z "$HOST_PORT" ]; then
    for p in $(seq %d %d); do
      if ! (ss -ltn 2>/dev/null || netstat -ltn 2>/dev/null || true) | grep -q ":$p "; then
        HOST_PORT="$p"
        break
      fi
    done
  fi
  if [ -z "$HOST_PORT" ]; then
    echo 'No free internal Docker host port is available between %d and %d.' >&2
    exit 1
  fi
  printf '%%s' "$HOST_PORT" > "$PORT_FILE"
  set_docker_app_port "$HOST_PORT"
}
docker_wait_ready() {
  ATTEMPTS=0
  while [ "$ATTEMPTS" -lt 150 ]; do
    if curl -fsS --max-time 3 "http://127.0.0.1:$HOST_PORT/up" >/dev/null 2>&1 || curl -fsS --max-time 3 "http://127.0.0.1:$HOST_PORT/" >/dev/null 2>&1; then
      return 0
    fi
    ATTEMPTS=$((ATTEMPTS + 1))
    sleep 2
  done
  return 1
}
`, shQuote(base), shQuote(workDir), DockerHostPortMin, DockerHostPortMax, DockerHostPortMin, DockerHostPortMax, DockerHostPortMin, DockerHostPortMax)
}

func dockerRuntimeChecksScript() string {
	return `if ! command -v docker >/dev/null 2>&1; then
  echo 'Docker is not installed on this server.' >&2
  exit 1
fi
if ! docker info >/dev/null 2>&1; then
  echo 'Docker daemon is not running or this user cannot access it. Start Docker and allow the deploy user in the docker group.' >&2
  exit 1
fi
`
}

func (r *deployRun) dockerBuild(stepIndex int) error {
	releaseTag := r.releaseID
	if strings.TrimSpace(releaseTag) == "" {
		releaseTag = "latest"
	}
	project := dockerProjectName(r.project.RootFolder)
	script := "set -eu\n" +
		dockerRuntimeChecksScript() +
		"cd " + shQuote(r.workDir) + "\n" +
		dockerEnvPrelude(r.base, r.workDir) +
		"COMPOSE_FILE=$(" + strings.ReplaceAll(strings.TrimSpace(dockerComposeCandidatesScript()), "\n", "\n") + ")\n" +
		"if [ -n \"$COMPOSE_FILE\" ]; then\n" +
		"  docker compose -p " + shQuote(project) + " --env-file \"$ENV_FILE\" -f \"$COMPOSE_FILE\" build\n" +
		"else\n" +
		"  DOCKERFILE=\"\"\n" +
		"  for candidate in Dockerfile dockerfile Dockerfile.prod Dockerfile.production; do if [ -f \"$candidate\" ]; then DOCKERFILE=\"$candidate\"; break; fi; done\n" +
		"  if [ -z \"$DOCKERFILE\" ]; then echo 'No docker-compose.yml or Dockerfile was found in this project.' >&2; exit 1; fi\n" +
		"  docker build -t " + shQuote("decora-"+dockerSlug(r.project.RootFolder)+":"+releaseTag) + " -f \"$DOCKERFILE\" .\n" +
		"  CONTAINER_PORT=$(awk 'toupper($1)==\"EXPOSE\" {print $2; exit}' \"$DOCKERFILE\" | tr -dc '0-9')\n" +
		"  if [ -z \"$CONTAINER_PORT\" ]; then CONTAINER_PORT=8080; fi\n" +
		"  printf '%s' \"$CONTAINER_PORT\" > \"$SHARED/decora-docker-container-port\"\n" +
		"fi\n"
	buildTimeout := r.timeoutSecs
	if buildTimeout < 1800 {
		buildTimeout = 1800
	}
	output, code, err := r.runRemoteScript(stepIndex, "build", script, buildTimeout)
	if err != nil {
		return fmt.Errorf("The Docker build could not run: %w", err)
	}
	if code == 124 {
		return errors.New(timeoutReason("Docker build", buildTimeout))
	}
	if code != 0 {
		return fmt.Errorf("The Docker image could not be built. %s", lastOutputMessage(output, "Check the build log above."))
	}
	return nil
}

func (r *deployRun) dockerStart(stepIndex int) error {
	releaseTag := r.releaseID
	if strings.TrimSpace(releaseTag) == "" {
		releaseTag = "latest"
	}
	project := dockerProjectName(r.project.RootFolder)
	slug := dockerSlug(r.project.RootFolder)
	script := "set -eu\n" +
		dockerRuntimeChecksScript() +
		"cd " + shQuote(r.workDir) + "\n" +
		dockerEnvPrelude(r.base, r.workDir) +
		"COMPOSE_FILE=$(" + strings.TrimSpace(dockerComposeCandidatesScript()) + ")\n" +
		"port_for_project\n" +
		"if [ -n \"$COMPOSE_FILE\" ]; then\n" +
		"  TMP_CONFIG=$(mktemp /tmp/decora-compose-XXXXXX.json)\n" +
		"  trap 'rm -f \"$TMP_CONFIG\"' EXIT\n" +
		"  if ! docker compose -p " + shQuote(project) + " --env-file \"$ENV_FILE\" -f \"$COMPOSE_FILE\" config --format json > \"$TMP_CONFIG\" 2>/tmp/decora-compose-error.txt; then\n" +
		"    echo 'The Docker Compose file is invalid: ' >&2; cat /tmp/decora-compose-error.txt >&2; exit 1\n" +
		"  fi\n" +
		"  python3 - \"$TMP_CONFIG\" " + shQuote(project) + " <<'DECORA_DOCKER_COMPOSE_PY'\n" +
		"import json, subprocess, sys\n" +
		"cfg = json.load(open(sys.argv[1], encoding='utf-8'))\n" +
		"project = sys.argv[2]\n" +
		"for service in (cfg.get('services') or {}).values():\n" +
		"    name = service.get('container_name')\n" +
		"    if not name:\n" +
		"        continue\n" +
		"    inspect = subprocess.run(['docker', 'inspect', '--format', '{{index .Config.Labels \"com.docker.compose.project\"}}', name], capture_output=True, text=True)\n" +
		"    if inspect.returncode == 0:\n" +
		"        owner = inspect.stdout.strip()\n" +
		"        if owner != project:\n" +
		"            print(f'Container name {name} already exists and is not managed by this Decora project. Refusing to overwrite it.', file=sys.stderr)\n" +
		"            sys.exit(2)\n" +
		"for key, network in (cfg.get('networks') or {}).items():\n" +
		"    if not isinstance(network, dict):\n" +
		"        continue\n" +
		"    external = network.get('external')\n" +
		"    if not external:\n" +
		"        continue\n" +
		"    real = external.get('name') if isinstance(external, dict) and external.get('name') else network.get('name') or key\n" +
		"    subprocess.run(['docker', 'network', 'create', real], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)\n" +
		"DECORA_DOCKER_COMPOSE_PY\n" +
		"  docker compose -p " + shQuote(project) + " --env-file \"$ENV_FILE\" -f \"$COMPOSE_FILE\" up -d --remove-orphans\n" +
		"else\n" +
		"  DOCKERFILE=\"\"\n" +
		"  for candidate in Dockerfile dockerfile Dockerfile.prod Dockerfile.production; do if [ -f \"$candidate\" ]; then DOCKERFILE=\"$candidate\"; break; fi; done\n" +
		"  if [ -z \"$DOCKERFILE\" ]; then echo 'No docker-compose.yml or Dockerfile was found in this project.' >&2; exit 1; fi\n" +
		"  CONTAINER_NAME=" + shQuote("decora-"+slug) + "\n" +
		"  if docker inspect \"$CONTAINER_NAME\" >/dev/null 2>&1; then\n" +
		"    OWNER=$(docker inspect --format '{{index .Config.Labels \"decora.project\"}}' \"$CONTAINER_NAME\" 2>/dev/null || true)\n" +
		"    if [ \"$OWNER\" != " + shQuote(project) + " ]; then echo 'Container name ' \"$CONTAINER_NAME\" ' already exists and is not managed by this Decora project. Refusing to replace it.' >&2; exit 1; fi\n" +
		"    docker rm -f \"$CONTAINER_NAME\" >/dev/null\n" +
		"  fi\n" +
		"  CONTAINER_PORT=$(cat \"$SHARED/decora-docker-container-port\" 2>/dev/null | tr -dc '0-9')\n" +
		"  if [ -z \"$CONTAINER_PORT\" ]; then CONTAINER_PORT=8080; fi\n" +
		"  IMAGE=" + shQuote("decora-"+slug+":"+releaseTag) + "\n" +
		"  docker run -d --name \"$CONTAINER_NAME\" --label " + shQuote("decora.project="+project) + " --restart unless-stopped --env-file \"$ENV_FILE\" -p \"127.0.0.1:$HOST_PORT:$CONTAINER_PORT\" \"$IMAGE\" >/dev/null\n" +
		"fi\n" +
		"if ! docker_wait_ready; then\n" +
		"  echo \"Containers started, but the app did not answer on 127.0.0.1:$HOST_PORT within 5 minutes. Showing recent container logs:\" >&2\n" +
		"  if [ -n \"$COMPOSE_FILE\" ]; then docker compose -p " + shQuote(project) + " --env-file \"$ENV_FILE\" -f \"$COMPOSE_FILE\" logs --tail=40 >&2 || true; else docker logs --tail=40 " + shQuote("decora-"+slug) + " >&2 || true; fi\n" +
		"  exit 1\n" +
		"fi\n" +
		"echo \"Docker app is responding on 127.0.0.1:$HOST_PORT (project " + project + ")\"\n"
	output, code, err := r.runRemoteScript(stepIndex, "docker", script, 360)
	if err != nil {
		return fmt.Errorf("The Docker containers could not start: %w", err)
	}
	if code == 124 {
		return errors.New("Docker startup timed out after 6 minutes. The log shows the last output.")
	}
	if code != 0 {
		return fmt.Errorf("The Docker containers could not start. %s", lastOutputMessage(output, "Check the log above."))
	}
	return nil
}

func lastOutputMessage(output, fallback string) string {
	lines := strings.Split(strings.TrimSpace(output), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}
		if strings.Contains(line, "Container name") || strings.Contains(line, "did not answer") || strings.Contains(line, "No docker-compose") || strings.Contains(line, "Docker daemon") || strings.Contains(line, "No free internal") || strings.Contains(line, "Docker Compose file is invalid") || strings.Contains(line, "No Dockerfile") {
			return line
		}
	}
	return fallback
}

func cleanDockerComposeOutput(out string) string {
	lines := strings.Split(out, "\n")
	kept := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.Contains(trimmed, "level=warning") && strings.Contains(trimmed, "variable is not set") {
			continue
		}
		kept = append(kept, line)
	}
	return strings.Join(kept, "\n")
}

// DockerStatus reports runtime container state and the internal host port for a project.
type DockerDeployStatus struct {
	Available  bool   `json:"available"`
	Running    bool   `json:"running"`
	Status     string `json:"status"`
	Message    string `json:"message"`
	Port       int    `json:"port"`
	Containers string `json:"containers"`
}

func (s *Service) dockerProjectBase(ctx context.Context, serverID, projectID string) (DeployProject, string, string, error) {
	project, err := s.GetDeployProject(ctx, projectID)
	if err != nil {
		return project, "", "", err
	}
	if project.ServerID != serverID {
		return project, "", "", errors.New("project belongs to another server")
	}
	base := deployBasePath(project.TargetPath, project.RootFolder)
	workDir := base
	if project.Mode == "managed" {
		workDir = base + "/current"
	}
	return project, base, workDir, nil
}

func (s *Service) DeployDockerStatus(ctx context.Context, serverID, projectID string) (DockerDeployStatus, error) {
	if s.remote == nil {
		return DockerDeployStatus{}, errors.New("remote service is unavailable")
	}
	project, base, workDir, err := s.dockerProjectBase(ctx, serverID, projectID)
	if err != nil {
		return DockerDeployStatus{}, err
	}
	if project.Stack != "docker" {
		return DockerDeployStatus{Available: true, Status: "not-docker", Message: "This project does not use Docker."}, nil
	}
	slug := dockerSlug(project.RootFolder)
	projectName := dockerProjectName(project.RootFolder)
	containerName := "decora-" + slug
	script := `set -u
if ! command -v docker >/dev/null 2>&1; then echo 'DOCKER_MISSING'; exit 0; fi
if ! docker info >/dev/null 2>&1; then echo 'DOCKER_UNAVAILABLE'; exit 0; fi
PORT=$(cat ` + shQuote(base+"/shared/decora-docker-port") + ` 2>/dev/null | tr -dc '0-9')
echo "PORT=$PORT"
cd ` + shQuote(workDir) + ` 2>/dev/null || { echo 'NO_DEPLOY'; exit 0; }
COMPOSE=""
for candidate in docker-compose.yml docker-compose.yaml compose.yml compose.yaml; do if [ -f "$candidate" ]; then COMPOSE="$candidate"; break; fi; done
if [ -n "$COMPOSE" ]; then
  echo 'COMPOSE=1'
  docker compose -p ` + shQuote(projectName) + ` --env-file ` + shQuote(base+"/shared/.env") + ` -f "$COMPOSE" ps --format '{{.Name}} {{.State}} {{.Status}}' 2>&1 || true
else
  echo 'COMPOSE=0'
  docker ps -a --filter ` + shQuote("label=decora.project="+projectName) + ` --format '{{.Names}} {{.State}} {{.Status}}' 2>&1 || true
fi
`
	res, err := s.remote.Exec(ctx, serverID, script)
	if err != nil {
		return DockerDeployStatus{}, err
	}
	out := cleanDockerComposeOutput(res.Output)
	status := DockerDeployStatus{Available: true, Status: "stopped", Message: "No running containers."}
	if strings.Contains(out, "DOCKER_MISSING") {
		status.Available = false
		status.Status = "unavailable"
		status.Message = "Docker is not installed on this server."
		return status, nil
	}
	if strings.Contains(out, "DOCKER_UNAVAILABLE") {
		status.Available = false
		status.Status = "unavailable"
		status.Message = "Docker daemon is not running or not accessible."
		return status, nil
	}
	var lines []string
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "PORT=") {
			status.Port, _ = strconv.Atoi(strings.TrimPrefix(line, "PORT="))
			continue
		}
		if line == "COMPOSE=1" || line == "COMPOSE=0" || line == "NO_DEPLOY" || line == "" {
			continue
		}
		lines = append(lines, line)
		if strings.Contains(strings.ToLower(line), "running") || strings.Contains(line, " Up ") || strings.HasPrefix(line, "Up ") {
			status.Running = true
		}
	}
	status.Containers = strings.Join(lines, "\n")
	if status.Running {
		status.Status = "running"
		status.Message = "Docker containers are running."
	} else if len(lines) > 0 {
		status.Status = "stopped"
		status.Message = "Docker containers exist but are not running."
	}
	_ = containerName
	return status, nil
}

func (s *Service) DeployDockerLogs(ctx context.Context, serverID, projectID string, tail int) (string, error) {
	if s.remote == nil {
		return "", errors.New("remote service is unavailable")
	}
	if tail <= 0 || tail > 2000 {
		tail = 200
	}
	project, base, workDir, err := s.dockerProjectBase(ctx, serverID, projectID)
	if err != nil {
		return "", err
	}
	slug := dockerSlug(project.RootFolder)
	projectName := dockerProjectName(project.RootFolder)
	script := "set -u\n" +
		"cd " + shQuote(workDir) + " 2>/dev/null || { echo 'No deployment folder yet.'; exit 0; }\n" +
		"if ! docker info >/dev/null 2>&1; then echo 'Docker daemon is not running or not accessible.'; exit 0; fi\n" +
		"COMPOSE=\"\"\n" +
		"for candidate in docker-compose.yml docker-compose.yaml compose.yml compose.yaml; do if [ -f \"$candidate\" ]; then COMPOSE=\"$candidate\"; break; fi; done\n" +
		"if [ -n \"$COMPOSE\" ]; then docker compose -p " + shQuote(projectName) + " --env-file " + shQuote(base+"/shared/.env") + " -f \"$COMPOSE\" logs --tail=" + strconv.Itoa(tail) + " 2>&1 || true; else docker logs --tail=" + strconv.Itoa(tail) + " " + shQuote("decora-"+slug) + " 2>&1 || true; fi\n"
	res, err := s.remote.Exec(ctx, serverID, script)
	if err != nil {
		return "", err
	}
	return cleanDockerComposeOutput(res.Output), nil
}

func (s *Service) DeployDockerStop(ctx context.Context, serverID, projectID string) error {
	if s.remote == nil {
		return errors.New("remote service is unavailable")
	}
	project, base, workDir, err := s.dockerProjectBase(ctx, serverID, projectID)
	if err != nil {
		return err
	}
	if project.Stack != "docker" {
		return errors.New("this project does not use Docker")
	}
	slug := dockerSlug(project.RootFolder)
	projectName := dockerProjectName(project.RootFolder)
	script := "set -e\n" +
		"if ! command -v docker >/dev/null 2>&1 || ! docker info >/dev/null 2>&1; then echo 'Docker is not available on this server.' >&2; exit 1; fi\n" +
		"cd " + shQuote(workDir) + " 2>/dev/null || { echo 'No deployment folder found.' >&2; exit 1; }\n" +
		"COMPOSE=\"\"\n" +
		"for candidate in docker-compose.yml docker-compose.yaml compose.yml compose.yaml; do if [ -f \"$candidate\" ]; then COMPOSE=\"$candidate\"; break; fi; done\n" +
		"if [ -n \"$COMPOSE\" ]; then docker compose -p " + shQuote(projectName) + " --env-file " + shQuote(base+"/shared/.env") + " -f \"$COMPOSE\" stop; else docker stop " + shQuote("decora-"+slug) + "; fi\n"
	res, err := s.remote.Exec(ctx, serverID, script)
	if err != nil {
		return err
	}
	if res.ExitCode != 0 {
		return errors.New(lastOutputMessage(res.Output, "Could not stop the Docker containers."))
	}
	return nil
}

func (s *Service) DeployDockerRemove(ctx context.Context, serverID, projectID string) error {
	if s.remote == nil {
		return errors.New("remote service is unavailable")
	}
	project, base, workDir, err := s.dockerProjectBase(ctx, serverID, projectID)
	if err != nil {
		return err
	}
	if project.Stack != "docker" {
		return errors.New("this project does not use Docker")
	}
	slug := dockerSlug(project.RootFolder)
	projectName := dockerProjectName(project.RootFolder)
	script := "set -e\n" +
		"if ! command -v docker >/dev/null 2>&1 || ! docker info >/dev/null 2>&1; then echo 'Docker is not available on this server.' >&2; exit 1; fi\n" +
		"cd " + shQuote(workDir) + " 2>/dev/null || { echo 'No deployment folder found.' >&2; exit 1; }\n" +
		"COMPOSE=\"\"\n" +
		"for candidate in docker-compose.yml docker-compose.yaml compose.yml compose.yaml; do if [ -f \"$candidate\" ]; then COMPOSE=\"$candidate\"; break; fi; done\n" +
		"if [ -n \"$COMPOSE\" ]; then docker compose -p " + shQuote(projectName) + " --env-file " + shQuote(base+"/shared/.env") + " -f \"$COMPOSE\" down --remove-orphans; else docker rm -f " + shQuote("decora-"+slug) + " 2>/dev/null || true; fi\n" +
		"rm -f " + shQuote(base+"/shared/decora-docker-port") + "\n"
	res, err := s.remote.Exec(ctx, serverID, script)
	if err != nil {
		return err
	}
	if res.ExitCode != 0 {
		return errors.New(lastOutputMessage(res.Output, "Could not remove the Docker containers."))
	}
	return nil
}

// keep time import for callers that measure docker operations
var _ = time.Now
