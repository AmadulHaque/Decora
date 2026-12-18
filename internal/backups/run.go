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

var errNotEnoughSpace = errors.New("not enough free space on this computer")

type backupProblem struct {
	plain  string
	detail string
}

func (e *backupProblem) Error() string { return e.plain }

func problem(plain, detail string) error {
	return &backupProblem{plain: strings.TrimSpace(plain), detail: strings.TrimSpace(detail)}
}

type backupResult struct {
	size              int64
	checksum          string
	localPath         string
	remotePath        string
	fileName          string
	destination       string
	destinationDetail string
	verified          bool
}

func (s *Service) emitProgress(p Progress) {
	if s.eventSink != nil {
		s.eventSink("backups:progress", p)
	}
}

func (s *Service) emitRun(r Run) {
	if s.eventSink != nil {
		s.eventSink("backups:run", r)
	}
}

func (s *Service) RunNow(ctx context.Context, jobID string) (Run, error) {
	job, err := s.GetJob(ctx, jobID)
	if err != nil {
		return Run{}, err
	}
	return s.startRun(job, "manual", "")
}

func (s *Service) startRun(job Job, trigger, scheduledFor string) (Run, error) {
	if s.transport == nil {
		return Run{}, apperr.New("backup_transport_unavailable", "the SSH connection layer is not available")
	}
	id := uuid.NewString()
	now := s.now().UTC().Format(time.RFC3339)
	var slot any
	if strings.TrimSpace(scheduledFor) != "" {
		slot = scheduledFor
	}
	_, err := s.db.ExecContext(context.Background(), `INSERT INTO backup_runs
		(id, job_id, server_id, trigger_kind, status, scheduled_for, started_at, created_by_app, destination)
		VALUES (?, ?, ?, ?, 'running', ?, ?, 1, ?)`,
		id, job.ID, job.ServerID, trigger, slot, now, job.Destination)
	if err != nil {
		if isUniqueConstraint(err) {
			return Run{}, apperr.New("backup_slot_exists", "this scheduled backup slot already ran")
		}
		return Run{}, err
	}
	run, err := s.GetRun(context.Background(), id)
	if err != nil {
		return Run{}, err
	}
	runCtx, cancel := context.WithCancel(context.Background())
	s.runMu.Lock()
	s.runCancels[id] = cancel
	s.runMu.Unlock()
	go s.executeRun(runCtx, run, job)
	return run, nil
}

func (s *Service) CancelBackupRun(ctx context.Context, runID string) error {
	s.runMu.Lock()
	cancel, ok := s.runCancels[runID]
	s.runMu.Unlock()
	if !ok {
		if _, err := s.GetRun(ctx, runID); err != nil {
			return err
		}
		return apperr.New("backup_run_not_running", "this backup is not running")
	}
	cancel()
	return nil
}

func (s *Service) acquireRunSlot(ctx context.Context, serverID string) (func(), error) {
	s.runMu.Lock()
	lock, ok := s.serverLocks[serverID]
	if !ok {
		lock = make(chan struct{}, 1)
		s.serverLocks[serverID] = lock
	}
	s.runMu.Unlock()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case lock <- struct{}{}:
	}
	select {
	case <-ctx.Done():
		<-lock
		return nil, ctx.Err()
	case s.sem <- struct{}{}:
	}
	return func() {
		<-s.sem
		<-lock
	}, nil
}

func (s *Service) executeRun(ctx context.Context, run Run, job Job) {
	started := s.now()
	defer func() {
		s.runMu.Lock()
		delete(s.runCancels, run.ID)
		s.runMu.Unlock()
	}()
	s.emitProgress(Progress{
		RunID: run.ID, JobID: job.ID, ServerID: job.ServerID,
		Phase: "queued", Message: "Waiting for the server",
	})
	release, err := s.acquireRunSlot(ctx, job.ServerID)
	if err != nil {
		if ctx.Err() != nil {
			s.cancelRun(run, started)
			return
		}
		s.failRun(run, started, "Backup could not start.", err.Error())
		return
	}
	defer release()
	result, err := s.performBackup(ctx, run, job)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil {
			s.cancelRun(run, started)
			return
		}
		var prob *backupProblem
		if errors.As(err, &prob) {
			s.failRun(run, started, prob.plain, prob.detail)
			return
		}
		s.failRun(run, started, "Backup failed: "+err.Error(), err.Error())
		return
	}
	s.autoRetention(ctx, job)
	s.completeRun(run, started, result)
}

func (s *Service) performBackup(ctx context.Context, run Run, job Job) (backupResult, error) {
	if ctx.Err() != nil {
		return backupResult{}, ctx.Err()
	}
	if s.transport == nil {
		return backupResult{}, problem("The SSH connection layer is not available.", "")
	}
	src, err := s.resolveEngineSource(ctx, job)
	if err != nil {
		return backupResult{}, err
	}
	fileName := backupFileName(job, run.ID, s.now())
	remoteTempDir := "/tmp/decora-backup-" + run.ID
	remoteTempFile := path.Join(remoteTempDir, fileName)
	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_, _, _ = s.transport.RunBackupCommand(cleanupCtx, job.ServerID, "rm -rf -- "+shellQuote(remoteTempDir))
	}()

	localFinal := ""
	localTemp := ""
	destination := job.Destination
	if destination == "" {
		switch {
		case job.TargetLocalDir != "" && job.TargetRemoteDir != "":
			destination = DestinationBoth
		case job.TargetRemoteDir != "":
			destination = DestinationServer
		case job.TargetLocalDir != "":
			destination = DestinationLocal
		}
	}
	wantLocal := job.TargetLocalDir != "" && (destination == DestinationLocal || destination == DestinationBoth)
	wantRemote := job.TargetRemoteDir != "" && (destination == DestinationServer || destination == DestinationBoth)
	cloud := destination == DestinationS3 || destination == DestinationGoogleDrive
	if wantLocal {
		localDir, err := expandLocalPath(job.TargetLocalDir)
		if err != nil {
			return backupResult{}, problem("The local backup folder is not usable.", err.Error())
		}
		if err := os.MkdirAll(localDir, 0o755); err != nil {
			return backupResult{}, problem("Could not create the local backup folder.", err.Error())
		}
		localFinal = filepath.Join(localDir, fileName)
		localTemp = localFinal + ".part"
		defer func() { _ = os.Remove(localTemp) }()
		if _, err := os.Stat(localFinal); err == nil {
			return backupResult{}, problem("A backup file with this name already exists on this computer: "+fileName, "")
		}
	}
	if cloud {
		tempDir := filepath.Join(os.TempDir(), "decora-backup-"+run.ID)
		if err := os.MkdirAll(tempDir, 0o700); err != nil {
			return backupResult{}, problem("Could not create a temporary folder for the backup.", err.Error())
		}
		defer func() { _ = os.RemoveAll(tempDir) }()
		localTemp = filepath.Join(tempDir, fileName)
	}

	plan, err := planBackupCommand(job, src, remoteTempDir, remoteTempFile)
	if err != nil {
		return backupResult{}, problem("Could not build the backup command.", err.Error())
	}
	for secretPath, data := range plan.SecretFiles {
		if err := s.transport.WriteBackupFile(ctx, job.ServerID, secretPath, data, 0o600); err != nil {
			return backupResult{}, wrapCommandError(job, "prepare", err, src.Password)
		}
	}

	s.emitProgress(Progress{
		RunID: run.ID, JobID: job.ID, ServerID: job.ServerID,
		Phase: "dump", Message: "Running backup on " + serverLabel(job),
	})
	out, code, err := s.transport.RunBackupCommand(ctx, job.ServerID, plan.Script)
	if err != nil {
		return backupResult{}, wrapTransportError(job, err, src.Password)
	}
	if code != 0 {
		return backupResult{}, commandFailure(job, src, code, out)
	}

	size, err := s.transport.StatBackupFile(ctx, job.ServerID, remoteTempFile)
	if err != nil {
		return backupResult{}, wrapCommandError(job, "verify", err, src.Password)
	}
	if size <= 0 {
		return backupResult{}, problem("The backup file is empty.", "")
	}

	s.emitProgress(Progress{
		RunID: run.ID, JobID: job.ID, ServerID: job.ServerID,
		Phase: "checksum", BytesTotal: size, Message: "Verifying checksum",
	})
	remoteHash, err := remoteSHA256(ctx, s.transport, job.ServerID, remoteTempFile)
	if err != nil {
		return backupResult{}, problem(
			"Could not verify the backup checksum on the server.",
			scrubSecret(err.Error(), src.Password),
		)
	}

	if localTemp != "" {
		localDir := filepath.Dir(localTemp)
		if err := checkDiskSpace(localDir, size); err != nil {
			if errors.Is(err, errNotEnoughSpace) {
				return backupResult{}, problem("Not enough space on this computer.", err.Error())
			}
			return backupResult{}, problem("Could not check free disk space on this computer.", err.Error())
		}
		s.emitProgress(Progress{
			RunID: run.ID, JobID: job.ID, ServerID: job.ServerID,
			Phase: "download", BytesTotal: size, Message: fileName,
		})
		err := s.transport.DownloadBackupFile(ctx, job.ServerID, remoteTempFile, localTemp,
			func(done, total int64) {
				s.emitProgress(Progress{
					RunID: run.ID, JobID: job.ID, ServerID: job.ServerID,
					Phase: "download", BytesDone: done, BytesTotal: total, Message: fileName,
				})
			})
		if err != nil {
			_ = os.Remove(localTemp)
			if ctx.Err() != nil {
				return backupResult{}, ctx.Err()
			}
			return backupResult{}, problem("Could not download the backup from the server.", err.Error())
		}
		info, err := os.Stat(localTemp)
		if err != nil {
			return backupResult{}, problem("The downloaded backup file is missing.", err.Error())
		}
		if info.Size() != size {
			return backupResult{}, problem(
				"The downloaded file size does not match the server copy.",
				fmt.Sprintf("downloaded %d bytes, server has %d", info.Size(), size),
			)
		}
		localHash, err := localSHA256(localTemp)
		if err != nil {
			return backupResult{}, problem("Could not verify the downloaded backup checksum.", err.Error())
		}
		if localHash != remoteHash {
			return backupResult{}, problem(
				"The downloaded backup checksum does not match the server copy.",
				fmt.Sprintf("local=%s remote=%s", localHash, remoteHash),
			)
		}
	}

	s.emitProgress(Progress{
		RunID: run.ID, JobID: job.ID, ServerID: job.ServerID,
		Phase: "verify", Message: "Testing the backup file",
	})
	if localTemp != "" {
		_, _, err = localFileTestOpen(job, localTemp)
	} else {
		_, _, err = remoteFileTestOpen(ctx, s.transport, job, remoteTempFile)
	}
	if err != nil {
		return backupResult{}, problem("Backup verification failed: "+err.Error(), err.Error())
	}

	remoteFinal := ""
	if wantRemote && job.TargetRemoteDir != "" {
		remoteFinal = path.Join(job.TargetRemoteDir, fileName)
		s.emitProgress(Progress{
			RunID: run.ID, JobID: job.ID, ServerID: job.ServerID,
			Phase: "move", Message: "Saving the backup on the server",
		})
		script := "set -euo pipefail\nmkdir -p " + shellQuote(job.TargetRemoteDir) +
			"\nif [ -e " + shellQuote(remoteFinal) + " ]; then echo 'target backup file already exists' >&2; exit 23; fi\nmv -- " +
			shellQuote(remoteTempFile) + " " + shellQuote(remoteFinal) + "\n"
		out, code, err := s.transport.RunBackupCommand(ctx, job.ServerID, script)
		if err != nil {
			return backupResult{}, wrapTransportError(job, err, src.Password)
		}
		if code != 0 {
			if strings.Contains(out, "already exists") {
				return backupResult{}, problem("A backup file with this name already exists on the server: "+fileName, strings.TrimSpace(out))
			}
			return backupResult{}, problem("Could not save the backup on the server.", strings.TrimSpace(out))
		}
	}

	destinationDetail := ""
	if cloud && localTemp != "" {
		s.emitProgress(Progress{
			RunID: run.ID, JobID: job.ID, ServerID: job.ServerID,
			Phase: "upload", Message: "Uploading to " + destinationLabel(destination),
		})
		var detail string
		var err error
		if destination == DestinationS3 {
			detail, err = s.uploadS3(ctx, job, localTemp, fileName)
		} else {
			detail, err = s.uploadGoogleDrive(ctx, job, localTemp, fileName)
		}
		if err != nil {
			var target *apperr.Error
			if errors.As(err, &target) {
				return backupResult{}, problem(target.Message, err.Error())
			}
			if ctx.Err() != nil {
				return backupResult{}, ctx.Err()
			}
			return backupResult{}, problem("Could not upload the backup to "+destinationLabel(destination)+".", err.Error())
		}
		destinationDetail = detail
	}

	if localTemp != "" && localFinal != "" {
		if _, err := os.Stat(localFinal); err == nil {
			if remoteFinal != "" {
				cleanupCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				_ = s.transport.RemoveBackupFile(cleanupCtx, job.ServerID, remoteFinal)
				cancel()
			}
			return backupResult{}, problem("A backup file with this name already exists on this computer: "+fileName, "")
		}
		if err := os.Rename(localTemp, localFinal); err != nil {
			if remoteFinal != "" {
				cleanupCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				_ = s.transport.RemoveBackupFile(cleanupCtx, job.ServerID, remoteFinal)
				cancel()
			}
			return backupResult{}, problem("Could not save the backup file on this computer.", err.Error())
		}
	}

	return backupResult{
		size:              size,
		checksum:          remoteHash,
		localPath:         localFinal,
		remotePath:        remoteFinal,
		fileName:          fileName,
		destination:       destination,
		destinationDetail: destinationDetail,
		verified:          true,
	}, nil
}

func destinationLabel(destination string) string {
	switch destination {
	case DestinationS3:
		return "S3"
	case DestinationGoogleDrive:
		return "Google Drive"
	case DestinationLocal:
		return "this computer"
	case DestinationBoth:
		return "this computer and the server"
	case DestinationServer:
		return "the server"
	default:
		return "the destination"
	}
}

func (s *Service) resolveEngineSource(ctx context.Context, job Job) (engineSource, error) {
	if job.Type != TypeDatabase {
		return engineSource{}, nil
	}
	if job.DatabaseRef == nil {
		return engineSource{}, problem("This backup job has no database source.", "")
	}
	ref := *job.DatabaseRef
	src := engineSource{
		Engine:   ref.Engine,
		Database: ref.Database,
		Host:     ref.Host,
		Port:     ref.Port,
		Username: ref.Username,
	}
	if ref.DatabaseID != "" && s.dbCreds != nil {
		creds, err := s.dbCreds.Credentials(ctx, ref.DatabaseID)
		if err != nil {
			return engineSource{}, problem("The database connection was not found.", err.Error())
		}
		if creds.Engine != "" {
			src.Engine = creds.Engine
		}
		if src.Database == "" {
			src.Database = creds.DatabaseName
		}
		if src.Host == "" {
			src.Host = creds.Host
		}
		if src.Port == 0 {
			src.Port = creds.Port
		}
		if src.Username == "" {
			src.Username = creds.Username
		}
		src.Password = creds.Password
	}
	if src.Host == "" {
		src.Host = "127.0.0.1"
	}
	if src.Port == 0 {
		src.Port = defaultPort(src.Engine)
	}
	return src, nil
}

func (s *Service) completeRun(run Run, started time.Time, result backupResult) Run {
	now := s.now()
	finished := now.UTC().Format(time.RFC3339)
	duration := now.Sub(started).Milliseconds()
	if duration < 0 {
		duration = 0
	}
	_, _ = s.db.ExecContext(context.Background(), `UPDATE backup_runs SET
		status = 'success', finished_at = ?, duration_ms = ?, size_bytes = ?,
		checksum_sha256 = ?, local_path = ?, remote_path = ?, destination = ?,
		destination_detail = ?, file_name = ?, verified = 1,
		error_message = '', error_detail = '' WHERE id = ?`,
		finished, duration, result.size, result.checksum, result.localPath,
		result.remotePath, result.destination, result.destinationDetail, result.fileName, run.ID)
	updated, err := s.GetRun(context.Background(), run.ID)
	if err != nil {
		updated = run
	}
	s.emitProgress(Progress{
		RunID: run.ID, JobID: run.JobID, ServerID: run.ServerID,
		Phase: "done", Status: "success", Message: "Backup complete",
		BytesDone: result.size, BytesTotal: result.size,
	})
	s.emitRun(updated)
	return updated
}

func (s *Service) failRun(run Run, started time.Time, plain, detail string) Run {
	now := s.now()
	finished := now.UTC().Format(time.RFC3339)
	duration := now.Sub(started).Milliseconds()
	if duration < 0 {
		duration = 0
	}
	_, _ = s.db.ExecContext(context.Background(), `UPDATE backup_runs SET
		status = 'failed', finished_at = ?, duration_ms = ?, error_message = ?,
		error_detail = ?, verified = 0 WHERE id = ?`,
		finished, duration, plain, detail, run.ID)
	updated, err := s.GetRun(context.Background(), run.ID)
	if err != nil {
		updated = run
	}
	s.emitProgress(Progress{
		RunID: run.ID, JobID: run.JobID, ServerID: run.ServerID,
		Phase: "failed", Status: "failed", Message: plain,
	})
	s.emitRun(updated)
	s.notifyRunFailure(updated)
	return updated
}

func (s *Service) cancelRun(run Run, started time.Time) Run {
	now := s.now()
	finished := now.UTC().Format(time.RFC3339)
	duration := now.Sub(started).Milliseconds()
	if duration < 0 {
		duration = 0
	}
	_, _ = s.db.ExecContext(context.Background(), `UPDATE backup_runs SET
		status = 'cancelled', finished_at = ?, duration_ms = ?,
		error_message = 'Backup cancelled', error_detail = '', verified = 0 WHERE id = ?`,
		finished, duration, run.ID)
	updated, err := s.GetRun(context.Background(), run.ID)
	if err != nil {
		updated = run
	}
	s.emitProgress(Progress{
		RunID: run.ID, JobID: run.JobID, ServerID: run.ServerID,
		Phase: "cancelled", Status: "cancelled", Message: "Backup cancelled",
	})
	s.emitRun(updated)
	return updated
}

func backupFileName(job Job, runID string, now time.Time) string {
	ext := ".bin"
	if job.Type == TypeFiles {
		ext = ".tar"
		if job.Compression {
			ext = ".tar.gz"
		}
	} else if job.DatabaseRef != nil {
		switch job.DatabaseRef.Engine {
		case "postgresql":
			ext = ".dump"
		case "mysql":
			ext = ".sql"
		case "mongodb":
			ext = ".archive"
		case "redis":
			ext = ".rdb"
		}
	}
	short := strings.ReplaceAll(runID, "-", "")
	if len(short) > 8 {
		short = short[:8]
	}
	return fmt.Sprintf("backup-%s-%s-%s%s", slugify(job.Name), now.UTC().Format("20060102-150405"), short, ext)
}

func slugify(value string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(value) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastDash = false
			continue
		}
		if !lastDash {
			b.WriteByte('-')
			lastDash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) > 40 {
		out = strings.TrimRight(out[:40], "-")
	}
	if out == "" {
		return "backup"
	}
	return out
}

func expandLocalPath(dir string) (string, error) {
	dir = strings.TrimSpace(dir)
	if dir == "~" || strings.HasPrefix(dir, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, strings.TrimPrefix(dir, "~"))
	}
	return filepath.Clean(dir), nil
}

func serverLabel(job Job) string {
	if strings.TrimSpace(job.ServerName) != "" {
		return job.ServerName
	}
	return "the server"
}

func commandFailure(job Job, src engineSource, code int, output string) error {
	text := strings.TrimSpace(output)
	lower := strings.ToLower(text)
	plain := fmt.Sprintf("Backup failed on %s (exit code %d).", serverLabel(job), code)
	switch {
	case strings.Contains(lower, "access denied") ||
		strings.Contains(lower, "password authentication failed") ||
		strings.Contains(lower, "authentication failed") ||
		strings.Contains(lower, "auth fail"):
		plain = "Database password was refused."
	case strings.Contains(lower, "source folder was not found"):
		plain = "The source folder was not found on the server."
	case strings.Contains(lower, "no space left"):
		plain = "The server ran out of disk space."
	case strings.Contains(lower, "command not found") ||
		strings.Contains(lower, "not found"):
		plain = "A required backup tool is not installed on the server."
	}
	return problem(plain, scrubSecret(text, src.Password))
}

func wrapTransportError(job Job, err error, secret string) error {
	lower := strings.ToLower(err.Error())
	plain := "Backup connection failed."
	if strings.Contains(lower, "connect ") || strings.Contains(lower, "dial") ||
		strings.Contains(lower, "ssh") || strings.Contains(lower, "handshake") ||
		strings.Contains(lower, "timeout") || strings.Contains(lower, "connection refused") ||
		strings.Contains(lower, "no route to host") || strings.Contains(lower, "network is unreachable") {
		plain = "Could not connect to server " + serverLabel(job) + "."
	}
	return problem(plain, scrubSecret(err.Error(), secret))
}

func wrapCommandError(job Job, phase string, err error, secret string) error {
	lower := strings.ToLower(err.Error())
	plain := "Backup failed during " + phase + "."
	if strings.Contains(lower, "connect ") || strings.Contains(lower, "dial") ||
		strings.Contains(lower, "ssh") || strings.Contains(lower, "handshake") ||
		strings.Contains(lower, "timeout") || strings.Contains(lower, "connection refused") {
		plain = "Could not connect to server " + serverLabel(job) + "."
	}
	return problem(plain, scrubSecret(err.Error(), secret))
}

func scrubSecret(text, secret string) string {
	if secret == "" || text == "" {
		return text
	}
	return strings.ReplaceAll(text, secret, "***")
}

func isUniqueConstraint(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "unique constraint") || strings.Contains(msg, "constraint failed")
}

func (s *Service) notifyRunFailure(run Run) {
	if s.notifier == nil || (run.Trigger != "scheduled" && run.Trigger != "missed-catchup") {
		return
	}
	if s.settings != nil {
		if v, ok, err := s.settings.Get(context.Background(), "backups_notify"); err == nil && ok && v == "false" {
			return
		}
	}
	title := "Backup failed"
	body := run.JobName + ": " + run.ErrorMessage
	if body == "" {
		body = "A scheduled backup failed."
	}
	_ = s.notifier.Notify(title, body)
	if s.eventSink != nil {
		s.eventSink("backups:alert", map[string]any{
			"kind": "failed", "jobId": run.JobID, "jobName": run.JobName, "message": body,
		})
	}
}

// Reserved for phase 3 scheduler wiring.
var _ = sql.ErrNoRows
