package dbstudio

import (
	"context"
	"fmt"
	"strings"
)

func (s *Service) Info(ctx context.Context, id string) (Info, error) {
	h, err := s.open(ctx, id, "")
	if err != nil {
		return Info{}, err
	}
	defer h.cleanup()

	info := Info{Engine: h.engine, Database: h.database}
	info.Databases, err = listDatabases(ctx, h)
	if err != nil {
		return Info{}, err
	}
	info.Schemas, err = listSchemas(ctx, h, h.database)
	if err != nil {
		return Info{}, err
	}
	info.Schema = defaultSchema(h, info.Schemas)
	info.Tables, err = listTables(ctx, h, info.Schema)
	if err != nil {
		return Info{}, err
	}
	return info, nil
}

func (s *Service) Schemas(ctx context.Context, id, database string) ([]string, error) {
	h, err := s.open(ctx, id, database)
	if err != nil {
		return nil, err
	}
	defer h.cleanup()
	return listSchemas(ctx, h, h.database)
}

func (s *Service) Tables(ctx context.Context, id, database, schema string) ([]TableInfo, error) {
	h, err := s.open(ctx, id, database)
	if err != nil {
		return nil, err
	}
	defer h.cleanup()
	return listTables(ctx, h, schema)
}

func (s *Service) Roles(ctx context.Context, id, database string) ([]string, error) {
	h, err := s.open(ctx, id, database)
	if err != nil {
		return nil, err
	}
	defer h.cleanup()

	rows := []string{}
	switch h.engine {
	case "postgresql":
		result, err := h.db.QueryContext(ctx, `SELECT rolname FROM pg_roles WHERE rolname NOT LIKE 'pg_%' ORDER BY rolname`)
		if err != nil {
			return nil, err
		}
		defer result.Close()
		for result.Next() {
			var name string
			if err := result.Scan(&name); err != nil {
				return nil, err
			}
			rows = append(rows, name)
		}
		return rows, result.Err()
	case "mysql":
		result, err := h.db.QueryContext(ctx, `SELECT CONCAT(User, '@', Host) FROM mysql.user ORDER BY User, Host`)
		if err != nil {
			return nil, fmt.Errorf("list roles: %w", err)
		}
		defer result.Close()
		for result.Next() {
			var name string
			if err := result.Scan(&name); err != nil {
				return nil, err
			}
			rows = append(rows, name)
		}
		return rows, result.Err()
	default:
		return rows, nil
	}
}

func listDatabases(ctx context.Context, h *handle) ([]string, error) {
	out := []string{}
	switch h.engine {
	case "postgresql":
		rows, err := h.db.QueryContext(ctx, `SELECT datname FROM pg_database WHERE datistemplate = false ORDER BY datname`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				return nil, err
			}
			out = append(out, name)
		}
		return out, rows.Err()
	case "mysql":
		rows, err := h.db.QueryContext(ctx, `SHOW DATABASES`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				return nil, err
			}
			switch name {
			case "information_schema", "mysql", "performance_schema", "sys":
				continue
			}
			out = append(out, name)
		}
		return out, rows.Err()
	default:
		return []string{"main"}, nil
	}
}

func listSchemas(ctx context.Context, h *handle, database string) ([]string, error) {
	switch h.engine {
	case "postgresql":
		out := []string{}
		rows, err := h.db.QueryContext(ctx, `SELECT schema_name FROM information_schema.schemata
			WHERE schema_name NOT IN ('pg_catalog','information_schema')
			  AND schema_name NOT LIKE 'pg_toast%'
			ORDER BY schema_name`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				return nil, err
			}
			out = append(out, name)
		}
		return out, rows.Err()
	case "mysql":
		return []string{database}, nil
	default:
		return []string{"main"}, nil
	}
}

func defaultSchema(h *handle, schemas []string) string {
	if h.engine == "mysql" {
		return h.database
	}
	if h.engine == "sqlite" {
		return "main"
	}
	for _, name := range schemas {
		if name == "public" {
			return name
		}
	}
	if len(schemas) > 0 {
		return schemas[0]
	}
	return ""
}

func listTables(ctx context.Context, h *handle, schema string) ([]TableInfo, error) {
	out := []TableInfo{}
	switch h.engine {
	case "postgresql":
		rows, err := h.db.QueryContext(ctx, `SELECT n.nspname, c.relname, GREATEST(c.reltuples, 0)::bigint
			FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
			WHERE c.relkind IN ('r','p','v','m') AND n.nspname = $1
			ORDER BY c.relname`, schema)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var table TableInfo
			if err := rows.Scan(&table.Schema, &table.Name, &table.Rows); err != nil {
				return nil, err
			}
			out = append(out, table)
		}
		return out, rows.Err()
	case "mysql":
		rows, err := h.db.QueryContext(ctx, `SELECT table_schema, table_name, COALESCE(table_rows, 0)
			FROM information_schema.tables
			WHERE table_schema = ? AND table_type IN ('BASE TABLE','VIEW')
			ORDER BY table_name`, schema)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var table TableInfo
			if err := rows.Scan(&table.Schema, &table.Name, &table.Rows); err != nil {
				return nil, err
			}
			out = append(out, table)
		}
		return out, rows.Err()
	default:
		rows, err := h.db.QueryContext(ctx, `SELECT name FROM sqlite_master
			WHERE type IN ('table','view') AND name NOT LIKE 'sqlite_%' ORDER BY name`)
		if err != nil {
			return nil, err
		}
		names := []string{}
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				rows.Close()
				return nil, err
			}
			names = append(names, name)
		}
		rows.Close()

		for _, name := range names {
			var count int64
			_ = h.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+quoteIdent(h.engine, name)).Scan(&count)
			out = append(out, TableInfo{Schema: schema, Name: name, Rows: count})
		}
		return out, nil
	}
}

// CreateTable builds a CREATE TABLE statement from validated identifiers and
// column types supplied by the user.
func (s *Service) CreateTable(ctx context.Context, id, database, schema, name string, columns []ColumnInput) error {
	if len(columns) == 0 {
		return fmt.Errorf("at least one column is required")
	}
	h, err := s.open(ctx, id, database)
	if err != nil {
		return err
	}
	defer h.cleanup()

	defs := make([]string, 0, len(columns))
	for _, column := range columns {
		if column.Name == "" || column.Type == "" {
			return fmt.Errorf("every column needs a name and type")
		}
		if !safeType(column.Type) {
			return fmt.Errorf("unsupported type %q", column.Type)
		}
		defs = append(defs, quoteIdent(h.engine, column.Name)+" "+column.Type)
	}
	stmt := "CREATE TABLE " + qualify(h.engine, schema, name) + " (" + strings.Join(defs, ", ") + ")"
	_, err = h.db.ExecContext(ctx, stmt)
	return err
}

func safeType(t string) bool {
	for _, r := range t {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') || r == ' ' || r == '(' || r == ')' || r == ',' || r == '_' {
			continue
		}
		return false
	}
	return true
}
