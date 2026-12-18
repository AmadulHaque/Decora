package backups

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

func localSHA256(file string) (string, error) {
	f, err := os.Open(file)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func remoteSHA256(ctx context.Context, transport Transport, serverID, remotePath string) (string, error) {
	script := "if command -v sha256sum >/dev/null 2>&1; then sha256sum -- " + shellQuote(remotePath) +
		"; elif command -v shasum >/dev/null 2>&1; then shasum -a 256 -- " + shellQuote(remotePath) +
		"; else echo 'no checksum tool found' >&2; exit 127; fi"
	out, code, err := transport.RunBackupCommand(ctx, serverID, script)
	if err != nil {
		return "", err
	}
	if code != 0 {
		return "", fmt.Errorf("checksum command exited with %d: %s", code, strings.TrimSpace(out))
	}
	return parseSHA256(out)
}

func parseSHA256(output string) (string, error) {
	fields := strings.Fields(strings.TrimSpace(output))
	if len(fields) == 0 {
		return "", errors.New("checksum output was empty")
	}
	value := strings.ToLower(fields[0])
	if len(value) != 64 {
		return "", fmt.Errorf("checksum output was not SHA-256: %q", value)
	}
	if _, err := hex.DecodeString(value); err != nil {
		return "", fmt.Errorf("checksum output was not SHA-256: %q", value)
	}
	return value, nil
}

func localFileTestOpen(job Job, file string) ([]string, string, error) {
	if job.Type == TypeFiles {
		return localArchiveOpen(file, job.Compression)
	}
	engine := ""
	if job.DatabaseRef != nil {
		engine = job.DatabaseRef.Engine
	}
	f, err := os.Open(file)
	if err != nil {
		return nil, "", err
	}
	defer f.Close()
	switch engine {
	case "postgresql":
		head := make([]byte, 5)
		if _, err := io.ReadFull(f, head); err != nil {
			return nil, "", fmt.Errorf("could not read the dump header: %w", err)
		}
		if string(head) != "PGDMP" {
			return nil, "", errors.New("the file is not a PostgreSQL custom dump (PGDMP header missing)")
		}
		return nil, "PostgreSQL custom dump header", nil
	case "mysql":
		head := make([]byte, 4096)
		n, _ := f.Read(head)
		lower := strings.ToLower(string(head[:n]))
		if !strings.Contains(lower, "mysql dump") && !strings.Contains(lower, "mariadb dump") {
			return nil, "", errors.New("the file is not a MySQL dump")
		}
		return nil, "MySQL dump header", nil
	case "mongodb":
		head := make([]byte, 2)
		if _, err := io.ReadFull(f, head); err != nil {
			return nil, "", fmt.Errorf("could not read the archive header: %w", err)
		}
		if head[0] != 0x1f || head[1] != 0x8b {
			return nil, "", errors.New("the file is not a gzip MongoDB archive")
		}
		return nil, "MongoDB archive header", nil
	case "redis":
		head := make([]byte, 5)
		if _, err := io.ReadFull(f, head); err != nil {
			return nil, "", fmt.Errorf("could not read the RDB header: %w", err)
		}
		if string(head) != "REDIS" {
			return nil, "", errors.New("the file is not a Redis RDB snapshot")
		}
		return nil, "Redis RDB header", nil
	default:
		return nil, "", fmt.Errorf("unsupported database engine %q", engine)
	}
}

func localArchiveOpen(file string, compressed bool) ([]string, string, error) {
	raw, err := os.Open(file)
	if err != nil {
		return nil, "", err
	}
	defer raw.Close()
	var reader io.Reader = raw
	if compressed {
		gz, err := gzip.NewReader(raw)
		if err != nil {
			return nil, "", fmt.Errorf("the archive could not be opened: %w", err)
		}
		defer gz.Close()
		reader = gz
	}
	tr := tar.NewReader(reader)
	entries := []string{}
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, "", fmt.Errorf("the archive could not be opened: %w", err)
		}
		if hdr.Name != "." && hdr.Name != "./" {
			entries = append(entries, hdr.Name)
		}
	}
	message := fmt.Sprintf("%d entr%s", len(entries), plural(len(entries), "y", "ies"))
	return entries, message, nil
}

func plural(n int, singular, pluralForm string) string {
	if n == 1 {
		return singular
	}
	return pluralForm
}

func remoteFileTestOpen(ctx context.Context, transport Transport, job Job, remotePath string) ([]string, string, error) {
	if job.Type == TypeFiles {
		flag := "-tzf"
		if !job.Compression {
			flag = "-tf"
		}
		script := "set -euo pipefail\nif ! command -v tar >/dev/null 2>&1; then echo 'tar is not installed' >&2; exit 127; fi\ntar " +
			flag + " " + shellQuote(remotePath)
		out, code, err := transport.RunBackupCommand(ctx, job.ServerID, script)
		if err != nil {
			return nil, "", err
		}
		if code != 0 {
			return nil, "", fmt.Errorf("archive test failed (exit %d): %s", code, strings.TrimSpace(out))
		}
		entries := []string{}
		for _, line := range strings.Split(strings.TrimRight(out, "\r\n"), "\n") {
			line = strings.TrimSpace(line)
			if line != "" && line != "." && line != "./" {
				entries = append(entries, line)
			}
		}
		return entries, fmt.Sprintf("%d entries", len(entries)), nil
	}
	engine := ""
	if job.DatabaseRef != nil {
		engine = job.DatabaseRef.Engine
	}
	var script, message string
	switch engine {
	case "postgresql":
		script = "head -c 5 -- " + shellQuote(remotePath)
		message = "PostgreSQL custom dump header"
	case "mysql":
		script = "head -c 4096 -- " + shellQuote(remotePath)
		message = "MySQL dump header"
	case "redis":
		script = "head -c 5 -- " + shellQuote(remotePath)
		message = "Redis RDB header"
	case "mongodb":
		script = "gzip -t -- " + shellQuote(remotePath)
		message = "MongoDB archive header"
	default:
		return nil, "", fmt.Errorf("unsupported database engine %q", engine)
	}
	out, code, err := transport.RunBackupCommand(ctx, job.ServerID, script)
	if err != nil {
		return nil, "", err
	}
	if code != 0 {
		return nil, "", fmt.Errorf("file header test failed (exit %d): %s", code, strings.TrimSpace(out))
	}
	switch engine {
	case "postgresql":
		if strings.TrimSpace(out) != "PGDMP" {
			return nil, "", errors.New("the file is not a PostgreSQL custom dump (PGDMP header missing)")
		}
	case "mysql":
		lower := strings.ToLower(out)
		if !strings.Contains(lower, "mysql dump") && !strings.Contains(lower, "mariadb dump") {
			return nil, "", errors.New("the file is not a MySQL dump")
		}
	case "redis":
		if strings.TrimSpace(out) != "REDIS" {
			return nil, "", errors.New("the file is not a Redis RDB snapshot")
		}
	}
	return nil, message, nil
}

func (s *Service) openRunForTest(ctx context.Context, job Job, run Run) ([]string, string, error) {
	if run.LocalPath != "" {
		if _, err := os.Stat(run.LocalPath); err == nil {
			return localFileTestOpen(job, run.LocalPath)
		}
	}
	if run.RemotePath != "" && s.transport != nil {
		return remoteFileTestOpen(ctx, s.transport, job, run.RemotePath)
	}
	if run.DestinationDetail != "" {
		file, err := os.CreateTemp("", "decora-backup-test-*")
		if err != nil {
			return nil, "", err
		}
		path := file.Name()
		_ = file.Close()
		defer func() { _ = os.Remove(path) }()
		if _, err := s.downloadRunCloudToFile(ctx, run, path); err != nil {
			return nil, "", err
		}
		return localFileTestOpen(job, path)
	}
	return nil, "", errors.New("no backup file was found on this computer or the server")
}

// TestBackupRun performs the optional "test open": list archive contents or
// check the dump header without restoring anything.
func (s *Service) TestBackupRun(ctx context.Context, runID string) (ArchiveTestResult, error) {
	run, err := s.GetRun(ctx, runID)
	if err != nil {
		return ArchiveTestResult{}, err
	}
	if run.JobID == "" {
		return ArchiveTestResult{Ok: false, Message: "Safety backups do not have a job source to test."}, nil
	}
	job, err := s.GetJob(ctx, run.JobID)
	if err != nil {
		return ArchiveTestResult{Ok: false, Message: "The source job was deleted."}, nil
	}
	entries, msg, openErr := s.openRunForTest(ctx, job, run)
	if openErr != nil {
		return ArchiveTestResult{Ok: false, Message: openErr.Error(), Entries: entries}, nil
	}
	return ArchiveTestResult{Ok: true, Message: msg, Entries: entries}, nil
}
