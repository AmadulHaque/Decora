package backups_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"decora/internal/backups"
)

func TestDailySchedulerFiresAtTimeAndSlotIsIdempotent(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 17, 1, 59, 0, 0, time.UTC)
	env, closeStore := newRunEnv(t, now)
	defer closeStore()
	seedServer(t, env.st, "srv-1", "Prod")
	env.fake.addFile("srv-1", "/data/file.txt", []byte("hello"))
	job, err := env.svc.SaveJob(ctx, backups.JobInput{
		Name: "Daily files", Type: "files", ServerID: "srv-1", SourcePath: "/data",
		ScheduleKind: "daily", ScheduleTime: "02:00",
		TargetLocalDir: filepath.Join(t.TempDir(), "local"),
	})
	if err != nil {
		t.Fatal(err)
	}
	schedCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	env.svc.StartScheduler(schedCtx)
	defer env.svc.StopScheduler()

	// Not due yet.
	now = time.Date(2026, 12, 17, 1, 59, 30, 0, time.UTC)
	env.svc.SetClock(func() time.Time { return now })
	runs, err := env.svc.SchedulerTick(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 0 {
		t.Errorf("runs before schedule time = %+v, want none", runs)
	}

	// At the set time the daily job fires exactly once.
	now = time.Date(2026, 12, 17, 2, 0, 30, 0, time.UTC)
	env.svc.SetClock(func() time.Time { return now })
	runs, err = env.svc.SchedulerTick(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 {
		t.Fatalf("scheduled runs = %d, want 1", len(runs))
	}
	if runs[0].Trigger != "scheduled" || runs[0].ScheduledFor != "2026-12-17T02:00:00Z" {
		t.Errorf("run = %+v", runs[0])
	}
	final := waitRunDone(t, env.svc, runs[0].ID)
	if final.Status != "success" {
		t.Fatalf("scheduled run = %+v", final)
	}
	// Same slot / restart must not create a duplicate.
	again, err := env.svc.SchedulerTick(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(again) != 0 {
		t.Errorf("repeat tick runs = %+v, want none", again)
	}
	hist, err := env.svc.History(ctx, backups.HistoryFilter{JobID: job.ID})
	if err != nil {
		t.Fatal(err)
	}
	if hist.Total != 1 {
		t.Errorf("history rows = %d, want 1", hist.Total)
	}
}

func TestMissedScheduleOfferedAndRunAllDueCatchUp(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	env, closeStore := newRunEnv(t, now)
	defer closeStore()
	seedServer(t, env.st, "srv-1", "Prod")
	env.fake.addFile("srv-1", "/data/file.txt", []byte("hello"))
	job, err := env.svc.SaveJob(ctx, backups.JobInput{
		Name: "Nightly files", Type: "files", ServerID: "srv-1", SourcePath: "/data",
		ScheduleKind: "daily", ScheduleTime: "02:00",
		TargetLocalDir: filepath.Join(t.TempDir(), "local"),
	})
	if err != nil {
		t.Fatal(err)
	}

	// App was closed over 02:00 and opens at 10:00 the next day.
	now = time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	env.svc.SetClock(func() time.Time { return now })
	schedCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	env.svc.StartScheduler(schedCtx)
	defer env.svc.StopScheduler()

	missed, err := env.svc.MissedDue(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(missed) != 1 || missed[0].JobID != job.ID || missed[0].ScheduledFor != "2026-12-17T02:00:00Z" {
		t.Fatalf("missed = %+v", missed)
	}
	summary, err := env.svc.Summary(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if summary.MissedDue != 1 {
		t.Errorf("summary missed = %d, want 1", summary.MissedDue)
	}
	// Launch ticker must not auto-run the missed slot.
	auto, err := env.svc.SchedulerTick(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(auto) != 0 {
		t.Errorf("missed slot auto-ran: %+v", auto)
	}
	// Owner clicks "run now": catch-up run records the slot and clears the offer.
	caught, err := env.svc.RunAllDue(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(caught) != 1 || caught[0].Trigger != "missed-catchup" || caught[0].ScheduledFor != "2026-12-17T02:00:00Z" {
		t.Fatalf("catch-up = %+v", caught)
	}
	final := waitRunDone(t, env.svc, caught[0].ID)
	if final.Status != "success" {
		t.Fatalf("catch-up run = %+v", final)
	}
	missed, _ = env.svc.MissedDue(ctx)
	if len(missed) != 0 {
		t.Errorf("missed after catch-up = %+v", missed)
	}
	again, err := env.svc.RunAllDue(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(again) != 0 {
		t.Errorf("second catch-up = %+v, want none", again)
	}
}

func TestScheduledSlotNotDuplicatedWhileRunning(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 17, 1, 59, 0, 0, time.UTC)
	env, closeStore := newRunEnv(t, now)
	defer closeStore()
	seedServer(t, env.st, "srv-1", "Prod")
	env.fake.addFile("srv-1", "/data/file.txt", []byte("hello"))
	started := make(chan struct{})
	env.fake.downloadHook = func(ctx context.Context, serverID, remotePath, localPath string, progress func(done, total int64)) error {
		close(started)
		<-ctx.Done()
		return ctx.Err()
	}
	_, err := env.svc.SaveJob(ctx, backups.JobInput{
		Name: "Long files", Type: "files", ServerID: "srv-1", SourcePath: "/data",
		ScheduleKind: "daily", ScheduleTime: "02:00",
		TargetLocalDir: filepath.Join(t.TempDir(), "local"),
	})
	if err != nil {
		t.Fatal(err)
	}
	schedCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	env.svc.StartScheduler(schedCtx)
	defer env.svc.StopScheduler()
	now = time.Date(2026, 12, 17, 2, 0, 10, 0, time.UTC)
	env.svc.SetClock(func() time.Time { return now })
	first, err := env.svc.SchedulerTick(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 1 {
		t.Fatalf("first tick runs = %d, want 1", len(first))
	}
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("run did not reach download")
	}
	// Restart-style tick while the first run is still running: no duplicate.
	second, err := env.svc.SchedulerTick(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(second) != 0 {
		t.Errorf("second tick while running = %+v, want none", second)
	}
	if err := env.svc.CancelBackupRun(ctx, first[0].ID); err != nil {
		t.Fatal(err)
	}
	final := waitRunDone(t, env.svc, first[0].ID)
	if final.Status != "cancelled" {
		t.Errorf("run after cancel = %+v", final)
	}
}

func TestScheduledFailureIsolationAndNotification(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	env, closeStore := newRunEnv(t, now)
	defer closeStore()
	seedServer(t, env.st, "srv-1", "Prod")
	env.fake.addFile("srv-1", "/data/file.txt", []byte("hello"))
	local := filepath.Join(t.TempDir(), "local")
	badJob, err := env.svc.SaveJob(ctx, backups.JobInput{
		Name: "Bad nightly", Type: "database", ServerID: "srv-1",
		DatabaseRef: &backups.DatabaseRef{DatabaseID: "db-mysql"}, TargetLocalDir: local,
		ScheduleKind: "daily", ScheduleTime: "02:00",
	})
	if err != nil {
		t.Fatal(err)
	}
	goodJob, err := env.svc.SaveJob(ctx, backups.JobInput{
		Name: "Good nightly", Type: "database", ServerID: "srv-1",
		DatabaseRef: &backups.DatabaseRef{DatabaseID: "db-good"}, TargetLocalDir: local,
		ScheduleKind: "daily", ScheduleTime: "02:00",
	})
	if err != nil {
		t.Fatal(err)
	}
	env.fake.failures = append(env.fake.failures, fakeFailure{
		match:  "'analytics'",
		output: "mysqldump: Got error: 1045: Access denied for user 'root'@'localhost' (using password: YES)",
		code:   2,
	})
	schedCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	env.svc.StartScheduler(schedCtx)
	defer env.svc.StopScheduler()
	now = time.Date(2026, 12, 17, 2, 0, 20, 0, time.UTC)
	env.svc.SetClock(func() time.Time { return now })
	runs, err := env.svc.SchedulerTick(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 {
		t.Fatalf("scheduled runs = %d, want 2", len(runs))
	}
	byJob := map[string]backups.Run{}
	for _, r := range runs {
		byJob[r.JobID] = waitRunDone(t, env.svc, r.ID)
	}
	bad := byJob[badJob.ID]
	if bad.Status != "failed" || bad.ErrorMessage != "Database password was refused." {
		t.Errorf("bad run = %+v", bad)
	}
	if good := byJob[goodJob.ID]; good.Status != "success" || !good.Verified {
		t.Errorf("good run was blocked or failed: %+v", good)
	}
	// One OS notification for the failed scheduled job.
	env.notifier.mu.Lock()
	calls := append([]string{}, env.notifier.calls...)
	env.notifier.mu.Unlock()
	if len(calls) != 1 || !strings.Contains(calls[0], "Backup failed") || !strings.Contains(calls[0], "Bad nightly") {
		t.Errorf("notifications = %v", calls)
	}
	env.mu.Lock()
	foundAlert := false
	for _, event := range env.events {
		if event == "backups:alert" {
			foundAlert = true
		}
	}
	env.mu.Unlock()
	if !foundAlert {
		t.Error("failure did not emit backups:alert")
	}
}

func TestOverdueNotificationOncePerDay(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	env, closeStore := newRunEnv(t, now)
	defer closeStore()
	seedServer(t, env.st, "srv-1", "Prod")
	env.fake.addFile("srv-1", "/data/file.txt", []byte("hello"))
	job, err := env.svc.SaveJob(ctx, backups.JobInput{
		Name: "Overdue daily", Type: "files", ServerID: "srv-1", SourcePath: "/data",
		ScheduleKind: "daily", ScheduleTime: "02:00",
		TargetLocalDir: filepath.Join(t.TempDir(), "local"),
	})
	if err != nil {
		t.Fatal(err)
	}
	// No successful backup for more than 48 hours.
	now = time.Date(2026, 12, 18, 11, 0, 0, 0, time.UTC)
	env.svc.SetClock(func() time.Time { return now })
	got, err := env.svc.GetJob(ctx, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Overdue || !strings.Contains(got.OverdueReason, "48 hours") {
		t.Fatalf("job not overdue: %+v", got)
	}
	schedCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	env.svc.StartScheduler(schedCtx)
	defer env.svc.StopScheduler()
	_, err = env.svc.SchedulerTick(ctx)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		env.notifier.mu.Lock()
		n := len(env.notifier.calls)
		env.notifier.mu.Unlock()
		if n >= 1 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	// A second tick on the same day must not repeat the overdue notification.
	_, _ = env.svc.SchedulerTick(ctx)
	time.Sleep(50 * time.Millisecond)
	env.notifier.mu.Lock()
	calls := append([]string{}, env.notifier.calls...)
	env.notifier.mu.Unlock()
	overdueCalls := 0
	for _, call := range calls {
		if strings.Contains(call, "Backup overdue") {
			overdueCalls++
		}
	}
	if overdueCalls != 1 {
		t.Errorf("overdue notifications = %d, want 1 (%v)", overdueCalls, calls)
	}
}

func TestWeeklySchedulerFiresOnChosenWeekday(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC) // Tuesday
	env, closeStore := newRunEnv(t, now)
	defer closeStore()
	seedServer(t, env.st, "srv-1", "Prod")
	env.fake.addFile("srv-1", "/data/file.txt", []byte("hello"))
	_, err := env.svc.SaveJob(ctx, backups.JobInput{
		Name: "Weekly files", Type: "files", ServerID: "srv-1", SourcePath: "/data",
		ScheduleKind: "weekly", ScheduleWeekday: 3, ScheduleTime: "03:30",
		TargetLocalDir: filepath.Join(t.TempDir(), "local"),
	})
	if err != nil {
		t.Fatal(err)
	}
	schedCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	env.svc.StartScheduler(schedCtx)
	defer env.svc.StopScheduler()
	now = time.Date(2026, 12, 23, 3, 30, 30, 0, time.UTC) // Wednesday
	env.svc.SetClock(func() time.Time { return now })
	runs, err := env.svc.SchedulerTick(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].ScheduledFor != "2026-12-23T03:30:00Z" {
		t.Fatalf("weekly runs = %+v", runs)
	}
	waitRunDone(t, env.svc, runs[0].ID)
}
