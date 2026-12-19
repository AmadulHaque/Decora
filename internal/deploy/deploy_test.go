package deploy

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"decora/internal/settings"
	"decora/internal/store"
)

type memorySecrets struct {
	values map[string]string
	getErr error
}

func (m *memorySecrets) Set(service, user, secret string) error {
	if m.values == nil {
		m.values = map[string]string{}
	}
	m.values[service+":"+user] = secret
	return nil
}

func (m *memorySecrets) Get(service, user string) (string, error) {
	if m.getErr != nil {
		return "", m.getErr
	}
	value, ok := m.values[service+":"+user]
	if !ok {
		return "", os.ErrNotExist
	}
	return value, nil
}

func (m *memorySecrets) Delete(service, user string) error {
	delete(m.values, service+":"+user)
	return nil
}

func makeZip(t *testing.T, files map[string]string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "archive.zip")
	out, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(out)
	for name, content := range files {
		file, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func checkShellSyntax(t *testing.T, name, script string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("bash", "-n", path).CombinedOutput()
	if err != nil {
		t.Fatalf("bash syntax error for %s: %v\n%s\n%s", name, err, out, script)
	}
}

func TestScanZipDetectsAllStacks(t *testing.T) {
	cases := map[string]map[string]string{
		"laravel":   {"app/artisan": "#!/usr/bin/env php\n", "app/composer.json": `{"require":{"laravel/framework":"^11.0"}}`},
		"nextjs":    {"app/package.json": `{"dependencies":{"next":"14.0.0","react":"18"}}`},
		"wordpress": {"site/wp-config.php": "<?php", "site/wp-content/themes/a/style.css": ""},
		"go":        {"svc/go.mod": "module example.com/app\n"},
		"rust":      {"svc/Cargo.toml": "[package]\nname = \"app\"\n"},
		"rails":     {"app/Gemfile": "source 'https://rubygems.org'\ngem 'rails', '~> 7.1'\n"},
		"spring":    {"app/pom.xml": "<project><artifactId>spring-boot-starter-parent</artifactId></project>"},
		"dotnet":    {"app/MyApp.csproj": "<Project Sdk=\"Microsoft.NET.Sdk\"></Project>"},
		"node":      {"app/package.json": `{"dependencies":{"express":"4.18.0"}}`},
		"python":    {"app/requirements.txt": "fastapi\nuvicorn\n"},
		"php":       {"app/index.php": "<?php echo 'hi';"},
		"static":    {"site/index.html": "<html><body>Hi</body></html>"},
		"docker":    {"app/docker-compose.yml": "services: {}\n", "app/Dockerfile": "FROM scratch\n"},
	}
	for expected, files := range cases {
		path := makeZip(t, files)
		scan, err := ScanZip(path)
		if err != nil {
			t.Fatalf("%s: scan: %v", expected, err)
		}
		if scan.Stack != expected {
			t.Fatalf("%s: detected %q (signals %v)", expected, scan.Stack, scan.DetectedSignals)
		}
		if scan.FileCount != len(files) {
			t.Fatalf("%s: file count = %d", expected, scan.FileCount)
		}
		if expected == "laravel" && scan.ArchiveRoot != "app" {
			t.Fatalf("laravel archive root = %q", scan.ArchiveRoot)
		}
	}
	if scan, err := ScanZip(makeZip(t, map[string]string{"app/index.html": "hi"})); err != nil || scan.SuggestedFolder != "app" {
		t.Fatalf("suggested folder = %+v (%v)", scan, err)
	}
}

func TestScanZipRejectsTraversal(t *testing.T) {
	path := makeZip(t, map[string]string{"../evil.txt": "no"})
	if _, err := ScanZip(path); err == nil {
		t.Fatal("expected traversal rejection")
	}
}

func TestBuildZipDeployScriptSyntax(t *testing.T) {
	for _, mode := range []string{"simple", "managed"} {
		input, err := normalizeZipInput(DeployZipInput{
			SourcePath:     "archive.zip",
			TargetPath:     "/var/www",
			RootFolder:     "myapp",
			Stack:          "laravel",
			Mode:           mode,
			BeforeScript:   "echo before",
			AfterScript:    "echo after",
			HealthCheckURL: "https://example.com/health",
			KeepReleases:   5,
		})
		if err != nil {
			t.Fatal(err)
		}
		script := BuildZipDeployScript(input, "deploy123", "20260101-100000-ab12", "/tmp/decora-deploy-deploy123", "/tmp/decora-deploy-deploy123/archive.zip", "app")
		checkShellSyntax(t, "zip-"+mode+".sh", script)
		for _, want := range []string{
			"export APP_ENV=production",
			"deployLock",
			"Before deploy",
			"After deploy",
			"extract_archive",
			"health_check",
		} {
			if want == "deployLock" {
				if !strings.Contains(script, "flock") && !strings.Contains(script, "LOCK_DIR") {
					t.Fatalf("%s script missing deploy lock", mode)
				}
				continue
			}
			if !strings.Contains(script, want) {
				t.Fatalf("%s script missing %q", mode, want)
			}
		}
		if mode == "managed" {
			for _, want := range []string{"$SHARED/storage", "replace_symlink", "KEEP_RELEASES=5", "RELEASE_ID='20260101-100000-ab12'"} {
				if !strings.Contains(script, want) {
					t.Fatalf("managed script missing %q", want)
				}
			}
		}
	}
}

func TestGenerateTemplatesForAllStacks(t *testing.T) {
	markers := map[string]string{
		"laravel":   "composer install",
		"nextjs":    "npm run build",
		"wordpress": "wp core update-db",
		"go":        "go build",
		"rust":      "cargo build --release",
		"rails":     "bundle install",
		"spring":    "package",
		"dotnet":    "dotnet publish",
		"node":      "npm run build",
		"python":    "pip install",
		"php":       "composer install",
		"static":    "Static files",
		"docker":    "docker compose build",
	}
	for _, spec := range Stacks {
		for _, mode := range []string{"simple", "managed"} {
			result, err := GenerateTemplate(DeployTemplateInput{
				Stack:          spec.ID,
				Mode:           mode,
				Repository:     "owner/repo",
				Branch:         "main",
				TargetPath:     "/var/www",
				RootFolder:     "myapp",
				BeforeScript:   "echo before",
				AfterScript:    "echo after",
				HealthCheckURL: "https://example.com/health",
				KeepReleases:   3,
			})
			if err != nil {
				t.Fatalf("%s/%s: %v", spec.ID, mode, err)
			}
			if result.WorkflowPath != ".github/workflows/decora-deploy.yml" || result.ScriptPath != "deploy.sh" {
				t.Fatalf("unexpected template paths: %+v", result)
			}
			checkShellSyntax(t, spec.ID+"-"+mode+".sh", result.Script)
			for _, want := range []string{"Deploy " + spec.Label, "on:", "push:", "branches:", "main", "appleboy/ssh-action", "bash deploy.sh", "DEPLOY_HOST", "DEPLOY_USER", "DEPLOY_SSH_KEY"} {
				if !strings.Contains(result.Workflow, want) {
					t.Fatalf("%s/%s workflow missing %q:\n%s", spec.ID, mode, want, result.Workflow)
				}
			}
			for _, want := range []string{"export APP_ENV=production", "HEALTH_CHECK_URL=", "Before deploy", "After deploy", "health_check", markers[spec.ID]} {
				if !strings.Contains(result.Script, want) {
					t.Fatalf("%s/%s script missing %q", spec.ID, mode, want)
				}
			}
			if mode == "managed" {
				for _, want := range []string{"$SHARED/storage", "replace_symlink", "releases/$RELEASE_ID"} {
					if !strings.Contains(result.Script, want) {
						t.Fatalf("%s/%s managed script missing %q", spec.ID, mode, want)
					}
				}
			}
			if spec.ID == "laravel" && !strings.Contains(result.Script, "php artisan migrate --force") {
				t.Fatalf("laravel script missing artisan migrate")
			}
		}
	}
}

func TestRollbackScriptSyntax(t *testing.T) {
	script := BuildRollbackScript("/var/www", "myapp", "20260101-100000-ab12", "https://example.com/health")
	checkShellSyntax(t, "rollback.sh", script)
	for _, want := range []string{"BASE='/var/www/myapp'", "RELEASE_ID='20260101-100000-ab12'", "replace_symlink", "health_check", "Rolled back to 20260101-100000-ab12."} {
		if !strings.Contains(script, want) {
			t.Fatalf("rollback script missing %q:\n%s", want, script)
		}
	}
}

func TestGitHubConnectionAndDeployKeyAPI(t *testing.T) {
	ctx := context.Background()
	var posted struct {
		Title    string `json:"title"`
		Key      string `json:"key"`
		ReadOnly bool   `json:"read_only"`
	}
	var generatedPublicKey string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/user" {
			if r.Header.Get("Authorization") != "Bearer test-token" {
				http.Error(w, `{"message":"Bad credentials"}`, http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"login": "octocat"})
			return
		}
		if r.URL.Path == "/repos/owner/repo/keys" {
			if r.Method == http.MethodPost {
				body, _ := io.ReadAll(r.Body)
				_ = json.Unmarshal(body, &posted)
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte(`{"id":1}`))
				return
			}
			keys := []map[string]string{}
			if generatedPublicKey != "" {
				keys = append(keys, map[string]string{"key": generatedPublicKey, "title": "Decora deploy key"})
			}
			_ = json.NewEncoder(w).Encode(keys)
			return
		}
		if r.URL.Path == "/repos/owner/repo" {
			_ = json.NewEncoder(w).Encode(map[string]any{"full_name": "owner/repo"})
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	storePath := filepath.Join(t.TempDir(), "deploy.db")
	st, err := store.Open(storePath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	secrets := &memorySecrets{values: map[string]string{}}
	svc := New(st.DB, nil, settings.New(st.DB), secrets)
	svc.SetGitHubBaseURL(server.URL)

	status, err := svc.ConnectGitHub(ctx, "test-token")
	if err != nil || !status.Connected || status.Login != "octocat" {
		t.Fatalf("connect = %+v (%v)", status, err)
	}
	key, err := svc.GenerateDeployKey("owner/repo", "Owner repo deploy key")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(key.PublicKey, "ssh-ed25519 ") || !strings.Contains(key.PrivateKey, "BEGIN OPENSSH PRIVATE KEY") {
		t.Fatalf("unexpected key pair: %+v", key)
	}
	if !strings.HasPrefix(key.Fingerprint, "SHA256:") {
		t.Fatalf("fingerprint = %q", key.Fingerprint)
	}
	generatedPublicKey = key.PublicKey
	if err := svc.AddGitHubDeployKey(ctx, "owner/repo", key.PublicKey, key.Title); err != nil {
		t.Fatalf("add key: %v", err)
	}
	if !posted.ReadOnly || posted.Key != key.PublicKey || posted.Title != key.Title {
		t.Fatalf("posted key = %+v", posted)
	}
	check, err := svc.TestGitHubConnection(ctx, "owner/repo", key.PublicKey)
	if err != nil || !check.OK || !check.Connected || !strings.Contains(check.Message, "deploy key is present") {
		t.Fatalf("test connection = %+v (%v)", check, err)
	}
	missing, err := svc.TestGitHubConnection(ctx, "owner/repo", "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOther")
	if err != nil || missing.OK || !strings.Contains(missing.Message, "not found") {
		t.Fatalf("missing key check = %+v (%v)", missing, err)
	}
	if err := svc.DisconnectGitHub(ctx); err != nil {
		t.Fatal(err)
	}
	status, err = svc.GitHubStatus(ctx)
	if err != nil || status.Connected {
		t.Fatalf("status after disconnect = %+v (%v)", status, err)
	}
}

func TestManagedZipDeployEndToEndLocal(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash is not available")
	}
	root := t.TempDir()
	target := filepath.Join(root, "www")
	work := filepath.Join(root, "work")
	if err := os.MkdirAll(work, 0o755); err != nil {
		t.Fatal(err)
	}
	archivePath := filepath.Join(work, "archive.zip")
	beforePath := filepath.Join(work, "before.sh")
	afterPath := filepath.Join(work, "after.sh")
	mainPath := filepath.Join(work, "main.sh")
	writeFile := func(path, content string) {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(beforePath, "echo before > before-marker.txt\n")
	writeFile(afterPath, "echo \"$APP_ENV\" > after-env.txt\nmkdir -p storage/sub\necho persist > storage/sub/keep.txt\n")
	copyArchive := func(content string) {
		source := makeZip(t, map[string]string{
			"laravel-shop/index.html":       content,
			"laravel-shop/storage/init.txt": "init",
		})
		data, err := os.ReadFile(source)
		if err != nil {
			t.Fatal(err)
		}
		writeFile(archivePath, string(data))
	}
	base := filepath.Join(target, "myapp")
	runDeploy := func(releaseID, content string) {
		copyArchive(content)
		input, err := normalizeZipInput(DeployZipInput{
			SourcePath:   archivePath,
			TargetPath:   target,
			RootFolder:   "myapp",
			Stack:        "laravel",
			Mode:         "managed",
			BeforeScript: "echo before > before-marker.txt\n",
			AfterScript:  "echo \"$APP_ENV\" > after-env.txt\nmkdir -p storage/sub\necho persist > storage/sub/keep.txt\n",
			KeepReleases: 2,
		})
		if err != nil {
			t.Fatal(err)
		}
		script := BuildZipDeployScript(input, "deploy-"+releaseID, releaseID, work, archivePath, "laravel-shop")
		writeFile(mainPath, script)
		cmd := exec.Command("bash", mainPath)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("release %s failed: %v\n%s", releaseID, err, out)
		}
	}
	runDeploy("20260101-000001-aa", "v1")
	runDeploy("20260101-000002-bb", "v2")
	runDeploy("20260101-000003-cc", "v3")

	targetRelease, err := os.Readlink(filepath.Join(base, "current"))
	if err != nil {
		t.Fatal(err)
	}
	if targetRelease != "releases/20260101-000003-cc" {
		t.Fatalf("current symlink = %q", targetRelease)
	}
	if data, err := os.ReadFile(filepath.Join(base, "current", "index.html")); err != nil || string(data) != "v3" {
		t.Fatalf("current index = %q (%v)", data, err)
	}
	if data, err := os.ReadFile(filepath.Join(base, "current", "after-env.txt")); err != nil || string(data) != "production\n" {
		t.Fatalf("after env = %q (%v)", data, err)
	}
	storageInfo, err := os.Lstat(filepath.Join(base, "releases", "20260101-000003-cc", "storage"))
	if err != nil || storageInfo.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("release storage is not a symlink: %+v (%v)", storageInfo, err)
	}
	if data, err := os.ReadFile(filepath.Join(base, "shared", "storage", "sub", "keep.txt")); err != nil || string(data) != "persist\n" {
		t.Fatalf("shared storage = %q (%v)", data, err)
	}
	entries, err := os.ReadDir(filepath.Join(base, "releases"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("releases kept = %d, want 2", len(entries))
	}
	rollback := BuildRollbackScript(target, "myapp", "20260101-000002-bb", "")
	rollbackPath := filepath.Join(work, "rollback.sh")
	writeFile(rollbackPath, rollback)
	if out, err := exec.Command("bash", rollbackPath).CombinedOutput(); err != nil {
		t.Fatalf("rollback failed: %v\n%s", err, out)
	}
	targetRelease, err = os.Readlink(filepath.Join(base, "current"))
	if err != nil || targetRelease != "releases/20260101-000002-bb" {
		t.Fatalf("current after rollback = %q (%v)", targetRelease, err)
	}
	if data, err := os.ReadFile(filepath.Join(base, "current", "index.html")); err != nil || string(data) != "v2" {
		t.Fatalf("rolled back index = %q (%v)", data, err)
	}
}

func TestManagedDeployHealthCheckFailureRollsBack(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil || func() bool { _, e := exec.LookPath("curl"); return e != nil }() {
		t.Skip("bash and curl are required")
	}
	health := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/fail" {
			http.Error(w, "unhealthy", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer health.Close()

	root := t.TempDir()
	target := filepath.Join(root, "www")
	work := filepath.Join(root, "work")
	if err := os.MkdirAll(work, 0o755); err != nil {
		t.Fatal(err)
	}
	archivePath := filepath.Join(work, "archive.zip")
	mainPath := filepath.Join(work, "main.sh")
	writeArchive := func(content string) {
		source := makeZip(t, map[string]string{
			"laravel-shop/index.html":       content,
			"laravel-shop/storage/init.txt": "init",
		})
		data, err := os.ReadFile(source)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(archivePath, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	run := func(releaseID, healthPath string) (string, error) {
		writeArchive(releaseID)
		input, err := normalizeZipInput(DeployZipInput{
			SourcePath:     archivePath,
			TargetPath:     target,
			RootFolder:     "myapp",
			Stack:          "laravel",
			Mode:           "managed",
			HealthCheckURL: health.URL + healthPath,
			KeepReleases:   3,
		})
		if err != nil {
			t.Fatal(err)
		}
		script := BuildZipDeployScript(input, "deploy-"+releaseID, releaseID, work, archivePath, "laravel-shop")
		if err := os.WriteFile(mainPath, []byte(script), 0o600); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command("bash", mainPath).CombinedOutput()
		return string(out), err
	}
	if out, err := run("20260101-000001-aa", "/ok"); err != nil {
		t.Fatalf("first deploy failed: %v\n%s", err, out)
	}
	out, err := run("20260101-000002-bb", "/fail")
	if err == nil {
		t.Fatalf("expected failed health check to abort deploy:\n%s", out)
	}
	if !strings.Contains(out, "Health check failed") || !strings.Contains(out, "current version was not changed") {
		t.Fatalf("unexpected health failure output:\n%s", out)
	}
	base := filepath.Join(target, "myapp")
	current, err := os.Readlink(filepath.Join(base, "current"))
	if err != nil || current != "releases/20260101-000001-aa" {
		t.Fatalf("current after failed health check = %q (%v)", current, err)
	}
	data, err := os.ReadFile(filepath.Join(base, "current", "index.html"))
	if err != nil || string(data) != "20260101-000001-aa" {
		t.Fatalf("current content after rollback = %q (%v)", data, err)
	}
	if _, err := os.Stat(filepath.Join(base, "releases", "20260101-000002-bb")); !os.IsNotExist(err) {
		t.Fatalf("failed release folder should be removed, stat error = %v", err)
	}
}

func TestDeployGitHubTokenMigratesFromLegacyKeychain(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "deploy.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	secrets := &memorySecrets{values: map[string]string{
		"daystack.deploy:github.token": "legacy-token",
	}}
	svc := New(st.DB, nil, settings.New(st.DB), secrets)
	if err := svc.MigrateSecrets(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if secrets.values["decora.deploy:github.token"] != "legacy-token" {
		t.Fatalf("new token = %q", secrets.values["decora.deploy:github.token"])
	}
	if secrets.values["daystack.deploy:github.token"] != "legacy-token" {
		t.Fatal("legacy token entry was removed or changed")
	}
	status, err := svc.GitHubStatus(ctx)
	if err != nil || !status.Connected {
		t.Fatalf("status = %+v (%v)", status, err)
	}
	if err := svc.DisconnectGitHub(ctx); err != nil {
		t.Fatal(err)
	}
	if _, ok := secrets.values["decora.deploy:github.token"]; ok {
		t.Fatal("new token was not deleted on disconnect")
	}
	if _, ok := secrets.values["daystack.deploy:github.token"]; !ok {
		t.Fatal("legacy token entry was deleted")
	}
	status, err = svc.GitHubStatus(ctx)
	if err != nil || status.Connected {
		t.Fatalf("legacy token was resurrected: %+v (%v)", status, err)
	}
}

func TestDeployKeychainDeniedFailsClosed(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "deploy.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	secrets := &memorySecrets{
		values: map[string]string{"daystack.deploy:github.token": "legacy-token"},
		getErr: errors.New("keychain access denied"),
	}
	svc := New(st.DB, nil, settings.New(st.DB), secrets)
	_, err = svc.GitHubStatus(context.Background())
	if err == nil || !strings.Contains(err.Error(), "denied") {
		t.Fatalf("expected fail-closed keychain error, got %v", err)
	}
}

func newDeployTestService(t *testing.T) (*Service, *store.Store, context.Context) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "deploy-smooth.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	ctx := context.Background()
	if _, err := st.DB.Exec(`INSERT INTO servers
		(id, name, host, port, username, auth_type, sort_order, created_at, updated_at)
		VALUES ('srv-1', 'Prod', '203.0.113.10', 22, 'root', 'password', 0,
		 '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	return New(st.DB, nil, settings.New(st.DB), &memorySecrets{values: map[string]string{}}), st, ctx
}

func TestDeployProjectSaveGetListHistoryAndDelete(t *testing.T) {
	svc, _, ctx := newDeployTestService(t)
	project, err := svc.SaveDeployProject(ctx, DeployProject{
		ServerID: "srv-1", Name: "My Laravel", Source: "github", Stack: "laravel",
		Repository: "https://github.com/owner/repo.git", Branch: "main", Mode: "managed",
		TargetPath: "/var/www", RootFolder: "my-laravel", KeepReleases: 5,
		Services: []DeployServiceConfig{{ID: "database", Engine: "mysql", Mode: "existing", Name: "my_laravel"}},
	})
	if err != nil {
		t.Fatalf("save project: %v", err)
	}
	if project.ID == "" || project.Repository != "owner/repo" || project.Template != "manual" || project.TimeoutSecs != 300 {
		t.Fatalf("unexpected normalized project: %+v", project)
	}
	if len(project.Services) != 1 || project.Services[0].Name != "my_laravel" {
		t.Fatalf("services = %+v", project.Services)
	}
	loaded, err := svc.GetDeployProject(ctx, project.ID)
	if err != nil || loaded.Name != "My Laravel" {
		t.Fatalf("get project = %+v (%v)", loaded, err)
	}
	project.Name = "Renamed"
	updated, err := svc.SaveDeployProject(ctx, project)
	if err != nil || updated.Name != "Renamed" {
		t.Fatalf("update project = %+v (%v)", updated, err)
	}
	projects, err := svc.ListDeployProjects(ctx, "srv-1")
	if err != nil || len(projects) != 1 {
		t.Fatalf("projects = %+v (%v)", projects, err)
	}
	now := "2026-12-17T00:00:00Z"
	d := &Deployment{
		ID: "dep-1", ServerID: "srv-1", ProjectID: project.ID, Source: "github",
		SourceDetail: "owner/repo@main", Trigger: "manual", Stack: "laravel", Mode: "managed",
		TargetPath: "/var/www", RootFolder: "my-laravel", Repository: "owner/repo", Branch: "main",
		Status: "success", Message: "Deployed", Release: "20261217-000000-ab",
		Steps:     []DeployStep{{ID: "code", Name: "Getting the code", Status: "done"}},
		CreatedAt: now, UpdatedAt: now, SiteURL: "http://203.0.113.10",
	}
	if err := svc.insertSmoothDeployment(ctx, d); err != nil {
		t.Fatal(err)
	}
	history, err := svc.DeployHistory(ctx, project.ID, 10, 0)
	if err != nil || len(history) != 1 || len(history[0].Steps) != 1 || history[0].SourceDetail != "owner/repo@main" {
		t.Fatalf("history = %+v (%v)", history, err)
	}
	projects, err = svc.ListDeployProjects(ctx, "srv-1")
	if err != nil || projects[0].LastDeployment == nil || projects[0].LastDeployment.ID != "dep-1" {
		t.Fatalf("projects with last deployment = %+v (%v)", projects, err)
	}
	home, err := svc.DeployHome(ctx, "srv-1")
	if err != nil || len(home.Projects) != 1 || len(home.Services) == 0 || len(home.Stacks) == 0 {
		t.Fatalf("home = %+v (%v)", home, err)
	}
	if err := svc.DeleteDeployProject(ctx, project.ID, false); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GetDeployProject(ctx, project.ID); err == nil {
		t.Fatal("project still exists after delete")
	}
}

func TestDeployProjectValidationRequiresServiceConfirm(t *testing.T) {
	project, err := normalizeProject(DeployProject{
		ServerID: "srv-1", Name: "Shop", Source: "github", Stack: "laravel",
		Repository: "owner/repo", Services: []DeployServiceConfig{{
			ID: "database", Engine: "mysql", Mode: "create", Name: "shop",
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := validateProjectForStart(project); err == nil || !strings.Contains(err.Error(), "confirm") {
		t.Fatalf("expected confirmation error, got %v", err)
	}
	project.Services[0].Confirmed = true
	if err := validateProjectForStart(project); err != nil {
		t.Fatalf("confirmed create should validate: %v", err)
	}
	if _, err := normalizeProject(DeployProject{ServerID: "srv-1", Source: "github", Stack: "laravel"}); err == nil {
		t.Fatal("expected missing repository error")
	}
}

func TestDeployStepPlanOrderingAndOmissions(t *testing.T) {
	simple := DeployProject{Mode: "simple", Stack: "go", Source: "zip"}
	steps := buildDeploySteps(simple)
	names := make([]string, 0, len(steps))
	for _, step := range steps {
		names = append(names, step.ID)
	}
	wantSimple := []string{"code", "prepare", "build"}
	if strings.Join(names, ",") != strings.Join(wantSimple, ",") {
		t.Fatalf("simple steps = %v, want %v", names, wantSimple)
	}

	full := DeployProject{
		Mode: "managed", Stack: "laravel", Source: "github",
		BeforeScript: "echo before", AfterScript: "echo after",
		HealthCheckURL: "https://example.com/health",
		Services:       []DeployServiceConfig{{ID: "database", Mode: "create", Confirmed: true}},
	}
	steps = buildDeploySteps(full)
	ids := []string{}
	for _, step := range steps {
		ids = append(ids, step.ID)
	}
	wantFull := []string{"services", "code", "prepare", "before", "build", "after", "health", "switch"}
	if strings.Join(ids, ",") != strings.Join(wantFull, ",") {
		t.Fatalf("full steps = %v, want %v", ids, wantFull)
	}
	healthIndex := strings.Index(strings.Join(ids, ","), "health")
	switchIndex := strings.Index(strings.Join(ids, ","), "switch")
	if !(healthIndex >= 0 && switchIndex > healthIndex) {
		t.Fatal("health check must run before the live switch")
	}
}

func TestManagedHealthCheckGateRunsBeforeSymlinkSwitch(t *testing.T) {
	input, err := normalizeZipInput(DeployZipInput{
		SourcePath: "archive.zip", TargetPath: "/var/www", RootFolder: "myapp",
		Stack: "laravel", Mode: "managed", HealthCheckURL: "https://example.com/health",
		KeepReleases: 5,
	})
	if err != nil {
		t.Fatal(err)
	}
	script := BuildZipDeployScript(input, "deploy123", "20260101-000000-ab", "/tmp/decora-deploy-deploy123", "/tmp/decora-deploy-deploy123/archive.zip", "app")
	healthGate := strings.Index(script, "Health check failed before switching")
	switchStep := strings.Index(script, `ln -s "releases/$RELEASE_ID" "$CURRENT.next"`)
	if healthGate < 0 || switchStep < 0 || healthGate > switchStep {
		t.Fatalf("health gate (%d) must run before symlink switch (%d)", healthGate, switchStep)
	}
}

func TestTemplateTriggerVariants(t *testing.T) {
	for _, tc := range []struct {
		trigger string
		want    string
	}{
		{"push", "branches:"},
		{"tag", "tags:"},
		{"manual", "workflow_dispatch:"},
	} {
		result, err := GenerateTemplate(DeployTemplateInput{
			Stack: "laravel", Mode: "managed", Repository: "owner/repo", Branch: "main",
			Trigger: tc.trigger, TargetPath: "/var/www", RootFolder: "shop",
		})
		if err != nil {
			t.Fatalf("%s: %v", tc.trigger, err)
		}
		if !strings.Contains(result.Workflow, tc.want) {
			t.Fatalf("%s workflow missing %q:\n%s", tc.trigger, tc.want, result.Workflow)
		}
	}
	if _, err := GenerateTemplate(DeployTemplateInput{
		Stack: "laravel", Mode: "managed", Trigger: "bogus",
		TargetPath: "/var/www", RootFolder: "shop",
	}); err == nil {
		t.Fatal("expected invalid trigger error")
	}
}

func TestRecoverInterruptedDeployments(t *testing.T) {
	svc, _, ctx := newDeployTestService(t)
	now := "2026-12-17T00:00:00Z"
	d := &Deployment{
		ID: "dep-running", ServerID: "srv-1", Source: "zip", Stack: "go", Mode: "managed",
		TargetPath: "/var/www", RootFolder: "app", Status: "running",
		Steps:     []DeployStep{{ID: "code", Name: "Getting the code", Status: "running"}},
		CreatedAt: now, UpdatedAt: now,
	}
	if err := svc.insertSmoothDeployment(ctx, d); err != nil {
		t.Fatal(err)
	}
	if err := svc.RecoverInterrupted(ctx); err != nil {
		t.Fatal(err)
	}
	recovered, err := svc.getDeployment(ctx, "dep-running")
	if err != nil || recovered == nil {
		t.Fatalf("recovered deployment = %+v (%v)", recovered, err)
	}
	if recovered.Status != "interrupted" || !strings.Contains(recovered.Message, "interrupted") {
		t.Fatalf("recovered = %+v", recovered)
	}
}

func TestServiceCatalogAndScriptSuggestions(t *testing.T) {
	ids := map[string]bool{}
	for _, spec := range ServiceCatalog {
		ids[spec.ID] = true
	}
	for _, want := range []string{"database", "redis", "storage", "nginx", "queue", "scheduler"} {
		if !ids[want] {
			t.Fatalf("service catalog missing %s", want)
		}
	}
	svc, _, _ := newDeployTestService(t)
	suggestion, err := svc.DeployScriptSuggestion("laravel")
	if err != nil || !strings.Contains(suggestion.Before, "composer install") || !strings.Contains(suggestion.After, "config:cache") {
		t.Fatalf("laravel suggestion = %+v (%v)", suggestion, err)
	}
	if scrubbed := scrubSecrets("token=secret-value", []string{"secret-value"}); strings.Contains(scrubbed, "secret-value") {
		t.Fatalf("secret leaked in scrub: %q", scrubbed)
	}
}

func TestDeployLockAttachesToRunningJob(t *testing.T) {
	svc, _, ctx := newDeployTestService(t)
	svc.jobMu.Lock()
	svc.jobs["job-running"] = &DeployJob{
		ID: "job-running", ProjectID: "proj-1", ProjectName: "Shop", ServerID: "srv-1",
		Stack: "laravel", Status: "running", Message: "Building…", Steps: []DeployStep{},
	}
	svc.active["proj-1"] = "job-running"
	svc.jobMu.Unlock()
	job, err := svc.startDeployForProject(ctx, DeployProject{ID: "proj-1", ServerID: "srv-1", Name: "Shop"})
	if err != nil {
		t.Fatalf("attach to running job: %v", err)
	}
	if !job.AlreadyRunning || job.ID != "job-running" || !strings.Contains(job.Message, "already running") {
		t.Fatalf("lock attach job = %+v", job)
	}
}

func TestDeployLockIsPerUserAndPrepareCreatesFoldersWithOwnership(t *testing.T) {
	lock := deployLockPreamble(lockPathFor("/var/www", "demo"))
	for _, want := range []string{"LOCK_ROOT=\"${XDG_RUNTIME_DIR:-$HOME/.cache}/decora-deploy\"", "decora-deploy-$(id -u)", "LOCK_NAME='decora-deploy-", "Another deploy is already running", "remove $LOCK_PATH"} {
		if !strings.Contains(lock, want) {
			t.Errorf("lock preamble missing %q:\n%s", want, lock)
		}
	}
	if strings.Contains(lock, "LOCK_PATH='/tmp/decora-deploy-") {
		t.Fatalf("lock must not use shared sticky /tmp path:\n%s", lock)
	}
	perm := deployPermissionsPreamble()
	for _, want := range []string{"DEPLOY_USER=$(id -un)", "WEB_USER=\"www-data\"", "ensure_deploy_dir", "$SUDO mkdir -p", "apply_app_ownership", "chown -R \"$DEPLOY_USER\":\"$WEB_USER\"", "ug+rwX,o+rX"} {
		if !strings.Contains(perm, want) {
			t.Errorf("permission preamble missing %q:\n%s", want, perm)
		}
	}
	// Smooth deploy prepare script embeds the permission helpers (source-level sanity).
	raw, err := os.ReadFile("steps.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"deployPermissionsPreamble()", "ensure_deploy_dir", "apply_app_ownership"} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("steps.go prepare script missing %q", want)
		}
	}
}

func TestPreflightMissingPermissionsAndFixScript(t *testing.T) {
	out := strings.Join([]string{
		"USER\tdeploy",
		"SUDO\t0\tnone",
		"BASE_DIR\tmissing-no-access\t/var/www/demo",
		"NGINX\tactive\tnginx running",
		"NGINX_CONFIG\tdenied\tnginx config directory is not writable by deploy",
		"NGINX_RELOAD\tdenied\tnginx reload requires root or sudoers permission",
		"OWNERSHIP\twarning\townership cannot be changed without root/sudo",
	}, "\n")
	pre := parsePreflight(out, "", "/var/www", "demo")
	if pre.User != "deploy" || pre.CanApply {
		t.Fatalf("preflight user/apply = %q/%v", pre.User, pre.CanApply)
	}
	if len(pre.Missing) < 3 {
		t.Fatalf("missing list = %+v", pre.Missing)
	}
	for _, want := range []string{"Cannot create or write /var/www/demo as deploy", "Cannot write nginx site configuration", "Cannot reload nginx", "No root or passwordless sudo"} {
		found := false
		for _, m := range pre.Missing {
			if strings.Contains(m, want) {
				found = true
			}
		}
		if !found {
			t.Errorf("missing permissions list missing %q: %+v", want, pre.Missing)
		}
	}
	for _, want := range []string{"mkdir -p '/var/www/demo/releases' '/var/www/demo/shared/storage'", "chown -R 'deploy:www-data' '/var/www/demo'", "/etc/sudoers.d/decora-deploy-deploy", "systemctl reload nginx"} {
		if !strings.Contains(pre.FixScript, want) {
			t.Errorf("fix script missing %q:\n%s", want, pre.FixScript)
		}
	}
	okOut := "USER\tdeploy\nSUDO\t1\tpasswordless sudo\nBASE_DIR\tsudo-creatable\t/var/www/demo\nNGINX\tactive\tnginx running\nNGINX_CONFIG\tok\twritable\nNGINX_RELOAD\tok\tok\nOWNERSHIP\tok\tsudo\n"
	ok := parsePreflight(okOut, "", "/var/www", "demo")
	if !ok.CanApply || len(ok.Missing) != 0 || !strings.Contains(ok.Summary, "All deploy permissions look good") {
		t.Fatalf("clean preflight = %+v", ok)
	}
}

func TestApplyPreflightScriptRequiresRootOrSudo(t *testing.T) {
	script := BuildApplyPreflightScript("deploy", "/var/www", "demo")
	for _, want := range []string{`if [ "$(id -u)" = "0" ]`, "sudo -n true", "sudo -n bash -c", "no root or passwordless sudo", "Copy the fix commands"} {
		if !strings.Contains(script, want) {
			t.Errorf("apply script missing %q:\n%s", want, script)
		}
	}
}

func TestDockerStackAndHelpers(t *testing.T) {
	project, err := normalizeProject(DeployProject{
		ServerID: "srv-1", Name: "Resova", Source: "github", Stack: "docker",
		Repository: "AmadulHaque/resova", Branch: "main", Mode: "managed",
		TargetPath: "/var/www", RootFolder: "decora-verify-resova",
	})
	if err != nil {
		t.Fatalf("normalize docker project: %v", err)
	}
	if project.Stack != "docker" || dockerProjectName(project.RootFolder) != "decora-decora-verify-resova" {
		t.Fatalf("docker project = %+v name=%q", project, dockerProjectName(project.RootFolder))
	}
	steps := buildDeploySteps(DeployProject{
		Mode: "managed", Stack: "docker", Source: "github",
		HealthCheckURL: "https://example.com/health",
	})
	ids := make([]string, 0, len(steps))
	for _, step := range steps {
		ids = append(ids, step.ID)
	}
	want := "code,prepare,build,docker,health,switch"
	if strings.Join(ids, ",") != want {
		t.Fatalf("docker steps = %v, want %s", ids, want)
	}
	prelude := dockerEnvPrelude("/var/www/demo", "/var/www/demo/current") + "\n:\n"
	checkShellSyntax(t, "docker-prelude.sh", prelude)
	checkShellSyntax(t, "docker-runtime.sh", dockerRuntimeChecksScript()+"\n:\n")
	for _, wantText := range []string{`ENV_FILE="$SHARED/.env"`, "APP_KEY", "DECORA_DOCKER_ENV_PY", "port_for_project", "docker_wait_ready", "HOST_PORT"} {
		if !strings.Contains(prelude, wantText) {
			t.Errorf("docker prelude missing %q", wantText)
		}
	}
	fix := DockerFixCommands("deploy")
	for _, wantText := range []string{"systemctl enable --now docker", "usermod -aG docker", "deploy"} {
		if !strings.Contains(fix, wantText) {
			t.Errorf("docker fix commands missing %q: %s", wantText, fix)
		}
	}
}
