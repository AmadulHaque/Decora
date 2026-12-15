package remote

import (
	"strings"
	"testing"
)

func sampleDockerStatus() string {
	lines := []string{
		"INSTALLED\t1",
		"VERSION\tDocker version 27.3.1, build ce12230",
		"ACTIVE\t1",
		"CTR\tabc123\tweb-1\tghcr.io/acme/web:2\trunning\tUp 3 days\t0.0.0.0:443->443/tcp\t2026-12-01 10:00:00 +0000 UTC",
		"CTR\tdef456\tdb-1\tpostgres:16\texited\tExited (0) 2 hours ago\t5432/tcp\t2026-12-02 11:00:00 +0000 UTC",
		"IMG\tsha256:aaa111\tghcr.io/acme/web\t2\t184MB\t2 weeks ago",
		"VOL\tpgdata\tlocal\t/var/lib/docker/volumes/pgdata/_data",
		"NET\tabcdef123456\tbridge\tbridge\tlocal",
		"COMPOSE\t1",
		"DF\tImages\t3\t2\t1.2GB\t400MB",
		"DF\tBuild Cache\t0\t0\t0B\t0B",
		"STAT\tabc123def456\t0.15%\t24.5MiB / 7.8GiB",
		"APP\tn8n\t5678\trunning",
	}
	return strings.Join(lines, "\n") + "\n"
}

func TestParseDockerStatus(t *testing.T) {
	status := parseDockerStatus(sampleDockerStatus())
	if !status.Installed || !status.Active {
		t.Fatalf("docker state = %+v", status)
	}
	if !strings.Contains(status.Version, "27.3.1") {
		t.Fatalf("version = %q", status.Version)
	}
	if len(status.Containers) != 2 {
		t.Fatalf("containers = %d", len(status.Containers))
	}
	web := status.Containers[0]
	if web.Name != "web-1" || web.Image != "ghcr.io/acme/web:2" || web.State != "running" {
		t.Fatalf("unexpected container: %+v", web)
	}
	if web.Ports != "0.0.0.0:443->443/tcp" || web.Status != "Up 3 days" {
		t.Fatalf("unexpected container details: %+v", web)
	}
	if status.Containers[1].State != "exited" {
		t.Fatalf("expected exited container: %+v", status.Containers[1])
	}
	if len(status.Images) != 1 || status.Images[0].Repository != "ghcr.io/acme/web" || status.Images[0].Tag != "2" {
		t.Fatalf("images = %+v", status.Images)
	}
	if len(status.Volumes) != 1 || status.Volumes[0].Name != "pgdata" {
		t.Fatalf("volumes = %+v", status.Volumes)
	}
	if len(status.Networks) != 1 || status.Networks[0].Name != "bridge" {
		t.Fatalf("networks = %+v", status.Networks)
	}
	if !status.Compose {
		t.Fatal("expected compose to be available")
	}
	if len(status.DiskUsage) != 2 || status.DiskUsage[0].Type != "Images" || status.DiskUsage[1].Reclaimable != "0B" {
		t.Fatalf("disk usage = %+v", status.DiskUsage)
	}
	if len(status.Apps) != 1 || status.Apps[0].ID != "n8n" || status.Apps[0].Port != 5678 || status.Apps[0].State != "running" {
		t.Fatalf("apps = %+v", status.Apps)
	}
	if status.Containers[0].CPU != "0.15%" || status.Containers[0].Mem != "24.5MiB / 7.8GiB" {
		t.Fatalf("container stats = %+v", status.Containers[0])
	}
}

func TestDockerStatusNotInstalled(t *testing.T) {
	status := parseDockerStatus("INSTALLED\t0\n")
	if status.Installed || status.Active {
		t.Fatalf("expected not installed: %+v", status)
	}
	if status.Containers == nil || status.Images == nil || status.Volumes == nil || status.Networks == nil {
		t.Fatal("expected empty slices, not nil")
	}
}

func TestDockerInstallScript(t *testing.T) {
	script, message, err := buildDockerActionScript(DockerActionInput{Action: "install"})
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	if message != "Docker installed" {
		t.Fatalf("message = %q", message)
	}
	if !strings.Contains(script, "https://get.docker.com") {
		t.Fatalf("install script = %s", script)
	}
}

func TestDockerUninstallScript(t *testing.T) {
	script, message, err := buildDockerActionScript(DockerActionInput{Action: "uninstall"})
	if err != nil {
		t.Fatalf("uninstall: %v", err)
	}
	if message != "Docker removed" {
		t.Fatalf("message = %q", message)
	}
	if !strings.Contains(script, "apt-get purge") || !strings.Contains(script, "/var/lib/docker") {
		t.Fatalf("uninstall script = %s", script)
	}
}

func TestDockerContainerActions(t *testing.T) {
	script, _, err := buildDockerActionScript(DockerActionInput{Action: "stop", ID: "web-1"})
	if err != nil {
		t.Fatalf("stop: %v", err)
	}
	if !strings.Contains(script, "$DOCKER stop 'web-1'") {
		t.Fatalf("stop script = %s", script)
	}
	script, _, err = buildDockerActionScript(DockerActionInput{Action: "logs", ID: "web-1"})
	if err != nil {
		t.Fatalf("logs: %v", err)
	}
	if !strings.Contains(script, "$DOCKER logs --tail 300 --timestamps 'web-1'") {
		t.Fatalf("logs script = %s", script)
	}
	if _, _, err := buildDockerActionScript(DockerActionInput{Action: "remove", ID: "bad id; rm -rf /"}); err == nil {
		t.Fatal("expected invalid container id error")
	}
	if _, _, err := buildDockerActionScript(DockerActionInput{Action: "network-remove", ID: "bridge"}); err == nil {
		t.Fatal("expected default network removal to be rejected")
	}
}

func TestDockerRunScript(t *testing.T) {
	script, _, err := buildDockerActionScript(DockerActionInput{
		Action:  "run",
		Image:   "nginx:latest",
		Name:    "web",
		Ports:   "8080:80,8443:443",
		Env:     "TZ=UTC\nAPP_ENV=production",
		Command: "nginx -V",
		Restart: "unless-stopped",
	})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	for _, want := range []string{
		"$DOCKER run -d",
		"--name 'web'",
		"--restart unless-stopped",
		"-p 8080:80",
		"-p 8443:443",
		"-e 'TZ=UTC'",
		"-e 'APP_ENV=production'",
		"'nginx:latest'",
		"nginx -V",
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("run script missing %q:\n%s", want, script)
		}
	}
}

func TestDockerRunValidation(t *testing.T) {
	cases := []DockerActionInput{
		{Action: "run", Image: "nginx; rm -rf /"},
		{Action: "run", Image: "nginx", Name: "bad name"},
		{Action: "run", Image: "nginx", Ports: "80"},
		{Action: "run", Image: "nginx", Env: "NOPE"},
		{Action: "run", Image: "nginx", Command: "sh -c 'curl evil'"},
		{Action: "run", Image: "nginx", Restart: "sometimes"},
		{Action: "pull", Image: "$$$"},
	}
	for _, in := range cases {
		if _, _, err := buildDockerActionScript(in); err == nil {
			t.Fatalf("expected error for %+v", in)
		}
	}
}

func TestDockerAppCatalog(t *testing.T) {
	apps := DockerApps()
	if len(apps) < 20 {
		t.Fatalf("catalog has only %d apps", len(apps))
	}
	for _, app := range apps {
		if app.ID == "" || app.Name == "" || app.Category == "" || app.Description == "" {
			t.Fatalf("incomplete app metadata: %+v", app)
		}
		if app.Port < 1 || app.Port > 65535 {
			t.Fatalf("invalid default port for %s: %d", app.ID, app.Port)
		}
		compose := buildDockerAppCompose(app, app.Port, "${APP_SECRET}")
		if !strings.Contains(compose, "services:") || !strings.Contains(compose, "127.0.0.1:") {
			t.Fatalf("bad compose recipe for %s:\n%s", app.ID, compose)
		}
		if strings.Contains(compose, "{secret}") || strings.Contains(compose, "{port}") {
			t.Fatalf("unresolved placeholder in %s:\n%s", app.ID, compose)
		}
	}
}

func TestDockerAppInstallScript(t *testing.T) {
	script, message, err := buildDockerActionScript(DockerActionInput{
		Action: "apps-install",
		App:    "vaultwarden",
		Port:   8080,
	})
	if err != nil {
		t.Fatalf("install app: %v", err)
	}
	if message != "Vaultwarden installed" {
		t.Fatalf("message = %q", message)
	}
	for _, want := range []string{
		"/opt/daystack-apps",
		"daystack-vaultwarden",
		"APP_SECRET=",
		"${APP_SECRET}",
		"127.0.0.1:8080:80",
		"compose -p 'daystack-vaultwarden' up -d",
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("install script missing %q:\n%s", want, script)
		}
	}
	for _, in := range []DockerActionInput{
		{Action: "apps-install", App: "unknown", Port: 8080},
		{Action: "apps-install", App: "n8n", Port: 0},
		{Action: "apps-install", App: "n8n", Port: 70000},
	} {
		if _, _, err := buildDockerActionScript(in); err == nil {
			t.Fatalf("expected app install error for %+v", in)
		}
	}
}

func TestDockerAppLifecycleScripts(t *testing.T) {
	for action, want := range map[string]string{
		"apps-start":     "up -d",
		"apps-stop":      " stop",
		"apps-update":    "pull",
		"apps-logs":      "logs --tail 300",
		"apps-uninstall": "down --volumes",
	} {
		script, _, err := buildDockerActionScript(DockerActionInput{Action: action, App: "n8n"})
		if err != nil {
			t.Fatalf("%s: %v", action, err)
		}
		if !strings.Contains(script, want) || !strings.Contains(script, "/opt/daystack-apps/n8n") {
			t.Fatalf("%s script missing %q:\n%s", action, want, script)
		}
	}
}

func TestDockerNetworkAndPruneScripts(t *testing.T) {
	script, _, err := buildDockerActionScript(DockerActionInput{
		Action: "network-create",
		Name:   "apps",
		Driver: "bridge",
	})
	if err != nil {
		t.Fatalf("network create: %v", err)
	}
	if !strings.Contains(script, "$DOCKER network create --driver 'bridge' 'apps'") {
		t.Fatalf("network script = %s", script)
	}
	if _, _, err := buildDockerActionScript(DockerActionInput{Action: "network-create", Name: "bad name"}); err == nil {
		t.Fatal("expected invalid network name error")
	}
	if _, _, err := buildDockerActionScript(DockerActionInput{Action: "network-create", Name: "apps", Driver: "host"}); err == nil {
		t.Fatal("expected invalid driver error")
	}
	if _, _, err := buildDockerActionScript(DockerActionInput{Action: "inspect", ID: "bad name"}); err == nil {
		t.Fatal("expected invalid inspect target error")
	}
	script, _, err = buildDockerActionScript(DockerActionInput{Action: "prune", Prune: "system-all"})
	if err != nil {
		t.Fatalf("prune: %v", err)
	}
	if !strings.Contains(script, "system prune -a --volumes -f") {
		t.Fatalf("prune script = %s", script)
	}
	if _, _, err := buildDockerActionScript(DockerActionInput{Action: "prune", Prune: "everything"}); err == nil {
		t.Fatal("expected unknown prune target error")
	}
}
