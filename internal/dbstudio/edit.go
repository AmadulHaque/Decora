package dbstudio

import (
	"context"
	"database/sql"
	"decora/internal/databases"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

type ColumnMeta struct {
	Name          string `json:"name"`
	Type          string `json:"type"`
	Nullable      bool   `json:"nullable"`
	Default       string `json:"default,omitempty"`
	HasDefault    bool   `json:"hasDefault"`
	PrimaryKey    bool   `json:"primaryKey"`
	AutoIncrement bool   `json:"autoIncrement"`
}

type TableSchema struct {
	Schema     string       `json:"schema"`
	Table      string       `json:"table"`
	Columns    []ColumnMeta `json:"columns"`
	PrimaryKey []string     `json:"primaryKey"`
	Editable   bool         `json:"editable"`
	Reason     string       `json:"reason,omitempty"`
}

type CellValue struct {
	Column string  `json:"column"`
	Value  *string `json:"value"`
}

type RowUpdateInput struct {
	Schema   string      `json:"schema"`
	Table    string      `json:"table"`
	Identity []CellValue `json:"identity"`
	Changes  []CellValue `json:"changes"`
}

type RowInsertInput struct {
	Schema string      `json:"schema"`
	Table  string      `json:"table"`
	Values []CellValue `json:"values"`
}

type WriteResult struct {
	Affected int64  `json:"affected"`
	Message  string `json:"message"`
}

func (s *Service) TableSchema(ctx context.Context, id, database, schema, table string) (TableSchema, error) {
	if strings.TrimSpace(table) == "" {
		return TableSchema{}, fmt.Errorf("no table selected")
	}
	h, err := s.open(ctx, id, database)
	if err != nil {
		return TableSchema{}, err
	}
	defer h.cleanup()
	return introspectTable(ctx, h, schema, table)
}

func introspectTable(ctx context.Context, h *handle, schema, table string) (TableSchema, error) {
	if schema == "" {
		switch h.engine {
		case "sqlite":
			schema = "main"
		case "postgresql":
			schema = "public"
		case "mysql":
			schema = h.database
		}
	}
	out := TableSchema{Schema: schema, Table: table, Columns: []ColumnMeta{}, PrimaryKey: []string{}}
	switch h.engine {
	case "sqlite":
		rows, err := h.db.QueryContext(ctx, `PRAGMA table_info(`+quoteIdent(h.engine, table)+`)`)
		if err != nil {
			return out, friendlyConnectionError(err, databasesCredsForError(h))
		}
		defer rows.Close()
		type pkOrder struct {
			order int
			name  string
		}
		var pks []pkOrder
		for rows.Next() {
			var cid, notNull, pk int
			var name, typ string
			var dflt sql.NullString
			if err := rows.Scan(&cid, &name, &typ, &notNull, &dflt, &pk); err != nil {
				return out, err
			}
			col := ColumnMeta{Name: name, Type: typ, Nullable: notNull == 0, PrimaryKey: pk > 0,
				HasDefault: dflt.Valid, Default: dflt.String}
			if dflt.Valid {
				col.Default = dflt.String
			}
			if pk > 0 {
				col.Nullable = false
				pks = append(pks, pkOrder{pk, name})
				if strings.Contains(strings.ToUpper(typ), "INT") {
					col.AutoIncrement = pk == 1
				}
			}
			out.Columns = append(out.Columns, col)
		}
		if err := rows.Err(); err != nil {
			return out, err
		}
		sort.Slice(pks, func(i, j int) bool { return pks[i].order < pks[j].order })
		for _, pk := range pks {
			out.PrimaryKey = append(out.PrimaryKey, pk.name)
		}
	case "postgresql":
		rows, err := h.db.QueryContext(ctx, `SELECT column_name, data_type, is_nullable = 'YES',
			COALESCE(column_default,''), column_default IS NOT NULL
			FROM information_schema.columns
			WHERE table_schema = $1 AND table_name = $2 ORDER BY ordinal_position`, schema, table)
		if err != nil {
			return out, err
		}
		for rows.Next() {
			var col ColumnMeta
			var nullable int
			if err := rows.Scan(&col.Name, &col.Type, &nullable, &col.Default, &col.HasDefault); err != nil {
				rows.Close()
				return out, err
			}
			col.Nullable = nullable == 1
			col.AutoIncrement = strings.Contains(strings.ToLower(col.Default), "nextval(")
			out.Columns = append(out.Columns, col)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return out, err
		}
		rows.Close()
		pkRows, err := h.db.QueryContext(ctx, `SELECT kcu.column_name
			FROM information_schema.table_constraints tc
			JOIN information_schema.key_column_usage kcu
			  ON tc.constraint_name = kcu.constraint_name AND tc.table_schema = kcu.table_schema
			WHERE tc.constraint_type = 'PRIMARY KEY' AND tc.table_schema = $1 AND tc.table_name = $2
			ORDER BY kcu.ordinal_position`, schema, table)
		if err == nil {
			defer pkRows.Close()
			pkSet := map[string]bool{}
			for pkRows.Next() {
				var name string
				if err := pkRows.Scan(&name); err != nil {
					return out, err
				}
				out.PrimaryKey = append(out.PrimaryKey, name)
				pkSet[name] = true
			}
			for i := range out.Columns {
				if pkSet[out.Columns[i].Name] {
					out.Columns[i].PrimaryKey = true
					out.Columns[i].Nullable = false
				}
			}
		}
	case "mysql":
		rows, err := h.db.QueryContext(ctx, `SELECT column_name, column_type, is_nullable = 'YES',
			COALESCE(column_default,''), column_default IS NOT NULL, column_key, extra
			FROM information_schema.columns
			WHERE table_schema = ? AND table_name = ? ORDER BY ordinal_position`, schema, table)
		if err != nil {
			return out, err
		}
		defer rows.Close()
		for rows.Next() {
			var col ColumnMeta
			var nullable int
			var key, extra string
			if err := rows.Scan(&col.Name, &col.Type, &nullable, &col.Default, &col.HasDefault, &key, &extra); err != nil {
				return out, err
			}
			col.Nullable = nullable == 1
			col.PrimaryKey = key == "PRI"
			col.AutoIncrement = strings.Contains(strings.ToLower(extra), "auto_increment")
			if col.PrimaryKey {
				col.Nullable = false
				out.PrimaryKey = append(out.PrimaryKey, col.Name)
			}
			out.Columns = append(out.Columns, col)
		}
		if err := rows.Err(); err != nil {
			return out, err
		}
	default:
		return out, fmt.Errorf("unsupported database engine %q", h.engine)
	}
	if len(out.Columns) == 0 {
		return out, fmt.Errorf("Table “%s” was not found, or it has no columns.", table)
	}
	out.Editable = len(out.PrimaryKey) > 0
	if !out.Editable {
		out.Reason = "Editing is blocked because this table has no primary key. Add a primary key to edit or insert rows safely."
	}
	return out, nil
}

// databasesCredsForError is used only where an error needs classifying after
// the connection is already open.
func databasesCredsForError(h *handle) databases.Credentials {
	return databases.Credentials{Engine: h.engine, Host: "server", DatabaseName: h.database}
}

func (s *Service) TablePage(ctx context.Context, id, database, schema, table string, limit, offset int) (QueryResult, error) {
	if strings.TrimSpace(table) == "" {
		return QueryResult{}, fmt.Errorf("no table selected")
	}
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}
	h, err := s.open(ctx, id, database)
	if err != nil {
		return QueryResult{}, err
	}
	defer h.cleanup()
	order := ""
	if ts, err := introspectTable(ctx, h, schema, table); err == nil && len(ts.PrimaryKey) > 0 {
		parts := make([]string, 0, len(ts.PrimaryKey))
		for _, pk := range ts.PrimaryKey {
			parts = append(parts, quoteIdent(h.engine, pk))
		}
		order = " ORDER BY " + strings.Join(parts, ", ")
	}
	stmt := "SELECT * FROM " + qualify(h.engine, schema, table) + order +
		fmt.Sprintf(" LIMIT %d OFFSET %d", limit, offset)
	result, err := runQueryOn(ctx, h.db, stmt, limit)
	if err != nil {
		return result, friendlyConnectionError(err, databasesCredsForError(h))
	}
	if offset > 0 || len(result.Rows) == limit {
		result.Message = fmt.Sprintf("Rows %d–%d", offset+1, offset+len(result.Rows))
	}
	return result, nil
}

func columnMap(ts TableSchema) map[string]ColumnMeta {
	out := map[string]ColumnMeta{}
	for _, col := range ts.Columns {
		out[col.Name] = col
	}
	return out
}

func coerceCell(meta ColumnMeta, raw *string) (any, error) {
	if raw == nil {
		if !meta.Nullable {
			return nil, fmt.Errorf("Column “%s” cannot be NULL.", meta.Name)
		}
		return nil, nil
	}
	value := *raw
	t := strings.ToLower(strings.TrimSpace(meta.Type))
	switch {
	case t == "bool" || t == "boolean":
		lower := strings.ToLower(strings.TrimSpace(value))
		switch lower {
		case "true", "1", "yes", "on":
			return true, nil
		case "false", "0", "no", "off":
			return false, nil
		default:
			return nil, fmt.Errorf("Column “%s” needs true or false.", meta.Name)
		}
	case isIntType(t):
		n, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
		if err != nil {
			return nil, fmt.Errorf("Column “%s” needs a whole number.", meta.Name)
		}
		return n, nil
	case isFloatType(t):
		f, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		if err != nil {
			return nil, fmt.Errorf("Column “%s” needs a number.", meta.Name)
		}
		return f, nil
	default:
		return value, nil
	}
}

func isIntType(t string) bool {
	if strings.Contains(t, "point") || strings.Contains(t, "interval") {
		return false
	}
	for _, k := range []string{"int", "serial"} {
		if strings.Contains(t, k) {
			return true
		}
	}
	return false
}

func isFloatType(t string) bool {
	for _, k := range []string{"decimal", "numeric", "real", "double", "float", "money"} {
		if strings.Contains(t, k) {
			return true
		}
	}
	return false
}

func placeholder(engine string, n int) string {
	if engine == "postgresql" {
		return "$" + strconv.Itoa(n)
	}
	return "?"
}

func (s *Service) UpdateRow(ctx context.Context, id, database string, in RowUpdateInput) (WriteResult, error) {
	if strings.TrimSpace(in.Table) == "" {
		return WriteResult{}, fmt.Errorf("no table selected")
	}
	h, err := s.open(ctx, id, database)
	if err != nil {
		return WriteResult{}, err
	}
	defer h.cleanup()
	if h.readOnly {
		return WriteResult{}, fmt.Errorf("This connection is read-only. Editing and inserting are disabled.")
	}
	if len(in.Changes) == 0 {
		return WriteResult{}, fmt.Errorf("No changes to save.")
	}
	ts, err := introspectTable(ctx, h, in.Schema, in.Table)
	if err != nil {
		return WriteResult{}, err
	}
	if !ts.Editable {
		return WriteResult{}, fmt.Errorf("%s", ts.Reason)
	}
	cols := columnMap(ts)
	if len(in.Identity) != len(ts.PrimaryKey) {
		return WriteResult{}, fmt.Errorf("A stable primary-key identity is required to update this row. Nothing was saved.")
	}
	idValues := map[string]*string{}
	for _, cell := range in.Identity {
		idValues[cell.Column] = cell.Value
	}
	whereParts := make([]string, 0, len(ts.PrimaryKey))
	whereArgs := make([]any, 0, len(ts.PrimaryKey))
	argIndex := 1
	for _, pk := range ts.PrimaryKey {
		raw, ok := idValues[pk]
		if !ok || raw == nil {
			return WriteResult{}, fmt.Errorf("A stable primary-key value is required for “%s”. Nothing was saved.", pk)
		}
		meta := cols[pk]
		arg, err := coerceCell(meta, raw)
		if err != nil {
			return WriteResult{}, err
		}
		whereParts = append(whereParts, quoteIdent(h.engine, pk)+" = "+placeholder(h.engine, argIndex))
		whereArgs = append(whereArgs, arg)
		argIndex++
	}
	setParts := make([]string, 0, len(in.Changes))
	setArgs := make([]any, 0, len(in.Changes))
	seen := map[string]bool{}
	for _, change := range in.Changes {
		meta, ok := cols[change.Column]
		if !ok {
			return WriteResult{}, fmt.Errorf("Column “%s” does not exist in this table. Nothing was saved.", change.Column)
		}
		if seen[change.Column] {
			return WriteResult{}, fmt.Errorf("Column “%s” was changed more than once. Nothing was saved.", change.Column)
		}
		seen[change.Column] = true
		arg, err := coerceCell(meta, change.Value)
		if err != nil {
			return WriteResult{}, err
		}
		setParts = append(setParts, quoteIdent(h.engine, change.Column)+" = "+placeholder(h.engine, argIndex))
		setArgs = append(setArgs, arg)
		argIndex++
	}
	stmt := "UPDATE " + qualify(h.engine, in.Schema, in.Table) + " SET " + strings.Join(setParts, ", ") +
		" WHERE " + strings.Join(whereParts, " AND ")
	args := append(append([]any{}, setArgs...), whereArgs...)
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		return WriteResult{}, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, stmt, args...)
	if err != nil {
		return WriteResult{}, friendlyWriteError(err, cols, in.Changes)
	}
	affected, _ := res.RowsAffected()
	if affected != 1 {
		if err := tx.Rollback(); err != nil {
			return WriteResult{}, fmt.Errorf("No row was changed safely (expected 1 row, matched %d). Nothing was saved.", affected)
		}
		return WriteResult{}, fmt.Errorf("No row was changed safely (expected 1 row, matched %d). Nothing was saved.", affected)
	}
	if err := tx.Commit(); err != nil {
		return WriteResult{}, fmt.Errorf("Could not finish saving the change: %v. Nothing was saved.", err)
	}
	return WriteResult{Affected: affected, Message: fmt.Sprintf("Updated 1 row · %d column change%s", len(in.Changes), plural(len(in.Changes)))}, nil
}

func friendlyWriteError(err error, cols map[string]ColumnMeta, changes []CellValue) error {
	msg := strings.ToLower(err.Error())
	for _, change := range changes {
		if strings.Contains(msg, "not-null") || strings.Contains(msg, "null") && strings.Contains(msg, strings.ToLower(change.Column)) {
			return fmt.Errorf("Column “%s” cannot be NULL. Nothing was saved.", change.Column)
		}
	}
	if strings.Contains(msg, "unique") || strings.Contains(msg, "duplicate") {
		return fmt.Errorf("That value already exists in a column that must be unique. Nothing was saved.")
	}
	if strings.Contains(msg, "foreign key") {
		return fmt.Errorf("That value does not match a related record (foreign key check failed). Nothing was saved.")
	}
	if strings.Contains(msg, "invalid") || strings.Contains(msg, "syntax") || strings.Contains(msg, "type") {
		return fmt.Errorf("The database rejected the new value: %s Nothing was saved.", err.Error())
	}
	return fmt.Errorf("Could not save the change: %s Nothing was saved.", err.Error())
}

func (s *Service) InsertRow(ctx context.Context, id, database string, in RowInsertInput) (WriteResult, error) {
	if strings.TrimSpace(in.Table) == "" {
		return WriteResult{}, fmt.Errorf("no table selected")
	}
	h, err := s.open(ctx, id, database)
	if err != nil {
		return WriteResult{}, err
	}
	defer h.cleanup()
	if h.readOnly {
		return WriteResult{}, fmt.Errorf("This connection is read-only. Editing and inserting are disabled.")
	}
	ts, err := introspectTable(ctx, h, in.Schema, in.Table)
	if err != nil {
		return WriteResult{}, err
	}
	cols := columnMap(ts)
	seen := map[string]*string{}
	for _, cell := range in.Values {
		if _, ok := cols[cell.Column]; !ok {
			return WriteResult{}, fmt.Errorf("Column “%s” does not exist in this table. Nothing was saved.", cell.Column)
		}
		if _, dup := seen[cell.Column]; dup {
			return WriteResult{}, fmt.Errorf("Column “%s” was supplied more than once. Nothing was saved.", cell.Column)
		}
		seen[cell.Column] = cell.Value
	}
	for _, col := range ts.Columns {
		raw, supplied := seen[col.Name]
		if !supplied {
			if !col.Nullable && !col.HasDefault && !col.AutoIncrement {
				return WriteResult{}, fmt.Errorf("Column “%s” is required. Enter a value before inserting.", col.Name)
			}
			continue
		}
		if raw == nil && !col.Nullable {
			return WriteResult{}, fmt.Errorf("Column “%s” cannot be NULL.", col.Name)
		}
	}
	names := make([]string, 0, len(in.Values))
	args := make([]any, 0, len(in.Values))
	for _, cell := range in.Values {
		meta := cols[cell.Column]
		arg, err := coerceCell(meta, cell.Value)
		if err != nil {
			return WriteResult{}, err
		}
		names = append(names, quoteIdent(h.engine, cell.Column))
		args = append(args, arg)
	}
	var stmt string
	if len(names) == 0 {
		if h.engine == "mysql" {
			stmt = "INSERT INTO " + qualify(h.engine, in.Schema, in.Table) + " () VALUES ()"
		} else {
			stmt = "INSERT INTO " + qualify(h.engine, in.Schema, in.Table) + " DEFAULT VALUES"
		}
	} else {
		phs := make([]string, len(names))
		for i := range names {
			phs[i] = placeholder(h.engine, i+1)
		}
		stmt = "INSERT INTO " + qualify(h.engine, in.Schema, in.Table) + " (" + strings.Join(names, ", ") + ") VALUES (" + strings.Join(phs, ", ") + ")"
	}
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		return WriteResult{}, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, stmt, args...)
	if err != nil {
		return WriteResult{}, friendlyWriteError(err, cols, in.Values)
	}
	affected, _ := res.RowsAffected()
	if affected != 1 {
		return WriteResult{}, fmt.Errorf("Could not insert the row safely (expected 1 row, inserted %d). Nothing was saved.", affected)
	}
	if err := tx.Commit(); err != nil {
		return WriteResult{}, fmt.Errorf("Could not finish inserting the row: %v. Nothing was saved.", err)
	}
	return WriteResult{Affected: affected, Message: "Inserted 1 row"}, nil
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// keep time import used by interface expectations
var _ = time.Now
