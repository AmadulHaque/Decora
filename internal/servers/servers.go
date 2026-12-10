package servers

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/google/uuid"

	"daystack/internal/apperr"
)

type Server struct {
	ID                 string `json:"id"`
	Name               string `json:"name"`
	Host               string `json:"host"`
	Port               int    `json:"port"`
	Username           string `json:"username"`
	AuthType           string `json:"authType"`
	KeyPath            string `json:"keyPath,omitempty"`
	GroupName          string `json:"groupName,omitempty"`
	SortOrder          int    `json:"sortOrder"`
	HasSecret          bool   `json:"hasSecret"`
	HostKeyFingerprint string `json:"hostKeyFingerprint,omitempty"`
	CreatedAt          string `json:"createdAt"`
	UpdatedAt          string `json:"updatedAt"`
}

type Input struct {
	Name          string `json:"name"`
	Host          string `json:"host"`
	Port          int    `json:"port"`
	Username      string `json:"username"`
	AuthType      string `json:"authType"`
	Password      string `json:"password,omitempty"`
	KeyPath       string `json:"keyPath,omitempty"`
	KeyPassphrase string `json:"keyPassphrase,omitempty"`
	GroupName     string `json:"groupName,omitempty"`
}

// Credentials is the internal connection material. It is never sent to the
// frontend; only the SSH layer reads it.
type Credentials struct {
	ID                 string
	Name               string
	Host               string
	Port               int
	Username           string
	AuthType           string
	Password           string
	KeyPath            string
	KeyPassphrase      string
	HostKeyFingerprint string
}

type Service struct {
	db *sql.DB
}

func New(db *sql.DB) *Service { return &Service{db: db} }

const columns = `id, name, host, port, username, auth_type, COALESCE(key_path,''),
	COALESCE(group_name,''), sort_order, COALESCE(password,'') <> '' OR COALESCE(key_passphrase,'') <> '',
	COALESCE(host_key_fingerprint,''), created_at, updated_at`

func scan(row interface{ Scan(...any) error }) (Server, error) {
	var s Server
	var hasSecret int
	err := row.Scan(&s.ID, &s.Name, &s.Host, &s.Port, &s.Username, &s.AuthType,
		&s.KeyPath, &s.GroupName, &s.SortOrder, &hasSecret, &s.HostKeyFingerprint,
		&s.CreatedAt, &s.UpdatedAt)
	s.HasSecret = hasSecret == 1
	return s, err
}

func (s *Service) List(ctx context.Context) ([]Server, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+columns+` FROM servers ORDER BY sort_order, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Server{}
	for rows.Next() {
		srv, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, srv)
	}
	return out, rows.Err()
}

func (s *Service) Get(ctx context.Context, id string) (Server, error) {
	srv, err := scan(s.db.QueryRowContext(ctx, `SELECT `+columns+` FROM servers WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return Server{}, apperr.New("server_not_found", "server not found")
	}
	return srv, err
}

func (s *Service) Create(ctx context.Context, in Input) (Server, error) {
	if err := validate(in); err != nil {
		return Server{}, err
	}
	id := uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := s.db.ExecContext(ctx, `INSERT INTO servers
		(id, name, host, port, username, auth_type, password, key_path, key_passphrase,
		 group_name, sort_order, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, (SELECT COALESCE(MAX(sort_order),0)+1 FROM servers), ?, ?)`,
		id, strings.TrimSpace(in.Name), strings.TrimSpace(in.Host), in.Port,
		strings.TrimSpace(in.Username), in.AuthType, nullIfEmpty(in.Password),
		nullIfEmpty(in.KeyPath), nullIfEmpty(in.KeyPassphrase), nullIfEmpty(in.GroupName), now, now)
	if err != nil {
		return Server{}, err
	}
	return s.Get(ctx, id)
}

func (s *Service) Update(ctx context.Context, id string, in Input) (Server, error) {
	if err := validate(in); err != nil {
		return Server{}, err
	}
	// Empty secrets mean "keep the stored value" so editing does not require
	// re-entering a password.
	_, err := s.db.ExecContext(ctx, `UPDATE servers SET
		name = ?, host = ?, port = ?, username = ?, auth_type = ?, key_path = ?,
		group_name = ?, password = COALESCE(?, password),
		key_passphrase = COALESCE(?, key_passphrase), updated_at = ?
		WHERE id = ?`,
		strings.TrimSpace(in.Name), strings.TrimSpace(in.Host), in.Port,
		strings.TrimSpace(in.Username), in.AuthType, nullIfEmpty(in.KeyPath),
		nullIfEmpty(in.GroupName), nullIfEmpty(in.Password), nullIfEmpty(in.KeyPassphrase),
		time.Now().UTC().Format(time.RFC3339), id)
	if err != nil {
		return Server{}, err
	}
	return s.Get(ctx, id)
}

func (s *Service) Delete(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM servers WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return apperr.New("server_not_found", "server not found")
	}
	return nil
}

func (s *Service) Reorder(ctx context.Context, ids []string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for i, id := range ids {
		if _, err := tx.ExecContext(ctx, `UPDATE servers SET sort_order = ?, updated_at = ? WHERE id = ?`,
			i+1, time.Now().UTC().Format(time.RFC3339), id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Credentials returns the secret material for the SSH layer.
func (s *Service) Credentials(ctx context.Context, id string) (Credentials, error) {
	var c Credentials
	err := s.db.QueryRowContext(ctx, `SELECT id, name, host, port, username, auth_type,
		COALESCE(password,''), COALESCE(key_path,''), COALESCE(key_passphrase,''),
		COALESCE(host_key_fingerprint,'') FROM servers WHERE id = ?`, id).Scan(
		&c.ID, &c.Name, &c.Host, &c.Port, &c.Username, &c.AuthType,
		&c.Password, &c.KeyPath, &c.KeyPassphrase, &c.HostKeyFingerprint)
	if err == sql.ErrNoRows {
		return c, apperr.New("server_not_found", "server not found")
	}
	return c, err
}

// SaveHostKey stores the first-seen SSH host key fingerprint (trust on first use).
func (s *Service) SaveHostKey(ctx context.Context, id, fingerprint string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE servers SET host_key_fingerprint = ?, updated_at = ? WHERE id = ?`,
		fingerprint, time.Now().UTC().Format(time.RFC3339), id)
	return err
}

// ClearHostKey forgets the pinned fingerprint so the next connection trusts
// the server again (use after a legitimate server re-key).
func (s *Service) ClearHostKey(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE servers SET host_key_fingerprint = NULL, updated_at = ? WHERE id = ?`,
		time.Now().UTC().Format(time.RFC3339), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return apperr.New("server_not_found", "server not found")
	}
	return nil
}

func validate(in Input) error {
	if strings.TrimSpace(in.Name) == "" {
		return apperr.New("server_name_required", "server name is required")
	}
	if strings.TrimSpace(in.Host) == "" {
		return apperr.New("server_host_required", "host is required")
	}
	if strings.TrimSpace(in.Username) == "" {
		return apperr.New("server_username_required", "username is required")
	}
	if in.Port <= 0 || in.Port > 65535 {
		return apperr.New("server_port_invalid", "port must be between 1 and 65535")
	}
	if in.AuthType != "password" && in.AuthType != "key" {
		return apperr.New("server_auth_invalid", "auth type must be password or key")
	}
	if in.AuthType == "key" && strings.TrimSpace(in.KeyPath) == "" {
		return apperr.New("server_key_required", "private key path is required")
	}
	return nil
}

func nullIfEmpty(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}
