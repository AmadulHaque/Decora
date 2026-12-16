package servers

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/zalando/go-keyring"

	"decora/internal/apperr"
	"decora/internal/keymigrate"
)

const (
	keyringService       = "decora.servers"
	legacyKeyringService = "daystack.servers"
)

type Server struct {
	ID                 string `json:"id"`
	Name               string `json:"name"`
	Host               string `json:"host"`
	Port               int    `json:"port"`
	Username           string `json:"username"`
	AuthType           string `json:"authType"`
	KeyPath            string `json:"keyPath,omitempty"`
	SSHKeyID           string `json:"sshKeyId,omitempty"`
	UseAgent           bool   `json:"useAgent"`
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
	SSHKeyID      string `json:"sshKeyId,omitempty"`
	KeyPassphrase string `json:"keyPassphrase,omitempty"`
	UseAgent      bool   `json:"useAgent,omitempty"`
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
	SSHKeyID           string
	KeyPassphrase      string
	UseAgent           bool
	HostKeyFingerprint string
}

// SecretStore abstracts the OS keychain so tests can use an in-memory store.
type SecretStore interface {
	Set(service, user, secret string) error
	Get(service, user string) (string, error)
	Delete(service, user string) error
}

type keyringStore struct{}

func (keyringStore) Set(service, user, secret string) error {
	return keyring.Set(service, user, secret)
}

func (keyringStore) Get(service, user string) (string, error) {
	return keyring.Get(service, user)
}

func (keyringStore) Delete(service, user string) error {
	return keyring.Delete(service, user)
}

type Service struct {
	db      *sql.DB
	secrets SecretStore
}

func New(db *sql.DB) *Service {
	return &Service{db: db, secrets: keyringStore{}}
}

func NewWithSecrets(db *sql.DB, secrets SecretStore) *Service {
	return &Service{db: db, secrets: secrets}
}

const columns = `id, name, host, port, username, auth_type, COALESCE(key_path,''),
	COALESCE(ssh_key_id,''), use_agent, COALESCE(group_name,''), sort_order, has_secret,
	COALESCE(host_key_fingerprint,''), created_at, updated_at`

func scan(row interface{ Scan(...any) error }) (Server, error) {
	var s Server
	var useAgent, hasSecret int
	err := row.Scan(&s.ID, &s.Name, &s.Host, &s.Port, &s.Username, &s.AuthType,
		&s.KeyPath, &s.SSHKeyID, &useAgent, &s.GroupName, &s.SortOrder, &hasSecret,
		&s.HostKeyFingerprint, &s.CreatedAt, &s.UpdatedAt)
	s.UseAgent = useAgent == 1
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

	if in.AuthType == "password" && in.Password == "" {
		return Server{}, apperr.New("server_password_required", "password is required for password authentication")
	}

	hasSecret := false
	if in.AuthType == "password" && in.Password != "" {
		if err := s.secrets.Set(keyringService, secretAccount(id, "password"), in.Password); err != nil {
			return Server{}, apperr.New("keychain_error", "could not save the password to the OS keychain")
		}
		hasSecret = true
	}
	if in.AuthType == "key" && !in.UseAgent && in.KeyPassphrase != "" {
		if err := s.secrets.Set(keyringService, secretAccount(id, "passphrase"), in.KeyPassphrase); err != nil {
			return Server{}, apperr.New("keychain_error", "could not save the key passphrase to the OS keychain")
		}
		hasSecret = true
	}

	_, err := s.db.ExecContext(ctx, `INSERT INTO servers
		(id, name, host, port, username, auth_type, password, key_path, key_passphrase,
		 use_agent, has_secret, group_name, sort_order, created_at, updated_at, ssh_key_id)
		VALUES (?, ?, ?, ?, ?, ?, NULL, ?, NULL, ?, ?, ?, (SELECT COALESCE(MAX(sort_order),0)+1 FROM servers), ?, ?, ?)`,
		id, strings.TrimSpace(in.Name), strings.TrimSpace(in.Host), in.Port,
		strings.TrimSpace(in.Username), in.AuthType,
		nullIfEmpty(in.KeyPath), in.UseAgent, hasSecret,
		nullIfEmpty(in.GroupName), now, now, nullIfEmpty(in.SSHKeyID))
	if err != nil {
		s.deleteSecret(id, "password")
		s.deleteSecret(id, "passphrase")
		return Server{}, err
	}
	return s.Get(ctx, id)
}

func (s *Service) Update(ctx context.Context, id string, in Input) (Server, error) {
	if err := validate(in); err != nil {
		return Server{}, err
	}
	existing, err := s.Get(ctx, id)
	if err != nil {
		return Server{}, err
	}
	keepPassword := in.AuthType == "password" && in.Password == "" &&
		existing.AuthType == "password" && !existing.UseAgent && existing.HasSecret
	if in.AuthType == "password" && !keepPassword && in.Password == "" {
		return Server{}, apperr.New("server_password_required", "password is required for password authentication")
	}

	hasSecret := existing.HasSecret
	if in.UseAgent {
		hasSecret = false
	} else if in.AuthType == "password" {
		if existing.AuthType != "password" || existing.UseAgent {
			hasSecret = false
		}
		if in.Password != "" {
			if err := s.secrets.Set(keyringService, secretAccount(id, "password"), in.Password); err != nil {
				return Server{}, apperr.New("keychain_error", "could not save the password to the OS keychain")
			}
			hasSecret = true
		}
	} else if in.AuthType == "key" {
		if existing.AuthType != "key" || existing.UseAgent {
			hasSecret = false
		}
		if in.KeyPassphrase != "" {
			if err := s.secrets.Set(keyringService, secretAccount(id, "passphrase"), in.KeyPassphrase); err != nil {
				return Server{}, apperr.New("keychain_error", "could not save the key passphrase to the OS keychain")
			}
			hasSecret = true
		}
	}

	_, err = s.db.ExecContext(ctx, `UPDATE servers SET
		name = ?, host = ?, port = ?, username = ?, auth_type = ?, key_path = ?,
		password = NULL, key_passphrase = NULL, use_agent = ?, has_secret = ?,
		group_name = ?, updated_at = ?, ssh_key_id = ?
		WHERE id = ?`,
		strings.TrimSpace(in.Name), strings.TrimSpace(in.Host), in.Port,
		strings.TrimSpace(in.Username), in.AuthType, nullIfEmpty(in.KeyPath),
		in.UseAgent, hasSecret, nullIfEmpty(in.GroupName),
		time.Now().UTC().Format(time.RFC3339), nullIfEmpty(in.SSHKeyID), id)
	if err != nil {
		return Server{}, err
	}

	// Remove keychain entries that the new auth mode can no longer use.
	if in.UseAgent || in.AuthType != "password" {
		s.deleteSecret(id, "password")
	}
	if in.UseAgent || in.AuthType != "key" {
		s.deleteSecret(id, "passphrase")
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
	s.deleteSecret(id, "password")
	s.deleteSecret(id, "passphrase")
	return nil
}

// MigrateSecrets moves any legacy plaintext credentials into the OS keychain
// and nulls the SQLite columns. It also migrates old Daystack keychain entries
// to the Decora service: read old, write new, verify read-back, never delete
// the old entry. It is idempotent and never logs a secret.
func (s *Service) MigrateSecrets(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, `SELECT id, COALESCE(password,''), COALESCE(key_passphrase,'')
		FROM servers WHERE COALESCE(password,'') <> '' OR COALESCE(key_passphrase,'') <> ''`)
	if err != nil {
		return err
	}
	type legacy struct {
		id         string
		password   string
		passphrase string
	}
	var list []legacy
	for rows.Next() {
		var item legacy
		if err := rows.Scan(&item.id, &item.password, &item.passphrase); err != nil {
			rows.Close()
			return err
		}
		list = append(list, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	for _, item := range list {
		if item.password != "" {
			if err := s.secrets.Set(keyringService, secretAccount(item.id, "password"), item.password); err != nil {
				return apperr.New("keychain_error", "could not migrate a server password to the OS keychain")
			}
		}
		if item.passphrase != "" {
			if err := s.secrets.Set(keyringService, secretAccount(item.id, "passphrase"), item.passphrase); err != nil {
				return apperr.New("keychain_error", "could not migrate a key passphrase to the OS keychain")
			}
		}
		if _, err := s.db.ExecContext(ctx, `UPDATE servers
			SET password = NULL, key_passphrase = NULL, has_secret = 1 WHERE id = ?`, item.id); err != nil {
			return err
		}
	}

	if keymigrate.IsMigrated(s.db, keyringService) {
		return nil
	}
	rows, err = s.db.QueryContext(ctx, `SELECT id FROM servers WHERE has_secret = 1`)
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, id := range ids {
		for _, kind := range []string{"password", "passphrase"} {
			if _, _, err := keymigrate.Ensure(s.secrets, legacyKeyringService, keyringService,
				secretAccount(id, kind)); err != nil {
				return apperr.New("keychain_error",
					"could not migrate a server credential to the OS keychain: "+err.Error())
			}
		}
	}
	return keymigrate.MarkMigrated(s.db, keyringService)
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
	var useAgent, hasSecret int
	err := s.db.QueryRowContext(ctx, `SELECT id, name, host, port, username, auth_type,
		COALESCE(key_path,''), COALESCE(ssh_key_id,''), COALESCE(host_key_fingerprint,''), use_agent, has_secret
		FROM servers WHERE id = ?`, id).Scan(
		&c.ID, &c.Name, &c.Host, &c.Port, &c.Username, &c.AuthType,
		&c.KeyPath, &c.SSHKeyID, &c.HostKeyFingerprint, &useAgent, &hasSecret)
	if err == sql.ErrNoRows {
		return c, apperr.New("server_not_found", "server not found")
	}
	if err != nil {
		return c, err
	}
	c.UseAgent = useAgent == 1

	if c.AuthType == "password" && hasSecret == 1 {
		secret, err := s.getSecret(secretAccount(id, "password"))
		if err != nil && !errors.Is(err, keyring.ErrNotFound) {
			return c, apperr.New("keychain_error",
				"could not read the server password from the OS keychain: "+err.Error())
		}
		c.Password = secret
	}
	if c.AuthType == "key" && !c.UseAgent && hasSecret == 1 {
		secret, err := s.getSecret(secretAccount(id, "passphrase"))
		if err != nil && !errors.Is(err, keyring.ErrNotFound) {
			return c, apperr.New("keychain_error",
				"could not read the key passphrase from the OS keychain: "+err.Error())
		}
		c.KeyPassphrase = secret
	}
	return c, nil
}

// getSecret reads the new keychain entry and, before the one-time migration
// marker is set, migrates a missing entry from the legacy Daystack service.
func (s *Service) getSecret(account string) (string, error) {
	if s.secrets == nil {
		return "", errors.New("secure storage is unavailable")
	}
	if keymigrate.IsMigrated(s.db, keyringService) {
		value, err := s.secrets.Get(keyringService, account)
		if err != nil && keymigrate.IsNotFound(err) {
			return "", keyring.ErrNotFound
		}
		return value, err
	}
	value, found, err := keymigrate.Ensure(s.secrets, legacyKeyringService, keyringService, account)
	if err != nil {
		return "", err
	}
	if !found {
		return "", keyring.ErrNotFound
	}
	return value, nil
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
	res, err := s.db.ExecContext(ctx, `UPDATE servers SET host_key_fingerprint = NULL, updated_at = ?
		WHERE id = ?`, time.Now().UTC().Format(time.RFC3339), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return apperr.New("server_not_found", "server not found")
	}
	return nil
}

func (s *Service) deleteSecret(id, kind string) {
	_ = s.secrets.Delete(keyringService, secretAccount(id, kind))
}

func secretAccount(id, kind string) string {
	return "server:" + id + ":" + kind
}

func validate(in Input) error {
	if strings.TrimSpace(in.Name) == "" {
		return apperr.New("server_name_required", "server name is required")
	}
	return ValidateConnection(in)
}

// ValidateConnection checks the fields needed to open an SSH connection. The
// display name is ignored so unsaved form details can be tested before saving.
func ValidateConnection(in Input) error {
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
	if in.UseAgent && in.AuthType != "key" {
		return apperr.New("server_auth_invalid", "SSH agent requires key authentication")
	}
	if in.AuthType == "key" && !in.UseAgent &&
		strings.TrimSpace(in.KeyPath) == "" && strings.TrimSpace(in.SSHKeyID) == "" {
		return apperr.New("server_key_required", "choose an SSH key or a private key path")
	}
	return nil
}

func nullIfEmpty(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}
