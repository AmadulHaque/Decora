package sshkeys

import (
	"context"
	"regexp"
	"strings"
	"time"

	"daystack/internal/apperr"
)

// KeySource is a remote SSH folder configured for one server user.
type KeySource struct {
	ServerID  string `json:"serverId"`
	Username  string `json:"username"`
	Folder    string `json:"folder"`
	UpdatedAt string `json:"updatedAt"`
}

var (
	safeSourceUser   = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,32}$`)
	safeSourceFolder = regexp.MustCompile(`^/[A-Za-z0-9._/-]*$`)
)

func validateKeySource(username, folder string) (string, string, error) {
	username = strings.TrimSpace(username)
	folder = strings.TrimSpace(folder)
	if !safeSourceUser.MatchString(username) {
		return "", "", apperr.New("ssh_key_source_invalid", "enter a valid server username")
	}
	if !safeSourceFolder.MatchString(folder) || strings.Contains(folder, "..") || len(folder) > 512 {
		return "", "", apperr.New("ssh_key_source_invalid", "enter an absolute SSH folder without ..")
	}
	return username, folder, nil
}

func (s *Service) ListSources(ctx context.Context, serverID string) ([]KeySource, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT server_id, username, folder, updated_at FROM ssh_key_sources
		 WHERE server_id = ? ORDER BY username COLLATE NOCASE`, serverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []KeySource{}
	for rows.Next() {
		var source KeySource
		if err := rows.Scan(&source.ServerID, &source.Username, &source.Folder, &source.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, source)
	}
	return out, rows.Err()
}

func (s *Service) SaveSource(ctx context.Context, serverID, username, folder string) (KeySource, error) {
	serverID = strings.TrimSpace(serverID)
	if serverID == "" {
		return KeySource{}, apperr.New("ssh_key_source_invalid", "choose a server first")
	}
	username, folder, err := validateKeySource(username, folder)
	if err != nil {
		return KeySource{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := s.db.ExecContext(ctx, `INSERT INTO ssh_key_sources
		(server_id, username, folder, updated_at) VALUES (?, ?, ?, ?)
		ON CONFLICT(server_id, username) DO UPDATE SET
			folder = excluded.folder, updated_at = excluded.updated_at`,
		serverID, username, folder, now); err != nil {
		return KeySource{}, err
	}
	return KeySource{ServerID: serverID, Username: username, Folder: folder, UpdatedAt: now}, nil
}
