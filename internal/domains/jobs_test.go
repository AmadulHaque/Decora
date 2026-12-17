package domains_test

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"decora/internal/domains"
)

func waitJob(t *testing.T, svc *domains.Service, id string) domains.JobStatus {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		job, err := svc.DomainJob(id)
		if err != nil {
			t.Fatal(err)
		}
		if job.Status != "running" {
			return job
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("job %s did not finish", id)
	return domains.JobStatus{}
}

func TestImportPreviewBulkAndIdempotent(t *testing.T) {
	ctx := context.Background()
	svc, _, closeStore := newService(t, time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC))
	defer closeStore()

	var b strings.Builder
	b.WriteString("domain,registrar,expiry,auto-renew\n")
	for i := 0; i < 1000; i++ {
		fmt.Fprintf(&b, "bulk-%04d.example.com,Cloudflare,2027-01-16,on\n", i)
	}
	for i := 0; i < 50; i++ {
		fmt.Fprintf(&b, "bulk-%04d.example.com,Cloudflare,2027-01-16,on\n", i)
	}
	b.WriteString("not a domain,Cloudflare,2027-01-16,on\n")
	b.WriteString("bad-date.example.com,Cloudflare,not-a-date,on\n")
	b.WriteString("bad-renew.example.com,Cloudflare,2027-01-16,sometimes\n")

	preview, err := svc.PreviewDomainImport(ctx, b.String())
	if err != nil {
		t.Fatal(err)
	}
	if preview.Total != 1053 || preview.New != 1000 || preview.Duplicates != 50 || preview.Invalid != 3 {
		t.Fatalf("preview = %+v", preview)
	}
	if len(preview.InvalidRows) != 3 || preview.InvalidRows[0].Row != 1051 {
		t.Errorf("invalid rows = %+v", preview.InvalidRows)
	}

	events := 0
	svc.SetEventSink(func(event string, payload any) {
		if event == "domains:job" {
			events++
		}
	})
	job, err := svc.ImportDomains(ctx, b.String())
	if err != nil {
		t.Fatal(err)
	}
	final := waitJob(t, svc, job.ID)
	if final.Status != "done" || final.Total != 1053 || final.Done != 1053 {
		t.Errorf("import job = %+v", final)
	}
	if final.Added != 1000 || final.Skipped != 50 || final.Invalid != 3 {
		t.Errorf("counts = added %d skipped %d invalid %d", final.Added, final.Skipped, final.Invalid)
	}
	if len(final.InvalidRows) != 3 {
		t.Errorf("invalid rows = %+v", final.InvalidRows)
	}
	if events < 2 {
		t.Errorf("job events = %d, want progress events", events)
	}

	list, err := svc.List(ctx, domains.Filter{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if list.Total != 1000 {
		t.Errorf("domains after import = %d, want 1000", list.Total)
	}

	// Re-importing the same text adds nothing.
	reimport, err := svc.ImportDomains(ctx, b.String())
	if err != nil {
		t.Fatal(err)
	}
	second := waitJob(t, svc, reimport.ID)
	if second.Status != "done" || second.Added != 0 || second.Skipped != 1050 || second.Invalid != 3 {
		t.Errorf("reimport = %+v", second)
	}
	list, _ = svc.List(ctx, domains.Filter{Limit: 10})
	if list.Total != 1000 {
		t.Errorf("domains after reimport = %d, want 1000", list.Total)
	}
}

func TestImportQuotedCSVAndCancel(t *testing.T) {
	ctx := context.Background()
	svc, _, closeStore := newService(t, time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC))
	defer closeStore()

	preview, err := svc.PreviewDomainImport(ctx, "example.com,\"Cloud, Inc\",2027-01-16,off\nsecond.example.com\t\t2027-02-01\tyes\n")
	if err != nil {
		t.Fatal(err)
	}
	if preview.New != 2 || preview.Invalid != 0 {
		t.Errorf("quoted/tab preview = %+v", preview)
	}

	var once sync.Once
	firstEvent := make(chan struct{})
	release := make(chan struct{})
	svc.SetEventSink(func(event string, payload any) {
		if event != "domains:job" {
			return
		}
		once.Do(func() {
			close(firstEvent)
			<-release
		})
	})
	var text strings.Builder
	for i := 0; i < 20; i++ {
		fmt.Fprintf(&text, "cancel-%02d.example.com\n", i)
	}
	job, err := svc.ImportDomains(ctx, text.String())
	if err != nil {
		t.Fatal(err)
	}
	<-firstEvent
	if err := svc.CancelDomainJob(job.ID); err != nil {
		t.Fatal(err)
	}
	close(release)
	final := waitJob(t, svc, job.ID)
	if final.Status != "cancelled" {
		t.Errorf("cancelled job = %+v", final)
	}
	if final.Done >= job.Total {
		t.Errorf("cancel did not stop early: done %d of %d", final.Done, job.Total)
	}
	if err := svc.CancelDomainJob("missing"); err == nil {
		t.Error("expected missing job cancel to fail")
	}
}

type hostSSL struct {
	block   bool
	started chan struct{}
	once    sync.Once
}

func (h *hostSSL) Check(ctx context.Context, host string) domains.SSLData {
	if h.block {
		h.once.Do(func() { close(h.started) })
		<-ctx.Done()
		return domains.SSLData{Ok: false, ErrorMessage: "cancelled"}
	}
	if strings.HasPrefix(host, "bad") {
		return domains.SSLData{Ok: false, ErrorMessage: "connection refused"}
	}
	return domains.SSLData{Ok: true, Issuer: "CN=Test CA", NotAfter: "2027-06-01T00:00:00Z"}
}

type hostRDAP struct{}

func (hostRDAP) Lookup(ctx context.Context, name string) (domains.RDAPData, error) {
	if strings.HasPrefix(name, "bad") {
		return domains.RDAPData{}, fmt.Errorf("RDAP offline")
	}
	return domains.RDAPData{Registrar: "Cloudflare", ExpiryDate: "2027-06-01T00:00:00Z"}, nil
}

type hostDNS struct{}

func (hostDNS) Lookup(ctx context.Context, name string) (map[string][]string, error) {
	if strings.HasPrefix(name, "bad") {
		return nil, fmt.Errorf("DNS timeout")
	}
	return map[string][]string{"A": {"93.184.216.34"}}, nil
}

func TestCheckAllIsolatesFailuresAndCompletes(t *testing.T) {
	ctx := context.Background()
	svc, _, closeStore := newService(t, time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC))
	defer closeStore()
	svc.SetCheckers(&hostSSL{}, hostRDAP{}, hostDNS{})
	good, _ := svc.Create(ctx, domains.Input{Name: "good.com"})
	bad, _ := svc.Create(ctx, domains.Input{Name: "bad.com"})

	job, err := svc.CheckAllDomains(ctx)
	if err != nil {
		t.Fatal(err)
	}
	final := waitJob(t, svc, job.ID)
	if final.Status != "done" || final.Total != 2 || final.Done != 2 || final.Failed != 1 {
		t.Errorf("check-all job = %+v", final)
	}
	goodDetail, err := svc.GetDomainDetail(ctx, good.ID)
	if err != nil {
		t.Fatal(err)
	}
	if goodDetail.SSL == nil || !goodDetail.SSL.Ok || goodDetail.RDAP == nil || !goodDetail.RDAP.Ok || goodDetail.DNS == nil || !goodDetail.DNS.Ok {
		t.Errorf("good domain checks = %+v", goodDetail)
	}
	badDetail, err := svc.GetDomainDetail(ctx, bad.ID)
	if err != nil {
		t.Fatal(err)
	}
	if badDetail.SSL == nil || badDetail.SSL.Ok || badDetail.RDAP == nil || badDetail.RDAP.Ok || badDetail.DNS == nil || badDetail.DNS.Ok {
		t.Errorf("bad domain failures not recorded: %+v", badDetail)
	}
}

func TestCheckAllCancelStopsWorkers(t *testing.T) {
	ctx := context.Background()
	svc, _, closeStore := newService(t, time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC))
	defer closeStore()
	ssl := &hostSSL{block: true, started: make(chan struct{})}
	svc.SetCheckers(ssl, hostRDAP{}, hostDNS{})
	for i := 0; i < 6; i++ {
		if _, err := svc.Create(ctx, domains.Input{Name: fmt.Sprintf("slow-%02d.example.com", i)}); err != nil {
			t.Fatal(err)
		}
	}
	job, err := svc.CheckAllDomains(ctx)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-ssl.started:
	case <-time.After(3 * time.Second):
		t.Fatal("check-all did not start workers")
	}
	if err := svc.CancelDomainJob(job.ID); err != nil {
		t.Fatal(err)
	}
	final := waitJob(t, svc, job.ID)
	if final.Status != "cancelled" {
		t.Errorf("check-all after cancel = %+v", final)
	}
}
