package domains_test

import (
	"context"
	"testing"
	"time"

	"decora/internal/domains"
)

type fakeNotifier struct {
	calls []string
}

func (f *fakeNotifier) Notify(title, body string) error {
	f.calls = append(f.calls, title+" | "+body)
	return nil
}

func TestAlertsFireOnceAtEachThreshold(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	svc, _, closeStore := newService(t, now)
	defer closeStore()
	notifier := &fakeNotifier{}
	svc.SetNotifier(notifier)

	// 30 days from 2026-12-17 is 2027-01-16.
	domain, err := svc.Create(ctx, domains.Input{Name: "example.com", ExpiryDate: "2027-01-16"})
	if err != nil {
		t.Fatal(err)
	}

	steps := []struct {
		date     string
		daysLeft int
		want     int
	}{
		{"2026-12-17", 30, 30},
		{"2027-01-02", 14, 14},
		{"2027-01-09", 7, 7},
		{"2027-01-15", 1, 1},
	}
	for _, step := range steps {
		t.Run(step.date, func(t *testing.T) {
			day, _ := time.Parse("2006-01-02", step.date)
			svc.SetClock(func() time.Time { return day.Add(10 * time.Hour) })
			fired, err := svc.EvaluateAlerts(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if len(fired) != 1 {
				t.Fatalf("fired = %+v, want 1", fired)
			}
			if fired[0].Kind != "domain" || fired[0].ThresholdDays != step.want || fired[0].DomainID != domain.ID {
				t.Errorf("alert = %+v, want threshold %d", fired[0], step.want)
			}
			// Same day / restart must not fire again.
			again, err := svc.EvaluateAlerts(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if len(again) != 0 {
				t.Errorf("repeat fired = %+v, want none", again)
			}
		})
	}
	if len(notifier.calls) != 4 {
		t.Errorf("notifications = %d, want 4: %v", len(notifier.calls), notifier.calls)
	}
	alerts, err := svc.ListAlerts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(alerts) != 4 {
		t.Errorf("alerts = %d, want 4", len(alerts))
	}

	// Dismissing one alert keeps it recorded and does not refire.
	if err := svc.DismissAlert(ctx, alerts[0].ID); err != nil {
		t.Fatal(err)
	}
	alerts, _ = svc.ListAlerts(ctx)
	dismissed := 0
	for _, alert := range alerts {
		if alert.DismissedAt != "" {
			dismissed++
		}
	}
	if dismissed != 1 {
		t.Errorf("dismissed = %d, want 1", dismissed)
	}
	if err := svc.DismissDomainAlerts(ctx, domain.ID); err != nil {
		t.Fatal(err)
	}
	alerts, _ = svc.ListAlerts(ctx)
	for _, alert := range alerts {
		if alert.DismissedAt == "" {
			t.Errorf("alert not dismissed: %+v", alert)
		}
	}
	summary, err := svc.Summary(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if summary.ActiveAlerts != 0 {
		t.Errorf("active alerts = %d, want 0", summary.ActiveAlerts)
	}
}

func TestSSLAlertsAndNewExpiryDateRefires(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	svc, _, closeStore := newService(t, now)
	defer closeStore()
	notifier := &fakeNotifier{}
	svc.SetNotifier(notifier)
	events := []string{}
	svc.SetEventSink(func(event string, payload any) { events = append(events, event) })
	svc.SetCheckers(&fakeSSL{data: domains.SSLData{
		Ok: true, NotAfter: "2027-01-16T00:00:00Z",
	}}, &fakeRDAP{}, &fakeDNS{})

	domain, err := svc.Create(ctx, domains.Input{Name: "ssl.example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CheckDomainSSL(ctx, domain.ID); err != nil {
		t.Fatal(err)
	}
	fired, err := svc.EvaluateAlerts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(fired) != 1 || fired[0].Kind != "ssl" || fired[0].ThresholdDays != 30 {
		t.Fatalf("ssl alerts = %+v", fired)
	}
	if len(notifier.calls) != 1 || notifier.calls[0] == "" {
		t.Errorf("ssl notification = %v", notifier.calls)
	}
	if len(events) != 1 || events[0] != "domains:alert" {
		t.Errorf("events = %v", events)
	}

	// A different expiry date is a new alert cycle.
	if _, err := svc.Update(ctx, domain.ID, domains.Input{Name: "ssl.example.com", ExpiryDate: "2027-01-10"}); err != nil {
		t.Fatal(err)
	}
	fired, err = svc.EvaluateAlerts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(fired) != 1 || fired[0].Kind != "domain" || fired[0].ExpiryDate != "2027-01-10" {
		t.Errorf("new expiry alerts = %+v", fired)
	}
}
