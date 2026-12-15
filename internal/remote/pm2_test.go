package remote

import (
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestParsePm2Status(t *testing.T) {
	started := time.Now().Add(-2 * time.Hour).UnixMilli()
	payload := `INSTALLED	1
VERSION	5.4.2
RUNTIME	bun
SAVED	1
JSON_BEGIN
[
  {
    "name": "api",
    "pm_id": 0,
    "pid": 4321,
    "monit": { "memory": 52428800, "cpu": 1.5 },
    "pm2_env": {
      "status": "online",
      "pm_uptime": ` + strconv.FormatInt(started, 10) + `,
      "restart_time": 3,
      "exec_mode": "cluster_mode",
      "exec_interpreter": "/home/app/.bun/bin/bun",
      "pm_cwd": "/srv/api",
      "pm_exec_path": "/srv/api/server.js",
      "args": ["--port", "3000"],
      "namespace": "default"
    }
  },
  {
    "name": "worker",
    "pm_id": 1,
    "pid": 0,
    "monit": { "memory": 0, "cpu": 0 },
    "pm2_env": {
      "status": "stopped",
      "pm_uptime": 0,
      "restart_time": 0,
      "exec_mode": "fork_mode",
      "pm_cwd": "/srv/worker",
      "pm_exec_path": "/srv/worker/index.js",
      "args": []
    }
  }
]
JSON_END
`
	status := parsePm2Status(payload)
	if !status.Installed || status.Version != "5.4.2" || status.Runtime != "bun" || !status.Saved {
		t.Fatalf("header = %+v", status)
	}
	if len(status.Processes) != 2 {
		t.Fatalf("processes = %+v", status.Processes)
	}
	api := status.Processes[0]
	if api.Name != "api" || api.ID != 0 || api.PID != 4321 || api.Status != "online" {
		t.Fatalf("api process = %+v", api)
	}
	if api.Mode != "cluster" || api.Args != "--port 3000" || api.Cwd != "/srv/api" {
		t.Fatalf("api details = %+v", api)
	}
	if api.Interpreter != "bun" {
		t.Fatalf("api interpreter = %q", api.Interpreter)
	}
	if api.Uptime == "—" || api.Memory != "50.0 MiB" || api.Restarts != 3 {
		t.Fatalf("api stats = %+v", api)
	}
	worker := status.Processes[1]
	if worker.Status != "stopped" || worker.Uptime != "—" || worker.Memory != "—" {
		t.Fatalf("worker = %+v", worker)
	}
}

func TestParsePm2NotInstalled(t *testing.T) {
	status := parsePm2Status("INSTALLED\t0\n")
	if status.Installed || status.Processes == nil || len(status.Processes) != 0 {
		t.Fatalf("status = %+v", status)
	}
}

func TestBuildPm2ActionScripts(t *testing.T) {
	script, message, err := buildPm2ActionScript(Pm2ActionInput{Action: "restart", Name: "api"})
	if err != nil {
		t.Fatalf("restart: %v", err)
	}
	if message != "api restarted" || !strings.Contains(script, `pm2_run restart 'api'`) {
		t.Fatalf("restart script/message = %q / %s", message, script)
	}
	if _, _, err := buildPm2ActionScript(Pm2ActionInput{Action: "stop", Name: "-rf"}); err == nil {
		t.Fatal("expected invalid name error")
	}

	script, message, err = buildPm2ActionScript(Pm2ActionInput{
		Action: "start-new",
		Name:   "worker",
		Script: "/srv/worker/index.js",
		Args:   "--port 3000 --mode prod",
		Cwd:    "/srv/worker",
	})
	if err != nil {
		t.Fatalf("start-new: %v", err)
	}
	if message != "worker started" {
		t.Fatalf("message = %q", message)
	}
	for _, want := range []string{`pm2_run start '/srv/worker/index.js'`, `--name 'worker'`, `-- '--port' '3000' '--mode' 'prod'`, `cd '/srv/worker'`} {
		if !strings.Contains(script, want) {
			t.Fatalf("start script missing %q: %s", want, script)
		}
	}
	if _, _, err := buildPm2ActionScript(Pm2ActionInput{Action: "start-new", Script: "app.js", Args: "x; rm -rf /"}); err == nil {
		t.Fatal("expected invalid argument error")
	}
	if _, _, err := buildPm2ActionScript(Pm2ActionInput{Action: "start-new", Script: "app.js", Cwd: "../etc"}); err == nil {
		t.Fatal("expected invalid cwd error")
	}
}

func TestBuildPm2StartRunners(t *testing.T) {
	bunScript, _, err := buildPm2ActionScript(Pm2ActionInput{
		Action: "start-new",
		Runner: "bun",
		Name:   "api",
		Script: "/srv/api/index.ts",
		Args:   "--port 3000",
	})
	if err != nil {
		t.Fatalf("bun start: %v", err)
	}
	for _, want := range []string{"BUN=", `pm2_run start '/srv/api/index.ts'`, `--name 'api'`, `--interpreter "$BUN"`, `-- '--port' '3000'`} {
		if !strings.Contains(bunScript, want) {
			t.Fatalf("bun script missing %q: %s", want, bunScript)
		}
	}

	npmScript, message, err := buildPm2ActionScript(Pm2ActionInput{
		Action: "start-new",
		Runner: "npm",
		Name:   "web",
		Script: "start",
		Cwd:    "/srv/web",
		Args:   "--port 3000",
	})
	if err != nil {
		t.Fatalf("npm start: %v", err)
	}
	if message != "web started" {
		t.Fatalf("message = %q", message)
	}
	for _, want := range []string{`cd '/srv/web'`, `pm2_run start npm --name 'web' -- run 'start'`, `-- '--port' '3000'`} {
		if !strings.Contains(npmScript, want) {
			t.Fatalf("npm script missing %q: %s", want, npmScript)
		}
	}
	if _, _, err := buildPm2ActionScript(Pm2ActionInput{Action: "start-new", Runner: "npm", Script: "start"}); err == nil {
		t.Fatal("expected cwd error for npm script")
	}

	bunRun, _, err := buildPm2ActionScript(Pm2ActionInput{
		Action: "start-new",
		Runner: "bun-script",
		Name:   "web",
		Script: "dev",
		Cwd:    "/srv/web",
	})
	if err != nil {
		t.Fatalf("bun-script start: %v", err)
	}
	for _, want := range []string{`export PATH="$(dirname "$BUN"):$PATH"`, `pm2_run start bun --name 'web' -- run 'dev'`} {
		if !strings.Contains(bunRun, want) {
			t.Fatalf("bun-script missing %q: %s", want, bunRun)
		}
	}
	if _, _, err := buildPm2ActionScript(Pm2ActionInput{Action: "start-new", Runner: "bun", Script: "app.ts", Args: "x; rm"}); err == nil {
		t.Fatal("expected invalid argument error")
	}
	if _, _, err := buildPm2ActionScript(Pm2ActionInput{Action: "start-new", Runner: "deno", Script: "app.ts"}); err == nil {
		t.Fatal("expected unknown runner error")
	}
}

func TestBuildPm2InstallAndLogs(t *testing.T) {
	script, _, err := buildPm2ActionScript(Pm2ActionInput{Action: "install"})
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	if !strings.Contains(script, "install -g pm2") || !strings.Contains(script, "npm") {
		t.Fatalf("install script = %s", script)
	}
	script, _, err = buildPm2ActionScript(Pm2ActionInput{Action: "logs", Name: "api"})
	if err != nil {
		t.Fatalf("logs: %v", err)
	}
	if !strings.Contains(script, `pm2_run logs 'api' --lines 200 --nostream`) {
		t.Fatalf("logs script = %s", script)
	}
}

func TestPM2InstallRuntimes(t *testing.T) {
	bunScript, message, err := buildPm2ActionScript(Pm2ActionInput{Action: "install", Runner: "bun"})
	if err != nil {
		t.Fatalf("bun install: %v", err)
	}
	if message != "PM2 installed with Bun" {
		t.Fatalf("message = %q", message)
	}
	if !strings.Contains(bunScript, `"$BUN" add -g pm2`) {
		t.Fatalf("bun install missing bun add: %s", bunScript)
	}
	if strings.Contains(bunScript, "This action needs root") {
		t.Fatalf("bun install should not require sudo: %s", bunScript)
	}
	if strings.Contains(bunScript, "npm is required") {
		t.Fatalf("bun install should not require npm: %s", bunScript)
	}

	nodeScript, message, err := buildPm2ActionScript(Pm2ActionInput{Action: "install", Runner: "node"})
	if err != nil {
		t.Fatalf("node install: %v", err)
	}
	if message != "PM2 installed with Node.js" {
		t.Fatalf("message = %q", message)
	}
	if !strings.Contains(nodeScript, "This action needs root") || !strings.Contains(nodeScript, `"$NPM" install -g pm2`) {
		t.Fatalf("node install script = %s", nodeScript)
	}
	if _, _, err := buildPm2ActionScript(Pm2ActionInput{Action: "install", Runner: "deno"}); err == nil {
		t.Fatal("expected unknown install runtime error")
	}
}

func TestPM2UninstallScript(t *testing.T) {
	script, message, err := buildPm2ActionScript(Pm2ActionInput{Action: "uninstall"})
	if err != nil {
		t.Fatalf("uninstall: %v", err)
	}
	if message != "PM2 uninstalled" {
		t.Fatalf("message = %q", message)
	}
	for _, want := range []string{
		"pm2_run kill",
		`"$BUN" remove -g pm2`,
		`$SUDO "$NPM" uninstall -g pm2`,
		`rm -rf "$HOME/.pm2"`,
		`IS_BUN_PM2`,
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("uninstall script missing %q: %s", want, script)
		}
	}
}
