package deploy

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"decora/internal/remote"
)

var ServiceCatalog = []DeployServiceSpec{
	{
		ID:          "database",
		Label:       "Database",
		Description: "Give the app its own database and user.",
		Engines: []DeployServiceEngine{
			{ID: "mysql", Label: "MySQL"},
			{ID: "postgresql", Label: "PostgreSQL"},
			{ID: "mongodb", Label: "MongoDB"},
			{ID: "sqlite", Label: "SQLite"},
		},
	},
	{
		ID:          "redis",
		Label:       "Redis",
		Description: "Cache, sessions and queues on this server.",
		Engines:     []DeployServiceEngine{},
	},
	{
		ID:          "storage",
		Label:       "Storage",
		Description: "Shared storage folder that survives every release.",
		Engines: []DeployServiceEngine{
			{ID: "shared", Label: "Shared folder"},
		},
	},
	{
		ID:          "nginx",
		Label:       "Web server",
		Description: "Nginx site and reverse proxy for the app.",
		Engines: []DeployServiceEngine{
			{ID: "nginx", Label: "Nginx"},
			{ID: "apache", Label: "Apache"},
			{ID: "caddy", Label: "Caddy"},
		},
	},
	{
		ID:          "queue",
		Label:       "Queue worker",
		Description: "Background jobs for the app.",
		Engines:     []DeployServiceEngine{},
	},
	{
		ID:          "scheduler",
		Label:       "Scheduler",
		Description: "Scheduled tasks every minute.",
		Engines:     []DeployServiceEngine{},
	},
}

var (
	safeServiceName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,62}$`)
	safeDomain      = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$`)
)

func normalizeServiceConfigs(in []DeployServiceConfig, projectName string) ([]DeployServiceConfig, error) {
	out := []DeployServiceConfig{}
	seen := map[string]bool{}
	for _, svc := range in {
		id := strings.ToLower(strings.TrimSpace(svc.ID))
		if id == "" {
			continue
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		mode := strings.ToLower(strings.TrimSpace(svc.Mode))
		if mode == "" {
			mode = "existing"
		}
		if mode != "existing" && mode != "create" && mode != "skip" {
			return nil, fmt.Errorf("%s service mode must be existing, create or skip", id)
		}
		engine := strings.ToLower(strings.TrimSpace(svc.Engine))
		name := strings.TrimSpace(svc.Name)
		switch id {
		case "database":
			if engine == "" {
				engine = "mysql"
			}
			if engine != "mysql" && engine != "postgresql" && engine != "mongodb" && engine != "sqlite" {
				return nil, errors.New("choose MySQL, PostgreSQL, MongoDB or SQLite for the database")
			}
			if name == "" {
				name = slugify(projectName)
			}
			if !safeServiceName.MatchString(name) {
				return nil, errors.New("database name may use letters, numbers, dots, dashes and underscores")
			}
		case "redis":
			if name == "" {
				name = slugify(projectName)
			}
		case "storage":
			if engine == "" {
				engine = "shared"
			}
			if engine != "shared" && engine != "s3" {
				return nil, errors.New("storage must be shared or s3")
			}
			if name == "" {
				name = slugify(projectName)
			}
		case "nginx":
			if engine == "" {
				engine = "nginx"
			}
			if engine != "nginx" && engine != "apache" && engine != "caddy" {
				return nil, errors.New("web server must be nginx, apache or caddy")
			}
		case "queue", "scheduler":
		default:
			return nil, fmt.Errorf("unknown service %q", id)
		}
		domain := strings.TrimSpace(svc.Domain)
		if domain != "" && !safeDomain.MatchString(domain) {
			return nil, errors.New("enter a valid domain, like app.example.com")
		}
		out = append(out, DeployServiceConfig{
			ID: id, Engine: engine, Mode: mode, Name: name, Domain: domain, Confirmed: svc.Confirmed,
		})
	}
	return out, nil
}

func (s *Service) TestDeployService(ctx context.Context, serverID string, cfg DeployServiceConfig) (DeployServiceStatus, error) {
	configs, err := normalizeServiceConfigs([]DeployServiceConfig{cfg}, cfg.Name)
	if err != nil {
		return DeployServiceStatus{}, err
	}
	normalized := configs[0]
	status, err := s.serviceStatus(ctx, serverID, normalized, cfg.Name)
	if err != nil {
		return DeployServiceStatus{}, err
	}
	return status, nil
}

func (s *Service) DeployServiceStatuses(ctx context.Context, serverID string, services []DeployServiceConfig) ([]DeployServiceStatus, error) {
	if s.remote == nil {
		return nil, errors.New("remote service is unavailable")
	}
	out := []DeployServiceStatus{}
	for _, svc := range services {
		configs, err := normalizeServiceConfigs([]DeployServiceConfig{svc}, svc.Name)
		if err != nil {
			out = append(out, DeployServiceStatus{ID: svc.ID, Engine: svc.Engine, Mode: svc.Mode, Name: svc.Name, Status: "missing", Message: err.Error()})
			continue
		}
		normalized := configs[0]
		status, err := s.serviceStatus(ctx, serverID, normalized, svc.Name)
		if err != nil {
			status = DeployServiceStatus{ID: normalized.ID, Engine: normalized.Engine, Mode: normalized.Mode, Name: normalized.Name, Status: "missing", Message: err.Error()}
		}
		out = append(out, status)
	}
	return out, nil
}

func (s *Service) serviceStatus(ctx context.Context, serverID string, cfg DeployServiceConfig, rawName string) (DeployServiceStatus, error) {
	if s.remote == nil {
		return DeployServiceStatus{}, errors.New("remote service is unavailable")
	}
	out := DeployServiceStatus{ID: cfg.ID, Engine: cfg.Engine, Mode: cfg.Mode, Name: cfg.Name}
	switch cfg.ID {
	case "database":
		if cfg.Engine == "sqlite" {
			result, err := s.remote.Exec(ctx, serverID, "command -v sqlite3 >/dev/null 2>&1 && echo installed || echo missing")
			if err != nil {
				return out, err
			}
			out.Installed = strings.TrimSpace(result.Output) == "installed"
			out.Existing = out.Installed
			if cfg.Mode == "create" {
				out.Status = "needs_setup"
				out.Message = "SQLite file will be created in shared storage."
			} else if out.Installed {
				out.Status = "ready"
				out.Message = "SQLite is available on this server."
			} else {
				out.Status = "missing"
				out.Message = "SQLite is not installed on this server."
			}
			return out, nil
		}
		status, err := s.remote.DatabasesStatus(ctx, serverID, cfg.Engine)
		if err != nil {
			return out, err
		}
		installed, active := false, false
		for _, engine := range status.Engines {
			if engine.Engine == cfg.Engine {
				installed = engine.Installed
				active = engine.Active
			}
		}
		for _, db := range status.Databases {
			if strings.EqualFold(db.Name, cfg.Name) {
				out.Existing = true
			}
		}
		out.Installed = installed
		out.Active = active
		if !installed {
			out.Status = "missing"
			out.Message = engineLabel(cfg.Engine) + " is not installed on this server."
			return out, nil
		}
		if out.Existing {
			out.Status = "ready"
			out.Message = "Existing database " + cfg.Name + " will be reused."
			return out, nil
		}
		if cfg.Mode == "create" {
			out.Status = "needs_setup"
			out.Message = "Will create database " + cfg.Name + "."
			return out, nil
		}
		out.Status = "missing"
		out.Message = "Database " + cfg.Name + " was not found. Choose Create or another name."
		return out, nil
	case "redis":
		status, err := s.remote.DatabasesStatus(ctx, serverID, "redis")
		if err != nil {
			return out, err
		}
		for _, engine := range status.Engines {
			if engine.Engine == "redis" {
				out.Installed = engine.Installed
				out.Active = engine.Active
			}
		}
		out.Existing = out.Active
		if out.Active {
			out.Status = "ready"
			out.Message = "Existing Redis is running and will be reused."
		} else if cfg.Mode == "create" {
			out.Status = "needs_setup"
			if out.Installed {
				out.Message = "Redis will be started with the deploy."
			} else {
				out.Message = "Redis will be installed and started with the deploy."
			}
		} else {
			out.Status = "missing"
			out.Message = "Redis is not running on this server."
		}
		return out, nil
	case "storage":
		out.Installed = true
		if cfg.Mode == "create" {
			out.Status = "needs_setup"
			out.Message = "Shared storage folder will be created with the deploy."
			return out, nil
		}
		result, err := s.remote.Exec(ctx, serverID, "find /var/www /srv /opt -maxdepth 4 -type d -path '*/shared/storage' 2>/dev/null | head -1")
		if err != nil {
			return out, err
		}
		found := strings.TrimSpace(result.Output)
		if found != "" {
			out.Existing = true
			out.Status = "ready"
			out.Message = "Existing shared storage: " + found
		} else {
			out.Status = "missing"
			out.Message = "Shared storage folder was not found. Choose Create."
		}
		return out, nil
	case "nginx":
		status, err := s.remote.WebServerStatus(ctx, serverID)
		if err != nil {
			return out, err
		}
		installed, active := false, false
		for _, server := range status.Installed {
			if server.Name == cfg.Engine {
				installed = true
				active = server.Active
			}
		}
		out.Installed = installed
		out.Active = active
		if active {
			out.Existing = true
			out.Status = "ready"
			out.Message = "Existing " + cfg.Engine + " is running and will be reused."
			return out, nil
		}
		if cfg.Mode == "create" {
			out.Status = "needs_setup"
			if installed {
				out.Message = cfg.Engine + " will be started with the deploy."
			} else {
				out.Message = cfg.Engine + " will be installed and started with the deploy."
			}
			return out, nil
		}
		out.Status = "missing"
		out.Message = cfg.Engine + " is not running on this server."
		return out, nil
	case "queue":
		if cfg.Mode == "create" {
			out.Status = "needs_setup"
			out.Message = "Queue worker service will be created with the deploy."
			return out, nil
		}
		result, err := s.remote.Exec(ctx, serverID, "pgrep -f 'queue:work|horizon' >/dev/null 2>&1 && echo running || echo missing")
		if err != nil {
			return out, err
		}
		if strings.TrimSpace(result.Output) == "running" {
			out.Existing = true
			out.Active = true
			out.Status = "ready"
			out.Message = "A queue worker is already running."
		} else {
			out.Status = "missing"
			out.Message = "No queue worker was found. Choose Create."
		}
		return out, nil
	case "scheduler":
		if cfg.Mode == "create" {
			out.Status = "needs_setup"
			out.Message = "Scheduler cron entry will be created with the deploy."
			return out, nil
		}
		result, err := s.remote.Exec(ctx, serverID, "crontab -l 2>/dev/null | grep -q 'decora-deploy:' && echo ready || echo missing")
		if err != nil {
			return out, err
		}
		if strings.TrimSpace(result.Output) == "ready" {
			out.Existing = true
			out.Active = true
			out.Status = "ready"
			out.Message = "A scheduler entry is already configured."
		} else {
			out.Status = "missing"
			out.Message = "No scheduler entry was found. Choose Create."
		}
		return out, nil
	}
	return out, errors.New("unknown service")
}

func engineLabel(engine string) string {
	switch engine {
	case "mysql":
		return "MySQL"
	case "postgresql":
		return "PostgreSQL"
	case "mongodb":
		return "MongoDB"
	case "sqlite":
		return "SQLite"
	default:
		return engine
	}
}

func randomSecret(bytes int) (string, error) {
	buf := make([]byte, bytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

type preparedServices struct {
	Env     []string
	Secrets []string
}

const deploySudoPreamble = `if [ "$(id -u)" = "0" ]; then SUDO=""; elif command -v sudo >/dev/null 2>&1 && sudo -n true 2>/dev/null; then SUDO="sudo -n"; else SUDO=""; fi
`

// prepareServicesStep creates only services the owner explicitly confirmed,
// reusing any existing database/server/process. Secrets go to the OS keychain
// and the shared .env only, never to SQLite or logs.
func (s *Service) prepareServicesStep(ctx context.Context, serverID string, project DeployProject, base string, log func(string)) (preparedServices, error) {
	prepared := preparedServices{}
	root := project.RootFolder
	for _, svc := range project.Services {
		if svc.Mode != "create" {
			continue
		}
		switch svc.ID {
		case "database":
			status, err := s.TestDeployService(ctx, serverID, svc)
			if err != nil {
				return prepared, fmt.Errorf("check database service: %w", err)
			}
			if svc.Engine == "sqlite" {
				script := "set -e\nmkdir -p " + shQuote(base+"/shared/storage") + "\ntouch " + shQuote(base+"/shared/storage/"+svc.Name+".sqlite") + "\n"
				if err := s.runServiceScript(ctx, serverID, script, svc.Confirmed); err != nil {
					return prepared, fmt.Errorf("could not create SQLite database: %w", err)
				}
				prepared.Env = append(prepared.Env,
					"DB_CONNECTION=sqlite",
					"DB_DATABASE="+base+"/shared/storage/"+svc.Name+".sqlite",
				)
				log("SQLite database is ready in shared storage.")
				continue
			}
			if status.Existing {
				prepared.Env = append(prepared.Env, "DB_CONNECTION="+svc.Engine, "DB_HOST=127.0.0.1", "DB_DATABASE="+svc.Name, "DB_USERNAME="+svc.Name)
				log("Reusing existing " + engineLabel(svc.Engine) + " database " + svc.Name + ".")
				continue
			}
			password, err := randomSecret(24)
			if err != nil {
				return prepared, err
			}
			if s.secrets == nil {
				return prepared, errors.New("secure storage is unavailable")
			}
			account := "service:" + project.ID + ":" + svc.ID
			if err := s.secrets.Set(deployKeyringService, account, password); err != nil {
				return prepared, fmt.Errorf("store the database password in the OS keychain: %w", err)
			}
			if _, err := s.remote.CreateDatabaseAndUser(ctx, serverID, remote.CreateDatabaseAndUserInput{
				Engine: svc.Engine, Database: svc.Name, User: svc.Name, Password: password,
				Owner: svc.Name,
			}); err != nil {
				return prepared, fmt.Errorf("could not create database %s: %w", svc.Name, err)
			}
			prepared.Secrets = append(prepared.Secrets, password)
			port := "5432"
			if svc.Engine == "mysql" {
				port = "3306"
			} else if svc.Engine == "mongodb" {
				port = "27017"
			}
			prepared.Env = append(prepared.Env,
				"DB_CONNECTION="+svc.Engine,
				"DB_HOST=127.0.0.1",
				"DB_PORT="+port,
				"DB_DATABASE="+svc.Name,
				"DB_USERNAME="+svc.Name,
				"DB_PASSWORD="+password,
			)
			log("Created " + engineLabel(svc.Engine) + " database " + svc.Name + ".")
		case "redis":
			status, err := s.TestDeployService(ctx, serverID, svc)
			if err != nil {
				return prepared, fmt.Errorf("check redis: %w", err)
			}
			if !status.Active {
				if !status.Installed {
					if _, err := s.remote.DatabaseAction(ctx, serverID, "redis", "install"); err != nil {
						return prepared, fmt.Errorf("could not install Redis: %w", err)
					}
				}
				if _, err := s.remote.DatabaseAction(ctx, serverID, "redis", "start"); err != nil {
					return prepared, fmt.Errorf("could not start Redis: %w", err)
				}
			}
			prepared.Env = append(prepared.Env, "REDIS_HOST=127.0.0.1", "REDIS_PORT=6379")
			log("Redis is ready.")
		case "storage":
			script := "set -e\nmkdir -p " + shQuote(base+"/shared/storage") + "\n"
			if err := s.runServiceScript(ctx, serverID, script, svc.Confirmed); err != nil {
				return prepared, fmt.Errorf("could not create shared storage: %w", err)
			}
			prepared.Env = append(prepared.Env, "STORAGE_PATH="+base+"/shared/storage")
			log("Shared storage folder is ready.")
		case "nginx":
			status, err := s.TestDeployService(ctx, serverID, svc)
			if err != nil {
				return prepared, fmt.Errorf("check web server: %w", err)
			}
			if !status.Active {
				if !status.Installed {
					if _, err := s.remote.WebServerAction(ctx, serverID, "install", svc.Engine); err != nil {
						return prepared, fmt.Errorf("could not install %s: %w", svc.Engine, err)
					}
				}
				if _, err := s.remote.WebServerAction(ctx, serverID, "start", svc.Engine); err != nil {
					return prepared, fmt.Errorf("could not start %s: %w", svc.Engine, err)
				}
			}
			if svc.Domain != "" {
				prepared.Env = append(prepared.Env, "APP_URL=https://"+svc.Domain)
			}
			log(svc.Engine + " is ready. Point its site at " + base + "/current.")
		case "queue":
			if !strings.EqualFold(project.Stack, "laravel") {
				log("Queue worker skipped: no default queue command for " + project.Stack + ".")
				continue
			}
			serviceName := "decora-" + root + "-queue.service"
			unit := "[Unit]\nDescription=Decora queue worker for " + root + "\nAfter=network.target\n\n[Service]\nWorkingDirectory=" + base + "/current\nExecStart=/bin/bash -lc 'php artisan queue:work --sleep=3 --tries=3'\nRestart=always\nRestartSec=5\n\n[Install]\nWantedBy=multi-user.target\n"
			script := deploySudoPreamble + "set -e\ncat <<'UNIT' | $SUDO tee /etc/systemd/system/" + serviceName + " >/dev/null\n" + unit + "UNIT\n$SUDO systemctl daemon-reload\n$SUDO systemctl enable --now " + serviceName + "\n"
			if err := s.runServiceScript(ctx, serverID, script, svc.Confirmed); err != nil {
				return prepared, fmt.Errorf("could not create queue worker: %w", err)
			}
			prepared.Env = append(prepared.Env, "QUEUE_CONNECTION=redis")
			log("Queue worker started.")
		case "scheduler":
			if !strings.EqualFold(project.Stack, "laravel") {
				log("Scheduler skipped: no default schedule command for " + project.Stack + ".")
				continue
			}
			marker := "decora-deploy:" + root
			line := "* * * * * cd " + base + "/current && php artisan schedule:run >> /dev/null 2>&1 # " + marker
			script := "set -e\n(crontab -l 2>/dev/null | grep -v " + shQuote(marker) + " || true; echo " + shQuote(line) + ") | crontab -\n"
			if err := s.runServiceScript(ctx, serverID, script, svc.Confirmed); err != nil {
				return prepared, fmt.Errorf("could not create scheduler entry: %w", err)
			}
			log("Scheduler cron entry installed.")
		}
	}
	return prepared, nil
}

func (s *Service) runServiceScript(ctx context.Context, serverID, script string, confirmed bool) error {
	if !confirmed {
		return errors.New("service creation needs explicit confirmation")
	}
	if s.remote == nil {
		return errors.New("remote service is unavailable")
	}
	result, err := s.remote.Exec(ctx, serverID, "bash -c "+shQuote(script))
	if err != nil {
		return err
	}
	if result.ExitCode != 0 {
		return errors.New(tailOutput(result.Output))
	}
	return nil
}

func tailOutput(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return "the command failed without output"
	}
	lines := strings.Split(text, "\n")
	if len(lines) > 3 {
		lines = lines[len(lines)-3:]
	}
	return strings.Join(lines, " ")
}

func buildServiceEnv(project DeployProject, base string) []string {
	lines := []string{"APP_ENV=" + project.Environment, "APP_NAME=" + project.RootFolder}
	for _, svc := range project.Services {
		if svc.Mode == "skip" {
			continue
		}
		switch svc.ID {
		case "database":
			if svc.Engine == "sqlite" {
				lines = append(lines, "DB_CONNECTION=sqlite", "DB_DATABASE="+base+"/shared/storage/"+svc.Name+".sqlite")
			} else {
				lines = append(lines, "DB_CONNECTION="+svc.Engine, "DB_HOST=127.0.0.1", "DB_DATABASE="+svc.Name, "DB_USERNAME="+svc.Name)
			}
		case "redis":
			lines = append(lines, "REDIS_HOST=127.0.0.1", "REDIS_PORT=6379")
		case "storage":
			lines = append(lines, "STORAGE_PATH="+base+"/shared/storage")
		case "nginx":
			if svc.Domain != "" {
				lines = append(lines, "APP_URL=https://"+svc.Domain)
			}
		}
	}
	return lines
}

func scrubSecrets(text string, secrets []string) string {
	for _, secret := range secrets {
		if strings.TrimSpace(secret) == "" {
			continue
		}
		text = strings.ReplaceAll(text, secret, "[secret]")
	}
	return text
}
