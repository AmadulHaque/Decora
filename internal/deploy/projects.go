package deploy

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
)

const projectColumns = `id, server_id, name, source, stack, repository, branch, zip_path, zip_name,
	zip_size, is_private, mode, target_path, root_folder, before_script, after_script,
	health_check_url, keep_releases, environment, timeout_secs, services_json, template,
	auto_deploy, notify_failure, created_at, updated_at`

const smoothDeploymentColumns = `id, server_id, COALESCE(project_id,''), source, COALESCE(source_detail,''),
	COALESCE(trigger_kind,'manual'), stack, mode, target_path, root_folder, repository, branch,
	before_script, after_script, health_check_url, keep_releases, environment, status, message,
	release, COALESCE(site_url,''), output, COALESCE(steps_json,'[]'), COALESCE(duration_ms,0),
	created_at, updated_at`

func normalizeRepository(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	raw = strings.TrimPrefix(raw, "https://github.com/")
	raw = strings.TrimPrefix(raw, "http://github.com/")
	raw = strings.TrimPrefix(raw, "git@github.com:")
	raw = strings.TrimSuffix(raw, ".git")
	raw = strings.Trim(raw, "/")
	if !safeRepoName.MatchString(raw) {
		return "", errors.New("repository must look like owner/repo")
	}
	return raw, nil
}

func slugify(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var b strings.Builder
	lastDash := false
	for _, r := range value {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			lastDash = false
		default:
			if !lastDash {
				b.WriteByte('-')
				lastDash = true
			}
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		out = "app"
	}
	if len(out) > 64 {
		out = strings.Trim(out[:64], "-")
	}
	return out
}

func normalizeProject(p DeployProject) (DeployProject, error) {
	var err error
	p.Source = strings.ToLower(strings.TrimSpace(p.Source))
	if p.Source != "github" && p.Source != "zip" {
		return p, errors.New("choose a GitHub repository or a local zip")
	}
	if p.Source == "github" {
		p.Repository, err = normalizeRepository(p.Repository)
		if err != nil {
			return p, err
		}
		if p.Repository == "" {
			return p, errors.New("enter the GitHub repository, like owner/repo")
		}
	}
	p.Stack = strings.TrimSpace(p.Stack)
	if _, ok := stackSpec(p.Stack); !ok {
		return p, errors.New("choose a supported stack")
	}
	p.Branch = strings.TrimSpace(p.Branch)
	if p.Branch == "" {
		p.Branch = "main"
	}
	if !safeBranchName.MatchString(p.Branch) || strings.HasPrefix(p.Branch, "-") || strings.Contains(p.Branch, "..") {
		return p, errors.New("branch name contains unsupported characters")
	}
	p.ZipPath = strings.TrimSpace(p.ZipPath)
	p.ZipName = strings.TrimSpace(p.ZipName)
	if p.Source == "zip" {
		if p.ZipPath == "" {
			return p, errors.New("choose a zip file first")
		}
		info, statErr := os.Stat(p.ZipPath)
		if statErr != nil {
			return p, fmt.Errorf("the zip file could not be read: %w", statErr)
		}
		if info.IsDir() {
			return p, errors.New("choose a zip file, not a folder")
		}
		if p.ZipSize == 0 {
			p.ZipSize = info.Size()
		}
		if p.ZipName == "" {
			p.ZipName = filepath.Base(p.ZipPath)
		}
	}
	p.Mode = strings.ToLower(strings.TrimSpace(p.Mode))
	if p.Mode == "" {
		p.Mode = "managed"
	}
	if p.Mode != "simple" && p.Mode != "managed" {
		return p, errors.New("deployment type must be simple or managed")
	}
	if strings.TrimSpace(p.TargetPath) == "" {
		p.TargetPath = "/var/www"
	}
	p.TargetPath, err = normalizeTargetPath(p.TargetPath)
	if err != nil {
		return p, err
	}
	if strings.TrimSpace(p.RootFolder) == "" {
		name := strings.TrimSpace(p.Name)
		if name == "" && p.Repository != "" {
			parts := strings.Split(p.Repository, "/")
			name = parts[len(parts)-1]
		}
		if name == "" && p.ZipName != "" {
			name = strings.TrimSuffix(p.ZipName, filepath.Ext(p.ZipName))
		}
		p.RootFolder = slugify(name)
	}
	p.RootFolder, err = normalizeRootFolder(p.RootFolder)
	if err != nil {
		return p, err
	}
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" {
		p.Name = p.RootFolder
	}
	if len(p.Name) > 80 {
		return p, errors.New("project name must be 80 characters or less")
	}
	p.BeforeScript, err = normalizeScript(p.BeforeScript, "Before deploy script")
	if err != nil {
		return p, err
	}
	p.AfterScript, err = normalizeScript(p.AfterScript, "After deploy script")
	if err != nil {
		return p, err
	}
	p.HealthCheckURL, err = normalizeHealthURL(p.HealthCheckURL)
	if err != nil {
		return p, err
	}
	p.KeepReleases, err = normalizeKeepReleases(p.KeepReleases)
	if err != nil {
		return p, err
	}
	p.Environment = strings.TrimSpace(p.Environment)
	if p.Environment == "" {
		p.Environment = DeployEnvironment
	}
	if p.TimeoutSecs == 0 {
		p.TimeoutSecs = ScriptTimeoutSecs
	}
	if p.TimeoutSecs < 30 || p.TimeoutSecs > 1800 {
		return p, errors.New("script timeout must be between 30 and 1800 seconds")
	}
	p.Template = strings.ToLower(strings.TrimSpace(p.Template))
	if p.Template == "" {
		p.Template = "manual"
	}
	if p.Template != "push" && p.Template != "tag" && p.Template != "manual" {
		return p, errors.New("GitHub template must be push, tag or manual")
	}
	p.Services, err = normalizeServiceConfigs(p.Services, p.RootFolder)
	if err != nil {
		return p, err
	}
	return p, nil
}

func validateProjectForStart(p DeployProject) error {
	if p.Source == "zip" {
		if _, err := os.Stat(p.ZipPath); err != nil {
			return fmt.Errorf("the zip file could not be read: %w", err)
		}
	}
	for _, svc := range p.Services {
		if svc.ID == "" {
			continue
		}
		if svc.Mode == "create" && !svc.Confirmed {
			return fmt.Errorf("confirm the services to create before deploying (missing confirm for %s)", svc.ID)
		}
		if svc.Mode == "create" && strings.TrimSpace(svc.Name) == "" {
			return fmt.Errorf("enter a name for the new %s service", svc.ID)
		}
		if svc.ID == "database" && svc.Mode != "skip" && strings.TrimSpace(svc.Engine) == "" {
			return errors.New("choose a database engine")
		}
	}
	return nil
}

func scanSmoothDeployment(row interface{ Scan(...any) error }) (Deployment, error) {
	var d Deployment
	var stepsJSON string
	var projectID, sourceDetail, triggerKind, siteURL string
	err := row.Scan(&d.ID, &d.ServerID, &projectID, &d.Source, &sourceDetail, &triggerKind,
		&d.Stack, &d.Mode, &d.TargetPath, &d.RootFolder, &d.Repository, &d.Branch,
		&d.BeforeScript, &d.AfterScript, &d.HealthCheckURL, &d.KeepReleases, &d.Environment,
		&d.Status, &d.Message, &d.Release, &siteURL, &d.Output, &stepsJSON, &d.DurationMs,
		&d.CreatedAt, &d.UpdatedAt)
	if err != nil {
		return d, err
	}
	d.ProjectID = projectID
	d.SourceDetail = sourceDetail
	d.Trigger = triggerKind
	d.SiteURL = siteURL
	d.Steps = []DeployStep{}
	if strings.TrimSpace(stepsJSON) != "" {
		_ = json.Unmarshal([]byte(stepsJSON), &d.Steps)
		if d.Steps == nil {
			d.Steps = []DeployStep{}
		}
	}
	return d, nil
}

func (s *Service) latestDeployment(ctx context.Context, projectID string) (*Deployment, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, nil
	}
	d, err := scanSmoothDeployment(s.db.QueryRowContext(ctx,
		`SELECT `+smoothDeploymentColumns+` FROM deployments WHERE project_id = ?
		 ORDER BY created_at DESC LIMIT 1`, projectID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func (s *Service) getDeployment(ctx context.Context, id string) (*Deployment, error) {
	d, err := scanSmoothDeployment(s.db.QueryRowContext(ctx,
		`SELECT `+smoothDeploymentColumns+` FROM deployments WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func scanProject(row interface{ Scan(...any) error }) (DeployProject, error) {
	var p DeployProject
	var privateInt, autoInt, notifyInt int
	var servicesJSON string
	err := row.Scan(&p.ID, &p.ServerID, &p.Name, &p.Source, &p.Stack, &p.Repository, &p.Branch,
		&p.ZipPath, &p.ZipName, &p.ZipSize, &privateInt, &p.Mode, &p.TargetPath, &p.RootFolder,
		&p.BeforeScript, &p.AfterScript, &p.HealthCheckURL, &p.KeepReleases, &p.Environment,
		&p.TimeoutSecs, &servicesJSON, &p.Template, &autoInt, &notifyInt, &p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		return p, err
	}
	p.Private = privateInt == 1
	p.AutoDeploy = autoInt == 1
	p.NotifyFailure = notifyInt == 1
	p.Services = []DeployServiceConfig{}
	if strings.TrimSpace(servicesJSON) != "" {
		_ = json.Unmarshal([]byte(servicesJSON), &p.Services)
		if p.Services == nil {
			p.Services = []DeployServiceConfig{}
		}
	}
	return p, nil
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func encodeServices(list []DeployServiceConfig) string {
	if list == nil {
		list = []DeployServiceConfig{}
	}
	raw, _ := json.Marshal(list)
	return string(raw)
}

// ListDeployProjects returns saved deploy projects for the connected server.
func (s *Service) ListDeployProjects(ctx context.Context, serverID string) ([]DeployProject, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+projectColumns+` FROM deploy_projects
		WHERE server_id = ? ORDER BY updated_at DESC, name COLLATE NOCASE`, serverID)
	if err != nil {
		return nil, err
	}
	var out []DeployProject
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	if out == nil {
		out = []DeployProject{}
	}
	for i := range out {
		last, err := s.latestDeployment(ctx, out[i].ID)
		if err != nil {
			return nil, err
		}
		out[i].LastDeployment = last
	}
	return out, nil
}

func (s *Service) GetDeployProject(ctx context.Context, id string) (DeployProject, error) {
	id = strings.TrimSpace(id)
	p, err := scanProject(s.db.QueryRowContext(ctx, `SELECT `+projectColumns+` FROM deploy_projects WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return DeployProject{}, errors.New("deploy project not found")
	}
	if err != nil {
		return DeployProject{}, err
	}
	last, err := s.latestDeployment(ctx, p.ID)
	if err != nil {
		return DeployProject{}, err
	}
	p.LastDeployment = last
	return p, nil
}

func (s *Service) DeployHome(ctx context.Context, serverID string) (DeployHome, error) {
	projects, err := s.ListDeployProjects(ctx, serverID)
	if err != nil {
		return DeployHome{}, err
	}
	github, err := s.GitHubStatus(ctx)
	if err != nil {
		return DeployHome{}, err
	}
	active, err := s.ActiveDeployJob(ctx, serverID)
	if err != nil {
		return DeployHome{}, err
	}
	return DeployHome{
		Projects:  projects,
		GitHub:    github,
		Stacks:    Stacks,
		Services:  ServiceCatalog,
		ActiveJob: active,
	}, nil
}

func (s *Service) SaveDeployProject(ctx context.Context, p DeployProject) (DeployProject, error) {
	normalized, err := normalizeProject(p)
	if err != nil {
		return DeployProject{}, err
	}
	now := s.now().UTC().Format(time.RFC3339)
	if strings.TrimSpace(normalized.ID) == "" {
		normalized.ID = uuid.NewString()
		normalized.CreatedAt = now
		normalized.UpdatedAt = now
		if _, err := s.db.ExecContext(ctx, `INSERT INTO deploy_projects
			(id, server_id, name, source, stack, repository, branch, zip_path, zip_name, zip_size,
			 is_private, mode, target_path, root_folder, before_script, after_script,
			 health_check_url, keep_releases, environment, timeout_secs, services_json, template,
			 auto_deploy, notify_failure, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			normalized.ID, normalized.ServerID, normalized.Name, normalized.Source, normalized.Stack,
			normalized.Repository, normalized.Branch, normalized.ZipPath, normalized.ZipName,
			normalized.ZipSize, boolInt(normalized.Private), normalized.Mode, normalized.TargetPath,
			normalized.RootFolder, normalized.BeforeScript, normalized.AfterScript,
			normalized.HealthCheckURL, normalized.KeepReleases, normalized.Environment,
			normalized.TimeoutSecs, encodeServices(normalized.Services), normalized.Template,
			boolInt(normalized.AutoDeploy), boolInt(normalized.NotifyFailure),
			normalized.CreatedAt, normalized.UpdatedAt); err != nil {
			return DeployProject{}, fmt.Errorf("save deploy project: %w", err)
		}
		return s.GetDeployProject(ctx, normalized.ID)
	}
	normalized.UpdatedAt = now
	res, err := s.db.ExecContext(ctx, `UPDATE deploy_projects SET
		server_id = ?, name = ?, source = ?, stack = ?, repository = ?, branch = ?,
		zip_path = ?, zip_name = ?, zip_size = ?, is_private = ?, mode = ?, target_path = ?,
		root_folder = ?, before_script = ?, after_script = ?, health_check_url = ?,
		keep_releases = ?, environment = ?, timeout_secs = ?, services_json = ?, template = ?,
		auto_deploy = ?, notify_failure = ?, updated_at = ? WHERE id = ?`,
		normalized.ServerID, normalized.Name, normalized.Source, normalized.Stack,
		normalized.Repository, normalized.Branch, normalized.ZipPath, normalized.ZipName,
		normalized.ZipSize, boolInt(normalized.Private), normalized.Mode, normalized.TargetPath,
		normalized.RootFolder, normalized.BeforeScript, normalized.AfterScript,
		normalized.HealthCheckURL, normalized.KeepReleases, normalized.Environment,
		normalized.TimeoutSecs, encodeServices(normalized.Services), normalized.Template,
		boolInt(normalized.AutoDeploy), boolInt(normalized.NotifyFailure), normalized.UpdatedAt,
		normalized.ID)
	if err != nil {
		return DeployProject{}, fmt.Errorf("save deploy project: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return DeployProject{}, errors.New("deploy project not found")
	}
	return s.GetDeployProject(ctx, normalized.ID)
}

func (s *Service) DeleteDeployProject(ctx context.Context, id string, deleteServerFiles bool) error {
	project, err := s.GetDeployProject(ctx, id)
	if err != nil {
		return err
	}
	if deleteServerFiles {
		if s.remote == nil {
			return errors.New("remote service is unavailable")
		}
		base := deployBasePath(project.TargetPath, project.RootFolder)
		result, err := s.remote.Exec(ctx, project.ServerID, "rm -rf -- "+shQuote(base))
		if err != nil {
			return fmt.Errorf("delete server files: %w", err)
		}
		if result.ExitCode != 0 {
			return fmt.Errorf("delete server files failed: %s", strings.TrimSpace(result.Output))
		}
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM deploy_projects WHERE id = ?`, project.ID); err != nil {
		return err
	}
	return nil
}

func (s *Service) DeployHistory(ctx context.Context, projectID string, limit, offset int) ([]Deployment, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+smoothDeploymentColumns+` FROM deployments
		WHERE project_id = ? ORDER BY created_at DESC LIMIT ? OFFSET ?`, strings.TrimSpace(projectID), limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Deployment{}
	for rows.Next() {
		d, err := scanSmoothDeployment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

var stackScriptSuggestions = map[string]DeployScriptSuggestion{
	"laravel": {
		Stack:  "laravel",
		Before: "composer install --no-dev --prefer-dist --optimize-autoloader --no-interaction\nphp artisan migrate --force",
		After:  "php artisan config:cache\nphp artisan route:cache\nphp artisan view:cache\nphp artisan queue:restart 2>/dev/null || true",
	},
	"nextjs": {
		Stack:  "nextjs",
		Before: "if [ -f package-lock.json ]; then npm ci; else npm install; fi\nnpm run build",
		After:  "pm2 reload \"$APP_NAME\" --update-env 2>/dev/null || true",
	},
	"wordpress": {
		Stack:  "wordpress",
		Before: "wp core update-db --allow-root 2>/dev/null || true\nchmod -R u+rwX wp-content 2>/dev/null || true",
		After:  "",
	},
	"go": {
		Stack:  "go",
		Before: "go build -o bin/app .",
		After:  "",
	},
	"rust": {
		Stack:  "rust",
		Before: "cargo build --release",
		After:  "",
	},
	"rails": {
		Stack:  "rails",
		Before: "bundle install\nRAILS_ENV=production bundle exec rails assets:precompile\nRAILS_ENV=production bundle exec rails db:migrate",
		After:  "",
	},
	"spring": {
		Stack:  "spring",
		Before: "./mvnw -q -DskipTests package || gradle bootJar -x test",
		After:  "",
	},
	"dotnet": {
		Stack:  "dotnet",
		Before: "dotnet publish -c Release -o publish",
		After:  "",
	},
	"node": {
		Stack:  "node",
		Before: "if [ -f package-lock.json ]; then npm ci; else npm install; fi\nnpm run build --if-present",
		After:  "pm2 reload \"$APP_NAME\" --update-env 2>/dev/null || true",
	},
	"python": {
		Stack:  "python",
		Before: "python3 -m venv .venv\n. .venv/bin/activate\npython -m pip install --upgrade pip\nif [ -f requirements.txt ]; then pip install -r requirements.txt; fi\nif [ -f manage.py ]; then python manage.py migrate --noinput; fi",
		After:  "",
	},
	"php": {
		Stack:  "php",
		Before: "if [ -f composer.json ]; then composer install --no-dev --optimize-autoloader --no-interaction; fi",
		After:  "",
	},
	"static": {
		Stack:  "static",
		Before: "if [ -f package.json ]; then npm ci && npm run build --if-present; fi",
		After:  "",
	},
}

func (s *Service) DeployScriptSuggestion(stack string) (DeployScriptSuggestion, error) {
	spec, ok := stackSpec(strings.TrimSpace(stack))
	if !ok {
		return DeployScriptSuggestion{}, errors.New("choose a supported stack")
	}
	if suggestion, ok := stackScriptSuggestions[spec.ID]; ok {
		return suggestion, nil
	}
	return DeployScriptSuggestion{Stack: spec.ID, Before: stackTemplateCommands[spec.ID]}, nil
}
