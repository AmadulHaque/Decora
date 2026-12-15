package sshkeys

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"encoding/pem"
	"errors"
	"regexp"
	"strings"

	"golang.org/x/crypto/ssh"

	"daystack/internal/apperr"
)

var nameCleaner = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

// generatedKey is the in-memory result of creating or importing a key.
type generatedKey struct {
	Type       string
	PublicKey  string // OpenSSH authorized_keys line
	Comment    string
	PrivatePEM []byte // nil for public-only imports
	HasPrivate bool
	Protected  bool
}

func cleanComment(comment string) string {
	return strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(comment, "\r", " "), "\n", " "))
}

func defaultComment(comment, name string) string {
	comment = cleanComment(comment)
	if comment != "" {
		return comment
	}
	name = strings.TrimSpace(nameCleaner.ReplaceAllString(name, "-"))
	if name == "" {
		name = "key"
	}
	return "daystack@" + name
}

func authorizedLine(pub ssh.PublicKey, comment string) string {
	line := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(pub)))
	if comment = cleanComment(comment); comment != "" {
		line += " " + comment
	}
	return line
}

func keyTypeOf(pub ssh.PublicKey) string {
	switch {
	case pub.Type() == ssh.KeyAlgoED25519:
		return "ed25519"
	case pub.Type() == ssh.KeyAlgoRSA:
		return "rsa"
	case strings.HasPrefix(pub.Type(), "ecdsa-"):
		return "ecdsa"
	default:
		return pub.Type()
	}
}

// generate builds a new keypair in memory. The private part is returned PEM
// encoded, encrypted when a passphrase is supplied.
func generate(kind, name, comment, passphrase string) (generatedKey, error) {
	if strings.TrimSpace(name) == "" {
		return generatedKey{}, apperr.New("ssh_key_name_required", "key name is required")
	}
	var private any
	switch kind {
	case "", "ed25519":
		_, priv, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return generatedKey{}, err
		}
		private = priv
		kind = "ed25519"
	case "rsa":
		priv, err := rsa.GenerateKey(rand.Reader, 4096)
		if err != nil {
			return generatedKey{}, err
		}
		private = priv
	case "ecdsa":
		priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return generatedKey{}, err
		}
		private = priv
	default:
		return generatedKey{}, apperr.New("ssh_key_type_invalid", "key type must be ed25519, rsa or ecdsa")
	}

	signer, err := ssh.NewSignerFromKey(private)
	if err != nil {
		return generatedKey{}, err
	}
	comment = defaultComment(comment, name)

	var block *pem.Block
	if passphrase != "" {
		block, err = ssh.MarshalPrivateKeyWithPassphrase(private, comment, []byte(passphrase))
	} else {
		block, err = ssh.MarshalPrivateKey(private, comment)
	}
	if err != nil {
		return generatedKey{}, err
	}

	return generatedKey{
		Type:       kind,
		PublicKey:  authorizedLine(signer.PublicKey(), comment),
		Comment:    comment,
		PrivatePEM: pem.EncodeToMemory(block),
		HasPrivate: true,
		Protected:  passphrase != "",
	}, nil
}

// parsePrivate validates a private key, optionally decrypting it with the
// supplied passphrase, and derives the public half.
func parsePrivate(raw []byte, comment, passphrase string) (generatedKey, error) {
	raw = []byte(strings.ReplaceAll(string(raw), "\r\n", "\n"))
	if len(strings.TrimSpace(string(raw))) == 0 {
		return generatedKey{}, apperr.New("ssh_key_invalid", "paste a private key first")
	}

	var signer ssh.Signer
	var err error
	encrypted := false
	if passphrase != "" {
		signer, err = ssh.ParsePrivateKeyWithPassphrase(raw, []byte(passphrase))
		encrypted = true
	} else {
		signer, err = ssh.ParsePrivateKey(raw)
	}
	if err != nil {
		var missing *ssh.PassphraseMissingError
		if errors.As(err, &missing) {
			return generatedKey{}, apperr.New("ssh_key_passphrase_required", "this key is passphrase-protected; enter its passphrase")
		}
		if encrypted {
			return generatedKey{}, apperr.New("ssh_key_passphrase_invalid", "the passphrase did not unlock this key")
		}
		return generatedKey{}, apperr.New("ssh_key_invalid", "this does not look like a valid private key")
	}

	pub := signer.PublicKey()
	return generatedKey{
		Type:       keyTypeOf(pub),
		PublicKey:  authorizedLine(pub, cleanComment(comment)),
		Comment:    cleanComment(comment),
		PrivatePEM: raw,
		HasPrivate: true,
		Protected:  encrypted || strings.Contains(string(raw), "ENCRYPTED"),
	}, nil
}

// parsePublic validates an authorized_keys style public key line.
func parsePublic(raw, comment string) (generatedKey, error) {
	raw = strings.TrimSpace(strings.ReplaceAll(raw, "\r\n", "\n"))
	if raw == "" {
		return generatedKey{}, apperr.New("ssh_key_invalid", "paste a public key first")
	}
	pub, parsedComment, _, rest, err := ssh.ParseAuthorizedKey([]byte(raw))
	if err != nil || len(strings.TrimSpace(string(rest))) > 0 {
		return generatedKey{}, apperr.New("ssh_key_invalid", "this does not look like a valid public key")
	}
	if comment == "" {
		comment = parsedComment
	}
	return generatedKey{
		Type:      keyTypeOf(pub),
		PublicKey: authorizedLine(pub, cleanComment(comment)),
		Comment:   cleanComment(comment),
	}, nil
}

func fingerprintOf(publicKey string) string {
	pub, _, _, _, err := ssh.ParseAuthorizedKey([]byte(publicKey))
	if err != nil {
		return ""
	}
	return ssh.FingerprintSHA256(pub)
}
