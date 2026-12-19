package deploy

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestDetectPythonProjectFrameworks(t *testing.T) {
	cases := []struct {
		name      string
		files     map[string]string
		framework string
		server    string
		app       string
		depend    string
	}{
		{
			name: "fastapi requirements",
			files: map[string]string{
				"requirements.txt": "fastapi\nuvicorn\n",
				"main.py":          "from fastapi import FastAPI\napp = FastAPI()\n",
			},
			framework: "fastapi", server: "uvicorn", app: "main:app", depend: "requirements.txt",
		},
		{
			name: "fastapi pyproject nested module",
			files: map[string]string{
				"pyproject.toml":  "[project]\ndependencies = [\"fastapi\"]\n",
				"backend/main.py": "from fastapi import FastAPI\napi = FastAPI()\n",
			},
			framework: "fastapi", server: "uvicorn", app: "backend.main:api", depend: "pyproject.toml",
		},
		{
			name: "flask",
			files: map[string]string{
				"requirements.txt": "Flask==3.0.0\n",
				"app.py":           "from flask import Flask\napp = Flask(__name__)\n",
			},
			framework: "flask", server: "gunicorn", app: "app:app", depend: "requirements.txt",
		},
		{
			name: "django",
			files: map[string]string{
				"requirements.txt": "Django>=5\n",
				"manage.py":        "#!/usr/bin/env python\n",
				"shop/wsgi.py":     "application = get_wsgi_application()\n",
			},
			framework: "django", server: "gunicorn", app: "shop.wsgi:application", depend: "requirements.txt",
		},
		{
			name: "plain python fallback",
			files: map[string]string{
				"main.py": "def handler(event, context):\n    return {}\n",
			},
			framework: "python", server: "uvicorn", app: "main:app", depend: "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			names := make([]string, 0, len(tc.files))
			for name := range tc.files {
				names = append(names, name)
			}
			got := DetectPythonProject(names, func(name string) string {
				return tc.files[strings.TrimPrefix(name, "./")]
			})
			if got.Framework != tc.framework || got.Server != tc.server || got.App != tc.app {
				t.Fatalf("detection = %+v, want framework=%s server=%s app=%s", got, tc.framework, tc.server, tc.app)
			}
			if got.Dependency != tc.depend {
				t.Fatalf("dependency = %q, want %q", got.Dependency, tc.depend)
			}
			if got.Workers <= 0 || !strings.Contains(got.StartCommand, tc.server) {
				t.Fatalf("workers/start command = %+v", got)
			}
		})
	}
}

func TestScanZipDetectsPythonFrameworkAndApp(t *testing.T) {
	path := makeZip(t, map[string]string{
		"api/requirements.txt": "fastapi\nuvicorn\n",
		"api/main.py":          "from fastapi import FastAPI\napp = FastAPI()\n",
	})
	scan, err := ScanZip(path)
	if err != nil {
		t.Fatal(err)
	}
	if scan.Stack != "python" || scan.PythonFramework != "fastapi" || scan.PythonServer != "uvicorn" {
		t.Fatalf("scan = %+v", scan)
	}
	if scan.PythonApp != "main:app" || scan.PythonDependency != "requirements.txt" {
		t.Fatalf("python app/dependency = %q / %q", scan.PythonApp, scan.PythonDependency)
	}
	if scan.PythonStartCommand != "uvicorn main:app" || scan.PythonWorkers != 2 {
		t.Fatalf("start command = %q workers=%d", scan.PythonStartCommand, scan.PythonWorkers)
	}

	gunicornZip := makeZip(t, map[string]string{
		"web/requirements.txt": "Flask\n",
		"web/app.py":           "from flask import Flask\napp = Flask(__name__)\n",
	})
	gunicornScan, err := ScanZip(gunicornZip)
	if err != nil {
		t.Fatal(err)
	}
	if gunicornScan.PythonServer != "gunicorn" || gunicornScan.PythonApp != "app:app" {
		t.Fatalf("flask scan = %+v", gunicornScan)
	}
}

func TestBuildPythonServeScriptSyntaxAndContents(t *testing.T) {
	args := PythonServeArgs{
		Base: "/var/www/demo", WorkDir: "/var/www/demo/current", RootFolder: "demo",
		ServiceName: "decora-py-demo", Engine: "uvicorn", EngineLabel: "Uvicorn",
		Framework: "fastapi", App: "main:app", Port: 8123, Workers: 2,
		AccessPort: 8199, VhostName: "decora-demo",
	}
	script := pythonServeScript(args)
	checkShellSyntax(t, "python-serve.sh", script)
	for _, want := range []string{
		"DECORA_PY_UNIT",
		"WorkingDirectory=/var/www/demo/current",
		"ExecStart=/var/www/demo/current/.venv/bin/python -m uvicorn main:app --host 127.0.0.1 --port 8123 --workers 2",
		"decora-py-demo.service",
		"systemctl restart \"$SERVICE\"",
		"DECORA_PY_WAIT",
		"/etc/nginx/sites-available/decora-demo",
		"proxy_pass http://127.0.0.1:8123;",
		"listen 8199;",
		"ufw allow 8199/tcp",
		"/var/www/demo/shared/decora-python-port",
		"decora-python-access-port",
	} {
		if !strings.Contains(script, want) {
			t.Errorf("serve script missing %q:\n%s", want, script)
		}
	}

	gunicorn := pythonServeScript(PythonServeArgs{
		Base: "/var/www/demo", WorkDir: "/var/www/demo", RootFolder: "demo",
		ServiceName: "decora-py-demo", Engine: "gunicorn", EngineLabel: "Gunicorn",
		App: "shop.wsgi:application", Port: 8124, Workers: 3, Domain: "shop.example.com",
		VhostName: "decora-demo",
	})
	checkShellSyntax(t, "gunicorn-serve.sh", gunicorn)
	for _, want := range []string{
		"-m gunicorn --bind 127.0.0.1:8124 --workers 3",
		"shop.wsgi:application",
		"server_name shop.example.com;",
		"listen 80;",
	} {
		if !strings.Contains(gunicorn, want) {
			t.Errorf("gunicorn serve script missing %q:\n%s", want, gunicorn)
		}
	}

	inspect := "cd /var/www/demo && " + pythonInspectScript
	checkShellSyntax(t, "python-inspect.sh", inspect)
}

func TestPythonDeployStepPlan(t *testing.T) {
	managed := DeployProject{
		Mode: "managed", Stack: "python", Source: "zip",
		HealthCheckURL: "http://example.com/health",
	}
	steps := buildDeploySteps(managed)
	ids := make([]string, 0, len(steps))
	for _, step := range steps {
		ids = append(ids, step.ID)
	}
	if got := strings.Join(ids, ","); got != "code,prepare,build,switch,serve,health" {
		t.Fatalf("managed python steps = %s", got)
	}
	if !strings.Contains(steps[len(steps)-2].Name, "Python") {
		t.Fatalf("serve step name = %q", steps[len(steps)-2].Name)
	}

	simple := DeployProject{Mode: "simple", Stack: "python", Source: "zip"}
	steps = buildDeploySteps(simple)
	ids = ids[:0]
	for _, step := range steps {
		ids = append(ids, step.ID)
	}
	if got := strings.Join(ids, ","); got != "code,prepare,build,serve" {
		t.Fatalf("simple python steps = %s", got)
	}
}

func TestPythonPortSelectionAndRuntimePersistence(t *testing.T) {
	used := map[int]bool{8000: true, 8001: true, 8003: true}
	if port := choosePythonPort(used, PythonPortMin, PythonPortMax); port != 8002 {
		t.Fatalf("chosen port = %d, want 8002", port)
	}
	full := map[int]bool{}
	for port := PythonPortMin; port <= PythonPortMax; port++ {
		full[port] = true
	}
	if port := choosePythonPort(full, PythonPortMin, PythonPortMax); port != 0 {
		t.Fatalf("full range port = %d, want 0", port)
	}

	svc, _, ctx := newDeployTestService(t)
	project, err := svc.SaveDeployProject(ctx, DeployProject{
		ServerID: "srv-1", Name: "Scraper", Source: "zip", Stack: "python",
		ZipPath: writeTempZipForTest(t), Mode: "managed", TargetPath: "/var/www",
		RootFolder: "scraper",
	})
	if err != nil {
		t.Fatal(err)
	}
	cfg := PythonRuntimeConfig{
		ProjectID: project.ID, ServerID: "srv-1", Engine: "uvicorn", Framework: "fastapi",
		App: "main:app", Port: 8123, Workers: 2, AccessPort: 8124,
		ServiceName: "decora-py-scraper", URL: "http://203.0.113.10:8124",
	}
	if err := svc.savePythonRuntime(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	loaded, err := svc.pythonRuntime(ctx, project.ID)
	if err != nil || loaded == nil {
		t.Fatalf("runtime load = %+v (%v)", loaded, err)
	}
	if loaded.Engine != "uvicorn" || loaded.App != "main:app" || loaded.Port != 8123 || loaded.URL == "" {
		t.Fatalf("runtime = %+v", loaded)
	}
	usedPorts := svc.usedPythonPorts(ctx, "srv-1", "")
	if !usedPorts[8123] || !usedPorts[8124] {
		t.Fatalf("used python ports = %+v", usedPorts)
	}
	excluded := svc.usedPythonPorts(ctx, "srv-1", project.ID)
	if excluded[8123] || excluded[8124] {
		t.Fatalf("excluded project ports should be free: %+v", excluded)
	}
	if err := svc.DeleteDeployProject(ctx, project.ID, false); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := svc.db.QueryRow(`SELECT COUNT(*) FROM deploy_python_runtimes WHERE project_id = ?`, project.ID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("runtime row remained after project delete: %d", count)
	}
}

func writeTempZipForTest(t *testing.T) string {
	t.Helper()
	return makeZip(t, map[string]string{
		"app/requirements.txt": "fastapi\n",
		"app/main.py":          "from fastapi import FastAPI\napp = FastAPI()\n",
	})
}

func TestPythonPreflightAndFixCommands(t *testing.T) {
	out := strings.Join([]string{
		"PY_CHECK\tpython3\tmissing\tPython 3 is not installed on this server.",
		"PY_CHECK\tpip\tmissing\tpip is not installed for Python 3.",
		"PY_CHECK\tpython_venv\tmissing\tPython virtual environments are not available (python3-venv).",
		"PY_CHECK\tsystemctl\tok\tsystemd is available.",
	}, "\n")
	pre := DeployPreflight{Checks: []PermissionCheck{}, Missing: []string{}, User: "deploy"}
	parsePythonPreflight(out, &pre)
	if len(pre.Missing) != 3 || len(pre.Checks) != 4 {
		t.Fatalf("parsed preflight = %+v", pre)
	}
	for _, want := range []string{"Python 3 is not installed", "pip is not installed", "python3-venv"} {
		found := false
		for _, item := range pre.Missing {
			if strings.Contains(item, want) {
				found = true
			}
		}
		if !found {
			t.Errorf("missing list lacks %q: %+v", want, pre.Missing)
		}
	}
	for _, want := range []string{"python3-pip", "python3-venv", "install nginx", "systemctl enable --now nginx", "Decora Deploy (deploy)"} {
		if !strings.Contains(pre.FixScript, want) {
			t.Errorf("fix script missing %q:\n%s", want, pre.FixScript)
		}
	}
	clean := DeployPreflight{Checks: []PermissionCheck{}, Missing: []string{}, User: "deploy"}
	parsePythonPreflight("PY_CHECK\tpython3\tok\tPython 3.12.3\nPY_CHECK\tpip\tok\tpip 24.0\n", &clean)
	if len(clean.Missing) != 0 || !strings.Contains(clean.Summary, "look good") {
		t.Fatalf("clean python preflight = %+v", clean)
	}
	if !strings.Contains(pythonPreflightScript, "PY_CHECK") || !strings.Contains(pythonPreflightScript, "ensurepip") {
		t.Fatalf("python preflight script missing checks")
	}
}

func TestPythonInspectParsesRemoteOutput(t *testing.T) {
	det := parsePythonInspect("noise\nPY\tframework\tflask\nPY\tserver\tgunicorn\nPY\tapp\tapp:app\nPY\tworkers\t3\nPY\tdependency\tpyproject.toml\n")
	if det.Framework != "flask" || det.Server != "gunicorn" || det.App != "app:app" || det.Workers != 3 || det.Dependency != "pyproject.toml" {
		t.Fatalf("inspect detection = %+v", det)
	}
	empty := parsePythonInspect("")
	if empty.Framework != "python" || empty.Server != "uvicorn" || empty.Workers <= 0 {
		t.Fatalf("fallback detection = %+v", empty)
	}
}

func TestPythonStartCommandAndVhostHelpers(t *testing.T) {
	if cmd := pythonRuntimeCommand(PythonRuntimeConfig{Engine: "uvicorn", App: "main:app", Port: 8100, Workers: 2}); cmd != "uvicorn main:app --host 127.0.0.1 --port 8100 --workers 2" {
		t.Fatalf("uvicorn command = %q", cmd)
	}
	if cmd := pythonRuntimeCommand(PythonRuntimeConfig{Engine: "gunicorn", App: "app:app", Port: 8101, Workers: 3}); cmd != "gunicorn --bind 127.0.0.1:8101 --workers 3 app:app" {
		t.Fatalf("gunicorn command = %q", cmd)
	}
	vhost := BuildNginxVhost("demo", "python", "", 8188, "", "", "8100")
	if !strings.Contains(vhost, "listen 8188;") || !strings.Contains(vhost, "proxy_pass http://127.0.0.1:8100;") {
		t.Fatalf("python vhost = %s", vhost)
	}
	if pythonServiceName("My App") != "decora-py-my-app" {
		t.Fatalf("service name = %q", pythonServiceName("My App"))
	}
}

func TestPythonInspectScriptRunsOnBundledPython(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 not available")
	}
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "shop"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "requirements.txt"), []byte("Django>=5\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "manage.py"), []byte("#!/usr/bin/env python\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "shop", "wsgi.py"), []byte("application = None\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", "-c", "cd "+shQuote(dir)+" && "+pythonInspectScript)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("inspect script failed: %v\n%s", err, out)
	}
	det := parsePythonInspect(string(out))
	if det.Framework != "django" || det.Server != "gunicorn" || det.App != "shop.wsgi:application" {
		t.Fatalf("inspect result = %+v\n%s", det, out)
	}
}
