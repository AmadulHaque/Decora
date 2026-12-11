package loans_test

import (
	"context"
	"path/filepath"
	"testing"

	"daystack/internal/accounts"
	"daystack/internal/ledger"
	"daystack/internal/loans"
	"daystack/internal/store"
)

func setup(t *testing.T) (*store.Store, *loans.Service, *ledger.Service, string) {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	cash, err := accounts.New(s.DB).Create(context.Background(), accounts.Input{
		Name: "Cash", Type: "cash", OpeningBalance: 1000000,
	})
	if err != nil {
		t.Fatalf("create account: %v", err)
	}
	return s, loans.New(s.DB), ledger.New(s.DB), cash.ID
}

func TestCreateLoanWritesLedgerAtomically(t *testing.T) {
	s, svc, led, accountID := setup(t)
	ctx := context.Background()

	loan, err := svc.Create(ctx, loans.Input{
		PersonName: "Rafiq", Direction: "receivable", Principal: 400000,
		Date: "2026-12-01", AccountID: accountID, Note: "hospital",
	})
	if err != nil {
		t.Fatal(err)
	}
	if loan.PersonName != "Rafiq" || loan.Remaining != 400000 || loan.Status != "active" {
		t.Errorf("loan = %+v", loan)
	}

	txs, err := led.List(ctx, ledger.Filter{Kinds: []string{"loan_out"}})
	if err != nil || len(txs) != 1 {
		t.Fatalf("loan_out transactions = %d, err %v", len(txs), err)
	}
	if txs[0].LoanID != loan.ID || txs[0].PersonID != loan.PersonID {
		t.Errorf("ledger entry not linked: %+v", txs[0])
	}
	balances, _ := led.Balances(ctx, "2026-12-31")
	if balances[accountID] != 600000 {
		t.Errorf("balance = %d, want 600000", balances[accountID])
	}

	var people int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM people`).Scan(&people); err != nil {
		t.Fatal(err)
	}
	if people != 1 {
		t.Errorf("people = %d, want 1", people)
	}
}

func TestRepaymentsInInstalments(t *testing.T) {
	_, svc, led, accountID := setup(t)
	ctx := context.Background()

	loan, err := svc.Create(ctx, loans.Input{
		PersonName: "Rafiq", Direction: "receivable", Principal: 300000,
		Date: "2026-12-01", AccountID: accountID,
	})
	if err != nil {
		t.Fatal(err)
	}

	loan, err = svc.AddPayment(ctx, loans.PaymentInput{
		LoanID: loan.ID, Amount: 100000, Date: "2026-12-05", AccountID: accountID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if loan.Status != "partial" || loan.Paid != 100000 || loan.Remaining != 200000 {
		t.Errorf("after first payment = %+v", loan)
	}

	if _, err := svc.AddPayment(ctx, loans.PaymentInput{
		LoanID: loan.ID, Amount: 250000, Date: "2026-12-06", AccountID: accountID,
	}); err == nil {
		t.Fatal("allowed an overpayment")
	}

	loan, err = svc.AddPayment(ctx, loans.PaymentInput{
		LoanID: loan.ID, Amount: 200000, Date: "2026-12-07", AccountID: accountID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if loan.Status != "repaid" || loan.Remaining != 0 {
		t.Errorf("after final payment = %+v", loan)
	}

	payments, err := led.List(ctx, ledger.Filter{Kinds: []string{"loan_repayment_in"}})
	if err != nil || len(payments) != 2 {
		t.Fatalf("repayment entries = %d, err %v", len(payments), err)
	}
	balances, _ := led.Balances(ctx, "2026-12-31")
	if balances[accountID] != 1000000 {
		t.Errorf("balance = %d, want 1000000 after full repayment", balances[accountID])
	}

	detail, err := svc.Get(ctx, loan.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(detail.Payments) != 2 {
		t.Errorf("payment history = %d, want 2", len(detail.Payments))
	}
}

func TestPayableLoanMovesMoneyOutAndBack(t *testing.T) {
	_, svc, led, accountID := setup(t)
	ctx := context.Background()

	loan, err := svc.Create(ctx, loans.Input{
		PersonName: "Sumi", Direction: "payable", Principal: 200000,
		Date: "2026-12-01", AccountID: accountID,
	})
	if err != nil {
		t.Fatal(err)
	}
	balances, _ := led.Balances(ctx, "2026-12-31")
	if balances[accountID] != 1200000 {
		t.Errorf("after borrowing balance = %d", balances[accountID])
	}
	if _, err := svc.AddPayment(ctx, loans.PaymentInput{
		LoanID: loan.ID, Amount: 50000, Date: "2026-12-03", AccountID: accountID,
	}); err != nil {
		t.Fatal(err)
	}
	balances, _ = led.Balances(ctx, "2026-12-31")
	if balances[accountID] != 1150000 {
		t.Errorf("after repayment balance = %d", balances[accountID])
	}
	out, _ := led.List(ctx, ledger.Filter{Kinds: []string{"loan_repayment_out"}})
	if len(out) != 1 {
		t.Errorf("loan_repayment_out = %d", len(out))
	}
}

func TestWriteOffAndDelete(t *testing.T) {
	_, svc, led, accountID := setup(t)
	ctx := context.Background()

	loan, err := svc.Create(ctx, loans.Input{
		PersonName: "Karim", Direction: "receivable", Principal: 50000,
		Date: "2026-12-01", AccountID: accountID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.WriteOff(ctx, loan.ID, "unreachable"); err != nil {
		t.Fatal(err)
	}
	list, _ := svc.List(ctx)
	if len(list) != 1 || list[0].Status != "written_off" {
		t.Errorf("list after write-off = %+v", list)
	}
	dash, _ := led.Dashboard(ctx)
	if dash.Receivable != 0 {
		t.Errorf("written-off loan still in dashboard receivable: %d", dash.Receivable)
	}
	if err := svc.WriteOff(ctx, loan.ID, "again"); err == nil {
		t.Error("allowed a second write-off")
	}

	if err := svc.Delete(ctx, loan.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := svc.List(ctx); len(list) != 0 {
		t.Errorf("deleted loan still listed: %+v", list)
	}
	if txs, _ := led.List(ctx, ledger.Filter{}); len(txs) != 0 {
		t.Errorf("deleted loan left live ledger entries: %+v", txs)
	}
}

func TestPersonReuseAndSearch(t *testing.T) {
	_, svc, _, _ := setup(t)
	ctx := context.Background()

	first, err := svc.CreatePerson(ctx, "Rafiq", "0171", "")
	if err != nil {
		t.Fatal(err)
	}
	again, err := svc.CreatePerson(ctx, "rafiq", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if first.ID != again.ID {
		t.Errorf("duplicate person created: %s vs %s", first.ID, again.ID)
	}
	found, err := svc.ListPeople(ctx, "raf")
	if err != nil || len(found) != 1 {
		t.Fatalf("search = %+v, err %v", found, err)
	}
}
