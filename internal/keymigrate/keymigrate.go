package keymigrate

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/zalando/go-keyring"
)

// SecretStore is the OS keychain surface shared by the app services.
type SecretStore interface {
	Set(service, user, secret string) error
	Get(service, user string) (string, error)
	Delete(service, user string) error
}

// IsNotFound reports whether an error means the keychain entry is absent.
func IsNotFound(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, keyring.ErrNotFound) || errors.Is(err, os.ErrNotExist) {
		return true
	}
	text := strings.ToLower(err.Error())
	return strings.Contains(text, "not found") || strings.Contains(text, "does not exist")
}

// Ensure reads a secret from newService and, when absent, migrates it from
// legacyService: read old, write new, then read new back and verify equality.
// Legacy entries are never deleted. Keychain access failures fail closed with a
// clear error; nothing is ever written to SQLite.
func Ensure(store SecretStore, legacyService, newService, account string) (string, bool, error) {
	if store == nil {
		return "", false, errors.New("secure storage is unavailable")
	}
	value, err := store.Get(newService, account)
	if err == nil {
		return value, true, nil
	}
	if !IsNotFound(err) {
		return "", false, fmt.Errorf("secure storage is unavailable: %w", err)
	}

	legacy, legacyErr := store.Get(legacyService, account)
	if legacyErr != nil {
		if IsNotFound(legacyErr) {
			return "", false, nil
		}
		return "", false, fmt.Errorf("secure storage is unavailable: %w", legacyErr)
	}
	if strings.TrimSpace(legacy) == "" {
		return "", false, nil
	}
	if err := store.Set(newService, account, legacy); err != nil {
		return "", false, fmt.Errorf("could not migrate credential to %s secure storage: %w", newService, err)
	}
	readBack, err := store.Get(newService, account)
	if err != nil {
		return "", false, fmt.Errorf("could not verify migrated credential in secure storage: %w", err)
	}
	if readBack != legacy {
		return "", false, errors.New("could not verify migrated credential in secure storage: stored value did not match")
	}
	return readBack, true, nil
}

const migratedKeyPrefix = "keychain_migrated:"

// IsMigrated reports whether the one-time legacy keychain migration for a
// service already completed. After completion reads go to the new service only,
// so an explicitly deleted/rotated entry is never resurrected from legacy.
func IsMigrated(db *sql.DB, service string) bool {
	if db == nil {
		return false
	}
	var value string
	if err := db.QueryRow(`SELECT value FROM settings WHERE key = ?`, migratedKeyPrefix+service).Scan(&value); err != nil {
		return false
	}
	return value == "true"
}

// MarkMigrated records that the initial legacy keychain scan completed.
func MarkMigrated(db *sql.DB, service string) error {
	if db == nil {
		return nil
	}
	_, err := db.Exec(`INSERT INTO settings (key, value) VALUES (?, 'true')
		ON CONFLICT(key) DO UPDATE SET value = 'true'`, migratedKeyPrefix+service)
	return err
}
