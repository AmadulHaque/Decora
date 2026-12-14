package loans_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"daystack/internal/accounts"
	"daystack/internal/apperr"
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

func loanErrorCode(err error) string {
	var target *apperr.Error
	if errors.As(err, &target) {
		return target.Code
	}
	return ""
}

func TestUpdateLoanKeepsLedgerAndOutstandingInSync(t *testing.T) {
	_, svc, led, cash := setup(t)
	ctx := context.Background()

	loan, err := svc.Create(ctx, loans.Input{
		PersonName: "Rahim", Direction: "receivable", Principal: 400000,
		Date: "2026-12-01", AccountID: cash,
	})
	if err != nil {
		t.Fatal(err)
	}

	updated, err := svc.Update(ctx, loan.ID, loans.Input{
		PersonID: loan.PersonID, Direction: "receivable", Principal: 500000,
		Date: "2026-12-02", AccountID: cash, DueDate: "2099-01-01", Note: "edited",
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated.Principal != 500000 || updated.Remaining != 500000 {
		t.Errorf("principal/remaining = %d/%d", updated.Principal, updated.Remaining)
	}
	if updated.Note != "edited" || updated.Date != "2026-12-02" {
		t.Errorf("date/note not updated: %+v", updated)
	}
	balances, _ := led.Balances(ctx, "")
	if balances[cash] != 500000 {
		t.Errorf("balance = %d, want 500000", balances[cash])
	}

	due, err := svc.Update(ctx, loan.ID, loans.Input{
		PersonID: loan.PersonID, Direction: "receivable", Principal: 500000,
		Date: "2026-12-02", AccountID: cash, DueDate: "2020-01-05",
	})
	if err != nil {
		t.Fatal(err)
	}
	if due.Status != "overdue" {
		t.Errorf("status = %q, want overdue", due.Status)
	}

	txs, err := led.List(ctx, ledger.Filter{Kinds: []string{"loan_out"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(txs) != 1 || txs[0].Amount != 500000 || txs[0].AccountID != cash {
		t.Errorf("principal entries = %+v", txs)
	}
}

func TestUpdateLoanBlocksAmountBelowRepaidAndTypeChange(t *testing.T) {
	_, svc, _, cash := setup(t)
	ctx := context.Background()

	loan, err := svc.Create(ctx, loans.Input{
		PersonName: "Karim", Direction: "receivable", Principal: 100000,
		Date: "2026-12-01", AccountID: cash,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddPayment(ctx, loans.PaymentInput{
		LoanID: loan.ID, Amount: 60000, Date: "2026-12-04", AccountID: cash,
	}); err != nil {
		t.Fatal(err)
	}

	_, err = svc.Update(ctx, loan.ID, loans.Input{
		PersonID: loan.PersonID, Direction: "receivable", Principal: 50000,
		Date: "2026-12-01", AccountID: cash,
	})
	if code := loanErrorCode(err); code != "loan_amount_below_paid" {
		t.Fatalf("below paid code = %q, err = %v", code, err)
	}

	_, err = svc.Update(ctx, loan.ID, loans.Input{
		PersonID: loan.PersonID, Direction: "payable", Principal: 100000,
		Date: "2026-12-01", AccountID: cash,
	})
	if code := loanErrorCode(err); code != "loan_direction_locked" {
		t.Fatalf("type change code = %q, err = %v", code, err)
	}

	// Equal to the repaid total is allowed and settles the loan.
	settled, err := svc.Update(ctx, loan.ID, loans.Input{
		PersonID: loan.PersonID, Direction: "receivable", Principal: 60000,
		Date: "2026-12-01", AccountID: cash,
	})
	if err != nil {
		t.Fatalf("settle by edit: %v", err)
	}
	if settled.Remaining != 0 || settled.Status != "repaid" {
		t.Errorf("settled = %+v", settled)
	}
}

func TestUpdateLoanDirectionFlipWithoutRepayments(t *testing.T) {
	_, svc, led, cash := setup(t)
	ctx := context.Background()

	loan, err := svc.Create(ctx, loans.Input{
		PersonName: "Nadia", Direction: "receivable", Principal: 100000,
		Date: "2026-12-01", AccountID: cash,
	})
	if err != nil {
		t.Fatal(err)
	}
	flipped, err := svc.Update(ctx, loan.ID, loans.Input{
		PersonID: loan.PersonID, Direction: "payable", Principal: 100000,
		Date: "2026-12-01", AccountID: cash,
	})
	if err != nil {
		t.Fatalf("flip: %v", err)
	}
	if flipped.Direction != "payable" || flipped.Status != "active" {
		t.Errorf("flipped = %+v", flipped)
	}
	balances, _ := led.Balances(ctx, "")
	if balances[cash] != 1100000 {
		t.Errorf("balance after flip = %d, want 1100000", balances[cash])
	}
	txs, _ := led.List(ctx, ledger.Filter{Kinds: []string{"loan_out", "loan_in"}})
	if len(txs) != 1 || txs[0].Kind != "loan_in" {
		t.Errorf("principal entries after flip = %+v", txs)
	}
}

func TestUpdateLoanMovesAccountAndReopensSettledEntry(t *testing.T) {
	s, svc, led, cash := setup(t)
	ctx := context.Background()

	bank, err := accounts.New(s.DB).Create(ctx, accounts.Input{
		Name: "Bank", Type: "bank", OpeningBalance: 0,
	})
	if err != nil {
		t.Fatal(err)
	}

	loan, err := svc.Create(ctx, loans.Input{
		PersonName: "Shila", Direction: "receivable", Principal: 100000,
		Date: "2026-12-01", AccountID: cash,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddPayment(ctx, loans.PaymentInput{
		LoanID: loan.ID, Amount: 100000, Date: "2026-12-05", AccountID: cash,
	}); err != nil {
		t.Fatal(err)
	}
	reopened, err := svc.Update(ctx, loan.ID, loans.Input{
		PersonID: loan.PersonID, Direction: "receivable", Principal: 150000,
		Date: "2026-12-01", AccountID: bank.ID,
	})
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if reopened.Remaining != 50000 || reopened.Status != "partial" {
		t.Errorf("reopened = %+v", reopened)
	}

	balances, _ := led.Balances(ctx, "")
	if balances[cash] != 1100000 || balances[bank.ID] != -150000 {
		t.Errorf("balances = cash %d bank %d", balances[cash], balances[bank.ID])
	}
}
