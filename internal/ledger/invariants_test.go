package ledger_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"daystack/internal/accounts"
	"daystack/internal/categories"
	"daystack/internal/ledger"
	"daystack/internal/loans"
	"daystack/internal/store"
)

func fixedNow(year int, month time.Month, day int) func() time.Time {
	return func() time.Time {
		return time.Date(year, month, day, 12, 0, 0, 0, time.FixedZone("Asia/Dhaka", 6*60*60))
	}
}

func check(t *testing.T, label string, got, want int64) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %d, want %d", label, got, want)
	}
}

// seedWorkedExample loads the brief's worked dataset into a fresh database.
func seedWorkedExample(t *testing.T) (*store.Store, *ledger.Service, *loans.Service, string, string) {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "finance.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { s.Close() })

	ctx := context.Background()
	acc := accounts.New(s.DB)
	cash, err := acc.Create(ctx, accounts.Input{Name: "Cash", Type: "cash", OpeningBalance: 500000})
	if err != nil {
		t.Fatalf("create cash: %v", err)
	}
	bank, err := acc.Create(ctx, accounts.Input{Name: "Bank", Type: "bank", OpeningBalance: 2000000})
	if err != nil {
		t.Fatalf("create bank: %v", err)
	}

	cats := categories.New(s.DB)
	mustCategory := func(name, kind string) string {
		t.Helper()
		c, err := cats.Create(ctx, categories.Input{Name: name, Kind: kind})
		if err != nil {
			t.Fatalf("create category %s: %v", name, err)
		}
		return c.ID
	}
	salary := mustCategory("Salary", "income")
	rent := mustCategory("Rent", "expense")
	food := mustCategory("Food", "expense")
	transport := mustCategory("Transport", "expense")
	freelance := mustCategory("Freelance", "income")

	led := ledger.New(s.DB)
	add := func(kind string, amount int64, date, accountID, categoryID string) {
		t.Helper()
		if _, err := led.Create(ctx, ledger.Input{
			Kind: kind, Amount: amount, Date: date, AccountID: accountID, CategoryID: categoryID,
		}); err != nil {
			t.Fatalf("create %s on %s: %v", kind, date, err)
		}
	}

	// November 2026.
	add("income", 5000000, "2026-11-05", bank.ID, salary)
	add("expense", 1500000, "2026-11-10", bank.ID, rent)
	add("expense", 300000, "2026-11-12", cash.ID, food)

	// December 2026.
	add("income", 5000000, "2026-12-01", bank.ID, salary)
	if _, err := led.Create(ctx, ledger.Input{
		Kind: "transfer", Amount: 1000000, Date: "2026-12-02",
		AccountID: bank.ID, ToAccountID: cash.ID,
	}); err != nil {
		t.Fatalf("create transfer: %v", err)
	}

	loanSvc := loans.New(s.DB)
	given, err := loanSvc.Create(ctx, loans.Input{
		PersonName: "Rahim", Direction: "receivable", Principal: 800000,
		Date: "2026-12-03", AccountID: cash.ID, DueDate: "2026-12-10", Note: "lent",
	})
	if err != nil {
		t.Fatalf("create given loan: %v", err)
	}
	taken, err := loanSvc.Create(ctx, loans.Input{
		PersonName: "Karim", Direction: "payable", Principal: 600000,
		Date: "2026-12-04", AccountID: bank.ID,
	})
	if err != nil {
		t.Fatalf("create taken loan: %v", err)
	}
	if _, err := loanSvc.AddPayment(ctx, loans.PaymentInput{
		LoanID: given.ID, Amount: 300000, Date: "2026-12-05", AccountID: cash.ID,
	}); err != nil {
		t.Fatalf("given repayment: %v", err)
	}
	if _, err := loanSvc.AddPayment(ctx, loans.PaymentInput{
		LoanID: taken.ID, Amount: 200000, Date: "2026-12-06", AccountID: bank.ID,
	}); err != nil {
		t.Fatalf("taken repayment: %v", err)
	}

	add("expense", 250000, "2026-12-07", cash.ID, food)
	add("expense", 50000, "2026-12-08", cash.ID, transport)
	add("expense", 40000, "2026-12-15", cash.ID, food)
	add("income", 500000, "2026-12-15", bank.ID, freelance)

	return s, led, loanSvc, cash.ID, bank.ID
}

func TestWorkedExampleFiguresAndInvariants(t *testing.T) {
	restore := ledger.SetNowFunc(fixedNow(2026, time.December, 15))
	defer restore()

	_, led, loanSvc, cashID, bankID := seedWorkedExample(t)
	ctx := context.Background()

	nov, err := led.MonthlySummary(ctx, 2026, time.November)
	if err != nil {
		t.Fatal(err)
	}
	check(t, "Nov income", nov.Income, 5000000)
	check(t, "Nov expense", nov.Expense, 1800000)
	check(t, "Nov savings", nov.Savings, 3200000)

	dec, err := led.DashboardFor(ctx, ledger.DashboardQuery{Period: "month"})
	if err != nil {
		t.Fatal(err)
	}
	if dec.Label != "December 2026" || dec.From != "2026-12-01" || dec.To != "2026-12-15" {
		t.Errorf("December period = %q %s..%s", dec.Label, dec.From, dec.To)
	}
	check(t, "Dec income", dec.Income, 5500000)
	check(t, "Dec expense", dec.Expense, 340000)
	check(t, "Dec savings", dec.Savings, 5160000)

	today, err := led.DashboardFor(ctx, ledger.DashboardQuery{Period: "today"})
	if err != nil {
		t.Fatal(err)
	}
	check(t, "today income", today.Income, 500000)
	check(t, "today expense", today.Expense, 40000)
	check(t, "today savings", today.Savings, 460000)

	all, err := led.DashboardFor(ctx, ledger.DashboardQuery{Period: "all"})
	if err != nil {
		t.Fatal(err)
	}
	check(t, "all income", all.Income, 10500000)
	check(t, "all expense", all.Expense, 2140000)
	check(t, "all savings", all.Savings, 8360000)

	balances, err := led.Balances(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	check(t, "cash balance", balances[cashID], 360000)
	check(t, "bank balance", balances[bankID], 10400000)

	check(t, "December total balance", dec.TotalBalance, 10760000)
	check(t, "December account count", int64(dec.AccountCount), 2)

	overview := map[string]ledger.AccountOverview{}
	for _, account := range dec.Accounts {
		overview[account.ID] = account
	}
	check(t, "cash December expense", overview[cashID].Expense, 340000)
	check(t, "cash December income", overview[cashID].Income, 0)
	check(t, "bank December income", overview[bankID].Income, 5500000)
	check(t, "bank December expense", overview[bankID].Expense, 0)

	totals, err := led.LoanTotals(ctx)
	if err != nil {
		t.Fatal(err)
	}
	check(t, "receivable", totals.Receivable, 500000)
	check(t, "payable", totals.Payable, 400000)
	if totals.OverdueCount != 1 {
		t.Errorf("overdue count = %d, want 1", totals.OverdueCount)
	}

	list, err := loanSvc.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var rahim loans.Loan
	for _, loan := range list {
		if loan.PersonName == "Rahim" {
			rahim = loan
			if loan.Status != "overdue" {
				t.Errorf("Rahim status = %q, want overdue", loan.Status)
			}
		}
	}

	// Editing the principal from ৳8,000 to ৳9,000 moves cash by ৳1,000 and
	// raises the outstanding amount, without touching income or expense.
	if _, err := loanSvc.Update(ctx, rahim.ID, loans.Input{
		PersonID: rahim.PersonID, Direction: "receivable", Principal: 900000,
		Date: "2026-12-03", AccountID: cashID, DueDate: "2026-12-10",
	}); err != nil {
		t.Fatalf("edit given loan: %v", err)
	}
	afterEdit, err := led.Balances(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	check(t, "cash after loan edit", afterEdit[cashID], 260000)
	totalsAfter, err := led.LoanTotals(ctx)
	if err != nil {
		t.Fatal(err)
	}
	check(t, "receivable after loan edit", totalsAfter.Receivable, 600000)
	decAfter, err := led.DashboardFor(ctx, ledger.DashboardQuery{Period: "month"})
	if err != nil {
		t.Fatal(err)
	}
	check(t, "income after loan edit", decAfter.Income, 5500000)
	check(t, "expense after loan edit", decAfter.Expense, 340000)

	// Total balance invariant: openings + income - expense - lent + borrowed
	// + received repayments - paid repayments.
	wantTotal := int64(2500000 + 10500000 - 2140000 - 800000 + 600000 + 300000 - 200000)
	check(t, "balance invariant", int64(dec.TotalBalance), wantTotal)

	// Dashboard figures tie out to the transaction list for the same period.
	txs, err := led.List(ctx, ledger.Filter{From: dec.From, To: dec.To, Limit: 1000})
	if err != nil {
		t.Fatal(err)
	}
	var income, expense int64
	for _, tx := range txs {
		switch tx.Kind {
		case "income":
			income += tx.Amount
		case "expense":
			expense += tx.Amount
		}
	}
	check(t, "Dec income tie-out", income, dec.Income)
	check(t, "Dec expense tie-out", expense, dec.Expense)

	flow, err := led.CashFlow(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	last := flow[len(flow)-1]
	if last.Month != "2026-12" {
		t.Errorf("last cash-flow month = %q", last.Month)
	}
	check(t, "cash-flow December income", last.Income, 5500000)
	check(t, "cash-flow December expense", last.Expense, 340000)
}

func TestFutureDatedEntriesStayInTheirOwnPeriod(t *testing.T) {
	restore := ledger.SetNowFunc(fixedNow(2026, time.December, 15))
	defer restore()

	s, err := store.Open(filepath.Join(t.TempDir(), "finance.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()

	acc, err := accounts.New(s.DB).Create(ctx, accounts.Input{Name: "Cash", Type: "cash"})
	if err != nil {
		t.Fatal(err)
	}
	cat, err := categories.New(s.DB).Create(ctx, categories.Input{Name: "Food", Kind: "expense"})
	if err != nil {
		t.Fatal(err)
	}
	led := ledger.New(s.DB)
	for _, item := range []struct {
		amount int64
		date   string
	}{{10000, "2026-12-10"}, {20000, "2026-12-20"}} {
		if _, err := led.Create(ctx, ledger.Input{
			Kind: "expense", Amount: item.amount, Date: item.date,
			AccountID: acc.ID, CategoryID: cat.ID,
		}); err != nil {
			t.Fatal(err)
		}
	}

	month, err := led.DashboardFor(ctx, ledger.DashboardQuery{Period: "month"})
	if err != nil {
		t.Fatal(err)
	}
	check(t, "month expense excludes future", month.Expense, 10000)
	today, err := led.DashboardFor(ctx, ledger.DashboardQuery{Period: "today"})
	if err != nil {
		t.Fatal(err)
	}
	check(t, "today excludes future", today.Expense, 0)
	all, err := led.DashboardFor(ctx, ledger.DashboardQuery{Period: "all"})
	if err != nil {
		t.Fatal(err)
	}
	check(t, "all-time includes future", all.Expense, 30000)

	summary, err := led.MonthlySummary(ctx, 2026, time.December)
	if err != nil {
		t.Fatal(err)
	}
	check(t, "monthly summary stops at today", summary.Expense, 10000)
}

func TestDhakaDateBoundary(t *testing.T) {
	// 18:30 UTC on Dec 31 is 00:30 on Jan 1 in Dhaka.
	restore := ledger.SetNowFunc(func() time.Time {
		return time.Date(2026, time.December, 31, 18, 30, 0, 0, time.UTC)
	})
	defer restore()

	if today := ledger.Today(); today != "2027-01-01" {
		t.Fatalf("Today() = %q, want 2027-01-01", today)
	}

	s, err := store.Open(filepath.Join(t.TempDir(), "finance.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	dashboard, err := ledger.New(s.DB).DashboardFor(context.Background(), ledger.DashboardQuery{Period: "month"})
	if err != nil {
		t.Fatal(err)
	}
	if dashboard.Label != "January 2027" || dashboard.From != "2027-01-01" || dashboard.To != "2027-01-01" {
		t.Errorf("period = %q %s..%s, want January 2027 capped at today",
			dashboard.Label, dashboard.From, dashboard.To)
	}
}
