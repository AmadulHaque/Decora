package dbstudio_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"decora/internal/databases"
	"decora/internal/dbstudio"
	"decora/internal/store"
)

func setupSQLite(t *testing.T) (*dbstudio.Service, string, func()) {
	t.Helper()
	appStore, err := store.Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatalf("open app store: %v", err)
	}
	target := filepath.Join(t.TempDir(), "target.db")
	if err := os.WriteFile(target, []byte{}, 0o644); err != nil {
		t.Fatalf("create target db: %v", err)
	}
	record, err := databases.New(appStore.DB).Create(context.Background(), databases.Input{
		Name: "Target", Engine: "sqlite", FilePath: target,
	})
	if err != nil {
		t.Fatalf("create database record: %v", err)
	}
	svc := dbstudio.New(databases.New(appStore.DB), nil)
	return svc, record.ID, func() { _ = appStore.Close() }
}

func TestSQLiteInspectQueryAndCSV(t *testing.T) {
	svc, id, cleanup := setupSQLite(t)
	defer cleanup()
	ctx := context.Background()

	info, err := svc.Info(ctx, id)
	if err != nil {
		t.Fatalf("info: %v", err)
	}
	if info.Engine != "sqlite" || info.Schema != "main" || len(info.Schemas) != 1 {
		t.Errorf("info = %+v", info)
	}

	if err := svc.CreateTable(ctx, id, "", "main", "items", []dbstudio.ColumnInput{
		{Name: "id", Type: "INTEGER"},
		{Name: "name", Type: "TEXT"},
	}); err != nil {
		t.Fatalf("create table: %v", err)
	}

	inserted, err := svc.ImportCSV(ctx, id, "", "main", "items", "id,name\n1,Alpha\n2,বিটা\n3,\n")
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if inserted != 3 {
		t.Errorf("inserted = %d, want 3", inserted)
	}

	result, err := svc.Query(ctx, id, "", "main", "SELECT id, name, name IS NULL AS missing FROM items ORDER BY id")
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	if len(result.Rows) != 3 || result.Columns[1] != "name" {
		t.Fatalf("result = %+v", result)
	}
	if result.Rows[1][1] != "বিটা" {
		t.Errorf("bengali text = %v", result.Rows[1][1])
	}
	if result.Rows[2][1] != nil {
		t.Errorf("empty csv field should be NULL, got %v", result.Rows[2][1])
	}

	tableData, err := svc.TableData(ctx, id, "", "main", "items", 10)
	if err != nil {
		t.Fatalf("table data: %v", err)
	}
	if len(tableData.Rows) != 3 {
		t.Errorf("table rows = %d, want 3", len(tableData.Rows))
	}

	exported, err := svc.ExportCSV(ctx, id, "", "main", "items")
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	if !strings.HasPrefix(exported, "id,name\n") || !strings.Contains(exported, "Alpha") {
		t.Errorf("csv = %q", exported)
	}

	roles, err := svc.Roles(ctx, id, "")
	if err != nil {
		t.Fatalf("roles: %v", err)
	}
	if len(roles) != 0 {
		t.Errorf("sqlite roles = %v, want empty", roles)
	}
}

func TestSQLiteRejectsMissingFileAndUnsafeType(t *testing.T) {
	appStore, err := store.Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer appStore.Close()
	dbSvc := databases.New(appStore.DB)
	record, err := dbSvc.Create(context.Background(), databases.Input{
		Name: "Missing", Engine: "sqlite", FilePath: "/definitely/not/here.db",
	})
	if err != nil {
		t.Fatal(err)
	}
	svc := dbstudio.New(dbSvc, nil)
	if _, err := svc.Info(context.Background(), record.ID); err == nil {
		t.Error("expected missing sqlite file to fail")
	}

	target := filepath.Join(t.TempDir(), "target.db")
	if err := os.WriteFile(target, []byte{}, 0o644); err != nil {
		t.Fatal(err)
	}
	ok, err := dbSvc.Create(context.Background(), databases.Input{Name: "OK", Engine: "sqlite", FilePath: target})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.CreateTable(context.Background(), ok.ID, "", "main", "x", []dbstudio.ColumnInput{
		{Name: "a", Type: "TEXT); DROP TABLE x; --"},
	}); err == nil {
		t.Error("expected unsafe column type to be rejected")
	}
}

func TestReturnsRowsHeuristic(t *testing.T) {
	// Exercise through a query that should execute rather than return rows.
	svc, id, cleanup := setupSQLite(t)
	defer cleanup()
	res, err := svc.Query(context.Background(), id, "", "main", "CREATE TABLE notes (id INTEGER, body TEXT)")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if res.Message == "" {
		t.Error("expected a message for a non-row statement")
	}
	if _, err := svc.Query(context.Background(), id, "", "main", "SELECT * FROM notes"); err != nil {
		t.Fatalf("select: %v", err)
	}
}

func TestSQLiteReadOnlyQueryGuardAndRowCap(t *testing.T) {
	svc, id, cleanup := setupSQLite(t)
	defer cleanup()
	ctx := context.Background()
	if err := svc.CreateTable(ctx, id, "", "main", "items", []dbstudio.ColumnInput{
		{Name: "id", Type: "INTEGER"},
		{Name: "name", Type: "TEXT"},
	}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 250; i++ {
		if _, err := svc.Query(ctx, id, "", "main", fmt.Sprintf("INSERT INTO items (id, name) VALUES (%d, 'item')", i)); err != nil {
			t.Fatalf("insert %d: %v", i, err)
		}
	}
	result, err := svc.QueryReadOnly(ctx, id, "", "main", "SELECT id FROM items")
	if err != nil {
		t.Fatalf("read-only select: %v", err)
	}
	if len(result.Rows) != 200 {
		t.Errorf("read-only rows = %d, want hard cap %d", len(result.Rows), 200)
	}
	if !strings.Contains(result.Message, "limit 200") {
		t.Errorf("read-only message = %q, want limit marker", result.Message)
	}
	count, err := svc.QueryReadOnly(ctx, id, "", "main", "SELECT COUNT(*) FROM items")
	if err != nil || len(count.Rows) != 1 || count.Rows[0][0] != "250" {
		t.Errorf("read-only count = %+v err=%v", count, err)
	}
	if _, err := svc.QueryReadOnly(ctx, id, "", "main", "DELETE FROM items"); err == nil {
		t.Error("read-only query executed a DELETE")
	}
	if _, err := svc.QueryReadOnly(ctx, id, "", "main", "CREATE TABLE hacked (id INTEGER)"); err == nil {
		t.Error("read-only query executed a CREATE TABLE")
	}
}

func TestSQLiteTableSchemaUpdateInsertReadOnlyAndPagination(t *testing.T) {
	svc, id, cleanup := setupSQLite(t)
	defer cleanup()
	ctx := context.Background()
	if _, err := svc.Query(ctx, id, "", "main", `CREATE TABLE customers (id INTEGER PRIMARY KEY, name TEXT NOT NULL, note TEXT)`); err != nil {
		t.Fatal(err)
	}
	ts, err := svc.TableSchema(ctx, id, "", "main", "customers")
	if err != nil {
		t.Fatal(err)
	}
	if !ts.Editable || len(ts.PrimaryKey) != 1 || ts.PrimaryKey[0] != "id" || !ts.Columns[0].AutoIncrement {
		t.Fatalf("schema = %+v", ts)
	}
	in, err := svc.InsertRow(ctx, id, "", dbstudio.RowInsertInput{
		Schema: "main", Table: "customers",
		Values: []dbstudio.CellValue{{Column: "name", Value: strPtr("Alpha")}},
	})
	if err != nil || in.Affected != 1 {
		t.Fatalf("insert = %+v err=%v", in, err)
	}
	if _, err := svc.InsertRow(ctx, id, "", dbstudio.RowInsertInput{
		Schema: "main", Table: "customers", Values: []dbstudio.CellValue{{Column: "note", Value: strPtr("missing name")}},
	}); err == nil || !strings.Contains(err.Error(), "name") || !strings.Contains(err.Error(), "required") {
		t.Fatalf("expected required column error, got %v", err)
	}
	if _, err := svc.UpdateRow(ctx, id, "", dbstudio.RowUpdateInput{
		Schema: "main", Table: "customers",
		Identity: []dbstudio.CellValue{{Column: "id", Value: strPtr("1")}},
		Changes:  []dbstudio.CellValue{{Column: "name", Value: strPtr("O'Reilly; DROP TABLE customers")}},
	}); err != nil {
		t.Fatalf("update: %v", err)
	}
	if _, err := svc.UpdateRow(ctx, id, "", dbstudio.RowUpdateInput{
		Schema: "main", Table: "customers",
		Identity: []dbstudio.CellValue{{Column: "id", Value: strPtr("999")}},
		Changes:  []dbstudio.CellValue{{Column: "name", Value: strPtr("Ghost")}},
	}); err == nil || !strings.Contains(err.Error(), "Nothing was saved") {
		t.Fatalf("expected no-row error, got %v", err)
	}
	res, err := svc.TablePage(ctx, id, "", "main", "customers", 1, 0)
	if err != nil || len(res.Rows) != 1 || res.Rows[0][1] != "O'Reilly; DROP TABLE customers" {
		t.Fatalf("page = %+v err=%v", res, err)
	}
	for i := 0; i < 3; i++ {
		if _, err := svc.InsertRow(ctx, id, "", dbstudio.RowInsertInput{Schema: "main", Table: "customers", Values: []dbstudio.CellValue{{Column: "name", Value: strPtr(fmt.Sprintf("Row %d", i))}}}); err != nil {
			t.Fatal(err)
		}
	}
	page2, err := svc.TablePage(ctx, id, "", "main", "customers", 2, 2)
	if err != nil || len(page2.Rows) != 2 || page2.Message != "Rows 3–4" {
		t.Fatalf("page2 = %+v err=%v", page2, err)
	}

	// Table without primary key: edit and insert are blocked safely.
	if _, err := svc.Query(ctx, id, "", "main", `CREATE TABLE logs (message TEXT)`); err != nil {
		t.Fatal(err)
	}
	noPK, err := svc.TableSchema(ctx, id, "", "main", "logs")
	if err != nil || noPK.Editable {
		t.Fatalf("no-pk schema = %+v err=%v", noPK, err)
	}
	if _, err := svc.UpdateRow(ctx, id, "", dbstudio.RowUpdateInput{Schema: "main", Table: "logs", Changes: []dbstudio.CellValue{{Column: "message", Value: strPtr("x")}}}); err == nil || !strings.Contains(err.Error(), "primary key") {
		t.Fatalf("expected no-pk block, got %v", err)
	}

}

func TestReadOnlyConnectionRejectsWrites(t *testing.T) {
	appStore, err := store.Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer appStore.Close()
	target := filepath.Join(t.TempDir(), "target.db")
	if err := os.WriteFile(target, []byte{}, 0o644); err != nil {
		t.Fatal(err)
	}
	secrets := fakeDBSecrets{}
	dbSvc := databases.NewWithSecrets(appStore.DB, secrets)
	normal, err := dbSvc.Create(context.Background(), databases.Input{Name: "RW", Engine: "sqlite", FilePath: target})
	if err != nil {
		t.Fatal(err)
	}
	ro, err := dbSvc.Create(context.Background(), databases.Input{Name: "RO", Engine: "sqlite", FilePath: target, ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	svc := dbstudio.New(dbSvc, nil)
	ctx := context.Background()
	if _, err := svc.Query(ctx, normal.ID, "", "main", `CREATE TABLE t (id INTEGER PRIMARY KEY, name TEXT)`); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Query(ctx, normal.ID, "", "main", `INSERT INTO t (id,name) VALUES (1,'one')`); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateRow(ctx, ro.ID, "", dbstudio.RowUpdateInput{Schema: "main", Table: "t", Identity: []dbstudio.CellValue{{Column: "id", Value: strPtr("1")}}, Changes: []dbstudio.CellValue{{Column: "name", Value: strPtr("two")}}}); err == nil || !strings.Contains(strings.ToLower(err.Error()), "read-only") {
		t.Fatalf("expected read-only update rejection, got %v", err)
	}
	if _, err := svc.InsertRow(ctx, ro.ID, "", dbstudio.RowInsertInput{Schema: "main", Table: "t", Values: []dbstudio.CellValue{{Column: "name", Value: strPtr("two")}}}); err == nil || !strings.Contains(strings.ToLower(err.Error()), "read-only") {
		t.Fatalf("expected read-only insert rejection, got %v", err)
	}
	if _, err := svc.Query(ctx, ro.ID, "", "main", `UPDATE t SET name = 'x' WHERE id = 1`); err == nil || !strings.Contains(strings.ToLower(err.Error()), "read-only") {
		t.Fatalf("expected read-only SQL write rejection, got %v", err)
	}
	if res, err := svc.Query(ctx, ro.ID, "", "main", `SELECT name FROM t WHERE id = 1`); err != nil || len(res.Rows) != 1 || res.Rows[0][0] != "one" {
		t.Fatalf("read-only select = %+v err=%v", res, err)
	}
}

type fakeDBSecrets struct{}

func (fakeDBSecrets) Set(service, user, secret string) error   { return nil }
func (fakeDBSecrets) Get(service, user string) (string, error) { return "", nil }
func (fakeDBSecrets) Delete(service, user string) error        { return nil }

func TestTruthfulConnectionTests(t *testing.T) {
	svc, id, cleanup := setupSQLite(t)
	defer cleanup()
	ctx := context.Background()
	res, err := svc.TestConnection(ctx, id)
	if err != nil || !res.OK || !strings.Contains(res.Message, "SELECT 1") {
		t.Fatalf("sqlite test = %+v err=%v", res, err)
	}
	// Wrong host/port must fail with a plain message, never fake success.
	bad, err := svc.TestDraft(ctx, "", databases.Input{Name: "Bad", Engine: "postgresql", Host: "127.0.0.1", Port: 1, Username: "app", DatabaseName: "app"})
	if err == nil || bad.OK {
		t.Fatalf("expected failure for unreachable postgres, got %+v", bad)
	}
	if strings.Contains(err.Error(), "password") && !strings.Contains(err.Error(), "rejected") {
		t.Errorf("message leaked credential detail: %v", err)
	}
	if !strings.Contains(err.Error(), "Could not reach") && !strings.Contains(err.Error(), "timed out") {
		t.Errorf("message not plain/actionable: %v", err)
	}
	missing := filepath.Join(t.TempDir(), "missing.db")
	appStore, err := store.Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer appStore.Close()
	dbSvc := databases.NewWithSecrets(appStore.DB, fakeDBSecrets{})
	rec, err := dbSvc.Create(ctx, databases.Input{Name: "Missing", Engine: "sqlite", FilePath: missing})
	if err != nil {
		t.Fatal(err)
	}
	s2 := dbstudio.New(dbSvc, nil)
	if res, err := s2.TestConnection(ctx, rec.ID); err == nil || res.OK || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("missing sqlite test = %+v err=%v", res, err)
	}
}

func strPtr(s string) *string { return &s }
