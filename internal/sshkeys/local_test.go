package sshkeys

import (
	"os"
	"path/filepath"
	"testing"
)

func TestListLocalFindsPrivateAndPublicKeys(t *testing.T) {
	dir := t.TempDir()
	gen, err := generate("ed25519", "laptop", "me@laptop", "")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "id_ed25519"), gen.PrivatePEM, 0o600); err != nil {
		t.Fatalf("write private: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "id_ed25519.pub"), []byte(gen.PublicKey+"\n"), 0o644); err != nil {
		t.Fatalf("write public: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config"), []byte("Host *\n"), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "known_hosts"), []byte("example.com ssh-ed25519 AAAA\n"), 0o644); err != nil {
		t.Fatalf("write known_hosts: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatalf("write notes: %v", err)
	}

	keys, err := ListLocal(dir)
	if err != nil {
		t.Fatalf("ListLocal: %v", err)
	}
	if len(keys) != 2 {
		t.Fatalf("expected 2 keys, got %+v", keys)
	}
	if keys[0].Kind != "private" || keys[0].Name != "id_ed25519" || keys[0].Type != "ed25519" {
		t.Fatalf("unexpected private key: %+v", keys[0])
	}
	if keys[1].Kind != "public" || keys[1].Name != "id_ed25519" || keys[1].Type != "ed25519" {
		t.Fatalf("unexpected public key: %+v", keys[1])
	}
}

func TestListLocalMissingFolderIsEmpty(t *testing.T) {
	keys, err := ListLocal(filepath.Join(t.TempDir(), "missing"))
	if err != nil {
		t.Fatalf("ListLocal: %v", err)
	}
	if len(keys) != 0 {
		t.Fatalf("expected empty list, got %+v", keys)
	}
}

func TestReadLocal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "id_ed25519")
	if err := os.WriteFile(path, []byte("secret\n"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	data, err := ReadLocal(path)
	if err != nil {
		t.Fatalf("ReadLocal: %v", err)
	}
	if data != "secret\n" {
		t.Fatalf("data = %q", data)
	}
	if _, err := ReadLocal(""); err == nil {
		t.Fatal("expected error for empty path")
	}
}
