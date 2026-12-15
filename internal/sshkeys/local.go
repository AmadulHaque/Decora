package sshkeys

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/crypto/ssh"

	"daystack/internal/apperr"
)

const maxLocalKeySize = 256 * 1024

// LocalKey describes a key file found on the local machine, ready to import.
type LocalKey struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Type string `json:"type"`
	Kind string `json:"kind"`
}

// DefaultSSHDir returns the user's ~/.ssh folder, or an empty string when the
// home directory cannot be resolved.
func DefaultSSHDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".ssh")
}

var sshMetaFiles = map[string]bool{
	"authorized_keys":  true,
	"authorized_keys2": true,
	"config":           true,
	"config.d":         true,
	"environment":      true,
	"known_hosts":      true,
	"known_hosts.old":  true,
	"rc":               true,
}

// ListLocal scans a folder (or ~/.ssh when dir is empty) for private keys and
// public key files. Unreadable or unrelated files are ignored.
func ListLocal(dir string) ([]LocalKey, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		dir = DefaultSSHDir()
	}
	if dir == "" {
		return []LocalKey{}, nil
	}
	dir = filepath.Clean(dir)

	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return []LocalKey{}, nil
		}
		return nil, apperr.New("ssh_key_folder_unreadable", "could not read the SSH key folder")
	}

	keys := []LocalKey{}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || strings.HasPrefix(name, ".") {
			continue
		}
		full := filepath.Join(dir, name)
		info, err := os.Stat(full)
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 || info.Size() > maxLocalKeySize {
			continue
		}
		if strings.HasSuffix(strings.ToLower(name), ".pub") {
			data, err := os.ReadFile(full)
			if err != nil {
				continue
			}
			pub, _, _, _, err := ssh.ParseAuthorizedKey(data)
			if err != nil {
				continue
			}
			keys = append(keys, LocalKey{
				Name: strings.TrimSuffix(name, ".pub"),
				Path: full,
				Type: keyTypeOf(pub),
				Kind: "public",
			})
			continue
		}
		if sshMetaFiles[name] {
			continue
		}
		data, err := os.ReadFile(full)
		if err != nil || !looksLikePrivateKey(data) {
			continue
		}
		keys = append(keys, LocalKey{
			Name: name,
			Path: full,
			Type: privateKeyType(name, full),
			Kind: "private",
		})
	}

	sort.Slice(keys, func(i, j int) bool {
		if keys[i].Kind != keys[j].Kind {
			return keys[i].Kind == "private"
		}
		return strings.ToLower(keys[i].Name) < strings.ToLower(keys[j].Name)
	})
	return keys, nil
}

// ReadLocal returns the contents of a local key file chosen by the user.
func ReadLocal(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", apperr.New("ssh_key_invalid", "choose a key file first")
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return "", apperr.New("ssh_key_invalid", "the selected key file could not be read")
	}
	if info.Size() > maxLocalKeySize {
		return "", apperr.New("ssh_key_invalid", "key file is larger than 256 KB")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", apperr.New("ssh_key_invalid", "the selected key file could not be read")
	}
	return string(data), nil
}

func looksLikePrivateKey(data []byte) bool {
	head := data
	if len(head) > 256 {
		head = head[:256]
	}
	text := string(head)
	for _, marker := range []string{
		"BEGIN OPENSSH PRIVATE KEY",
		"BEGIN RSA PRIVATE KEY",
		"BEGIN EC PRIVATE KEY",
		"BEGIN DSA PRIVATE KEY",
		"BEGIN PRIVATE KEY",
	} {
		if strings.Contains(text, marker) {
			return true
		}
	}
	return false
}

func privateKeyType(name, path string) string {
	if data, err := os.ReadFile(path + ".pub"); err == nil {
		if pub, _, _, _, err := ssh.ParseAuthorizedKey(data); err == nil {
			return keyTypeOf(pub)
		}
	}
	lower := strings.ToLower(name)
	switch {
	case strings.Contains(lower, "ed25519"):
		return "ed25519"
	case strings.Contains(lower, "ecdsa"):
		return "ecdsa"
	case strings.Contains(lower, "rsa"):
		return "rsa"
	default:
		return "key"
	}
}
