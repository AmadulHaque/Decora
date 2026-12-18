package backups

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"decora/internal/apperr"
)

func (s *Service) defaultLocalDir(ctx context.Context) string {
	if s.settings != nil {
		if value, ok, err := s.settings.Get(ctx, "backups_local_dir"); err == nil && ok && strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return s.cfg.DefaultLocalDir
}

func (s *Service) serverName(ctx context.Context, serverID string) string {
	var name string
	if err := s.db.QueryRowContext(ctx, `SELECT name FROM servers WHERE id = ?`, serverID).Scan(&name); err == nil {
		return name
	}
	return "the server"
}

func ensureUniqueLocalPath(dir, fileName string) string {
	candidate := filepath.Join(dir, fileName)
	if _, err := os.Stat(candidate); errors.Is(err, os.ErrNotExist) {
		return candidate
	}
	ext := filepath.Ext(fileName)
	stem := strings.TrimSuffix(fileName, ext)
	for i := 2; i < 10000; i++ {
		candidate = filepath.Join(dir, fmt.Sprintf("%s-%d%s", stem, i, ext))
		if _, err := os.Stat(candidate); errors.Is(err, os.ErrNotExist) {
			return candidate
		}
	}
	return filepath.Join(dir, fmt.Sprintf("%s-%d%s", stem, time.Now().UnixNano(), ext))
}

// TestSource checks the source before saving a job: the folder and tar on the
// server, or the dump tool and a live connection for a database.
func (s *Service) TestSource(ctx context.Context, in JobInput) (SourceCheck, error) {
	in = normaliseJobInput(in, Job{})
	if err := s.validateJob(ctx, &in); err != nil {
		return SourceCheck{Ok: false, Message: err.Error()}, nil
	}
	if s.transport == nil {
		return SourceCheck{Ok: false, Message: "The SSH connection layer is not available."}, nil
	}
	server := s.serverName(ctx, in.ServerID)
	if in.Type == TypeFiles {
		script := "set -euo pipefail\nif [ ! -d " + shellQuote(in.SourcePath) +
			" ]; then echo 'source folder was not found' >&2; exit 12; fi\n" +
			"if ! command -v tar >/dev/null 2>&1; then echo 'tar is not installed' >&2; exit 127; fi\necho READY\n"
		out, code, err := s.transport.RunBackupCommand(ctx, in.ServerID, script)
		if err != nil {
			return SourceCheck{Ok: false, Message: connectMessage(server), Detail: err.Error()}, nil
		}
		if code != 0 {
			message := "The source folder was not found on the server."
			if strings.Contains(strings.ToLower(out), "tar is not installed") {
				message = "tar is not installed on the server."
			}
			return SourceCheck{Ok: false, Message: message, Detail: strings.TrimSpace(out)}, nil
		}
		return SourceCheck{Ok: true, Message: "Folder and tar are ready on " + server + "."}, nil
	}
	job := Job{
		Type: TypeDatabase, ServerID: in.ServerID, ServerName: server,
		DatabaseRef: in.DatabaseRef,
	}
	src, err := s.resolveEngineSource(ctx, job)
	if err != nil {
		var prob *backupProblem
		if errors.As(err, &prob) {
			return SourceCheck{Ok: false, Message: prob.plain, Detail: prob.detail}, nil
		}
		return SourceCheck{Ok: false, Message: err.Error()}, nil
	}
	tool := "pg_dump"
	switch src.Engine {
	case "mysql":
		tool = "mysqldump"
	case "mongodb":
		tool = "mongodump"
	case "redis":
		tool = "redis-cli"
	}
	tmpDir := "/tmp/decora-source-" + uuid.NewString()
	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, _, _ = s.transport.RunBackupCommand(cleanupCtx, in.ServerID, "rm -rf -- "+shellQuote(tmpDir))
	}()
	script := "set -euo pipefail\nif ! command -v " + tool +
		" >/dev/null 2>&1; then echo '" + tool + " is not installed' >&2; exit 127; fi\necho READY\n"
	out, code, err := s.transport.RunBackupCommand(ctx, in.ServerID, script)
	if err != nil {
		return SourceCheck{Ok: false, Message: connectMessage(server), Detail: err.Error()}, nil
	}
	if code != 0 {
		return SourceCheck{Ok: false, Message: tool + " is not installed on the server.", Detail: strings.TrimSpace(out)}, nil
	}
	plan, err := planRestoreVerifyCommand(src.Engine, src, filepath.ToSlash(filepath.Join(tmpDir, "env")))
	if err != nil {
		return SourceCheck{Ok: false, Message: err.Error()}, nil
	}
	for secretPath, data := range plan.SecretFiles {
		if err := s.transport.WriteBackupFile(ctx, in.ServerID, secretPath, data, 0o600); err != nil {
			return SourceCheck{Ok: false, Message: connectMessage(server), Detail: err.Error()}, nil
		}
	}
	out, code, err = s.transport.RunBackupCommand(ctx, in.ServerID, plan.Script)
	if err != nil {
		return SourceCheck{Ok: false, Message: connectMessage(server), Detail: scrubSecret(err.Error(), src.Password)}, nil
	}
	if code != 0 {
		failure := commandFailure(job, src, code, out)
		var prob *backupProblem
		if errors.As(failure, &prob) {
			return SourceCheck{Ok: false, Message: prob.plain, Detail: prob.detail}, nil
		}
		return SourceCheck{Ok: false, Message: failure.Error(), Detail: strings.TrimSpace(out)}, nil
	}
	return SourceCheck{Ok: true, Message: "Database connection is ready on " + server + ".", Detail: strings.TrimSpace(out)}, nil
}

func connectMessage(server string) string {
	if server == "" || server == "the server" {
		return "Could not connect to the server."
	}
	return "Could not connect to server " + server + "."
}

// DownloadRun downloads an on-server backup to the local backup folder and
// records the local path on the run.
func (s *Service) DownloadRun(ctx context.Context, runID string) (Run, error) {
	run, err := s.GetRun(ctx, runID)
	if err != nil {
		return Run{}, err
	}
	if run.DeletedAt != "" {
		return Run{}, apperr.New("backup_run_deleted", "this backup was deleted")
	}
	if run.LocalPath != "" {
		if _, err := os.Stat(run.LocalPath); err == nil {
			return run, nil
		}
	}
	if run.RemotePath == "" {
		if run.DestinationDetail != "" {
			return s.downloadCloudRun(ctx, run)
		}
		return Run{}, apperr.New("backup_no_remote_copy", "this backup has no on-server copy to download")
	}
	if s.transport == nil {
		return Run{}, apperr.New("backup_transport_unavailable", "the SSH connection layer is not available")
	}
	if run.ServerID == "" {
		return Run{}, apperr.New("backup_server_not_found", "the server for this backup was not found")
	}
	dir := s.defaultLocalDir(ctx)
	if run.JobID != "" {
		if job, err := s.GetJob(ctx, run.JobID); err == nil && strings.TrimSpace(job.TargetLocalDir) != "" {
			dir = job.TargetLocalDir
		}
	}
	dir, err = expandLocalPath(dir)
	if err != nil {
		return Run{}, fmt.Errorf("local backup folder is not usable: %w", err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Run{}, fmt.Errorf("could not create the local backup folder: %w", err)
	}
	size, err := s.transport.StatBackupFile(ctx, run.ServerID, run.RemotePath)
	if err != nil {
		return Run{}, fmt.Errorf("could not read the server backup: %w", err)
	}
	if err := checkDiskSpace(dir, size); err != nil {
		if errors.Is(err, errNotEnoughSpace) {
			return Run{}, apperr.New("backup_disk_space", "Not enough space on this computer.")
		}
		return Run{}, fmt.Errorf("could not check free disk space: %w", err)
	}
	dest := ensureUniqueLocalPath(dir, filepath.Base(run.RemotePath))
	temp := dest + ".part"
	defer func() { _ = os.Remove(temp) }()
	s.emitProgress(Progress{
		RunID: run.ID, JobID: run.JobID, ServerID: run.ServerID,
		Phase: "download", BytesTotal: size, Message: "Downloading " + filepath.Base(run.RemotePath),
	})
	err = s.transport.DownloadBackupFile(ctx, run.ServerID, run.RemotePath, temp,
		func(done, total int64) {
			s.emitProgress(Progress{
				RunID: run.ID, JobID: run.JobID, ServerID: run.ServerID,
				Phase: "download", BytesDone: done, BytesTotal: total,
			})
		})
	if err != nil {
		_ = os.Remove(temp)
		if ctx.Err() != nil {
			return Run{}, ctx.Err()
		}
		return Run{}, fmt.Errorf("Could not download the backup from the server: %w", err)
	}
	info, err := os.Stat(temp)
	if err != nil {
		return Run{}, fmt.Errorf("downloaded backup file is missing: %w", err)
	}
	if info.Size() != size {
		return Run{}, fmt.Errorf("downloaded backup size does not match the server copy")
	}
	hash, err := localSHA256(temp)
	if err != nil {
		return Run{}, fmt.Errorf("could not verify the downloaded backup: %w", err)
	}
	if run.ChecksumSHA256 != "" && hash != run.ChecksumSHA256 {
		return Run{}, fmt.Errorf("downloaded backup checksum does not match the recorded checksum")
	}
	if _, err := os.Stat(dest); err == nil {
		return Run{}, fmt.Errorf("a file with this name already exists: %s", filepath.Base(dest))
	}
	if err := os.Rename(temp, dest); err != nil {
		return Run{}, fmt.Errorf("could not save the downloaded backup: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE backup_runs SET local_path = ? WHERE id = ?`, dest, run.ID); err != nil {
		return Run{}, err
	}
	updated, err := s.GetRun(ctx, run.ID)
	if err != nil {
		return Run{}, err
	}
	s.emitProgress(Progress{
		RunID: run.ID, JobID: run.JobID, ServerID: run.ServerID,
		Phase: "done", Status: "success", Message: "Downloaded to " + dest,
		BytesDone: size, BytesTotal: size,
	})
	s.emitRun(updated)
	return updated, nil
}

// DeleteRun removes the backup files and marks the history row deleted. The
// confirm flag is re-checked in Go as well as in the UI.
func (s *Service) DeleteRun(ctx context.Context, runID string, confirm bool) error {
	if !confirm {
		return apperr.New("backup_delete_confirm_required", "confirm deleting the backup file")
	}
	run, err := s.GetRun(ctx, runID)
	if err != nil {
		return err
	}
	if run.DeletedAt != "" {
		return apperr.New("backup_run_deleted", "this backup was already deleted")
	}
	if !run.CreatedByApp {
		return apperr.New("backup_delete_foreign", "only backups created by Decora can be deleted")
	}
	if run.RemotePath != "" {
		if s.transport == nil {
			return apperr.New("backup_transport_unavailable", "the SSH connection layer is not available")
		}
		if err := s.transport.RemoveBackupFile(ctx, run.ServerID, run.RemotePath); err != nil && !isRemoteNotExist(err) {
			return fmt.Errorf("could not delete the backup on the server: %w", err)
		}
	}
	if run.LocalPath != "" {
		if err := os.Remove(run.LocalPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("could not delete the local backup file: %w", err)
		}
	}
	if run.DestinationDetail != "" {
		var job Job
		if run.JobID != "" {
			job, _ = s.GetJob(ctx, run.JobID)
		}
		if err := s.deleteDestinationObject(ctx, job, run.Destination, run.DestinationDetail); err != nil {
			return fmt.Errorf("could not delete the backup from %s: %w", destinationLabel(run.Destination), err)
		}
	}
	now := s.now().UTC().Format(time.RFC3339)
	if _, err := s.db.ExecContext(ctx, `UPDATE backup_runs SET deleted_at = ?, prune_error = '' WHERE id = ?`, now, run.ID); err != nil {
		return err
	}
	updated, err := s.GetRun(ctx, run.ID)
	if err == nil {
		s.emitRun(updated)
	}
	return nil
}
