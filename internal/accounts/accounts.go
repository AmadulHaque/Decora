package accounts

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/google/uuid"

	"daystack/internal/apperr"
)

type Type string

const (
	Cash   Type = "cash"
	Mobile Type = "mobile"
	Bank   Type = "bank"
	Card   Type = "card"
	Other  Type = "other"
)

var validTypes = map[Type]bool{Cash: true, Mobile: true, Bank: true, Card: true, Other: true}

type Account struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Type           string `json:"type"`
	Provider       string `json:"provider,omitempty"`
	Identifier     string `json:"identifier,omitempty"`
	OpeningBalance int64  `json:"openingBalance"`
	Currency       string `json:"currency"`
	IsArchived     bool   `json:"isArchived"`
	SortOrder      int    `json:"sortOrder"`
	CreatedAt      string `json:"createdAt"`
	UpdatedAt      string `json:"updatedAt"`
}

type Input struct {
	Name           string `json:"name"`
	Type           string `json:"type"`
	Provider       string `json:"provider,omitempty"`
	Identifier     string `json:"identifier,omitempty"`
	OpeningBalance int64  `json:"openingBalance"`
	SortOrder      int    `json:"sortOrder"`
}

type Service struct {
	db *sql.DB
}

func New(db *sql.DB) *Service { return &Service{db: db} }

func (s *Service) List(ctx context.Context, includeArchived bool) ([]Account, error) {
	q := `SELECT id, name, type, COALESCE(provider,''), COALESCE(identifier,''),
	             opening_balance, currency, is_archived, sort_order, created_at, updated_at
	      FROM accounts`
	if !includeArchived {
		q += ` WHERE is_archived = 0`
	}
	q += ` ORDER BY sort_order, name`

	rows, err := s.db.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []Account{}
	for rows.Next() {
		var a Account
		var archived int
		if err := rows.Scan(&a.ID, &a.Name, &a.Type, &a.Provider, &a.Identifier,
			&a.OpeningBalance, &a.Currency, &archived, &a.SortOrder, &a.CreatedAt, &a.UpdatedAt); err != nil {
			return nil, err
		}
		a.IsArchived = archived == 1
		list = append(list, a)
	}
	return list, rows.Err()
}

func (s *Service) Get(ctx context.Context, id string) (Account, error) {
	var a Account
	var archived int
	err := s.db.QueryRowContext(ctx, `SELECT id, name, type, COALESCE(provider,''), COALESCE(identifier,''),
		opening_balance, currency, is_archived, sort_order, created_at, updated_at
		FROM accounts WHERE id = ?`, id).Scan(
		&a.ID, &a.Name, &a.Type, &a.Provider, &a.Identifier,
		&a.OpeningBalance, &a.Currency, &archived, &a.SortOrder, &a.CreatedAt, &a.UpdatedAt)
	if err == sql.ErrNoRows {
		return Account{}, apperr.New("account_not_found", "account not found")
	}
	if err != nil {
		return Account{}, err
	}
	a.IsArchived = archived == 1
	return a, nil
}

func (s *Service) Create(ctx context.Context, in Input) (Account, error) {
	if err := validate(in); err != nil {
		return Account{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	id := uuid.NewString()
	_, err := s.db.ExecContext(ctx, `INSERT INTO accounts
		(id, name, type, provider, identifier, opening_balance, currency, is_archived, sort_order, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, 'BDT', 0, ?, ?, ?)`,
		id, strings.TrimSpace(in.Name), in.Type, nullIfEmpty(in.Provider), nullIfEmpty(in.Identifier),
		in.OpeningBalance, in.SortOrder, now, now)
	if err != nil {
		return Account{}, err
	}
	return s.Get(ctx, id)
}

func (s *Service) Update(ctx context.Context, id string, in Input) (Account, error) {
	if err := validate(in); err != nil {
		return Account{}, err
	}
	res, err := s.db.ExecContext(ctx, `UPDATE accounts SET
		name = ?, type = ?, provider = ?, identifier = ?, opening_balance = ?, sort_order = ?, updated_at = ?
		WHERE id = ?`,
		strings.TrimSpace(in.Name), in.Type, nullIfEmpty(in.Provider), nullIfEmpty(in.Identifier),
		in.OpeningBalance, in.SortOrder, time.Now().UTC().Format(time.RFC3339), id)
	if err != nil {
		return Account{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Account{}, apperr.New("account_not_found", "account not found")
	}
	return s.Get(ctx, id)
}

// Delete removes an account only when nothing references it. An account that
// has ever been used in the ledger must be archived instead, so history is
// never silently destroyed.
func (s *Service) Delete(ctx context.Context, id string) error {
	var account int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM accounts WHERE id = ?`, id).
		Scan(&account); err != nil {
		return err
	}
	if account == 0 {
		return apperr.New("account_not_found", "account not found")
	}

	var used int
	err := s.db.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM transactions WHERE account_id = ? OR to_account_id = ?) +
		(SELECT COUNT(*) FROM loans WHERE account_id = ?) +
		(SELECT COUNT(*) FROM loan_payments WHERE account_id = ?)`,
		id, id, id, id).Scan(&used)
	if err != nil {
		return err
	}
	if used > 0 {
		return apperr.New("account_in_use",
			"this account has transactions and cannot be deleted — archive it instead")
	}

	if _, err := s.db.ExecContext(ctx, `DELETE FROM accounts WHERE id = ?`, id); err != nil {
		return err
	}
	return nil
}

func (s *Service) SetArchived(ctx context.Context, id string, archived bool) error {
	flag := 0
	if archived {
		flag = 1
	}
	res, err := s.db.ExecContext(ctx, `UPDATE accounts SET is_archived = ?, updated_at = ? WHERE id = ?`,
		flag, time.Now().UTC().Format(time.RFC3339), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return apperr.New("account_not_found", "account not found")
	}
	return nil
}

func validate(in Input) error {
	if strings.TrimSpace(in.Name) == "" {
		return apperr.New("account_name_required", "account name is required")
	}
	if !validTypes[Type(in.Type)] {
		return apperr.New("account_type_invalid", "invalid account type")
	}
	return nil
}

func nullIfEmpty(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}
