package categories

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"daystack/internal/apperr"
)

type Category struct {
	ID                  string `json:"id"`
	Name                string `json:"name"`
	Kind                string `json:"kind"`
	Icon                string `json:"icon"`
	Color               string `json:"color"`
	IsSystem            bool   `json:"isSystem"`
	IsArchived          bool   `json:"isArchived"`
	SortOrder           int    `json:"sortOrder"`
	TransactionCount    int    `json:"transactionCount"`
	BudgetCount         int    `json:"budgetCount"`
	BillCount           int    `json:"billCount"`
	CanDelete           bool   `json:"canDelete"`
	DeleteBlockedReason string `json:"deleteBlockedReason,omitempty"`
}

type Input struct {
	Name  string `json:"name"`
	Kind  string `json:"kind"`
	Icon  string `json:"icon,omitempty"`
	Color string `json:"color,omitempty"`
}

type Service struct {
	db *sql.DB
}

func New(db *sql.DB) *Service { return &Service{db: db} }

const categoryColumns = `c.id, c.name, c.kind, COALESCE(c.icon,''), c.color,
	c.is_system, c.is_archived, c.sort_order,
	(SELECT COUNT(*) FROM transactions t WHERE t.category_id = c.id),
	(SELECT COUNT(*) FROM budgets b WHERE b.category_id = c.id),
	(SELECT COUNT(*) FROM bills b WHERE b.category_id = c.id)`

func scanCategory(row interface{ Scan(...any) error }) (Category, error) {
	var c Category
	var system, archived int
	if err := row.Scan(&c.ID, &c.Name, &c.Kind, &c.Icon, &c.Color, &system,
		&archived, &c.SortOrder, &c.TransactionCount, &c.BudgetCount, &c.BillCount); err != nil {
		return Category{}, err
	}
	c.IsSystem = system == 1
	c.IsArchived = archived == 1
	c.CanDelete, c.DeleteBlockedReason = deleteState(c)
	return c, nil
}

func deleteState(c Category) (bool, string) {
	parts := []string{}
	if c.TransactionCount > 0 {
		parts = append(parts, countLabel(c.TransactionCount, "transaction"))
	}
	if c.BudgetCount > 0 {
		parts = append(parts, countLabel(c.BudgetCount, "budget"))
	}
	if c.BillCount > 0 {
		parts = append(parts, countLabel(c.BillCount, "bill"))
	}
	if len(parts) == 0 {
		return true, ""
	}
	return false, strings.Join(parts, ", ") + " — cannot delete"
}

func countLabel(n int, noun string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", noun)
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

func (s *Service) List(ctx context.Context, kind string) ([]Category, error) {
	q := `SELECT ` + categoryColumns + `
	      FROM categories c WHERE c.is_archived = 0`
	args := []any{}
	if kind != "" {
		q += ` AND c.kind = ?`
		args = append(args, kind)
	}
	q += ` ORDER BY c.kind, c.sort_order, c.name`

	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Category{}
	for rows.Next() {
		c, err := scanCategory(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Service) Create(ctx context.Context, in Input) (Category, error) {
	if strings.TrimSpace(in.Name) == "" {
		return Category{}, apperr.New("category_name_required", "category name is required")
	}
	if in.Kind != "income" && in.Kind != "expense" && in.Kind != "transfer" {
		return Category{}, apperr.New("category_kind_invalid", "invalid category kind")
	}
	color := in.Color
	if color == "" {
		color = "#64748b"
	}
	id := uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := s.db.ExecContext(ctx, `INSERT INTO categories
		(id, name, kind, icon, color, is_system, is_archived, sort_order, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, 0, 0, 100, ?, ?)`,
		id, strings.TrimSpace(in.Name), in.Kind, nullIfEmpty(in.Icon), color, now, now)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return Category{}, apperr.New("category_duplicate", "category name already exists")
		}
		return Category{}, err
	}
	return s.get(ctx, id)
}

func (s *Service) SetArchived(ctx context.Context, id string, archived bool) error {
	flag := 0
	if archived {
		flag = 1
	}
	res, err := s.db.ExecContext(ctx, `UPDATE categories SET is_archived = ?, updated_at = ? WHERE id = ? AND is_system = 0`,
		flag, time.Now().UTC().Format(time.RFC3339), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return apperr.New("category_not_found", "category not found or is a system category")
	}
	return nil
}

func (s *Service) Delete(ctx context.Context, id string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var exists, transactions, budgets, bills int
	err = tx.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM categories WHERE id = ?),
		(SELECT COUNT(*) FROM transactions WHERE category_id = ?),
		(SELECT COUNT(*) FROM budgets WHERE category_id = ?),
		(SELECT COUNT(*) FROM bills WHERE category_id = ?)`,
		id, id, id, id).Scan(&exists, &transactions, &budgets, &bills)
	if err != nil {
		return err
	}
	if exists == 0 {
		return apperr.New("category_not_found", "category not found")
	}
	c := Category{TransactionCount: transactions, BudgetCount: budgets, BillCount: bills}
	if canDelete, reason := deleteState(c); !canDelete {
		return apperr.New("category_in_use", reason)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM categories WHERE id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) get(ctx context.Context, id string) (Category, error) {
	c, err := scanCategory(s.db.QueryRowContext(ctx, `SELECT `+categoryColumns+`
		FROM categories c WHERE c.id = ?`, id))
	if err == sql.ErrNoRows {
		return Category{}, apperr.New("category_not_found", "category not found")
	}
	return c, err
}

func nullIfEmpty(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}
