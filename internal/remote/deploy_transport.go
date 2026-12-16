package remote

import (
	"context"
	"fmt"
	"os"
	"path"
	"strings"
)

const maxDeployArchive = 250 * 1024 * 1024

// UploadDeployArchive uploads a local deployment archive to an absolute
// remote temporary path using SFTP.
func (s *Service) UploadDeployArchive(ctx context.Context, serverID, localPath, remotePath string) error {
	remotePath = strings.TrimSpace(remotePath)
	if !strings.HasPrefix(remotePath, "/") || strings.Contains(remotePath, "..") {
		return fmt.Errorf("invalid remote archive path")
	}
	info, err := os.Stat(localPath)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return fmt.Errorf("deployment source must be a zip file")
	}
	if info.Size() > maxDeployArchive {
		return fmt.Errorf("zip file is larger than %d MB", maxDeployArchive/(1024*1024))
	}
	data, err := os.ReadFile(localPath)
	if err != nil {
		return err
	}
	return s.WriteDeployFile(ctx, serverID, remotePath, data)
}

// WriteDeployFile writes bytes to an absolute remote file path, creating
// parent directories as needed. Used for temporary deploy scripts.
func (s *Service) WriteDeployFile(ctx context.Context, serverID, remotePath string, data []byte) error {
	remotePath = strings.TrimSpace(remotePath)
	if !strings.HasPrefix(remotePath, "/") || strings.Contains(remotePath, "..") {
		return fmt.Errorf("invalid remote file path")
	}
	sc, cleanup, err := s.sftpClient(ctx, serverID)
	if err != nil {
		return err
	}
	defer cleanup()
	if dir := path.Dir(remotePath); dir != "" && dir != "/" {
		if err := sc.MkdirAll(dir); err != nil {
			return fmt.Errorf("create remote folder %s: %w", dir, err)
		}
	}
	f, err := sc.OpenFile(remotePath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
	if err != nil {
		return fmt.Errorf("open remote file %s: %w", remotePath, err)
	}
	defer f.Close()
	if _, err := f.Write(data); err != nil {
		return fmt.Errorf("write remote file %s: %w", remotePath, err)
	}
	return nil
}

// RemoveDeployDir removes a temporary deployment directory on the remote host.
func (s *Service) RemoveDeployDir(ctx context.Context, serverID, remoteDir string) error {
	remoteDir = strings.TrimSpace(remoteDir)
	if !strings.HasPrefix(remoteDir, "/tmp/daystack-deploy-") || strings.Contains(remoteDir, "..") {
		return fmt.Errorf("invalid deploy temp directory")
	}
	sc, cleanup, err := s.sftpClient(ctx, serverID)
	if err != nil {
		return err
	}
	defer cleanup()
	return sc.RemoveAll(remoteDir)
}

// RunDeployScript executes a shell script (already uploaded to the server)
// with a server-side timeout and returns combined output and exit code.
func (s *Service) RunDeployScript(ctx context.Context, serverID, remoteScript string) (string, int, error) {
	remoteScript = strings.TrimSpace(remoteScript)
	if !strings.HasPrefix(remoteScript, "/tmp/daystack-deploy-") || strings.Contains(remoteScript, "..") {
		return "", -1, fmt.Errorf("invalid deploy script path")
	}
	command := "if command -v timeout >/dev/null 2>&1; then timeout 300 bash " + quote(remoteScript) +
		"; else bash " + quote(remoteScript) + "; fi"
	return s.run(ctx, serverID, command)
}
