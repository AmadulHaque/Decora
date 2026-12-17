package backups_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"decora/internal/backups"
)

func TestAutoRetentionKeepLast3RemovesOldestDaystackFilesOnly(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	env, closeStore := newRunEnv(t, now)
	defer closeStore()
	seedServer(t, env.st, "srv-1", "Prod")
	env.fake.addFile("srv-1", "/data/file.txt", []byte("hello"))
	localDir := filepath.Join(t.TempDir(), "local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	foreign := filepath.Join(localDir, "manually-placed.tar.gz")
	if err := os.WriteFile(foreign, []byte("keep me"), 0o644); err != nil {
		t.Fatal(err)
	}
	job, err := env.svc.SaveJob(ctx, backups.JobInput{
		Name: "Retention files", Type: "files", ServerID: "srv-1", SourcePath: "/data",
		TargetLocalDir: localDir, KeepLastN: 3,
	})
	if err != nil {
		t.Fatal(err)
	}
	runs := make([]backups.Run, 0, 5)
	for i := 0; i < 5; i++ {
		run, err := env.svc.RunNow(ctx, job.ID)
		if err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
		final := waitRunDone(t, env.svc, run.ID)
		if final.Status != "success" {
			t.Fatalf("run %d final = %+v", i, final)
		}
		runs = append(runs, final)
		now = now.Add(time.Minute)
		env.svc.SetClock(func() time.Time { return now })
	}
	// Exactly the 2 oldest Daystack files are removed; the newest 3 stay.
	for i := 0; i < 2; i++ {
		if _, err := os.Stat(runs[i].LocalPath); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("old run %d file still exists: %v", i, err)
		}
		got, _ := env.svc.GetRun(ctx, runs[i].ID)
		if got.PrunedAt == "" {
			t.Errorf("old run %d was not marked pruned: %+v", i, got)
		}
	}
	for i := 2; i < 5; i++ {
		if _, err := os.Stat(runs[i].LocalPath); err != nil {
			t.Errorf("kept run %d file missing: %v", i, err)
		}
		got, _ := env.svc.GetRun(ctx, runs[i].ID)
		if got.PrunedAt != "" {
			t.Errorf("kept run %d marked pruned: %+v", i, got)
		}
	}
	if body, err := os.ReadFile(foreign); err != nil || string(body) != "keep me" {
		t.Errorf("foreign file was touched: %q / %v", body, err)
	}
	hist, err := env.svc.History(ctx, backups.HistoryFilter{JobID: job.ID})
	if err != nil {
		t.Fatal(err)
	}
	if hist.Total != 5 {
		t.Errorf("history rows = %d, want 5 (pruned rows stay visible)", hist.Total)
	}
	preview, err := env.svc.PreviewRetention(ctx, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(preview) != 0 {
		t.Errorf("retention preview after auto prune = %+v, want empty", preview)
	}
}

func TestManualRetentionPreviewAndConfirm(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	env, closeStore := newRunEnv(t, now)
	defer closeStore()
	seedServer(t, env.st, "srv-1", "Prod")
	env.fake.addFile("srv-1", "/data/file.txt", []byte("hello"))
	localDir := filepath.Join(t.TempDir(), "local")
	foreign := filepath.Join(localDir, "foreign.txt")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(foreign, []byte("foreign"), 0o644); err != nil {
		t.Fatal(err)
	}
	job, err := env.svc.SaveJob(ctx, backups.JobInput{
		Name: "Manual clean files", Type: "files", ServerID: "srv-1", SourcePath: "/data",
		TargetLocalDir: localDir, KeepLastN: 0, KeepDays: 0,
	})
	if err != nil {
		t.Fatal(err)
	}
	runs := make([]backups.Run, 0, 5)
	for i := 0; i < 5; i++ {
		run, err := env.svc.RunNow(ctx, job.ID)
		if err != nil {
			t.Fatal(err)
		}
		final := waitRunDone(t, env.svc, run.ID)
		if final.Status != "success" {
			t.Fatalf("run %d = %+v", i, final)
		}
		runs = append(runs, final)
		now = now.Add(time.Minute)
		env.svc.SetClock(func() time.Time { return now })
	}
	// Apply the retention rule after the runs were created, so the manual
	// "Clean now" preview has exactly two surplus backups.
	updated, err := env.svc.SaveJob(ctx, backups.JobInput{
		ID: job.ID, Name: job.Name, Type: "files", ServerID: "srv-1",
		SourcePath: "/data", TargetLocalDir: localDir, KeepLastN: 3,
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.KeepLastN != 3 {
		t.Fatalf("updated job = %+v", updated)
	}
	preview, err := env.svc.PreviewRetention(ctx, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(preview) != 2 {
		t.Fatalf("preview = %+v, want 2 items", preview)
	}
	previewIDs := map[string]bool{}
	for _, item := range preview {
		previewIDs[item.RunID] = true
		if item.FileName == "" {
			t.Errorf("preview item missing file name: %+v", item)
		}
	}
	if !previewIDs[runs[0].ID] || !previewIDs[runs[1].ID] {
		t.Errorf("preview ids = %v, want oldest two runs", previewIDs)
	}
	// Confirm names the file; empty or non-surplus requests are rejected.
	if _, err := env.svc.CleanRetention(ctx, job.ID, nil); codeOf(err) != "backup_retention_empty" {
		t.Errorf("empty clean err = %v", err)
	}
	if _, err := env.svc.CleanRetention(ctx, job.ID, []string{runs[2].ID}); codeOf(err) != "backup_retention_not_surplus" {
		t.Errorf("non-surplus clean err = %v", err)
	}
	result, err := env.svc.CleanRetention(ctx, job.ID, []string{runs[0].ID, runs[1].ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Removed) != 2 || len(result.Failed) != 0 {
		t.Errorf("clean result = %+v", result)
	}
	for i := 0; i < 2; i++ {
		if _, err := os.Stat(runs[i].LocalPath); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("run %d file still exists: %v", i, err)
		}
	}
	for i := 2; i < 5; i++ {
		if _, err := os.Stat(runs[i].LocalPath); err != nil {
			t.Errorf("kept run %d file missing: %v", i, err)
		}
	}
	if body, err := os.ReadFile(foreign); err != nil || string(body) != "foreign" {
		t.Errorf("foreign file was touched: %q / %v", body, err)
	}
	preview, _ = env.svc.PreviewRetention(ctx, job.ID)
	if len(preview) != 0 {
		t.Errorf("preview after clean = %+v", preview)
	}
}

func TestRetentionKeepDays(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	env, closeStore := newRunEnv(t, now)
	defer closeStore()
	seedServer(t, env.st, "srv-1", "Prod")
	env.fake.addFile("srv-1", "/data/file.txt", []byte("hello"))
	job, err := env.svc.SaveJob(ctx, backups.JobInput{
		Name: "Keep days files", Type: "files", ServerID: "srv-1", SourcePath: "/data",
		TargetLocalDir: filepath.Join(t.TempDir(), "local"), KeepDays: 7,
	})
	if err != nil {
		t.Fatal(err)
	}
	first, err := env.svc.RunNow(ctx, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	firstFinal := waitRunDone(t, env.svc, first.ID)
	if firstFinal.Status != "success" {
		t.Fatal(firstFinal)
	}
	now = now.AddDate(0, 0, 8)
	env.svc.SetClock(func() time.Time { return now })
	second, err := env.svc.RunNow(ctx, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	secondFinal := waitRunDone(t, env.svc, second.ID)
	if secondFinal.Status != "success" {
		t.Fatal(secondFinal)
	}
	got, _ := env.svc.GetRun(ctx, firstFinal.ID)
	if got.PrunedAt == "" {
		t.Errorf("first run older than 7 days was not pruned: %+v", got)
	}
	if _, err := os.Stat(firstFinal.LocalPath); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("old file still exists: %v", err)
	}
	if _, err := os.Stat(secondFinal.LocalPath); err != nil {
		t.Errorf("new file missing: %v", err)
	}
}

func TestRetentionDeletionFailureIsReportedNotHidden(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	env, closeStore := newRunEnv(t, now)
	defer closeStore()
	seedServer(t, env.st, "srv-1", "Prod")
	env.fake.addFile("srv-1", "/data/file.txt", []byte("hello"))
	job, err := env.svc.SaveJob(ctx, backups.JobInput{
		Name: "Remote retention files", Type: "files", ServerID: "srv-1", SourcePath: "/data",
		TargetRemoteDir: "/var/backups/decora", KeepLastN: 0,
	})
	if err != nil {
		t.Fatal(err)
	}
	runs := make([]backups.Run, 0, 3)
	for i := 0; i < 3; i++ {
		run, err := env.svc.RunNow(ctx, job.ID)
		if err != nil {
			t.Fatal(err)
		}
		final := waitRunDone(t, env.svc, run.ID)
		if final.Status != "success" || final.RemotePath == "" {
			t.Fatalf("run %d = %+v", i, final)
		}
		runs = append(runs, final)
		now = now.Add(time.Minute)
		env.svc.SetClock(func() time.Time { return now })
	}
	if _, err := env.svc.SaveJob(ctx, backups.JobInput{
		ID: job.ID, Name: job.Name, Type: "files", ServerID: "srv-1",
		SourcePath: "/data", TargetRemoteDir: "/var/backups/decora", KeepLastN: 2,
	}); err != nil {
		t.Fatal(err)
	}
	preview, err := env.svc.PreviewRetention(ctx, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(preview) != 1 || preview[0].RunID != runs[0].ID || preview[0].RemotePath != runs[0].RemotePath {
		t.Fatalf("preview = %+v", preview)
	}
	env.fake.mu.Lock()
	env.fake.removeErr = errors.New("permission denied")
	env.fake.mu.Unlock()
	result, err := env.svc.CleanRetention(ctx, job.ID, []string{runs[0].ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Failed) != 1 || len(result.Removed) != 0 || !strings.Contains(result.Failed[0].Error, "permission denied") {
		t.Errorf("failed delete result = %+v", result)
	}
	got, _ := env.svc.GetRun(ctx, runs[0].ID)
	if got.PrunedAt != "" || !strings.Contains(got.PruneError, "permission denied") {
		t.Errorf("failure not recorded on run: %+v", got)
	}
	if _, ok := env.fake.file("srv-1", runs[0].RemotePath); !ok {
		t.Error("remote file should still exist after failed delete")
	}
	// Retry after the permission problem is fixed succeeds and reports removal.
	env.fake.mu.Lock()
	env.fake.removeErr = nil
	env.fake.mu.Unlock()
	result, err = env.svc.CleanRetention(ctx, job.ID, []string{runs[0].ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Removed) != 1 || len(result.Failed) != 0 {
		t.Errorf("retry result = %+v", result)
	}
	if _, ok := env.fake.file("srv-1", runs[0].RemotePath); ok {
		t.Error("remote file should be deleted after retry")
	}
}
