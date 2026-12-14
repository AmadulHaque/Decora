package remote

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/pkg/sftp"
)

type FileEntry struct {
	Name      string `json:"name"`
	Path      string `json:"path"`
	IsDir     bool   `json:"isDir"`
	Size      int64  `json:"size"`
	ModTime   string `json:"modTime"`
	Mode      string `json:"mode"`
	ModeOctal string `json:"modeOctal"`
	Owner     string `json:"owner"`
	Group     string `json:"group"`
}

const (
	maxFileRead     = 2 * 1024 * 1024
	maxFileTransfer = 50 * 1024 * 1024
)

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
	uids := map[string]bool{}
	gids := map[string]bool{}
	for _, entry := range entries {
		full := path.Join(target, entry.Name())
		owner, group := "", ""
		if stat, ok := entry.Sys().(*sftp.FileStat); ok {
			owner = strconv.FormatUint(uint64(stat.UID), 10)
			group = strconv.FormatUint(uint64(stat.GID), 10)
			uids[owner] = true
			gids[group] = true
		}
		out = append(out, FileEntry{
			Name:      entry.Name(),
			Path:      full,
			IsDir:     entry.IsDir(),
			Size:      entry.Size(),
			ModTime:   entry.ModTime().UTC().Format(time.RFC3339),
			Mode:      entry.Mode().String(),
			ModeOctal: fmt.Sprintf("%04o", entry.Mode().Perm()),
			Owner:     owner,
			Group:     group,
		})
	}

	if len(uids) > 0 || len(gids) > 0 {
		owners, groups := s.resolveOwners(ctx, serverID, uids, gids)
		for i := range out {
			if name := owners[out[i].Owner]; name != "" {
				out[i].Owner = name
			}
			if name := groups[out[i].Group]; name != "" {
				out[i].Group = name
			}
		}
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].IsDir != out[j].IsDir {
			return out[i].IsDir
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

func (s *Service) resolveOwners(ctx context.Context, serverID string, uids, gids map[string]bool) (map[string]string, map[string]string) {
	out, _, err := s.run(ctx, serverID, `getent passwd 2>/dev/null; echo __DAYSTACK_GROUPS__; getent group 2>/dev/null`)
	if err != nil {
		return nil, nil
	}
	owners := map[string]string{}
	groups := map[string]string{}
	section := "users"
	for _, line := range strings.Split(out, "\n") {
		if line == "__DAYSTACK_GROUPS__" {
			section = "groups"
			continue
		}
		fields := strings.Split(line, ":")
		if len(fields) < 4 {
			continue
		}
		switch section {
		case "users":
			if uids[fields[2]] {
				owners[fields[2]] = fields[0]
			}
		case "groups":
			if gids[fields[2]] {
				groups[fields[2]] = fields[0]
			}
		}
	}
	return owners, groups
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

func (s *Service) CreateFolder(ctx context.Context, serverID, dir, name string) (string, error) {
	name, err := validateFileName(name)
	if err != nil {
		return "", err
	}
	sc, cleanup, err := s.sftpClient(ctx, serverID)
	if err != nil {
		return "", err
	}
	defer cleanup()
	home, _ := sc.Getwd()
	target := path.Join(remotePath(dir, home), name)
	if err := sc.Mkdir(target); err != nil {
		return "", fmt.Errorf("create folder %s: %w", target, err)
	}
	return target, nil
}

func (s *Service) CreateFile(ctx context.Context, serverID, dir, name string) (string, error) {
	name, err := validateFileName(name)
	if err != nil {
		return "", err
	}
	sc, cleanup, err := s.sftpClient(ctx, serverID)
	if err != nil {
		return "", err
	}
	defer cleanup()
	home, _ := sc.Getwd()
	target := path.Join(remotePath(dir, home), name)
	f, err := sc.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
	if err != nil {
		return "", fmt.Errorf("create file %s: %w", target, err)
	}
	_ = f.Close()
	return target, nil
}

func (s *Service) RenameFile(ctx context.Context, serverID, oldPath, newPath string) error {
	sc, cleanup, err := s.sftpClient(ctx, serverID)
	if err != nil {
		return err
	}
	defer cleanup()
	home, _ := sc.Getwd()
	from := remotePath(oldPath, home)
	to := remotePath(newPath, home)
	if _, err := sc.Stat(to); err == nil {
		return errors.New("target already exists")
	}
	if err := sc.Rename(from, to); err != nil {
		return fmt.Errorf("rename %s: %w", from, err)
	}
	return nil
}

func (s *Service) DeleteFile(ctx context.Context, serverID, targetPath string) error {
	sc, cleanup, err := s.sftpClient(ctx, serverID)
	if err != nil {
		return err
	}
	defer cleanup()
	home, _ := sc.Getwd()
	target := remotePath(targetPath, home)
	info, err := sc.Stat(target)
	if err != nil {
		return fmt.Errorf("stat %s: %w", target, err)
	}
	if info.IsDir() {
		if err := sc.RemoveDirectory(target); err != nil {
			return fmt.Errorf("remove folder %s (folder must be empty): %w", target, err)
		}
		return nil
	}
	if err := sc.Remove(target); err != nil {
		return fmt.Errorf("remove %s: %w", target, err)
	}
	return nil
}

func (s *Service) ChmodFile(ctx context.Context, serverID, targetPath, mode string) error {
	parsed, err := parseMode(mode)
	if err != nil {
		return err
	}
	sc, cleanup, err := s.sftpClient(ctx, serverID)
	if err != nil {
		return err
	}
	defer cleanup()
	home, _ := sc.Getwd()
	target := remotePath(targetPath, home)
	if err := sc.Chmod(target, parsed); err != nil {
		return fmt.Errorf("chmod %s: %w", target, err)
	}
	return nil
}

func (s *Service) CopyFile(ctx context.Context, serverID, source, destDir string) (string, error) {
	return s.transferFile(ctx, serverID, source, destDir, false)
}

func (s *Service) MoveFile(ctx context.Context, serverID, source, destDir string) (string, error) {
	return s.transferFile(ctx, serverID, source, destDir, true)
}

func (s *Service) transferFile(ctx context.Context, serverID, source, destDir string, move bool) (string, error) {
	sc, cleanup, err := s.sftpClient(ctx, serverID)
	if err != nil {
		return "", err
	}
	home, _ := sc.Getwd()
	cleanup()

	src := remotePath(source, home)
	dst := path.Join(remotePath(destDir, home), path.Base(src))
	if src == dst {
		return "", errors.New("source and destination are the same")
	}
	src = path.Clean(src)
	dst = path.Clean(dst)
	if src == dst {
		return "", errors.New("source and destination are the same")
	}
	out, code, err := s.run(ctx, serverID, transferScript(src, dst, move))
	if err != nil {
		return "", err
	}
	if code != 0 {
		return "", errors.New(outputTail(out))
	}
	return dst, nil
}

func transferScript(src, dst string, move bool) string {
	command := "cp -a --"
	if move {
		command = "mv --"
	}
	return fmt.Sprintf(
		"if [ -e %s ]; then echo 'A file or folder with that name already exists.' >&2; exit 1; fi\n%s %s %s\necho %s",
		quote(dst), command, quote(src), quote(dst), quote(dst),
	)
}

func (s *Service) UploadFolder(ctx context.Context, serverID, dir, localDir string) (string, error) {
	info, err := os.Stat(localDir)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", errors.New("choose a folder to upload")
	}
	sc, cleanup, err := s.sftpClient(ctx, serverID)
	if err != nil {
		return "", err
	}
	defer cleanup()

	home, _ := sc.Getwd()
	base := filepath.Base(localDir)
	if base == "" || base == "." || base == string(filepath.Separator) {
		return "", errors.New("choose a folder to upload")
	}
	target := path.Join(remotePath(dir, home), base)
	if _, err := sc.Stat(target); err == nil {
		return "", errors.New("a folder with that name already exists")
	}
	if err := sc.MkdirAll(target); err != nil {
		return "", fmt.Errorf("create folder %s: %w", target, err)
	}

	var total int64
	err = filepath.WalkDir(localDir, func(localPath string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if localPath == localDir {
			return nil
		}
		relative, err := filepath.Rel(localDir, localPath)
		if err != nil {
			return err
		}
		remoteTarget := path.Join(target, filepath.ToSlash(relative))
		if entry.IsDir() {
			return sc.MkdirAll(remoteTarget)
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return nil
		}
		fileInfo, err := entry.Info()
		if err != nil {
			return err
		}
		if fileInfo.Size() > maxFileTransfer {
			return fmt.Errorf("%s is larger than %d MB", entry.Name(), maxFileTransfer/(1024*1024))
		}
		total += fileInfo.Size()
		if total > maxFileTransfer {
			return fmt.Errorf("folder is larger than %d MB", maxFileTransfer/(1024*1024))
		}
		return copyLocalToRemote(sc, localPath, remoteTarget)
	})
	if err != nil {
		_ = sc.RemoveAll(target)
		return "", err
	}
	return target, nil
}

func copyLocalToRemote(sc *sftp.Client, localPath, remotePath string) error {
	in, err := os.Open(localPath)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := sc.OpenFile(remotePath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
	if err != nil {
		return fmt.Errorf("open %s: %w", remotePath, err)
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

func (s *Service) UploadFile(ctx context.Context, serverID, dir, name string, data []byte) (string, error) {
	name, err := validateFileName(name)
	if err != nil {
		return "", err
	}
	if len(data) > maxFileTransfer {
		return "", fmt.Errorf("file is larger than %d MB", maxFileTransfer/(1024*1024))
	}
	sc, cleanup, err := s.sftpClient(ctx, serverID)
	if err != nil {
		return "", err
	}
	defer cleanup()
	home, _ := sc.Getwd()
	target := path.Join(remotePath(dir, home), name)
	if _, err := sc.Stat(target); err == nil {
		return "", errors.New("a file with that name already exists")
	}
	f, err := sc.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
	if err != nil {
		return "", fmt.Errorf("open %s: %w", target, err)
	}
	defer f.Close()
	if _, err := f.Write(data); err != nil {
		return "", err
	}
	return target, nil
}

func (s *Service) DownloadFile(ctx context.Context, serverID, file string) ([]byte, error) {
	sc, cleanup, err := s.sftpClient(ctx, serverID)
	if err != nil {
		return nil, err
	}
	defer cleanup()
	home, _ := sc.Getwd()
	target := remotePath(file, home)
	info, err := sc.Stat(target)
	if err != nil {
		return nil, fmt.Errorf("stat %s: %w", target, err)
	}
	if info.IsDir() {
		return nil, errors.New("path is a directory")
	}
	if info.Size() > maxFileTransfer {
		return nil, fmt.Errorf("file is larger than %d MB", maxFileTransfer/(1024*1024))
	}
	f, err := sc.Open(target)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxFileTransfer+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxFileTransfer {
		return nil, fmt.Errorf("file is larger than %d MB", maxFileTransfer/(1024*1024))
	}
	return raw, nil
}

func validateFileName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) {
		return "", errors.New("file name must not be empty or contain slashes")
	}
	return name, nil
}

func parseMode(mode string) (os.FileMode, error) {
	mode = strings.TrimSpace(mode)
	if strings.HasPrefix(mode, "0") && len(mode) == 4 {
		mode = mode[1:]
	}
	if len(mode) < 3 || len(mode) > 4 {
		return 0, errors.New("permissions must be 3 or 4 octal digits, for example 0644")
	}
	for _, r := range mode {
		if r < '0' || r > '7' {
			return 0, errors.New("permissions must be 3 or 4 octal digits, for example 0644")
		}
	}
	value, err := strconv.ParseUint(mode, 8, 32)
	if err != nil {
		return 0, errors.New("permissions must be 3 or 4 octal digits, for example 0644")
	}
	return os.FileMode(value), nil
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
