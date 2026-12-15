package remote

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func TestParseRemoteKeyFiles(t *testing.T) {
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatalf("signer: %v", err)
	}
	pubLine := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(signer.PublicKey()))) + " deploy@server\n"
	pub, ok := parseRemotePublicKey("id_ed25519.pub", "/home/deploy/.ssh/id_ed25519.pub", []byte(pubLine))
	if !ok {
		t.Fatal("expected public key to parse")
	}
	if pub.Name != "id_ed25519" || pub.Type != "ed25519" || pub.Kind != "public" || pub.Fingerprint == "" {
		t.Fatalf("public key = %+v", pub)
	}

	block, err := ssh.MarshalPrivateKey(priv, "deploy@server")
	if err != nil {
		t.Fatalf("marshal private: %v", err)
	}
	private, ok := parseRemotePrivateKey("id_ed25519", "/home/deploy/.ssh/id_ed25519", pem.EncodeToMemory(block), &pub)
	if !ok {
		t.Fatal("expected private key to parse")
	}
	if private.Kind != "private" || private.Type != "ed25519" || private.PassphraseProtected {
		t.Fatalf("private key = %+v", private)
	}
	if private.Fingerprint != pub.Fingerprint {
		t.Fatalf("fingerprint = %q, want %q", private.Fingerprint, pub.Fingerprint)
	}

	encrypted, err := ssh.MarshalPrivateKeyWithPassphrase(priv, "deploy@server", []byte("secret"))
	if err != nil {
		t.Fatalf("marshal encrypted: %v", err)
	}
	locked, ok := parseRemotePrivateKey("id_ed25519", "/home/deploy/.ssh/id_ed25519", pem.EncodeToMemory(encrypted), &pub)
	if !ok {
		t.Fatal("expected encrypted private key to be listed")
	}
	if !locked.PassphraseProtected || locked.Fingerprint != pub.Fingerprint || locked.Type != "ed25519" {
		t.Fatalf("encrypted key = %+v", locked)
	}
	if _, ok := parseRemotePrivateKey("notes.txt", "/home/deploy/.ssh/notes.txt", []byte("hello"), nil); ok {
		t.Fatal("expected unrelated file to be ignored")
	}
}

func TestListSSHKeysValidatesFolderBeforeDial(t *testing.T) {
	svc := &Service{}
	if _, err := svc.ListSSHKeys(context.Background(), "missing", "relative/.ssh"); err == nil {
		t.Fatal("expected invalid folder error")
	}
	if _, err := svc.ReadSSHKey(context.Background(), "missing", "/home/deploy/../root/.ssh/id_rsa"); err == nil {
		t.Fatal("expected traversal error")
	}
}
