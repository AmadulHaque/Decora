package deploy

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/zalando/go-keyring"
	"golang.org/x/crypto/ssh"

	"decora/internal/keymigrate"
)

const (
	deployKeyringService       = "decora.deploy"
	legacyDeployKeyringService = "daystack.deploy"
	githubTokenAccount         = "github.token"
	githubLoginSetting         = "github_login"
)

type SecretStore interface {
	Set(service, user, secret string) error
	Get(service, user string) (string, error)
	Delete(service, user string) error
}

type keyringStore struct{}

func (keyringStore) Set(service, user, secret string) error {
	return keyring.Set(service, user, secret)
}

func (keyringStore) Get(service, user string) (string, error) {
	return keyring.Get(service, user)
}

func (keyringStore) Delete(service, user string) error {
	return keyring.Delete(service, user)
}

func (s *Service) githubBase() string {
	if strings.TrimSpace(s.githubBaseURL) != "" {
		return strings.TrimRight(s.githubBaseURL, "/")
	}
	return "https://api.github.com"
}

func (s *Service) client() *http.Client {
	if s.httpClient != nil {
		return s.httpClient
	}
	return &http.Client{Timeout: 20 * time.Second}
}

func (s *Service) getSecret(account string) (string, error) {
	if s.secrets == nil {
		return "", errors.New("secure storage is unavailable")
	}
	if keymigrate.IsMigrated(s.db, deployKeyringService) {
		return s.secrets.Get(deployKeyringService, account)
	}
	value, found, err := keymigrate.Ensure(s.secrets, legacyDeployKeyringService, deployKeyringService, account)
	if err != nil {
		return "", err
	}
	if !found {
		return "", keyring.ErrNotFound
	}
	return value, nil
}

func (s *Service) storedGitHubToken() (string, error) {
	token, err := s.getSecret(githubTokenAccount)
	if err != nil {
		if keymigrate.IsNotFound(err) {
			return "", nil
		}
		return "", fmt.Errorf("could not read the GitHub token from the OS keychain: %w", err)
	}
	return strings.TrimSpace(token), nil
}

// MigrateSecrets copies the GitHub token from the legacy Daystack keychain
// service to Decora, verifies read-back, and never deletes the old entry.
func (s *Service) MigrateSecrets(ctx context.Context) error {
	if keymigrate.IsMigrated(s.db, deployKeyringService) {
		return nil
	}
	if _, _, err := keymigrate.Ensure(s.secrets, legacyDeployKeyringService, deployKeyringService, githubTokenAccount); err != nil {
		return fmt.Errorf("could not migrate the GitHub token to the OS keychain: %w", err)
	}
	return keymigrate.MarkMigrated(s.db, deployKeyringService)
}

func (s *Service) GitHubStatus(ctx context.Context) (GitHubStatus, error) {
	token, err := s.storedGitHubToken()
	if err != nil {
		return GitHubStatus{}, err
	}
	if token == "" {
		return GitHubStatus{Connected: false}, nil
	}
	login := ""
	if s.settings != nil {
		if value, ok, err := s.settings.Get(ctx, githubLoginSetting); err == nil && ok {
			login = value
		}
	}
	return GitHubStatus{Connected: true, Login: login}, nil
}

func (s *Service) githubRequest(ctx context.Context, method, path, token string, payload any) (int, []byte, error) {
	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return 0, nil, err
		}
		body = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, method, s.githubBase()+path, body)
	if err != nil {
		return 0, nil, err
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	request.Header.Set("User-Agent", "Decora")
	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	request.Header.Set("Cache-Control", "no-cache")
	response, err := s.client().Do(request)
	if err != nil {
		return 0, nil, err
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 2*1024*1024))
	return response.StatusCode, data, err
}

func githubErrorMessage(status int, data []byte) string {
	var payload struct {
		Message string `json:"message"`
	}
	_ = json.Unmarshal(data, &payload)
	if payload.Message != "" {
		return payload.Message
	}
	if status == http.StatusUnauthorized {
		return "GitHub token is invalid or expired."
	}
	if status == http.StatusForbidden {
		return "GitHub token does not have enough permission."
	}
	if status == http.StatusNotFound {
		return "GitHub repository was not found or the token cannot access it."
	}
	return fmt.Sprintf("GitHub request failed (%d)", status)
}

func (s *Service) ConnectGitHub(ctx context.Context, token string) (GitHubStatus, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return GitHubStatus{}, errors.New("enter a GitHub personal access token")
	}
	status, data, err := s.githubRequest(ctx, http.MethodGet, "/user", token, nil)
	if err != nil {
		return GitHubStatus{}, err
	}
	if status != http.StatusOK {
		return GitHubStatus{}, errors.New(githubErrorMessage(status, data))
	}
	var user struct {
		Login string `json:"login"`
	}
	if err := json.Unmarshal(data, &user); err != nil || strings.TrimSpace(user.Login) == "" {
		return GitHubStatus{}, errors.New("GitHub did not return an account name")
	}
	if s.secrets == nil {
		return GitHubStatus{}, errors.New("secure storage is unavailable")
	}
	if err := s.secrets.Set(deployKeyringService, githubTokenAccount, token); err != nil {
		return GitHubStatus{}, fmt.Errorf("save GitHub token securely: %w", err)
	}
	if err := keymigrate.MarkMigrated(s.db, deployKeyringService); err != nil {
		return GitHubStatus{}, err
	}
	if s.settings != nil {
		_ = s.settings.Set(ctx, githubLoginSetting, user.Login)
	}
	return GitHubStatus{Connected: true, Login: user.Login}, nil
}

func (s *Service) DisconnectGitHub(ctx context.Context) error {
	if s.secrets == nil {
		return errors.New("secure storage is unavailable")
	}
	if err := s.secrets.Delete(deployKeyringService, githubTokenAccount); err != nil && !keymigrate.IsNotFound(err) {
		return fmt.Errorf("could not remove the GitHub token from the OS keychain: %w", err)
	}
	if err := keymigrate.MarkMigrated(s.db, deployKeyringService); err != nil {
		return err
	}
	if s.settings != nil {
		_ = s.settings.Set(ctx, githubLoginSetting, "")
	}
	return nil
}

func normalizeKeyLine(line string) string {
	fields := strings.Fields(strings.TrimSpace(line))
	if len(fields) >= 2 {
		return fields[0] + " " + fields[1]
	}
	return strings.TrimSpace(line)
}

func (s *Service) AddGitHubDeployKey(ctx context.Context, repository, publicKey, title string) error {
	repository = strings.TrimSpace(repository)
	if !safeRepoName.MatchString(repository) {
		return errors.New("repository must look like owner/repo")
	}
	publicKey = strings.TrimSpace(publicKey)
	if publicKey == "" {
		return errors.New("generate a deploy key first")
	}
	title = strings.TrimSpace(title)
	if title == "" {
		title = "Decora deploy key"
	}
	token, err := s.storedGitHubToken()
	if err != nil {
		return err
	}
	if token == "" {
		return errors.New("connect GitHub first, or add the deploy key manually in repository Settings → Deploy keys")
	}
	status, data, err := s.githubRequest(ctx, http.MethodPost, "/repos/"+repository+"/keys", token, map[string]any{
		"title":     title,
		"key":       publicKey,
		"read_only": true,
	})
	if err != nil {
		return err
	}
	if status == http.StatusCreated {
		return nil
	}
	if status == http.StatusUnprocessableEntity {
		return errors.New("GitHub rejected the deploy key (it may already exist on this repository)")
	}
	return errors.New(githubErrorMessage(status, data))
}

func (s *Service) TestGitHubConnection(ctx context.Context, repository, publicKey string) (GitHubTestResult, error) {
	repository = strings.TrimSpace(repository)
	if !safeRepoName.MatchString(repository) {
		return GitHubTestResult{}, errors.New("repository must look like owner/repo")
	}
	token, err := s.storedGitHubToken()
	if err != nil {
		return GitHubTestResult{OK: false, Connected: false, Message: err.Error()}, nil
	}
	connected := token != ""
	status, data, err := s.githubRequest(ctx, http.MethodGet, "/repos/"+repository, token, nil)
	if err != nil {
		return GitHubTestResult{OK: false, Connected: connected, Message: err.Error()}, nil
	}
	if status != http.StatusOK {
		message := githubErrorMessage(status, data)
		if !connected && status == http.StatusNotFound {
			message = "GitHub is not connected. Add the deploy key manually under Settings → Deploy keys, then connect GitHub to test automatically."
		}
		return GitHubTestResult{OK: false, Connected: connected, Message: message}, nil
	}
	if !connected {
		return GitHubTestResult{
			OK:        true,
			Connected: false,
			Message:   "Repository is publicly reachable. Connect GitHub to test deploy keys automatically.",
		}, nil
	}
	if strings.TrimSpace(publicKey) == "" {
		status, data, err = s.githubRequest(ctx, http.MethodGet, "/repos/"+repository+"/keys?per_page=100", token, nil)
		if err != nil || status != http.StatusOK {
			message := "Repository is reachable, but deploy keys could not be listed."
			if err != nil {
				message = err.Error()
			} else if status != http.StatusOK {
				message = githubErrorMessage(status, data)
			}
			return GitHubTestResult{OK: false, Connected: true, Message: message}, nil
		}
		var keys []struct {
			Key string `json:"key"`
		}
		_ = json.Unmarshal(data, &keys)
		return GitHubTestResult{OK: true, Connected: true, Message: fmt.Sprintf("Connected to %s · %d deploy keys found.", repository, len(keys))}, nil
	}
	status, data, err = s.githubRequest(ctx, http.MethodGet, "/repos/"+repository+"/keys?per_page=100", token, nil)
	if err != nil {
		return GitHubTestResult{OK: false, Connected: true, Message: err.Error()}, nil
	}
	if status != http.StatusOK {
		return GitHubTestResult{OK: false, Connected: true, Message: githubErrorMessage(status, data)}, nil
	}
	var keys []struct {
		Key string `json:"key"`
	}
	_ = json.Unmarshal(data, &keys)
	want := normalizeKeyLine(publicKey)
	for _, key := range keys {
		if normalizeKeyLine(key.Key) == want {
			return GitHubTestResult{OK: true, Connected: true, Message: "Connected to " + repository + " · deploy key is present (read-only)."}, nil
		}
	}
	return GitHubTestResult{OK: false, Connected: true, Message: "Repository is reachable, but this deploy key was not found. Add it manually or use Add deploy key."}, nil
}

func (s *Service) GenerateDeployKey(repository, title string) (DeployKeyResult, error) {
	repository = strings.TrimSpace(repository)
	if repository != "" && !safeRepoName.MatchString(repository) {
		return DeployKeyResult{}, errors.New("repository must look like owner/repo")
	}
	title = strings.TrimSpace(title)
	if title == "" {
		title = "Decora deploy key"
	}
	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return DeployKeyResult{}, err
	}
	signer, err := ssh.NewSignerFromKey(privateKey)
	if err != nil {
		return DeployKeyResult{}, err
	}
	publicKey := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(signer.PublicKey())))
	block, err := ssh.MarshalPrivateKey(privateKey, title)
	if err != nil {
		return DeployKeyResult{}, err
	}
	return DeployKeyResult{
		Repository:  repository,
		Title:       title,
		PublicKey:   publicKey,
		PrivateKey:  string(pem.EncodeToMemory(block)),
		Fingerprint: ssh.FingerprintSHA256(signer.PublicKey()),
	}, nil
}

// SetGitHubBaseURL is used by tests to point the GitHub API client at a local server.
func (s *Service) SetGitHubBaseURL(baseURL string) {
	s.githubBaseURL = strings.TrimSpace(baseURL)
}

func (s *Service) ScanRepository(ctx context.Context, repository, branch string) (DeployRepoScan, error) {
	repo, err := normalizeRepository(repository)
	if err != nil || repo == "" {
		return DeployRepoScan{}, errors.New("enter the GitHub repository, like owner/repo")
	}
	token, err := s.storedGitHubToken()
	if err != nil {
		return DeployRepoScan{}, err
	}
	auth := func(req *http.Request) {
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
	}
	getJSON := func(path string, out any) (int, error) {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, s.githubBase()+path, nil)
		if err != nil {
			return 0, err
		}
		request.Header.Set("Accept", "application/vnd.github+json")
		request.Header.Set("X-GitHub-Api-Version", "2022-11-28")
		request.Header.Set("User-Agent", "Decora")
		auth(request)
		response, err := s.client().Do(request)
		if err != nil {
			return 0, err
		}
		defer response.Body.Close()
		data, _ := io.ReadAll(io.LimitReader(response.Body, 4*1024*1024))
		if response.StatusCode != http.StatusOK {
			return response.StatusCode, errors.New(githubErrorMessage(response.StatusCode, data))
		}
		if out != nil {
			if err := json.Unmarshal(data, out); err != nil {
				return response.StatusCode, fmt.Errorf("read GitHub response: %w", err)
			}
		}
		return response.StatusCode, nil
	}
	var info struct {
		DefaultBranch string `json:"default_branch"`
		Private       bool   `json:"private"`
	}
	if _, err := getJSON("/repos/"+repo, &info); err != nil {
		if token == "" {
			return DeployRepoScan{}, fmt.Errorf("%w. Connect GitHub or check the deploy key, then Test connection.", err)
		}
		return DeployRepoScan{}, err
	}
	ref := strings.TrimSpace(branch)
	if ref == "" {
		ref = info.DefaultBranch
	}
	if ref == "" {
		ref = "main"
	}
	var tree struct {
		Tree []struct {
			Path string `json:"path"`
			Type string `json:"type"`
		} `json:"tree"`
	}
	status, err := getJSON("/repos/"+repo+"/git/trees/"+url.PathEscape(ref)+"?recursive=1", &tree)
	if err != nil {
		if status == http.StatusNotFound {
			return DeployRepoScan{}, fmt.Errorf("branch %s was not found in %s", ref, repo)
		}
		return DeployRepoScan{}, err
	}
	paths := map[string]bool{}
	filePaths := []string{}
	for _, entry := range tree.Tree {
		if entry.Type == "tree" {
			paths[strings.ToLower(entry.Path)] = true
		}
		if entry.Type == "blob" {
			paths[strings.ToLower(entry.Path)] = true
			filePaths = append(filePaths, entry.Path)
		}
	}
	hasBase := func(name string) bool {
		name = strings.ToLower(name)
		for p := range paths {
			base := path.Base(p)
			if base == name || strings.HasPrefix(p, name+"/") {
				return true
			}
		}
		return false
	}
	hasExt := func(ext string) bool {
		for p := range paths {
			if strings.HasSuffix(p, ext) {
				return true
			}
		}
		return false
	}
	scan := DeployRepoScan{Repository: repo, DefaultBranch: ref, Private: info.Private}
	setStack := func(stack, signal string) {
		for _, existing := range scan.DetectedSignals {
			if existing == signal {
				return
			}
		}
		scan.DetectedSignals = append(scan.DetectedSignals, signal)
		if scan.Stack == "" {
			scan.Stack = stack
			if spec, ok := stackSpec(stack); ok {
				scan.StackLabel = spec.Label
			}
		}
	}
	if hasBase("docker-compose.yml") || hasBase("docker-compose.yaml") || hasBase("compose.yml") || hasBase("compose.yaml") {
		setStack("docker", "Found Docker Compose file")
	}
	if hasBase("Dockerfile") {
		setStack("docker", "Found Dockerfile")
	}
	if hasBase("artisan") {
		setStack("laravel", "Found artisan")
	}
	if hasBase("next.config.js") || hasBase("next.config.mjs") || hasBase("next.config.ts") || hasBase("next.config.cjs") {
		setStack("nextjs", "Found next.config")
	}
	if hasBase("wp-config.php") || hasBase("wp-load.php") || hasBase("wp-content") {
		setStack("wordpress", "Found WordPress files")
	}
	if hasBase("go.mod") {
		setStack("go", "Found go.mod")
	}
	if hasBase("Cargo.toml") {
		setStack("rust", "Found Cargo.toml")
	}
	if hasBase("Gemfile") {
		setStack("rails", "Found Gemfile")
	}
	if hasBase("pom.xml") || hasBase("build.gradle") || hasBase("build.gradle.kts") {
		setStack("spring", "Found Spring build file")
	}
	if hasExt(".csproj") || hasExt(".fsproj") || hasExt(".sln") {
		setStack("dotnet", "Found a .NET project file")
	}
	if hasBase("package.json") {
		setStack("node", "Found package.json")
	}
	if hasBase("requirements.txt") || hasBase("pyproject.toml") || hasBase("manage.py") || hasBase("app.py") {
		setStack("python", "Found Python project files")
	}
	if hasBase("composer.json") || hasExt(".php") {
		setStack("php", "Found PHP files")
	}
	if hasExt(".html") {
		setStack("static", "Found HTML files")
	}
	if hasPythonRepoFiles(filePaths) {
		detection := detectRepoPython(ctx, repo, ref, filePaths, token)
		applyPythonDetectionRepo(&scan, detection)
	} else if scan.Stack == "python" {
		applyPythonDetectionRepo(&scan, pythonInspectResult("python", "uvicorn", "main:app", ""))
	}
	scan.SuggestedFolder = slugify(path.Base(repo))
	return scan, nil
}

func hasPythonRepoFiles(filePaths []string) bool {
	for _, p := range filePaths {
		base := strings.ToLower(path.Base(p))
		switch base {
		case "requirements.txt", "pyproject.toml", "pipfile", "manage.py", "app.py", "main.py", "wsgi.py", "application.py", "server.py":
			return true
		}
		lower := strings.ToLower(p)
		if lower == "app/__init__.py" || strings.HasSuffix(lower, "/app/__init__.py") {
			return true
		}
	}
	return false
}

func detectRepoPython(ctx context.Context, repo, ref string, filePaths []string, token string) PythonDetection {
	client := &http.Client{Timeout: 20 * time.Second}
	cache := map[string]string{}
	read := func(name string) string {
		key := strings.ToLower(name)
		if cached, ok := cache[key]; ok {
			return cached
		}
		escaped := strings.TrimLeft(name, "/")
		request, err := http.NewRequestWithContext(ctx, http.MethodGet,
			"https://api.github.com/repos/"+repo+"/contents/"+url.PathEscape(escaped)+"?ref="+url.QueryEscape(ref), nil)
		if err != nil {
			cache[key] = ""
			return ""
		}
		request.Header.Set("Accept", "application/vnd.github.raw")
		request.Header.Set("X-GitHub-Api-Version", "2022-11-28")
		request.Header.Set("User-Agent", "Decora")
		if token != "" {
			request.Header.Set("Authorization", "Bearer "+token)
		}
		response, err := client.Do(request)
		if err != nil {
			cache[key] = ""
			return ""
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusOK {
			cache[key] = ""
			return ""
		}
		data, _ := io.ReadAll(io.LimitReader(response.Body, maxZipTextRead))
		cache[key] = string(data)
		return cache[key]
	}
	candidates := []string{}
	for _, p := range filePaths {
		lower := strings.ToLower(p)
		base := path.Base(lower)
		if base == "requirements.txt" || base == "pyproject.toml" || base == "pipfile" || base == "manage.py" ||
			base == "app.py" || base == "main.py" || base == "wsgi.py" || base == "application.py" || base == "server.py" ||
			lower == "app/__init__.py" || strings.HasSuffix(lower, "/app/__init__.py") {
			candidates = append(candidates, p)
		}
	}
	if len(candidates) < 6 {
		pyFiles := []string{}
		for _, p := range filePaths {
			if strings.HasSuffix(strings.ToLower(p), ".py") && strings.Count(p, "/") <= 2 {
				pyFiles = append(pyFiles, p)
			}
		}
		sort.SliceStable(pyFiles, func(i, j int) bool {
			return pythonFilePreference(pyFiles[i]) < pythonFilePreference(pyFiles[j])
		})
		if len(pyFiles) > 8 {
			pyFiles = pyFiles[:8]
		}
		candidates = append(candidates, pyFiles...)
	}
	return DetectPythonProject(candidates, read)
}
