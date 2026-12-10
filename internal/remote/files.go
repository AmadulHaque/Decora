package remote

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"sort"
	"strings"
	"time"
)

type FileEntry struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	IsDir   bool   `json:"isDir"`
	Size    int64  `json:"size"`
	ModTime string `json:"modTime"`
	Mode    string `json:"mode"`
}

const maxFileRead = 2 * 1024 * 1024

func (s *Service) Files(ctx context.Context, serverID, dir string) ([]FileEntry, error) {
	sc, cleanup, err := s.sftpClient(ctx, serverID)
	if err != nil {
		return nil, err
	}
	defer cleanup()

	home, _ := sc.Getwd()
	target := remotePath(dir, home)
	entries, err := sc.ReadDir(target)
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", target, err)
	}
	out := make([]FileEntry, 0, len(entries))
	for _, entry := range entries {
		full := path.Join(target, entry.Name())
		out = append(out, FileEntry{
			Name:    entry.Name(),
			Path:    full,
			IsDir:   entry.IsDir(),
			Size:    entry.Size(),
			ModTime: entry.ModTime().UTC().Format(time.RFC3339),
			Mode:    entry.Mode().String(),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsDir != out[j].IsDir {
			return out[i].IsDir
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

func (s *Service) ReadFile(ctx context.Context, serverID, file string) (string, error) {
	sc, cleanup, err := s.sftpClient(ctx, serverID)
	if err != nil {
		return "", err
	}
	defer cleanup()

	home, _ := sc.Getwd()
	target := remotePath(file, home)
	info, err := sc.Stat(target)
	if err != nil {
		return "", fmt.Errorf("stat %s: %w", target, err)
	}
	if info.IsDir() {
		return "", errors.New("path is a directory")
	}
	if info.Size() > maxFileRead {
		return "", fmt.Errorf("file is larger than %d MB", maxFileRead/(1024*1024))
	}
	f, err := sc.Open(target)
	if err != nil {
		return "", err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxFileRead+1))
	if err != nil {
		return "", err
	}
	if len(raw) > maxFileRead {
		return "", fmt.Errorf("file is larger than %d MB", maxFileRead/(1024*1024))
	}
	if bytes.IndexByte(raw, 0) >= 0 {
		return "", errors.New("binary files cannot be opened in the text editor")
	}
	return string(raw), nil
}

func (s *Service) WriteFile(ctx context.Context, serverID, file, content string) error {
	sc, cleanup, err := s.sftpClient(ctx, serverID)
	if err != nil {
		return err
	}
	defer cleanup()

	home, _ := sc.Getwd()
	target := remotePath(file, home)
	f, err := sc.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
	if err != nil {
		return fmt.Errorf("open %s: %w", target, err)
	}
	defer f.Close()
	if _, err := f.Write([]byte(content)); err != nil {
		return err
	}
	return nil
}

func remotePath(input, home string) string {
	input = strings.TrimSpace(input)
	if input == "" || input == "~" {
		return home
	}
	if strings.HasPrefix(input, "~/") {
		return path.Join(home, strings.TrimPrefix(input, "~/"))
	}
	if strings.HasPrefix(input, "/") {
		return path.Clean(input)
	}
	return path.Join(home, input)
}
