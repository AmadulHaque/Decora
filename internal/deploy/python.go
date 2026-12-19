package deploy

import (
	"archive/zip"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"decora/internal/remote"
)

const (
	PythonPortMin = 8000
	PythonPortMax = 8999
)

type PythonDetection struct {
	Framework    string `json:"pythonFramework,omitempty"`
	Server       string `json:"pythonServer,omitempty"`
	App          string `json:"pythonApp,omitempty"`
	Workers      int    `json:"pythonWorkers,omitempty"`
	StartCommand string `json:"pythonStartCommand,omitempty"`
	Dependency   string `json:"pythonDependency,omitempty"`
}

type PythonRuntimeConfig struct {
	ProjectID   string `json:"projectId"`
	ServerID    string `json:"serverId"`
	Engine      string `json:"engine"`
	Framework   string `json:"framework"`
	App         string `json:"app"`
	Port        int    `json:"port"`
	Workers     int    `json:"workers"`
	AccessPort  int    `json:"accessPort"`
	ServiceName string `json:"serviceName"`
	URL         string `json:"url"`
	UpdatedAt   string `json:"updatedAt"`
}

type DeployPythonStatus struct {
	ProjectID   string `json:"projectId"`
	Available   bool   `json:"available"`
	Configured  bool   `json:"configured"`
	Running     bool   `json:"running"`
	Status      string `json:"status"`
	Message     string `json:"message"`
	Engine      string `json:"engine"`
	Framework   string `json:"framework"`
	App         string `json:"app"`
	Port        int    `json:"port"`
	Workers     int    `json:"workers"`
	AccessPort  int    `json:"accessPort"`
	ServiceName string `json:"serviceName"`
	Command     string `json:"command"`
	WorkDir     string `json:"workDir"`
	URL         string `json:"url"`
	LogUnit     string `json:"logUnit"`
}

var (
	fastapiAssignRe = regexp.MustCompile(`(?m)^\s*([A-Za-z_][A-Za-z0-9_]*)\s*=\s*FastAPI\s*\(`)
	flaskAssignRe   = regexp.MustCompile(`(?m)^\s*([A-Za-z_][A-Za-z0-9_]*)\s*=\s*Flask\s*\(`)
	pythonJunkDirRe = regexp.MustCompile(`(^|/)(\.venv|venv|node_modules|\.git|__pycache__|site-packages|\.tox|dist|build)(/|$)`)
)

func pythonSlug(rootFolder string) string {
	return dockerSlug(rootFolder)
}

func pythonServiceName(rootFolder string) string {
	return "decora-py-" + pythonSlug(rootFolder)
}

func pythonWorkDir(base, mode string) string {
	if mode == "managed" {
		return strings.TrimRight(base, "/") + "/current"
	}
	return base
}

func pythonWorkersDefault() int {
	return 2
}

func pythonStartCommand(engine, app string) string {
	if engine == "gunicorn" {
		return "gunicorn " + app
	}
	return "uvicorn " + app
}

func pythonInspectResult(framework, server, app, dependency string) PythonDetection {
	if framework == "" {
		framework = "python"
	}
	if server == "" {
		server = "uvicorn"
	}
	if app == "" {
		if server == "gunicorn" {
			app = "wsgi:app"
		} else {
			app = "main:app"
		}
	}
	return PythonDetection{
		Framework:    framework,
		Server:       server,
		App:          app,
		Workers:      pythonWorkersDefault(),
		StartCommand: pythonStartCommand(server, app),
		Dependency:   dependency,
	}
}

func pythonModulePath(relPath string) string {
	rel := strings.Trim(strings.ReplaceAll(relPath, "\\", "/"), "/")
	rel = strings.TrimPrefix(rel, "./")
	if strings.HasSuffix(rel, "/__init__.py") {
		rel = strings.TrimSuffix(rel, "/__init__.py")
	} else if rel == "__init__.py" {
		return ""
	} else if strings.HasSuffix(rel, ".py") {
		rel = strings.TrimSuffix(rel, ".py")
	} else {
		return ""
	}
	parts := strings.Split(rel, "/")
	for _, part := range parts {
		if part == "" || !regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`).MatchString(part) {
			return ""
		}
	}
	return strings.Join(parts, ".")
}

func pythonFilePreference(path string) int {
	lower := strings.ToLower(strings.TrimPrefix(path, "./"))
	depth := strings.Count(lower, "/")
	switch {
	case lower == "main.py":
		return 0
	case lower == "app.py":
		return 1
	case lower == "app/main.py":
		return 2
	case lower == "api/main.py":
		return 3
	case lower == "server.py":
		return 4
	case lower == "application.py":
		return 5
	case lower == "wsgi.py":
		return 6
	case lower == "app/__init__.py":
		return 7
	default:
		return 20 + depth
	}
}

// DetectPythonProject inspects a project tree and works out the framework,
// app server, import target and dependency file. It is shared by zip and
// GitHub repository scans.
func DetectPythonProject(fileNames []string, read func(string) string) PythonDetection {
	cleanNames := make([]string, 0, len(fileNames))
	lowerByName := map[string]string{}
	for _, name := range fileNames {
		normalized := strings.Trim(strings.ReplaceAll(name, "\\", "/"), "/")
		if normalized == "" || pythonJunkDirRe.MatchString(normalized) {
			continue
		}
		cleanNames = append(cleanNames, normalized)
		lowerByName[strings.ToLower(normalized)] = normalized
	}
	find := func(base string, maxDepth int) string {
		base = strings.ToLower(base)
		best := ""
		for _, name := range cleanNames {
			lower := strings.ToLower(name)
			if lower != base && !strings.HasSuffix(lower, "/"+base) {
				continue
			}
			depth := strings.Count(name, "/")
			if maxDepth >= 0 && depth > maxDepth {
				continue
			}
			if best == "" || len(name) < len(best) {
				best = name
			}
		}
		return best
	}
	readFile := func(base string, maxDepth int) (string, string) {
		name := find(base, maxDepth)
		if name == "" {
			return "", ""
		}
		if read == nil {
			return "", name
		}
		return read(name), name
	}
	requirements, requirementsPath := readFile("requirements.txt", 2)
	pyproject, pyprojectPath := readFile("pyproject.toml", 1)
	pipfile, pipfilePath := readFile("Pipfile", 1)
	deps := strings.ToLower(requirements + "\n" + pyproject + "\n" + pipfile)
	dependency := ""
	switch {
	case requirementsPath != "":
		dependency = requirementsPath
	case pyprojectPath != "":
		dependency = pyprojectPath
	case pipfilePath != "":
		dependency = pipfilePath
	}

	pyFiles := []string{}
	for _, name := range cleanNames {
		if strings.HasSuffix(strings.ToLower(name), ".py") {
			pyFiles = append(pyFiles, name)
		}
	}
	sort.SliceStable(pyFiles, func(i, j int) bool {
		pi, pj := pythonFilePreference(pyFiles[i]), pythonFilePreference(pyFiles[j])
		if pi != pj {
			return pi < pj
		}
		return len(pyFiles[i]) < len(pyFiles[j])
	})
	pyContent := map[string]string{}
	readPy := func(name string) string {
		if content, ok := pyContent[name]; ok {
			return content
		}
		content := ""
		if read != nil {
			content = read(name)
		}
		pyContent[name] = content
		return content
	}

	hasManage := find("manage.py", 1) != ""
	wsgiNames := []string{}
	for _, name := range pyFiles {
		if strings.HasSuffix(strings.ToLower(name), "wsgi.py") {
			wsgiNames = append(wsgiNames, name)
		}
	}
	sourcesHaveFastAPI := false
	sourcesHaveFlask := false
	scanLimit := len(pyFiles)
	if scanLimit > 60 {
		scanLimit = 60
	}
	for _, name := range pyFiles[:scanLimit] {
		content := readPy(name)
		lower := strings.ToLower(content)
		if strings.Contains(lower, "fastapi(") || strings.Contains(lower, "from fastapi") || strings.Contains(lower, "import fastapi") {
			sourcesHaveFastAPI = true
		}
		if strings.Contains(lower, "flask(") || strings.Contains(lower, "from flask") || strings.Contains(lower, "import flask") {
			sourcesHaveFlask = true
		}
	}

	framework := ""
	switch {
	case hasManage || strings.Contains(deps, "django") || (len(wsgiNames) > 0 && strings.Contains(deps, "django")):
		framework = "django"
	case strings.Contains(deps, "fastapi") || strings.Contains(deps, "starlette") || sourcesHaveFastAPI:
		framework = "fastapi"
	case strings.Contains(deps, "flask") || sourcesHaveFlask:
		framework = "flask"
	}

	app := ""
	switch framework {
	case "django":
		if len(wsgiNames) > 0 {
			sort.SliceStable(wsgiNames, func(i, j int) bool {
				return strings.Count(wsgiNames[i], "/") < strings.Count(wsgiNames[j], "/")
			})
			if module := pythonModulePath(wsgiNames[0]); module != "" {
				app = module + ":application"
			}
		}
		if app == "" {
			app = "wsgi:application"
		}
	case "fastapi", "flask":
		re := fastapiAssignRe
		if framework == "flask" {
			re = flaskAssignRe
		}
		varAttr := "app"
		found := false
		for _, name := range pyFiles[:scanLimit] {
			if m := re.FindStringSubmatch(readPy(name)); len(m) == 2 {
				if module := pythonModulePath(name); module != "" {
					app = module + ":" + m[1]
					found = true
					break
				}
			}
		}
		if !found {
			preferred := []string{"main.py", "app.py", "app/main.py", "api/main.py", "server.py", "application.py", "app/__init__.py", "wsgi.py"}
			for _, candidate := range preferred {
				name := find(candidate, 2)
				if name == "" {
					continue
				}
				if module := pythonModulePath(name); module != "" {
					app = module + ":" + varAttr
					found = true
					break
				}
			}
		}
		if !found {
			if framework == "fastapi" {
				app = "main:app"
			} else {
				app = "app:app"
			}
		}
	}

	server := ""
	switch framework {
	case "fastapi":
		server = "uvicorn"
	case "flask", "django":
		server = "gunicorn"
	default:
		hasMain := find("main.py", 1) != ""
		hasUvicorn := strings.Contains(deps, "uvicorn")
		if hasUvicorn || hasMain || sourcesHaveFastAPI {
			server = "uvicorn"
		} else {
			server = "gunicorn"
		}
		if app == "" {
			switch {
			case server == "uvicorn" && find("main.py", 1) != "":
				app = "main:app"
			case find("wsgi.py", 2) != "":
				if module := pythonModulePath(find("wsgi.py", 2)); module != "" {
					app = module + ":app"
				}
			case find("app.py", 1) != "":
				app = "app:app"
			case server == "uvicorn":
				app = "main:app"
			default:
				app = "app:app"
			}
		}
	}
	return pythonInspectResult(framework, server, app, dependency)
}

func applyPythonDetectionZip(scan *DeployZipScan, archive *zipArchive, rootPrefix string) {
	if archive == nil {
		return
	}
	prefix := ""
	if strings.TrimSpace(rootPrefix) != "" {
		prefix = strings.TrimSpace(rootPrefix) + "/"
	}
	files := map[string]*zip.File{}
	names := make([]string, 0, len(archive.files))
	for _, file := range archive.files {
		rel := file.Name
		if prefix != "" && strings.HasPrefix(rel, prefix) {
			rel = strings.TrimPrefix(rel, prefix)
		}
		names = append(names, rel)
		files[strings.ToLower(rel)] = file
	}
	detection := DetectPythonProject(names, func(name string) string {
		file := files[strings.ToLower(strings.TrimPrefix(name, "./"))]
		if file == nil {
			return ""
		}
		return archive.readText(file)
	})
	scan.PythonFramework = detection.Framework
	scan.PythonServer = detection.Server
	scan.PythonApp = detection.App
	scan.PythonWorkers = detection.Workers
	scan.PythonStartCommand = detection.StartCommand
	scan.PythonDependency = detection.Dependency
}

func applyPythonDetectionRepo(scan *DeployRepoScan, detection PythonDetection) {
	scan.PythonFramework = detection.Framework
	scan.PythonServer = detection.Server
	scan.PythonApp = detection.App
	scan.PythonWorkers = detection.Workers
	scan.PythonStartCommand = detection.StartCommand
	scan.PythonDependency = detection.Dependency
}

const pythonInspectScript = `python3 - <<'DECORA_PY_INSPECT'
import os, re, sys
root = os.getcwd()
skip = {'.venv','venv','node_modules','.git','__pycache__','site-packages','.tox','dist','build'}
files = []
for base, dirs, names in os.walk(root):
    dirs[:] = [d for d in dirs if d not in skip]
    for name in names:
        if name.endswith('.py'):
            rel = os.path.relpath(os.path.join(base, name), root).replace(os.sep, '/')
            files.append(rel)
            if len(files) >= 400:
                break
    if len(files) >= 400:
        break
def read_rel(rel):
    try:
        with open(os.path.join(root, rel), encoding='utf-8', errors='ignore') as fh:
            return fh.read(300000)
    except Exception:
        return ''
def find_file(base, max_depth=2):
    base_l = base.lower()
    best = ''
    for rel in candidates:
        low = rel.lower()
        if low != base_l and not low.endswith('/' + base_l):
            continue
        if max_depth >= 0 and rel.count('/') > max_depth:
            continue
        if not best or len(rel) < len(best):
            best = rel
    return best
all_names = []
for base, dirs, names in os.walk(root):
    dirs[:] = [d for d in dirs if d not in skip]
    for name in names:
        rel = os.path.relpath(os.path.join(base, name), root).replace(os.sep, '/')
        all_names.append(rel)
candidates = all_names
req_path = find_file('requirements.txt', 2)
pyproject_path = find_file('pyproject.toml', 1)
pipfile_path = find_file('Pipfile', 1)
deps = (read_rel(req_path) if req_path else '') + '\n' + (read_rel(pyproject_path) if pyproject_path else '') + '\n' + (read_rel(pipfile_path) if pipfile_path else '')
deps_l = deps.lower()
dependency = req_path or pyproject_path or pipfile_path or ''
framework = ''
manage = find_file('manage.py', 1)
wsgi_files = sorted([f for f in files if f.lower().endswith('wsgi.py')], key=lambda x: (x.count('/'), x))
sources = ''
for rel in files[:150]:
    sources += read_rel(rel) + '\n'
sources_l = sources.lower()
if manage or 'django' in deps_l or (wsgi_files and 'django' in deps_l):
    framework = 'django'
elif 'fastapi' in deps_l or 'starlette' in deps_l or 'fastapi(' in sources_l or 'from fastapi' in sources_l or 'import fastapi' in sources_l:
    framework = 'fastapi'
elif 'flask' in deps_l or 'flask(' in sources_l or 'from flask' in sources_l or 'import flask' in sources_l:
    framework = 'flask'
def module_path(rel):
    rel = rel.replace('\\', '/').strip('/')
    if rel.endswith('/__init__.py'):
        rel = rel[:-len('/__init__.py')]
    elif rel == '__init__.py':
        return ''
    elif rel.endswith('.py'):
        rel = rel[:-3]
    else:
        return ''
    parts = rel.split('/')
    if not parts or any(not re.match(r'^[A-Za-z_][A-Za-z0-9_]*$', p) for p in parts):
        return ''
    return '.'.join(parts)
app = ''
if framework == 'django':
    if wsgi_files:
        mod = module_path(wsgi_files[0])
        if mod:
            app = mod + ':application'
    if not app:
        app = 'wsgi:application'
elif framework in ('fastapi', 'flask'):
    pattern = r'(?m)^\s*([A-Za-z_][A-Za-z0-9_]*)\s*=\s*(FastAPI|Flask)\s*\('
    for rel in files[:150]:
        m = re.search(pattern, read_rel(rel))
        if m:
            mod = module_path(rel)
            if mod:
                app = mod + ':' + m.group(1)
                break
    if not app:
        preferred = ['main.py','app.py','app/main.py','api/main.py','server.py','application.py','app/__init__.py','wsgi.py']
        for cand in preferred:
            hit = find_file(cand, 2)
            if hit:
                mod = module_path(hit)
                if mod:
                    app = mod + ':app'
                    break
    if not app:
        app = 'main:app' if framework == 'fastapi' else 'app:app'
server = ''
if framework == 'fastapi':
    server = 'uvicorn'
elif framework in ('flask', 'django'):
    server = 'gunicorn'
else:
    main = find_file('main.py', 1)
    if 'uvicorn' in deps_l or main or 'fastapi(' in sources_l:
        server = 'uvicorn'
    else:
        server = 'gunicorn'
    if not app:
        if server == 'uvicorn' and main:
            app = 'main:app'
        elif find_file('wsgi.py', 2):
            mod = module_path(find_file('wsgi.py', 2))
            app = (mod + ':app') if mod else 'wsgi:app'
        elif find_file('app.py', 1):
            app = 'app:app'
        elif server == 'uvicorn':
            app = 'main:app'
        else:
            app = 'app:app'
workers = 2
for line in [('framework', framework), ('server', server), ('app', app), ('workers', workers), ('dependency', dependency)]:
    print('PY\t%s\t%s' % line)
DECORA_PY_INSPECT
`

func parsePythonInspect(out string) PythonDetection {
	values := map[string]string{}
	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimSpace(raw)
		if !strings.HasPrefix(line, "PY\t") {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) >= 3 {
			values[strings.TrimSpace(fields[1])] = strings.TrimSpace(strings.Join(fields[2:], "\t"))
		}
	}
	workers, _ := strconv.Atoi(values["workers"])
	if workers <= 0 {
		workers = pythonWorkersDefault()
	}
	detection := pythonInspectResult(values["framework"], values["server"], values["app"], values["dependency"])
	detection.Workers = workers
	return detection
}

func (s *Service) pythonRuntime(ctx context.Context, projectID string) (*PythonRuntimeConfig, error) {
	var cfg PythonRuntimeConfig
	err := s.db.QueryRowContext(ctx, `SELECT project_id, server_id, engine, framework, app, port, workers, access_port, service_name, url, updated_at
		FROM deploy_python_runtimes WHERE project_id = ?`, strings.TrimSpace(projectID)).
		Scan(&cfg.ProjectID, &cfg.ServerID, &cfg.Engine, &cfg.Framework, &cfg.App, &cfg.Port,
			&cfg.Workers, &cfg.AccessPort, &cfg.ServiceName, &cfg.URL, &cfg.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &cfg, nil
}

func (s *Service) savePythonRuntime(ctx context.Context, cfg PythonRuntimeConfig) error {
	cfg.UpdatedAt = s.timestamp()
	_, err := s.db.ExecContext(ctx, `INSERT INTO deploy_python_runtimes
		(project_id, server_id, engine, framework, app, port, workers, access_port, service_name, url, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(project_id) DO UPDATE SET server_id=excluded.server_id, engine=excluded.engine,
		framework=excluded.framework, app=excluded.app, port=excluded.port, workers=excluded.workers,
		access_port=excluded.access_port, service_name=excluded.service_name, url=excluded.url,
		updated_at=excluded.updated_at`,
		cfg.ProjectID, cfg.ServerID, cfg.Engine, cfg.Framework, cfg.App, cfg.Port, cfg.Workers,
		cfg.AccessPort, cfg.ServiceName, cfg.URL, cfg.UpdatedAt)
	return err
}

func (s *Service) usedPythonPorts(ctx context.Context, serverID, excludeProjectID string) map[int]bool {
	used := map[int]bool{}
	rows, err := s.db.QueryContext(ctx, `SELECT port, access_port FROM deploy_python_runtimes WHERE server_id = ? AND project_id != ?`,
		serverID, strings.TrimSpace(excludeProjectID))
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var port, accessPort int
			if rows.Scan(&port, &accessPort) == nil {
				if port > 0 {
					used[port] = true
				}
				if accessPort > 0 {
					used[accessPort] = true
				}
			}
		}
	}
	for port := range s.usedAccessPorts(ctx, serverID) {
		used[port] = true
	}
	return used
}

func choosePythonPort(used map[int]bool, min, max int) int {
	for port := min; port <= max; port++ {
		if !used[port] {
			return port
		}
	}
	return 0
}

func pythonPortFile(base string) string {
	return base + "/shared/decora-python-port"
}

func pythonAccessPortFile(base string) string {
	return base + "/shared/decora-python-access-port"
}

func pythonPrevTargetFile(base string) string {
	return base + "/shared/decora-python-prev-target"
}

func pythonVhostName(rootFolder string) string {
	return "decora-" + pythonSlug(rootFolder)
}

func pythonServeScript(args PythonServeArgs) string {
	unit := args.ServiceName
	unitFile := "/etc/systemd/system/" + unit + ".service"
	var execStart string
	if args.Engine == "gunicorn" {
		execStart = args.WorkDir + "/.venv/bin/python -m gunicorn --bind 127.0.0.1:" + strconv.Itoa(args.Port) +
			" --workers " + strconv.Itoa(args.Workers) + " --access-logfile - --error-logfile - " + args.App
	} else {
		execStart = args.WorkDir + "/.venv/bin/python -m uvicorn " + args.App +
			" --host 127.0.0.1 --port " + strconv.Itoa(args.Port) + " --workers " + strconv.Itoa(args.Workers)
	}
	unitContent := "[Unit]\nDescription=Decora Python app " + args.RootFolder + "\nAfter=network.target\n\n" +
		"[Service]\nType=simple\n$UNIT_USER\nWorkingDirectory=" + args.WorkDir + "\nExecStart=" + execStart + "\n" +
		"Restart=always\nRestartSec=3\n\n[Install]\nWantedBy=multi-user.target\n"
	vhost := BuildNginxVhost(args.RootFolder, "python", args.Domain, args.AccessPort, "", "", strconv.Itoa(args.Port))
	vhostName := args.VhostName
	vhostPath := "/etc/nginx/sites-available/" + vhostName
	vhostEnabled := "/etc/nginx/sites-enabled/" + vhostName
	var b strings.Builder
	b.WriteString("set -eu\n")
	b.WriteString(deployPermissionsPreamble())
	b.WriteString("WORKDIR=" + shQuote(args.WorkDir) + "\n")
	b.WriteString("PORT=" + strconv.Itoa(args.Port) + "\n")
	b.WriteString("SERVICE=" + shQuote(unit) + "\n")
	b.WriteString("if [ ! -x \"$WORKDIR/.venv/bin/python\" ]; then echo 'The Python virtual environment was not built in this release.' >&2; exit 1; fi\n")
	b.WriteString("if [ \"$(id -u)\" = \"0\" ]; then UNIT_USER=\"\"; else UNIT_USER=\"User=$(id -un)\"; fi\n")
	b.WriteString("$SUDO mkdir -p " + shQuote(args.Base+"/shared") + "\n")
	b.WriteString("printf '%s' " + shQuote(strconv.Itoa(args.Port)) + " > " + shQuote(pythonPortFile(args.Base)) + "\n")
	if args.AccessPort > 0 {
		b.WriteString("printf '%s' " + shQuote(strconv.Itoa(args.AccessPort)) + " > " + shQuote(pythonAccessPortFile(args.Base)) + "\n")
	}
	b.WriteString("$SUDO tee " + shQuote(unitFile) + " >/dev/null <<DECORA_PY_UNIT\n" + unitContent + "DECORA_PY_UNIT\n")
	b.WriteString("$SUDO systemctl daemon-reload\n")
	b.WriteString("$SUDO systemctl enable \"$SERVICE\" >/dev/null 2>&1 || true\n")
	b.WriteString("if ! $SUDO systemctl restart \"$SERVICE\" >/dev/null 2>&1; then echo 'The Python service could not be started.' >&2; exit 1; fi\n")
	b.WriteString(`READY=0
for i in $(seq 1 30); do
  if python3 - "$PORT" <<'DECORA_PY_WAIT'
import sys, urllib.request, urllib.error
port = sys.argv[1]
try:
    urllib.request.urlopen('http://127.0.0.1:' + port + '/', timeout=2)
    sys.exit(0)
except urllib.error.HTTPError:
    sys.exit(0)
except Exception:
    sys.exit(1)
DECORA_PY_WAIT
  then READY=1; break; fi
  if ! $SUDO systemctl is-active --quiet "$SERVICE"; then break; fi
  sleep 1
done
if [ "$READY" != "1" ]; then
  echo "The Python app did not answer on 127.0.0.1:$PORT. Recent service log:" >&2
  $SUDO journalctl -u "$SERVICE" -n 30 --no-pager >&2 2>/dev/null || true
  exit 1
fi
`)
	if args.VhostName != "" {
		b.WriteString("cat > /tmp/decora-py-vhost-$$ <<'DECORA_PY_VHOST'\n" + vhost + "DECORA_PY_VHOST\n")
		b.WriteString("$SUDO cp /tmp/decora-py-vhost-$$ " + shQuote(vhostPath) + "\n")
		b.WriteString("rm -f /tmp/decora-py-vhost-$$\n")
		b.WriteString("$SUDO ln -sf " + shQuote(vhostPath) + " " + shQuote(vhostEnabled) + "\n")
		b.WriteString("if ! $SUDO nginx -t >/tmp/decora-py-nginx-test 2>&1; then\n")
		b.WriteString("  cat /tmp/decora-py-nginx-test >&2\n")
		b.WriteString("  rm -f /tmp/decora-py-nginx-test " + shQuote(vhostEnabled) + "\n")
		b.WriteString("  echo 'The nginx configuration test failed.' >&2\n")
		b.WriteString("  exit 1\n")
		b.WriteString("fi\ncat /tmp/decora-py-nginx-test\nrm -f /tmp/decora-py-nginx-test\n")
		b.WriteString("$SUDO systemctl reload nginx 2>/dev/null || $SUDO service nginx reload 2>/dev/null || true\n")
	}
	if args.AccessPort > 0 {
		b.WriteString("if command -v ufw >/dev/null 2>&1 && ufw status 2>/dev/null | grep -q 'Status: active'; then $SUDO ufw allow " + strconv.Itoa(args.AccessPort) + "/tcp >/dev/null 2>&1 || true; fi\n")
	}
	b.WriteString("echo " + shQuote(fmt.Sprintf("Python app is running with %s on 127.0.0.1:%d (%d worker(s), app %s).", args.EngineLabel, args.Port, args.Workers, args.App)) + "\n")
	return b.String()
}

type PythonServeArgs struct {
	Base        string
	WorkDir     string
	RootFolder  string
	ServiceName string
	Engine      string
	EngineLabel string
	Framework   string
	App         string
	Port        int
	Workers     int
	AccessPort  int
	Domain      string
	VhostName   string
}

func (r *deployRun) pythonServe(stepIndex int) error {
	project := r.project
	workDir := pythonWorkDir(r.base, project.Mode)
	inspect := "cd " + shQuote(workDir) + " && " + pythonInspectScript
	result, err := r.svc.remote.Exec(context.Background(), r.serverID, inspect)
	if err != nil {
		return fmt.Errorf("Could not inspect the Python project: %w", err)
	}
	if result.ExitCode != 0 && !strings.Contains(result.Output, "PY\t") {
		return errors.New("Could not inspect the Python project. Check that Python 3 is installed and the build finished.")
	}
	detection := parsePythonInspect(result.Output)
	r.logStep(stepIndex, fmt.Sprintf("Detected %s with %s (app %s).", detection.Framework, detection.Server, detection.App))
	existing, err := r.svc.pythonRuntime(context.Background(), project.ID)
	if err != nil {
		return fmt.Errorf("Could not read the Python runtime settings: %w", err)
	}
	used := r.svc.usedPythonPorts(context.Background(), r.serverID, project.ID)
	if out, err := r.svc.remote.Exec(context.Background(), r.serverID, "ss -ltn 2>/dev/null || netstat -ltn 2>/dev/null || true"); err == nil {
		for port := range ParseListeningPorts(out.Output) {
			used[port] = true
		}
	}
	port := 0
	if existing != nil && existing.Port >= PythonPortMin && existing.Port <= PythonPortMax {
		port = existing.Port
	}
	if port == 0 {
		if out, err := r.svc.remote.Exec(context.Background(), r.serverID, "cat "+shQuote(pythonPortFile(r.base))+" 2>/dev/null"); err == nil {
			if parsed, _ := strconv.Atoi(strings.TrimSpace(out.Output)); parsed >= PythonPortMin && parsed <= PythonPortMax && !used[parsed] {
				port = parsed
			}
		}
	}
	if port == 0 {
		port = choosePythonPort(used, PythonPortMin, PythonPortMax)
	}
	if port == 0 {
		return errors.New("No free port is available between 8000 and 8999 for the Python app. Free a port and deploy again.")
	}
	used[port] = true
	access := r.svc.getAccess(context.Background(), project.ID)
	domain := strings.TrimSpace(access.Domain)
	for _, svc := range project.Services {
		if svc.ID == "nginx" && strings.TrimSpace(svc.Domain) != "" {
			domain = strings.TrimSpace(svc.Domain)
		}
	}
	accessPort := 0
	if domain == "" {
		if access.Port >= PythonPortMin && access.Port <= PythonPortMax && !used[access.Port] {
			accessPort = access.Port
		} else if existing != nil && existing.AccessPort >= PythonPortMin && existing.AccessPort <= PythonPortMax && !used[existing.AccessPort] {
			accessPort = existing.AccessPort
		} else {
			accessPort = choosePythonPort(used, PythonPortMin, PythonPortMax)
		}
		if accessPort == 0 {
			return errors.New("No free port is available between 8000 and 8999 for the nginx proxy. Free a port and deploy again.")
		}
		used[accessPort] = true
	}
	serviceName := pythonServiceName(project.RootFolder)
	workers := detection.Workers
	if existing != nil && existing.Workers > 0 {
		workers = existing.Workers
	}
	args := PythonServeArgs{
		Base: r.base, WorkDir: workDir, RootFolder: project.RootFolder,
		ServiceName: serviceName, Engine: detection.Server, EngineLabel: labelPythonEngine(detection.Server),
		Framework: detection.Framework, App: detection.App, Port: port, Workers: workers,
		AccessPort: accessPort, Domain: domain, VhostName: pythonVhostName(project.RootFolder),
	}
	script := pythonServeScript(args)
	output, code, err := r.runRemoteScript(stepIndex, "serve", script, 150)
	if err != nil {
		return fmt.Errorf("Could not start the Python app: %w", err)
	}
	if code != 0 {
		return errors.New(lastOutputMessage(output, "The Python app could not be started. Check the log above."))
	}
	ipOut, _ := r.svc.remote.Exec(context.Background(), r.serverID, `hostname -I 2>/dev/null | awk '{print $1}'`)
	ip := strings.TrimSpace(ipOut.Output)
	url := BuildAccessURL(ip, accessPort, domain)
	mode := "port"
	if domain != "" {
		mode = "domain"
	}
	if err := r.svc.checkExternalHTTP(url); err != nil {
		return fmt.Errorf("The Python app started, but %s did not answer HTTP 200: %w", url, err)
	}
	accessRecord := DeployAccess{
		ProjectID: project.ID, ServerID: r.serverID, Mode: mode, Port: accessPort, Domain: domain,
		URL: url, Success: true, Message: "Live: " + url,
		FirewallNote: fmt.Sprintf("Port %d allowed in UFW if active.", accessPort),
		VhostPath:    "/etc/nginx/sites-available/" + pythonVhostName(project.RootFolder),
		UpdatedAt:    r.svc.timestamp(),
	}
	if domain != "" {
		accessRecord.FirewallNote = ""
	}
	_ = r.svc.saveAccess(context.Background(), accessRecord)
	runtimeCfg := PythonRuntimeConfig{
		ProjectID: project.ID, ServerID: r.serverID, Engine: detection.Server,
		Framework: detection.Framework, App: detection.App, Port: port, Workers: workers,
		AccessPort: accessPort, ServiceName: serviceName, URL: url,
	}
	if err := r.svc.savePythonRuntime(context.Background(), runtimeCfg); err != nil {
		return fmt.Errorf("Could not save the Python runtime settings: %w", err)
	}
	r.deployment.SiteURL = url
	r.logStep(stepIndex, "nginx proxy is live at "+url)
	return nil
}

func labelPythonEngine(engine string) string {
	if engine == "gunicorn" {
		return "Gunicorn"
	}
	return "Uvicorn"
}

func pythonRuntimeCommand(cfg PythonRuntimeConfig) string {
	if cfg.Engine == "gunicorn" {
		return "gunicorn --bind 127.0.0.1:" + strconv.Itoa(cfg.Port) + " --workers " + strconv.Itoa(cfg.Workers) + " " + cfg.App
	}
	return "uvicorn " + cfg.App + " --host 127.0.0.1 --port " + strconv.Itoa(cfg.Port) + " --workers " + strconv.Itoa(cfg.Workers)
}

func (s *Service) pythonProjectBase(ctx context.Context, serverID, projectID string) (DeployProject, string, string, error) {
	project, err := s.GetDeployProject(ctx, projectID)
	if err != nil {
		return project, "", "", err
	}
	if project.ServerID != serverID {
		return project, "", "", errors.New("project belongs to another server")
	}
	if project.Stack != "python" {
		return project, "", "", errors.New("this project is not a Python deployment")
	}
	base := deployBasePath(project.TargetPath, project.RootFolder)
	return project, base, pythonWorkDir(base, project.Mode), nil
}

func (s *Service) DeployPythonStatus(ctx context.Context, serverID, projectID string) (DeployPythonStatus, error) {
	if s.remote == nil {
		return DeployPythonStatus{}, errors.New("remote service is unavailable")
	}
	project, base, workDir, err := s.pythonProjectBase(ctx, serverID, projectID)
	if err != nil {
		return DeployPythonStatus{}, err
	}
	cfg, err := s.pythonRuntime(ctx, projectID)
	if err != nil {
		return DeployPythonStatus{}, err
	}
	runtimeCfg := PythonRuntimeConfig{
		ProjectID: project.ID, ServerID: serverID, Engine: "uvicorn", Framework: "python",
		App: "main:app", Workers: pythonWorkersDefault(), ServiceName: pythonServiceName(project.RootFolder),
	}
	if cfg != nil {
		runtimeCfg = *cfg
	}
	access := s.getAccess(ctx, projectID)
	if runtimeCfg.URL == "" {
		runtimeCfg.URL = access.URL
	}
	if runtimeCfg.AccessPort == 0 {
		runtimeCfg.AccessPort = access.Port
	}
	script := `SERVICE=` + shQuote(runtimeCfg.ServiceName) + `
UNIT=/etc/systemd/system/$SERVICE.service
if [ ! -f "$UNIT" ]; then echo 'UNIT=0'; else echo 'UNIT=1'; fi
if command -v systemctl >/dev/null 2>&1; then
  echo "ACTIVE=$(systemctl is-active "$SERVICE" 2>/dev/null || true)"
  echo "ENABLED=$(systemctl is-enabled "$SERVICE" 2>/dev/null || true)"
  echo "PID=$(systemctl show -p MainPID --value "$SERVICE" 2>/dev/null || true)"
else
  echo 'ACTIVE=unknown'; echo 'ENABLED=unknown'; echo 'PID=0'
fi
if [ -f ` + shQuote(pythonPortFile(base)) + ` ]; then echo "PORT=$(cat ` + shQuote(pythonPortFile(base)) + ` 2>/dev/null | tr -dc '0-9')"; fi
`
	res, err := s.remote.Exec(ctx, serverID, script)
	if err != nil {
		return DeployPythonStatus{}, err
	}
	values := map[string]string{}
	for _, raw := range strings.Split(res.Output, "\n") {
		parts := strings.SplitN(strings.TrimSpace(raw), "=", 2)
		if len(parts) == 2 {
			values[parts[0]] = strings.TrimSpace(parts[1])
		}
	}
	status := DeployPythonStatus{
		ProjectID: project.ID, Available: true, Engine: runtimeCfg.Engine, Framework: runtimeCfg.Framework,
		App: runtimeCfg.App, Port: runtimeCfg.Port, Workers: runtimeCfg.Workers,
		AccessPort: runtimeCfg.AccessPort, ServiceName: runtimeCfg.ServiceName, Command: pythonRuntimeCommand(runtimeCfg),
		WorkDir: workDir, URL: runtimeCfg.URL, LogUnit: runtimeCfg.ServiceName,
	}
	if parsed, _ := strconv.Atoi(values["PORT"]); parsed > 0 {
		status.Port = parsed
		status.Command = pythonRuntimeCommand(PythonRuntimeConfig{Engine: runtimeCfg.Engine, Port: parsed, Workers: runtimeCfg.Workers, App: runtimeCfg.App})
	}
	if values["UNIT"] != "1" {
		status.Configured = false
		status.Running = false
		status.Status = "not-deployed"
		status.Message = "Not deployed yet."
		return status, nil
	}
	status.Configured = true
	if values["ACTIVE"] == "active" {
		status.Running = true
		status.Status = "running"
		status.Message = labelPythonEngine(runtimeCfg.Engine) + " is running on 127.0.0.1:" + strconv.Itoa(status.Port) + "."
	} else {
		status.Status = "stopped"
		status.Message = labelPythonEngine(runtimeCfg.Engine) + " service is stopped."
	}
	return status, nil
}

func (s *Service) DeployPythonAction(ctx context.Context, serverID, projectID, action string) (remote.SystemActionResult, error) {
	if s.remote == nil {
		return remote.SystemActionResult{}, errors.New("remote service is unavailable")
	}
	action = strings.ToLower(strings.TrimSpace(action))
	if action != "start" && action != "stop" && action != "restart" {
		return remote.SystemActionResult{}, errors.New("action must be start, stop or restart")
	}
	project, _, _, err := s.pythonProjectBase(ctx, serverID, projectID)
	if err != nil {
		return remote.SystemActionResult{}, err
	}
	cfg, err := s.pythonRuntime(ctx, projectID)
	if err != nil {
		return remote.SystemActionResult{}, err
	}
	serviceName := pythonServiceName(project.RootFolder)
	if cfg != nil && cfg.ServiceName != "" {
		serviceName = cfg.ServiceName
	}
	script := "if [ \"$(id -u)\" = \"0\" ]; then SUDO=\"\"; elif command -v sudo >/dev/null 2>&1 && sudo -n true 2>/dev/null; then SUDO=\"sudo -n\"; else SUDO=\"\"; fi\n" +
		"if [ ! -f " + shQuote("/etc/systemd/system/"+serviceName+".service") + " ]; then echo 'This Python service has not been deployed yet.' >&2; exit 1; fi\n" +
		"if ! $SUDO systemctl " + action + " " + shQuote(serviceName) + " >/dev/null 2>&1; then echo " + shQuote("Could not "+action+" the Python service. Check the service log.") + " >&2; exit 1; fi\n" +
		"echo " + shQuote(strings.ToUpper(action[:1])+action[1:]+" "+serviceName) + "\n"
	res, err := s.remote.Exec(ctx, serverID, script)
	if err != nil {
		return remote.SystemActionResult{}, err
	}
	past := map[string]string{"start": "Started", "stop": "Stopped", "restart": "Restarted"}[action]
	result := remote.SystemActionResult{Output: strings.TrimSpace(res.Output), Message: past + " " + serviceName, ExitCode: res.ExitCode}
	if res.ExitCode != 0 {
		return result, errors.New(tailOutput(res.Output))
	}
	return result, nil
}

func (s *Service) DeployPythonLogs(ctx context.Context, serverID, projectID string, tail int) (string, error) {
	if s.remote == nil {
		return "", errors.New("remote service is unavailable")
	}
	if tail <= 0 || tail > 2000 {
		tail = 200
	}
	project, _, _, err := s.pythonProjectBase(ctx, serverID, projectID)
	if err != nil {
		return "", err
	}
	cfg, err := s.pythonRuntime(ctx, projectID)
	if err != nil {
		return "", err
	}
	serviceName := pythonServiceName(project.RootFolder)
	if cfg != nil && cfg.ServiceName != "" {
		serviceName = cfg.ServiceName
	}
	script := deploySudoPreamble + "if command -v journalctl >/dev/null 2>&1; then $SUDO journalctl -u " + shQuote(serviceName) + " -n " + strconv.Itoa(tail) + " --no-pager 2>&1 | tail -n " + strconv.Itoa(tail) + "; else echo 'journalctl is not available on this server.'; fi"
	res, err := s.remote.Exec(ctx, serverID, script)
	if err != nil {
		return "", err
	}
	out := strings.TrimSpace(res.Output)
	if out == "" {
		return "No log output yet.", nil
	}
	return out, nil
}

func (s *Service) removePythonRuntime(ctx context.Context, serverID string, project DeployProject) error {
	if s.remote == nil {
		return nil
	}
	cfg, _ := s.pythonRuntime(ctx, project.ID)
	serviceName := pythonServiceName(project.RootFolder)
	if cfg != nil && cfg.ServiceName != "" {
		serviceName = cfg.ServiceName
	}
	base := deployBasePath(project.TargetPath, project.RootFolder)
	script := "if [ \"$(id -u)\" = \"0\" ]; then SUDO=\"\"; elif command -v sudo >/dev/null 2>&1 && sudo -n true 2>/dev/null; then SUDO=\"sudo -n\"; else SUDO=\"\"; fi\n" +
		"$SUDO systemctl stop " + shQuote(serviceName) + " >/dev/null 2>&1 || true\n" +
		"$SUDO systemctl disable " + shQuote(serviceName) + " >/dev/null 2>&1 || true\n" +
		"$SUDO rm -f " + shQuote("/etc/systemd/system/"+serviceName+".service") + "\n" +
		"if command -v systemctl >/dev/null 2>&1; then $SUDO systemctl daemon-reload >/dev/null 2>&1 || true; fi\n" +
		"VHOST=" + shQuote("/etc/nginx/sites-available/"+pythonVhostName(project.RootFolder)) + "\n" +
		"$SUDO rm -f \"$VHOST\" " + shQuote("/etc/nginx/sites-enabled/"+pythonVhostName(project.RootFolder)) + "\n" +
		"if command -v nginx >/dev/null 2>&1 && $SUDO nginx -t >/dev/null 2>&1; then $SUDO systemctl reload nginx >/dev/null 2>&1 || true; fi\n" +
		"rm -f " + shQuote(pythonPortFile(base)) + " " + shQuote(pythonAccessPortFile(base)) + "\n"
	if _, err := s.remote.Exec(ctx, serverID, script); err != nil {
		return fmt.Errorf("remove Python runtime: %w", err)
	}
	return nil
}

func PythonFixCommands(user string) string {
	user = strings.TrimSpace(user)
	if user == "" {
		user = "deploy"
	}
	return fmt.Sprintf(`# Python deploy prerequisites for Decora Deploy (%s)
# Python deploy: install Python 3, pip and venv when missing
if ! command -v python3 >/dev/null 2>&1 || ! python3 -m pip --version >/dev/null 2>&1 || ! python3 -c 'import venv, ensurepip' >/dev/null 2>&1; then
  if command -v apt-get >/dev/null 2>&1; then
    apt-get -y update || true
    DEBIAN_FRONTEND=noninteractive apt-get -y install python3 python3-pip python3-venv
  elif command -v dnf >/dev/null 2>&1; then
    dnf -y install python3 python3-pip
  elif command -v yum >/dev/null 2>&1; then
    yum -y install python3 python3-pip
  elif command -v apk >/dev/null 2>&1; then
    apk add python3 py3-pip
  fi
fi
# nginx reverse proxy for the Python app
if ! command -v nginx >/dev/null 2>&1; then
  if command -v apt-get >/dev/null 2>&1; then
    DEBIAN_FRONTEND=noninteractive apt-get -y install nginx
  elif command -v dnf >/dev/null 2>&1; then
    dnf -y install nginx
  elif command -v yum >/dev/null 2>&1; then
    yum -y install nginx
  elif command -v apk >/dev/null 2>&1; then
    apk add nginx
  fi
fi
if command -v systemctl >/dev/null 2>&1; then systemctl enable --now nginx >/dev/null 2>&1 || true; fi
`, user)
}

const pythonPreflightScript = `if command -v python3 >/dev/null 2>&1; then
  printf 'PY_CHECK\tpython3\tok\t%s\n' "$(python3 --version 2>&1)"
else
  printf 'PY_CHECK\tpython3\tmissing\tPython 3 is not installed on this server.\n'
fi
if command -v python3 >/dev/null 2>&1 && python3 -m pip --version >/dev/null 2>&1; then
  printf 'PY_CHECK\tpip\tok\t%s\n' "$(python3 -m pip --version 2>&1 | head -1)"
elif command -v pip3 >/dev/null 2>&1; then
  printf 'PY_CHECK\tpip\tok\t%s\n' "$(pip3 --version 2>&1 | head -1)"
else
  printf 'PY_CHECK\tpip\tmissing\tpip is not installed for Python 3.\n'
fi
if command -v python3 >/dev/null 2>&1 && python3 -c 'import venv, ensurepip' >/dev/null 2>&1; then
  printf 'PY_CHECK\tpython_venv\tok\tPython virtual environments are available.\n'
else
  printf 'PY_CHECK\tpython_venv\tmissing\tPython virtual environments are not available (python3-venv).\n'
fi
if command -v systemctl >/dev/null 2>&1; then
  printf 'PY_CHECK\tsystemctl\tok\tsystemd is available.\n'
else
  printf 'PY_CHECK\tsystemctl\tmissing\tsystemd (systemctl) is required to run the Python service.\n'
fi
`

func pythonPrereqLabels() map[string]string {
	return map[string]string{
		"python3":     "Python 3",
		"pip":         "pip",
		"python_venv": "Python venv",
		"systemctl":   "Service manager",
	}
}

func parsePythonPreflight(out string, pre *DeployPreflight) {
	labels := pythonPrereqLabels()
	for _, raw := range strings.Split(out, "\n") {
		fields := strings.Split(strings.TrimSpace(raw), "\t")
		if len(fields) < 4 || fields[0] != "PY_CHECK" {
			continue
		}
		id := strings.TrimSpace(fields[1])
		status := strings.TrimSpace(fields[2])
		detail := strings.Join(fields[3:], " ")
		label := labels[id]
		if label == "" {
			label = id
		}
		pre.Checks = append(pre.Checks, PermissionCheck{ID: id, Label: label, Status: status, Detail: detail})
		if status != "ok" {
			pre.Missing = append(pre.Missing, detail)
		}
	}
	if len(pre.Missing) > 0 {
		pre.FixScript += PythonFixCommands(pre.User)
		pre.Summary = fmt.Sprintf("%d prerequisite issue(s) found. Apply the fix before deploying.", len(pre.Missing))
	} else if len(pre.Checks) > 0 && len(pre.Missing) == 0 {
		pre.Summary = "All deploy permissions look good."
	}
}

func (s *Service) pythonPreflight(ctx context.Context, serverID string, pre *DeployPreflight) error {
	res, err := s.remote.Exec(ctx, serverID, pythonPreflightScript)
	if err != nil {
		return err
	}
	parsePythonPreflight(res.Output, pre)
	return nil
}
