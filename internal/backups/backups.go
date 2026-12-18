package backups

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"decora/internal/apperr"
	"decora/internal/databases"
	"decora/internal/settings"
)

const (
	TypeDatabase = "database"
	TypeFiles    = "files"

	ScheduleManual = "manual"
	ScheduleDaily  = "daily"
	ScheduleWeekly = "weekly"
)

// DatabaseRef points at a database source. It carries metadata only; any
// password stays in the existing secure storage (Databases service/keychain).
type DatabaseRef struct {
	DatabaseID string `json:"databaseId,omitempty"`
	Engine     string `json:"engine"`
	Database   string `json:"database"`
	Host       string `json:"host,omitempty"`
	Port       int    `json:"port,omitempty"`
	Username   string `json:"username,omitempty"`
}

type Job struct {
	ID                      string       `json:"id"`
	Name                    string       `json:"name"`
	Type                    string       `json:"type"`
	ServerID                string       `json:"serverId"`
	ServerName              string       `json:"serverName,omitempty"`
	DatabaseRef             *DatabaseRef `json:"databaseRef,omitempty"`
	SourcePath              string       `json:"sourcePath,omitempty"`
	ExcludePatterns         []string     `json:"excludePatterns,omitempty"`
	ScheduleKind            string       `json:"scheduleKind"`
	ScheduleTime            string       `json:"scheduleTime"`
	ScheduleWeekday         int          `json:"scheduleWeekday"`
	TargetLocalDir          string       `json:"targetLocalDir,omitempty"`
	TargetRemoteDir         string       `json:"targetRemoteDir,omitempty"`
	Destination             string       `json:"destination"`
	S3Endpoint              string       `json:"s3Endpoint,omitempty"`
	S3Region                string       `json:"s3Region,omitempty"`
	S3Bucket                string       `json:"s3Bucket,omitempty"`
	S3Prefix                string       `json:"s3Prefix,omitempty"`
	GDriveFolderID          string       `json:"gdriveFolderId,omitempty"`
	S3CredentialsStored     bool         `json:"s3CredentialsStored"`
	GDriveCredentialsStored bool         `json:"gdriveCredentialsStored"`
	KeepLastN               int          `json:"keepLastN"`
	KeepDays                int          `json:"keepDays"`
	Compression             bool         `json:"compression"`
	Enabled                 bool         `json:"enabled"`
	LastRun                 *Run         `json:"lastRun,omitempty"`
	NextDue                 string       `json:"nextDue,omitempty"`
	Overdue                 bool         `json:"overdue"`
	OverdueReason           string       `json:"overdueReason,omitempty"`
	LastFailed              bool         `json:"lastFailed"`
	CreatedAt               string       `json:"createdAt"`
	UpdatedAt               string       `json:"updatedAt"`
}

type JobInput struct {
	ID                       string       `json:"id,omitempty"`
	Name                     string       `json:"name"`
	Type                     string       `json:"type"`
	ServerID                 string       `json:"serverId"`
	DatabaseRef              *DatabaseRef `json:"databaseRef,omitempty"`
	SourcePath               string       `json:"sourcePath,omitempty"`
	ExcludePatterns          []string     `json:"excludePatterns,omitempty"`
	ScheduleKind             string       `json:"scheduleKind,omitempty"`
	ScheduleTime             string       `json:"scheduleTime,omitempty"`
	ScheduleWeekday          int          `json:"scheduleWeekday,omitempty"`
	TargetLocalDir           string       `json:"targetLocalDir,omitempty"`
	TargetRemoteDir          string       `json:"targetRemoteDir,omitempty"`
	Destination              string       `json:"destination,omitempty"`
	S3Endpoint               string       `json:"s3Endpoint,omitempty"`
	S3Region                 string       `json:"s3Region,omitempty"`
	S3Bucket                 string       `json:"s3Bucket,omitempty"`
	S3Prefix                 string       `json:"s3Prefix,omitempty"`
	GDriveFolderID           string       `json:"gdriveFolderId,omitempty"`
	S3AccessKeyID            string       `json:"s3AccessKeyId,omitempty"`
	S3SecretAccessKey        string       `json:"s3SecretAccessKey,omitempty"`
	GDriveServiceAccountJSON string       `json:"gdriveServiceAccountJson,omitempty"`
	KeepLastN                int          `json:"keepLastN,omitempty"`
	KeepDays                 int          `json:"keepDays,omitempty"`
	Compression              *bool        `json:"compression,omitempty"`
	Enabled                  *bool        `json:"enabled,omitempty"`
}

type Run struct {
	ID                string `json:"id"`
	JobID             string `json:"jobId,omitempty"`
	JobName           string `json:"jobName,omitempty"`
	ServerID          string `json:"serverId,omitempty"`
	ServerName        string `json:"serverName,omitempty"`
	Trigger           string `json:"trigger"`
	Status            string `json:"status"`
	ScheduledFor      string `json:"scheduledFor,omitempty"`
	StartedAt         string `json:"startedAt"`
	FinishedAt        string `json:"finishedAt,omitempty"`
	DurationMS        int64  `json:"durationMs"`
	SizeBytes         int64  `json:"sizeBytes"`
	ChecksumSHA256    string `json:"checksumSha256,omitempty"`
	LocalPath         string `json:"localPath,omitempty"`
	RemotePath        string `json:"remotePath,omitempty"`
	Destination       string `json:"destination,omitempty"`
	DestinationDetail string `json:"destinationDetail,omitempty"`
	FileName          string `json:"fileName,omitempty"`
	ErrorMessage      string `json:"errorMessage,omitempty"`
	ErrorDetail       string `json:"errorDetail,omitempty"`
	Verified          bool   `json:"verified"`
	CreatedByApp      bool   `json:"createdByApp"`
	PrunedAt          string `json:"prunedAt,omitempty"`
	PruneError        string `json:"pruneError,omitempty"`
	DeletedAt         string `json:"deletedAt,omitempty"`
}

type HistoryFilter struct {
	JobID    string `json:"jobId,omitempty"`
	ServerID string `json:"serverId,omitempty"`
	Status   string `json:"status,omitempty"`
	Search   string `json:"search,omitempty"`
	From     string `json:"from,omitempty"`
	To       string `json:"to,omitempty"`
	Limit    int    `json:"limit,omitempty"`
	Offset   int    `json:"offset,omitempty"`
}

type HistoryResult struct {
	Runs  []Run `json:"runs"`
	Total int   `json:"total"`
}

type BackupsSummary struct {
	TotalJobs        int    `json:"totalJobs"`
	RunningJobs      int    `json:"runningJobs"`
	FailedLastJobs   int    `json:"failedLastJobs"`
	OverdueJobs      int    `json:"overdueJobs"`
	MissedDue        int    `json:"missedDue"`
	LastSuccessAt    string `json:"lastSuccessAt,omitempty"`
	LastSuccessJob   string `json:"lastSuccessJob,omitempty"`
	LastSuccessRunID string `json:"lastSuccessRunId,omitempty"`
}

type Config struct {
	DefaultLocalDir    string
	HTTPClient         *http.Client
	GoogleTokenURL     string
	GoogleDriveBaseURL string
}

const (
	DefaultGoogleTokenURL     = "https://oauth2.googleapis.com/token"
	DefaultGoogleDriveBaseURL = "https://www.googleapis.com"
)

type DatabaseCredentials interface {
	Credentials(ctx context.Context, id string) (databases.Credentials, error)
}

type Service struct {
	db       *sql.DB
	dbCreds  DatabaseCredentials
	settings *settings.Service
	cfg      Config
	now      func() time.Time

	transport Transport
	secrets   SecretStore
	notifier  Notifier
	eventSink func(event string, payload any)

	runMu              sync.Mutex
	runCancels         map[string]context.CancelFunc
	restoreCancels     map[string]context.CancelFunc
	serverLocks        map[string]chan struct{}
	sem                chan struct{}
	overdueNotified    map[string]string
	alertMu            sync.Mutex
	schedulerStartedAt time.Time
	schedulerCancel    context.CancelFunc
}

func New(db *sql.DB, dbCreds DatabaseCredentials, st *settings.Service, cfg Config) *Service {
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{Timeout: 2 * time.Minute}
	}
	if cfg.GoogleTokenURL == "" {
		cfg.GoogleTokenURL = DefaultGoogleTokenURL
	}
	if cfg.GoogleDriveBaseURL == "" {
		cfg.GoogleDriveBaseURL = DefaultGoogleDriveBaseURL
	}
	return &Service{
		db:              db,
		dbCreds:         dbCreds,
		settings:        st,
		cfg:             cfg,
		now:             time.Now,
		secrets:         keyringStore{},
		notifier:        defaultNotifier{},
		runCancels:      map[string]context.CancelFunc{},
		restoreCancels:  map[string]context.CancelFunc{},
		serverLocks:     map[string]chan struct{}{},
		sem:             make(chan struct{}, 3),
		overdueNotified: map[string]string{},
	}
}

func (s *Service) SetTransport(transport Transport) {
	s.transport = transport
}

func (s *Service) SetSecretStore(store SecretStore) {
	if store != nil {
		s.secrets = store
	}
}

func (s *Service) SetNotifier(notifier Notifier) {
	if notifier != nil {
		s.notifier = notifier
	}
}

func (s *Service) SetEventSink(sink func(event string, payload any)) {
	s.eventSink = sink
}

func (s *Service) SetClock(now func() time.Time) {
	if now != nil {
		s.now = now
	}
}

const jobColumns = `j.id, j.name, j.type, j.server_id, COALESCE(srv.name,''),
	COALESCE(j.database_ref,''), COALESCE(j.source_path,''), COALESCE(j.exclude_patterns,'[]'),
	j.schedule_kind, j.schedule_time, j.schedule_weekday,
	j.target_local_dir, j.target_remote_dir, j.keep_last_n, j.keep_days,
	j.compression, j.enabled, j.created_at, j.updated_at,
	j.destination, j.s3_endpoint, j.s3_region, j.s3_bucket, j.s3_prefix, j.gdrive_folder_id,
	j.s3_access_configured, j.gdrive_access_configured`

const runColumns = `r.id, COALESCE(r.job_id,''), COALESCE(j.name,''),
	COALESCE(r.server_id, j.server_id, ''), COALESCE(srv.name,''),
	r.trigger_kind, r.status, COALESCE(r.scheduled_for,''),
	r.started_at, r.finished_at, r.duration_ms, r.size_bytes, r.checksum_sha256,
	r.local_path, r.remote_path, r.error_message, r.error_detail,
	r.verified, r.created_by_app, r.pruned_at, r.prune_error, r.deleted_at,
	r.destination, r.destination_detail, r.file_name`

func (s *Service) scanJob(row interface{ Scan(...any) error }) (Job, error) {
	var j Job
	var dbRef, excludes string
	var compression, enabled, s3Stored, gdriveStored int
	var err error
	err = row.Scan(&j.ID, &j.Name, &j.Type, &j.ServerID, &j.ServerName,
		&dbRef, &j.SourcePath, &excludes, &j.ScheduleKind, &j.ScheduleTime,
		&j.ScheduleWeekday, &j.TargetLocalDir, &j.TargetRemoteDir, &j.KeepLastN,
		&j.KeepDays, &compression, &enabled, &j.CreatedAt, &j.UpdatedAt,
		&j.Destination, &j.S3Endpoint, &j.S3Region, &j.S3Bucket, &j.S3Prefix,
		&j.GDriveFolderID, &s3Stored, &gdriveStored)
	if err != nil {
		return j, err
	}
	if strings.TrimSpace(dbRef) != "" {
		var ref DatabaseRef
		if json.Unmarshal([]byte(dbRef), &ref) == nil {
			j.DatabaseRef = &ref
		}
	}
	if excludes != "" {
		_ = json.Unmarshal([]byte(excludes), &j.ExcludePatterns)
	}
	if len(j.ExcludePatterns) == 0 {
		j.ExcludePatterns = []string{}
	}
	j.Compression = compression == 1
	j.Enabled = enabled == 1
	j.S3CredentialsStored = s3Stored == 1
	j.GDriveCredentialsStored = gdriveStored == 1
	return j, nil
}

func (s *Service) scanRun(row interface{ Scan(...any) error }) (Run, error) {
	var r Run
	var verified, createdByApp int
	err := row.Scan(&r.ID, &r.JobID, &r.JobName, &r.ServerID, &r.ServerName,
		&r.Trigger, &r.Status, &r.ScheduledFor, &r.StartedAt, &r.FinishedAt, &r.DurationMS,
		&r.SizeBytes, &r.ChecksumSHA256, &r.LocalPath, &r.RemotePath, &r.ErrorMessage,
		&r.ErrorDetail, &verified, &createdByApp, &r.PrunedAt, &r.PruneError, &r.DeletedAt,
		&r.Destination, &r.DestinationDetail, &r.FileName)
	if err != nil {
		return r, err
	}
	if r.JobID == "" && r.JobName == "" {
		r.JobName = "Safety backup"
	}
	r.Verified = verified == 1
	r.CreatedByApp = createdByApp == 1
	if r.FileName == "" {
		r.FileName = runFileName(r)
	}
	return r, nil
}

func runFileName(r Run) string {
	if r.LocalPath != "" {
		return filepath.Base(r.LocalPath)
	}
	if r.RemotePath != "" {
		return filepath.Base(r.RemotePath)
	}
	return ""
}

func (s *Service) ListJobs(ctx context.Context) ([]Job, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+jobColumns+` FROM backup_jobs j
		JOIN servers srv ON srv.id = j.server_id
		ORDER BY j.name COLLATE NOCASE, j.created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	jobs := []Job{}
	for rows.Next() {
		j, err := s.scanJob(rows)
		if err != nil {
			return nil, err
		}
		jobs = append(jobs, j)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range jobs {
		if err := s.decorateJob(ctx, &jobs[i]); err != nil {
			return nil, err
		}
	}
	return jobs, nil
}

func (s *Service) GetJob(ctx context.Context, id string) (Job, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+jobColumns+` FROM backup_jobs j
		JOIN servers srv ON srv.id = j.server_id WHERE j.id = ?`, id)
	j, err := s.scanJob(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Job{}, apperr.New("backup_job_not_found", "backup job not found")
	}
	if err != nil {
		return Job{}, err
	}
	if err := s.decorateJob(ctx, &j); err != nil {
		return Job{}, err
	}
	return j, nil
}

func (s *Service) decorateJob(ctx context.Context, j *Job) error {
	if last, err := s.latestRun(ctx, j.ID, ""); err != nil {
		return err
	} else {
		j.LastRun = last
	}
	j.LastFailed = j.LastRun != nil && j.LastRun.Status == "failed"
	if j.Enabled && j.ScheduleKind != ScheduleManual {
		j.NextDue = nextDue(*j, s.now())
	}
	baseline := j.CreatedAt
	threshold := scheduleThreshold(j.ScheduleKind)
	if success, err := s.latestRun(ctx, j.ID, "success"); err != nil {
		return err
	} else if success != nil {
		when := success.FinishedAt
		if when == "" {
			when = success.StartedAt
		}
		if when != "" {
			baseline = when
		}
	}
	if j.Enabled && j.ScheduleKind != ScheduleManual {
		if t, err := parseTime(baseline); err == nil {
			if s.now().Sub(t) > threshold {
				j.Overdue = true
				j.OverdueReason = "No successful backup in " + thresholdLabel(j.ScheduleKind)
			}
		}
	}
	return nil
}

func (s *Service) latestRun(ctx context.Context, jobID, status string) (*Run, error) {
	query := `SELECT ` + runColumns + ` FROM backup_runs r
		LEFT JOIN backup_jobs j ON j.id = r.job_id
		LEFT JOIN servers srv ON srv.id = COALESCE(r.server_id, j.server_id)
		WHERE r.job_id = ? AND r.deleted_at = ''`
	args := []any{jobID}
	if status != "" {
		query += ` AND r.status = ?`
		args = append(args, status)
	}
	query += ` ORDER BY r.started_at DESC, r.id DESC LIMIT 1`
	r, err := s.scanRun(s.db.QueryRowContext(ctx, query, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

func (s *Service) GetRun(ctx context.Context, id string) (Run, error) {
	r, err := s.scanRun(s.db.QueryRowContext(ctx, `SELECT `+runColumns+` FROM backup_runs r
		LEFT JOIN backup_jobs j ON j.id = r.job_id
		LEFT JOIN servers srv ON srv.id = COALESCE(r.server_id, j.server_id)
		WHERE r.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Run{}, apperr.New("backup_run_not_found", "backup run not found")
	}
	return r, err
}

func (s *Service) History(ctx context.Context, filter HistoryFilter) (HistoryResult, error) {
	where := []string{"r.deleted_at = ''"}
	args := []any{}
	if strings.TrimSpace(filter.JobID) != "" {
		where = append(where, "r.job_id = ?")
		args = append(args, strings.TrimSpace(filter.JobID))
	}
	if strings.TrimSpace(filter.ServerID) != "" {
		where = append(where, "COALESCE(r.server_id, j.server_id, '') = ?")
		args = append(args, strings.TrimSpace(filter.ServerID))
	}
	if strings.TrimSpace(filter.Status) != "" {
		where = append(where, "r.status = ?")
		args = append(args, strings.TrimSpace(filter.Status))
	}
	if strings.TrimSpace(filter.From) != "" {
		date := strings.TrimSpace(filter.From)
		if len(date) > 10 {
			date = date[:10]
		}
		where = append(where, "substr(r.started_at, 1, 10) >= ?")
		args = append(args, date)
	}
	if strings.TrimSpace(filter.To) != "" {
		date := strings.TrimSpace(filter.To)
		if len(date) > 10 {
			date = date[:10]
		}
		where = append(where, "substr(r.started_at, 1, 10) <= ?")
		args = append(args, date)
	}
	if strings.TrimSpace(filter.Search) != "" {
		like := "%" + strings.ToLower(strings.TrimSpace(filter.Search)) + "%"
		where = append(where, `(LOWER(COALESCE(j.name,'safety backup')) LIKE ?
			OR LOWER(COALESCE(srv.name,'')) LIKE ?
			OR LOWER(r.error_message) LIKE ?
			OR LOWER(r.local_path) LIKE ?
			OR LOWER(r.remote_path) LIKE ?
			OR LOWER(r.checksum_sha256) LIKE ?)`)
		args = append(args, like, like, like, like, like, like)
	}
	whereSQL := strings.Join(where, " AND ")
	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM backup_runs r
		LEFT JOIN backup_jobs j ON j.id = r.job_id
		LEFT JOIN servers srv ON srv.id = COALESCE(r.server_id, j.server_id)
		WHERE `+whereSQL, args...).Scan(&total); err != nil {
		return HistoryResult{}, err
	}
	limit := filter.Limit
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}
	queryArgs := append(append([]any{}, args...), limit, offset)
	rows, err := s.db.QueryContext(ctx, `SELECT `+runColumns+` FROM backup_runs r
		LEFT JOIN backup_jobs j ON j.id = r.job_id
		LEFT JOIN servers srv ON srv.id = COALESCE(r.server_id, j.server_id)
		WHERE `+whereSQL+`
		ORDER BY r.started_at DESC, r.id DESC LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return HistoryResult{}, err
	}
	defer rows.Close()
	out := HistoryResult{Runs: []Run{}, Total: total}
	for rows.Next() {
		r, err := s.scanRun(rows)
		if err != nil {
			return HistoryResult{}, err
		}
		out.Runs = append(out.Runs, r)
	}
	return out, rows.Err()
}

func (s *Service) SaveJob(ctx context.Context, in JobInput) (Job, error) {
	var existing Job
	if strings.TrimSpace(in.ID) != "" {
		var err error
		existing, err = s.GetJob(ctx, in.ID)
		if err != nil {
			return Job{}, err
		}
	}
	in = normaliseJobInput(in, existing)
	if err := s.validateJob(ctx, &in); err != nil {
		return Job{}, err
	}
	jobID := strings.TrimSpace(in.ID)
	if jobID == "" {
		jobID = uuid.NewString()
		in.ID = jobID
	}
	s3Stored := 0
	if existing.S3CredentialsStored {
		s3Stored = 1
	}
	gdriveStored := 0
	if existing.GDriveCredentialsStored {
		gdriveStored = 1
	}
	if in.Destination == DestinationS3 {
		access := strings.TrimSpace(in.S3AccessKeyID)
		secret := strings.TrimSpace(in.S3SecretAccessKey)
		if (access == "") != (secret == "") {
			return Job{}, apperr.New("backup_credentials_required", "enter both the S3 access key ID and secret access key")
		}
		if access != "" {
			if err := s.saveS3Credentials(jobID, access, secret); err != nil {
				return Job{}, err
			}
			s3Stored = 1
		} else if s3Stored == 0 {
			return Job{}, apperr.New("backup_credentials_required", "enter the S3 access key ID and secret access key")
		}
	}
	if in.Destination == DestinationGoogleDrive {
		raw := strings.TrimSpace(in.GDriveServiceAccountJSON)
		if raw != "" {
			if err := validateGoogleServiceAccount(raw); err != nil {
				return Job{}, apperr.New("backup_credentials_invalid", err.Error())
			}
			if err := s.saveGoogleCredentials(jobID, raw); err != nil {
				return Job{}, err
			}
			gdriveStored = 1
		} else if gdriveStored == 0 {
			return Job{}, apperr.New("backup_credentials_required", "enter the Google service account JSON")
		}
	}
	refJSON := ""
	if in.Type == TypeDatabase && in.DatabaseRef != nil {
		raw, _ := json.Marshal(in.DatabaseRef)
		refJSON = string(raw)
	}
	excludesJSON, _ := json.Marshal(nonNilStrings(in.ExcludePatterns))
	compression := 0
	if boolValue(in.Compression, true) {
		compression = 1
	}
	enabled := 0
	if boolValue(in.Enabled, true) {
		enabled = 1
	}
	now := s.now().UTC().Format(time.RFC3339)
	if strings.TrimSpace(existing.ID) == "" {
		_, err := s.db.ExecContext(ctx, `INSERT INTO backup_jobs
			(id, name, type, server_id, database_ref, source_path, exclude_patterns,
			 schedule_kind, schedule_time, schedule_weekday, target_local_dir, target_remote_dir,
			 keep_last_n, keep_days, compression, enabled, created_at, updated_at,
			 destination, s3_endpoint, s3_region, s3_bucket, s3_prefix, gdrive_folder_id,
			 s3_access_configured, gdrive_access_configured)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?,
			 ?, ?, ?, ?, ?, ?, ?, ?)`,
			jobID, in.Name, in.Type, in.ServerID, nullIfEmpty(refJSON), nullIfEmpty(in.SourcePath),
			string(excludesJSON), in.ScheduleKind, in.ScheduleTime, in.ScheduleWeekday,
			in.TargetLocalDir, in.TargetRemoteDir, in.KeepLastN, in.KeepDays,
			compression, enabled, now, now,
			in.Destination, in.S3Endpoint, in.S3Region, in.S3Bucket, in.S3Prefix,
			in.GDriveFolderID, s3Stored, gdriveStored)
		if err != nil {
			return Job{}, err
		}
		return s.GetJob(ctx, jobID)
	}
	_, err := s.db.ExecContext(ctx, `UPDATE backup_jobs SET
		name = ?, type = ?, server_id = ?, database_ref = ?, source_path = ?,
		exclude_patterns = ?, schedule_kind = ?, schedule_time = ?, schedule_weekday = ?,
		target_local_dir = ?, target_remote_dir = ?, keep_last_n = ?, keep_days = ?,
		compression = ?, enabled = ?, updated_at = ?,
		destination = ?, s3_endpoint = ?, s3_region = ?, s3_bucket = ?, s3_prefix = ?,
		gdrive_folder_id = ?, s3_access_configured = ?, gdrive_access_configured = ?
		WHERE id = ?`,
		in.Name, in.Type, in.ServerID, nullIfEmpty(refJSON), nullIfEmpty(in.SourcePath),
		string(excludesJSON), in.ScheduleKind, in.ScheduleTime, in.ScheduleWeekday,
		in.TargetLocalDir, in.TargetRemoteDir, in.KeepLastN, in.KeepDays,
		compression, enabled, now,
		in.Destination, in.S3Endpoint, in.S3Region, in.S3Bucket, in.S3Prefix,
		in.GDriveFolderID, s3Stored, gdriveStored, in.ID)
	if err != nil {
		return Job{}, err
	}
	return s.GetJob(ctx, in.ID)
}

func (s *Service) SetJobEnabled(ctx context.Context, id string, enabled bool) (Job, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE backup_jobs SET enabled = ?, updated_at = ? WHERE id = ?`,
		boolInt(enabled), s.now().UTC().Format(time.RFC3339), id)
	if err != nil {
		return Job{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Job{}, apperr.New("backup_job_not_found", "backup job not found")
	}
	return s.GetJob(ctx, id)
}

func (s *Service) DeleteJob(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM backup_jobs WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return apperr.New("backup_job_not_found", "backup job not found")
	}
	return nil
}

func (s *Service) Summary(ctx context.Context) (BackupsSummary, error) {
	jobs, err := s.ListJobs(ctx)
	if err != nil {
		return BackupsSummary{}, err
	}
	out := BackupsSummary{TotalJobs: len(jobs)}
	for _, job := range jobs {
		if job.LastRun != nil && job.LastRun.Status == "running" {
			out.RunningJobs++
		}
		if job.LastFailed {
			out.FailedLastJobs++
		}
		if job.Overdue {
			out.OverdueJobs++
		}
	}
	success, err := s.scanRun(s.db.QueryRowContext(ctx, `SELECT `+runColumns+` FROM backup_runs r
		LEFT JOIN backup_jobs j ON j.id = r.job_id
		LEFT JOIN servers srv ON srv.id = COALESCE(r.server_id, j.server_id)
		WHERE r.status = 'success' AND r.deleted_at = ''
		ORDER BY r.started_at DESC, r.id DESC LIMIT 1`))
	if err == nil {
		out.LastSuccessAt = success.FinishedAt
		if out.LastSuccessAt == "" {
			out.LastSuccessAt = success.StartedAt
		}
		out.LastSuccessJob = success.JobName
		out.LastSuccessRunID = success.ID
	} else if !errors.Is(err, sql.ErrNoRows) {
		return BackupsSummary{}, err
	}
	if missed, err := s.MissedDue(ctx); err != nil {
		return BackupsSummary{}, err
	} else {
		out.MissedDue = len(missed)
	}
	return out, nil
}

func normaliseJobInput(in JobInput, existing Job) JobInput {
	in.ID = strings.TrimSpace(in.ID)
	in.Name = strings.TrimSpace(in.Name)
	in.Type = strings.ToLower(strings.TrimSpace(in.Type))
	in.ServerID = strings.TrimSpace(in.ServerID)
	in.SourcePath = strings.TrimSpace(in.SourcePath)
	in.ScheduleKind = strings.ToLower(strings.TrimSpace(in.ScheduleKind))
	if in.ScheduleKind == "" {
		in.ScheduleKind = ScheduleManual
	}
	in.ScheduleTime = strings.TrimSpace(in.ScheduleTime)
	if in.ScheduleTime == "" {
		in.ScheduleTime = "02:00"
	}
	in.TargetLocalDir = strings.TrimSpace(in.TargetLocalDir)
	in.TargetRemoteDir = strings.TrimRight(strings.TrimSpace(in.TargetRemoteDir), "/")
	in.Destination = strings.ToLower(strings.TrimSpace(in.Destination))
	in.S3Endpoint = strings.TrimRight(strings.TrimSpace(in.S3Endpoint), "/")
	in.S3Region = strings.ToLower(strings.TrimSpace(in.S3Region))
	in.S3Bucket = strings.TrimSpace(in.S3Bucket)
	in.S3Prefix = strings.Trim(strings.TrimSpace(in.S3Prefix), "/")
	in.GDriveFolderID = strings.TrimSpace(in.GDriveFolderID)
	if in.Destination == "" {
		switch {
		case in.TargetLocalDir != "" && in.TargetRemoteDir != "":
			in.Destination = DestinationBoth
		case in.TargetRemoteDir != "":
			in.Destination = DestinationServer
		case in.TargetLocalDir != "":
			in.Destination = DestinationLocal
		}
	}
	switch in.Destination {
	case DestinationServer:
		in.TargetLocalDir = ""
	case DestinationLocal:
		in.TargetRemoteDir = ""
	case DestinationS3, DestinationGoogleDrive:
		in.TargetLocalDir = ""
		in.TargetRemoteDir = ""
	}
	in.ExcludePatterns = cleanPatterns(in.ExcludePatterns)
	if in.Type == TypeFiles {
		in.DatabaseRef = nil
	}
	if in.Type == TypeDatabase {
		in.SourcePath = ""
		in.ExcludePatterns = nil
	}
	if in.ScheduleKind != ScheduleWeekly {
		in.ScheduleWeekday = 0
	}
	if in.Compression == nil {
		if existing.ID != "" {
			v := existing.Compression
			in.Compression = &v
		} else {
			v := true
			in.Compression = &v
		}
	}
	if in.Enabled == nil {
		if existing.ID != "" {
			v := existing.Enabled
			in.Enabled = &v
		} else {
			v := true
			in.Enabled = &v
		}
	}
	if in.KeepLastN < 0 {
		in.KeepLastN = 0
	}
	if in.KeepDays < 0 {
		in.KeepDays = 0
	}
	return in
}

func (s *Service) validateJob(ctx context.Context, in *JobInput) error {
	if in.Name == "" {
		return apperr.New("backup_name_required", "backup job name is required")
	}
	if in.Type != TypeDatabase && in.Type != TypeFiles {
		return apperr.New("backup_type_invalid", "type must be database or files")
	}
	if in.ServerID == "" {
		return apperr.New("backup_server_required", "choose a server")
	}
	var serverCount int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM servers WHERE id = ?`, in.ServerID).Scan(&serverCount); err != nil {
		return err
	}
	if serverCount == 0 {
		return apperr.New("backup_server_not_found", "choose an existing server")
	}
	switch in.ScheduleKind {
	case ScheduleManual:
	case ScheduleDaily, ScheduleWeekly:
		t, err := time.Parse("15:04", in.ScheduleTime)
		if err != nil {
			return apperr.New("backup_schedule_time_invalid", "schedule time must be HH:MM")
		}
		in.ScheduleTime = t.Format("15:04")
		if in.ScheduleKind == ScheduleWeekly && (in.ScheduleWeekday < 0 || in.ScheduleWeekday > 6) {
			return apperr.New("backup_schedule_weekday_invalid", "weekday must be between 0 and 6")
		}
	default:
		return apperr.New("backup_schedule_invalid", "schedule must be manual, daily or weekly")
	}
	switch in.Destination {
	case "":
		return apperr.New("backup_target_required", "choose a destination")
	case DestinationServer:
		if in.TargetRemoteDir == "" {
			return apperr.New("backup_target_required", "choose the on-server backup folder")
		}
	case DestinationLocal:
		if in.TargetLocalDir == "" {
			return apperr.New("backup_target_required", "choose the local download folder")
		}
	case DestinationBoth:
		if in.TargetLocalDir == "" || in.TargetRemoteDir == "" {
			return apperr.New("backup_target_required", "choose both a local folder and an on-server folder")
		}
	case DestinationS3:
		if in.S3Endpoint == "" {
			return apperr.New("backup_s3_endpoint_required", "enter the S3 endpoint URL")
		}
		lower := strings.ToLower(in.S3Endpoint)
		if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
			return apperr.New("backup_s3_endpoint_invalid", "the S3 endpoint must start with http:// or https://")
		}
		if in.S3Bucket == "" {
			return apperr.New("backup_s3_bucket_required", "enter the S3 bucket name")
		}
		if strings.ContainsAny(in.S3Bucket, "/\\ \t\r\n") {
			return apperr.New("backup_s3_bucket_invalid", "enter a valid S3 bucket name")
		}
	case DestinationGoogleDrive:
		if in.GDriveFolderID == "" {
			return apperr.New("backup_gdrive_folder_required", "enter the Google Drive folder ID")
		}
		if strings.ContainsAny(in.GDriveFolderID, " \t\r\n") {
			return apperr.New("backup_gdrive_folder_invalid", "enter a valid Google Drive folder ID")
		}
	default:
		return apperr.New("backup_destination_invalid", "destination must be server, local, s3 or google_drive")
	}
	switch in.Destination {
	case DestinationLocal:
		if in.TargetLocalDir != "" && !isLocalPath(in.TargetLocalDir) {
			return apperr.New("backup_local_dir_invalid", "local folder must be an absolute path")
		}
	case DestinationServer:
		if in.TargetRemoteDir != "" {
			if err := validateRemoteDir(in.TargetRemoteDir); err != nil {
				return err
			}
		}
	case DestinationBoth:
		if in.TargetLocalDir != "" && !isLocalPath(in.TargetLocalDir) {
			return apperr.New("backup_local_dir_invalid", "local folder must be an absolute path")
		}
		if in.TargetRemoteDir != "" {
			if err := validateRemoteDir(in.TargetRemoteDir); err != nil {
				return err
			}
		}
	}
	if in.Type == TypeFiles {
		if in.SourcePath == "" {
			return apperr.New("backup_source_required", "enter the server folder path to back up")
		}
		if err := validateRemotePath(in.SourcePath); err != nil {
			return apperr.New("backup_source_invalid", "server folder path must be an absolute path like /var/www/app/storage")
		}
		return nil
	}
	return s.normaliseDatabaseRef(ctx, in)
}

func (s *Service) normaliseDatabaseRef(ctx context.Context, in *JobInput) error {
	if in.DatabaseRef == nil {
		return apperr.New("backup_database_required", "choose a database")
	}
	ref := *in.DatabaseRef
	ref.DatabaseID = strings.TrimSpace(ref.DatabaseID)
	ref.Engine = strings.ToLower(strings.TrimSpace(ref.Engine))
	ref.Database = strings.TrimSpace(ref.Database)
	ref.Host = strings.TrimSpace(ref.Host)
	ref.Username = strings.TrimSpace(ref.Username)
	if ref.DatabaseID != "" {
		if s.dbCreds == nil {
			return apperr.New("backup_database_not_found", "the selected database connection was not found")
		}
		creds, err := s.dbCreds.Credentials(ctx, ref.DatabaseID)
		if err != nil {
			return apperr.New("backup_database_not_found", "the selected database connection was not found")
		}
		if strings.TrimSpace(creds.ServerID) != "" && creds.ServerID != in.ServerID {
			return apperr.New("backup_database_server_mismatch", "the selected database connection belongs to another server")
		}
		if ref.Engine == "" {
			ref.Engine = creds.Engine
		}
		if ref.Database == "" {
			ref.Database = creds.DatabaseName
		}
		if ref.Host == "" {
			ref.Host = creds.Host
		}
		if ref.Port == 0 {
			ref.Port = creds.Port
		}
		if ref.Username == "" {
			ref.Username = creds.Username
		}
	}
	ref.Engine = strings.ToLower(strings.TrimSpace(ref.Engine))
	switch ref.Engine {
	case "postgresql", "mysql", "mongodb", "redis":
	case "sqlite":
		return apperr.New("backup_engine_unsupported", "SQLite connections cannot be dumped over SSH; use a Files job for the database file")
	default:
		return apperr.New("backup_engine_invalid", "engine must be postgresql, mysql, mongodb or redis")
	}
	if ref.Database == "" && ref.Engine != "redis" {
		return apperr.New("backup_database_name_required", "database name is required")
	}
	if ref.Engine == "redis" && ref.Database == "" {
		ref.Database = "0"
	}
	if ref.Host == "" {
		ref.Host = "127.0.0.1"
	}
	if ref.Port == 0 {
		ref.Port = defaultPort(ref.Engine)
	}
	in.DatabaseRef = &ref
	return nil
}

func defaultPort(engine string) int {
	switch engine {
	case "postgresql", "postgres":
		return 5432
	case "mysql", "mariadb":
		return 3306
	case "mongodb":
		return 27017
	case "redis":
		return 6379
	}
	return 0
}

func nextDue(job Job, now time.Time) string {
	if job.ScheduleKind == ScheduleManual {
		return ""
	}
	hour, minute, ok := parseScheduleTime(job.ScheduleTime)
	if !ok {
		return ""
	}
	loc := now.Location()
	base := time.Date(now.Year(), now.Month(), now.Day(), hour, minute, 0, 0, loc)
	if job.ScheduleKind == ScheduleDaily {
		if !base.After(now) {
			base = base.AddDate(0, 0, 1)
		}
		return base.Format(time.RFC3339)
	}
	delta := (job.ScheduleWeekday - int(now.Weekday()) + 7) % 7
	candidate := base.AddDate(0, 0, delta)
	if !candidate.After(now) {
		candidate = candidate.AddDate(0, 0, 7)
	}
	return candidate.Format(time.RFC3339)
}

func parseScheduleTime(value string) (int, int, bool) {
	t, err := time.Parse("15:04", strings.TrimSpace(value))
	if err != nil {
		return 0, 0, false
	}
	return t.Hour(), t.Minute(), true
}

func scheduleThreshold(kind string) time.Duration {
	if kind == ScheduleWeekly {
		return 8 * 24 * time.Hour
	}
	return 48 * time.Hour
}

func thresholdLabel(kind string) string {
	if kind == ScheduleWeekly {
		return "8 days"
	}
	return "48 hours"
}

func parseTime(value string) (time.Time, error) {
	return time.Parse(time.RFC3339, strings.TrimSpace(value))
}

func validateRemoteDir(dir string) error {
	if err := validateRemotePath(dir); err != nil {
		return apperr.New("backup_remote_dir_invalid", "on-server folder must be an absolute path like /var/backups/decora")
	}
	return nil
}

func validateRemotePath(path string) error {
	if !strings.HasPrefix(path, "/") || strings.Contains(path, "..") {
		return errors.New("invalid remote path")
	}
	return nil
}

func isLocalPath(path string) bool {
	if path == "~" || strings.HasPrefix(path, "~/") {
		return true
	}
	return filepath.IsAbs(path)
}

func cleanPatterns(list []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, item := range list {
		item = strings.TrimSpace(item)
		if item == "" || seen[item] {
			continue
		}
		seen[item] = true
		out = append(out, item)
	}
	return out
}

func nonNilStrings(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}

func boolValue(v *bool, fallback bool) bool {
	if v == nil {
		return fallback
	}
	return *v
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func nullIfEmpty(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}
