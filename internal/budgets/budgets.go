package budgets

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/google/uuid"

	"daystack/internal/apperr"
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

	today := time.Now().Format("2006-01-02")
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
	// SQLite connection, so nested queries would deadlock.
	for i := range out {
		b := &out[i]
		end := periodEnd(b.StartDate, b.Period, b.EndDate)
		if (b.Period == "custom" || b.Period == "event") && end == "" {
			end = today
		}
		if end > today && b.Period != "monthly" && b.Period != "weekly" && b.Period != "yearly" {
			end = today
		}
		b.Spent = s.spent(ctx, b.CategoryID, b.StartDate, end)
		if b.Limit > 0 {
			b.Percent = float64(b.Spent) / float64(b.Limit) * 100
		}
	}
	return out, nil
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
	if strings.TrimSpace(in.Name) == "" {
		return Budget{}, apperr.New("budget_name_required", "budget name is required")
	}
	if in.Limit <= 0 {
		return Budget{}, apperr.New("budget_limit_invalid", "limit must be positive")
	}
	if !validPeriod(in.Period) {
		return Budget{}, apperr.New("budget_period_invalid", "invalid budget period")
	}
	if _, err := time.Parse("2006-01-02", in.StartDate); err != nil {
		return Budget{}, apperr.New("budget_date_invalid", "start date must be YYYY-MM-DD")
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

// periodEnd derives the inclusive end date for the budget's current period.
func periodEnd(start, period, explicitEnd string) string {
	d, err := time.Parse("2006-01-02", start)
	if err != nil {
		return explicitEnd
	}
	var end time.Time
	switch period {
	case "monthly":
		end = d.AddDate(0, 1, -1)
	case "weekly":
		end = d.AddDate(0, 0, 6)
	case "yearly":
		end = d.AddDate(1, 0, -1)
	default:
		return explicitEnd
	}
	if explicitEnd != "" && explicitEnd < end.Format("2006-01-02") {
		return explicitEnd
	}
	return end.Format("2006-01-02")
}

func nullIfEmpty(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}
