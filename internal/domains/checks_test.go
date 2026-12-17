package domains_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"decora/internal/domains"
)

type fakeSSL struct {
	data domains.SSLData
}

func (f *fakeSSL) Check(ctx context.Context, host string) domains.SSLData { return f.data }

type fakeRDAP struct {
	data domains.RDAPData
	err  error
}

func (f *fakeRDAP) Lookup(ctx context.Context, name string) (domains.RDAPData, error) {
	return f.data, f.err
}

type fakeDNS struct {
	records map[string][]string
	err     error
}

func (f *fakeDNS) Lookup(ctx context.Context, name string) (map[string][]string, error) {
	return f.records, f.err
}

func TestSSLCheckStoresSummaryAndPrunesTo20(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	svc, st, closeStore := newService(t, now)
	defer closeStore()
	ssl := &fakeSSL{data: domains.SSLData{
		Ok: true, Issuer: "CN=Let's Encrypt R3", NotBefore: "2026-12-01T00:00:00Z",
		NotAfter: "2027-03-01T00:00:00Z", Sans: []string{"example.com", "www.example.com"},
	}}
	svc.SetCheckers(ssl, &fakeRDAP{}, &fakeDNS{})
	d, err := svc.Create(ctx, domains.Input{Name: "example.com"})
	if err != nil {
		t.Fatal(err)
	}

	summary, err := svc.CheckDomainSSL(ctx, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !summary.Ok || summary.Issuer != "CN=Let's Encrypt R3" {
		t.Errorf("summary = %+v", summary)
	}
	if summary.DaysLeft == nil || *summary.DaysLeft != 74 {
		t.Errorf("ssl daysLeft = %v, want 74", summary.DaysLeft)
	}
	if summary.Status != "safe" || len(summary.Sans) != 2 {
		t.Errorf("status/sans = %q / %v", summary.Status, summary.Sans)
	}

	for i := 0; i < 25; i++ {
		now = now.Add(time.Minute)
		svc.SetClock(func() time.Time { return now })
		if _, err := svc.CheckDomainSSL(ctx, d.ID); err != nil {
			t.Fatal(err)
		}
	}
	var count int
	if err := st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM domain_ssl_checks WHERE domain_id = ?`, d.ID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 20 {
		t.Errorf("ssl checks kept = %d, want 20", count)
	}
}

func TestSSLCheckProblemMarkedNotHealthy(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	svc, _, closeStore := newService(t, now)
	defer closeStore()
	svc.SetCheckers(&fakeSSL{data: domains.SSLData{
		Ok: false, Issuer: "CN=Self Signed", NotAfter: "2027-01-05T00:00:00Z",
		ErrorMessage: "Certificate verification failed: x509: certificate signed by unknown authority",
	}}, &fakeRDAP{}, &fakeDNS{})
	d, _ := svc.Create(ctx, domains.Input{Name: "badssl.com"})

	summary, err := svc.CheckDomainSSL(ctx, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	if summary.Ok {
		t.Error("problem certificate must not be ok")
	}
	if summary.Status != "problem" {
		t.Errorf("status = %q, want problem", summary.Status)
	}
	if summary.DaysLeft == nil || *summary.DaysLeft != 19 {
		t.Errorf("daysLeft = %v, want 19 from notAfter", summary.DaysLeft)
	}
	got, err := svc.Get(ctx, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.SSL == nil || got.SSL.Ok || got.SSL.Status != "problem" {
		t.Errorf("cached ssl = %+v", got.SSL)
	}
}

func TestRDAPAndDNSCacheOfflineResults(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	svc, _, closeStore := newService(t, now)
	defer closeStore()
	rdap := &fakeRDAP{data: domains.RDAPData{
		Registrar: "Cloudflare, Inc.", CreatedDate: "2020-01-01T00:00:00Z",
		ExpiryDate: "2027-01-01T00:00:00Z", Status: []string{"client transfer prohibited"},
		NameServers: []string{"ns1.cloudflare.com"},
	}}
	dns := &fakeDNS{records: map[string][]string{
		"A": {"93.184.216.34"}, "AAAA": {"2606:2800:220:1:248:1893:25c8:1946"},
		"CNAME": {"edge.example.net"}, "MX": {"10 mail.example.com"},
		"TXT": {"v=spf1 -all"}, "NS": {"ns1.cloudflare.com"},
	}}
	svc.SetCheckers(&fakeSSL{}, rdap, dns)
	d, _ := svc.Create(ctx, domains.Input{Name: "example.com"})

	if _, err := svc.LookupDomainRDAP(ctx, d.ID); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Hour)
	svc.SetClock(func() time.Time { return now })
	dnsResult, err := svc.LookupDomainDNS(ctx, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !dnsResult.Ok || len(dnsResult.Records["A"]) != 1 || dnsResult.Records["MX"][0] != "10 mail.example.com" {
		t.Errorf("dns = %+v", dnsResult)
	}

	// Network fails: the last good payload stays available and the error is stored.
	rdap.err = errors.New("RDAP lookup failed: timeout")
	dns.err = errors.New("DNS lookup failed: timeout")
	now = now.Add(time.Hour)
	svc.SetClock(func() time.Time { return now })
	rdapResult, err := svc.LookupDomainRDAP(ctx, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	if rdapResult.Ok || !rdapResult.Cached || rdapResult.Registrar != "Cloudflare, Inc." {
		t.Errorf("cached rdap = %+v", rdapResult)
	}
	if rdapResult.ErrorMessage == "" {
		t.Error("expected RDAP error message")
	}
	dnsCached, err := svc.LookupDomainDNS(ctx, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	if dnsCached.Ok || !dnsCached.Cached || len(dnsCached.Records["A"]) != 1 {
		t.Errorf("cached dns = %+v", dnsCached)
	}

	detail, err := svc.GetDomainDetail(ctx, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	if detail.RDAP == nil || detail.RDAP.Registrar != "Cloudflare, Inc." {
		t.Errorf("detail rdap = %+v", detail.RDAP)
	}
	if detail.DNS == nil || len(detail.DNS.Records["TXT"]) != 1 {
		t.Errorf("detail dns = %+v", detail.DNS)
	}
}

func TestCheckDomainAllIsolatesFailures(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	svc, _, closeStore := newService(t, now)
	defer closeStore()
	svc.SetCheckers(
		&fakeSSL{data: domains.SSLData{Ok: true, NotAfter: "2027-06-01T00:00:00Z", ErrorMessage: ""}},
		&fakeRDAP{err: errors.New("RDAP offline")},
		&fakeDNS{err: errors.New("DNS offline")},
	)
	okDomain, _ := svc.Create(ctx, domains.Input{Name: "good.com"})
	badDomain, _ := svc.Create(ctx, domains.Input{Name: "bad.com"})

	detail, err := svc.CheckDomainAll(ctx, okDomain.ID)
	if err != nil {
		t.Fatalf("CheckDomainAll returned fatal error for per-check failure: %v", err)
	}
	if detail.SSL == nil || !detail.SSL.Ok {
		t.Errorf("ssl should succeed: %+v", detail.SSL)
	}
	if detail.RDAP == nil || detail.RDAP.Ok || detail.RDAP.ErrorMessage == "" {
		t.Errorf("rdap failure not recorded: %+v", detail.RDAP)
	}
	if detail.DNS == nil || detail.DNS.Ok || detail.DNS.ErrorMessage == "" {
		t.Errorf("dns failure not recorded: %+v", detail.DNS)
	}
	if _, err := svc.CheckDomainAll(ctx, badDomain.ID); err != nil {
		t.Fatalf("second domain should still check: %v", err)
	}
}
