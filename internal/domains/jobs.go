package domains

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"decora/internal/apperr"
)

const checkAllConcurrency = 4

type ImportRowResult struct {
	Row     int    `json:"row"`
	Value   string `json:"value"`
	Status  string `json:"status"` // added, skipped, invalid
	Message string `json:"message,omitempty"`
}

type ImportPreview struct {
	Total       int               `json:"total"`
	New         int               `json:"new"`
	Duplicates  int               `json:"duplicates"`
	Invalid     int               `json:"invalid"`
	InvalidRows []ImportRowResult `json:"invalidRows"`
}

type JobStatus struct {
	ID          string            `json:"id"`
	Kind        string            `json:"kind"`   // import or check-all
	Status      string            `json:"status"` // running, done, cancelled, failed
	Done        int               `json:"done"`
	Total       int               `json:"total"`
	Failed      int               `json:"failed"`
	Added       int               `json:"added,omitempty"`
	Skipped     int               `json:"skipped,omitempty"`
	Invalid     int               `json:"invalid,omitempty"`
	InvalidRows []ImportRowResult `json:"invalidRows,omitempty"`
	Message     string            `json:"message,omitempty"`
	StartedAt   string            `json:"startedAt"`
	FinishedAt  string            `json:"finishedAt,omitempty"`
}

type Job struct {
	status JobStatus
	ctx    context.Context
	cancel context.CancelFunc
}

type importRow struct {
	row int
	raw string
	in  Input
	err error
}

func (s *Service) PreviewDomainImport(ctx context.Context, text string) (ImportPreview, error) {
	rows := parseImportText(text)
	preview := ImportPreview{Total: len(rows), InvalidRows: []ImportRowResult{}}
	existing, err := s.existingNames(ctx)
	if err != nil {
		return preview, err
	}
	seen := map[string]bool{}
	for _, row := range rows {
		if row.err != nil {
			preview.Invalid++
			preview.InvalidRows = append(preview.InvalidRows, ImportRowResult{
				Row: row.row, Value: row.raw, Status: "invalid", Message: row.err.Error(),
			})
			continue
		}
		if existing[row.in.Name] || seen[row.in.Name] {
			preview.Duplicates++
			continue
		}
		seen[row.in.Name] = true
		preview.New++
	}
	return preview, nil
}

func (s *Service) ImportDomains(ctx context.Context, text string) (JobStatus, error) {
	rows := parseImportText(text)
	job, cancel := s.startJob("import", len(rows))
	go func() {
		defer cancel()
		s.emitJob(job)
		step := len(rows) / 100
		if step < 1 {
			step = 1
		}
		for index, row := range rows {
			if job.ctx.Err() != nil {
				s.finishJob(job, "cancelled", "Import cancelled")
				s.emitJob(job)
				return
			}
			if row.err != nil {
				s.jobMu.Lock()
				job.status.Invalid++
				job.status.InvalidRows = append(job.status.InvalidRows, ImportRowResult{
					Row: row.row, Value: row.raw, Status: "invalid", Message: row.err.Error(),
				})
				s.jobMu.Unlock()
			} else {
				_, err := s.Create(job.ctx, row.in)
				switch {
				case err == nil:
					s.jobMu.Lock()
					job.status.Added++
					s.jobMu.Unlock()
				case job.ctx.Err() != nil:
					s.finishJob(job, "cancelled", "Import cancelled")
					s.emitJob(job)
					return
				case isDuplicateError(err):
					s.jobMu.Lock()
					job.status.Skipped++
					s.jobMu.Unlock()
				default:
					s.jobMu.Lock()
					job.status.Invalid++
					job.status.InvalidRows = append(job.status.InvalidRows, ImportRowResult{
						Row: row.row, Value: row.raw, Status: "invalid", Message: err.Error(),
					})
					s.jobMu.Unlock()
				}
			}
			s.jobMu.Lock()
			job.status.Done = index + 1
			s.jobMu.Unlock()
			if (index+1)%step == 0 || index+1 == len(rows) {
				s.emitJob(job)
			}
		}
		s.jobMu.Lock()
		job.status.Done = len(rows)
		s.jobMu.Unlock()
		s.finishJob(job, "done", "Import complete")
		s.emitJob(job)
	}()
	return s.jobSnapshot(job), nil
}

func (s *Service) CheckAllDomains(ctx context.Context) (JobStatus, error) {
	ids, err := s.allDomainIDs(ctx)
	if err != nil {
		return JobStatus{}, err
	}
	job, cancel := s.startJob("check-all", len(ids))
	go func() {
		defer cancel()
		s.emitJob(job)
		if len(ids) == 0 {
			s.finishJob(job, "done", "No domains to check")
			s.emitJob(job)
			return
		}
		ch := make(chan string)
		var wg sync.WaitGroup
		workers := checkAllConcurrency
		if len(ids) < workers {
			workers = len(ids)
		}
		for i := 0; i < workers; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for id := range ch {
					if job.ctx.Err() != nil {
						return
					}
					detail, err := s.CheckDomainAll(job.ctx, id)
					if job.ctx.Err() != nil {
						return
					}
					failed := err != nil
					if !failed {
						failed = checksHaveProblem(&detail)
					}
					s.jobMu.Lock()
					job.status.Done++
					if failed {
						job.status.Failed++
					}
					s.jobMu.Unlock()
					s.emitJob(job)
				}
			}()
		}
		for _, id := range ids {
			select {
			case <-job.ctx.Done():
				close(ch)
				wg.Wait()
				s.finishJob(job, "cancelled", "Check cancelled")
				s.emitJob(job)
				return
			case ch <- id:
			}
		}
		close(ch)
		wg.Wait()
		if job.ctx.Err() != nil {
			s.finishJob(job, "cancelled", "Check cancelled")
		} else {
			s.finishJob(job, "done", "Check complete")
		}
		s.emitJob(job)
	}()
	return s.jobSnapshot(job), nil
}

func checksHaveProblem(detail *DomainDetail) bool {
	if detail == nil {
		return true
	}
	if detail.SSL == nil || !detail.SSL.Ok || detail.SSL.ErrorMessage != "" {
		return true
	}
	if detail.RDAP != nil && (!detail.RDAP.Ok || detail.RDAP.ErrorMessage != "") {
		return true
	}
	if detail.DNS != nil && (!detail.DNS.Ok || detail.DNS.ErrorMessage != "") {
		return true
	}
	return false
}

func (s *Service) CancelDomainJob(jobID string) error {
	s.jobMu.Lock()
	job, ok := s.jobs[jobID]
	s.jobMu.Unlock()
	if !ok {
		return apperr.New("domain_job_not_found", "job not found")
	}
	job.cancel()
	return nil
}

func (s *Service) DomainJob(jobID string) (JobStatus, error) {
	s.jobMu.Lock()
	defer s.jobMu.Unlock()
	job, ok := s.jobs[jobID]
	if !ok {
		return JobStatus{}, apperr.New("domain_job_not_found", "job not found")
	}
	status := job.status
	status.InvalidRows = append([]ImportRowResult{}, status.InvalidRows...)
	return status, nil
}

func (s *Service) startJob(kind string, total int) (*Job, context.CancelFunc) {
	ctx, cancel := context.WithCancel(context.Background())
	job := &Job{
		status: JobStatus{
			ID:        uuid.NewString(),
			Kind:      kind,
			Status:    "running",
			Total:     total,
			StartedAt: s.now().UTC().Format(time.RFC3339),
		},
		ctx:    ctx,
		cancel: cancel,
	}
	s.jobMu.Lock()
	s.jobs[job.status.ID] = job
	s.jobMu.Unlock()
	return job, cancel
}

func (s *Service) jobSnapshot(job *Job) JobStatus {
	s.jobMu.Lock()
	defer s.jobMu.Unlock()
	status := job.status
	status.InvalidRows = append([]ImportRowResult{}, status.InvalidRows...)
	return status
}

func (s *Service) emitJob(job *Job) {
	if s.eventSink == nil {
		return
	}
	s.eventSink("domains:job", s.jobSnapshot(job))
}

func (s *Service) finishJob(job *Job, status, message string) {
	s.jobMu.Lock()
	job.status.Status = status
	job.status.Message = message
	job.status.FinishedAt = s.now().UTC().Format(time.RFC3339)
	s.jobMu.Unlock()
}

func (s *Service) allDomainIDs(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM domains ORDER BY name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *Service) existingNames(ctx context.Context) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT name FROM domains`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out[name] = true
	}
	return out, rows.Err()
}

func isDuplicateError(err error) bool {
	var target *apperr.Error
	if errors.As(err, &target) && target.Code == "domain_duplicate" {
		return true
	}
	return isUniqueError(err)
}

// parseImportText accepts pasted lines (one domain per line) or CSV rows
// (domain, registrar, expiry, auto-renew) and reports bad rows in place.
func parseImportText(text string) []importRow {
	text = strings.TrimPrefix(text, "\uFEFF")
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	out := []importRow{}
	rowNumber := 0
	headerSeen := false
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := splitImportLine(line)
		if len(fields) > 0 && !headerSeen && isHeaderRow(fields) {
			headerSeen = true
			continue
		}
		rowNumber++
		row := importRow{row: rowNumber, raw: line}
		parseImportFields(&row, fields)
		out = append(out, row)
	}
	return out
}

func splitImportLine(line string) []string {
	if !strings.Contains(line, ",") && !strings.Contains(line, "\t") {
		return []string{strings.TrimSpace(line)}
	}
	delimiter := ','
	if !strings.Contains(line, ",") && strings.Contains(line, "\t") {
		delimiter = '\t'
	}
	reader := csv.NewReader(strings.NewReader(line))
	reader.Comma = delimiter
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true
	fields, err := reader.Read()
	if err != nil {
		return []string{strings.TrimSpace(line)}
	}
	for i := range fields {
		fields[i] = strings.TrimSpace(fields[i])
	}
	return fields
}

func isHeaderRow(fields []string) bool {
	if len(fields) == 0 {
		return false
	}
	first := strings.ToLower(strings.TrimSpace(fields[0]))
	return first == "domain" || first == "domain name" || first == "name"
}

func parseImportFields(row *importRow, fields []string) {
	input := Input{}
	if len(fields) > 0 {
		input.Name = fields[0]
	}
	if len(fields) > 1 {
		input.Registrar = fields[1]
	}
	if len(fields) > 2 {
		rawDate := strings.TrimSpace(fields[2])
		if rawDate != "" {
			input.ExpiryDate = normaliseImportDate(rawDate)
			if input.ExpiryDate == "" {
				row.err = fmt.Errorf("expiry date must look like 2027-01-16")
				return
			}
		}
	}
	if len(fields) > 3 && strings.TrimSpace(fields[3]) != "" {
		switch strings.ToLower(strings.TrimSpace(fields[3])) {
		case "on", "yes", "true", "1":
			input.AutoRenew = AutoRenewOn
		case "off", "no", "false", "0":
			input.AutoRenew = AutoRenewOff
		case "unknown", "don't know", "dont know", "?", "n/a":
			input.AutoRenew = AutoRenewUnknown
		default:
			row.err = fmt.Errorf("auto-renew must be on, off or unknown")
			return
		}
	}
	if input.AutoRenew == "" {
		input.AutoRenew = AutoRenewUnknown
	}
	normalised, err := NormalizeName(input.Name)
	if err != nil {
		row.err = err
		return
	}
	input.Name = normalised
	input.Registrar = strings.TrimSpace(input.Registrar)
	row.in = input
}

func normaliseImportDate(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if len(value) >= 10 && value[4] == '-' && value[7] == '-' {
		if _, err := time.Parse("2006-01-02", value[:10]); err == nil {
			return value[:10]
		}
	}
	for _, layout := range []string{"2006/01/02", "02-01-2006", "02/01/2006"} {
		if t, err := time.Parse(layout, value); err == nil {
			return t.Format("2006-01-02")
		}
	}
	if utf8.RuneCountInString(value) == 8 {
		if t, err := time.Parse("20060102", value); err == nil {
			return t.Format("2006-01-02")
		}
	}
	return ""
}
