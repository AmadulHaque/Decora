package ledger_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"daystack/internal/accounts"
	"daystack/internal/ledger"
	"daystack/internal/store"
)

func setup(t *testing.T) (*store.Store, *ledger.Service, string, string) {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { s.Close() })

	acc := accounts.New(s.DB)
	cash, err := acc.Create(context.Background(), accounts.Input{
		Name: "নগদ", Type: "cash", OpeningBalance: 2000000, // ৳ 20,000
	})
	if err != nil {
		t.Fatalf("create cash: %v", err)
	}
	bank, err := acc.Create(context.Background(), accounts.Input{
		Name: "ব্যাংক", Type: "bank",
	})
	if err != nil {
		t.Fatalf("create bank: %v", err)
	}
	return s, ledger.New(s.DB), cash.ID, bank.ID
}

func TestIncomeExpenseAndSummary(t *testing.T) {
	_, svc, cash, _ := setup(t)
	ctx := context.Background()

	if _, err := svc.Create(ctx, ledger.Input{
		Kind: "expense", Amount: 45000, Date: "2026-12-05",
		AccountID: cash, CategoryID: "cat-exp-grocery", Note: "বাজারের মাছ",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, ledger.Input{
		Kind: "income", Amount: 6500000, Date: "2026-12-01",
		AccountID: cash, CategoryID: "cat-inc-salary",
	}); err != nil {
		t.Fatal(err)
	}

	balances, err := svc.Balances(ctx, "2026-12-31")
	if err != nil {
		t.Fatal(err)
	}
	want := int64(2000000 - 45000 + 6500000)
	if balances[cash] != want {
		t.Errorf("balance = %d, want %d", balances[cash], want)
	}

	summary, err := svc.MonthlySummary(ctx, 2026, time.December)
	if err != nil {
		t.Fatal(err)
	}
	if summary.Income != 6500000 || summary.Expense != 45000 || summary.Savings != 6455000 {
		t.Errorf("summary = %+v", summary)
	}
	if summary.SavingsRate <= 99 {
		t.Errorf("savings rate = %f", summary.SavingsRate)
	}
	if summary.ExpenseByCategory["cat-exp-grocery"] != 45000 {
		t.Errorf("category total = %d", summary.ExpenseByCategory["cat-exp-grocery"])
	}
}

func TestTransferKeepsTotalAndReports(t *testing.T) {
	_, svc, cash, bank := setup(t)
	ctx := context.Background()

	if _, err := svc.Create(ctx, ledger.Input{
		Kind: "transfer", Amount: 100000, Date: "2026-12-06",
		AccountID: bank, ToAccountID: cash, CategoryID: "cat-tr-own",
	}); err != nil {
		t.Fatal(err)
	}

	balances, _ := svc.Balances(ctx, "2026-12-31")
	if balances[cash] != 2100000 || balances[bank] != -100000 {
		t.Errorf("balances = %v", balances)
	}
	total := balances[cash] + balances[bank]
	if total != 2000000 {
		t.Errorf("total = %d, want 2000000", total)
	}

	summary, _ := svc.MonthlySummary(ctx, 2026, time.December)
	if summary.Income != 0 || summary.Expense != 0 {
		t.Errorf("transfer leaked into summary: %+v", summary)
	}
}

func TestTransferValidation(t *testing.T) {
	_, svc, cash, _ := setup(t)
	ctx := context.Background()

	_, err := svc.Create(ctx, ledger.Input{
		Kind: "transfer", Amount: 100, Date: "2026-12-06",
		AccountID: cash, ToAccountID: cash,
	})
	if err == nil {
		t.Fatal("expected same-account transfer to fail")
	}
}

func TestLoanOutIsNotAnExpense(t *testing.T) {
	s, svc, cash, _ := setup(t)
	ctx := context.Background()

	personID := uuid.NewString()
	loanID := uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := s.DB.Exec(`INSERT INTO people (id, name, created_at) VALUES (?, 'রফিক', ?)`, personID, now); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(`INSERT INTO loans (id, person_id, direction, principal, date, account_id, created_at, updated_at)
		VALUES (?, ?, 'receivable', 500000, '2026-12-05', ?, ?, ?)`, loanID, personID, cash, now, now); err != nil {
		t.Fatal(err)
	}

	if _, err := s.DB.Exec(`INSERT INTO transactions
		(id, kind, amount, date, account_id, person_id, loan_id, note, created_at, updated_at)
		VALUES (?, 'loan_out', 500000, '2026-12-05', ?, ?, ?, 'বন্ধুকে ধার', ?, ?)`,
		uuid.NewString(), cash, personID, loanID, now, now); err != nil {
		t.Fatal(err)
	}

	balances, _ := svc.Balances(ctx, "2026-12-31")
	if balances[cash] != 1500000 {
		t.Errorf("balance = %d, want 1500000", balances[cash])
	}

	summary, _ := svc.MonthlySummary(ctx, 2026, time.December)
	if summary.Expense != 0 || summary.Income != 0 {
		t.Errorf("loan leaked into summary: %+v", summary)
	}

	dash, err := svc.Dashboard(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if dash.Receivable != 500000 || dash.ReceivablePeople != 1 {
		t.Errorf("dashboard loans = %+v", dash)
	}
}

func TestAdjustmentDirection(t *testing.T) {
	_, svc, cash, _ := setup(t)
	ctx := context.Background()

	if _, err := svc.Create(ctx, ledger.Input{
		Kind: "adjustment", Direction: "out", Amount: 30000, Date: "2026-12-07",
		AccountID: cash, Note: "হিসাব মিলানো",
	}); err != nil {
		t.Fatal(err)
	}
	balances, _ := svc.Balances(ctx, "2026-12-31")
	if balances[cash] != 1970000 {
		t.Errorf("balance = %d", balances[cash])
	}

	summary, _ := svc.MonthlySummary(ctx, 2026, time.December)
	if summary.Expense != 0 {
		t.Errorf("adjustment leaked into expense: %d", summary.Expense)
	}
}

func TestSoftDeleteAndRestore(t *testing.T) {
	_, svc, cash, _ := setup(t)
	ctx := context.Background()

	tx, err := svc.Create(ctx, ledger.Input{
		Kind: "expense", Amount: 45000, Date: "2026-12-05",
		AccountID: cash, CategoryID: "cat-exp-grocery",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(ctx, tx.ID); err != nil {
		t.Fatal(err)
	}
	balances, _ := svc.Balances(ctx, "2026-12-31")
	if balances[cash] != 2000000 {
		t.Errorf("after delete balance = %d", balances[cash])
	}
	summary, _ := svc.MonthlySummary(ctx, 2026, time.December)
	if summary.Expense != 0 {
		t.Errorf("deleted expense still counted: %d", summary.Expense)
	}

	trash, err := svc.List(ctx, ledger.Filter{Trash: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(trash) != 1 {
		t.Fatalf("trash has %d rows", len(trash))
	}
	if err := svc.Restore(ctx, tx.ID); err != nil {
		t.Fatal(err)
	}
	balances, _ = svc.Balances(ctx, "2026-12-31")
	if balances[cash] != 1955000 {
		t.Errorf("after restore balance = %d", balances[cash])
	}
}

func TestFutureDatedTransactionIsExcluded(t *testing.T) {
	_, svc, cash, _ := setup(t)
	ctx := context.Background()

	if _, err := svc.Create(ctx, ledger.Input{
		Kind: "expense", Amount: 10000, Date: "2026-12-31",
		AccountID: cash, CategoryID: "cat-exp-other",
	}); err != nil {
		t.Fatal(err)
	}
	balances, _ := svc.Balances(ctx, "2026-12-10")
	if balances[cash] != 2000000 {
		t.Errorf("future transaction counted: %d", balances[cash])
	}
}

func TestTransactionFilters(t *testing.T) {
	_, svc, cash, bank := setup(t)
	ctx := context.Background()

	if _, err := svc.Create(ctx, ledger.Input{
		Kind: "expense", Amount: 45000, Date: "2026-12-05",
		AccountID: cash, CategoryID: "cat-exp-grocery", Note: "বাজারের মাছ",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, ledger.Input{
		Kind: "income", Amount: 6500000, Date: "2026-12-06",
		AccountID: bank, CategoryID: "cat-inc-salary", Note: "Salary",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, ledger.Input{
		Kind: "transfer", Amount: 100000, Date: "2026-12-07",
		AccountID: bank, ToAccountID: cash, CategoryID: "cat-tr-own", Note: "ATM",
	}); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name   string
		filter ledger.Filter
		want   int
	}{
		{"search note", ledger.Filter{Search: "মাছ"}, 1},
		{"search category", ledger.Filter{Search: "বাজার"}, 1},
		{"search account", ledger.Filter{Search: "ব্যাংক"}, 2},
		{"kind", ledger.Filter{Kinds: []string{"income"}}, 1},
		{"category", ledger.Filter{CategoryID: "cat-exp-grocery"}, 1},
		{"from", ledger.Filter{From: "2026-12-06"}, 2},
		{"to", ledger.Filter{To: "2026-12-05"}, 1},
		{"account source", ledger.Filter{AccountID: bank}, 2},
		{"account transfer destination", ledger.Filter{AccountID: cash}, 2},
		{"combined", ledger.Filter{AccountID: cash, Kinds: []string{"expense"}, From: "2026-12-01"}, 1},
	}
	for _, c := range cases {
		got, err := svc.List(ctx, c.filter)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if len(got) != c.want {
			t.Errorf("%s: got %d, want %d", c.name, len(got), c.want)
		}
	}
}

func TestDashboardWithoutAccountsReturnsArrays(t *testing.T) {
	s, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	dash, err := ledger.New(s.DB).Dashboard(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if dash.Accounts == nil {
		t.Error("Accounts is nil; JSON would be null")
	}
	if dash.Recent == nil {
		t.Error("Recent is nil; JSON would be null")
	}
	body, err := json.Marshal(dash)
	if err != nil {
		t.Fatal(err)
	}
	if !json.Valid(body) {
		t.Fatal("dashboard JSON is invalid")
	}
	if string(body) == "" {
		t.Fatal("empty dashboard JSON")
	}
	if !strings.Contains(string(body), `"accounts":[]`) ||
		!strings.Contains(string(body), `"recent":[]`) {
		t.Errorf("dashboard JSON still has null arrays: %s", body)
	}
}

func TestAccountSummaryByMonth(t *testing.T) {
	_, svc, cash, bank := setup(t)
	ctx := context.Background()
	now := time.Now()
	today := now.Format("2006-01-02")

	if _, err := svc.Create(ctx, ledger.Input{
		Kind: "income", Amount: 300000, Date: today,
		AccountID: cash, CategoryID: "cat-inc-salary",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, ledger.Input{
		Kind: "expense", Amount: 120000, Date: today,
		AccountID: cash, CategoryID: "cat-exp-food",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, ledger.Input{
		Kind: "expense", Amount: 50000, Date: today,
		AccountID: bank, CategoryID: "cat-exp-other",
	}); err != nil {
		t.Fatal(err)
	}

	summary, err := svc.AccountSummary(ctx, now.Year(), now.Month())
	if err != nil {
		t.Fatal(err)
	}
	if len(summary) != 2 {
		t.Fatalf("accounts = %d, want 2", len(summary))
	}
	byID := map[string]ledger.AccountSummary{}
	for _, item := range summary {
		byID[item.AccountID] = item
	}
	if byID[cash].Income != 300000 || byID[cash].Expense != 120000 || byID[cash].Net != 180000 {
		t.Errorf("cash summary = %+v", byID[cash])
	}
	if byID[bank].Income != 0 || byID[bank].Expense != 50000 || byID[bank].Net != -50000 {
		t.Errorf("bank summary = %+v", byID[bank])
	}
}

func TestCashFlowIncludesCurrentMonth(t *testing.T) {
	_, svc, cash, _ := setup(t)
	ctx := context.Background()
	today := time.Now().Format("2006-01-02")

	if _, err := svc.Create(ctx, ledger.Input{
		Kind: "income", Amount: 300000, Date: today,
		AccountID: cash, CategoryID: "cat-inc-salary",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, ledger.Input{
		Kind: "expense", Amount: 120000, Date: today,
		AccountID: cash, CategoryID: "cat-exp-food",
	}); err != nil {
		t.Fatal(err)
	}

	points, err := svc.CashFlow(ctx, 6)
	if err != nil {
		t.Fatal(err)
	}
	if len(points) != 6 {
		t.Fatalf("points = %d, want 6", len(points))
	}
	last := points[len(points)-1]
	if last.Income != 300000 || last.Expense != 120000 {
		t.Errorf("current month = %+v", last)
	}
	if last.Month != time.Now().Format("2006-01") {
		t.Errorf("month = %q", last.Month)
	}
}
