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

func TestBudgetMeasuresCurrentMonth(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()

	acc, err := accounts.New(st.DB).Create(ctx, accounts.Input{Name: "Cash", Type: "cash"})
	if err != nil {
		t.Fatal(err)
	}
	ledgerSvc := ledger.New(st.DB)
	now := time.Now()
	currentMonth := time.Date(now.Year(), now.Month(), 10, 0, 0, 0, 0, time.Local)
	previousMonth := time.Date(now.Year(), now.Month(), 10, 0, 0, 0, 0, time.Local).AddDate(0, -1, 0)
	start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local).AddDate(0, -3, 0)

	for _, amountDate := range []struct {
		amount int64
		date   string
	}{
		{100000, currentMonth.Format("2006-01-02")},
		{200000, previousMonth.Format("2006-01-02")},
	} {
		if _, err := ledgerSvc.Create(ctx, ledger.Input{
			Kind: "expense", Amount: amountDate.amount, Date: amountDate.date,
			AccountID: acc.ID, CategoryID: "cat-exp-grocery",
		}); err != nil {
			t.Fatal(err)
		}
	}

	svc := budgets.New(st.DB)
	created, err := svc.Create(ctx, budgets.Input{
		Name: "Groceries", CategoryID: "cat-exp-grocery", Period: "monthly",
		Limit: 1000000, StartDate: start.Format("2006-01-02"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.Spent != 100000 {
		t.Errorf("monthly spent = %d, want only current month 100000", created.Spent)
	}
	if created.PeriodStart != time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local).Format("2006-01-02") {
		t.Errorf("period start = %q", created.PeriodStart)
	}
}

func TestWeeklyBudgetMeasuresCurrentWeek(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()

	acc, err := accounts.New(st.DB).Create(ctx, accounts.Input{Name: "Cash", Type: "cash"})
	if err != nil {
		t.Fatal(err)
	}
	ledgerSvc := ledger.New(st.DB)
	today := time.Now()
	for _, amountDate := range []struct {
		amount int64
		date   string
	}{
		{50000, today.Format("2006-01-02")},
		{70000, today.AddDate(0, 0, -14).Format("2006-01-02")},
	} {
		if _, err := ledgerSvc.Create(ctx, ledger.Input{
			Kind: "expense", Amount: amountDate.amount, Date: amountDate.date,
			AccountID: acc.ID, CategoryID: "cat-exp-grocery",
		}); err != nil {
			t.Fatal(err)
		}
	}

	svc := budgets.New(st.DB)
	created, err := svc.Create(ctx, budgets.Input{
		Name: "Weekly groceries", CategoryID: "cat-exp-grocery", Period: "weekly",
		Limit: 100000, StartDate: today.AddDate(0, 0, -30).Format("2006-01-02"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.Spent != 50000 {
		t.Errorf("weekly spent = %d, want 50000", created.Spent)
	}
}

func TestBudgetUpdate(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()

	svc := budgets.New(st.DB)
	created, err := svc.Create(ctx, budgets.Input{
		Name: "Food", Period: "monthly", Limit: 500000,
		StartDate: time.Now().Format("2006-01-02"),
	})
	if err != nil {
		t.Fatal(err)
	}
	updated, err := svc.Update(ctx, created.ID, budgets.Input{
		Name: "Food and dining", Period: "monthly", Limit: 700000,
		StartDate: created.StartDate,
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "Food and dining" || updated.Limit != 700000 {
		t.Errorf("updated = %+v", updated)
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
