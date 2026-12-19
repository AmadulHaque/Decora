package dbstudio

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

const maxRows = 1000
const readOnlyMaxRows = 200
const readOnlyTimeout = 8 * time.Second

type queryExecutor interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// Query runs a user-supplied SQL statement against the saved connection.
func (s *Service) Query(ctx context.Context, id, database, schema, statement string) (QueryResult, error) {
	if strings.TrimSpace(statement) == "" {
		return QueryResult{}, fmt.Errorf("query is empty")
	}
	h, err := s.open(ctx, id, database)
	if err != nil {
		return QueryResult{}, err
	}
	defer h.cleanup()
	if h.readOnly && !isReadOnlyStatement(statement) {
		return QueryResult{}, fmt.Errorf("This connection is read-only. Only SELECT-style queries are allowed; editing and inserting are disabled.")
	}
	if h.engine == "postgresql" && schema != "" {
		if _, err := h.db.ExecContext(ctx, "SET search_path TO "+quoteIdent(h.engine, schema)); err != nil {
			return QueryResult{}, fmt.Errorf("set schema: %w", err)
		}
	}
	return runStatement(ctx, h.db, statement, maxRows)
}

// QueryReadOnly executes a read-only SQL statement inside a read-only
// transaction/session where supported, with a statement timeout and a hard
// row cap so an expensive query cannot stall production.
func (s *Service) QueryReadOnly(ctx context.Context, id, database, schema, statement string) (QueryResult, error) {
	if strings.TrimSpace(statement) == "" {
		return QueryResult{}, fmt.Errorf("query is empty")
	}
	qctx, cancel := context.WithTimeout(ctx, readOnlyTimeout)
	defer cancel()
	h, err := s.open(qctx, id, database)
	if err != nil {
		return QueryResult{}, err
	}
	defer h.cleanup()
	start := time.Now()
	switch h.engine {
	case "postgresql":
		tx, err := h.db.BeginTx(qctx, &sql.TxOptions{ReadOnly: true})
		if err != nil {
			return QueryResult{}, fmt.Errorf("start read-only transaction: %w", err)
		}
		defer tx.Rollback()
		if schema != "" {
			if _, err := tx.ExecContext(qctx, "SET LOCAL search_path TO "+quoteIdent(h.engine, schema)); err != nil {
				return QueryResult{}, fmt.Errorf("set schema: %w", err)
			}
		}
		_, _ = tx.ExecContext(qctx, "SET LOCAL statement_timeout = 8000")
		result, err := runQueryOn(qctx, tx, statement, readOnlyMaxRows)
		result.DurationMs = time.Since(start).Milliseconds()
		if err != nil {
			if qctx.Err() == context.DeadlineExceeded {
				return result, fmt.Errorf("query timed out after %s (read-only limit)", readOnlyTimeout)
			}
			return result, err
		}
		return result, nil
	case "mysql":
		tx, err := h.db.BeginTx(qctx, &sql.TxOptions{ReadOnly: true})
		if err != nil {
			return QueryResult{}, fmt.Errorf("start read-only transaction: %w", err)
		}
		defer tx.Rollback()
		_, _ = tx.ExecContext(qctx, "SET SESSION MAX_EXECUTION_TIME=8000")
		result, err := runQueryOn(qctx, tx, statement, readOnlyMaxRows)
		result.DurationMs = time.Since(start).Milliseconds()
		if err != nil {
			if qctx.Err() == context.DeadlineExceeded {
				return result, fmt.Errorf("query timed out after %s (read-only limit)", readOnlyTimeout)
			}
			return result, err
		}
		return result, nil
	case "sqlite":
		if _, err := h.db.ExecContext(qctx, "PRAGMA query_only = ON"); err != nil {
			return QueryResult{}, fmt.Errorf("enable sqlite read-only mode: %w", err)
		}
		result, err := runQueryOn(qctx, h.db, statement, readOnlyMaxRows)
		result.DurationMs = time.Since(start).Milliseconds()
		if err != nil {
			if qctx.Err() == context.DeadlineExceeded {
				return result, fmt.Errorf("query timed out after %s (read-only limit)", readOnlyTimeout)
			}
			return result, err
		}
		return result, nil
	default:
		return QueryResult{}, fmt.Errorf("read-only queries are not supported for engine %s", h.engine)
	}
}

// TableData returns a preview of a table.
func (s *Service) TableData(ctx context.Context, id, database, schema, table string, limit int) (QueryResult, error) {
	if strings.TrimSpace(table) == "" {
		return QueryResult{}, fmt.Errorf("no table selected")
	}
	if limit <= 0 || limit > 5000 {
		limit = 200
	}
	h, err := s.open(ctx, id, database)
	if err != nil {
		return QueryResult{}, err
	}
	defer h.cleanup()
	if h.engine == "postgresql" && schema != "" {
		if _, err := h.db.ExecContext(ctx, "SET search_path TO "+quoteIdent(h.engine, schema)); err != nil {
			return QueryResult{}, fmt.Errorf("set schema: %w", err)
		}
	}
	stmt := "SELECT * FROM " + qualify(h.engine, schema, table) + fmt.Sprintf(" LIMIT %d", limit)
	return runStatement(ctx, h.db, stmt, limit)
}

func runStatement(ctx context.Context, db *sql.DB, statement string, limit int) (QueryResult, error) {
	start := time.Now()
	if returnsRows(statement) {
		result, err := runQuery(ctx, db, statement, limit)
		result.DurationMs = time.Since(start).Milliseconds()
		return result, err
	}
	res, err := db.ExecContext(ctx, statement)
	if err != nil {
		return QueryResult{Columns: []string{}, Rows: [][]any{}, DurationMs: time.Since(start).Milliseconds()}, err
	}
	affected, _ := res.RowsAffected()
	return QueryResult{
		Columns:      []string{},
		Rows:         [][]any{},
		RowsAffected: affected,
		Message:      fmt.Sprintf("Query OK, %d rows affected", affected),
		DurationMs:   time.Since(start).Milliseconds(),
	}, nil
}

func runQuery(ctx context.Context, db *sql.DB, statement string, limit int) (QueryResult, error) {
	return runQueryOn(ctx, db, statement, limit)
}

func runQueryOn(ctx context.Context, db queryExecutor, statement string, limit int) (QueryResult, error) {
	rows, err := db.QueryContext(ctx, statement)
	if err != nil {
		return QueryResult{Columns: []string{}, Rows: [][]any{}}, err
	}
	defer rows.Close()

	columns, err := rows.Columns()
	if err != nil {
		return QueryResult{}, err
	}
	out := QueryResult{Columns: columns, Rows: [][]any{}}
	truncated := false
	for rows.Next() {
		if limit > 0 && len(out.Rows) >= limit {
			truncated = true
			break
		}
		values := make([]any, len(columns))
		pointers := make([]any, len(columns))
		for i := range values {
			pointers[i] = &values[i]
		}
		if err := rows.Scan(pointers...); err != nil {
			return out, err
		}
		row := make([]any, len(columns))
		for i, value := range values {
			switch v := value.(type) {
			case nil:
				row[i] = nil
			case []byte:
				row[i] = string(v)
			case time.Time:
				row[i] = v.Format(time.RFC3339)
			default:
				row[i] = fmt.Sprint(v)
			}
		}
		out.Rows = append(out.Rows, row)
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	out.Message = fmt.Sprintf("%d rows", len(out.Rows))
	if truncated {
		out.Message += fmt.Sprintf(" (limit %d)", limit)
	}
	return out, nil
}

func returnsRows(statement string) bool {
	upper := strings.ToUpper(strings.TrimSpace(statement))
	for _, prefix := range []string{"SELECT", "WITH", "SHOW", "DESCRIBE", "DESC", "EXPLAIN", "PRAGMA", "VALUES", "TABLE"} {
		if upper == prefix || strings.HasPrefix(upper, prefix+" ") || strings.HasPrefix(upper, prefix+"\n") {
			return true
		}
	}
	return false
}

func isReadOnlyStatement(statement string) bool {
	trimmed := strings.TrimSpace(statement)
	if trimmed == "" || strings.Contains(strings.TrimSuffix(trimmed, ";"), ";") {
		return false
	}
	upper := strings.ToUpper(trimmed)
	for _, prefix := range []string{"SELECT", "WITH", "SHOW", "DESCRIBE", "DESC", "EXPLAIN", "VALUES", "TABLE"} {
		if upper == prefix || strings.HasPrefix(upper, prefix+" ") || strings.HasPrefix(upper, prefix+"\n") || strings.HasPrefix(upper, prefix+"\t") {
			return true
		}
	}
	if strings.HasPrefix(upper, "PRAGMA ") {
		return !strings.Contains(trimmed, "=")
	}
	return false
}
