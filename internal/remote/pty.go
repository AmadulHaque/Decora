package remote

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"

	"github.com/creack/pty"
	"golang.org/x/crypto/ssh"
)

// TerminalHandlers receives streamed output and the final exit status of a
// terminal session. Both callbacks may run concurrently from reader goroutines.
type TerminalHandlers struct {
	Data func([]byte)
	Exit func(code int, message string)
}

// PtySession is one interactive shell: either an SSH PTY or a local PTY.
type PtySession struct {
	mu       sync.Mutex
	stdin    io.WriteCloser
	session  *ssh.Session
	client   *ssh.Client
	file     *os.File
	process  *os.Process
	closed   bool
	handlers TerminalHandlers
	exitOnce sync.Once
	emitMu   sync.Mutex
}

func normalizeSize(cols, rows int) (int, int) {
	if cols <= 0 {
		cols = 100
	}
	if rows <= 0 {
		rows = 30
	}
	return cols, rows
}

func (p *PtySession) emit(data []byte) {
	if len(data) == 0 || p.handlers.Data == nil {
		return
	}
	chunk := append([]byte(nil), data...)
	p.emitMu.Lock()
	defer p.emitMu.Unlock()
	p.handlers.Data(chunk)
}

func (p *PtySession) finish(code int, message string) {
	p.exitOnce.Do(func() {
		if p.handlers.Exit != nil {
			p.handlers.Exit(code, message)
		}
	})
}

func (p *PtySession) pump(reader io.Reader) {
	buf := make([]byte, 32*1024)
	for {
		n, err := reader.Read(buf)
		if n > 0 {
			p.emit(buf[:n])
		}
		if err != nil {
			return
		}
	}
}

// Write sends raw terminal input to the shell.
func (p *PtySession) Write(data []byte) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed || p.stdin == nil {
		return errors.New("terminal session is closed")
	}
	_, err := p.stdin.Write(data)
	return err
}

// Resize changes the terminal window size in cells.
func (p *PtySession) Resize(cols, rows int) error {
	cols, rows = normalizeSize(cols, rows)
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return nil
	}
	if p.session != nil {
		return p.session.WindowChange(rows, cols)
	}
	if p.file != nil {
		return pty.Setsize(p.file, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)})
	}
	return nil
}

// Close ends the shell and its SSH connection. It is safe to call twice.
func (p *PtySession) Close() error {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return nil
	}
	p.closed = true
	stdin, session, client, file, process := p.stdin, p.session, p.client, p.file, p.process
	p.mu.Unlock()

	if stdin != nil {
		_ = stdin.Close()
	}
	if session != nil {
		_ = session.Close()
	}
	if client != nil {
		_ = client.Close()
	}
	if file != nil {
		_ = file.Close()
	}
	if process != nil {
		_ = process.Kill()
	}
	return nil
}

// OpenSSHTerminal starts an interactive shell over SSH with a real PTY.
func (s *Service) OpenSSHTerminal(ctx context.Context, serverID string, cols, rows int, handlers TerminalHandlers) (*PtySession, error) {
	cols, rows = normalizeSize(cols, rows)
	client, err := s.dial(ctx, serverID)
	if err != nil {
		return nil, err
	}
	session, err := client.NewSession()
	if err != nil {
		_ = client.Close()
		return nil, err
	}
	modes := ssh.TerminalModes{
		ssh.ECHO:          1,
		ssh.TTY_OP_ISPEED: 14400,
		ssh.TTY_OP_OSPEED: 14400,
	}
	if err := session.RequestPty("xterm-256color", rows, cols, modes); err != nil {
		_ = session.Close()
		_ = client.Close()
		return nil, fmt.Errorf("request pty: %w", err)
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
	stderr, err := session.StderrPipe()
	if err != nil {
		_ = session.Close()
		_ = client.Close()
		return nil, err
	}
	if err := session.Shell(); err != nil {
		_ = session.Close()
		_ = client.Close()
		return nil, fmt.Errorf("start shell: %w", err)
	}

	terminal := &PtySession{
		stdin:    stdin,
		session:  session,
		client:   client,
		handlers: handlers,
	}
	go terminal.pump(stdout)
	go terminal.pump(stderr)
	go terminal.waitSSH()
	return terminal, nil
}

func (p *PtySession) waitSSH() {
	err := p.session.Wait()
	code, message := 0, ""
	if err != nil {
		var exitErr *ssh.ExitError
		if errors.As(err, &exitErr) {
			code = exitErr.ExitStatus()
		} else {
			var missing *ssh.ExitMissingError
			if !errors.As(err, &missing) {
				message = err.Error()
			}
		}
	}
	p.finish(code, message)
	_ = p.Close()
}

// OpenLocalTerminal starts an interactive login shell on this computer with a
// real PTY. It uses $SHELL, so the user's own tab completion and prompt apply.
func (s *Service) OpenLocalTerminal(cols, rows int, handlers TerminalHandlers) (*PtySession, error) {
	shell := strings.TrimSpace(os.Getenv("SHELL"))
	if shell == "" {
		shell = "/bin/sh"
	}
	return openLocalTerminal(shell, cols, rows, handlers)
}

func openLocalTerminal(shell string, cols, rows int, handlers TerminalHandlers) (*PtySession, error) {
	cols, rows = normalizeSize(cols, rows)
	cmd := exec.Command(shell, "-l")
	cmd.Env = append(os.Environ(), "TERM=xterm-256color", "COLORTERM=truecolor")
	file, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)})
	if err != nil {
		return nil, fmt.Errorf("start local shell: %w", err)
	}

	terminal := &PtySession{
		stdin:    file,
		file:     file,
		process:  cmd.Process,
		handlers: handlers,
	}
	go terminal.pump(file)
	go terminal.waitLocal(cmd)
	return terminal, nil
}

func (p *PtySession) waitLocal(cmd *exec.Cmd) {
	err := cmd.Wait()
	code, message := 0, ""
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			code = exitErr.ExitCode()
		} else {
			message = err.Error()
		}
	}
	p.finish(code, message)
	_ = p.Close()
}
