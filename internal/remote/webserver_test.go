package remote

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func sampleWebServerStatus() string {
	lines := []string{
		"IP\t103.42.5.212",
		"PREREQ\tsudo\tok\tRunning as root",
		"PREREQ\tpackage_manager\tok\tUsing apt-get",
		"PREREQ\tservice_manager\tok\tUsing systemd (systemctl)",
		"PREREQ\tphp_fpm\tmissing\tPHP-FPM is required before adding PHP sites.",
		"PKG\tapache2\tavailable\tapache2 2.4.58 is available from configured apt sources.",
		"PKG\tcaddy\tmissing\tcaddy is not in configured apt sources.",
		"SRV\tnginx\tnginx version: nginx/1.24.0 (Ubuntu)\tactive\tenabled",
		"SITE\t/etc/nginx/sites-available/default\tdefault\t0",
		"C\tserver {",
		"C\t    listen 80 default_server;",
		"C\t    root /var/www/html;",
		"C\t    server_name _;",
		"C\t    location / {",
		"C\t        try_files $uri $uri/ =404;",
		"C\t    }",
		"C\t}",
		"END",
		"SITE\t/etc/nginx/sites-available/rongomonch\trongomonch\t1",
		"C\tserver {",
		"C\t    listen 80;",
		"C\t    listen 443 ssl;",
		"C\t    server_name www.rongomonch.com rongomonch.com;",
		"C\t    root /var/www/rongomonch/current/public;",
		"C\t    ssl_certificate /etc/nginx/ssl/rongomonch.pem;",
		"C\t    location / {",
		"C\t        proxy_pass http://127.0.0.1:8010;",
		"C\t    }",
		"C\t}",
		"END",
		"CFG\t/etc/nginx/nginx.conf",
		"CFG\t/etc/nginx/sites-available/rongomonch",
		"CERT\t/etc/nginx/ssl/rongomonch.pem\tC=US, O=\"CloudFlare, Inc.\", CN=rongomonch.com\tDec  1 23:59:59 2041 GMT",
		"PORT\tLISTEN 0 511 0.0.0.0:443 0.0.0.0:* users:((\"nginx\",pid=904,fd=7),(\"nginx\",pid=903,fd=7))",
		"PORT\tLISTEN 0 511 0.0.0.0:80 0.0.0.0:* users:((\"nginx\",pid=904,fd=6),(\"nginx\",pid=903,fd=6))",
		"PORT\tLISTEN 0 128 0.0.0.0:22 0.0.0.0:* users:((\"sshd\",pid=700,fd=3))",
	}
	return strings.Join(lines, "\n") + "\n"
}

func TestParseWebServerStatus(t *testing.T) {
	status := parseWebServerStatus(sampleWebServerStatus())

	if status.ServerIP != "103.42.5.212" {
		t.Fatalf("server ip = %q", status.ServerIP)
	}
	if len(status.Installed) != 1 {
		t.Fatalf("installed = %d", len(status.Installed))
	}
	nginx := status.Installed[0]
	if nginx.Label != "Nginx" || !nginx.Active || !nginx.BootEnabled {
		t.Fatalf("unexpected installed server: %+v", nginx)
	}
	if nginx.Version != "v1.24.0 (Ubuntu)" {
		t.Fatalf("version = %q", nginx.Version)
	}
	if len(status.Sites) != 2 {
		t.Fatalf("sites = %d", len(status.Sites))
	}

	def := status.Sites[0]
	if !def.Default || def.Kind != "static" || def.Folder != "/var/www/html" {
		t.Fatalf("unexpected default site: %+v", def)
	}

	proxy := status.Sites[1]
	if !proxy.HTTPS || proxy.Kind != "proxy" {
		t.Fatalf("unexpected proxy site: %+v", proxy)
	}
	if proxy.ProxyTarget != "http://127.0.0.1:8010" {
		t.Fatalf("proxy target = %q", proxy.ProxyTarget)
	}
	if len(proxy.Domains) != 2 || proxy.Domains[0] != "www.rongomonch.com" {
		t.Fatalf("domains = %v", proxy.Domains)
	}
	if proxy.Lines != "1-10" {
		t.Fatalf("lines = %q", proxy.Lines)
	}
	if proxy.Certificate == nil || !strings.Contains(proxy.Certificate.Subject, "CloudFlare") {
		t.Fatalf("certificate = %+v", proxy.Certificate)
	}

	if len(status.Ports) != 2 {
		t.Fatalf("ports = %d (%v)", len(status.Ports), status.Ports)
	}
	if len(status.ConfigFiles) != 2 {
		t.Fatalf("config files = %d", len(status.ConfigFiles))
	}
	if len(status.Available) != 6 {
		t.Fatalf("available = %d", len(status.Available))
	}
	if len(status.Prerequisites) != 4 {
		t.Fatalf("prerequisites = %d (%+v)", len(status.Prerequisites), status.Prerequisites)
	}
	if status.Prerequisites[0].Key != "sudo" || status.Prerequisites[0].Label != "Privileged access" || status.Prerequisites[0].Status != "ok" {
		t.Fatalf("unexpected sudo prerequisite: %+v", status.Prerequisites[0])
	}
	if status.Prerequisites[3].Key != "php_fpm" || status.Prerequisites[3].Status != "missing" {
		t.Fatalf("unexpected php prerequisite: %+v", status.Prerequisites[3])
	}
	var caddy *WebServerInfo
	for i := range status.Available {
		if status.Available[i].Name == "caddy" {
			caddy = &status.Available[i]
		}
	}
	if caddy == nil || caddy.PackageStatus != "missing" || !strings.Contains(caddy.PackageDetail, "not in configured apt sources") {
		t.Fatalf("unexpected caddy package check: %+v", caddy)
	}
}

func TestWebServerActionScriptPrerequisitesAndOrder(t *testing.T) {
	install, _, err := RunWebServerActionScript("install", "caddy")
	if err != nil {
		t.Fatalf("install script: %v", err)
	}
	for _, want := range []string{
		"Root or passwordless sudo is required",
		"apt-get -y install 'caddy' || { echo",
		"Caddy needs the official Caddy package repository",
		"systemctl enable 'caddy'",
		"systemctl start 'caddy'",
	} {
		if !strings.Contains(install, want) {
			t.Fatalf("install script missing %q:\n%s", want, install)
		}
	}
	if !(strings.Index(install, "apt-get -y install") < strings.Index(install, "systemctl enable") &&
		strings.Index(install, "systemctl enable") < strings.Index(install, "systemctl start")) {
		t.Fatalf("install order is not package -> enable -> start:\n%s", install)
	}

	reload, _, err := RunWebServerActionScript("reload", "nginx")
	if err != nil {
		t.Fatalf("reload script: %v", err)
	}
	if !strings.Contains(reload, "Nginx is not installed on this server. Install it first.") {
		t.Fatalf("reload script missing installed guard:\n%s", reload)
	}

	uninstall, _, err := RunWebServerActionScript("uninstall", "nginx")
	if err != nil {
		t.Fatalf("uninstall script: %v", err)
	}
	for _, want := range []string{
		"systemctl stop 'nginx'",
		"systemctl disable 'nginx'",
		"apt-get -y purge 'nginx' || { echo",
	} {
		if !strings.Contains(uninstall, want) {
			t.Fatalf("uninstall script missing %q:\n%s", want, uninstall)
		}
	}
	if !(strings.Index(uninstall, "systemctl stop") < strings.Index(uninstall, "apt-get -y purge")) {
		t.Fatalf("uninstall must stop service before purge:\n%s", uninstall)
	}
}

func TestRunWebServerActionScriptRejectsInjection(t *testing.T) {
	cases := []struct {
		action string
		name   string
	}{
		{"reload", "nginx;rm -rf /"},
		{"install", "../etc/passwd"},
		{"unknown", "nginx"},
	}
	for _, tc := range cases {
		if _, _, err := RunWebServerActionScript(tc.action, tc.name); err == nil {
			t.Fatalf("expected error for action=%q name=%q", tc.action, tc.name)
		}
	}
}

func TestNginxSiteConfig(t *testing.T) {
	static := nginxSiteConfig("example.com", "static", "/var/www/example.com", "")
	for _, want := range []string{"server {", "listen 80;", "server_name example.com;", "root /var/www/example.com;", "try_files"} {
		if !strings.Contains(static, want) {
			t.Fatalf("static config missing %q:\n%s", want, static)
		}
	}

	proxy := nginxSiteConfig("api.example.com", "proxy", "", "http://127.0.0.1:3000")
	if !strings.Contains(proxy, "proxy_pass http://127.0.0.1:3000;") {
		t.Fatalf("proxy config missing proxy_pass:\n%s", proxy)
	}
	if strings.Contains(proxy, "root ") {
		t.Fatalf("proxy config should not set a root:\n%s", proxy)
	}

	php := nginxSiteConfig("blog.example.com", "php", "/var/www/blog", "")
	if !strings.Contains(php, "fastcgi_pass unix:/run/php/php-fpm.sock;") {
		t.Fatalf("php config missing fastcgi:\n%s", php)
	}
}

func TestNormalizeAddSiteInput(t *testing.T) {
	in, name, err := normalizeAddSiteInput(WebServerAddSiteInput{Domain: "Example.com", Kind: "static"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if name != "Example.com" || in.Folder != "/var/www/Example.com" {
		t.Fatalf("unexpected normalized input: %+v (name %q)", in, name)
	}

	if _, _, err := normalizeAddSiteInput(WebServerAddSiteInput{Domain: "bad domain", Kind: "static"}); err == nil {
		t.Fatal("expected invalid domain error")
	}

	proxy, _, err := normalizeAddSiteInput(WebServerAddSiteInput{Domain: "api.example.com", Kind: "proxy", Target: "127.0.0.1:8080"})
	if err != nil {
		t.Fatalf("unexpected proxy error: %v", err)
	}
	if proxy.Target != "http://127.0.0.1:8080" {
		t.Fatalf("target = %q", proxy.Target)
	}

	if _, _, err := normalizeAddSiteInput(WebServerAddSiteInput{Domain: "example.com", Kind: "static", Folder: "/var/www/../etc"}); err == nil {
		t.Fatal("expected traversal rejection")
	}
}

func TestBuildUpdateWebServerSiteScript(t *testing.T) {
	script, message, err := buildUpdateWebServerSiteScript("example.com", WebServerAddSiteInput{
		Domain: "www.example.com",
		Kind:   "proxy",
		Target: "127.0.0.1:3000",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if message != "Site www.example.com updated" {
		t.Fatalf("message = %q", message)
	}
	for _, want := range []string{
		"BACKUP=/tmp/decora-site-backup-$$",
		"was_enabled=1",
		"server_name www.example.com;",
		"proxy_pass http://127.0.0.1:3000;",
		"nginx -t",
		"cp \"$BACKUP\"",
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("update script missing %q:\n%s", want, script)
		}
	}
	if _, _, err := buildUpdateWebServerSiteScript("../etc", WebServerAddSiteInput{Domain: "example.com", Kind: "static"}); err == nil {
		t.Fatal("expected invalid site name error")
	}
	if _, _, err := buildUpdateWebServerSiteScript("example.com", WebServerAddSiteInput{Domain: "bad domain", Kind: "static"}); err == nil {
		t.Fatal("expected invalid domain error")
	}
}

func TestWebServerStatusScriptReportsPrerequisites(t *testing.T) {
	for _, want := range []string{
		`PREREQ\tsudo`,
		`PREREQ\tpackage_manager`,
		`PREREQ\tservice_manager`,
		`PREREQ\tphp_fpm`,
		`PREREQ\tpython`,
		`PREREQ\tpip`,
		`PYSRV\t`,
		"pkg=\"httpd\"",
		"apt-cache policy",
		`printf 'PKG\t`,
	} {
		if !strings.Contains(webServerStatusScript, want) {
			t.Fatalf("status script missing %q", want)
		}
	}
}

func TestParseWebServerStatusPythonServers(t *testing.T) {
	out := strings.Join([]string{
		"IP\t203.0.113.10",
		"PREREQ\tsudo\tok\tRunning as root",
		"PREREQ\tpython\tok\tPython 3.12.3",
		"PREREQ\tpip\tok\tpip 24.0",
		"SRV\tnginx\tnginx version: nginx/1.24.0\tactive\tenabled",
		"PYSRV\tuvicorn\tRunning uvicorn 0.30.1 with CPython 3.12.3\tactive\tenabled\t8000\t2\tmain:app\t/var/www/app\t1\t/etc/systemd/system/decora-uvicorn.service",
		"PYSRV\tgunicorn\tgunicorn (version 23.0.0)\tinactive\tdisabled\t\t\t\t\t0\t",
	}, "\n")
	status := parseWebServerStatus(out)
	if len(status.Installed) != 3 {
		t.Fatalf("installed = %d (%+v)", len(status.Installed), status.Installed)
	}
	var uvicorn, gunicorn *WebServerInfo
	for i := range status.Installed {
		switch status.Installed[i].Name {
		case "uvicorn":
			uvicorn = &status.Installed[i]
		case "gunicorn":
			gunicorn = &status.Installed[i]
		}
	}
	if uvicorn == nil || uvicorn.Kind != "python" || uvicorn.Label != "Uvicorn" {
		t.Fatalf("uvicorn = %+v", uvicorn)
	}
	if !uvicorn.Configured || uvicorn.Port != 8000 || uvicorn.Workers != 2 || uvicorn.App != "main:app" || uvicorn.WorkDir != "/var/www/app" {
		t.Fatalf("uvicorn config fields = %+v", uvicorn)
	}
	if uvicorn.Version != "v0.30.1" || !uvicorn.BootEnabled {
		t.Fatalf("uvicorn version/boot = %q/%v", uvicorn.Version, uvicorn.BootEnabled)
	}
	if uvicorn.StartCommand != "uvicorn main:app --host 127.0.0.1 --port 8000 --workers 2" {
		t.Fatalf("uvicorn start command = %q", uvicorn.StartCommand)
	}
	if gunicorn == nil || gunicorn.Configured || gunicorn.Port != 0 {
		t.Fatalf("gunicorn = %+v", gunicorn)
	}
	if gunicorn.Version != "v23.0.0" {
		t.Fatalf("gunicorn version = %q", gunicorn.Version)
	}
	if len(status.Available) != 4 {
		// apache2, caddy, openlitespeed, lighttpd are available; nginx/uvicorn/gunicorn installed.
		t.Fatalf("available = %d", len(status.Available))
	}
	for _, prereq := range status.Prerequisites {
		if prereq.Key == "python" && prereq.Label != "Python 3" {
			t.Fatalf("python prereq label = %q", prereq.Label)
		}
		if prereq.Key == "pip" && prereq.Label != "pip" {
			t.Fatalf("pip prereq label = %q", prereq.Label)
		}
	}

	missingPython := parseWebServerStatus(strings.Join([]string{
		"PREREQ\tsudo\tok\tRunning as root",
		"PREREQ\tpython\tmissing\tPython 3 is required to install and configure Uvicorn or Gunicorn.",
		"PREREQ\tpip\tmissing\tpip is required for Python to install Uvicorn and Gunicorn.",
	}, "\n"))
	if len(missingPython.Available) != 7 {
		t.Fatalf("available with no installed = %d", len(missingPython.Available))
	}
	for _, server := range missingPython.Available {
		if server.Name != "uvicorn" && server.Name != "gunicorn" {
			continue
		}
		if server.PackageStatus != "missing" || !strings.Contains(server.PackageDetail, "Python 3") {
			t.Fatalf("python available package status = %+v", server)
		}
	}
}

func TestRunPythonWebServerActionsAndConfigure(t *testing.T) {
	install, message, err := RunWebServerActionScript("install", "uvicorn")
	if err != nil || message != "Uvicorn installed" {
		t.Fatalf("install: %q %v", message, err)
	}
	for _, want := range []string{
		"Root or passwordless sudo is required to manage Python app servers",
		"python3 -m pip install --upgrade 'uvicorn'",
		"--break-system-packages",
		"python3 -c 'import uvicorn'",
		"Uvicorn installed.",
	} {
		if !strings.Contains(install, want) {
			t.Fatalf("python install script missing %q:\n%s", want, install)
		}
	}
	uninstall, _, err := RunWebServerActionScript("uninstall", "gunicorn")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"systemctl stop 'decora-gunicorn'",
		"systemctl disable 'decora-gunicorn'",
		"rm -f '/etc/systemd/system/decora-gunicorn.service' '/etc/decora/gunicorn.env'",
		"pip uninstall -y 'gunicorn'",
		"Gunicorn removed.",
	} {
		if !strings.Contains(uninstall, want) {
			t.Fatalf("python uninstall script missing %q:\n%s", want, uninstall)
		}
	}
	start, _, err := RunWebServerActionScript("start", "uvicorn")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Uvicorn is not configured yet. Configure it first.",
		"systemctl start 'decora-uvicorn'",
		"Started Uvicorn",
	} {
		if !strings.Contains(start, want) {
			t.Fatalf("python start script missing %q:\n%s", want, start)
		}
	}
	if _, _, err := RunWebServerActionScript("bogus", "uvicorn"); err == nil {
		t.Fatal("expected unknown action error")
	}

	configure, message, err := RunWebServerConfigureScript(WebServerConfigureInput{
		Name: "uvicorn", Port: 9001, Workers: 3, App: "app.main:app", WorkDir: "/var/www/demo",
	})
	if err != nil || message != "Uvicorn configured" {
		t.Fatalf("configure: %q %v", message, err)
	}
	for _, want := range []string{
		"PORT=9001",
		"WORKERS=3",
		"APP=app.main:app",
		"WORKDIR=/var/www/demo",
		"ExecStart=/usr/bin/env python3 -m uvicorn app.main:app --host 127.0.0.1 --port 9001 --workers 3",
		"<<DECORA_UNIT",
		"$UNIT_USER",
		"systemctl restart 'decora-uvicorn'",
		"systemctl enable 'decora-uvicorn'",
		"did not stay running",
	} {
		if !strings.Contains(configure, want) {
			t.Fatalf("configure script missing %q:\n%s", want, configure)
		}
	}
	checkRemoteShellSyntax(t, "configure-uvicorn.sh", configure)

	fileApp, _, err := RunWebServerConfigureScript(WebServerConfigureInput{
		Name: "uvicorn", Port: 8000, Workers: 1, App: "/var/www/demo/main.py:api", WorkDir: "",
	})
	if err != nil || !strings.Contains(fileApp, "APP=main:api") || !strings.Contains(fileApp, "WORKDIR=/var/www/demo") {
		t.Fatalf("file app configure = %v\n%s", err, fileApp)
	}
	gunicorn, _, err := RunWebServerConfigureScript(WebServerConfigureInput{
		Name: "gunicorn", Port: 8001, Workers: 2, App: "app.wsgi", WorkDir: "/srv/app",
	})
	if err != nil || !strings.Contains(gunicorn, "ExecStart=/usr/bin/env python3 -m gunicorn --bind 127.0.0.1:8001 --workers 2 app.wsgi:application") {
		t.Fatalf("gunicorn configure = %v\n%s", err, gunicorn)
	}
	checkRemoteShellSyntax(t, "configure-gunicorn.sh", gunicorn)

	for _, bad := range []WebServerConfigureInput{
		{Name: "nginx", Port: 8000, Workers: 1, App: "main:app"},
		{Name: "uvicorn", Port: 0, Workers: 1, App: "main:app"},
		{Name: "uvicorn", Port: 8000, Workers: 99, App: "main:app"},
		{Name: "uvicorn", Port: 8000, Workers: 1, App: "main:app;rm -rf /"},
		{Name: "uvicorn", Port: 8000, Workers: 1, App: "main:app", WorkDir: "/var/../etc"},
	} {
		if _, _, err := RunWebServerConfigureScript(bad); err == nil {
			t.Fatalf("expected error for %+v", bad)
		}
	}
}

func checkRemoteShellSyntax(t *testing.T, name, script string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("bash", "-n", path).CombinedOutput(); err != nil {
		t.Fatalf("bash syntax error for %s: %v\n%s\n%s", name, err, out, script)
	}
}
