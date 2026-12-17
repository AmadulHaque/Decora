package domains

import (
	"context"
	"encoding/json"
	"strings"
	"time"
)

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

// certDate converts a stored certificate timestamp to YYYY-MM-DD for day maths.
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
