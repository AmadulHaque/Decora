package goals_test

import (
	"context"
	"path/filepath"
	"testing"

	"daystack/internal/accounts"
	"daystack/internal/goals"
	"daystack/internal/store"
)

func setup(t *testing.T) (*store.Store, *goals.Service, string) {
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
	return s, goals.New(s.DB), cash.ID
}

func TestGoalContributionsAndWithdraw(t *testing.T) {
	_, svc, accountID := setup(t)
	ctx := context.Background()

	goal, err := svc.Create(ctx, goals.Input{
		Name: "Emergency fund", TargetAmount: 1000000, TargetDate: "2027-06-30",
		AccountID: accountID, MonthlyContribution: 50000,
	})
	if err != nil {
		t.Fatal(err)
	}
	if goal.Saved != 0 || goal.Progress != 0 {
		t.Errorf("new goal = %+v", goal)
	}

	goal, err = svc.AddContribution(ctx, goals.ContributionInput{
		GoalID: goal.ID, Amount: 250000, Date: "2026-12-01", AccountID: accountID, Note: "Bonus",
	})
	if err != nil {
		t.Fatal(err)
	}
	goal, err = svc.AddContribution(ctx, goals.ContributionInput{
		GoalID: goal.ID, Amount: 250000, Date: "2026-12-05", AccountID: accountID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if goal.Saved != 500000 || goal.Progress != 50 {
		t.Errorf("after contributions = %+v", goal)
	}
	if len(goal.Contributions) != 2 {
		t.Errorf("history = %d", len(goal.Contributions))
	}

	withdrawn := goal.Contributions[0]
	goal, err = svc.WithdrawContribution(ctx, withdrawn.ID)
	if err != nil {
		t.Fatal(err)
	}
	if goal.Saved != 250000 || goal.Progress != 25 {
		t.Errorf("after withdraw = %+v", goal)
	}
	if len(goal.Contributions) != 1 {
		t.Errorf("history after withdraw = %d", len(goal.Contributions))
	}
	if _, err := svc.WithdrawContribution(ctx, withdrawn.ID); err == nil {
		t.Error("withdrew the same contribution twice")
	}
}

func TestGoalValidationAndArchive(t *testing.T) {
	_, svc, accountID := setup(t)
	ctx := context.Background()

	if _, err := svc.Create(ctx, goals.Input{Name: "", TargetAmount: 100}); err == nil {
		t.Error("accepted an empty goal name")
	}
	if _, err := svc.Create(ctx, goals.Input{Name: "Trip", TargetAmount: 0}); err == nil {
		t.Error("accepted a non-positive target")
	}
	if _, err := svc.Create(ctx, goals.Input{
		Name: "Trip", TargetAmount: 100, TargetDate: "not-a-date",
	}); err == nil {
		t.Error("accepted an invalid target date")
	}

	goal, err := svc.Create(ctx, goals.Input{
		Name: "Trip", TargetAmount: 300000, AccountID: accountID,
	})
	if err != nil {
		t.Fatal(err)
	}
	updated, err := svc.Update(ctx, goal.ID, goals.Input{
		Name: "Trip to Cox's Bazar", TargetAmount: 400000, AccountID: accountID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "Trip to Cox's Bazar" || updated.TargetAmount != 400000 {
		t.Errorf("updated = %+v", updated)
	}

	if err := svc.Delete(ctx, goal.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := svc.List(ctx); len(list) != 0 {
		t.Errorf("archived goal still listed: %d", len(list))
	}
	if _, err := svc.AddContribution(ctx, goals.ContributionInput{
		GoalID: goal.ID, Amount: 1000, Date: "2026-12-01", AccountID: accountID,
	}); err == nil {
		t.Error("added a contribution to an archived goal")
	}
}
