package databases

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/zalando/go-keyring"

	"decora/internal/apperr"
)

const keyringService = "decora.databases"

// SecretStore abstracts the OS keychain so tests can use memory storage.
type SecretStore interface {
	Set(service, user, secret string) error
	Get(service, user string) (string, error)
	Delete(service, user string) error
}

type keyringStore struct{}

func (keyringStore) Set(service, user, secret string) error {
	return keyring.Set(service, user, secret)
}
func (keyringStore) Get(service, user string) (string, error) { return keyring.Get(service, user) }
func (keyringStore) Delete(service, user string) error        { return keyring.Delete(service, user) }

type Database struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Engine       string `json:"engine"`
	Host         string `json:"host"`
	Port         int    `json:"port"`
	Username     string `json:"username"`
	DatabaseName string `json:"databaseName"`
	FilePath     string `json:"filePath,omitempty"`
	ServerID     string `json:"serverId,omitempty"`
	SortOrder    int    `json:"sortOrder"`
	HasSecret    bool   `json:"hasSecret"`
	ReadOnly     bool   `json:"readOnly"`
	CreatedAt    string `json:"createdAt"`
	UpdatedAt    string `json:"updatedAt"`
}

type Input struct {
	Name         string `json:"name"`
	Engine       string `json:"engine"`
	Host         string `json:"host,omitempty"`
	Port         int    `json:"port,omitempty"`
	Username     string `json:"username,omitempty"`
	Password     string `json:"password,omitempty"`
	DatabaseName string `json:"databaseName,omitempty"`
	FilePath     string `json:"filePath,omitempty"`
	ServerID     string `json:"serverId,omitempty"`
	ReadOnly     bool   `json:"readOnly,omitempty"`
}

// Credentials is internal connection material, never returned to the UI.
type Credentials struct {
	ID           string
	Name         string
	Engine       string
	Host         string
	Port         int
	Username     string
	Password     string
	DatabaseName string
	FilePath     string
	ServerID     string
	ReadOnly     bool
}

type Service struct {
	db      *sql.DB
	secrets SecretStore
}

func New(db *sql.DB) *Service { return &Service{db: db, secrets: keyringStore{}} }

func NewWithSecrets(db *sql.DB, secrets SecretStore) *Service {
	if secrets == nil {
		secrets = keyringStore{}
	}
	return &Service{db: db, secrets: secrets}
}

const columns = `id, name, engine, host, port, username, COALESCE(database_name,''),
	COALESCE(file_path,''), COALESCE(server_id,''), sort_order, COALESCE(has_secret,0),
	COALESCE(read_only,0), created_at, updated_at`

func scan(row interface{ Scan(...any) error }) (Database, error) {
	var d Database
	var hasSecret, readOnly int
	err := row.Scan(&d.ID, &d.Name, &d.Engine, &d.Host, &d.Port, &d.Username,
		&d.DatabaseName, &d.FilePath, &d.ServerID, &d.SortOrder, &hasSecret, &readOnly,
		&d.CreatedAt, &d.UpdatedAt)
	d.HasSecret = hasSecret == 1
	d.ReadOnly = readOnly == 1
	return d, err
}

func (s *Service) List(ctx context.Context) ([]Database, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+columns+` FROM databases ORDER BY sort_order, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Database{}
	for rows.Next() {
		d, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Service) Get(ctx context.Context, id string) (Database, error) {
	d, err := scan(s.db.QueryRowContext(ctx, `SELECT `+columns+` FROM databases WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return Database{}, apperr.New("database_not_found", "database not found")
	}
	return d, err
}

func (s *Service) Create(ctx context.Context, in Input) (Database, error) {
	in = normalise(in)
	if err := validate(in); err != nil {
		return Database{}, err
	}
	id := uuid.NewString()
	hasSecret := false
	if strings.TrimSpace(in.Password) != "" {
		if err := s.secrets.Set(keyringService, id, in.Password); err != nil {
			return Database{}, fmt.Errorf("could not store the database password in the OS keychain: %w", err)
		}
		hasSecret = true
	}
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := s.db.ExecContext(ctx, `INSERT INTO databases
		(id, name, engine, host, port, username, password, database_name, file_path,
		 server_id, sort_order, read_only, has_secret, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, NULL, ?, ?, ?, (SELECT COALESCE(MAX(sort_order),0)+1 FROM databases), ?, ?, ?, ?)`,
		id, strings.TrimSpace(in.Name), in.Engine, strings.TrimSpace(in.Host), in.Port,
		strings.TrimSpace(in.Username), strings.TrimSpace(in.DatabaseName),
		nullIfEmpty(in.FilePath), nullIfEmpty(in.ServerID), boolInt(in.ReadOnly), boolInt(hasSecret), now, now)
	if err != nil {
		if hasSecret {
			_ = s.secrets.Delete(keyringService, id)
		}
		return Database{}, err
	}
	return s.Get(ctx, id)
}

func (s *Service) Update(ctx context.Context, id string, in Input) (Database, error) {
	in = normalise(in)
	if err := validate(in); err != nil {
		return Database{}, err
	}
	existing, err := s.Get(ctx, id)
	if err != nil {
		return Database{}, err
	}
	hasSecret := existing.HasSecret
	if strings.TrimSpace(in.Password) != "" {
		if err := s.secrets.Set(keyringService, id, in.Password); err != nil {
			return Database{}, fmt.Errorf("could not store the database password in the OS keychain: %w", err)
		}
		hasSecret = true
	}
	_, err = s.db.ExecContext(ctx, `UPDATE databases SET
		name = ?, engine = ?, host = ?, port = ?, username = ?, database_name = ?,
		file_path = ?, server_id = ?, password = NULL, read_only = ?, has_secret = ?, updated_at = ?
		WHERE id = ?`,
		strings.TrimSpace(in.Name), in.Engine, strings.TrimSpace(in.Host), in.Port,
		strings.TrimSpace(in.Username), strings.TrimSpace(in.DatabaseName), nullIfEmpty(in.FilePath),
		nullIfEmpty(in.ServerID), boolInt(in.ReadOnly), boolInt(hasSecret),
		time.Now().UTC().Format(time.RFC3339), id)
	if err != nil {
		return Database{}, err
	}
	return s.Get(ctx, id)
}

func (s *Service) Delete(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM databases WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return apperr.New("database_not_found", "database not found")
	}
	if err := s.secrets.Delete(keyringService, id); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return fmt.Errorf("connection deleted, but removing its keychain password failed: %w", err)
	}
	return nil
}

func (s *Service) Credentials(ctx context.Context, id string) (Credentials, error) {
	var c Credentials
	var hasSecret, readOnly int
	err := s.db.QueryRowContext(ctx, `SELECT id, name, engine, host, port, username,
		COALESCE(database_name,''), COALESCE(file_path,''), COALESCE(server_id,''),
		COALESCE(has_secret,0), COALESCE(read_only,0)
		FROM databases WHERE id = ?`, id).Scan(&c.ID, &c.Name, &c.Engine, &c.Host,
		&c.Port, &c.Username, &c.DatabaseName, &c.FilePath, &c.ServerID, &hasSecret, &readOnly)
	if err == sql.ErrNoRows {
		return c, apperr.New("database_not_found", "database not found")
	}
	if err != nil {
		return c, err
	}
	c.ReadOnly = readOnly == 1
	if hasSecret == 1 {
		secret, err := s.secrets.Get(keyringService, id)
		if err != nil {
			return c, fmt.Errorf("the saved password for “%s” was not found in the OS keychain; edit the connection and enter the password again", c.Name)
		}
		c.Password = secret
	}
	return c, nil
}

// DraftCredentials builds connection credentials for testing a form before it
// is saved. For an existing connection a blank password keeps the keychain
// password, matching the edit form's "leave blank to keep" behaviour.
func (s *Service) DraftCredentials(ctx context.Context, id string, in Input) (Credentials, error) {
	var base Credentials
	if strings.TrimSpace(id) != "" {
		existing, err := s.Credentials(ctx, id)
		if err != nil && err.Error() != "database not found" {
			return base, err
		}
		base = existing
	}
	in = normalise(in)
	if err := validate(in); err != nil {
		return base, err
	}
	c := Credentials{
		ID: id, Name: strings.TrimSpace(in.Name), Engine: in.Engine, Host: strings.TrimSpace(in.Host),
		Port: in.Port, Username: strings.TrimSpace(in.Username), Password: in.Password,
		DatabaseName: strings.TrimSpace(in.DatabaseName), FilePath: strings.TrimSpace(in.FilePath),
		ServerID: strings.TrimSpace(in.ServerID), ReadOnly: in.ReadOnly,
	}
	if strings.TrimSpace(c.Password) == "" {
		c.Password = base.Password
	}
	return c, nil
}

// MigrateSecrets moves any legacy plaintext passwords from SQLite into the OS
// keychain and clears the plaintext column. Safe to run repeatedly.
func (s *Service) MigrateSecrets(ctx context.Context) (int, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, password FROM databases
		WHERE password IS NOT NULL AND password <> ''`)
	if err != nil {
		return 0, err
	}
	type legacy struct{ id, password string }
	var items []legacy
	for rows.Next() {
		var item legacy
		if err := rows.Scan(&item.id, &item.password); err != nil {
			rows.Close()
			return 0, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	rows.Close()
	migrated := 0
	for _, item := range items {
		if err := s.secrets.Set(keyringService, item.id, item.password); err != nil {
			return migrated, fmt.Errorf("could not migrate database password to the OS keychain: %w", err)
		}
		if _, err := s.db.ExecContext(ctx, `UPDATE databases SET password = NULL, has_secret = 1 WHERE id = ?`, item.id); err != nil {
			return migrated, err
		}
		migrated++
	}
	return migrated, nil
}

func normalise(in Input) Input {
	if in.Engine == "sqlite" {
		in.Host, in.Port, in.Username, in.Password = "", 0, "", ""
		return in
	}
	if in.Port == 0 {
		if in.Engine == "mysql" {
			in.Port = 3306
		} else {
			in.Port = 5432
		}
	}
	return in
}

func validate(in Input) error {
	if strings.TrimSpace(in.Name) == "" {
		return apperr.New("database_name_required", "connection name is required")
	}
	switch in.Engine {
	case "sqlite":
		if strings.TrimSpace(in.FilePath) == "" {
			return apperr.New("database_file_required", "database file path is required")
		}
	case "postgresql", "mysql":
		if strings.TrimSpace(in.Host) == "" {
			return apperr.New("database_host_required", "host is required")
		}
		if strings.TrimSpace(in.Username) == "" {
			return apperr.New("database_user_required", "username is required")
		}
		if strings.TrimSpace(in.DatabaseName) == "" {
			return apperr.New("database_db_required", "database name is required")
		}
	default:
		return apperr.New("database_engine_invalid", "engine must be postgresql, mysql or sqlite")
	}
	return nil
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func nullIfEmpty(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}
