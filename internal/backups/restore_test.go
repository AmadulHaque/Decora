package backups_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"decora/internal/backups"
)

func waitRestoreDone(t *testing.T, env *runTestEnv, id string) backups.Restore {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		r, err := env.svc.GetRestore(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		if r.Status != "running" {
			return r
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("restore %s did not finish", id)
	return backups.Restore{}
}

func makePGSourceRun(t *testing.T, env *runTestEnv) backups.Run {
	t.Helper()
	ctx := context.Background()
	seedServerT(t, env, "srv-1", "Production VPS")
	seedServerT(t, env, "srv-2", "Staging")
	localDir := filepath.Join(t.TempDir(), "local")
	job, err := env.svc.SaveJob(ctx, backups.JobInput{
		Name: "PG source", Type: "database", ServerID: "srv-1",
		DatabaseRef:    &backups.DatabaseRef{DatabaseID: "db-pg"},
		TargetLocalDir: localDir,
	})
	if err != nil {
		t.Fatal(err)
	}
	run, err := env.svc.RunNow(ctx, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	final := waitRunDone(t, env.svc, run.ID)
	if final.Status != "success" || !final.Verified {
		t.Fatalf("source backup failed: %+v", final)
	}
	return final
}

func seedServerT(t *testing.T, env *runTestEnv, id, name string) {
	t.Helper()
	now := "2026-12-17T00:00:00Z"
	if _, err := env.st.DB.Exec(`INSERT INTO servers
		(id, name, host, port, username, auth_type, use_agent, sort_order, created_at, updated_at)
		VALUES (?, ?, '127.0.0.1', 22, 'root', 'password', 0, 0, ?, ?)`, id, name, now, now); err != nil {
		// Already seeded (tests share helper within one env).
		if !strings.Contains(err.Error(), "UNIQUE") {
			t.Fatal(err)
		}
	}
}

func TestRestoreFlowTypedConfirmSafetyBackupAndHistory(t *testing.T) {
	ctx := context.Background()
	env, closeStore := newRunEnv(t, time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC))
	defer closeStore()
	source := makePGSourceRun(t, env)

	// Wrong typed name on a production target is blocked before any row exists.
	_, err := env.svc.StartRestore(ctx, source.ID, backups.RestoreInput{
		TargetServerID: "srv-1", TargetDatabase: "restore_test",
		Production: true, ConfirmName: "wrong-name",
	})
	if codeOf(err) != "backup_restore_confirm_required" {
		t.Fatalf("wrong confirmation code = %q (%v)", codeOf(err), err)
	}
	// The production-looking server name also requires the typed name.
	_, err = env.svc.StartRestore(ctx, source.ID, backups.RestoreInput{
		TargetServerID: "srv-1", TargetDatabase: "restore_test", ConfirmName: "",
	})
	if codeOf(err) != "backup_restore_confirm_required" {
		t.Fatalf("missing confirmation code = %q (%v)", codeOf(err), err)
	}
	list, err := env.svc.ListRestores(ctx, source.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 0 {
		t.Errorf("blocked restore created history rows: %+v", list)
	}

	// Correct typed confirmation with safety backup on.
	restore, err := env.svc.StartRestore(ctx, source.ID, backups.RestoreInput{
		TargetServerID: "srv-1", TargetDatabase: "restore_test",
		SafetyBackup: true, Production: true, ConfirmName: "restore_test",
	})
	if err != nil {
		t.Fatalf("start restore: %v", err)
	}
	if restore.Status != "running" {
		t.Errorf("initial restore status = %q", restore.Status)
	}
	final := waitRestoreDone(t, env, restore.ID)
	if final.Status != "success" || !final.Verified {
		t.Fatalf("restore = %+v", final)
	}
	if final.TargetDatabase != "restore_test" || final.TargetServerName != "Production VPS" {
		t.Errorf("restore target = %+v", final)
	}
	if final.SafetyBackupRunID == "" {
		t.Fatal("safety backup run id missing")
	}
	safety, err := env.svc.GetRun(ctx, final.SafetyBackupRunID)
	if err != nil {
		t.Fatal(err)
	}
	if safety.Status != "success" || !safety.Verified || safety.Trigger != "restore-safety" ||
		safety.JobID != "" || safety.JobName != "Safety backup" {
		t.Errorf("safety run = %+v", safety)
	}
	if _, err := os.Stat(safety.LocalPath); err != nil {
		t.Errorf("safety backup file missing: %v", err)
	}
	// Restore result and safety backup are both in history.
	restores, err := env.svc.ListRestores(ctx, source.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(restores) != 1 || restores[0].ID != final.ID {
		t.Errorf("restore history = %+v", restores)
	}
	allRestores, err := env.svc.ListRestores(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(allRestores) != 1 {
		t.Errorf("all restores = %+v", allRestores)
	}
	hist, err := env.svc.History(ctx, backups.HistoryFilter{Status: "success"})
	if err != nil {
		t.Fatal(err)
	}
	foundSafety := false
	for _, r := range hist.Runs {
		if r.ID == safety.ID {
			foundSafety = true
		}
	}
	if !foundSafety {
		t.Error("safety backup missing from history")
	}
	scripts := strings.Join(env.fake.scriptList(), "\n---\n")
	for _, want := range []string{"pg_restore", "-d 'restore_test'", "psql", "count(*)"} {
		if !strings.Contains(scripts, want) {
			t.Errorf("restore scripts missing %q: %s", want, scripts)
		}
	}
	if strings.Contains(scripts, "pg-secret-123") || strings.Contains(scripts, "stage-secret-000") {
		t.Error("database password appeared in restore command lines")
	}
	if env.fake.hasPrefix("srv-1", "/tmp/decora-restore-"+final.ID) ||
		env.fake.hasPrefix("srv-1", "/tmp/decora-safety-"+final.ID) {
		t.Error("restore temp files were not cleaned")
	}

	// Restore to a throwaway database on the staging server from another
	// saved connection needs no typed confirmation; marking it production
	// requires the typed name.
	_, err = env.svc.StartRestore(ctx, source.ID, backups.RestoreInput{
		TargetServerID: "srv-2", TargetDatabaseID: "db-other",
		TargetDatabase: "restore_throwaway", Production: true, ConfirmName: "nope",
	})
	if codeOf(err) != "backup_restore_confirm_required" {
		t.Fatalf("staging marked production wrong confirm code = %q (%v)", codeOf(err), err)
	}
	second, err := env.svc.StartRestore(ctx, source.ID, backups.RestoreInput{
		TargetServerID: "srv-2", TargetDatabaseID: "db-other",
		TargetDatabase: "restore_throwaway", Production: true, ConfirmName: "restore_throwaway",
	})
	if err != nil {
		t.Fatal(err)
	}
	secondFinal := waitRestoreDone(t, env, second.ID)
	if secondFinal.Status != "success" || !secondFinal.Verified || secondFinal.SafetyBackupRunID != "" {
		t.Errorf("second restore = %+v", secondFinal)
	}
	scripts = strings.Join(env.fake.scriptList(), "\n---\n")
	if !strings.Contains(scripts, "-d 'restore_throwaway'") {
		t.Errorf("throwaway target missing from restore command: %s", scripts)
	}

	// A failed run is not a valid restore source.
	if _, err := env.st.DB.Exec(`INSERT INTO backup_runs
		(id, job_id, server_id, trigger_kind, status, started_at, created_by_app)
		VALUES ('bad-run', NULL, 'srv-1', 'manual', 'failed', '2026-12-17T10:00:00Z', 1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := env.svc.StartRestore(ctx, "bad-run", backups.RestoreInput{
		TargetServerID: "srv-2", TargetDatabase: "restore_throwaway", TargetEngine: "postgresql",
	}); codeOf(err) != "backup_restore_source_invalid" {
		t.Errorf("failed source restore err = %v", err)
	}
}

func TestDownloadRunFromRemoteOnlyNeverOverwritesAndDeleteRunConfirms(t *testing.T) {
	ctx := context.Background()
	env, closeStore := newRunEnv(t, time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC))
	defer closeStore()
	seedServer(t, env.st, "srv-1", "Prod")
	env.fake.addFile("srv-1", "/data/file.txt", []byte("hello"))
	localDir := filepath.Join(t.TempDir(), "default-backups")
	if _, err := env.st.DB.Exec(`INSERT INTO settings (key, value) VALUES ('backups_local_dir', ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, localDir); err != nil {
		t.Fatal(err)
	}
	job, err := env.svc.SaveJob(ctx, backups.JobInput{
		Name: "Remote only", Type: "files", ServerID: "srv-1", SourcePath: "/data",
		TargetRemoteDir: "/var/backups/decora",
	})
	if err != nil {
		t.Fatal(err)
	}
	run, err := env.svc.RunNow(ctx, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	final := waitRunDone(t, env.svc, run.ID)
	if final.Status != "success" || final.LocalPath != "" || final.RemotePath == "" {
		t.Fatalf("remote-only run = %+v", final)
	}
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// A manually placed file with the same name must not be overwritten.
	foreign := filepath.Join(localDir, filepath.Base(final.RemotePath))
	if err := os.WriteFile(foreign, []byte("manual file"), 0o644); err != nil {
		t.Fatal(err)
	}
	downloaded, err := env.svc.DownloadRun(ctx, final.ID)
	if err != nil {
		t.Fatalf("download: %v", err)
	}
	if downloaded.LocalPath == "" || downloaded.LocalPath == foreign {
		t.Errorf("downloaded path = %q, foreign = %q", downloaded.LocalPath, foreign)
	}
	if _, err := os.Stat(downloaded.LocalPath); err != nil {
		t.Errorf("downloaded file missing: %v", err)
	}
	if body, _ := os.ReadFile(foreign); string(body) != "manual file" {
		t.Errorf("foreign file was overwritten: %q", body)
	}
	// Downloading again reuses the recorded local copy.
	again, err := env.svc.DownloadRun(ctx, final.ID)
	if err != nil || again.LocalPath != downloaded.LocalPath {
		t.Errorf("second download = %+v / %v", again, err)
	}

	if err := env.svc.DeleteRun(ctx, final.ID, false); codeOf(err) != "backup_delete_confirm_required" {
		t.Errorf("delete without confirm err = %v", err)
	}
	if _, err := os.Stat(downloaded.LocalPath); err != nil {
		t.Errorf("file removed without confirmation: %v", err)
	}
	if err := env.svc.DeleteRun(ctx, final.ID, true); err != nil {
		t.Fatalf("delete run: %v", err)
	}
	if _, err := os.Stat(downloaded.LocalPath); !os.IsNotExist(err) {
		t.Errorf("local file still exists after delete: %v", err)
	}
	if _, ok := env.fake.file("srv-1", final.RemotePath); ok {
		t.Error("remote file still exists after delete")
	}
	deleted, err := env.svc.GetRun(ctx, final.ID)
	if err != nil {
		t.Fatal(err)
	}
	if deleted.DeletedAt == "" {
		t.Errorf("run was not marked deleted: %+v", deleted)
	}
	hist, err := env.svc.History(ctx, backups.HistoryFilter{JobID: job.ID})
	if err != nil {
		t.Fatal(err)
	}
	if hist.Total != 0 {
		t.Errorf("history rows after delete = %d, want 0", hist.Total)
	}
	if err := env.svc.DeleteRun(ctx, final.ID, true); codeOf(err) != "backup_run_deleted" {
		t.Errorf("second delete err = %v", err)
	}
}

func TestSourceCheckFilesAndDatabase(t *testing.T) {
	ctx := context.Background()
	env, closeStore := newRunEnv(t, time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC))
	defer closeStore()
	seedServer(t, env.st, "srv-1", "Prod")
	env.fake.addFile("srv-1", "/data/file.txt", []byte("hello"))
	localDir := filepath.Join(t.TempDir(), "local")

	ok, err := env.svc.TestSource(ctx, backups.JobInput{
		Name: "Files check", Type: "files", ServerID: "srv-1",
		SourcePath: "/data", TargetLocalDir: localDir,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !ok.Ok || !strings.Contains(ok.Message, "ready") {
		t.Errorf("files source check = %+v", ok)
	}
	missing, err := env.svc.TestSource(ctx, backups.JobInput{
		Name: "Missing check", Type: "files", ServerID: "srv-1",
		SourcePath: "/missing", TargetLocalDir: localDir,
	})
	if err != nil {
		t.Fatal(err)
	}
	if missing.Ok || !strings.Contains(missing.Message, "not found") {
		t.Errorf("missing source check = %+v", missing)
	}
	dbCheck, err := env.svc.TestSource(ctx, backups.JobInput{
		Name: "DB check", Type: "database", ServerID: "srv-1",
		DatabaseRef: &backups.DatabaseRef{DatabaseID: "db-pg"}, TargetLocalDir: localDir,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !dbCheck.Ok || !strings.Contains(dbCheck.Message, "ready") {
		t.Errorf("database source check = %+v", dbCheck)
	}
}
