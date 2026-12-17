package domains

import (
	"bufio"
	"context"
	"crypto/tls"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"decora/internal/apperr"
)

const checkTimeout = 5 * time.Second

// SSLData is what a certificate check found, including a failed verification
// that still yielded certificate metadata.
type SSLData struct {
	Ok           bool
	Issuer       string
	NotBefore    string
	NotAfter     string
	Sans         []string
	ErrorMessage string
}

// SSLChecker reads the live certificate at host:443.
type SSLChecker interface {
	Check(ctx context.Context, host string) SSLData
}

// RDAPData is registrar metadata from RDAP (or the whois fallback).
type RDAPData struct {
	Source      string
	Registrar   string
	CreatedDate string
	ExpiryDate  string
	Status      []string
	NameServers []string
}

// RDAPClient looks up registration metadata for a domain.
type RDAPClient interface {
	Lookup(ctx context.Context, name string) (RDAPData, error)
}

// DNSResolver returns cached-ready record groups for A, AAAA, CNAME, MX, TXT
// and NS.
type DNSResolver interface {
	Lookup(ctx context.Context, name string) (map[string][]string, error)
}

// SSLSummary is the latest certificate check for a domain. It is computed from
// the stored check row so the list and detail stay usable offline.
type SSLSummary struct {
	CheckedAt    string   `json:"checkedAt"`
	Ok           bool     `json:"ok"`
	Issuer       string   `json:"issuer,omitempty"`
	NotBefore    string   `json:"notBefore,omitempty"`
	NotAfter     string   `json:"notAfter,omitempty"`
	Sans         []string `json:"sans"`
	ErrorMessage string   `json:"errorMessage,omitempty"`
	DaysLeft     *int     `json:"daysLeft,omitempty"`
	Status       string   `json:"status"`
}

type RDAPResult struct {
	CheckedAt    string   `json:"checkedAt"`
	Ok           bool     `json:"ok"`
	Source       string   `json:"source,omitempty"`
	Registrar    string   `json:"registrar,omitempty"`
	CreatedDate  string   `json:"createdDate,omitempty"`
	ExpiryDate   string   `json:"expiryDate,omitempty"`
	Status       []string `json:"status"`
	NameServers  []string `json:"nameServers"`
	ErrorMessage string   `json:"errorMessage,omitempty"`
	Cached       bool     `json:"cached,omitempty"`
}

type DNSResult struct {
	CheckedAt    string              `json:"checkedAt"`
	Ok           bool                `json:"ok"`
	Records      map[string][]string `json:"records"`
	ErrorMessage string              `json:"errorMessage,omitempty"`
	Cached       bool                `json:"cached,omitempty"`
}

type DomainDetail struct {
	Domain Domain      `json:"domain"`
	SSL    *SSLSummary `json:"ssl,omitempty"`
	RDAP   *RDAPResult `json:"rdap,omitempty"`
	DNS    *DNSResult  `json:"dns,omitempty"`
	Alerts []Alert     `json:"alerts"`
}

type rdapPayload struct {
	Registrar   string   `json:"registrar"`
	CreatedDate string   `json:"createdDate"`
	ExpiryDate  string   `json:"expiryDate"`
	Status      []string `json:"status"`
	NameServers []string `json:"nameServers"`
}

type dnsPayload struct {
	Records map[string][]string `json:"records"`
}

func (s *Service) CheckDomainSSL(ctx context.Context, id string) (SSLSummary, error) {
	domain, err := s.Get(ctx, id)
	if err != nil {
		return SSLSummary{}, err
	}
	data := s.sslChecker.Check(ctx, domain.Name)
	checkedAt := s.now().UTC().Format(time.RFC3339)
	sans := data.Sans
	if sans == nil {
		sans = []string{}
	}
	sansJSON, _ := json.Marshal(sans)
	ok := 0
	if data.Ok {
		ok = 1
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO domain_ssl_checks
		(id, domain_id, checked_at, ok, issuer, not_before, not_after, sans, error_message)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		uuid.NewString(), id, checkedAt, ok, data.Issuer, data.NotBefore, data.NotAfter,
		string(sansJSON), data.ErrorMessage); err != nil {
		return SSLSummary{}, err
	}
	if err := s.pruneSSLChecks(ctx, id); err != nil {
		return SSLSummary{}, err
	}
	summary, err := s.latestSSLSummary(ctx, id)
	if err != nil {
		return SSLSummary{}, err
	}
	if summary == nil {
		return SSLSummary{}, apperr.New("domain_ssl_missing", "SSL check was not saved")
	}
	return *summary, nil
}

func (s *Service) LookupDomainRDAP(ctx context.Context, id string) (RDAPResult, error) {
	domain, err := s.Get(ctx, id)
	if err != nil {
		return RDAPResult{}, err
	}
	data, lookupErr := s.rdapClient.Lookup(ctx, domain.Name)
	checkedAt := s.now().UTC().Format(time.RFC3339)
	if lookupErr != nil {
		if err := s.saveLookup(ctx, id, "rdap", checkedAt, false, "", lookupErr.Error()); err != nil {
			return RDAPResult{}, err
		}
	} else {
		source := strings.TrimSpace(data.Source)
		if source != "whois" {
			source = "rdap"
		}
		payload, _ := json.Marshal(rdapPayload{
			Registrar:   data.Registrar,
			CreatedDate: data.CreatedDate,
			ExpiryDate:  data.ExpiryDate,
			Status:      data.Status,
			NameServers: data.NameServers,
		})
		if err := s.saveLookup(ctx, id, source, checkedAt, true, string(payload), ""); err != nil {
			return RDAPResult{}, err
		}
	}
	result, err := s.latestLookupRDAP(ctx, id)
	if err != nil {
		return RDAPResult{}, err
	}
	if result == nil {
		return RDAPResult{CheckedAt: checkedAt, Ok: false, Status: []string{}, NameServers: []string{}}, nil
	}
	return *result, nil
}

func (s *Service) LookupDomainDNS(ctx context.Context, id string) (DNSResult, error) {
	domain, err := s.Get(ctx, id)
	if err != nil {
		return DNSResult{}, err
	}
	records, lookupErr := s.dnsLookup.Lookup(ctx, domain.Name)
	checkedAt := s.now().UTC().Format(time.RFC3339)
	if lookupErr != nil {
		if err := s.saveLookup(ctx, id, "dns", checkedAt, false, "", lookupErr.Error()); err != nil {
			return DNSResult{}, err
		}
	} else {
		payload, _ := json.Marshal(dnsPayload{Records: normaliseRecords(records)})
		if err := s.saveLookup(ctx, id, "dns", checkedAt, true, string(payload), ""); err != nil {
			return DNSResult{}, err
		}
	}
	result, err := s.latestLookupDNS(ctx, id)
	if err != nil {
		return DNSResult{}, err
	}
	if result == nil {
		return DNSResult{CheckedAt: checkedAt, Ok: false, Records: emptyRecords()}, nil
	}
	return *result, nil
}

// CheckDomainAll refreshes SSL, RDAP and DNS for one domain. A failing check is
// recorded on its own card and never prevents the other checks from running.
func (s *Service) CheckDomainAll(ctx context.Context, id string) (DomainDetail, error) {
	if _, err := s.Get(ctx, id); err != nil {
		return DomainDetail{}, err
	}
	if _, err := s.CheckDomainSSL(ctx, id); err != nil {
		return DomainDetail{}, err
	}
	if _, err := s.LookupDomainRDAP(ctx, id); err != nil {
		return DomainDetail{}, err
	}
	if _, err := s.LookupDomainDNS(ctx, id); err != nil {
		return DomainDetail{}, err
	}
	return s.GetDomainDetail(ctx, id)
}

func (s *Service) GetDomainDetail(ctx context.Context, id string) (DomainDetail, error) {
	domain, err := s.Get(ctx, id)
	if err != nil {
		return DomainDetail{}, err
	}
	detail := DomainDetail{Domain: domain, SSL: domain.SSL, Alerts: []Alert{}}
	if detail.RDAP, err = s.latestLookupRDAP(ctx, id); err != nil {
		return DomainDetail{}, err
	}
	if detail.DNS, err = s.latestLookupDNS(ctx, id); err != nil {
		return DomainDetail{}, err
	}
	if detail.Alerts, err = s.ListDomainAlerts(ctx, id); err != nil {
		return DomainDetail{}, err
	}
	return detail, nil
}

func (s *Service) saveLookup(ctx context.Context, domainID, kind, checkedAt string, ok bool, payload, errMsg string) error {
	okInt := 0
	if ok {
		okInt = 1
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO domain_lookups
		(id, domain_id, kind, checked_at, ok, payload, error_message)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		uuid.NewString(), domainID, kind, checkedAt, okInt, payload, errMsg); err != nil {
		return err
	}
	return s.pruneLookups(ctx, domainID, kind)
}

func (s *Service) latestLookupRDAP(ctx context.Context, domainID string) (*RDAPResult, error) {
	var (
		kind, checkedAt, payload, errMsg string
		ok                               int
	)
	err := s.db.QueryRowContext(ctx, `SELECT kind, checked_at, ok, payload, error_message
		FROM domain_lookups WHERE domain_id = ? AND kind IN ('rdap','whois')
		ORDER BY checked_at DESC, id DESC LIMIT 1`, domainID).Scan(&kind, &checkedAt, &ok, &payload, &errMsg)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	result := &RDAPResult{
		CheckedAt:    checkedAt,
		Ok:           ok == 1,
		Source:       kind,
		Status:       []string{},
		NameServers:  []string{},
		ErrorMessage: errMsg,
	}
	if payload != "" {
		var data rdapPayload
		if err := json.Unmarshal([]byte(payload), &data); err == nil {
			result.Registrar = data.Registrar
			result.CreatedDate = data.CreatedDate
			result.ExpiryDate = data.ExpiryDate
			if data.Status != nil {
				result.Status = data.Status
			}
			if data.NameServers != nil {
				result.NameServers = data.NameServers
			}
		}
	}
	if ok == 0 {
		// Keep showing the last good lookup offline while surfacing the error.
		var prevKind, prevPayload string
		err := s.db.QueryRowContext(ctx, `SELECT kind, payload
			FROM domain_lookups WHERE domain_id = ? AND kind IN ('rdap','whois') AND ok = 1
			ORDER BY checked_at DESC, id DESC LIMIT 1`, domainID).Scan(&prevKind, &prevPayload)
		if err == nil && prevPayload != "" {
			var data rdapPayload
			if json.Unmarshal([]byte(prevPayload), &data) == nil {
				result.Source = prevKind
				result.Registrar = data.Registrar
				result.CreatedDate = data.CreatedDate
				result.ExpiryDate = data.ExpiryDate
				if data.Status != nil {
					result.Status = data.Status
				}
				if data.NameServers != nil {
					result.NameServers = data.NameServers
				}
				result.Cached = true
			}
		}
	}
	return result, nil
}

func (s *Service) latestLookupDNS(ctx context.Context, domainID string) (*DNSResult, error) {
	var (
		checkedAt, payload, errMsg string
		ok                         int
	)
	err := s.db.QueryRowContext(ctx, `SELECT checked_at, ok, payload, error_message
		FROM domain_lookups WHERE domain_id = ? AND kind = 'dns'
		ORDER BY checked_at DESC, id DESC LIMIT 1`, domainID).Scan(&checkedAt, &ok, &payload, &errMsg)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	result := &DNSResult{
		CheckedAt:    checkedAt,
		Ok:           ok == 1,
		Records:      emptyRecords(),
		ErrorMessage: errMsg,
	}
	if payload != "" {
		var data dnsPayload
		if err := json.Unmarshal([]byte(payload), &data); err == nil {
			result.Records = normaliseRecords(data.Records)
		}
	}
	if ok == 0 {
		var prevPayload string
		err := s.db.QueryRowContext(ctx, `SELECT payload
			FROM domain_lookups WHERE domain_id = ? AND kind = 'dns' AND ok = 1
			ORDER BY checked_at DESC, id DESC LIMIT 1`, domainID).Scan(&prevPayload)
		if err == nil && prevPayload != "" {
			var data dnsPayload
			if json.Unmarshal([]byte(prevPayload), &data) == nil {
				result.Records = normaliseRecords(data.Records)
				result.Cached = true
			}
		}
	}
	return result, nil
}

func (s *Service) latestSSLSummary(ctx context.Context, domainID string) (*SSLSummary, error) {
	row := s.db.QueryRowContext(ctx, `SELECT checked_at, ok, issuer, not_before, not_after, sans, error_message
		FROM domain_ssl_checks WHERE domain_id = ?
		ORDER BY checked_at DESC, id DESC LIMIT 1`, domainID)
	summary, err := s.sslSummaryFromRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return summary, err
}

func (s *Service) pruneSSLChecks(ctx context.Context, domainID string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM domain_ssl_checks
		WHERE domain_id = ? AND id NOT IN (
			SELECT id FROM domain_ssl_checks WHERE domain_id = ?
			ORDER BY checked_at DESC, id DESC LIMIT 20
		)`, domainID, domainID)
	return err
}

func (s *Service) pruneLookups(ctx context.Context, domainID, kind string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM domain_lookups
		WHERE domain_id = ? AND kind = ? AND id NOT IN (
			SELECT id FROM domain_lookups WHERE domain_id = ? AND kind = ?
			ORDER BY checked_at DESC, id DESC LIMIT 20
		)`, domainID, kind, domainID, kind)
	return err
}

func (s *Service) sslSummaryFromRow(row interface{ Scan(...any) error }) (*SSLSummary, error) {
	var out SSLSummary
	var ok int
	var sansRaw string
	err := row.Scan(&out.CheckedAt, &ok, &out.Issuer, &out.NotBefore, &out.NotAfter,
		&sansRaw, &out.ErrorMessage)
	if err != nil {
		return nil, err
	}
	out.Ok = ok == 1
	out.Sans = []string{}
	if sansRaw != "" {
		_ = json.Unmarshal([]byte(sansRaw), &out.Sans)
	}
	out.DaysLeft = daysUntil(s.now, certDate(out.NotAfter))
	out.Status = sslStatus(out.Ok, out.DaysLeft, out.ErrorMessage)
	return &out, nil
}

func sslStatus(ok bool, days *int, errMsg string) string {
	if !ok || strings.TrimSpace(errMsg) != "" {
		return "problem"
	}
	return statusForDays(days)
}

// attachLatestSSL fills Domain.SSL from the newest check for each domain.
func (s *Service) attachLatestSSL(ctx context.Context, list []Domain) error {
	if len(list) == 0 {
		return nil
	}
	placeholders := make([]string, 0, len(list))
	args := make([]any, 0, len(list))
	for _, d := range list {
		placeholders = append(placeholders, "?")
		args = append(args, d.ID)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT c.domain_id, c.checked_at, c.ok, c.issuer, c.not_before,
		c.not_after, c.sans, c.error_message
		FROM domain_ssl_checks c
		WHERE c.domain_id IN (`+strings.Join(placeholders, ",")+`)
		AND c.id = (
			SELECT c2.id FROM domain_ssl_checks c2
			WHERE c2.domain_id = c.domain_id
			ORDER BY c2.checked_at DESC, c2.id DESC LIMIT 1
		)`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()

	byDomain := map[string]*SSLSummary{}
	for rows.Next() {
		var domainID string
		var ok int
		var issuer, notBefore, notAfter, sansRaw, errMsg, checkedAt string
		if err := rows.Scan(&domainID, &checkedAt, &ok, &issuer, &notBefore, &notAfter, &sansRaw, &errMsg); err != nil {
			return err
		}
		summary := &SSLSummary{
			CheckedAt:    checkedAt,
			Ok:           ok == 1,
			Issuer:       issuer,
			NotBefore:    notBefore,
			NotAfter:     notAfter,
			Sans:         []string{},
			ErrorMessage: errMsg,
		}
		if sansRaw != "" {
			_ = json.Unmarshal([]byte(sansRaw), &summary.Sans)
		}
		summary.DaysLeft = daysUntil(s.now, certDate(summary.NotAfter))
		summary.Status = sslStatus(summary.Ok, summary.DaysLeft, summary.ErrorMessage)
		byDomain[domainID] = summary
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range list {
		if summary, ok := byDomain[list[i].ID]; ok {
			list[i].SSL = summary
		}
	}
	return nil
}

func certDate(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if t, err := parseCertTime(value); err == nil {
		return t.UTC().Format("2006-01-02")
	}
	if len(value) >= 10 {
		return value[:10]
	}
	return ""
}

func parseCertTime(value string) (time.Time, error) {
	formats := []string{
		time.RFC3339,
		"2006-01-02 15:04:05 -0700 MST",
		"2006-01-02",
	}
	var lastErr error
	for _, format := range formats {
		t, err := time.Parse(format, value)
		if err == nil {
			return t, nil
		}
		lastErr = err
	}
	return time.Time{}, lastErr
}

func emptyRecords() map[string][]string {
	return map[string][]string{
		"A": {}, "AAAA": {}, "CNAME": {}, "MX": {}, "TXT": {}, "NS": {},
	}
}

func normaliseRecords(records map[string][]string) map[string][]string {
	out := emptyRecords()
	for key, values := range records {
		key = strings.ToUpper(strings.TrimSpace(key))
		if _, ok := out[key]; !ok {
			continue
		}
		if values == nil {
			continue
		}
		out[key] = append([]string{}, values...)
	}
	return out
}

// ---- Default network clients ----

type defaultSSLChecker struct{}

func (defaultSSLChecker) Check(ctx context.Context, host string) SSLData {
	addr := net.JoinHostPort(host, "443")
	verified, rawErr := tlsProbe(ctx, addr, host, false)
	if rawErr == nil {
		return verified
	}
	// Verification failed (expired, self-signed, wrong host). Read the
	// certificate anyway so the owner can see the dates, but mark it a problem.
	insecure, insecureErr := tlsProbe(ctx, addr, host, true)
	if insecureErr == nil {
		insecure.Ok = false
		insecure.ErrorMessage = "Certificate verification failed: " + rawErr.Error()
		return insecure
	}
	return SSLData{Ok: false, ErrorMessage: plainConnectionError(host, rawErr)}
}

func tlsProbe(ctx context.Context, addr, host string, skipVerify bool) (SSLData, error) {
	if err := ctx.Err(); err != nil {
		return SSLData{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	dialer := &net.Dialer{Timeout: checkTimeout}
	rawConn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return SSLData{}, err
	}
	defer rawConn.Close()
	config := &tls.Config{
		ServerName:         host,
		MinVersion:         tls.VersionTLS12,
		InsecureSkipVerify: skipVerify,
	}
	conn := tls.Client(rawConn, config)
	deadline, ok := ctx.Deadline()
	if ok {
		_ = conn.SetDeadline(deadline)
	}
	if err := conn.HandshakeContext(ctx); err != nil {
		return SSLData{}, err
	}
	state := conn.ConnectionState()
	if len(state.PeerCertificates) == 0 {
		return SSLData{}, errors.New("server sent no certificate")
	}
	cert := state.PeerCertificates[0]
	sans := append([]string{}, cert.DNSNames...)
	sort.Strings(sans)
	return SSLData{
		Ok:        true,
		Issuer:    cert.Issuer.String(),
		NotBefore: cert.NotBefore.UTC().Format(time.RFC3339),
		NotAfter:  cert.NotAfter.UTC().Format(time.RFC3339),
		Sans:      sans,
	}, nil
}

func plainConnectionError(host string, err error) string {
	msg := err.Error()
	switch {
	case errors.Is(err, context.DeadlineExceeded),
		strings.Contains(strings.ToLower(msg), "timeout"):
		return "Connection to " + host + ":443 timed out: " + msg
	case strings.Contains(strings.ToLower(msg), "no such host"):
		return "Could not find " + host + ": " + msg
	default:
		return "Could not connect to " + host + ":443: " + msg
	}
}

type defaultRDAPClient struct{}

func (defaultRDAPClient) Lookup(ctx context.Context, name string) (RDAPData, error) {
	data, err := rdapLookup(ctx, name)
	if err == nil {
		data.Source = "rdap"
		return data, nil
	}
	whoisData, whoisErr := whoisLookup(ctx, name)
	if whoisErr == nil {
		whoisData.Source = "whois"
		return whoisData, nil
	}
	return RDAPData{}, fmt.Errorf("RDAP lookup failed (%v); whois fallback failed (%v)", err, whoisErr)
}

func rdapLookup(ctx context.Context, name string) (RDAPData, error) {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://rdap.org/domain/"+name, nil)
	if err != nil {
		return RDAPData{}, err
	}
	req.Header.Set("Accept", "application/rdap+json")
	client := &http.Client{Timeout: checkTimeout}
	resp, err := client.Do(req)
	if err != nil {
		return RDAPData{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return RDAPData{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return RDAPData{}, fmt.Errorf("RDAP server returned HTTP %d", resp.StatusCode)
	}
	var parsed struct {
		Events []struct {
			Action string `json:"action"`
			Date   string `json:"date"`
		} `json:"events"`
		Entities []struct {
			Roles      []string `json:"roles"`
			Handle     string   `json:"handle"`
			VCardArray []any    `json:"vcardArray"`
		} `json:"entities"`
		Status      []string `json:"status"`
		Nameservers []struct {
			LDHName string `json:"ldhName"`
		} `json:"nameservers"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return RDAPData{}, fmt.Errorf("RDAP response was not readable: %w", err)
	}
	out := RDAPData{Status: []string{}, NameServers: []string{}}
	if parsed.Status != nil {
		out.Status = parsed.Status
	}
	for _, event := range parsed.Events {
		switch strings.ToLower(event.Action) {
		case "registration":
			out.CreatedDate = event.Date
		case "expiration":
			out.ExpiryDate = event.Date
		}
	}
	for _, entity := range parsed.Entities {
		isRegistrar := false
		for _, role := range entity.Roles {
			if strings.EqualFold(role, "registrar") {
				isRegistrar = true
				break
			}
		}
		if !isRegistrar {
			continue
		}
		if fn := vcardFN(entity.VCardArray); fn != "" {
			out.Registrar = fn
		} else {
			out.Registrar = entity.Handle
		}
		break
	}
	for _, ns := range parsed.Nameservers {
		if ns.LDHName != "" {
			out.NameServers = append(out.NameServers, strings.ToLower(ns.LDHName))
		}
	}
	sort.Strings(out.NameServers)
	return out, nil
}

func vcardFN(array []any) string {
	if len(array) < 2 {
		return ""
	}
	props, ok := array[1].([]any)
	if !ok {
		return ""
	}
	for _, item := range props {
		prop, ok := item.([]any)
		if !ok || len(prop) < 4 {
			continue
		}
		name, _ := prop[0].(string)
		if strings.EqualFold(name, "fn") {
			if value, ok := prop[3].(string); ok {
				return strings.TrimSpace(value)
			}
		}
	}
	return ""
}

func whoisLookup(ctx context.Context, name string) (RDAPData, error) {
	parts := strings.Split(name, ".")
	if len(parts) < 2 {
		return RDAPData{}, errors.New("not enough labels for whois")
	}
	tld := parts[len(parts)-1]
	iana, err := whoisQuery(ctx, "whois.iana.org", tld)
	if err != nil {
		return RDAPData{}, err
	}
	refer := ""
	for _, line := range strings.Split(iana, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(strings.ToLower(trimmed), "refer:") {
			refer = strings.TrimSpace(trimmed[strings.Index(trimmed, ":")+1:])
			break
		}
	}
	if refer == "" {
		return RDAPData{}, errors.New("whois server was not found")
	}
	raw, err := whoisQuery(ctx, refer, name)
	if err != nil {
		return RDAPData{}, err
	}
	out := RDAPData{Status: []string{}, NameServers: []string{}}
	scanner := bufio.NewScanner(strings.NewReader(raw))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "%") || strings.HasPrefix(line, "#") {
			continue
		}
		colon := strings.Index(line, ":")
		if colon <= 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(line[:colon]))
		value := strings.TrimSpace(line[colon+1:])
		switch key {
		case "registrar", "sponsoring registrar":
			if out.Registrar == "" {
				out.Registrar = value
			}
		case "creation date", "created", "registered on", "registration date":
			if out.CreatedDate == "" {
				out.CreatedDate = normaliseWhoisDate(value)
			}
		case "registry expiry date", "expiry date", "expiration date",
			"registrar registration expiration date", "paid-till":
			if out.ExpiryDate == "" {
				out.ExpiryDate = normaliseWhoisDate(value)
			}
		case "domain status", "status":
			out.Status = append(out.Status, value)
		case "name server", "nserver":
			fields := strings.Fields(value)
			if len(fields) > 0 {
				out.NameServers = append(out.NameServers, strings.ToLower(strings.TrimSuffix(fields[0], ".")))
			}
		}
	}
	if out.Registrar == "" && out.ExpiryDate == "" && len(out.NameServers) == 0 {
		return RDAPData{}, errors.New("whois response had no usable fields")
	}
	return out, nil
}

func whoisQuery(ctx context.Context, server, query string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	dialer := &net.Dialer{Timeout: checkTimeout}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(server, "43"))
	if err != nil {
		return "", err
	}
	defer conn.Close()
	deadline, ok := ctx.Deadline()
	if ok {
		_ = conn.SetDeadline(deadline)
	}
	if _, err := io.WriteString(conn, query+"\r\n"); err != nil {
		return "", err
	}
	body, err := io.ReadAll(io.LimitReader(conn, 1<<20))
	if err != nil {
		return "", err
	}
	return string(body), nil
}

func normaliseWhoisDate(value string) string {
	value = strings.TrimSpace(value)
	formats := []string{
		time.RFC3339,
		"2006-01-02T15:04:05Z",
		"2006-01-02 15:04:05",
		"2006-01-02",
		"02-Jan-2006",
		"02-jan-2006",
		"2006/01/02",
		"20060102",
	}
	for _, format := range formats {
		if t, err := time.Parse(format, value); err == nil {
			return t.UTC().Format(time.RFC3339)
		}
	}
	return value
}

type defaultDNSResolver struct{}

func (defaultDNSResolver) Lookup(ctx context.Context, name string) (map[string][]string, error) {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	records := emptyRecords()
	ips, err := net.DefaultResolver.LookupIP(ctx, "ip", name)
	if err != nil {
		return nil, fmt.Errorf("DNS lookup failed for %s: %w", name, err)
	}
	for _, ip := range ips {
		if v4 := ip.To4(); v4 != nil {
			records["A"] = append(records["A"], v4.String())
		} else {
			records["AAAA"] = append(records["AAAA"], ip.String())
		}
	}
	sort.Strings(records["A"])
	sort.Strings(records["AAAA"])

	if cname, err := net.DefaultResolver.LookupCNAME(ctx, name); err == nil {
		cname = strings.TrimSuffix(strings.ToLower(cname), ".")
		if !strings.EqualFold(cname, name) {
			records["CNAME"] = []string{cname}
		}
	}
	if mx, err := net.DefaultResolver.LookupMX(ctx, name); err == nil {
		for _, item := range mx {
			records["MX"] = append(records["MX"], fmt.Sprintf("%d %s", item.Pref, strings.TrimSuffix(strings.ToLower(item.Host), ".")))
		}
		sort.Strings(records["MX"])
	}
	if txt, err := net.DefaultResolver.LookupTXT(ctx, name); err == nil {
		records["TXT"] = append(records["TXT"], txt...)
		sort.Strings(records["TXT"])
	}
	if ns, err := net.DefaultResolver.LookupNS(ctx, name); err == nil {
		for _, item := range ns {
			records["NS"] = append(records["NS"], strings.TrimSuffix(strings.ToLower(item.Host), "."))
		}
		sort.Strings(records["NS"])
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return records, nil
}
