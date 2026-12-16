package store_test

import (
	"path/filepath"
	"testing"

	"daystack/internal/store"
)

func TestOpenAppliesMigrationsAndSeedsCategories(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	s, err := store.Open(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer s.Close()

	var tables int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name IN
		('accounts','categories','transactions','loans','loan_payments','loan_installments',
		 'people','budgets','goals','goal_contributions','bills','settings',
		 'servers','databases','notes','note_folders','tasks',
		 'finance_sync_state','finance_sync_outbox','finance_sync_log',
		 'ssh_keys','ssh_key_installs','ssh_key_sources')`).Scan(&tables); err != nil {
		t.Fatal(err)
	}
	if tables != 23 {
		t.Errorf("tables = %d, want 23", tables)
	}

	var categories int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM categories`).Scan(&categories); err != nil {
		t.Fatal(err)
	}
	if categories < 20 {
		t.Errorf("categories = %d, want at least 20", categories)
	}

	var archived int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&archived); err != nil {
		t.Fatal(err)
	}
	if archived != 10 {
		t.Errorf("migrations recorded = %d, want 10", archived)
	}
}

func TestOpenIsIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	s, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	s.Close()

	s2, err := store.Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer s2.Close()

	var migrations int
	if err := s2.DB.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&migrations); err != nil {
		t.Fatal(err)
	}
	if migrations != 10 {
		t.Errorf("migrations = %d after reopen, want 10", migrations)
	}
}
