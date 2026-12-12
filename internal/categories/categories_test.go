package categories_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"daystack/internal/accounts"
	"daystack/internal/categories"
	"daystack/internal/ledger"
	"daystack/internal/store"
)

func setup(t *testing.T) (*store.Store, *categories.Service, *ledger.Service, string) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	account, err := accounts.New(st.DB).Create(context.Background(), accounts.Input{
		Name: "Cash", Type: "cash", OpeningBalance: 100000,
	})
	if err != nil {
		t.Fatalf("create account: %v", err)
	}
	return st, categories.New(st.DB), ledger.New(st.DB), account.ID
}

func findCategory(t *testing.T, svc *categories.Service, id string) categories.Category {
	t.Helper()
	list, err := svc.List(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	for _, category := range list {
		if category.ID == id {
			return category
		}
	}
	t.Fatalf("category %s not found", id)
	return categories.Category{}
}

func TestDeleteCategoryRulesAndCounts(t *testing.T) {
	st, svc, ledgerSvc, accountID := setup(t)
	ctx := context.Background()

	empty, err := svc.Create(ctx, categories.Input{Name: "Empty", Kind: "expense"})
	if err != nil {
		t.Fatal(err)
	}
	used, err := svc.Create(ctx, categories.Input{Name: "Used", Kind: "expense"})
	if err != nil {
		t.Fatal(err)
	}
	if got := findCategory(t, svc, empty.ID); got.TransactionCount != 0 || !got.CanDelete {
		t.Errorf("empty category usage = %+v", got)
	}

	tx, err := ledgerSvc.Create(ctx, ledger.Input{
		Kind: "expense", Amount: 1234, Date: "2026-12-01",
		AccountID: accountID, CategoryID: used.ID, Note: "coffee",
	})
	if err != nil {
		t.Fatal(err)
	}
	got := findCategory(t, svc, used.ID)
	if got.TransactionCount != 1 || got.CanDelete || !strings.Contains(got.DeleteBlockedReason, "1 transaction") {
		t.Errorf("used category usage = %+v", got)
	}

	if err := svc.Delete(ctx, used.ID); err == nil {
		t.Fatal("expected delete of category with a transaction to fail")
	}
	if err := svc.Delete(ctx, "missing"); err == nil {
		t.Fatal("expected delete of missing category to fail")
	}

	// Soft-deleted transactions still block because they can be restored.
	if err := ledgerSvc.Delete(ctx, tx.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(ctx, used.ID); err == nil {
		t.Fatal("expected delete to remain blocked by a trashed transaction")
	}
	if got := findCategory(t, svc, used.ID); got.TransactionCount != 1 {
		t.Errorf("trashed count = %d, want 1", got.TransactionCount)
	}

	if err := svc.Delete(ctx, empty.ID); err != nil {
		t.Fatalf("delete unused category: %v", err)
	}
	list, err := svc.List(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, category := range list {
		if category.ID == empty.ID {
			t.Fatal("deleted category is still listed")
		}
	}

	now := time.Now().UTC().Format(time.RFC3339)
	budgetCat, err := svc.Create(ctx, categories.Input{Name: "Budgeted", Kind: "expense"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.Exec(`INSERT INTO budgets
		(id, name, category_id, period, limit_amount, start_date, is_active, created_at, updated_at)
		VALUES ('budget-1', 'Food', ?, 'monthly', 500000, '2026-12-01', 1, ?, ?)`,
		budgetCat.ID, now, now); err != nil {
		t.Fatal(err)
	}
	got = findCategory(t, svc, budgetCat.ID)
	if got.BudgetCount != 1 || got.CanDelete || !strings.Contains(got.DeleteBlockedReason, "1 budget") {
		t.Errorf("budgeted category usage = %+v", got)
	}
	if err := svc.Delete(ctx, budgetCat.ID); err == nil || !strings.Contains(err.Error(), "budget") {
		t.Errorf("budget delete error = %v", err)
	}

	billCat, err := svc.Create(ctx, categories.Input{Name: "Billed", Kind: "expense"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.Exec(`INSERT INTO bills
		(id, name, amount, category_id, recurrence, due_date, created_at, updated_at)
		VALUES ('bill-1', 'Internet', 10000, ?, 'once', '2026-12-15', ?, ?)`,
		billCat.ID, now, now); err != nil {
		t.Fatal(err)
	}
	got = findCategory(t, svc, billCat.ID)
	if got.BillCount != 1 || got.CanDelete || !strings.Contains(got.DeleteBlockedReason, "1 bill") {
		t.Errorf("billed category usage = %+v", got)
	}
	if err := svc.Delete(ctx, billCat.ID); err == nil || !strings.Contains(err.Error(), "bill") {
		t.Errorf("bill delete error = %v", err)
	}
}
