package sshkeys_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"
	"golang.org/x/crypto/ssh"

	"decora/internal/apperr"
	"decora/internal/sshkeys"
	"decora/internal/store"
)

type failingSecrets struct{}

func (failingSecrets) Set(string, string, string) error {
	return errors.New("keychain access denied")
}

func (failingSecrets) Get(string, string) (string, error) {
	return "", errors.New("keychain access denied")
}

func (failingSecrets) Delete(string, string) error {
	return errors.New("keychain access denied")
}

type fakeSecrets map[string]string

func secretKey(service, user string) string { return service + "\x00" + user }

func (f fakeSecrets) Set(service, user, secret string) error {
	f[secretKey(service, user)] = secret
	return nil
}

func (f fakeSecrets) Get(service, user string) (string, error) {
	value, ok := f[secretKey(service, user)]
	if !ok {
		return "", keyring.ErrNotFound
	}
	return value, nil
}

func (f fakeSecrets) Delete(service, user string) error {
	delete(f, secretKey(service, user))
	return nil
}

type fakeRemote struct {
	installed int
	removed   int
}

func (f *fakeRemote) InstallAuthorizedKey(context.Context, string, string, string) error {
	f.installed++
	return nil
}

func (f *fakeRemote) RemoveAuthorizedKey(context.Context, string, string, string) error {
	f.removed++
	return nil
}

func (f *fakeRemote) TestKeyAuth(context.Context, string, string, []byte, string) error {
	return nil
}

func newService(t *testing.T) (*sshkeys.Service, *store.Store, fakeSecrets) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	secrets := fakeSecrets{}
	return sshkeys.NewWithSecrets(st.DB, secrets), st, secrets
}

func codeOf(err error) string {
	var e *apperr.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func insertServer(t *testing.T, st *store.Store, id, name, user, keyID string) {
	t.Helper()
	if _, err := st.DB.Exec(`INSERT INTO servers
		(id, name, host, port, username, auth_type, use_agent, has_secret, sort_order,
		 created_at, updated_at, ssh_key_id)
		VALUES (?, ?, '127.0.0.1', 22, ?, 'key', 0, 0, 1, '2026-01-01T00:00:00Z',
		 '2026-01-01T00:00:00Z', NULLIF(?, ''))`, id, name, user, keyID); err != nil {
		t.Fatalf("insert server: %v", err)
	}
}

func TestCreateListRevealDelete(t *testing.T) {
	svc, st, secrets := newService(t)
	ctx := context.Background()

	key, err := svc.Create(ctx, sshkeys.CreateInput{
		Name: "Laptop", Type: "ed25519", Comment: "owner@laptop",
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if !key.HasPrivate {
		t.Error("generated key should have a private part")
	}
	if !strings.HasPrefix(key.PublicKey, "ssh-ed25519 ") {
		t.Errorf("public key = %q", key.PublicKey)
	}
	if !strings.HasSuffix(key.PublicKey, " owner@laptop") {
		t.Errorf("public key comment missing: %q", key.PublicKey)
	}
	if !strings.HasPrefix(key.Fingerprint, "SHA256:") {
		t.Errorf("fingerprint = %q", key.Fingerprint)
	}

	pub, _, _, _, err := ssh.ParseAuthorizedKey([]byte(key.PublicKey))
	if err != nil {
		t.Fatalf("parse public key: %v", err)
	}
	if want := ssh.FingerprintSHA256(pub); want != key.Fingerprint {
		t.Errorf("fingerprint = %q, want %q", key.Fingerprint, want)
	}

	list, err := svc.List(ctx)
	if err != nil || len(list) != 1 {
		t.Fatalf("list = %d keys, err = %v", len(list), err)
	}

	secret, err := svc.RevealPrivate(ctx, key.ID)
	if err != nil {
		t.Fatalf("reveal: %v", err)
	}
	if !strings.Contains(secret, "PRIVATE KEY") {
		t.Error("revealed value does not look like a private key")
	}

	// The private key must never reach the SQLite file.
	raw, err := os.ReadFile(st.Path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("BEGIN OPENSSH PRIVATE KEY")) {
		t.Fatal("private key material found in the SQLite file")
	}

	if err := svc.Delete(ctx, key.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, ok := secrets[secretKey("decora.sshkeys", "key:"+key.ID)]; ok {
		t.Error("secure entry was not deleted")
	}
	if list, _ := svc.List(ctx); len(list) != 0 {
		t.Errorf("keys remain after delete: %d", len(list))
	}
}

func encryptedPrivateKey(t *testing.T, passphrase string) []byte {
	t.Helper()
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKeyWithPassphrase(private, "imported@test", []byte(passphrase))
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(block)
}

func TestImportEncryptedKeyAndDuplicate(t *testing.T) {
	svc, _, _ := newService(t)
	ctx := context.Background()
	blob := encryptedPrivateKey(t, "correct horse")

	if _, err := svc.ImportPrivate(ctx, sshkeys.ImportInput{
		Name: "Wrong", PrivateKey: string(blob), Passphrase: "battery",
	}); codeOf(err) != "ssh_key_passphrase_invalid" {
		t.Fatalf("wrong passphrase code = %q, err = %v", codeOf(err), err)
	}
	if _, err := svc.ImportPrivate(ctx, sshkeys.ImportInput{
		Name: "No passphrase", PrivateKey: string(blob),
	}); codeOf(err) != "ssh_key_passphrase_required" {
		t.Fatalf("missing passphrase code = %q, err = %v", codeOf(err), err)
	}

	key, err := svc.ImportPrivate(ctx, sshkeys.ImportInput{
		Name: "Imported", PrivateKey: string(blob), Passphrase: "correct horse",
	})
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if !key.PassphraseProtected {
		t.Error("imported encrypted key should be marked passphrase protected")
	}
	if _, err := svc.ImportPrivate(ctx, sshkeys.ImportInput{
		Name: "Duplicate", PrivateKey: string(blob), Passphrase: "correct horse",
	}); codeOf(err) != "ssh_key_duplicate" {
		t.Fatalf("duplicate code = %q, err = %v", codeOf(err), err)
	}
	if _, err := svc.ImportPrivate(ctx, sshkeys.ImportInput{
		Name: "Garbage", PrivateKey: "not a key",
	}); codeOf(err) != "ssh_key_invalid" {
		t.Fatalf("invalid code = %q, err = %v", codeOf(err), err)
	}
}

func TestPublicOnlyKey(t *testing.T) {
	svc, st, _ := newService(t)
	ctx := context.Background()

	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	sshPub, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	line := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sshPub))) + " public@test"

	key, err := svc.ImportPublic(ctx, sshkeys.PublicInput{Name: "Public only", PublicKey: line})
	if err != nil {
		t.Fatalf("import public: %v", err)
	}
	if key.HasPrivate {
		t.Error("public-only key should not have a private part")
	}
	if _, err := svc.RevealPrivate(ctx, key.ID); codeOf(err) != "ssh_key_no_private" {
		t.Fatalf("reveal code = %q, err = %v", codeOf(err), err)
	}

	remote := &fakeRemote{}
	svc.SetRemote(remote)
	insertServer(t, st, "srv-1", "Test", "deploy", "")
	result, err := svc.Install(ctx, key.ID, "srv-1", "deploy")
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	if !result.Installed || result.Verified {
		t.Errorf("result = %+v, want installed and not verified", result)
	}
	if remote.installed != 1 {
		t.Errorf("remote installs = %d", remote.installed)
	}
}

func TestLockedPassphraseKey(t *testing.T) {
	svc, st, _ := newService(t)
	ctx := context.Background()
	key, err := svc.Create(ctx, sshkeys.CreateInput{
		Name: "Locked", Type: "ed25519", Passphrase: "secret",
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	raw, err := os.ReadFile(st.Path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("secret")) {
		t.Fatal("passphrase found in the SQLite file")
	}
	if _, _, err := svc.PrivateKey(ctx, key.ID); codeOf(err) != "ssh_key_locked" {
		t.Fatalf("locked code = %q, err = %v", codeOf(err), err)
	}
	if err := svc.Unlock(ctx, key.ID, "wrong"); codeOf(err) != "ssh_key_passphrase_invalid" {
		t.Fatalf("unlock wrong code = %q, err = %v", codeOf(err), err)
	}
	if err := svc.Unlock(ctx, key.ID, "secret"); err != nil {
		t.Fatalf("unlock: %v", err)
	}
	if _, passphrase, err := svc.PrivateKey(ctx, key.ID); err != nil || passphrase != "secret" {
		t.Fatalf("private key after unlock: passphrase = %q, err = %v", passphrase, err)
	}
	svc.LockAll()
	if _, _, err := svc.PrivateKey(ctx, key.ID); codeOf(err) != "ssh_key_locked" {
		t.Fatalf("after lock code = %q, err = %v", codeOf(err), err)
	}
}

func TestInstallTrackingAndKeyDelete(t *testing.T) {
	svc, st, _ := newService(t)
	ctx := context.Background()

	key, err := svc.Create(ctx, sshkeys.CreateInput{Name: "Deploy", Type: "ed25519"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	insertServer(t, st, "srv-1", "Production", "deploy", key.ID)

	remote := &fakeRemote{}
	svc.SetRemote(remote)

	result, err := svc.Install(ctx, key.ID, "srv-1", "deploy")
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	if !result.Installed || !result.Verified {
		t.Errorf("result = %+v, want installed and verified", result)
	}
	if result.ServerName != "Production" {
		t.Errorf("server name = %q", result.ServerName)
	}

	stored, err := svc.Get(ctx, key.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(stored.Installs) != 1 {
		t.Fatalf("installs = %d, want 1", len(stored.Installs))
	}
	if stored.LastUsedAt == "" {
		t.Error("last used was not recorded")
	}

	removed, err := svc.Remove(ctx, key.ID, "srv-1", "deploy")
	if err != nil {
		t.Fatalf("remove: %v", err)
	}
	if !removed.Removed || remote.removed != 1 {
		t.Errorf("remove result = %+v, remote removed = %d", removed, remote.removed)
	}

	if _, err := svc.Install(ctx, key.ID, "srv-1", "deploy"); err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(ctx, key.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	var link string
	if err := st.DB.QueryRow(`SELECT COALESCE(ssh_key_id,'') FROM servers WHERE id = 'srv-1'`).Scan(&link); err != nil {
		t.Fatal(err)
	}
	if link != "" {
		t.Errorf("server still references deleted key: %q", link)
	}
	var installs int
	if err := st.DB.QueryRow(`SELECT COUNT(*) FROM ssh_key_installs`).Scan(&installs); err != nil {
		t.Fatal(err)
	}
	if installs != 0 {
		t.Errorf("install rows = %d after key delete, want 0", installs)
	}
}

func TestLegacyKeychainPrivateKeyMigratesFromDaystack(t *testing.T) {
	svc, _, secrets := newService(t)
	ctx := context.Background()
	key, err := svc.Create(ctx, sshkeys.CreateInput{Name: "Legacy", Type: "ed25519"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	newKey := secretKey("decora.sshkeys", "key:"+key.ID)
	oldKey := secretKey("daystack.sshkeys", "key:"+key.ID)
	secrets[oldKey] = secrets[newKey]
	delete(secrets, newKey)

	if err := svc.MigrateSecrets(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if secrets[newKey] == "" {
		t.Fatal("new keychain entry missing after migration")
	}
	if secrets[oldKey] == "" {
		t.Fatal("legacy keychain entry was removed")
	}
	if err := svc.MigrateSecrets(ctx); err != nil {
		t.Fatalf("idempotent migrate: %v", err)
	}
	secret, err := svc.RevealPrivate(ctx, key.ID)
	if err != nil || !strings.Contains(secret, "PRIVATE KEY") {
		t.Fatalf("reveal migrated key: %q (%v)", secret, err)
	}
}

func TestKeychainUnavailableFailsClosedForSSHKey(t *testing.T) {
	svc, st, secrets := newService(t)
	ctx := context.Background()
	key, err := svc.Create(ctx, sshkeys.CreateInput{Name: "Legacy", Type: "ed25519"})
	if err != nil {
		t.Fatal(err)
	}
	newKey := secretKey("decora.sshkeys", "key:"+key.ID)
	oldKey := secretKey("daystack.sshkeys", "key:"+key.ID)
	secrets[oldKey] = secrets[newKey]
	delete(secrets, newKey)

	failing := sshkeys.NewWithSecrets(st.DB, failingSecrets{})
	_, err = failing.RevealPrivate(ctx, key.ID)
	if codeOf(err) != "keychain_error" || !strings.Contains(err.Error(), "denied") {
		t.Fatalf("expected keychain_error, got code=%q err=%v", codeOf(err), err)
	}
	if secrets[oldKey] == "" {
		t.Fatal("legacy keychain entry was deleted on failure")
	}
}
