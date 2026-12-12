package bills

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"daystack/internal/accounts"
	"daystack/internal/ledger"
	"daystack/internal/store"
)

func TestStatusForDates(t *testing.T) {
	today := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		due  time.Time
		want string
	}{
		{time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC), "overdue"},
		{time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC), "due_soon"},
		{time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC), "due_soon"},
		{time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC), "upcoming"},
	}
	for _, c := range cases {
		if got := statusFor(c.due, today, 3); got != c.want {
			t.Errorf("status(%s) = %s, want %s", c.due.Format("2006-01-02"), got, c.want)
		}
	}
}

func TestPayOnceAndNoDoubleCount(t *testing.T) {
	s, svc, cash := setup(t)
	ctx := context.Background()
	today := todayOnly()

	bill, err := svc.Create(ctx, Input{
		Name: "Electricity", Amount: 25000, AccountID: cash,
		CategoryID: "cat-exp-utilities", Recurrence: "monthly",
		DueDate: today.Format("2006-01-02"), ReminderDays: 3,
	})
	if err != nil {
		t.Fatal(err)
	}

	paid, err := svc.Pay(ctx, bill.ID)
	if err != nil {
		t.Fatal(err)
	}
	if paid.LastPaidAt != today.Format("2006-01-02") {
		t.Errorf("last paid = %q", paid.LastPaidAt)
	}
	if paid.Status == "overdue" || paid.Status == "due_soon" {
		t.Errorf("after paying current period status = %q", paid.Status)
	}

	var count int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM transactions WHERE bill_id = ?`, bill.ID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("transactions after pay = %d, want 1", count)
	}
	bal, _ := ledger.New(s.DB).Balances(ctx, "")
	if bal[cash] != 100000-25000 {
		t.Errorf("balance = %d, want 75000", bal[cash])
	}

	if _, err := svc.Pay(ctx, bill.ID); err == nil {
		t.Fatal("paid the same bill twice for one period")
	}
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM transactions WHERE bill_id = ?`, bill.ID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Errorf("double payment created %d transactions", count)
	}
	bal, _ = ledger.New(s.DB).Balances(ctx, "")
	if bal[cash] != 75000 {
		t.Errorf("balance after second pay = %d, want 75000", bal[cash])
	}
}

func TestBillStatesEditAndSoftDelete(t *testing.T) {
	_, svc, cash := setup(t)
	ctx := context.Background()
	today := todayOnly()

	overdue, err := svc.Create(ctx, Input{
		Name: "Old bill", Amount: 1000, AccountID: cash, Recurrence: "once",
		DueDate: today.AddDate(0, 0, -1).Format("2006-01-02"), ReminderDays: 3,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, Input{
		Name: "Soon", Amount: 2000, AccountID: cash, Recurrence: "once",
		DueDate: today.AddDate(0, 0, 2).Format("2006-01-02"), ReminderDays: 3,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, Input{
		Name: "Later", Amount: 3000, AccountID: cash, Recurrence: "once",
		DueDate: today.AddDate(0, 0, 10).Format("2006-01-02"), ReminderDays: 3,
	}); err != nil {
		t.Fatal(err)
	}

	list, err := svc.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	statuses := map[string]string{}
	for _, b := range list {
		statuses[b.Name] = b.Status
	}
	if statuses["Old bill"] != "overdue" {
		t.Errorf("old bill = %q", statuses["Old bill"])
	}
	if statuses["Soon"] != "due_soon" {
		t.Errorf("soon = %q", statuses["Soon"])
	}
	if statuses["Later"] != "upcoming" {
		t.Errorf("later = %q", statuses["Later"])
	}

	updated, err := svc.Update(ctx, overdue.ID, Input{
		Name: "Renamed bill", Amount: 1500, AccountID: cash, Recurrence: "once",
		DueDate: overdue.DueDate, ReminderDays: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "Renamed bill" || updated.Amount != 1500 {
		t.Errorf("updated = %+v", updated)
	}

	if err := svc.Delete(ctx, overdue.ID); err != nil {
		t.Fatal(err)
	}
	list, _ = svc.List(ctx)
	if len(list) != 2 {
		t.Errorf("bills after delete = %d, want 2", len(list))
	}
}

func TestMonthlyPaymentAdvancesNextDue(t *testing.T) {
	_, svc, cash := setup(t)
	ctx := context.Background()
	today := todayOnly()

	bill, err := svc.Create(ctx, Input{
		Name: "Rent", Amount: 100000, AccountID: cash, Recurrence: "monthly",
		DueDate: today.Format("2006-01-02"), ReminderDays: 3,
	})
	if err != nil {
		t.Fatal(err)
	}
	paid, err := svc.Pay(ctx, bill.ID)
	if err != nil {
		t.Fatal(err)
	}
	occurrence := currentOccurrence(today, "monthly", today)
	want := advance(occurrence, "monthly").Format("2006-01-02")
	if paid.NextDue != want {
		t.Errorf("next due = %q, want %q", paid.NextDue, want)
	}
}

func TestPayBillWithoutCategoryAfterFallbackDeleted(t *testing.T) {
	s, svc, cash := setup(t)
	ctx := context.Background()
	today := todayOnly()

	if _, err := s.DB.Exec(`DELETE FROM categories WHERE id = 'cat-exp-other'`); err != nil {
		t.Fatal(err)
	}
	bill, err := svc.Create(ctx, Input{
		Name: "Uncategorised", Amount: 5000, AccountID: cash, Recurrence: "once",
		DueDate: today.Format("2006-01-02"), ReminderDays: 3,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Pay(ctx, bill.ID); err != nil {
		t.Fatalf("pay bill without category: %v", err)
	}
	var nullCategory int
	if err := s.DB.QueryRow(`SELECT category_id IS NULL FROM transactions WHERE bill_id = ?`, bill.ID).
		Scan(&nullCategory); err != nil {
		t.Fatal(err)
	}
	if nullCategory != 1 {
		t.Error("bill payment should store a NULL category when the bill has none")
	}
}

func setup(t *testing.T) (*store.Store, *Service, string) {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	cash, err := accounts.New(s.DB).Create(context.Background(), accounts.Input{
		Name: "Cash", Type: "cash", OpeningBalance: 100000,
	})
	if err != nil {
		t.Fatalf("create account: %v", err)
	}
	return s, New(s.DB), cash.ID
}
