package remote

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"

	"daystack/internal/servers"
)

type Service struct {
	servers *servers.Service

	mu     sync.Mutex
	cwd    map[string]string
	shells map[string]*shellSession
}

func New(serverSvc *servers.Service) *Service {
	return &Service{
		servers: serverSvc,
		cwd:     map[string]string{},
		shells:  map[string]*shellSession{},
	}
}

// Close ends every persistent terminal shell and its SSH connection.
func (s *Service) Close() {
	s.mu.Lock()
	shells := s.shells
	s.shells = map[string]*shellSession{}
	s.mu.Unlock()
	for _, shell := range shells {
		shell.close()
	}
}

// dial opens an SSH connection using the saved credentials. Unknown host keys
// are trusted on first use and stored on the server record; later mismatches
// are rejected.
func (s *Service) dial(ctx context.Context, serverID string) (*ssh.Client, error) {
	creds, err := s.servers.Credentials(ctx, serverID)
	if err != nil {
		return nil, err
	}
	auth, cleanup, err := authMethods(creds)
	if err != nil {
		return nil, err
	}
	defer cleanup()
	addr := net.JoinHostPort(creds.Host, strconv.Itoa(creds.Port))
	config := &ssh.ClientConfig{
		User:            creds.Username,
		Auth:            auth,
		HostKeyCallback: s.hostKeyCallback(ctx, creds),
		Timeout:         12 * time.Second,
	}
	client, err := ssh.Dial("tcp", addr, config)
	if err != nil {
		return nil, fmt.Errorf("connect %s: %w", addr, err)
	}
	return client, nil
}

func (s *Service) hostKeyCallback(ctx context.Context, creds servers.Credentials) ssh.HostKeyCallback {
	return func(_ string, _ net.Addr, key ssh.PublicKey) error {
		fingerprint := ssh.FingerprintSHA256(key)
		if strings.TrimSpace(creds.HostKeyFingerprint) == "" {
			return s.servers.SaveHostKey(ctx, creds.ID, fingerprint)
		}
		if fingerprint != creds.HostKeyFingerprint {
			return fmt.Errorf(
				"host key changed for %s (expected %s, got %s); refusing to connect",
				creds.Host, creds.HostKeyFingerprint, fingerprint,
			)
		}
		return nil
	}
}

type Probe struct {
	Hostname  string `json:"hostname"`
	OS        string `json:"os"`
	Kernel    string `json:"kernel"`
	LatencyMS int64  `json:"latencyMs"`
}

// Probe opens a fresh SSH connection and reports its auth/connect latency
// plus a little read-only host identity. It never runs a mutating command.
func (s *Service) Probe(ctx context.Context, serverID string) (Probe, error) {
	started := time.Now()
	client, err := s.dial(ctx, serverID)
	if err != nil {
		return Probe{}, err
	}
	defer client.Close()
	probe := Probe{LatencyMS: time.Since(started).Milliseconds()}

	out, code, err := runScript(client, `hostname; . /etc/os-release 2>/dev/null; printf '%s\n' "$PRETTY_NAME"; uname -r`)
	if err != nil {
		return Probe{}, err
	}
	if code != 0 {
		return Probe{}, fmt.Errorf("host identity command exited with %d", code)
	}
	lines := strings.Split(strings.TrimRight(out, "\r\n"), "\n")
	if len(lines) > 0 {
		probe.Hostname = strings.TrimSpace(lines[0])
	}
	if len(lines) > 1 {
		probe.OS = strings.TrimSpace(lines[1])
	}
	if len(lines) > 2 {
		probe.Kernel = strings.TrimSpace(lines[2])
	}
	return probe, nil
}

func authMethods(creds servers.Credentials) ([]ssh.AuthMethod, func(), error) {
	if creds.UseAgent {
		socket := strings.TrimSpace(os.Getenv("SSH_AUTH_SOCK"))
		if socket == "" {
			return nil, func() {}, errors.New("SSH_AUTH_SOCK is not set; start ssh-agent or choose key/password authentication")
		}
		conn, err := net.Dial("unix", socket)
		if err != nil {
			return nil, func() {}, fmt.Errorf("connect SSH agent: %w", err)
		}
		client := agent.NewClient(conn)
		return []ssh.AuthMethod{ssh.PublicKeysCallback(client.Signers)}, func() { _ = conn.Close() }, nil
	}
	if creds.AuthType == "password" {
		if creds.Password == "" {
			return nil, func() {}, errors.New("no password stored for this server")
		}
		return []ssh.AuthMethod{ssh.Password(creds.Password)}, func() {}, nil
	}

	path, err := expandPath(creds.KeyPath)
	if err != nil {
		return nil, func() {}, err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, func() {}, fmt.Errorf("read private key %s: %w", path, err)
	}
	var signer ssh.Signer
	if creds.KeyPassphrase != "" {
		signer, err = ssh.ParsePrivateKeyWithPassphrase(raw, []byte(creds.KeyPassphrase))
	} else {
		signer, err = ssh.ParsePrivateKey(raw)
	}
	if err != nil {
		return nil, func() {}, fmt.Errorf("parse private key: %w", err)
	}
	return []ssh.AuthMethod{ssh.PublicKeys(signer)}, func() {}, nil
}

func expandPath(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", errors.New("private key path is empty")
	}
	if path == "~" || strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, strings.TrimPrefix(path, "~")), nil
	}
	return path, nil
}

// runScript executes a script over SSH and returns combined output and the
// exit code. A non-zero exit is not treated as a transport error.
func runScript(client *ssh.Client, script string) (string, int, error) {
	session, err := client.NewSession()
	if err != nil {
		return "", -1, err
	}
	defer session.Close()
	out, runErr := session.CombinedOutput(script)
	code := 0
	if runErr != nil {
		var exitErr *ssh.ExitError
		if errors.As(runErr, &exitErr) {
			code = exitErr.ExitStatus()
		} else {
			return string(out), -1, runErr
		}
	}
	return string(out), code, nil
}

func (s *Service) run(ctx context.Context, serverID, script string) (string, int, error) {
	client, err := s.dial(ctx, serverID)
	if err != nil {
		return "", -1, err
	}
	defer client.Close()
	return runScript(client, script)
}

func (s *Service) runTrimmed(ctx context.Context, serverID, script string) string {
	out, _, err := s.run(ctx, serverID, script)
	if err != nil {
		return "—"
	}
	out = strings.TrimSpace(out)
	if out == "" {
		return "—"
	}
	return out
}

// Dial opens an SSH connection for another service (for example the database
// tunnel). The caller owns the returned client.
func (s *Service) Dial(ctx context.Context, serverID string) (*ssh.Client, error) {
	return s.dial(ctx, serverID)
}

// sftpClient returns an open SFTP client and a cleanup function.
func (s *Service) sftpClient(ctx context.Context, serverID string) (*sftp.Client, func(), error) {
	client, err := s.dial(ctx, serverID)
	if err != nil {
		return nil, nil, err
	}
	sc, err := sftp.NewClient(client)
	if err != nil {
		client.Close()
		return nil, nil, fmt.Errorf("open sftp: %w", err)
	}
	return sc, func() {
		sc.Close()
		client.Close()
	}, nil
}

func quote(path string) string {
	return "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
}

func (s *Service) setCwd(key, cwd string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cwd[key] = cwd
}

func (s *Service) getCwd(key string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cwd[key]
}

func (s *Service) resetCwd(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.cwd, key)
}
