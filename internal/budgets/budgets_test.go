package budgets_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"daystack/internal/accounts"
	"daystack/internal/budgets"
	"daystack/internal/ledger"
	"daystack/internal/store"
)

func TestBudgetProgress(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	ctx := context.Background()

	acc, err := accounts.New(st.DB).Create(ctx, accounts.Input{Name: "Cash", Type: "cash"})
	if err != nil {
		t.Fatal(err)
	}
	months := time.Now()
	start := time.Date(months.Year(), months.Month(), 1, 0, 0, 0, 0, time.Local)
	if _, err := ledger.New(st.DB).Create(ctx, ledger.Input{
		Kind: "expense", Amount: 640000, Date: time.Now().Format("2006-01-02"),
		AccountID: acc.ID, CategoryID: "cat-exp-grocery",
	}); err != nil {
		t.Fatal(err)
	}

	svc := budgets.New(st.DB)
	created, err := svc.Create(ctx, budgets.Input{
		Name: "Groceries", CategoryID: "cat-exp-grocery", Period: "monthly",
		Limit: 800000, StartDate: start.Format("2006-01-02"),
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.Spent != 640000 {
		t.Errorf("spent = %d, want 640000", created.Spent)
	}
	if created.Percent < 79.9 || created.Percent > 80.1 {
		t.Errorf("percent = %f, want 80", created.Percent)
	}
	if created.CategoryName == "" {
		t.Error("category name not joined")
	}

	list, err := svc.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("budgets = %d, want 1", len(list))
	}
	if err := svc.Delete(ctx, created.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := svc.List(ctx); len(list) != 0 {
		t.Errorf("soft-deleted budget still listed: %d", len(list))
	}
	if err := svc.Restore(ctx, created.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := svc.List(ctx); len(list) != 1 {
		t.Errorf("restored budget not listed: %d", len(list))
	}
}

func TestBudgetValidation(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	svc := budgets.New(st.DB)

	if _, err := svc.Create(context.Background(), budgets.Input{
		Name: "x", Period: "monthly", Limit: 0, StartDate: "2026-01-01",
	}); err == nil {
		t.Error("expected non-positive limit to fail")
	}
}
