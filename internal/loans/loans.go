package loans

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"daystack/internal/apperr"
	"daystack/internal/ledger"
)

type Person struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Phone     string `json:"phone,omitempty"`
	Note      string `json:"note,omitempty"`
	CreatedAt string `json:"createdAt"`
}

type Loan struct {
	ID         string `json:"id"`
	PersonID   string `json:"personId"`
	PersonName string `json:"personName"`
	Direction  string `json:"direction"`
	Principal  int64  `json:"principal"`
	Paid       int64  `json:"paid"`
	Remaining  int64  `json:"remaining"`
	Status     string `json:"status"`
	Date       string `json:"date"`
	AccountID  string `json:"accountId"`
	DueDate    string `json:"dueDate,omitempty"`
	Note       string `json:"note,omitempty"`
	CreatedAt  string `json:"createdAt"`
}

type Payment struct {
	ID        string `json:"id"`
	LoanID    string `json:"loanId"`
	Amount    int64  `json:"amount"`
	Date      string `json:"date"`
	AccountID string `json:"accountId"`
	Note      string `json:"note,omitempty"`
	CreatedAt string `json:"createdAt"`
}

type Installment struct {
	ID      string `json:"id"`
	LoanID  string `json:"loanId"`
	Seq     int    `json:"seq"`
	DueDate string `json:"dueDate"`
	Amount  int64  `json:"amount"`
}

type Detail struct {
	Loan
	Payments     []Payment     `json:"payments"`
	Installments []Installment `json:"installments"`
}

type Input struct {
	PersonID   string `json:"personId,omitempty"`
	PersonName string `json:"personName,omitempty"`
	Phone      string `json:"phone,omitempty"`
	Direction  string `json:"direction"`
	Principal  int64  `json:"principal"`
	Date       string `json:"date"`
	AccountID  string `json:"accountId"`
	DueDate    string `json:"dueDate,omitempty"`
	Note       string `json:"note,omitempty"`
}

type PaymentInput struct {
	LoanID    string `json:"loanId"`
	Amount    int64  `json:"amount"`
	Date      string `json:"date"`
	AccountID string `json:"accountId"`
	Note      string `json:"note,omitempty"`
}

type Service struct {
	db *sql.DB
}

func New(db *sql.DB) *Service { return &Service{db: db} }

func (s *Service) ListPeople(ctx context.Context, search string) ([]Person, error) {
	query := `SELECT id, name, COALESCE(phone,''), COALESCE(note,''), created_at
		FROM people`
	args := []any{}
	if strings.TrimSpace(search) != "" {
		query += ` WHERE name LIKE ?`
		args = append(args, "%"+strings.TrimSpace(search)+"%")
	}
	query += ` ORDER BY name LIMIT 200`

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Person{}
	for rows.Next() {
		var p Person
		if err := rows.Scan(&p.ID, &p.Name, &p.Phone, &p.Note, &p.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Service) CreatePerson(ctx context.Context, name, phone, note string) (Person, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Person{}, apperr.New("person_name_required", "person name is required")
	}
	var existing Person
	err := s.db.QueryRowContext(ctx, `SELECT id, name, COALESCE(phone,''), COALESCE(note,''), created_at
		FROM people WHERE name = ? COLLATE NOCASE`, name).
		Scan(&existing.ID, &existing.Name, &existing.Phone, &existing.Note, &existing.CreatedAt)
	if err == nil {
		return existing, nil
	}
	if err != sql.ErrNoRows {
		return Person{}, err
	}
	id := uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := s.db.ExecContext(ctx, `INSERT INTO people (id, name, phone, note, created_at)
		VALUES (?, ?, ?, ?, ?)`, id, name, nullIfEmpty(phone), nullIfEmpty(note), now); err != nil {
		return Person{}, err
	}
	return Person{ID: id, Name: name, Phone: strings.TrimSpace(phone), Note: strings.TrimSpace(note), CreatedAt: now}, nil
}

// Create records the loan and its opening ledger entry in one transaction.
func (s *Service) Create(ctx context.Context, in Input) (Loan, error) {
	in.Direction = strings.TrimSpace(in.Direction)
	in.PersonName = strings.TrimSpace(in.PersonName)
	if err := validateLoanInput(in); err != nil {
		return Loan{}, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Loan{}, err
	}
	defer tx.Rollback()

	personID, err := resolvePerson(ctx, tx, in.PersonID, in.PersonName, in.Phone)
	if err != nil {
		return Loan{}, err
	}

	id := uuid.NewString()
	txID := uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339)
	kind := "loan_out"
	if in.Direction == "payable" {
		kind = "loan_in"
	}

	if _, err := tx.ExecContext(ctx, `INSERT INTO loans
		(id, person_id, direction, principal, date, account_id, due_date, status, note, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, 'active', ?, ?, ?)`,
		id, personID, in.Direction, in.Principal, in.Date, in.AccountID,
		nullIfEmpty(in.DueDate), nullIfEmpty(in.Note), now, now); err != nil {
		return Loan{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO transactions
		(id, kind, amount, date, account_id, person_id, loan_id, note, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		txID, kind, in.Principal, in.Date, in.AccountID, personID, id,
		nullIfEmpty(in.Note), now, now); err != nil {
		return Loan{}, err
	}
	if err := tx.Commit(); err != nil {
		return Loan{}, err
	}
	return s.GetLoan(ctx, id)
}

// Update edits a loan and its opening ledger entry in place. Repayments stay
// attached, and the outstanding balance is recomputed from the new principal.
func (s *Service) Update(ctx context.Context, id string, in Input) (Loan, error) {
	in.Direction = strings.TrimSpace(in.Direction)
	if err := validateLoanInput(in); err != nil {
		return Loan{}, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Loan{}, err
	}
	defer tx.Rollback()

	var currentDirection string
	var written sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT direction, written_off_at
		FROM loans WHERE id = ? AND deleted_at IS NULL`, id).
		Scan(&currentDirection, &written)
	if err == sql.ErrNoRows {
		return Loan{}, apperr.New("loan_not_found", "loan not found")
	}
	if err != nil {
		return Loan{}, err
	}

	var paid int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount),0) FROM loan_payments
		WHERE loan_id = ? AND deleted_at IS NULL`, id).Scan(&paid); err != nil {
		return Loan{}, err
	}
	if in.Principal < paid {
		return Loan{}, apperr.New("loan_amount_below_paid",
			"the amount cannot be less than ৳"+takaString(paid)+" already repaid")
	}
	if in.Direction != currentDirection && paid > 0 {
		return Loan{}, apperr.New("loan_direction_locked",
			"the type cannot change after a repayment has been recorded")
	}

	personID, err := resolvePerson(ctx, tx, in.PersonID, in.PersonName, in.Phone)
	if err != nil {
		return Loan{}, err
	}

	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.ExecContext(ctx, `UPDATE loans SET
		person_id = ?, direction = ?, principal = ?, date = ?, account_id = ?,
		due_date = ?, note = ?, updated_at = ?
		WHERE id = ?`,
		personID, in.Direction, in.Principal, in.Date, in.AccountID,
		nullIfEmpty(in.DueDate), nullIfEmpty(in.Note), now, id); err != nil {
		return Loan{}, err
	}

	kind := "loan_out"
	if in.Direction == "payable" {
		kind = "loan_in"
	}
	var principalTx string
	err = tx.QueryRowContext(ctx, `SELECT id FROM transactions
		WHERE loan_id = ? AND kind IN ('loan_out','loan_in') AND deleted_at IS NULL
		ORDER BY created_at LIMIT 1`, id).Scan(&principalTx)
	switch {
	case err == sql.ErrNoRows:
		// A loan imported from outside Daystack may not have an opening entry.
		principalTx = uuid.NewString()
		if _, err := tx.ExecContext(ctx, `INSERT INTO transactions
			(id, kind, amount, date, account_id, person_id, loan_id, note, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			principalTx, kind, in.Principal, in.Date, in.AccountID, personID, id,
			nullIfEmpty(in.Note), now, now); err != nil {
			return Loan{}, err
		}
	case err != nil:
		return Loan{}, err
	default:
		if _, err := tx.ExecContext(ctx, `UPDATE transactions SET
			kind = ?, amount = ?, date = ?, account_id = ?, person_id = ?, note = ?, updated_at = ?
			WHERE id = ?`,
			kind, in.Principal, in.Date, in.AccountID, personID, nullIfEmpty(in.Note), now,
			principalTx); err != nil {
			return Loan{}, err
		}
	}

	// Keep every repayment row pointing at the same person as the loan.
	if _, err := tx.ExecContext(ctx, `UPDATE transactions SET person_id = ?, updated_at = ?
		WHERE loan_id = ? AND id <> ? AND deleted_at IS NULL`, personID, now, id, principalTx); err != nil {
		return Loan{}, err
	}

	status := "active"
	if written.Valid && written.String != "" {
		status = "written_off"
	} else {
		switch {
		case paid >= in.Principal:
			status = "repaid"
		case in.DueDate != "" && in.DueDate < ledger.Today():
			status = "overdue"
		case paid > 0:
			status = "partial"
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE loans SET status = ?, updated_at = ? WHERE id = ?`,
		status, now, id); err != nil {
		return Loan{}, err
	}

	if err := tx.Commit(); err != nil {
		return Loan{}, err
	}
	return s.GetLoan(ctx, id)
}

func takaString(poisha int64) string {
	if poisha%100 == 0 {
		return strconv.FormatInt(poisha/100, 10)
	}
	return fmt.Sprintf("%d.%02d", poisha/100, poisha%100)
}

func validateLoanInput(in Input) error {
	if in.Direction != "receivable" && in.Direction != "payable" {
		return apperr.New("loan_direction_invalid", "loan direction must be receivable or payable")
	}
	if in.Principal <= 0 {
		return apperr.New("loan_amount_invalid", "loan amount must be positive")
	}
	if _, err := time.Parse("2006-01-02", in.Date); err != nil {
		return apperr.New("loan_date_invalid", "date must be YYYY-MM-DD")
	}
	if in.DueDate != "" {
		if _, err := time.Parse("2006-01-02", in.DueDate); err != nil {
			return apperr.New("loan_due_date_invalid", "due date must be YYYY-MM-DD")
		}
	}
	if strings.TrimSpace(in.AccountID) == "" {
		return apperr.New("account_required", "account is required")
	}
	return nil
}

// AddPayment records one repayment instalment and its ledger entry atomically.
func (s *Service) AddPayment(ctx context.Context, in PaymentInput) (Loan, error) {
	if in.Amount <= 0 {
		return Loan{}, apperr.New("loan_amount_invalid", "repayment must be positive")
	}
	if _, err := time.Parse("2006-01-02", in.Date); err != nil {
		return Loan{}, apperr.New("loan_date_invalid", "date must be YYYY-MM-DD")
	}
	if strings.TrimSpace(in.AccountID) == "" {
		return Loan{}, apperr.New("account_required", "account is required")
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Loan{}, err
	}
	defer tx.Rollback()

	var direction, personID, status string
	var principal int64
	var deleted, written sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT direction, person_id, principal, status, deleted_at, written_off_at
		FROM loans WHERE id = ?`, in.LoanID).
		Scan(&direction, &personID, &principal, &status, &deleted, &written)
	if err == sql.ErrNoRows {
		return Loan{}, apperr.New("loan_not_found", "loan not found")
	}
	if err != nil {
		return Loan{}, err
	}
	if deleted.Valid && deleted.String != "" {
		return Loan{}, apperr.New("loan_deleted", "this loan has been deleted")
	}
	if (written.Valid && written.String != "") || status == "written_off" {
		return Loan{}, apperr.New("loan_written_off", "this loan was written off")
	}

	var paid int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount),0) FROM loan_payments
		WHERE loan_id = ? AND deleted_at IS NULL`, in.LoanID).Scan(&paid); err != nil {
		return Loan{}, err
	}
	remaining := principal - paid
	if remaining <= 0 {
		return Loan{}, apperr.New("loan_repaid", "this loan is already repaid")
	}
	if in.Amount > remaining {
		return Loan{}, apperr.New("loan_overpayment", "repayment is more than the remaining amount")
	}

	now := time.Now().UTC().Format(time.RFC3339)
	paymentID := uuid.NewString()
	txID := uuid.NewString()
	kind := "loan_repayment_in"
	if direction == "payable" {
		kind = "loan_repayment_out"
	}

	if _, err := tx.ExecContext(ctx, `INSERT INTO transactions
		(id, kind, amount, date, account_id, person_id, loan_id, note, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		txID, kind, in.Amount, in.Date, in.AccountID, personID, in.LoanID,
		nullIfEmpty(in.Note), now, now); err != nil {
		return Loan{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO loan_payments
		(id, loan_id, amount, date, account_id, transaction_id, note, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		paymentID, in.LoanID, in.Amount, in.Date, in.AccountID, txID,
		nullIfEmpty(in.Note), now); err != nil {
		return Loan{}, err
	}

	newStatus := "partial"
	if paid+in.Amount >= principal {
		newStatus = "repaid"
	}
	if _, err := tx.ExecContext(ctx, `UPDATE loans SET status = ?, updated_at = ? WHERE id = ?`,
		newStatus, now, in.LoanID); err != nil {
		return Loan{}, err
	}
	if err := tx.Commit(); err != nil {
		return Loan{}, err
	}
	return s.GetLoan(ctx, in.LoanID)
}

// WriteOff stops expecting repayment without moving money.
func (s *Service) WriteOff(ctx context.Context, id, reason string) error {
	var principal, paid int64
	var deleted, written sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT principal, deleted_at, written_off_at,
		COALESCE((SELECT SUM(amount) FROM loan_payments WHERE loan_id = loans.id AND deleted_at IS NULL),0)
		FROM loans WHERE id = ?`, id).Scan(&principal, &deleted, &written, &paid)
	if err == sql.ErrNoRows {
		return apperr.New("loan_not_found", "loan not found")
	}
	if err != nil {
		return err
	}
	if deleted.Valid && deleted.String != "" {
		return apperr.New("loan_deleted", "this loan has been deleted")
	}
	if written.Valid && written.String != "" {
		return apperr.New("loan_written_off", "this loan was already written off")
	}
	if principal-paid <= 0 {
		return apperr.New("loan_repaid", "this loan is already repaid")
	}
	now := time.Now().UTC().Format(time.RFC3339)
	_, err = s.db.ExecContext(ctx, `UPDATE loans SET written_off_at = ?, status = 'written_off',
		write_off_reason = ?, updated_at = ? WHERE id = ?`,
		now, nullIfEmpty(reason), now, id)
	return err
}

// Delete soft-deletes the loan and hides its ledger entries and repayments.
func (s *Service) Delete(ctx context.Context, id string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var deleted sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT deleted_at FROM loans WHERE id = ?`, id).Scan(&deleted)
	if err == sql.ErrNoRows {
		return apperr.New("loan_not_found", "loan not found")
	}
	if err != nil {
		return err
	}
	if deleted.Valid && deleted.String != "" {
		return nil
	}

	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.ExecContext(ctx, `UPDATE loans SET deleted_at = ?, updated_at = ? WHERE id = ?`,
		now, now, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE loan_payments SET deleted_at = ?
		WHERE loan_id = ? AND deleted_at IS NULL`, now, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE transactions SET deleted_at = ?, updated_at = ?
		WHERE loan_id = ? AND deleted_at IS NULL`, now, now, id); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) List(ctx context.Context) ([]Loan, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT l.id, l.person_id, COALESCE(p.name,''), l.direction,
		l.principal, l.date, l.account_id, COALESCE(l.due_date,''), COALESCE(l.note,''),
		l.status, COALESCE(l.written_off_at,''), l.created_at,
		COALESCE((SELECT SUM(lp.amount) FROM loan_payments lp
			WHERE lp.loan_id = l.id AND lp.deleted_at IS NULL), 0)
		FROM loans l LEFT JOIN people p ON p.id = l.person_id
		WHERE l.deleted_at IS NULL
		ORDER BY l.date DESC, l.created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	today := ledger.Today()
	out := []Loan{}
	for rows.Next() {
		var l Loan
		var writtenOff string
		if err := rows.Scan(&l.ID, &l.PersonID, &l.PersonName, &l.Direction, &l.Principal,
			&l.Date, &l.AccountID, &l.DueDate, &l.Note, &l.Status, &writtenOff, &l.CreatedAt,
			&l.Paid); err != nil {
			return nil, err
		}
		l.Remaining = l.Principal - l.Paid
		if l.Remaining < 0 {
			l.Remaining = 0
		}
		switch {
		case writtenOff != "":
			l.Status = "written_off"
		case l.Remaining == 0:
			l.Status = "repaid"
		case l.DueDate != "" && l.DueDate < today:
			l.Status = "overdue"
		case l.Paid > 0:
			l.Status = "partial"
		default:
			l.Status = "active"
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *Service) Get(ctx context.Context, id string) (Detail, error) {
	loan, err := s.GetLoan(ctx, id)
	if err != nil {
		return Detail{}, err
	}
	out := Detail{Loan: loan}

	rows, err := s.db.QueryContext(ctx, `SELECT id, loan_id, amount, date, account_id,
		COALESCE(note,''), created_at FROM loan_payments
		WHERE loan_id = ? AND deleted_at IS NULL ORDER BY date, created_at`, id)
	if err != nil {
		return Detail{}, err
	}
	out.Payments = []Payment{}
	for rows.Next() {
		var p Payment
		if err := rows.Scan(&p.ID, &p.LoanID, &p.Amount, &p.Date, &p.AccountID, &p.Note, &p.CreatedAt); err != nil {
			rows.Close()
			return Detail{}, err
		}
		out.Payments = append(out.Payments, p)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return Detail{}, err
	}
	rows.Close()

	instRows, err := s.db.QueryContext(ctx, `SELECT id, loan_id, seq, due_date, amount
		FROM loan_installments WHERE loan_id = ? ORDER BY seq`, id)
	if err != nil {
		return Detail{}, err
	}
	defer instRows.Close()
	out.Installments = []Installment{}
	for instRows.Next() {
		var i Installment
		if err := instRows.Scan(&i.ID, &i.LoanID, &i.Seq, &i.DueDate, &i.Amount); err != nil {
			return Detail{}, err
		}
		out.Installments = append(out.Installments, i)
	}
	return out, instRows.Err()
}

func (s *Service) GetLoan(ctx context.Context, id string) (Loan, error) {
	var l Loan
	var writtenOff string
	err := s.db.QueryRowContext(ctx, `SELECT l.id, l.person_id, COALESCE(p.name,''), l.direction,
		l.principal, l.date, l.account_id, COALESCE(l.due_date,''), COALESCE(l.note,''),
		l.status, COALESCE(l.written_off_at,''), l.created_at,
		COALESCE((SELECT SUM(lp.amount) FROM loan_payments lp
			WHERE lp.loan_id = l.id AND lp.deleted_at IS NULL), 0)
		FROM loans l LEFT JOIN people p ON p.id = l.person_id
		WHERE l.id = ? AND l.deleted_at IS NULL`, id).
		Scan(&l.ID, &l.PersonID, &l.PersonName, &l.Direction, &l.Principal, &l.Date,
			&l.AccountID, &l.DueDate, &l.Note, &l.Status, &writtenOff, &l.CreatedAt, &l.Paid)
	if err == sql.ErrNoRows {
		return Loan{}, apperr.New("loan_not_found", "loan not found")
	}
	if err != nil {
		return Loan{}, err
	}
	l.Remaining = l.Principal - l.Paid
	if l.Remaining < 0 {
		l.Remaining = 0
	}
	today := ledger.Today()
	switch {
	case writtenOff != "":
		l.Status = "written_off"
	case l.Remaining == 0:
		l.Status = "repaid"
	case l.DueDate != "" && l.DueDate < today:
		l.Status = "overdue"
	case l.Paid > 0:
		l.Status = "partial"
	default:
		l.Status = "active"
	}
	return l, nil
}

func resolvePerson(ctx context.Context, tx *sql.Tx, personID, name, phone string) (string, error) {
	if strings.TrimSpace(personID) != "" {
		var id string
		err := tx.QueryRowContext(ctx, `SELECT id FROM people WHERE id = ?`, personID).Scan(&id)
		if err == sql.ErrNoRows {
			return "", apperr.New("person_not_found", "person not found")
		}
		return id, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return "", apperr.New("person_name_required", "choose a person or enter a name")
	}
	var id string
	err := tx.QueryRowContext(ctx, `SELECT id FROM people WHERE name = ? COLLATE NOCASE`, name).Scan(&id)
	if err == nil {
		return id, nil
	}
	if err != sql.ErrNoRows {
		return "", err
	}
	id = uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.ExecContext(ctx, `INSERT INTO people (id, name, phone, created_at)
		VALUES (?, ?, ?, ?)`, id, name, nullIfEmpty(phone), now); err != nil {
		return "", err
	}
	return id, nil
}

func nullIfEmpty(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}
