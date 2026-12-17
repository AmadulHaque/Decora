package deploy

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"decora/internal/remote"
	"decora/internal/settings"
)

type Service struct {
	db            *sql.DB
	remote        *remote.Service
	settings      *settings.Service
	secrets       SecretStore
	now           func() time.Time
	githubBaseURL string
	httpClient    *http.Client

	jobMu     sync.Mutex
	jobs      map[string]*DeployJob
	active    map[string]string
	eventSink func(event string, payload any)
}

func NewWithKeyring(db *sql.DB, remoteSvc *remote.Service, settingsSvc *settings.Service) *Service {
	return New(db, remoteSvc, settingsSvc, keyringStore{})
}

func New(db *sql.DB, remoteSvc *remote.Service, settingsSvc *settings.Service, secrets SecretStore) *Service {
	if secrets == nil {
		secrets = keyringStore{}
	}
	return &Service{
		db: db, remote: remoteSvc, settings: settingsSvc, secrets: secrets, now: time.Now,
		jobs: map[string]*DeployJob{}, active: map[string]string{},
	}
}

func (s *Service) timestamp() string {
	return s.now().UTC().Format(time.RFC3339)
}

func randomSuffix(bytes int) string {
	buf := make([]byte, bytes)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano()%1000000)
	}
	return hex.EncodeToString(buf)
}

func outputForStorage(output string) string {
	if len(output) > 20000 {
		return output[:20000] + "\n…"
	}
	return output
}

func resultMessage(output string, exitCode int, fallback string) string {
	trimmed := strings.TrimSpace(output)
	if trimmed == "" {
		if exitCode != 0 {
			return fmt.Sprintf("%s (exit code %d)", fallback, exitCode)
		}
		return fallback
	}
	lines := strings.Split(trimmed, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if line != "" {
			if len(line) > 300 {
				line = line[:300]
			}
			return line
		}
	}
	return fallback
}

func (s *Service) DeployStatus(ctx context.Context, serverID string) (DeployStatus, error) {
	serverID = strings.TrimSpace(serverID)
	if serverID == "" {
		return DeployStatus{}, errors.New("missing server")
	}
	deployments, err := s.listDeployments(ctx, serverID)
	if err != nil {
		return DeployStatus{}, err
	}
	releases, err := s.listReleases(ctx, serverID)
	if err != nil {
		return DeployStatus{}, err
	}
	github, err := s.GitHubStatus(ctx)
	if err != nil {
		return DeployStatus{}, err
	}
	return DeployStatus{
		Deployments: deployments,
		Releases:    releases,
		GitHub:      github,
		Stacks:      Stacks,
	}, nil
}

func (s *Service) listDeployments(ctx context.Context, serverID string) ([]Deployment, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, server_id, source, stack, mode, target_path, root_folder,
		repository, branch, before_script, after_script, health_check_url, keep_releases, environment,
		status, message, release, output, created_at, updated_at
		FROM deployments WHERE server_id = ? ORDER BY created_at DESC LIMIT 30`, serverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Deployment{}
	for rows.Next() {
		var d Deployment
		if err := rows.Scan(&d.ID, &d.ServerID, &d.Source, &d.Stack, &d.Mode, &d.TargetPath,
			&d.RootFolder, &d.Repository, &d.Branch, &d.BeforeScript, &d.AfterScript,
			&d.HealthCheckURL, &d.KeepReleases, &d.Environment, &d.Status, &d.Message,
			&d.Release, &d.Output, &d.CreatedAt, &d.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Service) listReleases(ctx context.Context, serverID string) ([]DeployRelease, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, server_id, target_path, root_folder, release, active, created_at
		FROM deploy_releases WHERE server_id = ? ORDER BY created_at DESC LIMIT 100`, serverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DeployRelease{}
	for rows.Next() {
		var r DeployRelease
		var active int
		if err := rows.Scan(&r.ID, &r.ServerID, &r.TargetPath, &r.RootFolder, &r.Release, &active, &r.CreatedAt); err != nil {
			return nil, err
		}
		r.Active = active == 1
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Service) insertDeployment(ctx context.Context, d *Deployment) error {
	now := s.timestamp()
	d.CreatedAt = now
	d.UpdatedAt = now
	_, err := s.db.ExecContext(ctx, `INSERT INTO deployments
		(id, server_id, source, stack, mode, target_path, root_folder, repository, branch,
		 before_script, after_script, health_check_url, keep_releases, environment, status,
		 message, release, output, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		d.ID, d.ServerID, d.Source, d.Stack, d.Mode, d.TargetPath, d.RootFolder, d.Repository,
		d.Branch, d.BeforeScript, d.AfterScript, d.HealthCheckURL, d.KeepReleases,
		d.Environment, d.Status, d.Message, d.Release, d.Output, d.CreatedAt, d.UpdatedAt)
	return err
}

func (s *Service) finishDeployment(ctx context.Context, d *Deployment) error {
	d.UpdatedAt = s.timestamp()
	_, err := s.db.ExecContext(ctx, `UPDATE deployments SET status = ?, message = ?, release = ?,
		output = ?, updated_at = ? WHERE id = ?`,
		d.Status, d.Message, d.Release, d.Output, d.UpdatedAt, d.ID)
	return err
}

func (s *Service) recordManagedRelease(ctx context.Context, d *Deployment) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE deploy_releases SET active = 0
		WHERE server_id = ? AND target_path = ? AND root_folder = ?`,
		d.ServerID, d.TargetPath, d.RootFolder); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO deploy_releases
		(id, server_id, target_path, root_folder, release, active, created_at)
		VALUES (?, ?, ?, ?, ?, 1, ?)
		ON CONFLICT(server_id, target_path, root_folder, release)
		DO UPDATE SET active = 1, created_at = excluded.created_at`,
		uuid.NewString(), d.ServerID, d.TargetPath, d.RootFolder, d.Release, s.timestamp()); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) DeployZip(ctx context.Context, serverID string, in DeployZipInput) (DeployResult, error) {
	serverID = strings.TrimSpace(serverID)
	if serverID == "" {
		return DeployResult{}, errors.New("missing server")
	}
	in, err := normalizeZipInput(in)
	if err != nil {
		return DeployResult{}, err
	}
	if s.remote == nil {
		return DeployResult{}, errors.New("remote service is unavailable")
	}
	scan, err := ScanZip(in.SourcePath)
	if err != nil {
		return DeployResult{}, err
	}
	deployID := uuid.NewString()
	releaseID := ""
	if in.Mode == "managed" {
		releaseID = s.now().UTC().Format("20060102-150405") + "-" + randomSuffix(2)
	}
	d := &Deployment{
		ID:             deployID,
		ServerID:       serverID,
		Source:         "zip",
		Stack:          in.Stack,
		Mode:           in.Mode,
		TargetPath:     in.TargetPath,
		RootFolder:     in.RootFolder,
		BeforeScript:   in.BeforeScript,
		AfterScript:    in.AfterScript,
		HealthCheckURL: in.HealthCheckURL,
		KeepReleases:   in.KeepReleases,
		Environment:    DeployEnvironment,
		Status:         "running",
		Message:        "Uploading archive…",
		Release:        releaseID,
	}
	if err := s.insertDeployment(ctx, d); err != nil {
		return DeployResult{}, err
	}
	tmpDir := "/tmp/decora-deploy-" + strings.ReplaceAll(deployID, "-", "")
	archivePath := tmpDir + "/archive.zip"
	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = s.remote.RemoveDeployDir(cleanupCtx, serverID, tmpDir)
	}()
	fail := func(message, output string, code int) (DeployResult, error) {
		d.Status = "failed"
		d.Message = message
		d.Output = outputForStorage(output)
		_ = s.finishDeployment(context.Background(), d)
		return DeployResult{
			Success:    false,
			Message:    message,
			Output:     d.Output,
			ExitCode:   code,
			Release:    d.Release,
			Deployment: d,
		}, nil
	}
	if err := s.remote.UploadDeployArchive(ctx, serverID, in.SourcePath, archivePath); err != nil {
		return fail(err.Error(), "", -1)
	}
	if strings.TrimSpace(in.BeforeScript) != "" {
		if err := s.remote.WriteDeployFile(ctx, serverID, tmpDir+"/before.sh", []byte(in.BeforeScript)); err != nil {
			return fail("Could not upload Before deploy script: "+err.Error(), "", -1)
		}
	}
	if strings.TrimSpace(in.AfterScript) != "" {
		if err := s.remote.WriteDeployFile(ctx, serverID, tmpDir+"/after.sh", []byte(in.AfterScript)); err != nil {
			return fail("Could not upload After deploy script: "+err.Error(), "", -1)
		}
	}
	script := BuildZipDeployScript(in, deployID, releaseID, tmpDir, archivePath, scan.ArchiveRoot)
	if err := s.remote.WriteDeployFile(ctx, serverID, tmpDir+"/main.sh", []byte(script)); err != nil {
		return fail("Could not upload deploy runner: "+err.Error(), "", -1)
	}
	runCtx, cancel := context.WithTimeout(ctx, 6*time.Minute)
	defer cancel()
	output, code, runErr := s.remote.RunDeployScript(runCtx, serverID, tmpDir+"/main.sh")
	if runErr != nil {
		return fail(runErr.Error(), output, code)
	}
	if code != 0 {
		message := resultMessage(output, code, "Deploy failed")
		return fail(message, output, code)
	}
	base := deployBasePath(in.TargetPath, in.RootFolder)
	message := "Deployed to " + base
	if in.Mode == "managed" {
		message = "Deployed release " + releaseID + " to " + base + "/current"
	}
	d.Status = "success"
	d.Message = message
	d.Output = outputForStorage(output)
	if err := s.finishDeployment(ctx, d); err != nil {
		return DeployResult{}, err
	}
	if in.Mode == "managed" {
		if err := s.recordManagedRelease(ctx, d); err != nil {
			return DeployResult{}, err
		}
	}
	return DeployResult{
		Success:    true,
		Message:    message,
		Output:     d.Output,
		ExitCode:   code,
		Release:    d.Release,
		Deployment: d,
	}, nil
}

func (s *Service) DeployRollback(ctx context.Context, serverID, targetPath, rootFolder, release string) (DeployResult, error) {
	serverID = strings.TrimSpace(serverID)
	if serverID == "" {
		return DeployResult{}, errors.New("missing server")
	}
	targetPath, err := normalizeTargetPath(targetPath)
	if err != nil {
		return DeployResult{}, err
	}
	rootFolder, err = normalizeRootFolder(rootFolder)
	if err != nil {
		return DeployResult{}, err
	}
	release = strings.TrimSpace(release)
	if !validReleaseID(release) {
		return DeployResult{}, errors.New("invalid release name")
	}
	var exists int
	err = s.db.QueryRowContext(ctx, `SELECT 1 FROM deploy_releases
		WHERE server_id = ? AND target_path = ? AND root_folder = ? AND release = ?`,
		serverID, targetPath, rootFolder, release).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return DeployResult{}, errors.New("release not found")
	}
	if err != nil {
		return DeployResult{}, err
	}
	var healthURL string
	_ = s.db.QueryRowContext(ctx, `SELECT COALESCE(health_check_url, '') FROM deployments
		WHERE server_id = ? AND target_path = ? AND root_folder = ?
		ORDER BY created_at DESC LIMIT 1`, serverID, targetPath, rootFolder).Scan(&healthURL)
	script := BuildRollbackScript(targetPath, rootFolder, release, healthURL)
	tmpDir := "/tmp/decora-deploy-rollback-" + strings.ReplaceAll(uuid.NewString(), "-", "")
	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = s.remote.RemoveDeployDir(cleanupCtx, serverID, tmpDir)
	}()
	if err := s.remote.WriteDeployFile(ctx, serverID, tmpDir+"/rollback.sh", []byte(script)); err != nil {
		return DeployResult{}, err
	}
	output, code, runErr := s.remote.RunDeployScript(ctx, serverID, tmpDir+"/rollback.sh")
	if runErr != nil {
		return DeployResult{Success: false, Message: runErr.Error(), Output: output, ExitCode: code, Release: release}, nil
	}
	if code != 0 {
		message := resultMessage(output, code, "Rollback failed")
		return DeployResult{Success: false, Message: message, Output: output, ExitCode: code, Release: release}, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err == nil {
		_, _ = tx.ExecContext(ctx, `UPDATE deploy_releases SET active = 0
			WHERE server_id = ? AND target_path = ? AND root_folder = ?`, serverID, targetPath, rootFolder)
		_, _ = tx.ExecContext(ctx, `UPDATE deploy_releases SET active = 1
			WHERE server_id = ? AND target_path = ? AND root_folder = ? AND release = ?`,
			serverID, targetPath, rootFolder, release)
		_ = tx.Commit()
	}
	message := "Rolled back to " + release
	if trimmed := resultMessage(output, 0, ""); trimmed != "" {
		message = trimmed
	}
	now := s.timestamp()
	var projectID, stackName string
	_ = s.db.QueryRowContext(ctx, `SELECT COALESCE(project_id,''), stack FROM deployments
		WHERE server_id = ? AND target_path = ? AND root_folder = ?
		ORDER BY created_at DESC LIMIT 1`, serverID, targetPath, rootFolder).Scan(&projectID, &stackName)
	if stackName == "" {
		stackName = "laravel"
	}
	record := &Deployment{
		ID: uuid.NewString(), ServerID: serverID, ProjectID: projectID, Source: "rollback",
		SourceDetail: release, Trigger: "manual", Stack: stackName, Mode: "managed",
		TargetPath: targetPath, RootFolder: rootFolder, Status: "rolled_back",
		Message: message, Release: release, Output: outputForStorage(output),
		Steps: []DeployStep{}, CreatedAt: now, UpdatedAt: now,
	}
	_ = s.insertSmoothDeployment(ctx, record)
	return DeployResult{Success: true, Message: message, Output: output, ExitCode: code, Release: release}, nil
}
