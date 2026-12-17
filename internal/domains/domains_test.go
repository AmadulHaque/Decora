package domains_test

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"decora/internal/apperr"
	"decora/internal/domains"
	"decora/internal/store"
)

func newService(t *testing.T, now time.Time) (*domains.Service, *store.Store, func()) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	clock := func() time.Time { return now }
	return domains.NewWithClock(st.DB, clock), st, func() { _ = st.Close() }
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

func TestDomainCRUDAndValidation(t *testing.T) {
	ctx := context.Background()
	svc, _, closeStore := newService(t, time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC))
	defer closeStore()

	created, err := svc.Create(ctx, domains.Input{
		Name: "  Example.COM. ", Registrar: "Cloudflare", ExpiryDate: "2027-01-16",
		AutoRenew: "on", SiteName: "Shop", Notes: "primary site",
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.Name != "example.com" {
		t.Errorf("name = %q, want example.com", created.Name)
	}
	if created.DaysLeft == nil || *created.DaysLeft != 30 {
		t.Errorf("daysLeft = %v, want 30", created.DaysLeft)
	}
	if created.ExpiryStatus != "soon" {
		t.Errorf("status = %q, want soon", created.ExpiryStatus)
	}

	if _, err := svc.Create(ctx, domains.Input{Name: "EXAMPLE.com"}); codeOf(err) != "domain_duplicate" {
		t.Errorf("duplicate error = %v", err)
	}
	for _, bad := range []string{"", "not a domain", "http://example.com", "example", "bad_label.com", "-bad.com"} {
		if _, err := svc.Create(ctx, domains.Input{Name: bad}); err == nil {
			t.Errorf("expected invalid domain %q to fail", bad)
		}
	}
	if _, err := svc.Create(ctx, domains.Input{Name: "ok.com", AutoRenew: "maybe"}); codeOf(err) != "domain_auto_renew_invalid" {
		t.Errorf("auto renew validation = %v", err)
	}
	if _, err := svc.Create(ctx, domains.Input{Name: "ok.com", ExpiryDate: "16-01-2027"}); codeOf(err) != "domain_expiry_invalid" {
		t.Errorf("expiry validation = %v", err)
	}

	check, err := svc.CheckName(ctx, "Example.com")
	if err != nil {
		t.Fatal(err)
	}
	if !check.Valid || !check.Exists || check.ExistingID != created.ID {
		t.Errorf("name check = %+v", check)
	}
	badCheck, _ := svc.CheckName(ctx, "not a domain")
	if badCheck.Valid || badCheck.ValidError == "" {
		t.Errorf("bad name check = %+v", badCheck)
	}

	updated, err := svc.Update(ctx, created.ID, domains.Input{
		Name: "example.com", Registrar: "Namecheap", ExpiryDate: "", AutoRenew: "off",
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated.Registrar != "Namecheap" || updated.ExpiryDate != "" || updated.AutoRenew != "off" {
		t.Errorf("updated = %+v", updated)
	}
	if updated.DaysLeft != nil || updated.ExpiryStatus != "unknown" {
		t.Errorf("status after clearing expiry = %v / %q", updated.DaysLeft, updated.ExpiryStatus)
	}

	// IDN names normalize to punycode.
	idn, err := svc.Create(ctx, domains.Input{Name: "বাংলা.com"})
	if err != nil {
		t.Fatalf("idn create: %v", err)
	}
	if !strings.HasPrefix(idn.Name, "xn--") {
		t.Errorf("idn name = %q, want punycode", idn.Name)
	}

	if err := svc.Delete(ctx, created.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := svc.Get(ctx, created.ID); codeOf(err) != "domain_not_found" {
		t.Errorf("get deleted = %v", err)
	}
}

func TestDomainServerLinkSurvivesRenameAndUnlinksOnDelete(t *testing.T) {
	ctx := context.Background()
	svc, st, closeStore := newService(t, time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC))
	defer closeStore()
	seedServer(t, st, "srv-1", "Production VPS")

	domain, err := svc.Create(ctx, domains.Input{Name: "linked.dev", ServerID: "srv-1"})
	if err != nil {
		t.Fatal(err)
	}
	if domain.ServerName != "Production VPS" {
		t.Errorf("serverName = %q", domain.ServerName)
	}
	if _, err := st.DB.Exec(`UPDATE servers SET name = 'Prod 01' WHERE id = 'srv-1'`); err != nil {
		t.Fatal(err)
	}
	got, err := svc.Get(ctx, domain.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.ServerName != "Prod 01" {
		t.Errorf("serverName after rename = %q", got.ServerName)
	}
	if _, err := st.DB.Exec(`DELETE FROM servers WHERE id = 'srv-1'`); err != nil {
		t.Fatal(err)
	}
	got, err = svc.Get(ctx, domain.ID)
	if err != nil {
		t.Fatalf("domain should survive server delete: %v", err)
	}
	if got.ServerID != "" || got.ServerName != "" {
		t.Errorf("server link not cleared: %+v", got)
	}
	if _, err := svc.Create(ctx, domains.Input{Name: "x.com", ServerID: "missing"}); codeOf(err) != "domain_server_not_found" {
		t.Errorf("missing server error = %v", err)
	}
}

func TestDomainListSearchFilterSortAndSummary(t *testing.T) {
	ctx := context.Background()
	svc, st, closeStore := newService(t, time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC))
	defer closeStore()
	seedServer(t, st, "srv-1", "Prod")

	// 31 days safe, 30 days soon, 7 days critical, expired, no expiry.
	for _, in := range []domains.Input{
		{Name: "safe.com", Registrar: "Cloudflare", ExpiryDate: "2027-01-17", AutoRenew: "on"},
		{Name: "soon.com", Registrar: "Namecheap", ExpiryDate: "2027-01-16", AutoRenew: "off", ServerID: "srv-1"},
		{Name: "critical.com", Registrar: "Cloudflare", ExpiryDate: "2026-12-24", AutoRenew: "on"},
		{Name: "expired.com", Registrar: "Local", ExpiryDate: "2026-12-14", AutoRenew: "off"},
		{Name: "nodate.com", Registrar: "Cloudflare", AutoRenew: "unknown"},
	} {
		if _, err := svc.Create(ctx, in); err != nil {
			t.Fatalf("create %s: %v", in.Name, err)
		}
	}

	all, err := svc.List(ctx, domains.Filter{})
	if err != nil {
		t.Fatal(err)
	}
	if all.Total != 5 || len(all.Domains) != 5 {
		t.Fatalf("all = %d / %d", len(all.Domains), all.Total)
	}
	// Default sort: soonest expiry first, null last.
	wantOrder := []string{"expired.com", "critical.com", "soon.com", "safe.com", "nodate.com"}
	for i, want := range wantOrder {
		if all.Domains[i].Name != want {
			t.Errorf("order[%d] = %q, want %q", i, all.Domains[i].Name, want)
		}
	}
	statuses := map[string]string{}
	days := map[string]int{}
	for _, d := range all.Domains {
		statuses[d.Name] = d.ExpiryStatus
		if d.DaysLeft != nil {
			days[d.Name] = *d.DaysLeft
		}
	}
	if statuses["safe.com"] != "safe" || days["safe.com"] != 31 {
		t.Errorf("safe = %s/%d", statuses["safe.com"], days["safe.com"])
	}
	if statuses["soon.com"] != "soon" || days["soon.com"] != 30 {
		t.Errorf("soon = %s/%d", statuses["soon.com"], days["soon.com"])
	}
	if statuses["critical.com"] != "critical" || days["critical.com"] != 7 {
		t.Errorf("critical = %s/%d", statuses["critical.com"], days["critical.com"])
	}
	if statuses["expired.com"] != "expired" || days["expired.com"] != -3 {
		t.Errorf("expired = %s/%d", statuses["expired.com"], days["expired.com"])
	}
	if statuses["nodate.com"] != "unknown" {
		t.Errorf("nodate status = %q", statuses["nodate.com"])
	}

	expiring, _ := svc.List(ctx, domains.Filter{Filter: "expiring_soon"})
	if expiring.Total != 2 {
		t.Errorf("expiring total = %d, want 2 (soon + critical)", expiring.Total)
	}
	expired, _ := svc.List(ctx, domains.Filter{Filter: "expired"})
	if expired.Total != 1 || expired.Domains[0].Name != "expired.com" {
		t.Errorf("expired = %+v", expired)
	}
	autoOff, _ := svc.List(ctx, domains.Filter{Filter: "auto_renew_off"})
	if autoOff.Total != 2 {
		t.Errorf("auto renew off = %d", autoOff.Total)
	}
	linked, _ := svc.List(ctx, domains.Filter{Filter: "linked_server"})
	if linked.Total != 1 || linked.Domains[0].Name != "soon.com" {
		t.Errorf("linked = %+v", linked)
	}
	search, _ := svc.List(ctx, domains.Filter{Search: "namecheap"})
	if search.Total != 1 || search.Domains[0].Name != "soon.com" {
		t.Errorf("search = %+v", search)
	}
	byName, _ := svc.List(ctx, domains.Filter{Sort: "name"})
	if byName.Domains[0].Name != "critical.com" {
		t.Errorf("name sort first = %q", byName.Domains[0].Name)
	}

	paged, err := svc.List(ctx, domains.Filter{Limit: 2, Offset: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(paged.Domains) != 2 || paged.Total != 5 || paged.Domains[0].Name != "critical.com" {
		t.Errorf("page = %+v", paged)
	}

	summary, err := svc.Summary(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if summary.Total != 5 || summary.ExpiringSoon != 2 || summary.Expired != 1 || summary.AutoRenewOff != 2 {
		t.Errorf("summary = %+v", summary)
	}
}

func TestDomainExportCSV(t *testing.T) {
	ctx := context.Background()
	svc, st, closeStore := newService(t, time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC))
	defer closeStore()
	seedServer(t, st, "srv-1", "Prod")
	created, err := svc.Create(ctx, domains.Input{
		Name: "export.com", Registrar: "Cloud, Inc", ExpiryDate: "2027-06-01",
		AutoRenew: "on", ServerID: "srv-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.Exec(`INSERT INTO domain_ssl_checks
		(id, domain_id, checked_at, ok, issuer, not_before, not_after, sans, error_message)
		VALUES ('c1', ?, '2026-12-17T09:00:00Z', 1, 'Issuer', '2026-01-01T00:00:00Z', '2027-03-02T00:00:00Z', '[]', '')`,
		created.ID); err != nil {
		t.Fatal(err)
	}
	out, err := svc.ExportCSV(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "domain,registrar,expiry,auto_renew,server,ssl_expiry") {
		t.Errorf("csv header missing: %s", out)
	}
	if !strings.Contains(out, `export.com,"Cloud, Inc",2027-06-01,on,Prod,2027-03-02`) {
		t.Errorf("csv row = %s", out)
	}
}
