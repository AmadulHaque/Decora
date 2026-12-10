package tasks

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/google/uuid"

	"daystack/internal/apperr"
)

type Task struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Done      bool   `json:"done"`
	SortOrder int    `json:"sortOrder"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

type Service struct {
	db *sql.DB
}

func New(db *sql.DB) *Service { return &Service{db: db} }

func (s *Service) List(ctx context.Context) ([]Task, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, title, done, sort_order, created_at, updated_at
		FROM tasks ORDER BY done, sort_order, created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Task{}
	for rows.Next() {
		var t Task
		var done int
		if err := rows.Scan(&t.ID, &t.Title, &done, &t.SortOrder, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		t.Done = done == 1
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Service) Create(ctx context.Context, title string) (Task, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return Task{}, apperr.New("task_title_required", "task title is required")
	}
	id := uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := s.db.ExecContext(ctx, `INSERT INTO tasks (id, title, done, sort_order, created_at, updated_at)
		VALUES (?, ?, 0, (SELECT COALESCE(MAX(sort_order),0)+1 FROM tasks), ?, ?)`, id, title, now, now)
	if err != nil {
		return Task{}, err
	}
	return s.get(ctx, id)
}

func (s *Service) SetDone(ctx context.Context, id string, done bool) error {
	flag := 0
	if done {
		flag = 1
	}
	res, err := s.db.ExecContext(ctx, `UPDATE tasks SET done = ?, updated_at = ? WHERE id = ?`,
		flag, time.Now().UTC().Format(time.RFC3339), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return apperr.New("task_not_found", "task not found")
	}
	return nil
}

func (s *Service) Delete(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM tasks WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return apperr.New("task_not_found", "task not found")
	}
	return nil
}

func (s *Service) get(ctx context.Context, id string) (Task, error) {
	var t Task
	var done int
	err := s.db.QueryRowContext(ctx, `SELECT id, title, done, sort_order, created_at, updated_at
		FROM tasks WHERE id = ?`, id).Scan(&t.ID, &t.Title, &done, &t.SortOrder, &t.CreatedAt, &t.UpdatedAt)
	if err == sql.ErrNoRows {
		return Task{}, apperr.New("task_not_found", "task not found")
	}
	t.Done = done == 1
	return t, err
}
