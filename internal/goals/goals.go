package goals

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/google/uuid"

	"daystack/internal/apperr"
)

type Contribution struct {
	ID          string `json:"id"`
	GoalID      string `json:"goalId"`
	Amount      int64  `json:"amount"`
	Date        string `json:"date"`
	AccountID   string `json:"accountId"`
	AccountName string `json:"accountName"`
	Note        string `json:"note,omitempty"`
	CreatedAt   string `json:"createdAt"`
}

type Goal struct {
	ID                  string         `json:"id"`
	Name                string         `json:"name"`
	TargetAmount        int64          `json:"targetAmount"`
	TargetDate          string         `json:"targetDate,omitempty"`
	AccountID           string         `json:"accountId,omitempty"`
	AccountName         string         `json:"accountName,omitempty"`
	MonthlyContribution int64          `json:"monthlyContribution"`
	IsArchived          bool           `json:"isArchived"`
	Saved               int64          `json:"saved"`
	Progress            float64        `json:"progress"`
	Contributions       []Contribution `json:"contributions"`
	CreatedAt           string         `json:"createdAt"`
	UpdatedAt           string         `json:"updatedAt"`
}

type Input struct {
	Name                string `json:"name"`
	TargetAmount        int64  `json:"targetAmount"`
	TargetDate          string `json:"targetDate,omitempty"`
	AccountID           string `json:"accountId,omitempty"`
	MonthlyContribution int64  `json:"monthlyContribution"`
}

type ContributionInput struct {
	GoalID    string `json:"goalId"`
	Amount    int64  `json:"amount"`
	Date      string `json:"date"`
	AccountID string `json:"accountId"`
	Note      string `json:"note,omitempty"`
}

type Service struct {
	db *sql.DB
}

func New(db *sql.DB) *Service { return &Service{db: db} }

func (s *Service) List(ctx context.Context) ([]Goal, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT g.id, g.name, g.target_amount,
		COALESCE(g.target_date,''), COALESCE(g.account_id,''), COALESCE(a.name,''),
		COALESCE(g.monthly_contribution,0), g.is_archived, g.created_at, g.updated_at
		FROM goals g LEFT JOIN accounts a ON a.id = g.account_id
		WHERE g.is_archived = 0
		ORDER BY COALESCE(g.target_date,'9999-12-31'), g.name`)
	if err != nil {
		return nil, err
	}
	out := []Goal{}
	for rows.Next() {
		var g Goal
		var archived int
		if err := rows.Scan(&g.ID, &g.Name, &g.TargetAmount, &g.TargetDate, &g.AccountID,
			&g.AccountName, &g.MonthlyContribution, &archived, &g.CreatedAt, &g.UpdatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		g.IsArchived = archived == 1
		g.Contributions = []Contribution{}
		out = append(out, g)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	byGoal := map[string][]Contribution{}
	contribRows, err := s.db.QueryContext(ctx, `SELECT gc.id, gc.goal_id, gc.amount, gc.date,
		gc.account_id, COALESCE(a.name,''), COALESCE(gc.note,''), gc.created_at
		FROM goal_contributions gc
		JOIN goals g ON g.id = gc.goal_id
		LEFT JOIN accounts a ON a.id = gc.account_id
		WHERE gc.deleted_at IS NULL AND g.is_archived = 0
		ORDER BY gc.date DESC, gc.created_at DESC`)
	if err != nil {
		return nil, err
	}
	for contribRows.Next() {
		var c Contribution
		if err := contribRows.Scan(&c.ID, &c.GoalID, &c.Amount, &c.Date, &c.AccountID,
			&c.AccountName, &c.Note, &c.CreatedAt); err != nil {
			contribRows.Close()
			return nil, err
		}
		byGoal[c.GoalID] = append(byGoal[c.GoalID], c)
	}
	if err := contribRows.Err(); err != nil {
		contribRows.Close()
		return nil, err
	}
	contribRows.Close()

	for i := range out {
		g := &out[i]
		g.Contributions = byGoal[g.ID]
		if g.Contributions == nil {
			g.Contributions = []Contribution{}
		}
		for _, c := range g.Contributions {
			g.Saved += c.Amount
		}
		if g.TargetAmount > 0 {
			g.Progress = float64(g.Saved) / float64(g.TargetAmount) * 100
		}
	}
	return out, nil
}

func (s *Service) Get(ctx context.Context, id string) (Goal, error) {
	list, err := s.List(ctx)
	if err != nil {
		return Goal{}, err
	}
	for _, g := range list {
		if g.ID == id {
			return g, nil
		}
	}
	return Goal{}, apperr.New("goal_not_found", "goal not found")
}

func (s *Service) Create(ctx context.Context, in Input) (Goal, error) {
	if err := validate(in); err != nil {
		return Goal{}, err
	}
	id := uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := s.db.ExecContext(ctx, `INSERT INTO goals
		(id, name, target_amount, target_date, account_id, monthly_contribution,
		 is_archived, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, 0, ?, ?)`,
		id, strings.TrimSpace(in.Name), in.TargetAmount, nullIfEmpty(in.TargetDate),
		nullIfEmpty(in.AccountID), nullInt(in.MonthlyContribution), now, now)
	if err != nil {
		return Goal{}, err
	}
	return s.Get(ctx, id)
}

func (s *Service) Update(ctx context.Context, id string, in Input) (Goal, error) {
	if err := validate(in); err != nil {
		return Goal{}, err
	}
	res, err := s.db.ExecContext(ctx, `UPDATE goals SET
		name = ?, target_amount = ?, target_date = ?, account_id = ?,
		monthly_contribution = ?, updated_at = ?
		WHERE id = ? AND is_archived = 0`,
		strings.TrimSpace(in.Name), in.TargetAmount, nullIfEmpty(in.TargetDate),
		nullIfEmpty(in.AccountID), nullInt(in.MonthlyContribution),
		time.Now().UTC().Format(time.RFC3339), id)
	if err != nil {
		return Goal{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Goal{}, apperr.New("goal_not_found", "goal not found")
	}
	return s.Get(ctx, id)
}

// Delete archives a goal. Its contribution history is kept.
func (s *Service) Delete(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE goals SET is_archived = 1, updated_at = ?
		WHERE id = ? AND is_archived = 0`, time.Now().UTC().Format(time.RFC3339), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return apperr.New("goal_not_found", "goal not found")
	}
	return nil
}

func (s *Service) AddContribution(ctx context.Context, in ContributionInput) (Goal, error) {
	if in.Amount <= 0 {
		return Goal{}, apperr.New("goal_amount_invalid", "contribution must be positive")
	}
	if _, err := time.Parse("2006-01-02", in.Date); err != nil {
		return Goal{}, apperr.New("goal_date_invalid", "date must be YYYY-MM-DD")
	}
	if strings.TrimSpace(in.AccountID) == "" {
		return Goal{}, apperr.New("account_required", "account is required")
	}
	var active int
	err := s.db.QueryRowContext(ctx, `SELECT is_archived FROM goals WHERE id = ?`, in.GoalID).Scan(&active)
	if err == sql.ErrNoRows {
		return Goal{}, apperr.New("goal_not_found", "goal not found")
	}
	if err != nil {
		return Goal{}, err
	}
	if active == 1 {
		return Goal{}, apperr.New("goal_not_found", "goal not found")
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO goal_contributions
		(id, goal_id, account_id, amount, date, note, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		uuid.NewString(), in.GoalID, in.AccountID, in.Amount, in.Date,
		nullIfEmpty(in.Note), time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		return Goal{}, err
	}
	return s.Get(ctx, in.GoalID)
}

// WithdrawContribution removes one contribution (soft delete) and returns the
// updated goal. The contribution history records what was saved.
func (s *Service) WithdrawContribution(ctx context.Context, contributionID string) (Goal, error) {
	var goalID string
	err := s.db.QueryRowContext(ctx, `SELECT goal_id FROM goal_contributions
		WHERE id = ? AND deleted_at IS NULL`, contributionID).Scan(&goalID)
	if err == sql.ErrNoRows {
		return Goal{}, apperr.New("contribution_not_found", "contribution not found")
	}
	if err != nil {
		return Goal{}, err
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE goal_contributions SET deleted_at = ?
		WHERE id = ?`, time.Now().UTC().Format(time.RFC3339), contributionID); err != nil {
		return Goal{}, err
	}
	return s.Get(ctx, goalID)
}

func validate(in Input) error {
	if strings.TrimSpace(in.Name) == "" {
		return apperr.New("goal_name_required", "goal name is required")
	}
	if in.TargetAmount <= 0 {
		return apperr.New("goal_target_invalid", "target amount must be positive")
	}
	if in.TargetDate != "" {
		if _, err := time.Parse("2006-01-02", in.TargetDate); err != nil {
			return apperr.New("goal_date_invalid", "target date must be YYYY-MM-DD")
		}
	}
	if in.MonthlyContribution < 0 {
		return apperr.New("goal_contribution_invalid", "monthly contribution cannot be negative")
	}
	return nil
}

func nullIfEmpty(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}

func nullInt(v int64) any {
	if v <= 0 {
		return nil
	}
	return v
}
