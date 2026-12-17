package backups_test

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"decora/internal/backups"
)

func TestHistoryTenThousandRowsAndHundredJobs(t *testing.T) {
	ctx := context.Background()
	env, closeStore := newRunEnv(t, time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC))
	defer closeStore()
	seedServer(t, env.st, "srv-1", "Prod")
	job, err := env.svc.SaveJob(ctx, backups.JobInput{
		Name: "Scale job", Type: "files", ServerID: "srv-1", SourcePath: "/data",
		TargetLocalDir: filepath.Join(t.TempDir(), "local"),
	})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := env.st.DB.Begin()
	if err != nil {
		t.Fatal(err)
	}
	stmt, err := tx.Prepare(`INSERT INTO backup_runs
		(id, job_id, server_id, trigger_kind, status, started_at, finished_at, duration_ms,
		 size_bytes, checksum_sha256, local_path, remote_path, error_message, verified, created_by_app)
		VALUES (?, ?, 'srv-1', 'manual', ?, ?, ?, 1000, 1024, 'abc', ?, '', ?, 1, 1)`)
	if err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 10000; i++ {
		status := "success"
		errMsg := ""
		if i%2 == 1 {
			status = "failed"
			errMsg = "simulated failure"
		}
		if i == 7777 {
			errMsg = "needle in the history"
		}
		started := base.Add(time.Duration(i) * time.Minute).Format(time.RFC3339)
		local := fmt.Sprintf("/backups/run-%05d.sql", i)
		if _, err := stmt.Exec(fmt.Sprintf("run-%05d", i), job.ID, status, started, started, local, errMsg); err != nil {
			t.Fatal(err)
		}
	}
	_ = stmt.Close()
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	all, err := env.svc.History(ctx, backups.HistoryFilter{JobID: job.ID, Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	if all.Total != 10000 || len(all.Runs) != 50 {
		t.Fatalf("history total/page = %d / %d", all.Total, len(all.Runs))
	}
	if all.Runs[0].ID != "run-09999" {
		t.Errorf("newest run = %q, want run-09999", all.Runs[0].ID)
	}
	failed, err := env.svc.History(ctx, backups.HistoryFilter{JobID: job.ID, Status: "failed", Limit: 25})
	if err != nil {
		t.Fatal(err)
	}
	if failed.Total != 5000 || len(failed.Runs) != 25 {
		t.Errorf("failed filter = %d / %d, want 5000 / 25", failed.Total, len(failed.Runs))
	}
	search, err := env.svc.History(ctx, backups.HistoryFilter{Search: "needle"})
	if err != nil {
		t.Fatal(err)
	}
	if search.Total != 1 || search.Runs[0].ID != "run-07777" {
		t.Errorf("search = %+v", search)
	}
	page, err := env.svc.History(ctx, backups.HistoryFilter{JobID: job.ID, Limit: 50, Offset: 9950})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Runs) != 50 || page.Total != 10000 {
		t.Errorf("last page = %d rows / total %d", len(page.Runs), page.Total)
	}
	// Filter by server resolves through the job row.
	byServer, err := env.svc.History(ctx, backups.HistoryFilter{ServerID: "srv-1", Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if byServer.Total != 10000 {
		t.Errorf("server filter total = %d, want 10000", byServer.Total)
	}

	// Add 99 more jobs (100 total) and make sure the jobs list stays correct.
	tx, err = env.st.DB.Begin()
	if err != nil {
		t.Fatal(err)
	}
	now := "2026-12-17T10:00:00Z"
	for i := 0; i < 99; i++ {
		if _, err := tx.Exec(`INSERT INTO backup_jobs
			(id, name, type, server_id, source_path, schedule_kind, schedule_time,
			 schedule_weekday, target_local_dir, target_remote_dir, keep_last_n, keep_days,
			 compression, enabled, created_at, updated_at)
			VALUES (?, ?, 'files', 'srv-1', '/data', 'manual', '02:00', 0, ?, '', 3, 30, 1, 0, ?, ?)`,
			fmt.Sprintf("job-%03d", i), fmt.Sprintf("Job %03d", i), filepath.Join(t.TempDir(), "local"), now, now); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	jobs, err := env.svc.ListJobs(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 100 {
		t.Errorf("jobs = %d, want 100", len(jobs))
	}
}
