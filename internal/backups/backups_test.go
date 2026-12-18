package backups_test

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"decora/internal/apperr"
	"decora/internal/backups"
	"decora/internal/databases"
	"decora/internal/settings"
	"decora/internal/store"
)

type fakeDBCreds struct {
	byID map[string]databases.Credentials
}

func (f fakeDBCreds) Credentials(ctx context.Context, id string) (databases.Credentials, error) {
	creds, ok := f.byID[id]
	if !ok {
		return databases.Credentials{}, errors.New("database not found")
	}
	return creds, nil
}

func newService(t *testing.T, now time.Time) (*backups.Service, *store.Store, func()) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	creds := fakeDBCreds{byID: map[string]databases.Credentials{
		"db-pg": {
			ID: "db-pg", Name: "Prod PG", Engine: "postgresql", Host: "127.0.0.1",
			Port: 5432, Username: "app", Password: "pg-secret-123", DatabaseName: "appdb", ServerID: "srv-1",
		},
		"db-mysql": {
			ID: "db-mysql", Name: "Prod MySQL", Engine: "mysql", Host: "10.0.0.5",
			Port: 3306, Username: "root", Password: "my-secret-456", DatabaseName: "analytics", ServerID: "srv-1",
		},
		"db-good": {
			ID: "db-good", Name: "Good MySQL", Engine: "mysql", Host: "10.0.0.5",
			Port: 3306, Username: "root", Password: "good-secret-789", DatabaseName: "gooddb", ServerID: "srv-1",
		},
		"db-other": {
			ID: "db-other", Name: "Staging PG", Engine: "postgresql", Host: "127.0.0.1",
			Port: 5432, Username: "app", Password: "stage-secret-000", DatabaseName: "staging", ServerID: "srv-2",
		},
		"db-sqlite": {
			ID: "db-sqlite", Name: "Local", Engine: "sqlite", FilePath: "/tmp/x.db", ServerID: "srv-1",
		},
	}}
	cfg := backups.Config{DefaultLocalDir: filepath.Join(t.TempDir(), "backups")}
	clock := func() time.Time { return now }
	svc := backups.New(st.DB, creds, settings.New(st.DB), cfg)
	svc.SetClock(clock)
	return svc, st, func() { _ = st.Close() }
}

func seedServer(t *testing.T, st *store.Store, id, name string) {
	t.Helper()
	now := "2026-12-17T00:00:00Z"
	if _, err := st.DB.Exec(`INSERT INTO servers
		(id, name, host, port, username, auth_type, sort_order, created_at, updated_at)
		VALUES (?, ?, '127.0.0.1', 22, 'root', 'password', 0, ?, ?)`, id, name, now, now); err != nil {
		t.Fatal(err)
	}
}

func codeOf(err error) string {
	var target *apperr.Error
	if errors.As(err, &target) {
		return target.Code
	}
	return ""
}

func boolPtr(v bool) *bool { return &v }

func TestBackupJobCRUDAndDefaults(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	svc, st, closeStore := newService(t, now)
	defer closeStore()
	seedServer(t, st, "srv-1", "Production VPS")

	created, err := svc.SaveJob(ctx, backups.JobInput{
		Name: "App files", Type: "files", ServerID: "srv-1",
		SourcePath: "/var/www/app/storage", ExcludePatterns: []string{"*.log", " node_modules ", "", "*.log"},
		ScheduleKind: "daily", ScheduleTime: "2:30",
		TargetLocalDir: filepath.Join(t.TempDir(), "local"), TargetRemoteDir: "/var/backups/decora/",
		KeepLastN: 3, KeepDays: 30,
	})
	if err != nil {
		t.Fatalf("create files job: %v", err)
	}
	if created.ServerName != "Production VPS" {
		t.Errorf("serverName = %q", created.ServerName)
	}
	if !created.Compression || !created.Enabled {
		t.Errorf("defaults compression=%v enabled=%v, want true/true", created.Compression, created.Enabled)
	}
	if created.ScheduleTime != "02:30" {
		t.Errorf("scheduleTime = %q, want 02:30", created.ScheduleTime)
	}
	if created.TargetRemoteDir != "/var/backups/decora" {
		t.Errorf("remote dir = %q", created.TargetRemoteDir)
	}
	if len(created.ExcludePatterns) != 2 || created.ExcludePatterns[0] != "*.log" || created.ExcludePatterns[1] != "node_modules" {
		t.Errorf("excludes = %v", created.ExcludePatterns)
	}
	if created.NextDue != "2026-12-18T02:30:00Z" {
		t.Errorf("nextDue = %q, want 2026-12-18T02:30:00Z", created.NextDue)
	}

	if _, err := svc.SetJobEnabled(ctx, created.ID, false); err != nil {
		t.Fatal(err)
	}
	updated, err := svc.SaveJob(ctx, backups.JobInput{
		ID: created.ID, Name: "App storage files", Type: "files", ServerID: "srv-1",
		SourcePath: "/var/www/app/storage", ScheduleKind: "manual",
		TargetLocalDir: created.TargetLocalDir, TargetRemoteDir: created.TargetRemoteDir,
		KeepLastN: 5, KeepDays: 0, Compression: boolPtr(false),
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated.Name != "App storage files" || updated.Enabled {
		t.Errorf("updated = %+v", updated)
	}
	if updated.Compression {
		t.Error("compression false was not saved")
	}
	if updated.NextDue != "" {
		t.Errorf("manual nextDue = %q, want empty", updated.NextDue)
	}
	// Omitting pointers on update keeps the stored compression/enabled values.
	again, err := svc.SaveJob(ctx, backups.JobInput{
		ID: created.ID, Name: "App storage files", Type: "files", ServerID: "srv-1",
		SourcePath: "/var/www/app/storage", ScheduleKind: "manual",
		TargetLocalDir: created.TargetLocalDir, TargetRemoteDir: created.TargetRemoteDir,
	})
	if err != nil {
		t.Fatal(err)
	}
	if again.Enabled || again.Compression {
		t.Errorf("omitted booleans reset stored values: %+v", again)
	}
	if err := svc.DeleteJob(ctx, created.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GetJob(ctx, created.ID); codeOf(err) != "backup_job_not_found" {
		t.Errorf("get deleted job err = %v", err)
	}
}

func TestBackupJobValidation(t *testing.T) {
	ctx := context.Background()
	svc, st, closeStore := newService(t, time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC))
	defer closeStore()
	seedServer(t, st, "srv-1", "Prod")
	local := filepath.Join(t.TempDir(), "local")

	cases := []struct {
		name string
		in   backups.JobInput
		code string
	}{
		{"missing name", backups.JobInput{Type: "files", ServerID: "srv-1", SourcePath: "/data", TargetLocalDir: local}, "backup_name_required"},
		{"bad type", backups.JobInput{Name: "x", Type: "other", ServerID: "srv-1", TargetLocalDir: local}, "backup_type_invalid"},
		{"missing server", backups.JobInput{Name: "x", Type: "files", SourcePath: "/data", TargetLocalDir: local}, "backup_server_required"},
		{"missing server row", backups.JobInput{Name: "x", Type: "files", ServerID: "missing", SourcePath: "/data", TargetLocalDir: local}, "backup_server_not_found"},
		{"no target", backups.JobInput{Name: "x", Type: "files", ServerID: "srv-1", SourcePath: "/data"}, "backup_target_required"},
		{"relative local", backups.JobInput{Name: "x", Type: "files", ServerID: "srv-1", SourcePath: "/data", TargetLocalDir: "relative"}, "backup_local_dir_invalid"},
		{"relative remote", backups.JobInput{Name: "x", Type: "files", ServerID: "srv-1", SourcePath: "/data", TargetRemoteDir: "backups"}, "backup_remote_dir_invalid"},
		{"bad schedule", backups.JobInput{Name: "x", Type: "files", ServerID: "srv-1", SourcePath: "/data", TargetLocalDir: local, ScheduleKind: "hourly"}, "backup_schedule_invalid"},
		{"bad time", backups.JobInput{Name: "x", Type: "files", ServerID: "srv-1", SourcePath: "/data", TargetLocalDir: local, ScheduleKind: "daily", ScheduleTime: "25:00"}, "backup_schedule_time_invalid"},
		{"bad weekday", backups.JobInput{Name: "x", Type: "files", ServerID: "srv-1", SourcePath: "/data", TargetLocalDir: local, ScheduleKind: "weekly", ScheduleWeekday: 8}, "backup_schedule_weekday_invalid"},
		{"missing source", backups.JobInput{Name: "x", Type: "files", ServerID: "srv-1", TargetLocalDir: local}, "backup_source_required"},
		{"relative source", backups.JobInput{Name: "x", Type: "files", ServerID: "srv-1", SourcePath: "var/data", TargetLocalDir: local}, "backup_source_invalid"},
		{"missing db ref", backups.JobInput{Name: "x", Type: "database", ServerID: "srv-1", TargetLocalDir: local}, "backup_database_required"},
		{"db not found", backups.JobInput{Name: "x", Type: "database", ServerID: "srv-1", TargetLocalDir: local, DatabaseRef: &backups.DatabaseRef{DatabaseID: "nope"}}, "backup_database_not_found"},
		{"db other server", backups.JobInput{Name: "x", Type: "database", ServerID: "srv-1", TargetLocalDir: local, DatabaseRef: &backups.DatabaseRef{DatabaseID: "db-other"}}, "backup_database_server_mismatch"},
		{"sqlite db", backups.JobInput{Name: "x", Type: "database", ServerID: "srv-1", TargetLocalDir: local, DatabaseRef: &backups.DatabaseRef{DatabaseID: "db-sqlite"}}, "backup_engine_unsupported"},
		{"bad engine", backups.JobInput{Name: "x", Type: "database", ServerID: "srv-1", TargetLocalDir: local, DatabaseRef: &backups.DatabaseRef{Engine: "oracle", Database: "x"}}, "backup_engine_invalid"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := svc.SaveJob(ctx, tc.in); codeOf(err) != tc.code {
				t.Errorf("code = %q, want %q (err %v)", codeOf(err), tc.code, err)
			}
		})
	}
}

func TestBackupDatabaseRefAndNoCredentialsInBackupTables(t *testing.T) {
	ctx := context.Background()
	svc, st, closeStore := newService(t, time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC))
	defer closeStore()
	seedServer(t, st, "srv-1", "Prod")
	local := filepath.Join(t.TempDir(), "local")

	pg, err := svc.SaveJob(ctx, backups.JobInput{
		Name: "PostgreSQL nightly", Type: "database", ServerID: "srv-1",
		DatabaseRef:  &backups.DatabaseRef{DatabaseID: "db-pg"},
		ScheduleKind: "weekly", ScheduleWeekday: 1, ScheduleTime: "03:15",
		TargetLocalDir: local, TargetRemoteDir: "/var/backups/decora",
		KeepLastN: 7, KeepDays: 30,
	})
	if err != nil {
		t.Fatalf("create pg job: %v", err)
	}
	if pg.DatabaseRef == nil || pg.DatabaseRef.Engine != "postgresql" ||
		pg.DatabaseRef.Database != "appdb" || pg.DatabaseRef.Host != "127.0.0.1" ||
		pg.DatabaseRef.Port != 5432 || pg.DatabaseRef.Username != "app" {
		t.Errorf("database ref = %+v", pg.DatabaseRef)
	}
	if pg.NextDue == "" {
		t.Error("weekly job next due missing")
	}
	if parsed, err := time.Parse(time.RFC3339, pg.NextDue); err != nil || parsed.Weekday() != time.Monday {
		t.Errorf("weekly nextDue = %q, err %v", pg.NextDue, err)
	}

	if _, err := svc.SaveJob(ctx, backups.JobInput{
		Name: "MySQL nightly", Type: "database", ServerID: "srv-1",
		DatabaseRef:    &backups.DatabaseRef{DatabaseID: "db-mysql"},
		TargetLocalDir: local,
	}); err != nil {
		t.Fatalf("create mysql job: %v", err)
	}

	// Backup tables must never gain credential columns.
	for _, table := range []string{"backup_jobs", "backup_runs", "backup_restores"} {
		rows, err := st.DB.Query(`PRAGMA table_info(` + table + `)`)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var cid, notNull, pk int
			var name, typeName, defaultVal any
			if err := rows.Scan(&cid, &name, &typeName, &notNull, &defaultVal, &pk); err != nil {
				rows.Close()
				t.Fatal(err)
			}
			col := strings.ToLower(name.(string))
			if strings.Contains(col, "password") || strings.Contains(col, "secret") || strings.Contains(col, "credential") {
				t.Errorf("credential-like column %s.%s", table, col)
			}
		}
		rows.Close()
	}
	var count int
	if err := st.DB.QueryRow(`SELECT COUNT(*) FROM backup_jobs`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Errorf("jobs = %d, want 2", count)
	}
}

func TestBackupJobsListOverdueSummaryAndDeletedServer(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	svc, st, closeStore := newService(t, now)
	defer closeStore()
	seedServer(t, st, "srv-1", "Prod")
	seedServer(t, st, "srv-2", "Stage")
	local := filepath.Join(t.TempDir(), "local")

	daily, err := svc.SaveJob(ctx, backups.JobInput{
		Name: "Daily files", Type: "files", ServerID: "srv-1", SourcePath: "/data",
		ScheduleKind: "daily", ScheduleTime: "02:00", TargetLocalDir: local,
	})
	if err != nil {
		t.Fatal(err)
	}
	weekly, err := svc.SaveJob(ctx, backups.JobInput{
		Name: "Weekly files", Type: "files", ServerID: "srv-2", SourcePath: "/data",
		ScheduleKind: "weekly", ScheduleWeekday: 5, ScheduleTime: "04:00", TargetLocalDir: local,
	})
	if err != nil {
		t.Fatal(err)
	}
	manual, err := svc.SaveJob(ctx, backups.JobInput{
		Name: "Manual files", Type: "files", ServerID: "srv-1", SourcePath: "/data",
		TargetLocalDir: local,
	})
	if err != nil {
		t.Fatal(err)
	}

	// No backup yet and fresh job is not overdue.
	got, err := svc.GetJob(ctx, daily.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Overdue {
		t.Error("fresh daily job should not be overdue")
	}

	// Advance 49 hours: daily is overdue, weekly is not.
	now = now.Add(49 * time.Hour)
	svc.SetClock(func() time.Time { return now })
	got, _ = svc.GetJob(ctx, daily.ID)
	if !got.Overdue || !strings.Contains(got.OverdueReason, "48 hours") {
		t.Errorf("daily overdue = %v / %q", got.Overdue, got.OverdueReason)
	}
	week, _ := svc.GetJob(ctx, weekly.ID)
	if week.Overdue {
		t.Error("weekly job should not be overdue after 49 hours")
	}

	// Seed a successful run for the daily job; overdue clears and summary shows it.
	if _, err := st.DB.Exec(`INSERT INTO backup_runs
		(id, job_id, server_id, trigger_kind, status, started_at, finished_at, duration_ms,
		 size_bytes, checksum_sha256, local_path, verified, created_by_app)
		VALUES ('run-1', ?, 'srv-1', 'manual', 'success', ?, ?, 1200, 4096, 'abc', ?, 1, 1)`,
		daily.ID, now.Add(-time.Minute).Format(time.RFC3339), now.Format(time.RFC3339), local+"/backup.sql"); err != nil {
		t.Fatal(err)
	}
	got, _ = svc.GetJob(ctx, daily.ID)
	if got.Overdue {
		t.Error("daily should not be overdue after a recent success")
	}
	if got.LastRun == nil || got.LastRun.ID != "run-1" || got.LastRun.FileName != "backup.sql" {
		t.Errorf("last run = %+v", got.LastRun)
	}
	summary, err := svc.Summary(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if summary.TotalJobs != 3 || summary.OverdueJobs != 0 || summary.FailedLastJobs != 0 || summary.LastSuccessRunID != "run-1" {
		t.Errorf("summary = %+v", summary)
	}

	// Jobs are listed by name and deleting a server removes its jobs.
	list, err := svc.ListJobs(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 3 || list[0].Name != "Daily files" {
		t.Errorf("list = %+v", list)
	}
	if _, err := st.DB.Exec(`DELETE FROM servers WHERE id = 'srv-2'`); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GetJob(ctx, weekly.ID); codeOf(err) != "backup_job_not_found" {
		t.Errorf("job for deleted server err = %v", err)
	}
	if _, err := svc.GetJob(ctx, manual.ID); err != nil {
		t.Errorf("manual job on remaining server should stay: %v", err)
	}
}

type testSecretStore struct {
	values map[string]string
}

func (t *testSecretStore) Set(service, account, secret string) error {
	if t.values == nil {
		t.values = map[string]string{}
	}
	t.values[service+"|"+account] = secret
	return nil
}
func (t *testSecretStore) Get(service, account string) (string, error) {
	value, ok := t.values[service+"|"+account]
	if !ok {
		return "", errors.New("not found")
	}
	return value, nil
}
func (t *testSecretStore) Delete(service, account string) error {
	delete(t.values, service+"|"+account)
	return nil
}

func TestBackupDestinationsStoreSecretsOnlyInKeychain(t *testing.T) {
	ctx := context.Background()
	svc, st, closeStore := newService(t, time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC))
	defer closeStore()
	seedServer(t, st, "srv-1", "Prod")
	secrets := &testSecretStore{}
	svc.SetSecretStore(secrets)

	files := backups.JobInput{
		Name: "S3 files", Type: "files", ServerID: "srv-1", SourcePath: "/data",
		Destination: backups.DestinationS3, S3Endpoint: "https://s3.example.com",
		S3Region: "us-east-1", S3Bucket: "bucket", S3Prefix: "decora",
	}
	if _, err := svc.SaveJob(ctx, files); codeOf(err) != "backup_credentials_required" {
		t.Fatalf("missing S3 credentials code = %q (err %v)", codeOf(err), err)
	}
	files.S3AccessKeyID = "AKIA-SECRET-ID"
	files.S3SecretAccessKey = "super-secret-key-value"
	saved, err := svc.SaveJob(ctx, files)
	if err != nil {
		t.Fatalf("save S3 job: %v", err)
	}
	if !saved.S3CredentialsStored {
		t.Error("saved S3 job should report stored credentials")
	}
	if saved.S3Bucket != "bucket" || saved.S3Prefix != "decora" || saved.Destination != backups.DestinationS3 {
		t.Errorf("saved S3 config = %+v", saved)
	}
	if !strings.Contains(secrets.values[backups.DestinationKeychainService+"|job:"+saved.ID+":s3_secret_access_key"], "super-secret-key-value") {
		t.Error("S3 secret was not stored in the keychain store")
	}

	// No secret value or credential column may appear in backup tables.
	for _, table := range []string{"backup_jobs", "backup_runs", "backup_restores"} {
		rows, err := st.DB.Query(`PRAGMA table_info(` + table + `)`)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var cid, notNull, pk int
			var name, typeName, defaultVal any
			if err := rows.Scan(&cid, &name, &typeName, &notNull, &defaultVal, &pk); err != nil {
				rows.Close()
				t.Fatal(err)
			}
			col := strings.ToLower(name.(string))
			if strings.Contains(col, "password") || strings.Contains(col, "secret") || strings.Contains(col, "credential") {
				t.Errorf("credential-like column %s.%s", table, col)
			}
		}
		rows.Close()
	}
	var leak int
	if err := st.DB.QueryRow(`SELECT COUNT(*) FROM backup_jobs
		WHERE s3_endpoint LIKE '%super-secret-key-value%' OR s3_bucket LIKE '%super-secret-key-value%'
		OR s3_prefix LIKE '%super-secret-key-value%' OR s3_region LIKE '%super-secret-key-value%'`).Scan(&leak); err != nil {
		t.Fatal(err)
	}
	if leak != 0 {
		t.Fatal("S3 secret value leaked into backup_jobs")
	}

	// Editing without new credentials keeps the stored keychain credentials.
	files.ID = saved.ID
	files.S3AccessKeyID = ""
	files.S3SecretAccessKey = ""
	again, err := svc.SaveJob(ctx, files)
	if err != nil {
		t.Fatalf("edit S3 job without new credentials: %v", err)
	}
	if !again.S3CredentialsStored {
		t.Error("edit lost S3 credentials flag")
	}

	// Google Drive requires a valid service account JSON and folder ID.
	drive := backups.JobInput{
		Name: "Drive files", Type: "files", ServerID: "srv-1", SourcePath: "/data",
		Destination: backups.DestinationGoogleDrive, GDriveFolderID: "folder-123",
		GDriveServiceAccountJSON: `{"client_email":"x@example.com","private_key":"not-a-key"}`,
	}
	if _, err := svc.SaveJob(ctx, drive); codeOf(err) != "backup_credentials_invalid" {
		t.Errorf("invalid Google JSON code = %q (err %v)", codeOf(err), err)
	}
	drive.GDriveFolderID = ""
	drive.GDriveServiceAccountJSON = ""
	if _, err := svc.SaveJob(ctx, drive); codeOf(err) != "backup_gdrive_folder_required" {
		t.Errorf("missing Drive folder code = %q (err %v)", codeOf(err), err)
	}
	drive.GDriveFolderID = "folder-123"
	if _, err := svc.SaveJob(ctx, drive); codeOf(err) != "backup_credentials_required" {
		t.Errorf("missing Drive credentials code = %q (err %v)", codeOf(err), err)
	}
}
