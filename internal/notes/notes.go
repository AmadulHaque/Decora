package notes

import (
	"context"
	"database/sql"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"

	"daystack/internal/apperr"
)

type Meta struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Icon      string `json:"icon,omitempty"`
	ParentID  string `json:"parentId,omitempty"`
	Preview   string `json:"preview"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

type Note struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Content   string `json:"content"`
	Icon      string `json:"icon,omitempty"`
	ParentID  string `json:"parentId,omitempty"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

type Service struct {
	db *sql.DB
}

func New(db *sql.DB) *Service { return &Service{db: db} }

func (s *Service) List(ctx context.Context) ([]Meta, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, title, COALESCE(icon,''), COALESCE(parent_id,''),
		content, created_at, updated_at FROM notes WHERE deleted_at IS NULL ORDER BY sort_order, updated_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Meta{}
	for rows.Next() {
		var m Meta
		var content string
		if err := rows.Scan(&m.ID, &m.Title, &m.Icon, &m.ParentID, &content,
			&m.CreatedAt, &m.UpdatedAt); err != nil {
			return nil, err
		}
		m.Preview = preview(content)
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Service) Get(ctx context.Context, id string) (Note, error) {
	var n Note
	err := s.db.QueryRowContext(ctx, `SELECT id, title, content, COALESCE(icon,''), COALESCE(parent_id,''),
		created_at, updated_at FROM notes WHERE id = ? AND deleted_at IS NULL`, id).Scan(
		&n.ID, &n.Title, &n.Content, &n.Icon, &n.ParentID, &n.CreatedAt, &n.UpdatedAt)
	if err == sql.ErrNoRows {
		return Note{}, apperr.New("note_not_found", "note not found")
	}
	return n, err
}

func (s *Service) Create(ctx context.Context, title, content, icon string) (Note, error) {
	id := uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339)
	title = strings.TrimSpace(title)
	if title == "" {
		title = "Untitled"
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO notes
		(id, title, content, icon, sort_order, created_at, updated_at)
		VALUES (?, ?, ?, ?, 0, ?, ?)`,
		id, title, content, nullIfEmpty(icon), now, now)
	if err != nil {
		return Note{}, err
	}
	return s.Get(ctx, id)
}

func (s *Service) Update(ctx context.Context, id, title, content, icon string) (Note, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		title = "Untitled"
	}
	res, err := s.db.ExecContext(ctx, `UPDATE notes SET title = ?, content = ?, icon = COALESCE(?, icon),
		updated_at = ? WHERE id = ? AND deleted_at IS NULL`,
		title, content, nullIfEmpty(icon), time.Now().UTC().Format(time.RFC3339), id)
	if err != nil {
		return Note{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Note{}, apperr.New("note_not_found", "note not found")
	}
	return s.Get(ctx, id)
}

func (s *Service) Delete(ctx context.Context, id string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := s.db.ExecContext(ctx, `UPDATE notes SET deleted_at = ?, updated_at = ?
		WHERE id = ? AND deleted_at IS NULL`, now, now, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return apperr.New("note_not_found", "note not found")
	}
	return nil
}

// preview strips the most common markdown punctuation and collapses
// whitespace so the notes list reads like Notion's page previews.
func preview(content string) string {
	var b strings.Builder
	for _, r := range content {
		switch r {
		case '#', '*', '`', '>', '[', ']', '(', ')', '_', '~':
			continue
		default:
			b.WriteRune(r)
		}
	}
	text := strings.Join(strings.FieldsFunc(b.String(), unicode.IsSpace), " ")
	runes := []rune(text)
	if len(runes) > 140 {
		return string(runes[:140]) + "…"
	}
	return text
}

func nullIfEmpty(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}
