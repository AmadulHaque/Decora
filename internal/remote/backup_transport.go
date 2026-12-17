package remote

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

type safeBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *safeBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *safeBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func validBackupRemotePath(remotePath string) error {
	remotePath = strings.TrimSpace(remotePath)
	if remotePath == "" || !strings.HasPrefix(remotePath, "/") || strings.Contains(remotePath, "..") {
		return errors.New("invalid remote path")
	}
	return nil
}

// RunBackupCommand runs a shell script over a fresh SSH connection and can
// stop the remote process when the context is cancelled.
func (s *Service) RunBackupCommand(ctx context.Context, serverID, script string) (string, int, error) {
	if err := ctx.Err(); err != nil {
		return "", -1, err
	}
	client, err := s.dial(ctx, serverID)
	if err != nil {
		return "", -1, err
	}
	defer client.Close()
	session, err := client.NewSession()
	if err != nil {
		return "", -1, err
	}
	out := &safeBuffer{}
	session.Stdout = out
	session.Stderr = out
	if err := session.Start(script); err != nil {
		_ = session.Close()
		return "", -1, err
	}
	done := make(chan error, 1)
	go func() { done <- session.Wait() }()
	select {
	case waitErr := <-done:
		if waitErr != nil {
			var exitErr *ssh.ExitError
			if errors.As(waitErr, &exitErr) {
				return out.String(), exitErr.ExitStatus(), nil
			}
			return out.String(), -1, waitErr
		}
		return out.String(), 0, nil
	case <-ctx.Done():
		_ = session.Signal(ssh.SIGTERM)
		_ = session.Close()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
		return out.String(), -1, ctx.Err()
	}
}

// DownloadBackupFile streams a remote file to localPath in chunks with
// progress and cancellation. Partial local files are removed on failure.
func (s *Service) DownloadBackupFile(ctx context.Context, serverID, remotePath, localPath string, progress func(done, total int64)) error {
	if err := validBackupRemotePath(remotePath); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	sc, cleanup, err := s.sftpClient(ctx, serverID)
	if err != nil {
		return err
	}
	defer cleanup()
	info, err := sc.Stat(remotePath)
	if err != nil {
		return fmt.Errorf("stat remote file: %w", err)
	}
	if info.IsDir() {
		return errors.New("remote backup path is a folder")
	}
	remote, err := sc.Open(remotePath)
	if err != nil {
		return fmt.Errorf("open remote file: %w", err)
	}
	defer remote.Close()
	if err := os.MkdirAll(path.Dir(localPath), 0o755); err != nil {
		return err
	}
	local, err := os.OpenFile(localPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	cleanupLocal := true
	defer func() {
		_ = local.Close()
		if cleanupLocal {
			_ = os.Remove(localPath)
		}
	}()
	total := info.Size()
	buf := make([]byte, 128*1024)
	var done int64
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, readErr := remote.Read(buf)
		if n > 0 {
			if _, err := local.Write(buf[:n]); err != nil {
				return err
			}
			done += int64(n)
			if progress != nil {
				progress(done, total)
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				break
			}
			return readErr
		}
	}
	if done != total {
		return fmt.Errorf("download incomplete: got %d of %d bytes", done, total)
	}
	if err := local.Sync(); err != nil {
		return err
	}
	if err := local.Close(); err != nil {
		return err
	}
	cleanupLocal = false
	return nil
}

// UploadBackupFile streams a local file to an absolute remote path with 0600
// permissions by default and progress reporting.
func (s *Service) UploadBackupFile(ctx context.Context, serverID, localPath, remotePath string, mode os.FileMode, progress func(done, total int64)) error {
	if err := validBackupRemotePath(remotePath); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	local, err := os.Open(localPath)
	if err != nil {
		return err
	}
	defer local.Close()
	info, err := local.Stat()
	if err != nil {
		return err
	}
	sc, cleanup, err := s.sftpClient(ctx, serverID)
	if err != nil {
		return err
	}
	defer cleanup()
	if dir := path.Dir(remotePath); dir != "" && dir != "/" {
		if err := sc.MkdirAll(dir); err != nil {
			return fmt.Errorf("create remote folder: %w", err)
		}
	}
	remote, err := sc.OpenFile(remotePath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
	if err != nil {
		return fmt.Errorf("open remote file: %w", err)
	}
	cleanupRemote := true
	defer func() {
		_ = remote.Close()
		if cleanupRemote {
			_ = sc.Remove(remotePath)
		}
	}()
	total := info.Size()
	buf := make([]byte, 128*1024)
	var done int64
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, readErr := local.Read(buf)
		if n > 0 {
			if _, err := remote.Write(buf[:n]); err != nil {
				return err
			}
			done += int64(n)
			if progress != nil {
				progress(done, total)
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				break
			}
			return readErr
		}
	}
	if done != total {
		return fmt.Errorf("upload incomplete: sent %d of %d bytes", done, total)
	}
	if err := remote.Close(); err != nil {
		return err
	}
	if mode != 0 {
		if err := sc.Chmod(remotePath, mode); err != nil {
			return err
		}
	}
	cleanupRemote = false
	return nil
}

// WriteBackupFile writes small files (for example a 0600 env file) over SFTP
// without putting secret contents on a command line.
func (s *Service) WriteBackupFile(ctx context.Context, serverID, remotePath string, data []byte, mode os.FileMode) error {
	if err := validBackupRemotePath(remotePath); err != nil {
		return err
	}
	sc, cleanup, err := s.sftpClient(ctx, serverID)
	if err != nil {
		return err
	}
	defer cleanup()
	if dir := path.Dir(remotePath); dir != "" && dir != "/" {
		if err := sc.MkdirAll(dir); err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	f, err := sc.OpenFile(remotePath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = sc.Remove(remotePath)
		return err
	}
	if err := f.Close(); err != nil {
		_ = sc.Remove(remotePath)
		return err
	}
	if mode != 0 {
		if err := sc.Chmod(remotePath, mode); err != nil {
			return err
		}
	}
	return nil
}

// StatBackupFile reports the remote file size.
func (s *Service) StatBackupFile(ctx context.Context, serverID, remotePath string) (int64, error) {
	if err := validBackupRemotePath(remotePath); err != nil {
		return 0, err
	}
	sc, cleanup, err := s.sftpClient(ctx, serverID)
	if err != nil {
		return 0, err
	}
	defer cleanup()
	info, err := sc.Stat(remotePath)
	if err != nil {
		return 0, err
	}
	if info.IsDir() {
		return 0, errors.New("remote path is a folder")
	}
	return info.Size(), nil
}

// RemoveBackupFile deletes one remote file.
func (s *Service) RemoveBackupFile(ctx context.Context, serverID, remotePath string) error {
	if err := validBackupRemotePath(remotePath); err != nil {
		return err
	}
	sc, cleanup, err := s.sftpClient(ctx, serverID)
	if err != nil {
		return err
	}
	defer cleanup()
	return sc.Remove(remotePath)
}
