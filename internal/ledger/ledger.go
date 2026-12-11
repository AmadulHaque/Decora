package ledger

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/google/uuid"

	"daystack/internal/apperr"
)

type Kind string

const (
	Income           Kind = "income"
	Expense          Kind = "expense"
	Transfer         Kind = "transfer"
	Adjustment       Kind = "adjustment"
	LoanOut          Kind = "loan_out"
	LoanIn           Kind = "loan_in"
	LoanRepaymentIn  Kind = "loan_repayment_in"
	LoanRepaymentOut Kind = "loan_repayment_out"
)

var validKinds = map[Kind]bool{
	Income: true, Expense: true, Transfer: true, Adjustment: true,
	LoanOut: true, LoanIn: true, LoanRepaymentIn: true, LoanRepaymentOut: true,
}

type Transaction struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Direction   string `json:"direction,omitempty"`
	Amount      int64  `json:"amount"`
	Date        string `json:"date"`
	AccountID   string `json:"accountId"`
	ToAccountID string `json:"toAccountId,omitempty"`
	CategoryID  string `json:"categoryId,omitempty"`
	PersonID    string `json:"personId,omitempty"`
	LoanID      string `json:"loanId,omitempty"`
	BillID      string `json:"billId,omitempty"`
	Note        string `json:"note,omitempty"`
	CreatedAt   string `json:"createdAt"`
	UpdatedAt   string `json:"updatedAt"`
	DeletedAt   string `json:"deletedAt,omitempty"`
}

type Input struct {
	Kind        string `json:"kind"`
	Direction   string `json:"direction,omitempty"`
	Amount      int64  `json:"amount"`
	Date        string `json:"date"`
	AccountID   string `json:"accountId"`
	ToAccountID string `json:"toAccountId,omitempty"`
	CategoryID  string `json:"categoryId,omitempty"`
	PersonID    string `json:"personId,omitempty"`
	LoanID      string `json:"loanId,omitempty"`
	BillID      string `json:"billId,omitempty"`
	Note        string `json:"note,omitempty"`
}

type Filter struct {
	From       string   `json:"from,omitempty"`
	To         string   `json:"to,omitempty"`
	AccountID  string   `json:"accountId,omitempty"`
	CategoryID string   `json:"categoryId,omitempty"`
	Kinds      []string `json:"kinds,omitempty"`
	Search     string   `json:"search,omitempty"`
	Limit      int      `json:"limit,omitempty"`
	Offset     int      `json:"offset,omitempty"`
	Trash      bool     `json:"trash,omitempty"`
}

type Summary struct {
	Start             string           `json:"start"`
	End               string           `json:"end"`
	Income            int64            `json:"income"`
	Expense           int64            `json:"expense"`
	Savings           int64            `json:"savings"`
	SavingsRate       float64          `json:"savingsRate"`
	ExpenseByCategory map[string]int64 `json:"expenseByCategory"`
	IncomeByCategory  map[string]int64 `json:"incomeByCategory"`
}

type AccountView struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Type           string `json:"type"`
	Provider       string `json:"provider,omitempty"`
	Identifier     string `json:"identifier,omitempty"`
	OpeningBalance int64  `json:"openingBalance"`
	SortOrder      int    `json:"sortOrder"`
	IsArchived     bool   `json:"isArchived"`
	Balance        int64  `json:"balance"`
}

type Dashboard struct {
	TotalBalance      int64            `json:"totalBalance"`
	MonthIncome       int64            `json:"monthIncome"`
	MonthExpense      int64            `json:"monthExpense"`
	MonthSavings      int64            `json:"monthSavings"`
	PrevIncome        int64            `json:"prevIncome"`
	PrevExpense       int64            `json:"prevExpense"`
	Receivable        int64            `json:"receivable"`
	Payable           int64            `json:"payable"`
	ReceivablePeople  int              `json:"receivablePeople"`
	PayablePeople     int              `json:"payablePeople"`
	Accounts          []AccountView    `json:"accounts"`
	Recent            []Transaction    `json:"recent"`
	ExpenseByCategory map[string]int64 `json:"expenseByCategory"`
}

type CashFlowPoint struct {
	Month   string `json:"month"`
	Label   string `json:"label"`
	Income  int64  `json:"income"`
	Expense int64  `json:"expense"`
}

type AccountSummary struct {
	AccountID string `json:"accountId"`
	Name      string `json:"name"`
	Income    int64  `json:"income"`
	Expense   int64  `json:"expense"`
	Net       int64  `json:"net"`
}

type Service struct {
	db *sql.DB
}

func New(db *sql.DB) *Service { return &Service{db: db} }

func (s *Service) Create(ctx context.Context, in Input) (Transaction, error) {
	if err := validate(in); err != nil {
		return Transaction{}, err
	}
	id := uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := s.db.ExecContext(ctx, `INSERT INTO transactions
		(id, kind, direction, amount, date, account_id, to_account_id, category_id,
		 person_id, loan_id, bill_id, note, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, in.Kind, nullIfEmpty(in.Direction), in.Amount, in.Date, in.AccountID,
		nullIfEmpty(in.ToAccountID), nullIfEmpty(in.CategoryID), nullIfEmpty(in.PersonID),
		nullIfEmpty(in.LoanID), nullIfEmpty(in.BillID), nullIfEmpty(in.Note), now, now)
	if err != nil {
		return Transaction{}, err
	}
	return s.Get(ctx, id)
}

func (s *Service) Update(ctx context.Context, id string, in Input) (Transaction, error) {
	if err := validate(in); err != nil {
		return Transaction{}, err
	}
	res, err := s.db.ExecContext(ctx, `UPDATE transactions SET
		kind = ?, direction = ?, amount = ?, date = ?, account_id = ?, to_account_id = ?,
		category_id = ?, person_id = ?, loan_id = ?, bill_id = ?, note = ?, updated_at = ?
		WHERE id = ? AND deleted_at IS NULL`,
		in.Kind, nullIfEmpty(in.Direction), in.Amount, in.Date, in.AccountID,
		nullIfEmpty(in.ToAccountID), nullIfEmpty(in.CategoryID), nullIfEmpty(in.PersonID),
		nullIfEmpty(in.LoanID), nullIfEmpty(in.BillID), nullIfEmpty(in.Note),
		time.Now().UTC().Format(time.RFC3339), id)
	if err != nil {
		return Transaction{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Transaction{}, apperr.New("transaction_not_found", "transaction not found")
	}
	return s.Get(ctx, id)
}

// Delete soft-deletes one transaction. Loan-linked entries are handled
// explicitly so the loan and its repayment records never drift out of sync.
func (s *Service) Delete(ctx context.Context, id string) error {
	return s.DeleteMany(ctx, []string{id})
}

// DeleteMany soft-deletes transactions in one database transaction.
func (s *Service) DeleteMany(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	now := time.Now().UTC().Format(time.RFC3339)
	for _, id := range ids {
		var kind, loanID string
		var deleted sql.NullString
		err := tx.QueryRowContext(ctx, `SELECT kind, COALESCE(loan_id,''), deleted_at
			FROM transactions WHERE id = ?`, id).Scan(&kind, &loanID, &deleted)
		if err == sql.ErrNoRows {
			return apperr.New("transaction_not_found", "transaction not found")
		}
		if err != nil {
			return err
		}
		if deleted.Valid && deleted.String != "" {
			continue
		}
		if _, err := tx.ExecContext(ctx, `UPDATE transactions SET deleted_at = ?, updated_at = ?
			WHERE id = ?`, now, now, id); err != nil {
			return err
		}
		if loanID == "" {
			continue
		}
		switch Kind(kind) {
		case LoanOut, LoanIn:
			// Deleting the ledger entry of a loan removes the loan as a whole.
			if _, err := tx.ExecContext(ctx, `UPDATE loans SET deleted_at = ?, updated_at = ?
				WHERE id = ? AND deleted_at IS NULL`, now, now, loanID); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE loan_payments SET deleted_at = ?
				WHERE loan_id = ? AND deleted_at IS NULL`, now, loanID); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE transactions SET deleted_at = ?, updated_at = ?
				WHERE loan_id = ? AND deleted_at IS NULL`, now, now, loanID); err != nil {
				return err
			}
		case LoanRepaymentIn, LoanRepaymentOut:
			// A repayment is a transaction plus a loan_payments row.
			if _, err := tx.ExecContext(ctx, `UPDATE loan_payments SET deleted_at = ?
				WHERE transaction_id = ? AND deleted_at IS NULL`, now, id); err != nil {
				return err
			}
		}
		if err := refreshLoanStatus(ctx, tx, loanID, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Service) Restore(ctx context.Context, id string) error {
	return s.RestoreMany(ctx, []string{id})
}

// RestoreMany restores transactions and their explicit loan/repayment records.
func (s *Service) RestoreMany(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	now := time.Now().UTC().Format(time.RFC3339)
	for _, id := range ids {
		var kind, loanID string
		var deleted sql.NullString
		err := tx.QueryRowContext(ctx, `SELECT kind, COALESCE(loan_id,''), deleted_at
			FROM transactions WHERE id = ?`, id).Scan(&kind, &loanID, &deleted)
		if err == sql.ErrNoRows {
			return apperr.New("transaction_not_found", "transaction not found")
		}
		if err != nil {
			return err
		}
		if !deleted.Valid || deleted.String == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx, `UPDATE transactions SET deleted_at = NULL, updated_at = ?
			WHERE id = ?`, now, id); err != nil {
			return err
		}
		if loanID == "" {
			continue
		}
		switch Kind(kind) {
		case LoanOut, LoanIn:
			// The whole loan was removed with the principal entry: bring it back.
			var loanDeleted sql.NullString
			err := tx.QueryRowContext(ctx, `SELECT deleted_at FROM loans WHERE id = ?`, loanID).Scan(&loanDeleted)
			if err != nil && err != sql.ErrNoRows {
				return err
			}
			if loanDeleted.Valid && loanDeleted.String != "" {
				if _, err := tx.ExecContext(ctx, `UPDATE loans SET deleted_at = NULL, updated_at = ?
					WHERE id = ?`, now, loanID); err != nil {
					return err
				}
				if _, err := tx.ExecContext(ctx, `UPDATE loan_payments SET deleted_at = NULL
					WHERE loan_id = ?`, loanID); err != nil {
					return err
				}
				if _, err := tx.ExecContext(ctx, `UPDATE transactions SET deleted_at = NULL, updated_at = ?
					WHERE loan_id = ?`, now, loanID); err != nil {
					return err
				}
			}
		case LoanRepaymentIn, LoanRepaymentOut:
			if _, err := tx.ExecContext(ctx, `UPDATE loan_payments SET deleted_at = NULL
				WHERE transaction_id = ?`, id); err != nil {
				return err
			}
		}
		if err := refreshLoanStatus(ctx, tx, loanID, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Purge permanently removes transactions. Loan payments are deleted explicitly
// rather than through ON DELETE CASCADE, and an active loan's principal entry is
// never purged silently: the loan must be deleted first.
func (s *Service) Purge(ctx context.Context, id string) error {
	return s.PurgeMany(ctx, []string{id})
}

func (s *Service) PurgeMany(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	now := time.Now().UTC().Format(time.RFC3339)
	for _, id := range ids {
		var kind, loanID string
		err := tx.QueryRowContext(ctx, `SELECT kind, COALESCE(loan_id,'') FROM transactions WHERE id = ?`,
			id).Scan(&kind, &loanID)
		if err == sql.ErrNoRows {
			continue
		}
		if err != nil {
			return err
		}
		if loanID != "" {
			var loanDeleted sql.NullString
			err := tx.QueryRowContext(ctx, `SELECT deleted_at FROM loans WHERE id = ?`, loanID).Scan(&loanDeleted)
			if err != nil && err != sql.ErrNoRows {
				return err
			}
			switch Kind(kind) {
			case LoanOut, LoanIn:
				if !loanDeleted.Valid || loanDeleted.String == "" {
					return apperr.New("loan_active",
						"this entry belongs to an active loan — delete the loan first")
				}
			case LoanRepaymentIn, LoanRepaymentOut:
				if _, err := tx.ExecContext(ctx, `DELETE FROM loan_payments WHERE transaction_id = ?`, id); err != nil {
					return err
				}
			}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM transactions WHERE id = ?`, id); err != nil {
			return err
		}
		if loanID != "" {
			if err := refreshLoanStatus(ctx, tx, loanID, now); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

// refreshLoanStatus recomputes the stored loan status from its live payments.
func refreshLoanStatus(ctx context.Context, tx *sql.Tx, loanID, now string) error {
	var principal int64
	var written sql.NullString
	err := tx.QueryRowContext(ctx, `SELECT principal, written_off_at FROM loans WHERE id = ?`,
		loanID).Scan(&principal, &written)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	if written.Valid && written.String != "" {
		return nil
	}
	var paid int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount),0) FROM loan_payments
		WHERE loan_id = ? AND deleted_at IS NULL`, loanID).Scan(&paid); err != nil {
		return err
	}
	status := "active"
	if paid >= principal {
		status = "repaid"
	} else if paid > 0 {
		status = "partial"
	}
	_, err = tx.ExecContext(ctx, `UPDATE loans SET status = ?, updated_at = ? WHERE id = ?`,
		status, now, loanID)
	return err
}

const txColumns = `id, kind, COALESCE(direction,''), amount, date, account_id,
	COALESCE(to_account_id,''), COALESCE(category_id,''), COALESCE(person_id,''),
	COALESCE(loan_id,''), COALESCE(bill_id,''), COALESCE(note,''),
	created_at, updated_at, COALESCE(deleted_at,'')`

func scanTx(row interface{ Scan(...any) error }) (Transaction, error) {
	var t Transaction
	err := row.Scan(&t.ID, &t.Kind, &t.Direction, &t.Amount, &t.Date, &t.AccountID,
		&t.ToAccountID, &t.CategoryID, &t.PersonID, &t.LoanID, &t.BillID, &t.Note,
		&t.CreatedAt, &t.UpdatedAt, &t.DeletedAt)
	return t, err
}

func (s *Service) Get(ctx context.Context, id string) (Transaction, error) {
	t, err := scanTx(s.db.QueryRowContext(ctx, `SELECT `+txColumns+` FROM transactions WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return Transaction{}, apperr.New("transaction_not_found", "transaction not found")
	}
	return t, err
}

func (s *Service) List(ctx context.Context, f Filter) ([]Transaction, error) {
	var where []string
	var args []any

	if f.Trash {
		where = append(where, `deleted_at IS NOT NULL`)
	} else {
		where = append(where, `deleted_at IS NULL`)
	}
	if f.From != "" {
		where = append(where, `date >= ?`)
		args = append(args, f.From)
	}
	if f.To != "" {
		where = append(where, `date <= ?`)
		args = append(args, f.To)
	}
	if f.AccountID != "" {
		where = append(where, `(account_id = ? OR to_account_id = ?)`)
		args = append(args, f.AccountID, f.AccountID)
	}
	if f.CategoryID != "" {
		where = append(where, `category_id = ?`)
		args = append(args, f.CategoryID)
	}
	if len(f.Kinds) > 0 {
		ph := make([]string, len(f.Kinds))
		for i, k := range f.Kinds {
			ph[i] = "?"
			args = append(args, k)
		}
		where = append(where, `kind IN (`+strings.Join(ph, ",")+`)`)
	}
	if f.Search != "" {
		like := "%" + f.Search + "%"
		where = append(where, `(COALESCE(note,'') LIKE ? OR category_id IN (SELECT id FROM categories WHERE name LIKE ?) OR account_id IN (SELECT id FROM accounts WHERE name LIKE ?))`)
		args = append(args, like, like, like)
	}

	limit := f.Limit
	if limit <= 0 {
		limit = 100
	}
	if limit > 1000 {
		limit = 1000
	}
	offset := f.Offset
	if offset < 0 {
		offset = 0
	}

	q := `SELECT ` + txColumns + ` FROM transactions WHERE ` + strings.Join(where, " AND ") +
		` ORDER BY date DESC, created_at DESC LIMIT ? OFFSET ?`
	args = append(args, limit, offset)

	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []Transaction{}
	for rows.Next() {
		t, err := scanTx(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, t)
	}
	return list, rows.Err()
}

// Balances returns the balance of every account as of the given date
// (YYYY-MM-DD). An empty date means today.
func (s *Service) Balances(ctx context.Context, asOf string) (map[string]int64, error) {
	if asOf == "" {
		asOf = time.Now().Format("2006-01-02")
	}
	balances := map[string]int64{}

	rows, err := s.db.QueryContext(ctx, `SELECT id, opening_balance FROM accounts`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id string
		var opening int64
		if err := rows.Scan(&id, &opening); err != nil {
			rows.Close()
			return nil, err
		}
		balances[id] = opening
	}
	rows.Close()

	txRows, err := s.db.QueryContext(ctx, `SELECT kind, COALESCE(direction,''), amount, account_id,
		COALESCE(to_account_id,'') FROM transactions
		WHERE deleted_at IS NULL AND date <= ?`, asOf)
	if err != nil {
		return nil, err
	}
	defer txRows.Close()

	for txRows.Next() {
		var kind, direction, accountID, toAccountID string
		var amount int64
		if err := txRows.Scan(&kind, &direction, &amount, &accountID, &toAccountID); err != nil {
			return nil, err
		}
		applyMovement(balances, kind, direction, amount, accountID, toAccountID)
	}
	return balances, txRows.Err()
}

func applyMovement(balances map[string]int64, kind, direction string, amount int64, accountID, toAccountID string) {
	switch Kind(kind) {
	case Income, LoanIn, LoanRepaymentIn:
		balances[accountID] += amount
	case Expense, LoanOut, LoanRepaymentOut:
		balances[accountID] -= amount
	case Transfer:
		balances[accountID] -= amount
		balances[toAccountID] += amount
	case Adjustment:
		if direction == "in" {
			balances[accountID] += amount
		} else {
			balances[accountID] -= amount
		}
	}
}

func (s *Service) MonthlySummary(ctx context.Context, year int, month time.Month) (Summary, error) {
	start := time.Date(year, month, 1, 0, 0, 0, 0, time.Local)
	return s.summaryBetween(ctx, start.Format("2006-01-02"), start.AddDate(0, 1, -1).Format("2006-01-02"))
}

func (s *Service) summaryBetween(ctx context.Context, start, end string) (Summary, error) {
	out := Summary{
		Start:             start,
		End:               end,
		ExpenseByCategory: map[string]int64{},
		IncomeByCategory:  map[string]int64{},
	}

	rows, err := s.db.QueryContext(ctx, `SELECT kind, COALESCE(category_id,''), amount
		FROM transactions
		WHERE deleted_at IS NULL AND date BETWEEN ? AND ?
		  AND kind IN ('income','expense')`, start, end)
	if err != nil {
		return out, err
	}
	defer rows.Close()

	for rows.Next() {
		var kind, categoryID string
		var amount int64
		if err := rows.Scan(&kind, &categoryID, &amount); err != nil {
			return out, err
		}
		if Kind(kind) == Income {
			out.Income += amount
			out.IncomeByCategory[categoryID] += amount
		} else {
			out.Expense += amount
			out.ExpenseByCategory[categoryID] += amount
		}
	}
	out.Savings = out.Income - out.Expense
	if out.Income > 0 {
		out.SavingsRate = float64(out.Savings) / float64(out.Income) * 100
	}
	return out, rows.Err()
}

func (s *Service) Dashboard(ctx context.Context) (Dashboard, error) {
	out := Dashboard{
		Accounts:          []AccountView{},
		Recent:            []Transaction{},
		ExpenseByCategory: map[string]int64{},
	}

	balances, err := s.Balances(ctx, "")
	if err != nil {
		return out, err
	}

	rows, err := s.db.QueryContext(ctx, `SELECT id, name, type, is_archived FROM accounts ORDER BY sort_order, name`)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var id, name, typ string
		var archived int
		if err := rows.Scan(&id, &name, &typ, &archived); err != nil {
			rows.Close()
			return out, err
		}
		if archived == 1 {
			continue
		}
		out.Accounts = append(out.Accounts, AccountView{ID: id, Name: name, Type: typ, Balance: balances[id]})
		out.TotalBalance += balances[id]
	}
	rows.Close()

	now := time.Now()
	month, err := s.MonthlySummary(ctx, now.Year(), now.Month())
	if err != nil {
		return out, err
	}
	prevStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local).AddDate(0, -1, 0)
	prev, err := s.summaryBetween(ctx, prevStart.Format("2006-01-02"), prevStart.AddDate(0, 1, -1).Format("2006-01-02"))
	if err != nil {
		return out, err
	}
	out.MonthIncome = month.Income
	out.MonthExpense = month.Expense
	out.MonthSavings = month.Savings
	out.ExpenseByCategory = month.ExpenseByCategory
	out.PrevIncome = prev.Income
	out.PrevExpense = prev.Expense

	if err := s.loanTotals(ctx, &out); err != nil {
		return out, err
	}

	recent, err := s.List(ctx, Filter{Limit: 5})
	if err != nil {
		return out, err
	}
	out.Recent = recent
	return out, nil
}

// CashFlow returns monthly income and expense totals for the last N months,
// oldest first, including the current month.
func (s *Service) CashFlow(ctx context.Context, months int) ([]CashFlowPoint, error) {
	if months <= 0 {
		months = 6
	}
	if months > 24 {
		months = 24
	}
	now := time.Now()
	out := make([]CashFlowPoint, 0, months)
	for i := months - 1; i >= 0; i-- {
		start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local).AddDate(0, -i, 0)
		end := start.AddDate(0, 1, -1)
		sum, err := s.summaryBetween(ctx, start.Format("2006-01-02"), end.Format("2006-01-02"))
		if err != nil {
			return nil, err
		}
		out = append(out, CashFlowPoint{
			Month:   start.Format("2006-01"),
			Label:   start.Format("Jan"),
			Income:  sum.Income,
			Expense: sum.Expense,
		})
	}
	return out, nil
}

// AccountSummary returns income and expense for each active account in the
// given month, useful for the Reports account-wise breakdown.
func (s *Service) AccountSummary(ctx context.Context, year int, month time.Month) ([]AccountSummary, error) {
	start := time.Date(year, month, 1, 0, 0, 0, 0, time.Local)
	end := start.AddDate(0, 1, -1)
	rows, err := s.db.QueryContext(ctx, `SELECT a.id, a.name,
		COALESCE(SUM(CASE WHEN t.kind = 'income' THEN t.amount ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN t.kind = 'expense' THEN t.amount ELSE 0 END), 0)
		FROM accounts a
		LEFT JOIN transactions t ON t.account_id = a.id
			AND t.deleted_at IS NULL
			AND t.kind IN ('income','expense')
			AND t.date BETWEEN ? AND ?
		WHERE a.is_archived = 0
		GROUP BY a.id, a.name
		ORDER BY a.sort_order, a.name`,
		start.Format("2006-01-02"), end.Format("2006-01-02"))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []AccountSummary{}
	for rows.Next() {
		var item AccountSummary
		if err := rows.Scan(&item.AccountID, &item.Name, &item.Income, &item.Expense); err != nil {
			return nil, err
		}
		item.Net = item.Income - item.Expense
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Service) loanTotals(ctx context.Context, out *Dashboard) error {
	paid := map[string]int64{}
	rows, err := s.db.QueryContext(ctx, `SELECT loan_id, COALESCE(SUM(amount),0)
		FROM loan_payments WHERE deleted_at IS NULL GROUP BY loan_id`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id string
		var sum int64
		if err := rows.Scan(&id, &sum); err != nil {
			rows.Close()
			return err
		}
		paid[id] = sum
	}
	rows.Close()

	loans, err := s.db.QueryContext(ctx, `SELECT id, direction, person_id, principal
		FROM loans WHERE deleted_at IS NULL AND written_off_at IS NULL`)
	if err != nil {
		return err
	}
	defer loans.Close()

	receivablePeople := map[string]bool{}
	payablePeople := map[string]bool{}
	for loans.Next() {
		var id, direction, personID string
		var principal int64
		if err := loans.Scan(&id, &direction, &personID, &principal); err != nil {
			return err
		}
		remaining := principal - paid[id]
		if remaining <= 0 {
			continue
		}
		if direction == "receivable" {
			out.Receivable += remaining
			receivablePeople[personID] = true
		} else {
			out.Payable += remaining
			payablePeople[personID] = true
		}
	}
	out.ReceivablePeople = len(receivablePeople)
	out.PayablePeople = len(payablePeople)
	return nil
}

func validate(in Input) error {
	if !validKinds[Kind(in.Kind)] {
		return apperr.New("transaction_kind_invalid", "invalid transaction kind")
	}
	if in.Amount <= 0 {
		return apperr.New("amount_invalid", "amount must be positive")
	}
	if _, err := time.Parse("2006-01-02", in.Date); err != nil {
		return apperr.New("date_invalid", "date must be YYYY-MM-DD")
	}
	if strings.TrimSpace(in.AccountID) == "" {
		return apperr.New("account_required", "account is required")
	}

	switch Kind(in.Kind) {
	case Transfer:
		if in.ToAccountID == "" {
			return apperr.New("to_account_required", "destination account is required")
		}
		if in.ToAccountID == in.AccountID {
			return apperr.New("transfer_same_account", "cannot transfer to the same account")
		}
		if in.Direction != "" {
			return apperr.New("direction_invalid", "direction is only valid for adjustments")
		}
	case Adjustment:
		if in.Direction != "in" && in.Direction != "out" {
			return apperr.New("direction_required", "adjustment direction must be in or out")
		}
	case Income, Expense:
		if in.CategoryID == "" {
			return apperr.New("category_required", "category is required")
		}
		if in.Direction != "" {
			return apperr.New("direction_invalid", "direction is only valid for adjustments")
		}
	case LoanOut, LoanIn, LoanRepaymentIn, LoanRepaymentOut:
		if in.LoanID == "" || in.PersonID == "" {
			return apperr.New("loan_required", "loan and person are required")
		}
	}
	return nil
}

func nullIfEmpty(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}
