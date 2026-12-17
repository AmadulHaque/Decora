package domains

import (
	"context"
	"database/sql"
	"encoding/csv"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/net/idna"

	"decora/internal/apperr"
)

const (
	AutoRenewOn      = "on"
	AutoRenewOff     = "off"
	AutoRenewUnknown = "unknown"
)

// Domain is one tracked domain with its linked server and computed expiry
// status. It is safe to send to the frontend: this service stores no secrets.
type Domain struct {
	ID           string      `json:"id"`
	Name         string      `json:"name"`
	Registrar    string      `json:"registrar"`
	ExpiryDate   string      `json:"expiryDate,omitempty"`
	AutoRenew    string      `json:"autoRenew"`
	ServerID     string      `json:"serverId,omitempty"`
	ServerName   string      `json:"serverName,omitempty"`
	SiteName     string      `json:"siteName,omitempty"`
	Notes        string      `json:"notes,omitempty"`
	DaysLeft     *int        `json:"daysLeft,omitempty"`
	ExpiryStatus string      `json:"expiryStatus"`
	SSL          *SSLSummary `json:"ssl,omitempty"`
	CreatedAt    string      `json:"createdAt"`
	UpdatedAt    string      `json:"updatedAt"`
}

type Input struct {
	Name       string `json:"name"`
	Registrar  string `json:"registrar,omitempty"`
	ExpiryDate string `json:"expiryDate,omitempty"`
	AutoRenew  string `json:"autoRenew,omitempty"`
	ServerID   string `json:"serverId,omitempty"`
	SiteName   string `json:"siteName,omitempty"`
	Notes      string `json:"notes,omitempty"`
}

type Filter struct {
	Search string `json:"search,omitempty"`
	// Filter is all (default), expiring_soon, expired, auto_renew_off or
	// linked_server.
	Filter string `json:"filter,omitempty"`
	// Sort is expiry (default), name or registrar.
	Sort   string `json:"sort,omitempty"`
	Limit  int    `json:"limit,omitempty"`
	Offset int    `json:"offset,omitempty"`
}

type ListResult struct {
	Domains []Domain `json:"domains"`
	Total   int      `json:"total"`
}

type Summary struct {
	Total           int `json:"total"`
	ExpiringSoon    int `json:"expiringSoon"`
	Expired         int `json:"expired"`
	SSLExpiringSoon int `json:"sslExpiringSoon"`
	SSLExpired      int `json:"sslExpired"`
	AutoRenewOff    int `json:"autoRenewOff"`
	ActiveAlerts    int `json:"activeAlerts"`
}

type NameCheck struct {
	Normalized   string `json:"normalized"`
	Valid        bool   `json:"valid"`
	ValidError   string `json:"validError,omitempty"`
	Exists       bool   `json:"exists"`
	ExistingID   string `json:"existingId,omitempty"`
	ExistingName string `json:"existingName,omitempty"`
}

type Service struct {
	db  *sql.DB
	now func() time.Time

	sslChecker SSLChecker
	rdapClient RDAPClient
	dnsLookup  DNSResolver
	notifier   Notifier
	eventSink  func(event string, payload any)

	alertMu     syncMutex
	alertCancel func()

	jobMu syncMutex
	jobs  map[string]*Job
}

func New(db *sql.DB) *Service {
	return &Service{
		db:         db,
		now:        time.Now,
		sslChecker: defaultSSLChecker{},
		rdapClient: defaultRDAPClient{},
		dnsLookup:  defaultDNSResolver{},
		notifier:   defaultNotifier{},
		jobs:       map[string]*Job{},
	}
}

func (s *Service) SetNotifier(notifier Notifier) {
	if notifier != nil {
		s.notifier = notifier
	}
}

func (s *Service) SetEventSink(sink func(event string, payload any)) {
	s.eventSink = sink
}

// SetCheckers replaces the network clients. Tests use fakes so no request
// leaves the machine; production code keeps the defaults.
func (s *Service) SetCheckers(ssl SSLChecker, rdap RDAPClient, dns DNSResolver) {
	if ssl != nil {
		s.sslChecker = ssl
	}
	if rdap != nil {
		s.rdapClient = rdap
	}
	if dns != nil {
		s.dnsLookup = dns
	}
}

// SetClock lets tests drive expiry boundaries and alert thresholds.
func (s *Service) SetClock(now func() time.Time) {
	if now != nil {
		s.now = now
	}
}

// NewWithClock is the test-friendly constructor.
func NewWithClock(db *sql.DB, now func() time.Time) *Service {
	s := New(db)
	s.SetClock(now)
	return s
}

const domainColumns = `d.id, d.name, d.registrar, COALESCE(d.expiry_date,''), d.auto_renew,
	COALESCE(d.server_id,''), COALESCE(srv.name,''), d.site_name, d.notes,
	d.created_at, d.updated_at`

func (s *Service) scanDomain(row interface{ Scan(...any) error }) (Domain, error) {
	var d Domain
	err := row.Scan(&d.ID, &d.Name, &d.Registrar, &d.ExpiryDate, &d.AutoRenew,
		&d.ServerID, &d.ServerName, &d.SiteName, &d.Notes, &d.CreatedAt, &d.UpdatedAt)
	if err != nil {
		return d, err
	}
	s.decorate(&d)
	return d, nil
}

func (s *Service) decorate(d *Domain) {
	d.DaysLeft = daysUntil(s.now, d.ExpiryDate)
	d.ExpiryStatus = statusForDays(d.DaysLeft)
}

func (s *Service) List(ctx context.Context, f Filter) (ListResult, error) {
	where := []string{"1=1"}
	args := []any{}
	search := strings.TrimSpace(f.Search)
	if search != "" {
		like := "%" + strings.ToLower(search) + "%"
		where = append(where, `(LOWER(d.name) LIKE ? OR LOWER(d.registrar) LIKE ?
			OR LOWER(d.site_name) LIKE ? OR LOWER(d.notes) LIKE ? OR LOWER(COALESCE(srv.name,'')) LIKE ?)`)
		args = append(args, like, like, like, like, like)
	}
	today := s.today()
	switch strings.TrimSpace(f.Filter) {
	case "", "all":
	case "expiring_soon":
		until := addDays(today, 30)
		where = append(where, `d.expiry_date IS NOT NULL AND d.expiry_date <> '' AND d.expiry_date >= ? AND d.expiry_date <= ?`)
		args = append(args, today, until)
	case "expired":
		where = append(where, `d.expiry_date IS NOT NULL AND d.expiry_date <> '' AND d.expiry_date < ?`)
		args = append(args, today)
	case "auto_renew_off":
		where = append(where, `d.auto_renew = 'off'`)
	case "linked_server":
		where = append(where, `d.server_id IS NOT NULL AND d.server_id <> ''`)
	default:
		return ListResult{}, apperr.New("domain_filter_invalid", "unknown domain filter")
	}

	order := `d.expiry_date IS NULL, d.expiry_date = '', d.expiry_date ASC, d.name COLLATE NOCASE`
	switch strings.TrimSpace(f.Sort) {
	case "", "expiry":
	case "name":
		order = `d.name COLLATE NOCASE, d.created_at`
	case "registrar":
		order = `d.registrar COLLATE NOCASE, d.name COLLATE NOCASE`
	default:
		return ListResult{}, apperr.New("domain_sort_invalid", "unknown domain sort")
	}

	whereSQL := strings.Join(where, " AND ")
	var total int
	countArgs := append([]any{}, args...)
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM domains d
		LEFT JOIN servers srv ON srv.id = d.server_id WHERE `+whereSQL, countArgs...).Scan(&total); err != nil {
		return ListResult{}, err
	}

	limit := f.Limit
	if limit <= 0 {
		limit = 200
	}
	if limit > 1000 {
		limit = 1000
	}
	offset := f.Offset
	if offset < 0 {
		offset = 0
	}
	pageArgs := append(args, limit, offset)
	rows, err := s.db.QueryContext(ctx, `SELECT `+domainColumns+` FROM domains d
		LEFT JOIN servers srv ON srv.id = d.server_id WHERE `+whereSQL+`
		ORDER BY `+order+` LIMIT ? OFFSET ?`, pageArgs...)
	if err != nil {
		return ListResult{}, err
	}
	defer rows.Close()

	out := ListResult{Domains: []Domain{}, Total: total}
	for rows.Next() {
		d, err := s.scanDomain(rows)
		if err != nil {
			return ListResult{}, err
		}
		out.Domains = append(out.Domains, d)
	}
	if err := rows.Err(); err != nil {
		return ListResult{}, err
	}
	if err := s.attachLatestSSL(ctx, out.Domains); err != nil {
		return ListResult{}, err
	}
	return out, nil
}

func (s *Service) Get(ctx context.Context, id string) (Domain, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+domainColumns+` FROM domains d
		LEFT JOIN servers srv ON srv.id = d.server_id WHERE d.id = ?`, id)
	d, err := s.scanDomain(row)
	if err == sql.ErrNoRows {
		return Domain{}, apperr.New("domain_not_found", "domain not found")
	}
	if err != nil {
		return Domain{}, err
	}
	list := []Domain{d}
	if err := s.attachLatestSSL(ctx, list); err != nil {
		return Domain{}, err
	}
	return list[0], nil
}

func (s *Service) Create(ctx context.Context, in Input) (Domain, error) {
	in = normaliseInput(in)
	if err := s.validate(ctx, in); err != nil {
		return Domain{}, err
	}
	if err := s.ensureUnique(ctx, in.Name, ""); err != nil {
		return Domain{}, err
	}
	if err := s.ensureServer(ctx, in.ServerID); err != nil {
		return Domain{}, err
	}
	id := uuid.NewString()
	now := s.now().UTC().Format(time.RFC3339)
	_, err := s.db.ExecContext(ctx, `INSERT INTO domains
		(id, name, registrar, expiry_date, auto_renew, server_id, site_name, notes, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, in.Name, strings.TrimSpace(in.Registrar), nullIfEmpty(in.ExpiryDate), in.AutoRenew,
		nullIfEmpty(in.ServerID), strings.TrimSpace(in.SiteName), strings.TrimSpace(in.Notes), now, now)
	if err != nil {
		if isUniqueError(err) {
			return Domain{}, apperr.New("domain_duplicate", "a domain with this name already exists")
		}
		return Domain{}, err
	}
	return s.Get(ctx, id)
}

func (s *Service) Update(ctx context.Context, id string, in Input) (Domain, error) {
	existing, err := s.Get(ctx, id)
	if err != nil {
		return Domain{}, err
	}
	in = normaliseInput(in)
	if err := s.validate(ctx, in); err != nil {
		return Domain{}, err
	}
	if err := s.ensureUnique(ctx, in.Name, existing.ID); err != nil {
		return Domain{}, err
	}
	if err := s.ensureServer(ctx, in.ServerID); err != nil {
		return Domain{}, err
	}
	_, err = s.db.ExecContext(ctx, `UPDATE domains SET
		name = ?, registrar = ?, expiry_date = ?, auto_renew = ?, server_id = ?,
		site_name = ?, notes = ?, updated_at = ? WHERE id = ?`,
		in.Name, strings.TrimSpace(in.Registrar), nullIfEmpty(in.ExpiryDate), in.AutoRenew,
		nullIfEmpty(in.ServerID), strings.TrimSpace(in.SiteName), strings.TrimSpace(in.Notes),
		s.now().UTC().Format(time.RFC3339), id)
	if err != nil {
		if isUniqueError(err) {
			return Domain{}, apperr.New("domain_duplicate", "a domain with this name already exists")
		}
		return Domain{}, err
	}
	return s.Get(ctx, id)
}

func (s *Service) Delete(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM domains WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return apperr.New("domain_not_found", "domain not found")
	}
	return nil
}

func (s *Service) CheckName(ctx context.Context, name string) (NameCheck, error) {
	normalized, err := NormalizeName(name)
	check := NameCheck{Normalized: normalized}
	if err != nil {
		check.ValidError = err.Error()
		return check, nil
	}
	check.Valid = true
	var existingID, existingName string
	err = s.db.QueryRowContext(ctx, `SELECT id, name FROM domains WHERE name = ?`, normalized).
		Scan(&existingID, &existingName)
	if err == nil {
		check.Exists = true
		check.ExistingID = existingID
		check.ExistingName = existingName
	} else if !errors.Is(err, sql.ErrNoRows) {
		return check, err
	}
	return check, nil
}

func (s *Service) Summary(ctx context.Context) (Summary, error) {
	list, err := s.List(ctx, Filter{Limit: 1000})
	if err != nil {
		return Summary{}, err
	}
	out := Summary{Total: list.Total}
	for _, d := range list.Domains {
		if d.DaysLeft != nil {
			switch {
			case *d.DaysLeft < 0:
				out.Expired++
			case *d.DaysLeft <= 30:
				out.ExpiringSoon++
			}
		}
		if d.SSL != nil && d.SSL.DaysLeft != nil {
			switch {
			case *d.SSL.DaysLeft < 0:
				out.SSLExpired++
			case *d.SSL.DaysLeft <= 30:
				out.SSLExpiringSoon++
			}
		}
		if d.AutoRenew == AutoRenewOff {
			out.AutoRenewOff++
		}
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM domain_alerts WHERE dismissed_at IS NULL`).
		Scan(&out.ActiveAlerts); err != nil {
		return Summary{}, err
	}
	return out, nil
}

// ExportCSV returns every domain as CSV, including the latest SSL expiry.
func (s *Service) ExportCSV(ctx context.Context) (string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT d.name, d.registrar, COALESCE(d.expiry_date,''),
		d.auto_renew, COALESCE(srv.name,''), COALESCE((
			SELECT c.not_after FROM domain_ssl_checks c
			WHERE c.domain_id = d.id AND c.not_after <> ''
			ORDER BY c.checked_at DESC LIMIT 1
		), '')
		FROM domains d LEFT JOIN servers srv ON srv.id = d.server_id
		ORDER BY d.expiry_date IS NULL, d.expiry_date = '', d.expiry_date ASC, d.name COLLATE NOCASE`)
	if err != nil {
		return "", err
	}
	defer rows.Close()

	var b strings.Builder
	w := csv.NewWriter(&b)
	if err := w.Write([]string{"domain", "registrar", "expiry", "auto_renew", "server", "ssl_expiry"}); err != nil {
		return "", err
	}
	for rows.Next() {
		var name, registrar, expiry, autoRenew, server, sslExpiry string
		if err := rows.Scan(&name, &registrar, &expiry, &autoRenew, &server, &sslExpiry); err != nil {
			return "", err
		}
		sslDate := ""
		if t, err := time.Parse(time.RFC3339, sslExpiry); err == nil {
			sslDate = t.UTC().Format("2006-01-02")
		} else if len(sslExpiry) >= 10 {
			sslDate = sslExpiry[:10]
		}
		if err := w.Write([]string{name, registrar, expiry, autoRenew, server, sslDate}); err != nil {
			return "", err
		}
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return "", err
	}
	return b.String(), nil
}

func (s *Service) validate(ctx context.Context, in Input) error {
	if strings.TrimSpace(in.Name) == "" {
		return apperr.New("domain_name_required", "domain name is required")
	}
	if _, err := NormalizeName(in.Name); err != nil {
		return err
	}
	switch in.AutoRenew {
	case AutoRenewOn, AutoRenewOff, AutoRenewUnknown:
	default:
		return apperr.New("domain_auto_renew_invalid", "auto-renew must be on, off or unknown")
	}
	if in.ExpiryDate != "" {
		if _, err := time.Parse("2006-01-02", in.ExpiryDate); err != nil {
			return apperr.New("domain_expiry_invalid", "expiry date must be a valid date")
		}
	}
	return nil
}

func (s *Service) ensureUnique(ctx context.Context, name, exceptID string) error {
	var id string
	err := s.db.QueryRowContext(ctx, `SELECT id FROM domains WHERE name = ? AND id <> ?`, name, exceptID).Scan(&id)
	if err == nil {
		return apperr.New("domain_duplicate", "a domain with this name already exists")
	}
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	return err
}

func (s *Service) ensureServer(ctx context.Context, serverID string) error {
	serverID = strings.TrimSpace(serverID)
	if serverID == "" {
		return nil
	}
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM servers WHERE id = ?`, serverID).Scan(&count); err != nil {
		return err
	}
	if count == 0 {
		return apperr.New("domain_server_not_found", "linked server was not found")
	}
	return nil
}

func normaliseInput(in Input) Input {
	in.Name = strings.TrimSpace(in.Name)
	if normalized, err := NormalizeName(in.Name); err == nil {
		in.Name = normalized
	}
	in.Registrar = strings.TrimSpace(in.Registrar)
	in.ExpiryDate = strings.TrimSpace(in.ExpiryDate)
	in.AutoRenew = strings.ToLower(strings.TrimSpace(in.AutoRenew))
	if in.AutoRenew == "" {
		in.AutoRenew = AutoRenewUnknown
	}
	in.ServerID = strings.TrimSpace(in.ServerID)
	in.SiteName = strings.TrimSpace(in.SiteName)
	in.Notes = strings.TrimSpace(in.Notes)
	return in
}

// NormalizeName returns the lowercase punycode form used as the unique key.
// It accepts plain domains and subdomains, including IDN labels.
func NormalizeName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	name = strings.TrimSuffix(name, ".")
	if name == "" {
		return "", apperr.New("domain_name_required", "domain name is required")
	}
	if strings.ContainsAny(name, " \t\r\n/\\:?#@") {
		return "", apperr.New("domain_name_invalid", "enter a domain name like example.com")
	}
	ascii, err := idna.Lookup.ToASCII(strings.ToLower(name))
	if err != nil {
		return "", apperr.New("domain_name_invalid", "enter a domain name like example.com")
	}
	ascii = strings.ToLower(strings.TrimSuffix(ascii, "."))
	if len(ascii) == 0 || len(ascii) > 253 {
		return "", apperr.New("domain_name_invalid", "enter a domain name like example.com")
	}
	labels := strings.Split(ascii, ".")
	if len(labels) < 2 {
		return "", apperr.New("domain_name_invalid", "enter a domain name like example.com")
	}
	for _, label := range labels {
		if len(label) == 0 || len(label) > 63 {
			return "", apperr.New("domain_name_invalid", "enter a domain name like example.com")
		}
		if label[0] == '-' || label[len(label)-1] == '-' {
			return "", apperr.New("domain_name_invalid", "enter a domain name like example.com")
		}
		for _, r := range label {
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
				continue
			}
			return "", apperr.New("domain_name_invalid", "enter a domain name like example.com")
		}
	}
	if len(labels[len(labels)-1]) < 2 {
		return "", apperr.New("domain_name_invalid", "enter a domain name like example.com")
	}
	return ascii, nil
}

func (s *Service) today() string {
	return s.now().Format("2006-01-02")
}

func daysUntil(now func() time.Time, date string) *int {
	date = strings.TrimSpace(date)
	if date == "" {
		return nil
	}
	expiry, err := time.Parse("2006-01-02", date[:min(10, len(date))])
	if err != nil {
		return nil
	}
	today, err := time.Parse("2006-01-02", now().Format("2006-01-02"))
	if err != nil {
		return nil
	}
	days := int(expiry.Sub(today).Hours() / 24)
	return &days
}

func statusForDays(days *int) string {
	if days == nil {
		return "unknown"
	}
	switch {
	case *days < 0:
		return "expired"
	case *days <= 7:
		return "critical"
	case *days <= 30:
		return "soon"
	default:
		return "safe"
	}
}

func addDays(date string, days int) string {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return date
	}
	return t.AddDate(0, 0, days).Format("2006-01-02")
}

func nullIfEmpty(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}

func isUniqueError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "unique constraint") || strings.Contains(msg, "constraint failed")
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
