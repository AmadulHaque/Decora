package remote

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync/atomic"

	"golang.org/x/crypto/ssh"
)

var markerSeq atomic.Uint64

type shellSession struct {
	client  *ssh.Client
	session *ssh.Session
	stdin   io.WriteCloser
	reader  *bufio.Reader
}

func (s *shellSession) close() {
	if s.session != nil {
		_ = s.session.Close()
	}
	if s.client != nil {
		_ = s.client.Close()
	}
}

type TerminalResult struct {
	Output   string `json:"output"`
	Cwd      string `json:"cwd"`
	ExitCode int    `json:"exitCode"`
}

var sectionScripts = map[string]string{
	"docker": `if command -v docker >/dev/null 2>&1; then
docker ps -a --format 'table {{.Names}}\t{{.Image}}\t{{.Status}}\t{{.Ports}}' 2>&1
echo
docker images --format 'table {{.Repository}}\t{{.Tag}}\t{{.Size}}' 2>&1
else
echo 'Docker is not installed on this server.'
fi`,
	"web": `if command -v nginx >/dev/null 2>&1; then
systemctl status nginx --no-pager -l 2>&1 | head -25
echo
echo '--- server_name / listen ---'
nginx -T 2>/dev/null | grep -E 'server_name|listen' | head -40
elif command -v apache2 >/dev/null 2>&1; then
systemctl status apache2 --no-pager -l 2>&1 | head -25
echo
apache2ctl -S 2>&1 | head -40
else
echo 'No nginx or apache2 installation detected.'
fi`,
	"databases": `for svc in postgresql mysql mariadb redis-server; do
  printf '%-14s ' "$svc"
  systemctl is-active "$svc" 2>/dev/null || echo 'unknown'
done
echo
for bin in psql mysql redis-cli; do
  if command -v "$bin" >/dev/null 2>&1; then "$bin" --version 2>&1 | head -1; fi
done`,
	"runtimes": `for c in node npm go python3 python php ruby java docker; do
  printf '%-10s ' "$c"
  if command -v "$c" >/dev/null 2>&1; then "$c" --version 2>&1 | head -1; else echo 'not installed'; fi
done`,
	"cron": `echo '--- user crontab ---'
crontab -l 2>&1
echo
echo '--- system timers ---'
systemctl list-timers --all --no-pager 2>/dev/null | head -20 || true`,
	"processes": `ps aux --sort=-%cpu 2>/dev/null | head -16 || ps aux 2>/dev/null | head -16`,
	"users": `echo 'user:uid:shell'
cut -d: -f1,3,7 /etc/passwd 2>/dev/null | sort`,
	"firewall": `if command -v ufw >/dev/null 2>&1; then
  ufw status verbose 2>&1
elif command -v firewall-cmd >/dev/null 2>&1; then
  firewall-cmd --list-all 2>&1
elif command -v nft >/dev/null 2>&1; then
  nft list ruleset 2>&1 | head -60
else
  iptables -S 2>&1 | head -60
fi`,
	"services": `systemctl list-units --type=service --state=running --no-pager 2>/dev/null | head -30 || service --status-all 2>&1 | head -30`,
}

func (s *Service) Section(ctx context.Context, serverID, section string) (string, error) {
	script, ok := sectionScripts[section]
	if !ok {
		return "", fmt.Errorf("unknown server section %q", section)
	}
	out, _, err := s.run(ctx, serverID, script)
	return out, err
}

// Exec runs a single command over SSH from the login directory.
func (s *Service) Exec(ctx context.Context, serverID, command string) (TerminalResult, error) {
	out, code, err := s.run(ctx, serverID, command)
	if err != nil {
		return TerminalResult{}, err
	}
	return TerminalResult{Output: out, Cwd: "~", ExitCode: code}, nil
}

func displayCwd(cwd string) string {
	if cwd == "" {
		return "~"
	}
	return cwd
}

func cdScript(cwd string) string {
	if cwd == "" {
		return "cd ~"
	}
	return "cd " + quote(cwd)
}

// TerminalRun executes a command in a persistent shell for this terminal.
// Shell variables, environment changes and the working directory survive
// between commands, and each terminal tab gets its own shell.
func (s *Service) TerminalRun(ctx context.Context, serverID, termID, command string) (TerminalResult, error) {
	key := "ssh:" + serverID + ":" + termID
	trimmed := strings.TrimSpace(command)
	if trimmed == "" {
		return TerminalResult{Cwd: displayCwd(s.getCwd(key))}, nil
	}
	return s.runPersistent(ctx, serverID, key, command)
}

func (s *Service) getShell(ctx context.Context, serverID, key string) (*shellSession, error) {
	s.mu.Lock()
	existing := s.shells[key]
	s.mu.Unlock()
	if existing != nil {
		return existing, nil
	}

	client, err := s.dial(ctx, serverID)
	if err != nil {
		return nil, err
	}
	session, err := client.NewSession()
	if err != nil {
		_ = client.Close()
		return nil, err
	}
	stdin, err := session.StdinPipe()
	if err != nil {
		_ = session.Close()
		_ = client.Close()
		return nil, err
	}
	stdout, err := session.StdoutPipe()
	if err != nil {
		_ = session.Close()
		_ = client.Close()
		return nil, err
	}
	if err := session.Start("sh"); err != nil {
		_ = session.Close()
		_ = client.Close()
		return nil, err
	}
	shell := &shellSession{
		client:  client,
		session: session,
		stdin:   stdin,
		reader:  bufio.NewReader(stdout),
	}
	if _, err := fmt.Fprintln(stdin, "exec 2>&1"); err != nil {
		shell.close()
		return nil, err
	}

	s.mu.Lock()
	if current := s.shells[key]; current != nil {
		s.mu.Unlock()
		shell.close()
		return current, nil
	}
	s.shells[key] = shell
	s.mu.Unlock()
	return shell, nil
}

func (s *Service) dropShell(key string, shell *shellSession) {
	s.mu.Lock()
	if s.shells[key] == shell {
		delete(s.shells, key)
	}
	s.mu.Unlock()
	shell.close()
}

func (s *Service) runPersistent(ctx context.Context, serverID, key, command string) (TerminalResult, error) {
	shell, err := s.getShell(ctx, serverID, key)
	if err != nil {
		return TerminalResult{}, err
	}
	marker := fmt.Sprintf("__DAYSTACK_DONE_%d__", markerSeq.Add(1))
	script := fmt.Sprintf("%s\nprintf '\\n%s:%%s:%%s\\n' \"$?\" \"$PWD\"\n", command, marker)
	if _, err := io.WriteString(shell.stdin, script); err != nil {
		s.dropShell(key, shell)
		return TerminalResult{}, err
	}

	var out strings.Builder
	for {
		line, readErr := shell.reader.ReadString('\n')
		if readErr != nil {
			s.dropShell(key, shell)
			return TerminalResult{}, readErr
		}
		if exitCode, cwd, ok := parseShellMarker(line, marker); ok {
			if cwd == "" {
				cwd = s.getCwd(key)
			}
			s.setCwd(key, cwd)
			return TerminalResult{
				Output:   strings.TrimSuffix(out.String(), "\n"),
				Cwd:      displayCwd(cwd),
				ExitCode: exitCode,
			}, nil
		}
		out.WriteString(line)
	}
}

func parseShellMarker(line, marker string) (exitCode int, cwd string, ok bool) {
	prefix := marker + ":"
	if !strings.HasPrefix(line, prefix) {
		return 0, "", false
	}
	rest := strings.TrimSuffix(strings.TrimPrefix(line, prefix), "\n")
	code, path, found := strings.Cut(rest, ":")
	if !found {
		return 0, "", false
	}
	exitCode, _ = strconv.Atoi(code)
	return exitCode, path, true
}

// LocalExec is the local-machine equivalent of TerminalRun.
func (s *Service) LocalExec(termID, command string) (TerminalResult, error) {
	key := "local:" + termID
	cwd := s.getCwd(key)
	trimmed := strings.TrimSpace(command)

	if trimmed == "" {
		return TerminalResult{Cwd: displayCwd(cwd)}, nil
	}
	if trimmed == "pwd" {
		return TerminalResult{Output: displayCwd(cwd) + "\n", Cwd: displayCwd(cwd)}, nil
	}
	if trimmed == "clear" {
		return TerminalResult{Cwd: displayCwd(cwd)}, nil
	}
	if trimmed == "cd" || strings.HasPrefix(trimmed, "cd ") {
		arg := strings.TrimSpace(strings.TrimPrefix(trimmed, "cd"))
		if arg == "" {
			arg = "~"
		}
		out, code := localShell(cdScript(cwd) + " && cd " + arg + " && pwd")
		if code == 0 {
			next := strings.TrimSpace(out)
			if next == "" {
				next = cwd
			}
			s.setCwd(key, next)
			return TerminalResult{Cwd: displayCwd(next)}, nil
		}
		return TerminalResult{Output: out, Cwd: displayCwd(cwd), ExitCode: code}, nil
	}

	out, code := localShell(cdScript(cwd) + " && " + trimmed)
	return TerminalResult{Output: out, Cwd: displayCwd(cwd), ExitCode: code}, nil
}
