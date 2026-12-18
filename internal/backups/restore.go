package backups

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"decora/internal/apperr"
)

type Restore struct {
	ID                string `json:"id"`
	RunID             string `json:"runId"`
	RunFileName       string `json:"runFileName,omitempty"`
	JobID             string `json:"jobId,omitempty"`
	JobName           string `json:"jobName,omitempty"`
	TargetServerID    string `json:"targetServerId,omitempty"`
	TargetServerName  string `json:"targetServerName,omitempty"`
	TargetDatabase    string `json:"targetDatabase"`
	TargetEngine      string `json:"targetEngine,omitempty"`
	SafetyBackupRunID string `json:"safetyBackupRunId,omitempty"`
	Status            string `json:"status"`
	StartedAt         string `json:"startedAt"`
	FinishedAt        string `json:"finishedAt,omitempty"`
	ErrorMessage      string `json:"errorMessage,omitempty"`
	ErrorDetail       string `json:"errorDetail,omitempty"`
	Message           string `json:"message,omitempty"`
	Verified          bool   `json:"verified"`
}

type RestoreInput struct {
	TargetServerID   string `json:"targetServerId,omitempty"`
	TargetDatabaseID string `json:"targetDatabaseId,omitempty"`
	TargetDatabase   string `json:"targetDatabase,omitempty"`
	TargetEngine     string `json:"targetEngine,omitempty"`
	SafetyBackup     bool   `json:"safetyBackup"`
	Production       bool   `json:"production"`
	ConfirmName      string `json:"confirmName,omitempty"`
}

type targetSpec struct {
	ServerID   string
	ServerName string
	Engine     string
	Database   string
	Host       string
	Port       int
	Username   string
	Password   string
}

func (t targetSpec) source() engineSource {
	return engineSource{
		Engine: t.Engine, Database: t.Database, Host: t.Host,
		Port: t.Port, Username: t.Username, Password: t.Password,
	}
}

const restoreSelect = `SELECT rr.id, rr.run_id, COALESCE(br.local_path,''), COALESCE(br.remote_path,''),
	COALESCE(j.name,'Safety backup'), COALESCE(br.job_id,''),
	COALESCE(rr.target_server_id,''), COALESCE(ts.name,''),
	rr.target_database, rr.target_engine, COALESCE(rr.safety_backup_run_id,''),
	rr.status, rr.started_at, rr.finished_at, rr.error_message, rr.error_detail,
	rr.message, rr.verified
	FROM backup_restores rr
	JOIN backup_runs br ON br.id = rr.run_id
	LEFT JOIN backup_jobs j ON j.id = br.job_id
	LEFT JOIN servers ts ON ts.id = rr.target_server_id`

func scanRestore(row interface{ Scan(...any) error }) (Restore, error) {
	var r Restore
	var localPath, remotePath string
	var verified int
	err := row.Scan(&r.ID, &r.RunID, &localPath, &remotePath, &r.JobName, &r.JobID,
		&r.TargetServerID, &r.TargetServerName, &r.TargetDatabase, &r.TargetEngine,
		&r.SafetyBackupRunID, &r.Status, &r.StartedAt, &r.FinishedAt,
		&r.ErrorMessage, &r.ErrorDetail, &r.Message, &verified)
	if err != nil {
		return r, err
	}
	r.Verified = verified == 1
	if localPath != "" {
		r.RunFileName = filepath.Base(localPath)
	} else if remotePath != "" {
		r.RunFileName = filepath.Base(remotePath)
	}
	return r, nil
}

func (s *Service) GetRestore(ctx context.Context, id string) (Restore, error) {
	r, err := scanRestore(s.db.QueryRowContext(ctx, restoreSelect+` WHERE rr.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Restore{}, apperr.New("backup_restore_not_found", "restore record not found")
	}
	return r, err
}

func (s *Service) ListRestores(ctx context.Context, runID string) ([]Restore, error) {
	query := restoreSelect
	args := []any{}
	if strings.TrimSpace(runID) != "" {
		query += ` WHERE rr.run_id = ?`
		args = append(args, strings.TrimSpace(runID))
	}
	query += ` ORDER BY rr.started_at DESC, rr.id DESC`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Restore{}
	for rows.Next() {
		r, err := scanRestore(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Service) CancelRestore(ctx context.Context, id string) error {
	s.runMu.Lock()
	cancel, ok := s.restoreCancels[id]
	s.runMu.Unlock()
	if !ok {
		if _, err := s.GetRestore(ctx, id); err != nil {
			return err
		}
		return apperr.New("backup_restore_not_running", "this restore is not running")
	}
	cancel()
	return nil
}

// StartRestore validates the target, enforces the production typed
// confirmation, records the restore and runs it as a background job.
func (s *Service) StartRestore(ctx context.Context, runID string, input RestoreInput) (Restore, error) {
	run, err := s.GetRun(ctx, runID)
	if err != nil {
		return Restore{}, err
	}
	if run.DeletedAt != "" || run.Status != "success" || !run.Verified {
		return Restore{}, apperr.New("backup_restore_source_invalid", "only a verified successful backup can be restored")
	}
	var sourceJob *Job
	if run.JobID != "" {
		if job, err := s.GetJob(ctx, run.JobID); err == nil {
			sourceJob = &job
		}
	}
	target, production, err := s.resolveRestoreTarget(ctx, run, sourceJob, input)
	if err != nil {
		return Restore{}, err
	}
	if production && strings.TrimSpace(input.ConfirmName) != target.Database {
		return Restore{}, apperr.New(
			"backup_restore_confirm_required",
			fmt.Sprintf("type the database name %q to confirm the restore", target.Database),
		)
	}
	id := uuid.NewString()
	startedAt := s.now().UTC().Format(time.RFC3339)
	_, err = s.db.ExecContext(ctx, `INSERT INTO backup_restores
		(id, run_id, target_server_id, target_database, target_engine, status, started_at)
		VALUES (?, ?, ?, ?, ?, 'running', ?)`,
		id, run.ID, target.ServerID, target.Database, target.Engine, startedAt)
	if err != nil {
		return Restore{}, err
	}
	restore, err := s.GetRestore(ctx, id)
	if err != nil {
		return Restore{}, err
	}
	runCtx, cancel := context.WithCancel(context.Background())
	s.runMu.Lock()
	s.restoreCancels[id] = cancel
	s.runMu.Unlock()
	go s.executeRestore(runCtx, restore, run, sourceJob, target, input.SafetyBackup)
	return restore, nil
}

func (s *Service) resolveRestoreTarget(ctx context.Context, run Run, sourceJob *Job, input RestoreInput) (targetSpec, bool, error) {
	target := targetSpec{
		ServerID: strings.TrimSpace(input.TargetServerID),
		Database: strings.TrimSpace(input.TargetDatabase),
		Engine:   strings.ToLower(strings.TrimSpace(input.TargetEngine)),
	}
	if target.ServerID == "" && sourceJob != nil {
		target.ServerID = sourceJob.ServerID
	}
	if target.ServerID == "" {
		return target, false, apperr.New("backup_restore_target_required", "choose a target server")
	}
	var serverName string
	err := s.db.QueryRowContext(ctx, `SELECT name FROM servers WHERE id = ?`, target.ServerID).Scan(&serverName)
	if errors.Is(err, sql.ErrNoRows) {
		return target, false, apperr.New("backup_restore_target_server_not_found", "choose an existing target server")
	}
	if err != nil {
		return target, false, err
	}
	target.ServerName = serverName

	targetDBID := strings.TrimSpace(input.TargetDatabaseID)
	if targetDBID == "" && sourceJob != nil && sourceJob.DatabaseRef != nil &&
		(target.ServerID == "" || target.ServerID == sourceJob.ServerID) {
		targetDBID = sourceJob.DatabaseRef.DatabaseID
	}
	if targetDBID != "" {
		if s.dbCreds == nil {
			return target, false, apperr.New("backup_restore_target_database_not_found", "the target database connection was not found")
		}
		creds, err := s.dbCreds.Credentials(ctx, targetDBID)
		if err != nil {
			return target, false, apperr.New("backup_restore_target_database_not_found", "the target database connection was not found")
		}
		if strings.TrimSpace(creds.ServerID) != "" && creds.ServerID != target.ServerID {
			return target, false, apperr.New("backup_database_server_mismatch", "the target database connection belongs to another server")
		}
		if strings.TrimSpace(creds.Engine) != "" {
			target.Engine = strings.ToLower(strings.TrimSpace(creds.Engine))
		}
		if target.Database == "" {
			target.Database = strings.TrimSpace(creds.DatabaseName)
		}
		target.Host = strings.TrimSpace(creds.Host)
		target.Port = creds.Port
		target.Username = strings.TrimSpace(creds.Username)
		target.Password = creds.Password
	} else if sourceJob != nil && sourceJob.DatabaseRef != nil {
		src, err := s.resolveEngineSource(ctx, *sourceJob)
		if err != nil {
			var prob *backupProblem
			if errors.As(err, &prob) {
				return target, false, prob
			}
			return target, false, err
		}
		target.Engine = src.Engine
		target.Host = src.Host
		target.Port = src.Port
		target.Username = src.Username
		target.Password = src.Password
		if target.Database == "" {
			target.Database = sourceJob.DatabaseRef.Database
		}
	}
	switch target.Engine {
	case "postgresql", "mysql", "mongodb", "redis":
	case "sqlite":
		return target, false, apperr.New("backup_engine_unsupported", "SQLite cannot be restored over SSH.")
	default:
		return target, false, apperr.New("backup_engine_invalid", "the target engine must be postgresql, mysql, mongodb or redis")
	}
	target.Database = strings.TrimSpace(target.Database)
	if target.Database == "" {
		return target, false, apperr.New("backup_restore_target_database_required", "type the target database name")
	}
	if strings.ContainsAny(target.Database, "\r\n\x00") {
		return target, false, apperr.New("backup_restore_target_database_invalid", "the target database name contains invalid characters")
	}
	if target.Host == "" {
		target.Host = "127.0.0.1"
	}
	if target.Port == 0 {
		target.Port = defaultPort(target.Engine)
	}
	production := input.Production ||
		looksProduction(target.ServerName) ||
		looksProduction(target.Database)
	return target, production, nil
}

func looksProduction(value string) bool {
	lower := strings.ToLower(value)
	return strings.Contains(lower, "prod") || strings.Contains(lower, "production") ||
		strings.Contains(lower, "live")
}

func (s *Service) executeRestore(ctx context.Context, restore Restore, run Run, sourceJob *Job, target targetSpec, safety bool) {
	started := s.now()
	defer func() {
		s.runMu.Lock()
		delete(s.restoreCancels, restore.ID)
		s.runMu.Unlock()
	}()
	s.emitProgress(Progress{
		RestoreID: restore.ID, RunID: run.ID, JobID: run.JobID, ServerID: target.ServerID,
		Phase: "queued", Message: "Waiting for the target server",
	})
	release, err := s.acquireRunSlot(ctx, target.ServerID)
	if err != nil {
		if ctx.Err() != nil {
			s.cancelRestore(restore, started)
			return
		}
		s.failRestore(restore, started, "Restore could not start.", err.Error())
		return
	}
	defer release()

	if safety {
		s.emitProgress(Progress{
			RestoreID: restore.ID, RunID: run.ID, JobID: run.JobID, ServerID: target.ServerID,
			Phase: "safety", Message: "Taking a safety backup of the target",
		})
		safetyRun, err := s.runSafetyBackup(ctx, restore, target)
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil {
				s.cancelRestore(restore, started)
				return
			}
			plain := "Safety backup failed."
			detail := err.Error()
			var prob *backupProblem
			if errors.As(err, &prob) {
				plain = "Safety backup failed: " + prob.plain
				detail = prob.detail
			}
			s.failRestore(restore, started, plain, detail)
			return
		}
		restore.SafetyBackupRunID = safetyRun.ID
		_, _ = s.db.ExecContext(context.Background(), `UPDATE backup_restores
			SET safety_backup_run_id = ? WHERE id = ?`, safetyRun.ID, restore.ID)
	}

	localSource := ""
	cleanupTempDir := ""
	defer func() {
		if cleanupTempDir != "" {
			_ = os.RemoveAll(cleanupTempDir)
		}
	}()
	if run.LocalPath != "" {
		if _, statErr := os.Stat(run.LocalPath); statErr == nil {
			localSource = run.LocalPath
		}
	}
	if localSource == "" {
		tmpDir, err := os.MkdirTemp("", "decora-restore-src-")
		if err != nil {
			s.failRestore(restore, started, "Could not prepare a temporary folder for the restore.", err.Error())
			return
		}
		cleanupTempDir = tmpDir
		sourceName := run.FileName
		if sourceName == "" && run.RemotePath != "" {
			sourceName = filepath.Base(run.RemotePath)
		}
		if sourceName == "" {
			sourceName = "backup-" + run.ID
		}
		localSource = filepath.Join(tmpDir, sanitizeFileName(sourceName))
		if run.RemotePath != "" && run.ServerID != "" && s.transport != nil {
			size, err := s.transport.StatBackupFile(ctx, run.ServerID, run.RemotePath)
			if err != nil {
				if ctx.Err() != nil {
					s.cancelRestore(restore, started)
					return
				}
				s.failRestore(restore, started, "The backup file was not found on the server.", err.Error())
				return
			}
			s.emitProgress(Progress{
				RestoreID: restore.ID, RunID: run.ID, JobID: run.JobID, ServerID: run.ServerID,
				Phase: "prepare", BytesTotal: size, Message: "Reading the source backup",
			})
			err = s.transport.DownloadBackupFile(ctx, run.ServerID, run.RemotePath, localSource,
				func(done, total int64) {
					s.emitProgress(Progress{
						RestoreID: restore.ID, RunID: run.ID, JobID: run.JobID, ServerID: run.ServerID,
						Phase: "prepare", BytesDone: done, BytesTotal: total,
					})
				})
			if err != nil {
				if ctx.Err() != nil {
					s.cancelRestore(restore, started)
					return
				}
				s.failRestore(restore, started, "Could not read the source backup from the server.", err.Error())
				return
			}
		} else if run.DestinationDetail != "" {
			s.emitProgress(Progress{
				RestoreID: restore.ID, RunID: run.ID, JobID: run.JobID, ServerID: run.ServerID,
				Phase: "prepare", Message: "Reading the source backup from " + destinationLabel(run.Destination),
			})
			if _, err := s.downloadRunCloudToFile(ctx, run, localSource); err != nil {
				if ctx.Err() != nil {
					s.cancelRestore(restore, started)
					return
				}
				s.failRestore(restore, started, "Could not read the source backup from "+destinationLabel(run.Destination)+".", err.Error())
				return
			}
		} else {
			s.failRestore(restore, started, "The backup file was not found.", "")
			return
		}
		hash, err := localSHA256(localSource)
		if err != nil {
			s.failRestore(restore, started, "Could not verify the source backup.", err.Error())
			return
		}
		if run.ChecksumSHA256 != "" && hash != run.ChecksumSHA256 {
			s.failRestore(restore, started, "The source backup checksum does not match the recorded checksum.",
				fmt.Sprintf("local=%s recorded=%s", hash, run.ChecksumSHA256))
			return
		}
	}

	targetTmpDir := "/tmp/decora-restore-" + restore.ID
	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_, _, _ = s.transport.RunBackupCommand(cleanupCtx, target.ServerID, "rm -rf -- "+shellQuote(targetTmpDir))
	}()
	targetRemoteFile := path.Join(targetTmpDir, sanitizeFileName(filepath.Base(localSource)))
	localInfo, err := os.Stat(localSource)
	if err != nil {
		s.failRestore(restore, started, "The backup file was not found.", err.Error())
		return
	}
	s.emitProgress(Progress{
		RestoreID: restore.ID, RunID: run.ID, JobID: run.JobID, ServerID: target.ServerID,
		Phase: "upload", BytesTotal: localInfo.Size(), Message: "Uploading the backup to " + target.ServerName,
	})
	err = s.transport.UploadBackupFile(ctx, target.ServerID, localSource, targetRemoteFile, 0o600,
		func(done, total int64) {
			s.emitProgress(Progress{
				RestoreID: restore.ID, RunID: run.ID, JobID: run.JobID, ServerID: target.ServerID,
				Phase: "upload", BytesDone: done, BytesTotal: total,
			})
		})
	if err != nil {
		if ctx.Err() != nil {
			s.cancelRestore(restore, started)
			return
		}
		s.failRestore(restore, started, connectMessage(target.ServerName), err.Error())
		return
	}
	if uploaded, err := s.transport.StatBackupFile(ctx, target.ServerID, targetRemoteFile); err != nil {
		s.failRestore(restore, started, "Could not verify the uploaded backup on the target server.", err.Error())
		return
	} else if uploaded != localInfo.Size() {
		s.failRestore(restore, started, "The uploaded backup size does not match the source file.",
			fmt.Sprintf("uploaded %d of %d bytes", uploaded, localInfo.Size()))
		return
	}

	plan, err := planRestoreCommand(target.Engine, target.source(), targetRemoteFile, path.Join(targetTmpDir, "env"))
	if err != nil {
		s.failRestore(restore, started, "Could not build the restore command.", err.Error())
		return
	}
	for secretPath, data := range plan.SecretFiles {
		if err := s.transport.WriteBackupFile(ctx, target.ServerID, secretPath, data, 0o600); err != nil {
			s.failRestore(restore, started, connectMessage(target.ServerName), scrubSecret(err.Error(), target.Password))
			return
		}
	}
	s.emitProgress(Progress{
		RestoreID: restore.ID, RunID: run.ID, JobID: run.JobID, ServerID: target.ServerID,
		Phase: "restore", Message: "Restoring into " + target.Database,
	})
	out, code, err := s.transport.RunBackupCommand(ctx, target.ServerID, plan.Script)
	if err != nil {
		if ctx.Err() != nil {
			s.cancelRestore(restore, started)
			return
		}
		s.failRestore(restore, started, connectMessage(target.ServerName), scrubSecret(err.Error(), target.Password))
		return
	}
	if code != 0 {
		s.failRestoreProblem(restore, started, restoreCommandFailure(target, code, out))
		return
	}

	s.emitProgress(Progress{
		RestoreID: restore.ID, RunID: run.ID, JobID: run.JobID, ServerID: target.ServerID,
		Phase: "verify", Message: "Checking the restored database",
	})
	verifyPlan, err := planRestoreVerifyCommand(target.Engine, target.source(), path.Join(targetTmpDir, "verify-env"))
	if err != nil {
		s.failRestore(restore, started, "Could not build the restore check.", err.Error())
		return
	}
	for secretPath, data := range verifyPlan.SecretFiles {
		if err := s.transport.WriteBackupFile(ctx, target.ServerID, secretPath, data, 0o600); err != nil {
			s.failRestore(restore, started, connectMessage(target.ServerName), scrubSecret(err.Error(), target.Password))
			return
		}
	}
	out, code, err = s.transport.RunBackupCommand(ctx, target.ServerID, verifyPlan.Script)
	if err != nil {
		if ctx.Err() != nil {
			s.cancelRestore(restore, started)
			return
		}
		s.failRestore(restore, started, "Restore verification could not connect to the target database.", scrubSecret(err.Error(), target.Password))
		return
	}
	if code != 0 {
		plain := "Restore verification failed: " + firstLine(out)
		s.failRestore(restore, started, plain, scrubSecret(strings.TrimSpace(out), target.Password))
		return
	}
	verifyOut := strings.TrimSpace(out)
	if verifyOut == "" {
		s.failRestore(restore, started, "Restore verification returned no result.", "")
		return
	}
	if target.Engine == "redis" && !strings.Contains(strings.ToUpper(verifyOut), "PONG") {
		s.failRestore(restore, started, "Restore verification failed: Redis did not answer PING.", verifyOut)
		return
	}
	message := "Restore complete."
	if target.Engine == "redis" {
		message = "RDB file placed on the server. Restart Redis manually to load the restored data; Decora never restarts Redis silently."
	}
	s.completeRestore(restore, started, message)
}

func (s *Service) runSafetyBackup(ctx context.Context, restore Restore, target targetSpec) (Run, error) {
	if s.transport == nil {
		return Run{}, problem("The SSH connection layer is not available.", "")
	}
	job := Job{
		Name: "Safety backup", Type: TypeDatabase, ServerID: target.ServerID, ServerName: target.ServerName,
		DatabaseRef: &DatabaseRef{
			Engine: target.Engine, Database: target.Database, Host: target.Host,
			Port: target.Port, Username: target.Username,
		},
	}
	dir, err := expandLocalPath(s.defaultLocalDir(ctx))
	if err != nil {
		return Run{}, problem("The local backup folder is not usable.", err.Error())
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Run{}, problem("Could not create the local backup folder.", err.Error())
	}
	fileName := backupFileName(job, restore.ID, s.now())
	localFinal := filepath.Join(dir, fileName)
	if _, err := os.Stat(localFinal); err == nil {
		return Run{}, problem("A safety backup file with this name already exists: "+fileName, "")
	}
	remoteTempDir := "/tmp/decora-safety-" + restore.ID
	remoteTempFile := path.Join(remoteTempDir, fileName)
	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_, _, _ = s.transport.RunBackupCommand(cleanupCtx, target.ServerID, "rm -rf -- "+shellQuote(remoteTempDir))
	}()
	src := target.source()
	plan, err := planBackupCommand(job, src, remoteTempDir, remoteTempFile)
	if err != nil {
		return Run{}, problem("Could not build the safety backup command.", err.Error())
	}
	for secretPath, data := range plan.SecretFiles {
		if err := s.transport.WriteBackupFile(ctx, target.ServerID, secretPath, data, 0o600); err != nil {
			return Run{}, wrapCommandError(job, "prepare", err, target.Password)
		}
	}
	started := s.now()
	out, code, err := s.transport.RunBackupCommand(ctx, target.ServerID, plan.Script)
	if err != nil {
		return Run{}, wrapTransportError(job, err, target.Password)
	}
	if code != 0 {
		return Run{}, commandFailure(job, src, code, out)
	}
	size, err := s.transport.StatBackupFile(ctx, target.ServerID, remoteTempFile)
	if err != nil {
		return Run{}, wrapCommandError(job, "verify", err, target.Password)
	}
	if size <= 0 {
		return Run{}, problem("The safety backup file is empty.", "")
	}
	remoteHash, err := remoteSHA256(ctx, s.transport, target.ServerID, remoteTempFile)
	if err != nil {
		return Run{}, problem("Could not verify the safety backup checksum.", scrubSecret(err.Error(), target.Password))
	}
	if err := checkDiskSpace(dir, size); err != nil {
		if errors.Is(err, errNotEnoughSpace) {
			return Run{}, problem("Not enough space on this computer.", err.Error())
		}
		return Run{}, problem("Could not check free disk space.", err.Error())
	}
	localTemp := localFinal + ".part"
	defer func() { _ = os.Remove(localTemp) }()
	s.emitProgress(Progress{
		RestoreID: restore.ID, RunID: restore.RunID, ServerID: target.ServerID,
		Phase: "safety", BytesTotal: size, Message: "Downloading the safety backup",
	})
	if err := s.transport.DownloadBackupFile(ctx, target.ServerID, remoteTempFile, localTemp,
		func(done, total int64) {
			s.emitProgress(Progress{
				RestoreID: restore.ID, RunID: restore.RunID, ServerID: target.ServerID,
				Phase: "safety", BytesDone: done, BytesTotal: total,
			})
		}); err != nil {
		return Run{}, problem("Could not download the safety backup.", scrubSecret(err.Error(), target.Password))
	}
	info, err := os.Stat(localTemp)
	if err != nil || info.Size() != size {
		return Run{}, problem("The safety backup download is incomplete.", err.Error())
	}
	localHash, err := localSHA256(localTemp)
	if err != nil {
		return Run{}, problem("Could not verify the safety backup checksum.", err.Error())
	}
	if localHash != remoteHash {
		return Run{}, problem("The safety backup checksum does not match the server copy.", "")
	}
	if _, _, err := localFileTestOpen(job, localTemp); err != nil {
		return Run{}, problem("Safety backup verification failed: "+err.Error(), err.Error())
	}
	if _, err := os.Stat(localFinal); err == nil {
		return Run{}, problem("A safety backup file with this name already exists: "+fileName, "")
	}
	if err := os.Rename(localTemp, localFinal); err != nil {
		return Run{}, problem("Could not save the safety backup on this computer.", err.Error())
	}
	id := uuid.NewString()
	finished := s.now()
	duration := finished.Sub(started).Milliseconds()
	if duration < 0 {
		duration = 0
	}
	_, err = s.db.ExecContext(context.Background(), `INSERT INTO backup_runs
		(id, job_id, server_id, trigger_kind, status, scheduled_for, started_at, finished_at,
		 duration_ms, size_bytes, checksum_sha256, local_path, remote_path, error_message,
		 error_detail, verified, created_by_app)
		VALUES (?, NULL, ?, 'restore-safety', 'success', NULL, ?, ?, ?, ?, ?, ?, '', '', '', 1, 1)`,
		id, target.ServerID, started.UTC().Format(time.RFC3339), finished.UTC().Format(time.RFC3339),
		duration, size, remoteHash, localFinal)
	if err != nil {
		return Run{}, err
	}
	run, err := s.GetRun(context.Background(), id)
	if err != nil {
		return Run{}, err
	}
	return run, nil
}

func (s *Service) completeRestore(restore Restore, started time.Time, message string) {
	finished := s.now().UTC().Format(time.RFC3339)
	_, _ = s.db.ExecContext(context.Background(), `UPDATE backup_restores SET
		status = 'success', finished_at = ?, verified = 1, error_message = '',
		error_detail = '', message = ? WHERE id = ?`, finished, message, restore.ID)
	updated, err := s.GetRestore(context.Background(), restore.ID)
	if err != nil {
		updated = restore
	}
	updated.Status = "success"
	updated.Verified = true
	updated.Message = message
	updated.FinishedAt = finished
	s.emitProgress(Progress{
		RestoreID: restore.ID, RunID: restore.RunID, JobID: restore.JobID, ServerID: restore.TargetServerID,
		Phase: "done", Status: "success", Message: message,
	})
	if s.eventSink != nil {
		s.eventSink("backups:restore", updated)
	}
}

func (s *Service) failRestore(restore Restore, started time.Time, plain, detail string) {
	finished := s.now().UTC().Format(time.RFC3339)
	_, _ = s.db.ExecContext(context.Background(), `UPDATE backup_restores SET
		status = 'failed', finished_at = ?, error_message = ?, error_detail = ?,
		verified = 0 WHERE id = ?`, finished, plain, detail, restore.ID)
	updated, err := s.GetRestore(context.Background(), restore.ID)
	if err != nil {
		updated = restore
	}
	updated.Status = "failed"
	updated.ErrorMessage = plain
	updated.ErrorDetail = detail
	updated.FinishedAt = finished
	s.emitProgress(Progress{
		RestoreID: restore.ID, RunID: restore.RunID, JobID: restore.JobID, ServerID: restore.TargetServerID,
		Phase: "failed", Status: "failed", Message: plain,
	})
	if s.eventSink != nil {
		s.eventSink("backups:restore", updated)
	}
}

func (s *Service) failRestoreProblem(restore Restore, started time.Time, err error) {
	var prob *backupProblem
	if errors.As(err, &prob) {
		s.failRestore(restore, started, prob.plain, prob.detail)
		return
	}
	s.failRestore(restore, started, "Restore failed: "+err.Error(), err.Error())
}

func (s *Service) cancelRestore(restore Restore, started time.Time) {
	finished := s.now().UTC().Format(time.RFC3339)
	_, _ = s.db.ExecContext(context.Background(), `UPDATE backup_restores SET
		status = 'cancelled', finished_at = ?, error_message = 'Restore cancelled',
		error_detail = '', verified = 0 WHERE id = ?`, finished, restore.ID)
	updated, err := s.GetRestore(context.Background(), restore.ID)
	if err != nil {
		updated = restore
	}
	updated.Status = "cancelled"
	updated.ErrorMessage = "Restore cancelled"
	updated.FinishedAt = finished
	s.emitProgress(Progress{
		RestoreID: restore.ID, RunID: restore.RunID, JobID: restore.JobID, ServerID: restore.TargetServerID,
		Phase: "cancelled", Status: "cancelled", Message: "Restore cancelled",
	})
	if s.eventSink != nil {
		s.eventSink("backups:restore", updated)
	}
}

func restoreCommandFailure(target targetSpec, code int, output string) error {
	text := strings.TrimSpace(output)
	lower := strings.ToLower(text)
	plain := fmt.Sprintf("Restore failed on %s (exit code %d).", target.ServerName, code)
	switch {
	case strings.Contains(lower, "access denied") ||
		strings.Contains(lower, "password authentication failed") ||
		strings.Contains(lower, "authentication failed"):
		plain = "Database password was refused."
	case strings.Contains(lower, "command not found") || strings.Contains(lower, "not found"):
		plain = "A required restore tool is not installed on the server."
	case strings.Contains(lower, "no space left"):
		plain = "The server ran out of disk space."
	}
	return problem(plain, scrubSecret(text, target.Password))
}

func firstLine(text string) string {
	text = strings.TrimSpace(text)
	if idx := strings.IndexAny(text, "\r\n"); idx >= 0 {
		text = text[:idx]
	}
	if len(text) > 180 {
		text = text[:180] + "…"
	}
	if text == "" {
		return "the server did not give a reason"
	}
	return text
}

func sanitizeFileName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." {
		return "backup.bin"
	}
	name = strings.ReplaceAll(name, "/", "-")
	name = strings.ReplaceAll(name, "\\", "-")
	name = strings.ReplaceAll(name, "\x00", "")
	if name == "" {
		return "backup.bin"
	}
	return name
}
