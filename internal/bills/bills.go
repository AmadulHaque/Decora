package bills

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/google/uuid"

	"daystack/internal/apperr"
)

type Bill struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Amount       int64  `json:"amount"`
	AccountID    string `json:"accountId"`
	AccountName  string `json:"accountName"`
	CategoryID   string `json:"categoryId,omitempty"`
	CategoryName string `json:"categoryName,omitempty"`
	Recurrence   string `json:"recurrence"`
	DueDate      string `json:"dueDate"`
	ReminderDays int    `json:"reminderDays"`
	IsActive     bool   `json:"isActive"`
	LastPaidAt   string `json:"lastPaidAt,omitempty"`
	NextDue      string `json:"nextDue,omitempty"`
	Status       string `json:"status"`
	CreatedAt    string `json:"createdAt"`
	UpdatedAt    string `json:"updatedAt"`
}

type Input struct {
	Name         string `json:"name"`
	Amount       int64  `json:"amount"`
	AccountID    string `json:"accountId"`
	CategoryID   string `json:"categoryId,omitempty"`
	Recurrence   string `json:"recurrence"`
	DueDate      string `json:"dueDate"`
	ReminderDays int    `json:"reminderDays"`
}

type Service struct {
	db *sql.DB
}

func New(db *sql.DB) *Service { return &Service{db: db} }

func (s *Service) List(ctx context.Context) ([]Bill, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT b.id, b.name, b.amount,
		COALESCE(b.account_id,''), COALESCE(a.name,''),
		COALESCE(b.category_id,''), COALESCE(c.name,''),
		b.recurrence, COALESCE(b.due_date,''), b.reminder_days_before, b.is_active,
		COALESCE(b.last_paid_at,''), b.created_at, b.updated_at
		FROM bills b
		LEFT JOIN accounts a ON a.id = b.account_id
		LEFT JOIN categories c ON c.id = b.category_id
		WHERE b.is_active = 1
		ORDER BY b.due_date, b.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	today := todayOnly()
	out := []Bill{}
	for rows.Next() {
		var b Bill
		var active int
		if err := rows.Scan(&b.ID, &b.Name, &b.Amount, &b.AccountID, &b.AccountName,
			&b.CategoryID, &b.CategoryName, &b.Recurrence, &b.DueDate, &b.ReminderDays,
			&active, &b.LastPaidAt, &b.CreatedAt, &b.UpdatedAt); err != nil {
			return nil, err
		}
		b.IsActive = active == 1
		computeState(&b, today)
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *Service) Create(ctx context.Context, in Input) (Bill, error) {
	if err := validate(in); err != nil {
		return Bill{}, err
	}
	id := uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := s.db.ExecContext(ctx, `INSERT INTO bills
		(id, name, amount, account_id, category_id, recurrence, due_day, due_date,
		 reminder_days_before, is_active, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?)`,
		id, strings.TrimSpace(in.Name), in.Amount, in.AccountID, nullIfEmpty(in.CategoryID),
		in.Recurrence, dueDay(in), in.DueDate, in.ReminderDays, now, now)
	if err != nil {
		return Bill{}, err
	}
	return s.get(ctx, id)
}

func (s *Service) Update(ctx context.Context, id string, in Input) (Bill, error) {
	if err := validate(in); err != nil {
		return Bill{}, err
	}
	res, err := s.db.ExecContext(ctx, `UPDATE bills SET
		name = ?, amount = ?, account_id = ?, category_id = ?, recurrence = ?,
		due_day = ?, due_date = ?, reminder_days_before = ?, updated_at = ?
		WHERE id = ? AND is_active = 1`,
		strings.TrimSpace(in.Name), in.Amount, in.AccountID, nullIfEmpty(in.CategoryID),
		in.Recurrence, dueDay(in), in.DueDate, in.ReminderDays,
		time.Now().UTC().Format(time.RFC3339), id)
	if err != nil {
		return Bill{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Bill{}, apperr.New("bill_not_found", "bill not found")
	}
	return s.get(ctx, id)
}

// Delete soft-deletes a bill by deactivating it. Transactions already recorded
// for it stay in the ledger.
func (s *Service) Delete(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE bills SET is_active = 0, updated_at = ?
		WHERE id = ? AND is_active = 1`, time.Now().UTC().Format(time.RFC3339), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return apperr.New("bill_not_found", "bill not found")
	}
	return nil
}

// Pay records one expense for the bill's current period and marks it paid.
// A bill can only be paid once per period, so repeated clicks cannot
// double-count the expense.
func (s *Service) Pay(ctx context.Context, id string) (Bill, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Bill{}, err
	}
	defer tx.Rollback()

	var name, recurrence, dueDate, accountID, categoryID, lastPaid string
	var amount int64
	var reminder int
	err = tx.QueryRowContext(ctx, `SELECT name, amount, recurrence, COALESCE(due_date,''),
		COALESCE(account_id,''), COALESCE(category_id,''), reminder_days_before, COALESCE(last_paid_at,'')
		FROM bills WHERE id = ? AND is_active = 1`, id).
		Scan(&name, &amount, &recurrence, &dueDate, &accountID, &categoryID, &reminder, &lastPaid)
	if err == sql.ErrNoRows {
		return Bill{}, apperr.New("bill_not_found", "bill not found")
	}
	if err != nil {
		return Bill{}, err
	}
	if strings.TrimSpace(accountID) == "" {
		return Bill{}, apperr.New("bill_account_required", "this bill has no account to pay from")
	}

	today := todayOnly()
	anchor, err := time.Parse("2006-01-02", dueDate)
	if err != nil {
		return Bill{}, apperr.New("bill_date_invalid", "due date must be YYYY-MM-DD")
	}
	occurrence := currentOccurrence(dateOnly(anchor), recurrence, today)
	if paidForCurrentPeriod(lastPaid, occurrence, recurrence) {
		return Bill{}, apperr.New("bill_already_paid", "this bill is already paid for the current period")
	}

	if categoryID == "" {
		categoryID = "cat-exp-other"
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.ExecContext(ctx, `INSERT INTO transactions
		(id, kind, amount, date, account_id, category_id, bill_id, note, created_at, updated_at)
		VALUES (?, 'expense', ?, ?, ?, ?, ?, ?, ?, ?)`,
		uuid.NewString(), amount, today.Format("2006-01-02"), accountID, categoryID, id,
		"Bill: "+name, now, now); err != nil {
		return Bill{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE bills SET last_paid_at = ?, updated_at = ?
		WHERE id = ?`, today.Format("2006-01-02"), now, id); err != nil {
		return Bill{}, err
	}
	if err := tx.Commit(); err != nil {
		return Bill{}, err
	}
	return s.get(ctx, id)
}

func (s *Service) get(ctx context.Context, id string) (Bill, error) {
	var b Bill
	var active int
	err := s.db.QueryRowContext(ctx, `SELECT b.id, b.name, b.amount,
		COALESCE(b.account_id,''), COALESCE(a.name,''),
		COALESCE(b.category_id,''), COALESCE(c.name,''),
		b.recurrence, COALESCE(b.due_date,''), b.reminder_days_before, b.is_active,
		COALESCE(b.last_paid_at,''), b.created_at, b.updated_at
		FROM bills b
		LEFT JOIN accounts a ON a.id = b.account_id
		LEFT JOIN categories c ON c.id = b.category_id
		WHERE b.id = ? AND b.is_active = 1`, id).
		Scan(&b.ID, &b.Name, &b.Amount, &b.AccountID, &b.AccountName,
			&b.CategoryID, &b.CategoryName, &b.Recurrence, &b.DueDate, &b.ReminderDays,
			&active, &b.LastPaidAt, &b.CreatedAt, &b.UpdatedAt)
	if err == sql.ErrNoRows {
		return Bill{}, apperr.New("bill_not_found", "bill not found")
	}
	if err != nil {
		return Bill{}, err
	}
	b.IsActive = active == 1
	computeState(&b, todayOnly())
	return b, nil
}

func validate(in Input) error {
	if strings.TrimSpace(in.Name) == "" {
		return apperr.New("bill_name_required", "bill name is required")
	}
	if in.Amount <= 0 {
		return apperr.New("bill_amount_invalid", "bill amount must be positive")
	}
	if strings.TrimSpace(in.AccountID) == "" {
		return apperr.New("bill_account_required", "account is required")
	}
	switch in.Recurrence {
	case "monthly", "weekly", "once":
	default:
		return apperr.New("bill_recurrence_invalid", "recurrence must be monthly, weekly or once")
	}
	if _, err := time.Parse("2006-01-02", in.DueDate); err != nil {
		return apperr.New("bill_date_invalid", "due date must be YYYY-MM-DD")
	}
	if in.ReminderDays < 0 || in.ReminderDays > 30 {
		return apperr.New("bill_reminder_invalid", "reminder days must be between 0 and 30")
	}
	return nil
}

func dueDay(in Input) any {
	if in.Recurrence != "monthly" {
		return nil
	}
	d, err := time.Parse("2006-01-02", in.DueDate)
	if err != nil {
		return nil
	}
	return d.Day()
}

func computeState(b *Bill, today time.Time) {
	anchor, err := time.Parse("2006-01-02", b.DueDate)
	if err != nil {
		b.Status = "upcoming"
		return
	}
	anchor = dateOnly(anchor)
	occurrence := currentOccurrence(anchor, b.Recurrence, today)

	if paidForCurrentPeriod(b.LastPaidAt, occurrence, b.Recurrence) {
		if b.Recurrence == "once" {
			b.Status = "paid"
			b.NextDue = ""
			return
		}
		next := advance(occurrence, b.Recurrence)
		b.NextDue = next.Format("2006-01-02")
		b.Status = statusFor(next, today, b.ReminderDays)
		return
	}

	b.NextDue = occurrence.Format("2006-01-02")
	b.Status = statusFor(occurrence, today, b.ReminderDays)
}

func paidForCurrentPeriod(lastPaid string, occurrence time.Time, recurrence string) bool {
	if lastPaid == "" {
		return false
	}
	if recurrence == "once" {
		return true
	}
	last, err := time.Parse("2006-01-02", lastPaid)
	if err != nil {
		return false
	}
	return !dateOnly(last).Before(periodStart(occurrence, recurrence))
}

func currentOccurrence(anchor time.Time, recurrence string, today time.Time) time.Time {
	switch recurrence {
	case "monthly":
		return time.Date(today.Year(), today.Month(), clampDay(today.Year(), today.Month(), anchor.Day()),
			0, 0, 0, 0, time.UTC)
	case "weekly":
		monday := today.AddDate(0, 0, -((int(today.Weekday()) + 6) % 7))
		offset := (int(anchor.Weekday()) + 6) % 7
		return monday.AddDate(0, 0, offset)
	default:
		return anchor
	}
}

func periodStart(occurrence time.Time, recurrence string) time.Time {
	switch recurrence {
	case "monthly":
		return time.Date(occurrence.Year(), occurrence.Month(), 1, 0, 0, 0, 0, time.UTC)
	case "weekly":
		return occurrence.AddDate(0, 0, -((int(occurrence.Weekday()) + 6) % 7))
	default:
		return occurrence
	}
}

func advance(occurrence time.Time, recurrence string) time.Time {
	switch recurrence {
	case "monthly":
		target := time.Date(occurrence.Year(), occurrence.Month()+1, 1, 0, 0, 0, 0, time.UTC)
		return time.Date(target.Year(), target.Month(),
			clampDay(target.Year(), target.Month(), occurrence.Day()), 0, 0, 0, 0, time.UTC)
	case "weekly":
		return occurrence.AddDate(0, 0, 7)
	default:
		return occurrence
	}
}

func statusFor(due, today time.Time, reminderDays int) string {
	days := int(due.Sub(today).Hours() / 24)
	if days < 0 {
		return "overdue"
	}
	if days <= reminderDays {
		return "due_soon"
	}
	return "upcoming"
}

func clampDay(year int, month time.Month, day int) int {
	last := time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
	if day > last {
		return last
	}
	if day < 1 {
		return 1
	}
	return day
}

func todayOnly() time.Time {
	now := time.Now()
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
}

func dateOnly(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func nullIfEmpty(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}
