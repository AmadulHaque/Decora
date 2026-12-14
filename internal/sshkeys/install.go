package sshkeys

import (
	"context"
)

// Remote is the subset of the SSH service the keys manager needs. It is an
// interface so key management stays testable without a live server.
type Remote interface {
	InstallAuthorizedKey(ctx context.Context, serverID, remoteUser, publicKey string) error
	RemoveAuthorizedKey(ctx context.Context, serverID, remoteUser, publicKey string) error
	TestKeyAuth(ctx context.Context, serverID, remoteUser string, privateKey []byte, passphrase string) error
}

// Target is one server/user pair for an install.
type Target struct {
	ServerID   string `json:"serverId"`
	RemoteUser string `json:"remoteUser"`
}

// InstallResult reports one server's outcome. Bulk installs report one of
// these per target so a single failure never hides the others.
type InstallResult struct {
	ServerID   string `json:"serverId"`
	ServerName string `json:"serverName,omitempty"`
	RemoteUser string `json:"remoteUser"`
	Installed  bool   `json:"installed"`
	Removed    bool   `json:"removed"`
	Verified   bool   `json:"verified"`
	Error      string `json:"error,omitempty"`
}

func (s *Service) SetRemote(r Remote) {
	s.remote = r
}

// Install appends the key to the target's authorized_keys, verifies a fresh
// login with the key when a private part exists, and records the install.
func (s *Service) Install(ctx context.Context, keyID, serverID, remoteUser string) (InstallResult, error) {
	key, err := s.Get(ctx, keyID)
	if err != nil {
		return InstallResult{ServerID: serverID, RemoteUser: remoteUser}, err
	}
	res := InstallResult{
		ServerID:   serverID,
		ServerName: s.serverName(ctx, serverID),
		RemoteUser: remoteUser,
	}
	if s.remote == nil {
		res.Error = "the SSH connection service is not available"
		return res, nil
	}
	if err := s.remote.InstallAuthorizedKey(ctx, serverID, remoteUser, key.PublicKey); err != nil {
		res.Error = err.Error()
		return res, nil
	}
	res.Installed = true

	if key.HasPrivate {
		privateKey, passphrase, err := s.PrivateKey(ctx, keyID)
		switch {
		case err != nil:
			res.Error = "installed, but could not verify the login: " + err.Error()
		default:
			if err := s.remote.TestKeyAuth(ctx, serverID, remoteUser, privateKey, passphrase); err != nil {
				res.Error = "installed, but key login failed: " + err.Error()
			} else {
				res.Verified = true
			}
		}
	}

	if err := s.recordInstall(ctx, key, serverID, remoteUser, res.Verified); err != nil {
		if res.Error == "" {
			res.Error = "installed, but the install record could not be saved: " + err.Error()
		}
	}
	if res.Verified {
		_ = s.MarkUsed(ctx, keyID)
	}
	return res, nil
}

// Remove takes the exact key line out of authorized_keys and drops the record.
func (s *Service) Remove(ctx context.Context, keyID, serverID, remoteUser string) (InstallResult, error) {
	key, err := s.Get(ctx, keyID)
	if err != nil {
		return InstallResult{ServerID: serverID, RemoteUser: remoteUser}, err
	}
	res := InstallResult{
		ServerID:   serverID,
		ServerName: s.serverName(ctx, serverID),
		RemoteUser: remoteUser,
	}
	if s.remote == nil {
		res.Error = "the SSH connection service is not available"
		return res, nil
	}
	if err := s.remote.RemoveAuthorizedKey(ctx, serverID, remoteUser, key.PublicKey); err != nil {
		res.Error = err.Error()
		return res, nil
	}
	res.Removed = true
	if err := s.dropInstall(ctx, keyID, serverID, remoteUser); err != nil && res.Error == "" {
		res.Error = "removed from authorized_keys, but the install record could not be cleared: " + err.Error()
	}
	return res, nil
}

func (s *Service) serverName(ctx context.Context, serverID string) string {
	var name string
	if err := s.db.QueryRowContext(ctx, `SELECT name FROM servers WHERE id = ?`, serverID).Scan(&name); err != nil {
		return ""
	}
	return name
}
