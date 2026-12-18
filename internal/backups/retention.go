package backups

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"decora/internal/apperr"
)

type RetentionItem struct {
	RunID             string `json:"runId"`
	JobID             string `json:"jobId"`
	JobName           string `json:"jobName"`
	FileName          string `json:"fileName"`
	LocalPath         string `json:"localPath,omitempty"`
	RemotePath        string `json:"remotePath,omitempty"`
	Destination       string `json:"destination,omitempty"`
	DestinationDetail string `json:"destinationDetail,omitempty"`
	SizeBytes         int64  `json:"sizeBytes"`
	StartedAt         string `json:"startedAt"`
	Checksum          string `json:"checksumSha256,omitempty"`
}

type RetentionFailure struct {
	RunID    string `json:"runId"`
	FileName string `json:"fileName"`
	Error    string `json:"error"`
}

type RetentionResult struct {
	Removed []RetentionItem    `json:"removed"`
	Failed  []RetentionFailure `json:"failed"`
	Kept    int                `json:"kept"`
}

// computeSurplus lists successful Daystack-created runs beyond the job's
// retention rule. offset gives room for an in-progress run that will be newer
// than every row already in the database.
func (s *Service) computeSurplus(ctx context.Context, job Job, offset int) ([]RetentionItem, error) {
	if job.KeepLastN <= 0 && job.KeepDays <= 0 {
		return []RetentionItem{}, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+runColumns+` FROM backup_runs r
		LEFT JOIN backup_jobs j ON j.id = r.job_id
		LEFT JOIN servers srv ON srv.id = COALESCE(r.server_id, j.server_id)
		WHERE r.job_id = ? AND r.status = 'success' AND r.deleted_at = ''
			AND r.created_by_app = 1 AND r.pruned_at = ''
			AND (r.local_path <> '' OR r.remote_path <> '' OR r.destination_detail <> '')
		ORDER BY r.started_at DESC, r.id DESC`, job.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	runs := []Run{}
	for rows.Next() {
		r, err := s.scanRun(rows)
		if err != nil {
			return nil, err
		}
		runs = append(runs, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	now := s.now()
	surplus := []RetentionItem{}
	for idx, run := range runs {
		effectiveIndex := idx + offset
		keep := false
		if job.KeepLastN > 0 && effectiveIndex < job.KeepLastN {
			keep = true
		}
		if job.KeepDays > 0 {
			if started, err := parseTime(run.StartedAt); err == nil {
				if now.Sub(started) < time.Duration(job.KeepDays)*24*time.Hour {
					keep = true
				}
			} else {
				keep = true
			}
		}
		if keep {
			continue
		}
		surplus = append(surplus, RetentionItem{
			RunID: run.ID, JobID: job.ID, JobName: run.JobName,
			FileName: run.FileName, LocalPath: run.LocalPath,
			RemotePath: run.RemotePath, Destination: run.Destination,
			DestinationDetail: run.DestinationDetail, SizeBytes: run.SizeBytes,
			StartedAt: run.StartedAt, Checksum: run.ChecksumSHA256,
		})
	}
	return surplus, nil
}

// PreviewRetention returns the exact list of Daystack-created backups that the
// job's retention rule would remove right now.
func (s *Service) PreviewRetention(ctx context.Context, jobID string) ([]RetentionItem, error) {
	job, err := s.GetJob(ctx, jobID)
	if err != nil {
		return nil, err
	}
	return s.computeSurplus(ctx, job, 0)
}

// CleanRetention deletes only the backups the owner confirmed from a preview.
// Any run id that is not currently surplus is rejected.
func (s *Service) CleanRetention(ctx context.Context, jobID string, runIDs []string) (RetentionResult, error) {
	job, err := s.GetJob(ctx, jobID)
	if err != nil {
		return RetentionResult{}, err
	}
	if len(runIDs) == 0 {
		return RetentionResult{}, apperr.New("backup_retention_empty", "choose at least one backup to remove")
	}
	surplus, err := s.computeSurplus(ctx, job, 0)
	if err != nil {
		return RetentionResult{}, err
	}
	byID := map[string]RetentionItem{}
	for _, item := range surplus {
		byID[item.RunID] = item
	}
	items := make([]RetentionItem, 0, len(runIDs))
	seen := map[string]bool{}
	for _, id := range runIDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		item, ok := byID[id]
		if !ok {
			return RetentionResult{}, apperr.New("backup_retention_not_surplus", "that backup is no longer eligible for cleanup")
		}
		items = append(items, item)
	}
	remaining := map[string]bool{}
	for _, item := range surplus {
		if !seen[item.RunID] {
			remaining[item.RunID] = true
		}
	}
	return s.deleteRetentionItems(ctx, job, items, len(remaining))
}

func (s *Service) deleteRetentionItems(ctx context.Context, job Job, items []RetentionItem, kept int) (RetentionResult, error) {
	result := RetentionResult{Removed: []RetentionItem{}, Failed: []RetentionFailure{}, Kept: kept}
	for _, item := range items {
		var failures []string
		if item.LocalPath != "" {
			if err := os.Remove(item.LocalPath); err != nil && !errors.Is(err, os.ErrNotExist) {
				failures = append(failures, "local file: "+err.Error())
			}
		}
		if item.RemotePath != "" {
			if s.transport == nil {
				failures = append(failures, "server file: the SSH connection layer is not available")
			} else if err := s.transport.RemoveBackupFile(ctx, job.ServerID, item.RemotePath); err != nil && !isRemoteNotExist(err) {
				failures = append(failures, "server file: "+err.Error())
			}
		}
		if item.DestinationDetail != "" {
			if err := s.deleteDestinationObject(ctx, job, item.Destination, item.DestinationDetail); err != nil {
				failures = append(failures, destinationLabel(item.Destination)+" file: "+err.Error())
			}
		}
		if len(failures) > 0 {
			msg := strings.Join(failures, "; ")
			_, _ = s.db.ExecContext(context.Background(), `UPDATE backup_runs
				SET prune_error = ? WHERE id = ?`, msg, item.RunID)
			result.Failed = append(result.Failed, RetentionFailure{
				RunID: item.RunID, FileName: item.FileName, Error: msg,
			})
			continue
		}
		now := s.now().UTC().Format(time.RFC3339)
		if _, err := s.db.ExecContext(context.Background(), `UPDATE backup_runs
			SET pruned_at = ?, prune_error = '' WHERE id = ?`, now, item.RunID); err != nil {
			result.Failed = append(result.Failed, RetentionFailure{
				RunID: item.RunID, FileName: item.FileName, Error: err.Error(),
			})
			continue
		}
		result.Removed = append(result.Removed, item)
	}
	return result, nil
}

func (s *Service) autoRetention(ctx context.Context, job Job) {
	items, err := s.computeSurplus(ctx, job, 1)
	if err != nil {
		return
	}
	if len(items) == 0 {
		return
	}
	result, _ := s.deleteRetentionItems(ctx, job, items, 0)
	if s.eventSink != nil {
		s.eventSink("backups:retention", map[string]any{
			"jobId": job.ID, "jobName": job.Name, "result": result,
		})
	}
}

func isRemoteNotExist(err error) bool {
	if err == nil {
		return false
	}
	lower := strings.ToLower(err.Error())
	return strings.Contains(lower, "no such file") || strings.Contains(lower, "not exist") ||
		strings.Contains(lower, "not found") || strings.Contains(lower, "sshrxno such file") ||
		strings.Contains(lower, "nonexistent")
}

var _ = fmt.Sprintf
