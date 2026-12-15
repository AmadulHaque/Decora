package remote

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

const maxRemoteSSHKeySize = 256 * 1024

// RemoteSSHKey describes a key found in a folder on a remote server.
type RemoteSSHKey struct {
	Name                string `json:"name"`
	Path                string `json:"path"`
	Type                string `json:"type"`
	Kind                string `json:"kind"`
	Fingerprint         string `json:"fingerprint"`
	PublicKey           string `json:"publicKey"`
	Comment             string `json:"comment"`
	PassphraseProtected bool   `json:"passphraseProtected"`
}

var sshKeyMetaFiles = map[string]bool{
	"authorized_keys":  true,
	"authorized_keys2": true,
	"config":           true,
	"environment":      true,
	"known_hosts":      true,
	"known_hosts.old":  true,
	"rc":               true,
}

// ListSSHKeys reads a folder on the remote server and classifies private and
// public key files. It never reads outside the requested folder.
func (s *Service) ListSSHKeys(ctx context.Context, serverID, folder string) ([]RemoteSSHKey, error) {
	folder = strings.TrimSpace(folder)
	if folder == "" || !safeAbsFolder.MatchString(folder) || strings.Contains(folder, "..") {
		return nil, errors.New("enter an absolute SSH folder without ..")
	}
	client, cleanup, err := s.sftpClient(ctx, serverID)
	if err != nil {
		return nil, err
	}
	defer cleanup()

	info, err := client.Stat(folder)
	if err != nil {
		return nil, fmt.Errorf("read SSH folder %s: %w", folder, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a folder", folder)
	}
	entries, err := client.ReadDir(folder)
	if err != nil {
		return nil, fmt.Errorf("read SSH folder %s: %w", folder, err)
	}

	type keyEntry struct {
		name string
		path string
	}
	files := []keyEntry{}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || strings.HasPrefix(name, ".") || sshKeyMetaFiles[name] {
			continue
		}
		if !entry.Mode().IsRegular() || entry.Size() == 0 || entry.Size() > maxRemoteSSHKeySize {
			continue
		}
		files = append(files, keyEntry{name: name, path: strings.TrimRight(folder, "/") + "/" + name})
	}

	pubKeys := map[string]RemoteSSHKey{}
	for _, file := range files {
		if !strings.HasSuffix(strings.ToLower(file.name), ".pub") {
			continue
		}
		data, err := readRemoteKeyFile(client, file.path, maxRemoteSSHKeySize)
		if err != nil {
			continue
		}
		if key, ok := parseRemotePublicKey(file.name, file.path, data); ok {
			pubKeys[file.name] = key
		}
	}

	keys := []RemoteSSHKey{}
	for _, file := range files {
		if strings.HasSuffix(strings.ToLower(file.name), ".pub") {
			if key, ok := pubKeys[file.name]; ok {
				keys = append(keys, key)
			}
			continue
		}
		data, err := readRemoteKeyFile(client, file.path, maxRemoteSSHKeySize)
		if err != nil {
			continue
		}
		var sibling *RemoteSSHKey
		if pub, ok := pubKeys[file.name+".pub"]; ok {
			sibling = &pub
		}
		if key, ok := parseRemotePrivateKey(file.name, file.path, data, sibling); ok {
			keys = append(keys, key)
		}
	}
	sort.SliceStable(keys, func(i, j int) bool {
		if keys[i].Kind != keys[j].Kind {
			return keys[i].Kind == "private"
		}
		return strings.ToLower(keys[i].Name) < strings.ToLower(keys[j].Name)
	})
	return keys, nil
}

// ReadSSHKey returns one key file from the remote server.
func (s *Service) ReadSSHKey(ctx context.Context, serverID, path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" || !safeAbsFolder.MatchString(path) || strings.Contains(path, "..") {
		return "", errors.New("invalid key path")
	}
	client, cleanup, err := s.sftpClient(ctx, serverID)
	if err != nil {
		return "", err
	}
	defer cleanup()

	info, err := client.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return "", errors.New("the selected key file could not be read")
	}
	if info.Size() > maxRemoteSSHKeySize {
		return "", errors.New("key file is larger than 256 KB")
	}
	data, err := readRemoteKeyFile(client, path, maxRemoteSSHKeySize)
	if err != nil {
		return "", errors.New("the selected key file could not be read")
	}
	return string(data), nil
}

func readRemoteKeyFile(client *sftp.Client, path string, limit int64) ([]byte, error) {
	file, err := client.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errors.New("key file is larger than 256 KB")
	}
	return data, nil
}

func parseRemotePublicKey(name, path string, data []byte) (RemoteSSHKey, bool) {
	pub, comment, _, _, err := ssh.ParseAuthorizedKey(data)
	if err != nil {
		return RemoteSSHKey{}, false
	}
	return RemoteSSHKey{
		Name:        strings.TrimSuffix(name, ".pub"),
		Path:        path,
		Type:        remoteKeyType(pub),
		Kind:        "public",
		Fingerprint: ssh.FingerprintSHA256(pub),
		PublicKey:   strings.TrimSpace(string(data)),
		Comment:     comment,
	}, true
}

func parseRemotePrivateKey(name, path string, data []byte, sibling *RemoteSSHKey) (RemoteSSHKey, bool) {
	if !looksLikeRemotePrivateKey(data) {
		return RemoteSSHKey{}, false
	}
	key := RemoteSSHKey{Name: name, Path: path, Kind: "private", Type: "key"}
	signer, err := ssh.ParsePrivateKey(data)
	if err == nil {
		pub := signer.PublicKey()
		key.Type = remoteKeyType(pub)
		key.Fingerprint = ssh.FingerprintSHA256(pub)
		key.PublicKey = strings.TrimSpace(string(ssh.MarshalAuthorizedKey(pub)))
	}
	if err != nil || sibling != nil {
		if sibling != nil {
			if err != nil {
				key.PassphraseProtected = true
			}
			if key.Type == "key" && sibling.Type != "" {
				key.Type = sibling.Type
			}
			if key.Fingerprint == "" {
				key.Fingerprint = sibling.Fingerprint
			}
			if sibling.PublicKey != "" {
				key.PublicKey = sibling.PublicKey
			}
			if sibling.Comment != "" {
				key.Comment = sibling.Comment
			}
		} else if err != nil {
			key.PassphraseProtected = true
		}
	}
	if key.Type == "key" {
		key.Type = remoteTypeFromName(name)
	}
	return key, true
}

func looksLikeRemotePrivateKey(data []byte) bool {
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

func remoteKeyType(pub ssh.PublicKey) string {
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

func remoteTypeFromName(name string) string {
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
