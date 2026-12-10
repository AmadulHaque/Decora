package dbstudio

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"strings"
)

func (s *Service) ExportCSV(ctx context.Context, id, database, schema, table string) (string, error) {
	if strings.TrimSpace(table) == "" {
		return "", fmt.Errorf("no table selected")
	}
	h, err := s.open(ctx, id, database)
	if err != nil {
		return "", err
	}
	defer h.cleanup()
	if h.engine == "postgresql" && schema != "" {
		if _, err := h.db.ExecContext(ctx, "SET search_path TO "+quoteIdent(h.engine, schema)); err != nil {
			return "", err
		}
	}
	result, err := runStatement(ctx, h.db,
		"SELECT * FROM "+qualify(h.engine, schema, table)+" LIMIT 10000", 10000)
	if err != nil {
		return "", err
	}

	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)
	if err := writer.Write(result.Columns); err != nil {
		return "", err
	}
	for _, row := range result.Rows {
		record := make([]string, len(row))
		for i, value := range row {
			if value == nil {
				record[i] = ""
				continue
			}
			record[i] = fmt.Sprint(value)
		}
		if err := writer.Write(record); err != nil {
			return "", err
		}
	}
	writer.Flush()
	return buf.String(), writer.Error()
}

// ImportCSV inserts CSV rows into an existing table. The first row is used as
// the column list; empty fields become NULL.
func (s *Service) ImportCSV(ctx context.Context, id, database, schema, table, content string) (int, error) {
	if strings.TrimSpace(table) == "" {
		return 0, fmt.Errorf("no table selected")
	}
	content = strings.TrimPrefix(content, "\ufeff")
	reader := csv.NewReader(strings.NewReader(content))
	reader.FieldsPerRecord = -1
	records, err := reader.ReadAll()
	if err != nil {
		return 0, fmt.Errorf("read csv: %w", err)
	}
	if len(records) < 2 {
		return 0, fmt.Errorf("csv needs a header row and at least one data row")
	}
	headers := records[0]
	data := records[1:]
	if len(headers) == 0 {
		return 0, fmt.Errorf("csv header is empty")
	}
	if len(data) > 5000 {
		return 0, fmt.Errorf("csv has %d rows; the limit is 5000", len(data))
	}

	h, err := s.open(ctx, id, database)
	if err != nil {
		return 0, err
	}
	defer h.cleanup()
	if h.engine == "postgresql" && schema != "" {
		if _, err := h.db.ExecContext(ctx, "SET search_path TO "+quoteIdent(h.engine, schema)); err != nil {
			return 0, err
		}
	}

	quoted := make([]string, len(headers))
	for i, header := range headers {
		quoted[i] = quoteIdent(h.engine, strings.TrimSpace(header))
	}
	placeholders := make([]string, len(headers))
	for i := range headers {
		if h.engine == "postgresql" {
			placeholders[i] = fmt.Sprintf("$%d", i+1)
		} else {
			placeholders[i] = "?"
		}
	}
	statement := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)",
		qualify(h.engine, schema, table), strings.Join(quoted, ", "), strings.Join(placeholders, ", "))

	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	inserted := 0
	for index, row := range data {
		if len(row) != len(headers) {
			return 0, fmt.Errorf("row %d has %d fields, expected %d", index+2, len(row), len(headers))
		}
		values := make([]any, len(row))
		for i, field := range row {
			if field == "" {
				values[i] = nil
			} else {
				values[i] = field
			}
		}
		if _, err := tx.ExecContext(ctx, statement, values...); err != nil {
			return 0, fmt.Errorf("row %d: %w", index+2, err)
		}
		inserted++
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return inserted, nil
}
