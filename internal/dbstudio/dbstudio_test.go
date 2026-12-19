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
