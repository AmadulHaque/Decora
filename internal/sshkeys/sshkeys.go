package sshkeys

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/zalando/go-keyring"

	"decora/internal/apperr"
	"decora/internal/keymigrate"
)

const (
	keyringService       = "decora.sshkeys"
	legacyKeyringService = "daystack.sshkeys"
)

// Key is the metadata stored in SQLite. It never contains private key
// material or a passphrase.
type Key struct {
	ID                  string    `json:"id"`
	Name                string    `json:"name"`
	Type                string    `json:"type"`
	Fingerprint         string    `json:"fingerprint"`
	PublicKey           string    `json:"publicKey"`
	Comment             string    `json:"comment,omitempty"`
	HasPrivate          bool      `json:"hasPrivate"`
	PassphraseProtected bool      `json:"passphraseProtected"`
	CreatedAt           string    `json:"createdAt"`
	LastUsedAt          string    `json:"lastUsedAt,omitempty"`
	Installs            []Install `json:"installs"`
}

// Install records where a public key was installed through Decora.
type Install struct {
	ID             string `json:"id"`
	KeyID          string `json:"keyId"`
	ServerID       string `json:"serverId"`
	ServerName     string `json:"serverName,omitempty"`
	RemoteUser     string `json:"remoteUser"`
	InstalledAt    string `json:"installedAt"`
	LastVerifiedAt string `json:"lastVerifiedAt,omitempty"`
}

type CreateInput struct {
	Name       string `json:"name"`
	Type       string `json:"type"`
	Comment    string `json:"comment"`
	Passphrase string `json:"passphrase"`
}

type ImportInput struct {
	Name       string `json:"name"`
	PrivateKey string `json:"privateKey"`
	Passphrase string `json:"passphrase"`
	Comment    string `json:"comment"`
}

type PublicInput struct {
	Name      string `json:"name"`
	PublicKey string `json:"publicKey"`
	Comment   string `json:"comment"`
}

// SecretStore abstracts the OS keychain so tests can run without one.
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
	remote  Remote

	mu          sync.Mutex
	passphrases map[string]string
}

func New(db *sql.DB) *Service {
	return &Service{db: db, secrets: keyringStore{}, passphrases: map[string]string{}}
}

func NewWithSecrets(db *sql.DB, secrets SecretStore) *Service {
	return &Service{db: db, secrets: secrets, passphrases: map[string]string{}}
}

const keyColumns = `id, name, key_type, COALESCE(comment,''), fingerprint_sha256, public_key,
	has_private, passphrase_protected, created_at, COALESCE(last_used_at,'')`

func scanKey(row interface{ Scan(...any) error }) (Key, error) {
	var k Key
	var hasPrivate, protected int
	err := row.Scan(&k.ID, &k.Name, &k.Type, &k.Comment, &k.Fingerprint, &k.PublicKey,
		&hasPrivate, &protected, &k.CreatedAt, &k.LastUsedAt)
	k.HasPrivate = hasPrivate == 1
	k.PassphraseProtected = protected == 1
	k.Installs = []Install{}
	return k, err
}

const installColumns = `i.id, i.key_id, i.server_id, COALESCE(s.name,''), i.remote_user,
	i.installed_at, COALESCE(i.last_verified_at,'')`

func scanInstall(row interface{ Scan(...any) error }) (Install, error) {
	var in Install
	err := row.Scan(&in.ID, &in.KeyID, &in.ServerID, &in.ServerName, &in.RemoteUser,
		&in.InstalledAt, &in.LastVerifiedAt)
	return in, err
}

func (s *Service) List(ctx context.Context) ([]Key, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+keyColumns+` FROM ssh_keys ORDER BY name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Key{}
	for rows.Next() {
		key, err := scanKey(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, key)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	installs, err := s.allInstalls(ctx)
	if err != nil {
		return nil, err
	}
	for i := range out {
		if list, ok := installs[out[i].ID]; ok {
			out[i].Installs = list
		}
	}
	return out, nil
}

func (s *Service) allInstalls(ctx context.Context) (map[string][]Install, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+installColumns+`
		FROM ssh_key_installs i LEFT JOIN servers s ON s.id = i.server_id
		ORDER BY i.installed_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := map[string][]Install{}
	for rows.Next() {
		in, err := scanInstall(rows)
		if err != nil {
			return nil, err
		}
		out[in.KeyID] = append(out[in.KeyID], in)
	}
	return out, rows.Err()
}

func (s *Service) Get(ctx context.Context, id string) (Key, error) {
	key, err := scanKey(s.db.QueryRowContext(ctx,
		`SELECT `+keyColumns+` FROM ssh_keys WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return Key{}, apperr.New("ssh_key_not_found", "SSH key not found")
	}
	if err != nil {
		return Key{}, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+installColumns+`
		FROM ssh_key_installs i LEFT JOIN servers s ON s.id = i.server_id
		WHERE i.key_id = ? ORDER BY i.installed_at`, id)
	if err != nil {
		return Key{}, err
	}
	defer rows.Close()
	for rows.Next() {
		in, err := scanInstall(rows)
		if err != nil {
			return Key{}, err
		}
		key.Installs = append(key.Installs, in)
	}
	return key, rows.Err()
}

func (s *Service) Create(ctx context.Context, in CreateInput) (Key, error) {
	key, err := generate(in.Type, in.Name, in.Comment, in.Passphrase)
	if err != nil {
		return Key{}, err
	}
	return s.store(ctx, strings.TrimSpace(in.Name), key)
}

func (s *Service) ImportPrivate(ctx context.Context, in ImportInput) (Key, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return Key{}, apperr.New("ssh_key_name_required", "key name is required")
	}
	key, err := parsePrivate([]byte(in.PrivateKey), in.Comment, in.Passphrase)
	if err != nil {
		return Key{}, err
	}
	return s.store(ctx, name, key)
}

func (s *Service) ImportPublic(ctx context.Context, in PublicInput) (Key, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return Key{}, apperr.New("ssh_key_name_required", "key name is required")
	}
	key, err := parsePublic(in.PublicKey, in.Comment)
	if err != nil {
		return Key{}, err
	}
	return s.store(ctx, name, key)
}

func (s *Service) store(ctx context.Context, name string, generated generatedKey) (Key, error) {
	if strings.TrimSpace(name) == "" {
		return Key{}, apperr.New("ssh_key_name_required", "key name is required")
	}
	fingerprint := fingerprintOf(generated.PublicKey)
	if fingerprint == "" {
		return Key{}, apperr.New("ssh_key_invalid", "could not compute the key fingerprint")
	}

	var existing string
	err := s.db.QueryRowContext(ctx, `SELECT name FROM ssh_keys WHERE fingerprint_sha256 = ?`,
		fingerprint).Scan(&existing)
	if err == nil {
		return Key{}, apperr.New("ssh_key_duplicate",
			fmt.Sprintf("this key is already saved as \"%s\"", existing))
	}
	if err != sql.ErrNoRows {
		return Key{}, err
	}

	id := uuid.NewString()
	if generated.HasPrivate {
		if err := s.secrets.Set(keyringService, secretAccount(id), string(generated.PrivatePEM)); err != nil {
			return Key{}, apperr.New("keychain_error",
				"could not save the private key to the OS keychain; nothing was saved")
		}
	}

	now := time.Now().UTC().Format(time.RFC3339)
	_, err = s.db.ExecContext(ctx, `INSERT INTO ssh_keys
		(id, name, key_type, fingerprint_sha256, public_key, comment, has_private,
		 passphrase_protected, created_at, last_used_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, NULL)`,
		id, name, generated.Type, fingerprint, generated.PublicKey, nullIfEmpty(generated.Comment),
		boolInt(generated.HasPrivate), boolInt(generated.Protected), now)
	if err != nil {
		if generated.HasPrivate {
			_ = s.secrets.Delete(keyringService, secretAccount(id))
		}
		return Key{}, err
	}
	return s.Get(ctx, id)
}

func (s *Service) Rename(ctx context.Context, id, name, comment string) (Key, error) {
	if strings.TrimSpace(name) == "" {
		return Key{}, apperr.New("ssh_key_name_required", "key name is required")
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE ssh_keys SET name = ?, comment = ? WHERE id = ?`,
		strings.TrimSpace(name), nullIfEmpty(cleanComment(comment)), id)
	if err != nil {
		return Key{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Key{}, apperr.New("ssh_key_not_found", "SSH key not found")
	}
	return s.Get(ctx, id)
}

func (s *Service) Delete(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM ssh_keys WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return apperr.New("ssh_key_not_found", "SSH key not found")
	}
	if err := s.secrets.Delete(keyringService, secretAccount(id)); err != nil &&
		!errors.Is(err, keyring.ErrNotFound) {
		return apperr.New("keychain_error", "the key was deleted, but its secure entry could not be removed")
	}
	return nil
}

// RevealPrivate returns the stored private key exactly as saved. The UI gates
// this behind an explicit warning; it is never logged.
func (s *Service) RevealPrivate(ctx context.Context, id string) (string, error) {
	s.mu.Lock()
	key, err := s.Get(ctx, id)
	s.mu.Unlock()
	if err != nil {
		return "", err
	}
	if !key.HasPrivate {
		return "", apperr.New("ssh_key_no_private", "this entry only has a public key")
	}
	secret, err := s.getSecret(secretAccount(id))
	if err != nil {
		if errors.Is(err, keyring.ErrNotFound) {
			return "", apperr.New("ssh_key_private_missing", "the private key is missing from the OS keychain")
		}
		return "", apperr.New("keychain_error",
			"could not read the private key from the OS keychain: "+err.Error())
	}
	return secret, nil
}

// PrivateKey returns the stored key material and, when unlocked, its
// passphrase for the current app session.
func (s *Service) PrivateKey(ctx context.Context, id string) ([]byte, string, error) {
	s.mu.Lock()
	passphrase, unlocked := s.passphrases[id]
	s.mu.Unlock()

	secret, err := s.getSecret(secretAccount(id))
	if err != nil {
		if errors.Is(err, keyring.ErrNotFound) {
			return nil, "", apperr.New("ssh_key_private_missing", "the private key is missing from the OS keychain")
		}
		return nil, "", apperr.New("keychain_error",
			"could not read the private key from the OS keychain: "+err.Error())
	}

	var key Key
	key, err = s.Get(ctx, id)
	if err != nil {
		return nil, "", err
	}
	if key.PassphraseProtected {
		if !unlocked {
			return nil, "", apperr.New("ssh_key_locked",
				"this key is locked; unlock it in Servers › SSH keys")
		}
		return []byte(secret), passphrase, nil
	}
	return []byte(secret), "", nil
}

// Unlock validates a passphrase and caches it in memory for this app session.
func (s *Service) Unlock(ctx context.Context, id, passphrase string) error {
	key, err := s.Get(ctx, id)
	if err != nil {
		return err
	}
	if !key.PassphraseProtected {
		return nil
	}
	secret, err := s.getSecret(secretAccount(id))
	if err != nil {
		return apperr.New("keychain_error",
			"could not read the private key from the OS keychain: "+err.Error())
	}
	if _, err := parsePrivate([]byte(secret), key.Comment, passphrase); err != nil {
		return apperr.New("ssh_key_passphrase_invalid", "the passphrase did not unlock this key")
	}
	s.mu.Lock()
	s.passphrases[id] = passphrase
	s.mu.Unlock()
	return nil
}

// LockAll clears session passphrases; call on shutdown.
func (s *Service) LockAll() {
	s.mu.Lock()
	s.passphrases = map[string]string{}
	s.mu.Unlock()
}

// Lock forgets one key's passphrase for this app session.
func (s *Service) Lock(id string) {
	s.mu.Lock()
	delete(s.passphrases, id)
	s.mu.Unlock()
}

func (s *Service) MarkUsed(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE ssh_keys SET last_used_at = ? WHERE id = ?`,
		time.Now().UTC().Format(time.RFC3339), id)
	return err
}

func (s *Service) recordInstall(ctx context.Context, key Key, serverID, remoteUser string, verified bool) error {
	now := time.Now().UTC().Format(time.RFC3339)
	var verifiedAt any
	if verified {
		verifiedAt = now
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO ssh_key_installs
		(id, key_id, server_id, remote_user, installed_at, last_verified_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(key_id, server_id, remote_user) DO UPDATE SET
			installed_at = excluded.installed_at,
			last_verified_at = COALESCE(excluded.last_verified_at, ssh_key_installs.last_verified_at)`,
		uuid.NewString(), key.ID, serverID, remoteUser, now, verifiedAt)
	return err
}

func (s *Service) dropInstall(ctx context.Context, keyID, serverID, remoteUser string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM ssh_key_installs
		WHERE key_id = ? AND server_id = ? AND remote_user = ?`, keyID, serverID, remoteUser)
	return err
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

// MigrateSecrets copies existing private keys from the legacy Daystack keychain
// service to Decora, verifies each read-back, and never deletes the old entry.
func (s *Service) MigrateSecrets(ctx context.Context) error {
	if keymigrate.IsMigrated(s.db, keyringService) {
		return nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM ssh_keys WHERE has_private = 1`)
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
		if _, _, err := keymigrate.Ensure(s.secrets, legacyKeyringService, keyringService,
			secretAccount(id)); err != nil {
			return apperr.New("keychain_error",
				"could not migrate an SSH key to the OS keychain: "+err.Error())
		}
	}
	return keymigrate.MarkMigrated(s.db, keyringService)
}

func secretAccount(id string) string {
	return "key:" + id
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
