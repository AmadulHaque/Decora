package deploy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

const maxJobLog = 200000

// SetEventSink registers the Wails event emitter used for live deploy progress
// (event "deploy:progress"). The event payload is the full DeployJob snapshot.
func (s *Service) SetEventSink(sink func(event string, payload any)) {
	s.jobMu.Lock()
	s.eventSink = sink
	s.jobMu.Unlock()
}

func cloneDeployJob(job DeployJob) DeployJob {
	out := job
	out.Steps = append([]DeployStep(nil), job.Steps...)
	return out
}

func (s *Service) emitJob(job DeployJob) {
	s.jobMu.Lock()
	sink := s.eventSink
	s.jobMu.Unlock()
	if sink != nil {
		sink("deploy:progress", cloneDeployJob(job))
	}
}

func (s *Service) mutateJob(id string, fn func(*DeployJob)) {
	s.jobMu.Lock()
	job := s.jobs[id]
	if job == nil {
		s.jobMu.Unlock()
		return
	}
	fn(job)
	clone := cloneDeployJob(*job)
	sink := s.eventSink
	s.jobMu.Unlock()
	if sink != nil {
		sink("deploy:progress", clone)
	}
}

func capLog(text string) string {
	if len(text) <= maxJobLog {
		return text
	}
	return text[len(text)-maxJobLog:]
}

func (s *Service) appendJobLog(id string, stepIndex int, line string) {
	s.mutateJob(id, func(job *DeployJob) {
		entry := line + "\n"
		job.Log = capLog(job.Log + entry)
		if stepIndex >= 0 && stepIndex < len(job.Steps) {
			job.Steps[stepIndex].Log = capLog(job.Steps[stepIndex].Log + entry)
		}
	})
}

func buildDeploySteps(project DeployProject) []DeployStep {
	steps := []DeployStep{}
	add := func(id, name string) {
		steps = append(steps, DeployStep{ID: id, Name: name, Status: "waiting"})
	}
	for _, svc := range project.Services {
		if svc.Mode == "create" {
			add("services", "Preparing services")
			break
		}
	}
	add("code", "Getting the code")
	add("prepare", "Preparing the new version")
	if strings.TrimSpace(project.BeforeScript) != "" {
		add("before", "Running Before script")
	}
	add("build", "Building")
	if strings.TrimSpace(project.AfterScript) != "" {
		add("after", "Running After script")
	}
	if project.Stack == "python" {
		if project.Mode == "managed" {
			add("switch", "Switching to the new version")
		}
		add("serve", "Starting the Python app")
		if strings.TrimSpace(project.HealthCheckURL) != "" {
			add("health", "Checking the site is up")
		}
		return steps
	}
	if project.Stack != "docker" {
		if strings.TrimSpace(project.HealthCheckURL) != "" {
			add("health", "Checking the site is up")
		}
		if project.Mode == "managed" {
			add("switch", "Switching to the new version")
		}
	} else {
		add("docker", "Starting Docker containers")
		if strings.TrimSpace(project.HealthCheckURL) != "" {
			add("health", "Checking the site is up")
		}
		if project.Mode == "managed" {
			add("switch", "Switching to the new version")
		}
	}
	return steps
}

func (s *Service) insertSmoothDeployment(ctx context.Context, d *Deployment) error {
	stepsJSON, _ := json.Marshal(d.Steps)
	if len(d.Steps) == 0 {
		stepsJSON = []byte("[]")
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO deployments
		(id, server_id, project_id, source, stack, mode, target_path, root_folder, repository,
		 branch, before_script, after_script, health_check_url, keep_releases, environment,
		 status, message, release, output, steps_json, duration_ms, source_detail, trigger_kind,
		 site_url, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		d.ID, d.ServerID, d.ProjectID, d.Source, d.Stack, d.Mode, d.TargetPath, d.RootFolder,
		d.Repository, d.Branch, d.BeforeScript, d.AfterScript, d.HealthCheckURL, d.KeepReleases,
		d.Environment, d.Status, d.Message, d.Release, d.Output, string(stepsJSON), d.DurationMs,
		d.SourceDetail, d.Trigger, d.SiteURL, d.CreatedAt, d.UpdatedAt)
	return err
}

func (s *Service) updateSmoothDeployment(ctx context.Context, d *Deployment) error {
	stepsJSON, _ := json.Marshal(d.Steps)
	if len(d.Steps) == 0 {
		stepsJSON = []byte("[]")
	}
	_, err := s.db.ExecContext(ctx, `UPDATE deployments SET
		status = ?, message = ?, release = ?, output = ?, steps_json = ?, duration_ms = ?,
		site_url = ?, updated_at = ? WHERE id = ?`,
		d.Status, d.Message, d.Release, d.Output, string(stepsJSON), d.DurationMs, d.SiteURL,
		d.UpdatedAt, d.ID)
	return err
}

func (s *Service) recordSmoothRelease(ctx context.Context, d *Deployment) {
	if d.Mode != "managed" || d.Release == "" {
		return
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return
	}
	defer tx.Rollback()
	_, _ = tx.ExecContext(ctx, `UPDATE deploy_releases SET active = 0
		WHERE server_id = ? AND target_path = ? AND root_folder = ?`,
		d.ServerID, d.TargetPath, d.RootFolder)
	_, _ = tx.ExecContext(ctx, `INSERT INTO deploy_releases
		(id, server_id, target_path, root_folder, release, active, created_at)
		VALUES (?, ?, ?, ?, ?, 1, ?)
		ON CONFLICT(server_id, target_path, root_folder, release)
		DO UPDATE SET active = 1, created_at = excluded.created_at`,
		uuid.NewString(), d.ServerID, d.TargetPath, d.RootFolder, d.Release, d.CreatedAt)
	_ = tx.Commit()
}

// RecoverInterrupted marks deployments that were still running when the app
// closed as interrupted and clears stale in-memory locks.
func (s *Service) RecoverInterrupted(ctx context.Context) error {
	now := s.timestamp()
	if _, err := s.db.ExecContext(ctx, `UPDATE deployments
		SET status = 'interrupted',
		    message = 'Deployment was interrupted when Decora closed. Press Try again.',
		    updated_at = ?
		WHERE status = 'running'`, now); err != nil {
		return err
	}
	s.jobMu.Lock()
	s.active = map[string]string{}
	for id, job := range s.jobs {
		if job.Status == "running" {
			job.Status = "interrupted"
			job.Message = "Deployment was interrupted when Decora closed. Press Try again."
			for i := range job.Steps {
				if job.Steps[i].Status == "running" {
					job.Steps[i].Status = "failed"
					job.Steps[i].Message = "Interrupted when Decora closed."
				}
			}
			delete(s.jobs, id)
		}
	}
	s.jobMu.Unlock()
	return nil
}

// ActiveDeployJob returns the running job for a server, if any.
func (s *Service) ActiveDeployJob(ctx context.Context, serverID string) (*DeployJob, error) {
	s.jobMu.Lock()
	defer s.jobMu.Unlock()
	for _, id := range s.active {
		job := s.jobs[id]
		if job != nil && job.ServerID == serverID && job.Status == "running" {
			clone := cloneDeployJob(*job)
			return &clone, nil
		}
	}
	return nil, nil
}

// DeployJob returns a job snapshot by id, including jobs recovered from the DB.
func (s *Service) DeployJob(ctx context.Context, id string) (DeployJob, error) {
	s.jobMu.Lock()
	if job := s.jobs[id]; job != nil {
		clone := cloneDeployJob(*job)
		s.jobMu.Unlock()
		return clone, nil
	}
	s.jobMu.Unlock()
	d, err := s.getDeployment(ctx, id)
	if err != nil {
		return DeployJob{}, err
	}
	if d == nil {
		return DeployJob{}, errors.New("deployment not found")
	}
	return jobFromDeployment(*d), nil
}

func jobFromDeployment(d Deployment) DeployJob {
	projectName := d.RootFolder
	if d.ProjectID != "" {
		// project name is optional for recovered jobs
	}
	return DeployJob{
		ID: d.ID, ProjectID: d.ProjectID, ProjectName: projectName, ServerID: d.ServerID,
		Stack: d.Stack, Status: d.Status, Message: d.Message, Release: d.Release,
		SiteURL: d.SiteURL, Steps: d.Steps, Log: d.Output, StartedAt: d.CreatedAt,
		DurationMs: d.DurationMs,
	}
}

func (s *Service) StartDeploy(ctx context.Context, project DeployProject) (DeployJob, error) {
	normalized, err := normalizeProject(project)
	if err != nil {
		return DeployJob{}, err
	}
	if err := validateProjectForStart(normalized); err != nil {
		return DeployJob{}, err
	}
	if err := s.validateExistingServicesForStart(ctx, normalized); err != nil {
		return DeployJob{}, err
	}
	saved, err := s.SaveDeployProject(ctx, normalized)
	if err != nil {
		return DeployJob{}, err
	}
	return s.startDeployForProject(ctx, saved)
}

func (s *Service) RedeployProject(ctx context.Context, projectID string) (DeployJob, error) {
	project, err := s.GetDeployProject(ctx, projectID)
	if err != nil {
		return DeployJob{}, err
	}
	if err := validateProjectForStart(project); err != nil {
		return DeployJob{}, err
	}
	if err := s.validateExistingServicesForStart(ctx, project); err != nil {
		return DeployJob{}, err
	}
	return s.startDeployForProject(ctx, project)
}

func (s *Service) startDeployForProject(ctx context.Context, project DeployProject) (DeployJob, error) {
	if project.Stack == "python" && s.remote != nil {
		pre, err := s.Preflight(ctx, project.ServerID, project)
		if err != nil {
			return DeployJob{}, fmt.Errorf("could not check Python prerequisites: %w", err)
		}
		if len(pre.Missing) > 0 {
			return DeployJob{}, errors.New("Missing prerequisites: " + strings.Join(pre.Missing, " "))
		}
	}
	s.jobMu.Lock()
	if existingID := s.active[project.ID]; existingID != "" {
		if existing := s.jobs[existingID]; existing != nil {
			clone := cloneDeployJob(*existing)
			clone.AlreadyRunning = true
			clone.Message = "A deploy is already running for this project"
			s.jobMu.Unlock()
			return clone, nil
		}
	}
	if s.remote == nil {
		s.jobMu.Unlock()
		return DeployJob{}, errors.New("remote service is unavailable")
	}
	now := s.timestamp()
	steps := buildDeploySteps(project)
	releaseID := ""
	if project.Mode == "managed" {
		releaseID = s.now().UTC().Format("20060102-150405") + "-" + randomSuffix(2)
	}
	detail := project.Repository + "@" + project.Branch
	if project.Source == "zip" {
		detail = project.ZipName
		if detail == "" {
			detail = "local zip"
		}
	}
	d := &Deployment{
		ID: uuid.NewString(), ServerID: project.ServerID, ProjectID: project.ID,
		Source: project.Source, SourceDetail: detail, Trigger: "manual", Stack: project.Stack,
		Mode: project.Mode, TargetPath: project.TargetPath, RootFolder: project.RootFolder,
		Repository: project.Repository, Branch: project.Branch, BeforeScript: project.BeforeScript,
		AfterScript: project.AfterScript, HealthCheckURL: project.HealthCheckURL,
		KeepReleases: project.KeepReleases, Environment: project.Environment,
		Status: "running", Message: "Starting deployment…", Release: releaseID,
		Steps: steps, CreatedAt: now, UpdatedAt: now,
	}
	if err := s.insertSmoothDeployment(ctx, d); err != nil {
		s.jobMu.Unlock()
		return DeployJob{}, fmt.Errorf("start deployment record: %w", err)
	}
	job := &DeployJob{
		ID: d.ID, ProjectID: project.ID, ProjectName: project.Name, ServerID: project.ServerID,
		Stack: project.Stack, SourceDetail: detail, Status: "running", Message: "Starting deployment…",
		Release: releaseID, Steps: steps, StartedAt: now,
	}
	s.jobs[job.ID] = job
	s.active[project.ID] = job.ID
	clone := cloneDeployJob(*job)
	sink := s.eventSink
	s.jobMu.Unlock()
	if sink != nil {
		sink("deploy:progress", clone)
	}
	go s.runDeployJob(job.ID, project, d)
	return clone, nil
}

type deployRun struct {
	svc         *Service
	jobID       string
	project     DeployProject
	deployment  *Deployment
	serverID    string
	base        string
	tmpDir      string
	releaseID   string
	releaseDir  string
	workDir     string
	beforeDir   string
	archiveRoot string
	timeoutSecs int
	secrets     []string
	env         preparedServices
	switched    bool
}

func (r *deployRun) log(line string) {
	line = scrubSecrets(line, r.secrets)
	r.svc.appendJobLog(r.jobID, -1, line)
}

func (r *deployRun) logStep(stepIndex int, line string) {
	line = scrubSecrets(line, r.secrets)
	r.svc.appendJobLog(r.jobID, stepIndex, line)
}

func (r *deployRun) logLines(stepIndex int, text string) {
	for _, line := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		if line != "" {
			r.logStep(stepIndex, line)
		}
	}
}

func (r *deployRun) setStepRunning(stepIndex int) {
	r.svc.mutateJob(r.jobID, func(job *DeployJob) {
		step := &job.Steps[stepIndex]
		step.Status = "running"
		step.StartedAt = r.svc.timestamp()
		job.Message = step.Name + "…"
	})
}

func (r *deployRun) setStepDone(stepIndex int, durationMs int64) {
	r.svc.mutateJob(r.jobID, func(job *DeployJob) {
		step := &job.Steps[stepIndex]
		step.Status = "done"
		step.DurationMs = durationMs
	})
}

func (r *deployRun) uploadScript(name, content string) (string, error) {
	path := r.tmpDir + "/" + name + ".sh"
	if err := r.svc.remote.WriteDeployFile(context.Background(), r.serverID, path, []byte(content)); err != nil {
		return "", err
	}
	return path, nil
}

func (r *deployRun) runRemoteScript(stepIndex int, name, script string, timeoutSecs int) (string, int, error) {
	path, err := r.uploadScript(name, script)
	if err != nil {
		return "", -1, err
	}
	command := "if command -v timeout >/dev/null 2>&1; then timeout " + fmt.Sprintf("%d", timeoutSecs) +
		" bash " + shQuote(path) + "; else bash " + shQuote(path) + "; fi"
	return r.svc.remote.RunStream(context.Background(), r.serverID, command, func(line string) {
		r.logStep(stepIndex, line)
	})
}

func (r *deployRun) runRemoteCommand(stepIndex int, command string) (string, int, error) {
	return r.svc.remote.RunStream(context.Background(), r.serverID, command, func(line string) {
		r.logStep(stepIndex, line)
	})
}

func timeoutReason(label string, secs int) string {
	return fmt.Sprintf("The %s took longer than %d minutes and was stopped.", label, secs/60)
}

func (s *Service) runDeployJob(jobID string, project DeployProject, d *Deployment) {
	now := s.now()
	releaseID := d.Release
	base := deployBasePath(project.TargetPath, project.RootFolder)
	tmpDir := "/tmp/decora-deploy-" + strings.ReplaceAll(d.ID, "-", "")
	run := &deployRun{
		svc: s, jobID: jobID, project: project, deployment: d, serverID: project.ServerID,
		base: base, tmpDir: tmpDir, releaseID: releaseID, timeoutSecs: project.TimeoutSecs,
	}
	defer func() {
		if s.remote != nil {
			cleanupCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			_ = s.remote.RemoveDeployDir(cleanupCtx, project.ServerID, tmpDir)
		}
	}()

	steps := d.Steps
	for i := range steps {
		step := steps[i]
		started := time.Now()
		run.setStepRunning(i)
		var err error
		switch step.ID {
		case "services":
			run.env, err = s.prepareServicesStep(context.Background(), project.ServerID, project, base, func(line string) {
				run.logStep(i, line)
			})
			run.secrets = append(run.secrets, run.env.Secrets...)
		case "code":
			err = run.getCode(i)
		case "prepare":
			err = run.prepareVersion(i)
		case "before":
			err = run.runBefore(i)
		case "build":
			err = run.runBuild(i)
		case "after":
			err = run.runAfter(i)
		case "health":
			err = run.runHealth(i)
		case "docker":
			err = run.dockerStart(i)
		case "serve":
			err = run.pythonServe(i)
		case "switch":
			err = run.runSwitch(i)
		}
		duration := time.Since(started).Milliseconds()
		if err != nil {
			message := err.Error()
			if message == "" {
				message = "The deployment step failed."
			}
			s.failDeployment(run, i, message, duration)
			run.logStep(i, "ERROR: "+message)
			return
		}
		if step.ID == "switch" {
			run.switched = true
		}
		run.setStepDone(i, duration)
	}

	s.completeDeployment(run, time.Since(now).Milliseconds())
}

func (s *Service) failDeployment(run *deployRun, failedStep int, message string, duration int64) {
	// Never leave a half-built release live; the current symlink is untouched.
	if run.project.Mode == "managed" && run.releaseDir != "" && s.remote != nil {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if run.project.Stack == "python" && run.switched {
			serviceName := pythonServiceName(run.project.RootFolder)
			restore := deploySudoPreamble +
				"if [ -f " + shQuote(pythonPrevTargetFile(run.base)) + " ]; then\n" +
				"  PREV=$(cat " + shQuote(pythonPrevTargetFile(run.base)) + " 2>/dev/null)\n" +
				"  if [ -n \"$PREV\" ] && [ -e " + shQuote(run.base) + "/\"$PREV\" ]; then\n" +
				"    $SUDO ln -sfn \"$PREV\" " + shQuote(run.base+"/current") + "\n" +
				"    $SUDO systemctl restart " + shQuote(serviceName) + " >/dev/null 2>&1 || true\n" +
				"    echo \"Previous release restored\"\n" +
				"  else\n" +
				"    $SUDO systemctl stop " + shQuote(serviceName) + " >/dev/null 2>&1 || true\n" +
				"  fi\n" +
				"else\n" +
				"  $SUDO systemctl stop " + shQuote(serviceName) + " >/dev/null 2>&1 || true\n" +
				"fi\n"
			_, _ = s.remote.Exec(cleanupCtx, run.serverID, restore)
		}
		_, _ = s.remote.Exec(cleanupCtx, run.serverID, "rm -rf -- "+shQuote(run.releaseDir))
	}
	total := time.Since(parseTimeOrDefault(run.deployment.CreatedAt, s.now())).Milliseconds()
	s.mutateJob(run.jobID, func(job *DeployJob) {
		if failedStep >= 0 && failedStep < len(job.Steps) {
			step := &job.Steps[failedStep]
			step.Status = "failed"
			step.Message = message
			step.DurationMs = duration
		}
		for i := failedStep + 1; i < len(job.Steps); i++ {
			if job.Steps[i].Status == "waiting" {
				job.Steps[i].Status = "skipped"
				job.Steps[i].Message = "Not run because an earlier step failed."
			}
		}
		job.Status = "failed"
		job.Message = message
		job.DurationMs = total
		run.deployment.Status = "failed"
		run.deployment.Message = message
		run.deployment.DurationMs = total
		run.deployment.Steps = append([]DeployStep(nil), job.Steps...)
		run.deployment.Output = job.Log
		run.deployment.UpdatedAt = s.timestamp()
	})
	s.jobMu.Lock()
	job := s.jobs[run.jobID]
	if job != nil {
		run.deployment.Steps = append([]DeployStep(nil), job.Steps...)
		run.deployment.Output = job.Log
	}
	if s.active[run.project.ID] == run.jobID {
		delete(s.active, run.project.ID)
	}
	run.deployment.DurationMs = total
	run.deployment.UpdatedAt = s.timestamp()
	s.jobMu.Unlock()
	ctx := context.Background()
	_ = s.updateSmoothDeployment(ctx, run.deployment)
}

func parseTimeOrDefault(value string, fallback time.Time) time.Time {
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return fallback
	}
	return parsed
}

func (s *Service) completeDeployment(run *deployRun, durationMs int64) {
	siteURL := run.deployment.SiteURL
	if siteURL == "" {
		siteURL = run.project.HealthCheckURL
	}
	if siteURL == "" {
		if cfg, err := s.pythonRuntime(context.Background(), run.project.ID); err == nil && cfg != nil && strings.TrimSpace(cfg.URL) != "" {
			siteURL = cfg.URL
		}
	}
	if siteURL == "" {
		if access := s.getAccess(context.Background(), run.project.ID); strings.TrimSpace(access.URL) != "" {
			siteURL = access.URL
		}
	}
	if siteURL == "" {
		for _, svc := range run.project.Services {
			if svc.ID == "nginx" && svc.Domain != "" {
				siteURL = "https://" + svc.Domain
				break
			}
		}
	}
	if siteURL == "" {
		var host string
		_ = s.db.QueryRow(`SELECT host FROM servers WHERE id = ?`, run.serverID).Scan(&host)
		if host != "" {
			siteURL = "http://" + host
		}
	}
	message := "Deployed " + run.project.Name
	if run.project.Mode == "managed" && run.releaseID != "" {
		message = "Deployed release " + run.releaseID + " to " + run.base + "/current"
	}
	s.mutateJob(run.jobID, func(job *DeployJob) {
		job.Status = "success"
		job.Message = message
		job.SiteURL = siteURL
		job.DurationMs = durationMs
		run.deployment.Status = "success"
		run.deployment.Message = message
		run.deployment.SiteURL = siteURL
		run.deployment.DurationMs = durationMs
		run.deployment.Output = job.Log
		run.deployment.Steps = append([]DeployStep(nil), job.Steps...)
		run.deployment.UpdatedAt = s.timestamp()
	})
	s.jobMu.Lock()
	if job := s.jobs[run.jobID]; job != nil {
		run.deployment.Steps = append([]DeployStep(nil), job.Steps...)
		run.deployment.Output = job.Log
	}
	if s.active[run.project.ID] == run.jobID {
		delete(s.active, run.project.ID)
	}
	run.deployment.DurationMs = durationMs
	run.deployment.UpdatedAt = s.timestamp()
	s.jobMu.Unlock()
	ctx := context.Background()
	_ = s.updateSmoothDeployment(ctx, run.deployment)
	s.recordSmoothRelease(ctx, run.deployment)
	_, _ = s.db.ExecContext(ctx, `UPDATE deploy_projects SET updated_at = ? WHERE id = ?`,
		s.timestamp(), run.project.ID)
}

func (s *Service) validateExistingServicesForStart(ctx context.Context, project DeployProject) error {
	if s.remote == nil {
		return nil
	}
	for _, svc := range project.Services {
		if svc.Mode != "existing" {
			continue
		}
		status, err := s.TestDeployService(ctx, project.ServerID, svc)
		if err != nil {
			return fmt.Errorf("check the %s service before deploying: %w", svc.ID, err)
		}
		if status.Status != "ready" {
			return fmt.Errorf("%s service is not ready: %s", svc.ID, status.Message)
		}
	}
	return nil
}
