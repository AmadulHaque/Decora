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
	FolderID  string `json:"folderId,omitempty"`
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
	FolderID  string `json:"folderId,omitempty"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

type Folder struct {
	ID          string `json:"id"`
	ParentID    string `json:"parentId,omitempty"`
	Name        string `json:"name"`
	SortOrder   int    `json:"sortOrder"`
	CreatedAt   string `json:"createdAt"`
	UpdatedAt   string `json:"updatedAt"`
	PageCount   int    `json:"pageCount"`
	FolderCount int    `json:"folderCount"`
}

type SearchResult struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Preview    string `json:"preview"`
	FolderID   string `json:"folderId,omitempty"`
	FolderPath string `json:"folderPath"`
}

type Service struct {
	db *sql.DB
}

func New(db *sql.DB) *Service { return &Service{db: db} }

func (s *Service) List(ctx context.Context) ([]Meta, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, title, COALESCE(icon,''), COALESCE(parent_id,''),
		COALESCE(folder_id,''), content, created_at, updated_at
		FROM notes WHERE deleted_at IS NULL ORDER BY sort_order, updated_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Meta{}
	for rows.Next() {
		var m Meta
		var content string
		if err := rows.Scan(&m.ID, &m.Title, &m.Icon, &m.ParentID, &m.FolderID, &content,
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
		COALESCE(folder_id,''), created_at, updated_at
		FROM notes WHERE id = ? AND deleted_at IS NULL`, id).Scan(
		&n.ID, &n.Title, &n.Content, &n.Icon, &n.ParentID, &n.FolderID, &n.CreatedAt, &n.UpdatedAt)
	if err == sql.ErrNoRows {
		return Note{}, apperr.New("note_not_found", "note not found")
	}
	return n, err
}

func (s *Service) Create(ctx context.Context, title, content, icon string) (Note, error) {
	return s.CreateIn(ctx, "", title, content, icon)
}

// CreateIn creates a page inside a folder (empty folderID = root).
func (s *Service) CreateIn(ctx context.Context, folderID, title, content, icon string) (Note, error) {
	if err := s.ensureFolder(ctx, folderID); err != nil {
		return Note{}, err
	}
	id := uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339)
	title = strings.TrimSpace(title)
	if title == "" {
		title = "Untitled"
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO notes
		(id, title, content, icon, folder_id, sort_order, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, 0, ?, ?)`,
		id, title, content, nullIfEmpty(icon), nullIfEmpty(folderID), now, now)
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

// MoveNote files a page under a folder (empty folderID = root).
func (s *Service) MoveNote(ctx context.Context, id, folderID string) error {
	if err := s.ensureFolder(ctx, folderID); err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `UPDATE notes SET folder_id = ?, updated_at = ?
		WHERE id = ? AND deleted_at IS NULL`,
		nullIfEmpty(folderID), time.Now().UTC().Format(time.RFC3339), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return apperr.New("note_not_found", "note not found")
	}
	return nil
}

func (s *Service) ListFolders(ctx context.Context) ([]Folder, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT f.id, COALESCE(f.parent_folder_id,''), f.name,
		f.sort_order, f.created_at, f.updated_at,
		(SELECT COUNT(*) FROM notes n WHERE n.folder_id = f.id AND n.deleted_at IS NULL),
		(SELECT COUNT(*) FROM note_folders c WHERE c.parent_folder_id = f.id)
		FROM note_folders f ORDER BY f.sort_order, f.name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Folder{}
	for rows.Next() {
		var f Folder
		if err := rows.Scan(&f.ID, &f.ParentID, &f.Name, &f.SortOrder, &f.CreatedAt, &f.UpdatedAt,
			&f.PageCount, &f.FolderCount); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (s *Service) CreateFolder(ctx context.Context, name, parentID string) (Folder, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Folder{}, apperr.New("note_folder_name_required", "folder name is required")
	}
	if err := s.ensureFolder(ctx, parentID); err != nil {
		return Folder{}, err
	}
	id := uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339)
	order, err := s.nextFolderOrder(ctx, parentID)
	if err != nil {
		return Folder{}, err
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO note_folders
		(id, parent_folder_id, name, sort_order, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		id, nullIfEmpty(parentID), name, order, now, now); err != nil {
		return Folder{}, err
	}
	return s.GetFolder(ctx, id)
}

func (s *Service) RenameFolder(ctx context.Context, id, name string) (Folder, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Folder{}, apperr.New("note_folder_name_required", "folder name is required")
	}
	res, err := s.db.ExecContext(ctx, `UPDATE note_folders SET name = ?, updated_at = ? WHERE id = ?`,
		name, time.Now().UTC().Format(time.RFC3339), id)
	if err != nil {
		return Folder{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Folder{}, apperr.New("note_folder_not_found", "folder not found")
	}
	return s.GetFolder(ctx, id)
}

// MoveFolder reparents a folder. Moving into itself or a descendant is
// rejected so the tree can never cycle.
func (s *Service) MoveFolder(ctx context.Context, id, parentID string) error {
	if id == strings.TrimSpace(parentID) {
		return apperr.New("note_folder_cycle", "a folder cannot move inside itself")
	}
	if err := s.ensureFolder(ctx, parentID); err != nil {
		return err
	}
	current := strings.TrimSpace(parentID)
	seen := map[string]bool{}
	for current != "" {
		if current == id {
			return apperr.New("note_folder_cycle", "a folder cannot move inside itself")
		}
		if seen[current] {
			break
		}
		seen[current] = true
		parent, err := s.parentOf(ctx, current)
		if err != nil {
			return err
		}
		current = parent
	}
	order, err := s.nextFolderOrder(ctx, parentID)
	if err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `UPDATE note_folders SET parent_folder_id = ?, sort_order = ?,
		updated_at = ? WHERE id = ?`,
		nullIfEmpty(parentID), order, time.Now().UTC().Format(time.RFC3339), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return apperr.New("note_folder_not_found", "folder not found")
	}
	return nil
}

// DeleteFolder removes a folder. mode "delete" also removes everything inside
// (pages are soft-deleted); any other mode moves contents up to the parent.
func (s *Service) DeleteFolder(ctx context.Context, id, mode string) error {
	var parentID string
	err := s.db.QueryRowContext(ctx, `SELECT COALESCE(parent_folder_id,'') FROM note_folders WHERE id = ?`,
		id).Scan(&parentID)
	if err == sql.ErrNoRows {
		return apperr.New("note_folder_not_found", "folder not found")
	}
	if err != nil {
		return err
	}
	now := time.Now().UTC().Format(time.RFC3339)

	if strings.TrimSpace(mode) == "delete" {
		ids, err := s.folderSubtree(ctx, id)
		if err != nil {
			return err
		}
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
		args := make([]any, 0, len(ids)*2+2)
		args = append(args, now, now)
		for _, folderID := range ids {
			args = append(args, folderID)
		}
		if _, err := s.db.ExecContext(ctx, `UPDATE notes SET deleted_at = ?, updated_at = ?
			WHERE deleted_at IS NULL AND folder_id IN (`+placeholders+`)`, args...); err != nil {
			return err
		}
		for _, folderID := range ids {
			if _, err := s.db.ExecContext(ctx, `DELETE FROM note_folders WHERE id = ?`, folderID); err != nil {
				return err
			}
		}
		return nil
	}

	if _, err := s.db.ExecContext(ctx, `UPDATE notes SET folder_id = ?, updated_at = ?
		WHERE folder_id = ? AND deleted_at IS NULL`, nullIfEmpty(parentID), now, id); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE note_folders SET parent_folder_id = ?, updated_at = ?
		WHERE parent_folder_id = ?`, nullIfEmpty(parentID), now, id); err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM note_folders WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return apperr.New("note_folder_not_found", "folder not found")
	}
	return nil
}

func (s *Service) GetFolder(ctx context.Context, id string) (Folder, error) {
	var f Folder
	err := s.db.QueryRowContext(ctx, `SELECT f.id, COALESCE(f.parent_folder_id,''), f.name,
		f.sort_order, f.created_at, f.updated_at,
		(SELECT COUNT(*) FROM notes n WHERE n.folder_id = f.id AND n.deleted_at IS NULL),
		(SELECT COUNT(*) FROM note_folders c WHERE c.parent_folder_id = f.id)
		FROM note_folders f WHERE f.id = ?`, id).Scan(
		&f.ID, &f.ParentID, &f.Name, &f.SortOrder, &f.CreatedAt, &f.UpdatedAt, &f.PageCount, &f.FolderCount)
	if err == sql.ErrNoRows {
		return Folder{}, apperr.New("note_folder_not_found", "folder not found")
	}
	return f, err
}

// Search matches titles and bodies, newest first, and reports the folder path.
func (s *Service) Search(ctx context.Context, query string) ([]SearchResult, error) {
	query = strings.TrimSpace(query)
	out := []SearchResult{}
	if query == "" {
		return out, nil
	}
	like := "%" + query + "%"
	rows, err := s.db.QueryContext(ctx, `SELECT id, title, content, COALESCE(folder_id,'')
		FROM notes WHERE deleted_at IS NULL AND (title LIKE ? OR content LIKE ?)
		ORDER BY updated_at DESC LIMIT 100`, like, like)
	if err != nil {
		return nil, err
	}
	var pending []SearchResult
	for rows.Next() {
		var item SearchResult
		var content string
		if err := rows.Scan(&item.ID, &item.Title, &content, &item.FolderID); err != nil {
			rows.Close()
			return nil, err
		}
		item.Preview = preview(content)
		pending = append(pending, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	paths := map[string]string{}
	for _, item := range pending {
		if _, ok := paths[item.FolderID]; !ok {
			paths[item.FolderID] = s.folderPath(ctx, item.FolderID)
		}
		item.FolderPath = paths[item.FolderID]
		out = append(out, item)
	}
	return out, nil
}

func (s *Service) folderPath(ctx context.Context, folderID string) string {
	parts := []string{}
	seen := map[string]bool{}
	current := strings.TrimSpace(folderID)
	for current != "" && !seen[current] {
		seen[current] = true
		var name, parent string
		err := s.db.QueryRowContext(ctx, `SELECT name, COALESCE(parent_folder_id,'')
			FROM note_folders WHERE id = ?`, current).Scan(&name, &parent)
		if err != nil {
			break
		}
		parts = append([]string{name}, parts...)
		current = parent
	}
	return strings.Join(append([]string{"Notes"}, parts...), " / ")
}

func (s *Service) folderSubtree(ctx context.Context, id string) ([]string, error) {
	ids := []string{id}
	for i := 0; i < len(ids); i++ {
		rows, err := s.db.QueryContext(ctx, `SELECT id FROM note_folders WHERE parent_folder_id = ?`, ids[i])
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var child string
			if err := rows.Scan(&child); err != nil {
				rows.Close()
				return nil, err
			}
			ids = append(ids, child)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}
	return ids, nil
}

func (s *Service) ensureFolder(ctx context.Context, id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil
	}
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM note_folders WHERE id = ?`, id).Scan(&count); err != nil {
		return err
	}
	if count == 0 {
		return apperr.New("note_folder_not_found", "folder not found")
	}
	return nil
}

func (s *Service) parentOf(ctx context.Context, id string) (string, error) {
	var parent string
	err := s.db.QueryRowContext(ctx, `SELECT COALESCE(parent_folder_id,'') FROM note_folders WHERE id = ?`, id).Scan(&parent)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return parent, err
}

func (s *Service) nextFolderOrder(ctx context.Context, parentID string) (int, error) {
	var order int
	err := s.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(sort_order),0)+1 FROM note_folders
		WHERE COALESCE(parent_folder_id,'') = ?`, strings.TrimSpace(parentID)).Scan(&order)
	return order, err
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
