package finsync

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
	"time"
)

type entitySpec struct {
	name       string
	tab        string
	headers    []string
	selectByID string
	selectAll  string
}

var entitySpecs = []entitySpec{
	{
		name: "accounts",
		tab:  "accounts",
		headers: []string{
			"id", "updated_at", "deleted", "name", "type", "provider", "identifier",
			"opening_balance", "currency", "is_archived", "sort_order", "created_at",
		},
		selectByID: `SELECT id, updated_at, CASE WHEN is_archived = 1 THEN '1' ELSE '0' END,
			name, type, COALESCE(provider, ''), COALESCE(identifier, ''),
			CAST(opening_balance AS TEXT), currency,
			CASE WHEN is_archived = 1 THEN '1' ELSE '0' END,
			CAST(sort_order AS TEXT), created_at
			FROM accounts WHERE id = ?`,
		selectAll: `SELECT id, updated_at, CASE WHEN is_archived = 1 THEN '1' ELSE '0' END,
			name, type, COALESCE(provider, ''), COALESCE(identifier, ''),
			CAST(opening_balance AS TEXT), currency,
			CASE WHEN is_archived = 1 THEN '1' ELSE '0' END,
			CAST(sort_order AS TEXT), created_at
			FROM accounts ORDER BY sort_order, name`,
	},
	{
		name: "categories",
		tab:  "categories",
		headers: []string{
			"id", "updated_at", "deleted", "name", "kind", "icon", "color",
			"is_system", "is_archived", "sort_order", "created_at",
		},
		selectByID: `SELECT id, updated_at, CASE WHEN is_archived = 1 THEN '1' ELSE '0' END,
			name, kind, COALESCE(icon, ''), color, CAST(is_system AS TEXT),
			CAST(is_archived AS TEXT), CAST(sort_order AS TEXT), created_at
			FROM categories WHERE id = ?`,
		selectAll: `SELECT id, updated_at, CASE WHEN is_archived = 1 THEN '1' ELSE '0' END,
			name, kind, COALESCE(icon, ''), color, CAST(is_system AS TEXT),
			CAST(is_archived AS TEXT), CAST(sort_order AS TEXT), created_at
			FROM categories ORDER BY kind, sort_order, name`,
	},
	{
		name: "loans",
		tab:  "loans",
		headers: []string{
			"id", "updated_at", "deleted", "person_id", "person_name", "direction",
			"principal", "date", "account_id", "due_date", "status", "note",
			"written_off_at", "write_off_reason", "created_at",
		},
		selectByID: `SELECT l.id, l.updated_at, CASE WHEN l.deleted_at IS NOT NULL THEN '1' ELSE '0' END,
			l.person_id, COALESCE(p.name, ''), l.direction, CAST(l.principal AS TEXT),
			l.date, l.account_id, COALESCE(l.due_date, ''), l.status, COALESCE(l.note, ''),
			COALESCE(l.written_off_at, ''), COALESCE(l.write_off_reason, ''), l.created_at
			FROM loans l LEFT JOIN people p ON p.id = l.person_id WHERE l.id = ?`,
		selectAll: `SELECT l.id, l.updated_at, CASE WHEN l.deleted_at IS NOT NULL THEN '1' ELSE '0' END,
			l.person_id, COALESCE(p.name, ''), l.direction, CAST(l.principal AS TEXT),
			l.date, l.account_id, COALESCE(l.due_date, ''), l.status, COALESCE(l.note, ''),
			COALESCE(l.written_off_at, ''), COALESCE(l.write_off_reason, ''), l.created_at
			FROM loans l LEFT JOIN people p ON p.id = l.person_id
			ORDER BY l.date, l.created_at`,
	},
	{
		name: "bills",
		tab:  "bills",
		headers: []string{
			"id", "updated_at", "deleted", "name", "amount", "account_id",
			"category_id", "recurrence", "due_day", "due_date", "reminder_days_before",
			"is_active", "last_paid_at", "created_at",
		},
		selectByID: `SELECT id, updated_at, CASE WHEN is_active = 1 THEN '0' ELSE '1' END,
			name, CAST(amount AS TEXT), COALESCE(account_id, ''), COALESCE(category_id, ''),
			recurrence, COALESCE(CAST(due_day AS TEXT), ''), COALESCE(due_date, ''),
			CAST(reminder_days_before AS TEXT), CAST(is_active AS TEXT),
			COALESCE(last_paid_at, ''), created_at
			FROM bills WHERE id = ?`,
		selectAll: `SELECT id, updated_at, CASE WHEN is_active = 1 THEN '0' ELSE '1' END,
			name, CAST(amount AS TEXT), COALESCE(account_id, ''), COALESCE(category_id, ''),
			recurrence, COALESCE(CAST(due_day AS TEXT), ''), COALESCE(due_date, ''),
			CAST(reminder_days_before AS TEXT), CAST(is_active AS TEXT),
			COALESCE(last_paid_at, ''), created_at
			FROM bills ORDER BY due_date, name`,
	},
	{
		name: "budgets",
		tab:  "budgets",
		headers: []string{
			"id", "updated_at", "deleted", "name", "category_id", "period",
			"limit_amount", "start_date", "end_date", "created_at",
		},
		selectByID: `SELECT id, updated_at, CASE WHEN is_active = 1 THEN '0' ELSE '1' END,
			name, COALESCE(category_id, ''), period, CAST(limit_amount AS TEXT),
			start_date, COALESCE(end_date, ''), created_at
			FROM budgets WHERE id = ?`,
		selectAll: `SELECT id, updated_at, CASE WHEN is_active = 1 THEN '0' ELSE '1' END,
			name, COALESCE(category_id, ''), period, CAST(limit_amount AS TEXT),
			start_date, COALESCE(end_date, ''), created_at
			FROM budgets ORDER BY start_date, name`,
	},
	{
		name: "goals",
		tab:  "goals",
		headers: []string{
			"id", "updated_at", "deleted", "name", "target_amount", "target_date",
			"account_id", "monthly_contribution", "is_archived", "created_at",
		},
		selectByID: `SELECT id, updated_at, CASE WHEN is_archived = 1 THEN '1' ELSE '0' END,
			name, CAST(target_amount AS TEXT), COALESCE(target_date, ''), COALESCE(account_id, ''),
			COALESCE(CAST(monthly_contribution AS TEXT), ''), CAST(is_archived AS TEXT), created_at
			FROM goals WHERE id = ?`,
		selectAll: `SELECT id, updated_at, CASE WHEN is_archived = 1 THEN '1' ELSE '0' END,
			name, CAST(target_amount AS TEXT), COALESCE(target_date, ''), COALESCE(account_id, ''),
			COALESCE(CAST(monthly_contribution AS TEXT), ''), CAST(is_archived AS TEXT), created_at
			FROM goals ORDER BY name`,
	},
	{
		name: "transactions",
		tab:  "transactions",
		headers: []string{
			"id", "updated_at", "deleted", "kind", "direction", "amount", "date",
			"account_id", "to_account_id", "category_id", "person_id", "loan_id",
			"bill_id", "note", "created_at",
		},
		selectByID: `SELECT id, updated_at, CASE WHEN deleted_at IS NOT NULL THEN '1' ELSE '0' END,
			kind, COALESCE(direction, ''), CAST(amount AS TEXT), date, account_id,
			COALESCE(to_account_id, ''), COALESCE(category_id, ''), COALESCE(person_id, ''),
			COALESCE(loan_id, ''), COALESCE(bill_id, ''), COALESCE(note, ''), created_at
			FROM transactions WHERE id = ?`,
		selectAll: `SELECT id, updated_at, CASE WHEN deleted_at IS NOT NULL THEN '1' ELSE '0' END,
			kind, COALESCE(direction, ''), CAST(amount AS TEXT), date, account_id,
			COALESCE(to_account_id, ''), COALESCE(category_id, ''), COALESCE(person_id, ''),
			COALESCE(loan_id, ''), COALESCE(bill_id, ''), COALESCE(note, ''), created_at
			FROM transactions ORDER BY date, created_at`,
	},
}

func specFor(name string) (entitySpec, bool) {
	for _, spec := range entitySpecs {
		if spec.name == name {
			return spec, true
		}
	}
	return entitySpec{}, false
}

func allTabs() []string {
	tabs := make([]string, 0, len(entitySpecs)+1)
	for _, spec := range entitySpecs {
		tabs = append(tabs, spec.tab)
	}
	return append(tabs, SpreadsheetTabMeta)
}

func headersFor(tab string) ([]string, bool) {
	if tab == SpreadsheetTabMeta {
		return []string{"key", "value"}, true
	}
	if spec, ok := specFor(tab); ok {
		return spec.headers, true
	}
	return nil, false
}

func scanStringRow(rows *sql.Rows, count int) ([]string, error) {
	values := make([]string, count)
	pointers := make([]any, count)
	for i := range values {
		pointers[i] = &values[i]
	}
	if err := rows.Scan(pointers...); err != nil {
		return nil, err
	}
	return values, nil
}

func readEntityRow(ctx context.Context, db *sql.DB, spec entitySpec, id string) ([]string, error) {
	rows, err := db.QueryContext(ctx, spec.selectByID, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	if !rows.Next() {
		return nil, rows.Err()
	}
	row, err := scanStringRow(rows, len(spec.headers))
	if err != nil {
		return nil, err
	}
	return row, rows.Err()
}

func readAllEntityRows(ctx context.Context, db *sql.DB, spec entitySpec) ([][]string, error) {
	rows, err := db.QueryContext(ctx, spec.selectAll)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := [][]string{}
	for rows.Next() {
		row, err := scanStringRow(rows, len(spec.headers))
		if err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func tombstoneRow(spec entitySpec, id, updatedAt string) []string {
	row := make([]string, len(spec.headers))
	row[0] = id
	row[1] = updatedAt
	row[2] = "1"
	return row
}

func headerMatches(row []string, headers []string) bool {
	if len(row) < len(headers) {
		return false
	}
	for i := range headers {
		if strings.TrimSpace(row[i]) != headers[i] {
			return false
		}
	}
	return true
}

func rowUpdatedAt(row []string) string {
	if len(row) < 2 {
		return ""
	}
	return strings.TrimSpace(row[1])
}

func rowDeleted(row []string) bool {
	return len(row) >= 3 && (strings.TrimSpace(row[2]) == "1" || strings.EqualFold(strings.TrimSpace(row[2]), "true"))
}

func isNewer(candidate, current string) bool {
	candidate = strings.TrimSpace(candidate)
	current = strings.TrimSpace(current)
	if candidate == "" {
		return false
	}
	if current == "" {
		return true
	}
	candidateTime, candidateErr := time.Parse(time.RFC3339, candidate)
	currentTime, currentErr := time.Parse(time.RFC3339, current)
	if candidateErr == nil && currentErr == nil {
		return candidateTime.After(currentTime)
	}
	return candidate > current
}

func columnLetter(count int) string {
	if count < 1 {
		return "A"
	}
	letters := ""
	for count > 0 {
		count--
		letters = string(rune('A'+count%26)) + letters
		count /= 26
	}
	return letters
}

func parseInt(value string) int64 {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return 0
	}
	return parsed
}

func parseBool(value string) bool {
	value = strings.TrimSpace(value)
	return value == "1" || strings.EqualFold(value, "true")
}

func trimmed(value string) string {
	return strings.TrimSpace(value)
}
