package backups

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	goruntime "runtime"
	"strings"
	"time"
)

type MissedDue struct {
	JobID           string `json:"jobId"`
	JobName         string `json:"jobName"`
	ServerID        string `json:"serverId"`
	ServerName      string `json:"serverName,omitempty"`
	ScheduledFor    string `json:"scheduledFor"`
	ScheduleKind    string `json:"scheduleKind"`
	ScheduleTime    string `json:"scheduleTime"`
	ScheduleWeekday int    `json:"scheduleWeekday"`
}

type defaultNotifier struct{}

func (defaultNotifier) Notify(title, body string) error {
	switch goruntime.GOOS {
	case "darwin":
		script := fmt.Sprintf(`display notification %s with title %s`, appleScriptString(body), appleScriptString(title))
		return exec.Command("osascript", "-e", script).Run()
	case "linux":
		if _, err := exec.LookPath("notify-send"); err != nil {
			return nil
		}
		return exec.Command("notify-send", title, body).Run()
	case "windows":
		ps := fmt.Sprintf(
			`[System.Windows.Forms.MessageBox]::Show('%s','%s')`,
			strings.ReplaceAll(body, "'", "''"),
			strings.ReplaceAll(title, "'", "''"),
		)
		return exec.Command("powershell", "-NoProfile", "-Command", ps).Run()
	default:
		return nil
	}
}

func appleScriptString(value string) string {
	value = strings.ReplaceAll(value, "\\", "\\\\")
	value = strings.ReplaceAll(value, `"`, `\"`)
	return `"` + value + `"`
}

func (s *Service) notifyEnabled(ctx context.Context) bool {
	if s.settings == nil {
		return true
	}
	if value, ok, err := s.settings.Get(ctx, "backups_notify"); err == nil && ok && value == "false" {
		return false
	}
	return true
}

func (s *Service) notifyOS(ctx context.Context, title, body string) {
	if s.notifier == nil || !s.notifyEnabled(ctx) {
		return
	}
	_ = s.notifier.Notify(title, body)
}

// latestDueSlot returns the most recent scheduled slot at or before now that
// falls after the job was created.
func latestDueSlot(job Job, now time.Time) (time.Time, bool) {
	if job.ScheduleKind == ScheduleManual {
		return time.Time{}, false
	}
	hour, minute, ok := parseScheduleTime(job.ScheduleTime)
	if !ok {
		return time.Time{}, false
	}
	loc := now.Location()
	base := time.Date(now.Year(), now.Month(), now.Day(), hour, minute, 0, 0, loc)
	var candidate time.Time
	if job.ScheduleKind == ScheduleDaily {
		candidate = base
		if candidate.After(now) {
			candidate = candidate.AddDate(0, 0, -1)
		}
	} else {
		delta := (int(now.Weekday()) - job.ScheduleWeekday + 7) % 7
		candidate = base.AddDate(0, 0, -delta)
		if candidate.After(now) {
			candidate = candidate.AddDate(0, 0, -7)
		}
	}
	if created, err := parseTime(job.CreatedAt); err == nil && candidate.Before(created) {
		return time.Time{}, false
	}
	return candidate, true
}

func (s *Service) slotRecorded(ctx context.Context, jobID, slotKey string) (bool, error) {
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM backup_runs
		WHERE job_id = ? AND scheduled_for = ?`, jobID, slotKey).Scan(&count); err != nil {
		return false, err
	}
	return count > 0, nil
}

func slotKey(slot time.Time) string {
	return slot.Format(time.RFC3339)
}

// MissedDue lists scheduled jobs whose most recent slot was not run yet. These
// are offered to the owner on launch; this service never auto-runs them.
func (s *Service) MissedDue(ctx context.Context) ([]MissedDue, error) {
	jobs, err := s.ListJobs(ctx)
	if err != nil {
		return nil, err
	}
	now := s.now()
	s.alertMu.Lock()
	startedAt := s.schedulerStartedAt
	s.alertMu.Unlock()
	out := []MissedDue{}
	for _, job := range jobs {
		if !job.Enabled || job.ScheduleKind == ScheduleManual {
			continue
		}
		slot, ok := latestDueSlot(job, now)
		if !ok {
			continue
		}
		if !startedAt.IsZero() && !slot.Before(startedAt) {
			continue
		}
		recorded, err := s.slotRecorded(ctx, job.ID, slotKey(slot))
		if err != nil {
			return nil, err
		}
		if recorded {
			continue
		}
		out = append(out, MissedDue{
			JobID:           job.ID,
			JobName:         job.Name,
			ServerID:        job.ServerID,
			ServerName:      job.ServerName,
			ScheduledFor:    slotKey(slot),
			ScheduleKind:    job.ScheduleKind,
			ScheduleTime:    job.ScheduleTime,
			ScheduleWeekday: job.ScheduleWeekday,
		})
	}
	return out, nil
}

// SchedulerTick starts any enabled scheduled job whose slot is due while the
// app is running. The unique (job_id, scheduled_for) guard prevents duplicates.
func (s *Service) SchedulerTick(ctx context.Context) ([]Run, error) {
	jobs, err := s.ListJobs(ctx)
	if err != nil {
		return nil, err
	}
	now := s.now()
	s.alertMu.Lock()
	startedAt := s.schedulerStartedAt
	s.alertMu.Unlock()
	started := []Run{}
	for _, job := range jobs {
		if !job.Enabled || job.ScheduleKind == ScheduleManual {
			continue
		}
		slot, ok := latestDueSlot(job, now)
		if !ok || startedAt.IsZero() || slot.Before(startedAt) {
			continue
		}
		key := slotKey(slot)
		recorded, err := s.slotRecorded(ctx, job.ID, key)
		if err != nil {
			return started, err
		}
		if recorded {
			continue
		}
		run, err := s.startRun(job, "scheduled", key)
		if err != nil {
			if errors.Is(err, errSlotExists) {
				continue
			}
			return started, err
		}
		started = append(started, run)
	}
	_, _ = s.evaluateOverdueAlerts(ctx)
	return started, nil
}

var errSlotExists = errors.New("scheduled slot exists")

// RunAllDue starts the catch-up run for every scheduled job with an unrun
// latest slot (the owner's "run now" action for missed or due backups).
func (s *Service) RunAllDue(ctx context.Context) ([]Run, error) {
	jobs, err := s.ListJobs(ctx)
	if err != nil {
		return nil, err
	}
	now := s.now()
	started := []Run{}
	for _, job := range jobs {
		if !job.Enabled || job.ScheduleKind == ScheduleManual {
			continue
		}
		slot, ok := latestDueSlot(job, now)
		if !ok {
			continue
		}
		key := slotKey(slot)
		recorded, err := s.slotRecorded(ctx, job.ID, key)
		if err != nil {
			return started, err
		}
		if recorded {
			continue
		}
		run, err := s.startRun(job, "missed-catchup", key)
		if err != nil {
			if isUniqueConstraint(err) {
				continue
			}
			return started, err
		}
		started = append(started, run)
	}
	return started, nil
}

func (s *Service) evaluateOverdueAlerts(ctx context.Context) (int, error) {
	jobs, err := s.ListJobs(ctx)
	if err != nil {
		return 0, err
	}
	dateKey := s.now().Format("2006-01-02")
	fired := 0
	for _, job := range jobs {
		if !job.Overdue {
			continue
		}
		s.alertMu.Lock()
		already := s.overdueNotified[job.ID] == dateKey
		if !already {
			s.overdueNotified[job.ID] = dateKey
		}
		s.alertMu.Unlock()
		if already {
			continue
		}
		title := "Backup overdue"
		body := job.Name + ": " + job.OverdueReason
		s.notifyOS(ctx, title, body)
		if s.eventSink != nil {
			s.eventSink("backups:alert", map[string]any{
				"kind": "overdue", "jobId": job.ID, "jobName": job.Name, "message": body,
			})
		}
		fired++
	}
	return fired, nil
}

// StartScheduler runs the in-app minute ticker. Missed slots that happened
// before this moment are never auto-run; they stay in MissedDue for the UI.
func (s *Service) StartScheduler(ctx context.Context) {
	s.alertMu.Lock()
	if s.schedulerCancel != nil {
		s.schedulerCancel()
	}
	runCtx, cancel := context.WithCancel(ctx)
	s.schedulerCancel = cancel
	s.schedulerStartedAt = s.now()
	s.alertMu.Unlock()
	go func() {
		_, _ = s.evaluateOverdueAlerts(runCtx)
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-runCtx.Done():
				return
			case <-ticker.C:
				_, _ = s.SchedulerTick(runCtx)
				_, _ = s.evaluateOverdueAlerts(runCtx)
			}
		}
	}()
}

func (s *Service) StopScheduler() {
	s.alertMu.Lock()
	if s.schedulerCancel != nil {
		s.schedulerCancel()
		s.schedulerCancel = nil
	}
	s.alertMu.Unlock()
}
