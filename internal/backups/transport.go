package backups

import (
	"context"
	"os"
)

type Transport interface {
	RunBackupCommand(ctx context.Context, serverID, script string) (string, int, error)
	DownloadBackupFile(ctx context.Context, serverID, remotePath, localPath string, progress func(done, total int64)) error
	UploadBackupFile(ctx context.Context, serverID, localPath, remotePath string, mode os.FileMode, progress func(done, total int64)) error
	WriteBackupFile(ctx context.Context, serverID, remotePath string, data []byte, mode os.FileMode) error
	StatBackupFile(ctx context.Context, serverID, remotePath string) (int64, error)
	RemoveBackupFile(ctx context.Context, serverID, remotePath string) error
}

type Notifier interface {
	Notify(title, body string) error
}

type Progress struct {
	RunID      string `json:"runId,omitempty"`
	RestoreID  string `json:"restoreId,omitempty"`
	JobID      string `json:"jobId,omitempty"`
	ServerID   string `json:"serverId,omitempty"`
	Phase      string `json:"phase"`
	Status     string `json:"status,omitempty"`
	BytesDone  int64  `json:"bytesDone,omitempty"`
	BytesTotal int64  `json:"bytesTotal,omitempty"`
	Done       int    `json:"done,omitempty"`
	Total      int    `json:"total,omitempty"`
	Message    string `json:"message,omitempty"`
}

type SourceCheck struct {
	Ok      bool   `json:"ok"`
	Message string `json:"message"`
	Detail  string `json:"detail,omitempty"`
}

type ArchiveTestResult struct {
	Ok      bool     `json:"ok"`
	Message string   `json:"message"`
	Entries []string `json:"entries,omitempty"`
}
