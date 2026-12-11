package ledger_test

import (
	"context"
	"path/filepath"
	"testing"

	"daystack/internal/accounts"
	"daystack/internal/ledger"
	"daystack/internal/loans"
	"daystack/internal/store"
)

func TestAccountDeleteRequiresUnusedAccount(t *testing.T) {
	s, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()

	acc := accounts.New(s.DB)
	used, err := acc.Create(ctx, accounts.Input{Name: "Used", Type: "cash"})
	if err != nil {
		t.Fatal(err)
	}
	empty, err := acc.Create(ctx, accounts.Input{Name: "Empty", Type: "cash"})
	if err != nil {
		t.Fatal(err)
	}
	led := ledger.New(s.DB)
	if _, err := led.Create(ctx, ledger.Input{
		Kind: "expense", Amount: 100, Date: "2026-12-01",
		AccountID: used.ID, CategoryID: "cat-exp-other",
	}); err != nil {
		t.Fatal(err)
	}

	if err := acc.Delete(ctx, used.ID); err == nil {
		t.Fatal("deleted an account that has transactions")
	}
	if err := acc.Delete(ctx, empty.ID); err != nil {
		t.Fatalf("delete empty account: %v", err)
	}
}

func TestBulkTrashLifecycle(t *testing.T) {
	s, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()

	acc := accounts.New(s.DB)
	cash, _ := acc.Create(ctx, accounts.Input{Name: "Cash", Type: "cash", OpeningBalance: 1000000})
	svc := ledger.New(s.DB)
	var ids []string
	for i := 0; i < 3; i++ {
		tx, err := svc.Create(ctx, ledger.Input{
			Kind: "expense", Amount: 10000, Date: "2026-12-01",
			AccountID: cash.ID, CategoryID: "cat-exp-other",
		})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, tx.ID)
	}

	if err := svc.DeleteMany(ctx, ids[:2]); err != nil {
		t.Fatal(err)
	}
	if live, _ := svc.List(ctx, ledger.Filter{}); len(live) != 1 {
		t.Errorf("live = %d, want 1", len(live))
	}
	if trash, _ := svc.List(ctx, ledger.Filter{Trash: true}); len(trash) != 2 {
		t.Errorf("trash = %d, want 2", len(trash))
	}
	if err := svc.RestoreMany(ctx, ids[:2]); err != nil {
		t.Fatal(err)
	}
	if live, _ := svc.List(ctx, ledger.Filter{}); len(live) != 3 {
		t.Errorf("after restore live = %d, want 3", len(live))
	}

	if err := svc.Delete(ctx, ids[0]); err != nil {
		t.Fatal(err)
	}
	if err := svc.PurgeMany(ctx, ids[:1]); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM transactions WHERE id = ?`, ids[0]).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Errorf("purged row still present")
	}
}

func TestPurgeRepaymentRemovesPaymentExplicitly(t *testing.T) {
	s, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()

	acc := accounts.New(s.DB)
	cash, err := acc.Create(ctx, accounts.Input{Name: "Cash", Type: "cash", OpeningBalance: 2000000})
	if err != nil {
		t.Fatal(err)
	}
	ln := loans.New(s.DB)
	loan, err := ln.Create(ctx, loans.Input{
		PersonName: "Rafiq", Direction: "receivable", Principal: 500000,
		Date: "2026-12-01", AccountID: cash.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	loan, err = ln.AddPayment(ctx, loans.PaymentInput{
		LoanID: loan.ID, Amount: 200000, Date: "2026-12-05", AccountID: cash.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if loan.Paid != 200000 || loan.Remaining != 300000 {
		t.Fatalf("loan after payment = %+v", loan)
	}

	list, err := ledger.New(s.DB).List(ctx, ledger.Filter{Kinds: []string{"loan_repayment_in"}})
	if err != nil || len(list) != 1 {
		t.Fatalf("repayment transactions = %d, err %v", len(list), err)
	}

	// Purge must remove the loan_payments row explicitly (not by silent cascade).
	if err := ledger.New(s.DB).Purge(ctx, list[0].ID); err != nil {
		t.Fatalf("purge repayment: %v", err)
	}
	var payments int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM loan_payments WHERE loan_id = ?`, loan.ID).Scan(&payments); err != nil {
		t.Fatal(err)
	}
	if payments != 0 {
		t.Errorf("loan_payments left = %d, want 0", payments)
	}
	detail, err := ln.Get(ctx, loan.ID)
	if err != nil {
		t.Fatal(err)
	}
	if detail.Paid != 0 || detail.Remaining != 500000 {
		t.Errorf("loan after purge = %+v", detail)
	}
}

func TestPurgeActiveLoanPrincipalIsGuarded(t *testing.T) {
	s, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()

	acc := accounts.New(s.DB)
	cash, _ := acc.Create(ctx, accounts.Input{Name: "Cash", Type: "cash"})
	ln := loans.New(s.DB)
	loan, err := ln.Create(ctx, loans.Input{
		PersonName: "Sumi", Direction: "payable", Principal: 100000,
		Date: "2026-12-01", AccountID: cash.ID,
	})
	if err != nil {
		t.Fatal(err)
	}

	principalTx, err := ledger.New(s.DB).List(ctx, ledger.Filter{Kinds: []string{"loan_in"}})
	if err != nil || len(principalTx) != 1 {
		t.Fatalf("principal transactions = %d, err %v", len(principalTx), err)
	}
	if err := ledger.New(s.DB).Purge(ctx, principalTx[0].ID); err == nil {
		t.Fatal("purged the principal of an active loan")
	}

	if err := ln.Delete(ctx, loan.ID); err != nil {
		t.Fatal(err)
	}
	if err := ledger.New(s.DB).Purge(ctx, principalTx[0].ID); err != nil {
		t.Fatalf("purge after loan delete: %v", err)
	}
}

func TestDeletingLoanPrincipalMovesLoanToTrashAndRestoreBringsItBack(t *testing.T) {
	s, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()

	acc := accounts.New(s.DB)
	cash, _ := acc.Create(ctx, accounts.Input{Name: "Cash", Type: "cash", OpeningBalance: 1000000})
	ln := loans.New(s.DB)
	loan, err := ln.Create(ctx, loans.Input{
		PersonName: "Rafiq", Direction: "receivable", Principal: 400000,
		Date: "2026-12-01", AccountID: cash.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ln.AddPayment(ctx, loans.PaymentInput{
		LoanID: loan.ID, Amount: 100000, Date: "2026-12-04", AccountID: cash.ID,
	}); err != nil {
		t.Fatal(err)
	}

	principalTx, err := ledger.New(s.DB).List(ctx, ledger.Filter{Kinds: []string{"loan_out"}})
	if err != nil || len(principalTx) != 1 {
		t.Fatalf("principal transactions = %d, err %v", len(principalTx), err)
	}
	svc := ledger.New(s.DB)
	if err := svc.Delete(ctx, principalTx[0].ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := ln.List(ctx); len(list) != 0 {
		t.Fatalf("loan still listed after deleting its ledger entry: %+v", list)
	}
	if list, _ := svc.List(ctx, ledger.Filter{Kinds: []string{"loan_repayment_in"}}); len(list) != 0 {
		t.Errorf("repayment still live: %+v", list)
	}

	if err := svc.Restore(ctx, principalTx[0].ID); err != nil {
		t.Fatal(err)
	}
	detail, err := ln.Get(ctx, loan.ID)
	if err != nil {
		t.Fatalf("loan not restored: %v", err)
	}
	if detail.Paid != 100000 || detail.Remaining != 300000 {
		t.Errorf("restored loan = %+v", detail)
	}
}
