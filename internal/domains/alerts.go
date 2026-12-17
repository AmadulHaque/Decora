package domains

import (
	"context"
	"fmt"
	"os/exec"
	goruntime "runtime"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"decora/internal/apperr"
)

// AlertThresholds are the days-before-expiry thresholds the owner settled on.
var AlertThresholds = []int{30, 14, 7, 1}

type Alert struct {
	ID            string `json:"id"`
	DomainID      string `json:"domainId"`
	DomainName    string `json:"domainName"`
	Kind          string `json:"kind"`
	ThresholdDays int    `json:"thresholdDays"`
	ExpiryDate    string `json:"expiryDate"`
	FiredAt       string `json:"firedAt"`
	DismissedAt   string `json:"dismissedAt,omitempty"`
}

// Notifier sends the OS notification for a newly fired threshold.
type Notifier interface {
	Notify(title, body string) error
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

// thresholdForDays picks the nearest threshold at or below which the owner
// should be warned. It fires once per expiry date instead of repeating every
// threshold that was passed while the app was closed.
func thresholdForDays(days int) int {
	switch {
	case days > 30:
		return 0
	case days > 14:
		return 30
	case days > 7:
		return 14
	case days > 1:
		return 7
	default:
		return 1
	}
}

// EvaluateAlerts checks stored expiry dates (offline) and records each
// threshold once per expiry date. It returns the alerts newly fired now.
func (s *Service) EvaluateAlerts(ctx context.Context) ([]Alert, error) {
	list, err := s.List(ctx, Filter{Limit: 1000})
	if err != nil {
		return nil, err
	}
	fired := []Alert{}
	for _, domain := range list.Domains {
		if domain.DaysLeft != nil {
			threshold := thresholdForDays(*domain.DaysLeft)
			if threshold > 0 {
				alert, err := s.fireAlert(ctx, domain, "domain", threshold, domain.ExpiryDate, *domain.DaysLeft)
				if err != nil {
					return nil, err
				}
				if alert != nil {
					fired = append(fired, *alert)
				}
			}
		}
		if domain.SSL != nil {
			date := certDate(domain.SSL.NotAfter)
			days := daysUntil(s.now, date)
			if days != nil {
				threshold := thresholdForDays(*days)
				if threshold > 0 {
					alert, err := s.fireAlert(ctx, domain, "ssl", threshold, date, *days)
					if err != nil {
						return nil, err
					}
					if alert != nil {
						fired = append(fired, *alert)
					}
				}
			}
		}
	}
	return fired, nil
}

func (s *Service) fireAlert(ctx context.Context, domain Domain, kind string, threshold int, expiryDate string, days int) (*Alert, error) {
	id := uuid.NewString()
	now := s.now().UTC().Format(time.RFC3339)
	res, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO domain_alerts
		(id, domain_id, kind, threshold_days, expiry_date, fired_at)
		VALUES (?, ?, ?, ?, ?, ?)`, id, domain.ID, kind, threshold, expiryDate, now)
	if err != nil {
		return nil, err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return nil, nil
	}
	alert := Alert{
		ID:            id,
		DomainID:      domain.ID,
		DomainName:    domain.Name,
		Kind:          kind,
		ThresholdDays: threshold,
		ExpiryDate:    expiryDate,
		FiredAt:       now,
	}
	title, body := notificationCopy(domain.Name, kind, days)
	if s.notifier != nil {
		_ = s.notifier.Notify(title, body)
	}
	if s.eventSink != nil {
		s.eventSink("domains:alert", alert)
	}
	return &alert, nil
}

func notificationCopy(name, kind string, days int) (string, string) {
	subject := "Domain " + name
	if kind == "ssl" {
		subject = "SSL certificate for " + name
	}
	switch {
	case days < 0:
		return "Expired", fmt.Sprintf("%s expired %d days ago", subject, -days)
	case days == 0:
		return "Expires today", subject + " expires today"
	case days == 1:
		return "Expires tomorrow", subject + " expires tomorrow"
	default:
		return fmt.Sprintf("Expires in %d days", days), fmt.Sprintf("%s expires in %d days", subject, days)
	}
}

func (s *Service) ListAlerts(ctx context.Context) ([]Alert, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT a.id, a.domain_id, d.name, a.kind, a.threshold_days,
		a.expiry_date, a.fired_at, COALESCE(a.dismissed_at,'')
		FROM domain_alerts a JOIN domains d ON d.id = a.domain_id
		ORDER BY a.fired_at DESC, a.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Alert{}
	for rows.Next() {
		var a Alert
		if err := rows.Scan(&a.ID, &a.DomainID, &a.DomainName, &a.Kind, &a.ThresholdDays,
			&a.ExpiryDate, &a.FiredAt, &a.DismissedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Service) ListDomainAlerts(ctx context.Context, domainID string) ([]Alert, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT a.id, a.domain_id, d.name, a.kind, a.threshold_days,
		a.expiry_date, a.fired_at, COALESCE(a.dismissed_at,'')
		FROM domain_alerts a JOIN domains d ON d.id = a.domain_id
		WHERE a.domain_id = ?
		ORDER BY a.fired_at DESC, a.id DESC`, domainID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Alert{}
	for rows.Next() {
		var a Alert
		if err := rows.Scan(&a.ID, &a.DomainID, &a.DomainName, &a.Kind, &a.ThresholdDays,
			&a.ExpiryDate, &a.FiredAt, &a.DismissedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Service) DismissAlert(ctx context.Context, id string) error {
	now := s.now().UTC().Format(time.RFC3339)
	_, err := s.db.ExecContext(ctx, `UPDATE domain_alerts SET dismissed_at = ?
		WHERE id = ? AND dismissed_at IS NULL`, now, id)
	return err
}

func (s *Service) DismissDomainAlerts(ctx context.Context, domainID string) error {
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM domains WHERE id = ?`, domainID).Scan(&count); err != nil {
		return err
	}
	if count == 0 {
		return apperr.New("domain_not_found", "domain not found")
	}
	now := s.now().UTC().Format(time.RFC3339)
	_, err := s.db.ExecContext(ctx, `UPDATE domain_alerts SET dismissed_at = ?
		WHERE domain_id = ? AND dismissed_at IS NULL`, now, domainID)
	return err
}

// StartAlertScheduler evaluates thresholds at startup and then hourly while the
// app is open. It works offline from stored dates.
func (s *Service) StartAlertScheduler(ctx context.Context) {
	s.alertMu.Lock()
	if s.alertCancel != nil {
		s.alertCancel()
	}
	runCtx, cancel := context.WithCancel(ctx)
	s.alertCancel = cancel
	s.alertMu.Unlock()

	go func() {
		_, _ = s.EvaluateAlerts(runCtx)
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-runCtx.Done():
				return
			case <-ticker.C:
				_, _ = s.EvaluateAlerts(runCtx)
			}
		}
	}()
}

func (s *Service) StopAlertScheduler() {
	s.alertMu.Lock()
	if s.alertCancel != nil {
		s.alertCancel()
		s.alertCancel = nil
	}
	s.alertMu.Unlock()
}

// syncMutex is a small alias so the service struct stays readable.
type syncMutex = sync.Mutex
