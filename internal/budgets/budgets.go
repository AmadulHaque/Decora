package budgets

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/google/uuid"

	"daystack/internal/apperr"
	"daystack/internal/ledger"
)

type Budget struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	CategoryID   string  `json:"categoryId,omitempty"`
	CategoryName string  `json:"categoryName,omitempty"`
	Period       string  `json:"period"`
	Limit        int64   `json:"limit"`
	Spent        int64   `json:"spent"`
	Percent      float64 `json:"percent"`
	StartDate    string  `json:"startDate"`
	EndDate      string  `json:"endDate,omitempty"`
	PeriodStart  string  `json:"periodStart"`
	PeriodEnd    string  `json:"periodEnd"`
	IsActive     bool    `json:"isActive"`
}

type Input struct {
	Name       string `json:"name"`
	CategoryID string `json:"categoryId,omitempty"`
	Period     string `json:"period"`
	Limit      int64  `json:"limit"`
	StartDate  string `json:"startDate"`
	EndDate    string `json:"endDate,omitempty"`
}

type Service struct {
	db *sql.DB
}

func New(db *sql.DB) *Service { return &Service{db: db} }

func (s *Service) List(ctx context.Context) ([]Budget, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT b.id, b.name, COALESCE(b.category_id,''),
		COALESCE(c.name,''), b.period, b.limit_amount, b.start_date, COALESCE(b.end_date,''), b.is_active
		FROM budgets b LEFT JOIN categories c ON c.id = b.category_id
		WHERE b.is_active = 1 ORDER BY b.start_date DESC, b.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Budget{}
	for rows.Next() {
		var b Budget
		var active int
		if err := rows.Scan(&b.ID, &b.Name, &b.CategoryID, &b.CategoryName, &b.Period,
			&b.Limit, &b.StartDate, &b.EndDate, &active); err != nil {
			return nil, err
		}
		b.IsActive = active == 1
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()

	// Spend is computed after the cursor is closed: the store uses a single
	// SQLite connection, so nested queries would deadlock. Monthly, weekly and
	// yearly budgets measure the CURRENT period, not the original start date.
	for i := range out {
		b := &out[i]
		start, end := currentPeriod(b, ledger.Now())
		b.PeriodStart = start
		b.PeriodEnd = end
		if start == "" || end == "" || start > end {
			b.Spent = 0
		} else {
			b.Spent = s.spent(ctx, b.CategoryID, start, end)
		}
		if b.Limit > 0 {
			b.Percent = float64(b.Spent) / float64(b.Limit) * 100
		}
	}
	return out, nil
}

// currentPeriod returns the date range the budget should measure right now.
func currentPeriod(b *Budget, now time.Time) (string, string) {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	loc := today.Location()
	var start, end time.Time
	switch b.Period {
	case "monthly":
		start = time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, loc)
		end = start.AddDate(0, 1, -1)
	case "weekly":
		offset := (int(today.Weekday()) + 6) % 7
		start = today.AddDate(0, 0, -offset)
		end = start.AddDate(0, 0, 6)
	case "yearly":
		start = time.Date(today.Year(), 1, 1, 0, 0, 0, 0, loc)
		end = time.Date(today.Year(), 12, 31, 0, 0, 0, 0, loc)
	default:
		if b.EndDate == "" {
			end = today
		} else {
			parsed, err := time.ParseInLocation("2006-01-02", b.EndDate, loc)
			if err != nil {
				return b.StartDate, b.EndDate
			}
			end = parsed
		}
		if b.StartDate == "" {
			return "", end.Format("2006-01-02")
		}
		return b.StartDate, end.Format("2006-01-02")
	}

	if b.StartDate != "" && b.StartDate > start.Format("2006-01-02") {
		parsed, err := time.ParseInLocation("2006-01-02", b.StartDate, loc)
		if err == nil {
			start = parsed
		}
	}
	if b.EndDate != "" && b.EndDate < end.Format("2006-01-02") {
		parsed, err := time.ParseInLocation("2006-01-02", b.EndDate, loc)
		if err == nil {
			end = parsed
		}
	}
	// Future-dated expenses belong to their own period, so the current period
	// stops at today until they fall due.
	if end.After(today) {
		end = today
	}
	return start.Format("2006-01-02"), end.Format("2006-01-02")
}

func (s *Service) spent(ctx context.Context, categoryID, start, end string) int64 {
	q := `SELECT COALESCE(SUM(amount),0) FROM transactions
		WHERE deleted_at IS NULL AND kind = 'expense' AND date >= ? AND date <= ?`
	args := []any{start, end}
	if categoryID != "" {
		q += ` AND category_id = ?`
		args = append(args, categoryID)
	}
	var total int64
	_ = s.db.QueryRowContext(ctx, q, args...).Scan(&total)
	return total
}

func (s *Service) Create(ctx context.Context, in Input) (Budget, error) {
	if err := validateInput(in); err != nil {
		return Budget{}, err
	}
	id := uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := s.db.ExecContext(ctx, `INSERT INTO budgets
		(id, name, category_id, period, limit_amount, start_date, end_date, is_active, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, 1, ?, ?)`,
		id, strings.TrimSpace(in.Name), nullIfEmpty(in.CategoryID), in.Period, in.Limit,
		in.StartDate, nullIfEmpty(in.EndDate), now, now)
	if err != nil {
		return Budget{}, err
	}
	return s.find(ctx, id)
}

func (s *Service) Update(ctx context.Context, id string, in Input) (Budget, error) {
	if err := validateInput(in); err != nil {
		return Budget{}, err
	}
	res, err := s.db.ExecContext(ctx, `UPDATE budgets SET
		name = ?, category_id = ?, period = ?, limit_amount = ?, start_date = ?,
		end_date = ?, updated_at = ?
		WHERE id = ? AND is_active = 1`,
		strings.TrimSpace(in.Name), nullIfEmpty(in.CategoryID), in.Period, in.Limit,
		in.StartDate, nullIfEmpty(in.EndDate), time.Now().UTC().Format(time.RFC3339), id)
	if err != nil {
		return Budget{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Budget{}, apperr.New("budget_not_found", "budget not found")
	}
	return s.find(ctx, id)
}

func (s *Service) find(ctx context.Context, id string) (Budget, error) {
	list, err := s.List(ctx)
	if err != nil {
		return Budget{}, err
	}
	for _, b := range list {
		if b.ID == id {
			return b, nil
		}
	}
	return Budget{}, apperr.New("budget_not_found", "budget not found")
}

func validateInput(in Input) error {
	if strings.TrimSpace(in.Name) == "" {
		return apperr.New("budget_name_required", "budget name is required")
	}
	if in.Limit <= 0 {
		return apperr.New("budget_limit_invalid", "limit must be positive")
	}
	if !validPeriod(in.Period) {
		return apperr.New("budget_period_invalid", "invalid budget period")
	}
	if _, err := time.Parse("2006-01-02", in.StartDate); err != nil {
		return apperr.New("budget_date_invalid", "start date must be YYYY-MM-DD")
	}
	if in.EndDate != "" {
		if _, err := time.Parse("2006-01-02", in.EndDate); err != nil {
			return apperr.New("budget_date_invalid", "end date must be YYYY-MM-DD")
		}
	}
	return nil
}

// Delete archives a budget (soft delete) so it can be undone.
func (s *Service) Delete(ctx context.Context, id string) error {
	return s.SetActive(ctx, id, false)
}

// Restore reactivates a soft-deleted budget.
func (s *Service) Restore(ctx context.Context, id string) error {
	return s.SetActive(ctx, id, true)
}

func (s *Service) SetActive(ctx context.Context, id string, active bool) error {
	flag := 0
	if active {
		flag = 1
	}
	res, err := s.db.ExecContext(ctx, `UPDATE budgets SET is_active = ?, updated_at = ? WHERE id = ?`,
		flag, time.Now().UTC().Format(time.RFC3339), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return apperr.New("budget_not_found", "budget not found")
	}
	return nil
}

func validPeriod(p string) bool {
	switch p {
	case "monthly", "weekly", "custom", "event", "yearly":
		return true
	}
	return false
}

func nullIfEmpty(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}
