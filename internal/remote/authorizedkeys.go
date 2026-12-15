package remote

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

const authorizedKeysPath = ".ssh/authorized_keys"

// appendAuthorizedKey adds the exact line once. Existing lines, comments and
// the file's trailing newline are preserved.
func appendAuthorizedKey(content, line string) (string, bool) {
	line = strings.TrimSpace(line)
	if line == "" {
		return content, false
	}
	for _, existing := range strings.Split(content, "\n") {
		if strings.TrimSpace(existing) == line {
			return content, false
		}
	}
	if content != "" && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	return content + line + "\n", true
}

// removeAuthorizedKey removes only the exact matching line. Other keys,
// options and comments are left untouched.
func removeAuthorizedKey(content, line string) (string, bool) {
	line = strings.TrimSpace(line)
	if line == "" {
		return content, false
	}
	lines := strings.Split(content, "\n")
	kept := make([]string, 0, len(lines))
	removed := false
	for _, existing := range lines {
		if strings.TrimSpace(existing) == line {
			removed = true
			continue
		}
		kept = append(kept, existing)
	}
	if !removed {
		return content, false
	}
	return strings.Join(kept, "\n"), true
}

// InstallAuthorizedKey idempotently ensures the key line exists for the given
// remote user and fixes .ssh permissions.
func (s *Service) InstallAuthorizedKey(ctx context.Context, serverID, remoteUser, publicKey string) error {
	creds, err := s.servers.Credentials(ctx, serverID)
	if err != nil {
		return err
	}
	user := strings.TrimSpace(remoteUser)
	if user == "" {
		user = creds.Username
	}
	line := strings.TrimSpace(publicKey)
	if line == "" {
		return errors.New("the public key is empty")
	}

	if user != creds.Username {
		content, err := s.readAuthorizedKeysAs(ctx, serverID, user)
		if err != nil {
			return err
		}
		updated, changed := appendAuthorizedKey(content, line)
		if !changed {
			return nil
		}
		return s.writeAuthorizedKeysAs(ctx, serverID, user, updated)
	}

	client, cleanup, err := s.sftpClient(ctx, serverID)
	if err != nil {
		return err
	}
	defer cleanup()

	content, err := readSFTPFile(client, authorizedKeysPath)
	if err != nil {
		return err
	}
	if err := client.MkdirAll(".ssh"); err != nil {
		return fmt.Errorf("create remote .ssh folder: %w", err)
	}
	if err := client.Chmod(".ssh", 0o700); err != nil {
		return fmt.Errorf("secure remote .ssh folder: %w", err)
	}

	updated, changed := appendAuthorizedKey(content, line)
	if !changed {
		_ = client.Chmod(authorizedKeysPath, 0o600)
		return nil
	}
	return writeSFTPFile(client, authorizedKeysPath, updated)
}

// RemoveAuthorizedKey removes exactly the key line and leaves everything else.
func (s *Service) RemoveAuthorizedKey(ctx context.Context, serverID, remoteUser, publicKey string) error {
	creds, err := s.servers.Credentials(ctx, serverID)
	if err != nil {
		return err
	}
	user := strings.TrimSpace(remoteUser)
	if user == "" {
		user = creds.Username
	}
	line := strings.TrimSpace(publicKey)
	if line == "" {
		return errors.New("the public key is empty")
	}

	if user != creds.Username {
		content, err := s.readAuthorizedKeysAs(ctx, serverID, user)
		if err != nil {
			return err
		}
		updated, changed := removeAuthorizedKey(content, line)
		if !changed {
			return nil
		}
		return s.writeAuthorizedKeysAs(ctx, serverID, user, updated)
	}

	client, cleanup, err := s.sftpClient(ctx, serverID)
	if err != nil {
		return err
	}
	defer cleanup()

	content, err := readSFTPFile(client, authorizedKeysPath)
	if err != nil {
		return err
	}
	updated, changed := removeAuthorizedKey(content, line)
	if !changed {
		return nil
	}
	return writeSFTPFile(client, authorizedKeysPath, updated)
}

// TestKeyAuth opens a fresh connection using only the given key.
func (s *Service) TestKeyAuth(ctx context.Context, serverID, remoteUser string, privateKey []byte, passphrase string) error {
	creds, err := s.servers.Credentials(ctx, serverID)
	if err != nil {
		return err
	}
	var signer ssh.Signer
	if passphrase != "" {
		signer, err = ssh.ParsePrivateKeyWithPassphrase(privateKey, []byte(passphrase))
	} else {
		signer, err = ssh.ParsePrivateKey(privateKey)
	}
	if err != nil {
		return fmt.Errorf("parse private key: %w", err)
	}
	user := strings.TrimSpace(remoteUser)
	if user == "" {
		user = creds.Username
	}
	addr := net.JoinHostPort(creds.Host, strconv.Itoa(creds.Port))
	config := &ssh.ClientConfig{
		User:            user,
		Auth:            []ssh.AuthMethod{ssh.PublicKeys(signer)},
		HostKeyCallback: s.hostKeyCallback(ctx, creds),
		Timeout:         12 * time.Second,
	}
	client, err := ssh.Dial("tcp", addr, config)
	if err != nil {
		return fmt.Errorf("key login failed: %w", err)
	}
	return client.Close()
}

func readSFTPFile(client *sftp.Client, path string) (string, error) {
	file, err := client.Open(path)
	if err != nil {
		if isNoSuchFile(err) {
			return "", nil
		}
		return "", fmt.Errorf("read remote %s: %w", path, err)
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil {
		return "", fmt.Errorf("read remote %s: %w", path, err)
	}
	return string(data), nil
}

func writeSFTPFile(client *sftp.Client, path, content string) error {
	file, err := client.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
	if err != nil {
		return fmt.Errorf("open remote %s: %w", path, err)
	}
	if _, err := file.Write([]byte(content)); err != nil {
		file.Close()
		return fmt.Errorf("write remote %s: %w", path, err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("write remote %s: %w", path, err)
	}
	if err := client.Chmod(path, 0o600); err != nil {
		return fmt.Errorf("secure remote %s: %w", path, err)
	}
	return nil
}

func isNoSuchFile(err error) bool {
	var status *sftp.StatusError
	if errors.As(err, &status) {
		return status.Code == uint32(sftp.ErrSSHFxNoSuchFile)
	}
	return os.IsNotExist(err)
}

func (s *Service) readAuthorizedKeysAs(ctx context.Context, serverID, user string) (string, error) {
	script := `h="$(getent passwd ` + quote(user) + ` | cut -d: -f6)"
test -n "$h" || { echo "unknown user"; exit 2; }
sudo -n cat "$h/.ssh/authorized_keys" 2>/dev/null`
	out, code, err := s.run(ctx, serverID, script)
	if err != nil {
		return "", err
	}
	if code == 2 {
		return "", fmt.Errorf("remote user %q does not exist", user)
	}
	return out, nil
}

func (s *Service) writeAuthorizedKeysAs(ctx context.Context, serverID, user, content string) error {
	encoded := base64.StdEncoding.EncodeToString([]byte(content))
	script := `set -e
h="$(getent passwd ` + quote(user) + ` | cut -d: -f6)"
test -n "$h" || { echo "unknown user"; exit 2; }
sudo -n mkdir -p "$h/.ssh"
printf '%s' ` + quote(encoded) + ` | base64 -d | sudo -n tee "$h/.ssh/authorized_keys" >/dev/null
sudo -n chmod 700 "$h/.ssh"
sudo -n chmod 600 "$h/.ssh/authorized_keys"
sudo -n chown -R ` + quote(user) + ` "$h/.ssh"`
	out, code, err := s.run(ctx, serverID, script)
	if err != nil {
		return err
	}
	if code == 2 {
		return fmt.Errorf("remote user %q does not exist", user)
	}
	if code != 0 {
		detail := strings.TrimSpace(out)
		if detail == "" {
			detail = "passwordless sudo is required to install for another user"
		}
		return fmt.Errorf("could not update authorized_keys for %s: %s", user, detail)
	}
	return nil
}
