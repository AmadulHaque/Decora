package backups_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"decora/internal/backups"
	"decora/internal/store"
)

type fakeFailure struct {
	match  string
	output string
	code   int
}

type fakeTransport struct {
	mu           sync.Mutex
	files        map[string]map[string][]byte
	dirs         map[string]map[string]bool
	scripts      []string
	secretFiles  []string
	failures     []fakeFailure
	hugeStat     bool
	removeErr    error
	downloadHook func(ctx context.Context, serverID, remotePath, localPath string, progress func(done, total int64)) error
	downloads    int
}

func newFakeTransport() *fakeTransport {
	return &fakeTransport{
		files: map[string]map[string][]byte{},
		dirs:  map[string]map[string]bool{},
	}
}

func (f *fakeTransport) addDir(serverID, dir string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.dirs[serverID] == nil {
		f.dirs[serverID] = map[string]bool{}
	}
	for cur := dir; cur != "/" && cur != "." && cur != ""; cur = path.Dir(cur) {
		f.dirs[serverID][cur] = true
	}
}

func (f *fakeTransport) addFile(serverID, fullPath string, data []byte) {
	f.addDir(serverID, path.Dir(fullPath))
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.files[serverID] == nil {
		f.files[serverID] = map[string][]byte{}
	}
	f.files[serverID][fullPath] = append([]byte{}, data...)
}

func (f *fakeTransport) file(serverID, p string) ([]byte, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	data, ok := f.files[serverID][p]
	if !ok {
		return nil, false
	}
	return append([]byte{}, data...), true
}

func (f *fakeTransport) hasPrefix(serverID, prefix string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for key := range f.files[serverID] {
		if strings.HasPrefix(key, prefix) {
			return true
		}
	}
	return false
}

func (f *fakeTransport) scriptList() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string{}, f.scripts...)
}

func quotedAfter(script, marker string) string {
	idx := strings.Index(script, marker)
	if idx < 0 {
		return ""
	}
	rest := script[idx+len(marker):]
	start := strings.Index(rest, "'")
	if start < 0 {
		return ""
	}
	rest = rest[start+1:]
	end := strings.Index(rest, "'")
	if end < 0 {
		return ""
	}
	return rest[:end]
}

func allQuotedAfter(script, marker string) []string {
	idx := strings.Index(script, marker)
	if idx < 0 {
		return nil
	}
	rest := script[idx+len(marker):]
	out := []string{}
	for {
		start := strings.Index(rest, "'")
		if start < 0 {
			break
		}
		rest = rest[start+1:]
		end := strings.Index(rest, "'")
		if end < 0 {
			break
		}
		out = append(out, rest[:end])
		rest = rest[end+1:]
	}
	return out
}

func (f *fakeTransport) writeRemote(serverID, targetPath string, data []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.files[serverID] == nil {
		f.files[serverID] = map[string][]byte{}
	}
	if f.dirs[serverID] == nil {
		f.dirs[serverID] = map[string]bool{}
	}
	for cur := path.Dir(targetPath); cur != "/" && cur != "." && cur != ""; cur = path.Dir(cur) {
		f.dirs[serverID][cur] = true
	}
	f.files[serverID][targetPath] = append([]byte{}, data...)
}

func (f *fakeTransport) RunBackupCommand(ctx context.Context, serverID, script string) (string, int, error) {
	if err := ctx.Err(); err != nil {
		return "", -1, err
	}
	f.mu.Lock()
	f.scripts = append(f.scripts, script)
	failures := append([]fakeFailure{}, f.failures...)
	f.mu.Unlock()
	for _, failure := range failures {
		if strings.Contains(script, failure.match) {
			return failure.output, failure.code, nil
		}
	}
	trimmed := strings.TrimSpace(script)
	switch {
	case strings.Contains(script, "command -v ") && strings.Contains(script, "echo READY"):
		if strings.Contains(script, "command -v tar") {
			src := quotedAfter(script, "! -d ")
			f.mu.Lock()
			exists := f.dirs[serverID][src]
			f.mu.Unlock()
			if !exists {
				return "source folder was not found", 12, nil
			}
		}
		return "READY\n", 0, nil

	case strings.Contains(script, "pg_restore"):
		return "", 0, nil

	case strings.Contains(script, "psql "):
		return "3\n", 0, nil

	case strings.Contains(script, "mysql -h") && strings.Contains(script, "COUNT(*)"):
		return "3\n", 0, nil

	case strings.Contains(script, "mysql -h") && strings.Contains(script, " < "):
		return "", 0, nil

	case strings.Contains(script, "mongorestore"):
		return "", 0, nil

	case strings.Contains(script, "mongosh"):
		return "3\n", 0, nil

	case strings.Contains(script, "redis-cli") && strings.Contains(script, "PING"):
		return "PONG\n", 0, nil

	case strings.Contains(script, "rm -rf --"):
		target := quotedAfter(script, "rm -rf -- ")
		f.mu.Lock()
		if f.files[serverID] != nil {
			for key := range f.files[serverID] {
				if strings.HasPrefix(key, target) {
					delete(f.files[serverID], key)
				}
			}
		}
		f.mu.Unlock()
		return "", 0, nil

	case strings.Contains(script, "mv -- "):
		tokens := allQuotedAfter(script, "mv -- ")
		if len(tokens) < 2 {
			return "could not parse mv", 2, nil
		}
		f.mu.Lock()
		data, ok := f.files[serverID][tokens[0]]
		if !ok {
			f.mu.Unlock()
			return "source file was not found", 1, nil
		}
		if _, exists := f.files[serverID][tokens[1]]; exists {
			f.mu.Unlock()
			return "target backup file already exists", 23, nil
		}
		f.files[serverID][tokens[1]] = data
		delete(f.files[serverID], tokens[0])
		f.mu.Unlock()
		return "", 0, nil

	case strings.Contains(script, "sha256sum -- ") || strings.Contains(script, "shasum -a 256 -- "):
		marker := "sha256sum -- "
		if !strings.Contains(script, marker) {
			marker = "shasum -a 256 -- "
		}
		target := quotedAfter(script, marker)
		data, ok := f.file(serverID, target)
		if !ok {
			return "file not found", 1, nil
		}
		sum := sha256.Sum256(data)
		return hex.EncodeToString(sum[:]) + "  " + target + "\n", 0, nil

	case strings.Contains(script, "head -c 5 -- "):
		target := quotedAfter(script, "head -c 5 -- ")
		data, ok := f.file(serverID, target)
		if !ok {
			return "file not found", 1, nil
		}
		if len(data) > 5 {
			data = data[:5]
		}
		return string(data), 0, nil

	case strings.Contains(script, "head -c 4096 -- "):
		target := quotedAfter(script, "head -c 4096 -- ")
		data, ok := f.file(serverID, target)
		if !ok {
			return "file not found", 1, nil
		}
		if len(data) > 4096 {
			data = data[:4096]
		}
		return string(data), 0, nil

	case strings.Contains(script, "gzip -t -- "):
		target := quotedAfter(script, "gzip -t -- ")
		data, ok := f.file(serverID, target)
		if !ok {
			return "file not found", 1, nil
		}
		if len(data) < 2 || data[0] != 0x1f || data[1] != 0x8b {
			return "not in gzip format", 1, nil
		}
		return "", 0, nil

	case strings.Contains(script, "tar -tzf "):
		target := quotedAfter(script, "tar -tzf ")
		return f.listTar(serverID, target, true)

	case strings.Contains(script, "tar -tf "):
		target := quotedAfter(script, "tar -tf ")
		return f.listTar(serverID, target, false)

	case strings.Contains(script, "pg_dump -Fc"):
		segment := script[strings.Index(script, "pg_dump -Fc"):]
		target := quotedAfter(segment, "-f ")
		data := append([]byte("PGDMP"), []byte{1, 14, 0, 0, 1}...)
		f.writeRemote(serverID, target, data)
		return "", 0, nil

	case strings.Contains(script, "mysqldump"):
		target := quotedAfter(script, "> ")
		data := []byte("-- MySQL dump 10.19  Distrib 8.0.36, for Linux (x86_64)\n-- Server version 8.0.36\nCREATE TABLE users (id INT);\n")
		f.writeRemote(serverID, target, data)
		return "", 0, nil

	case strings.Contains(script, "mongodump"):
		target := quotedAfter(script, "--archive=")
		var b bytes.Buffer
		gz := gzip.NewWriter(&b)
		_, _ = gz.Write([]byte("mongodb-archive"))
		_ = gz.Close()
		f.writeRemote(serverID, target, b.Bytes())
		return "", 0, nil

	case strings.Contains(script, "redis-cli") && strings.Contains(script, "--rdb "):
		target := quotedAfter(script, "--rdb ")
		f.writeRemote(serverID, target, []byte("REDIS0009\xfa\x00\x00\x00\x00\x00\x00\x00"))
		return "", 0, nil

	case strings.Contains(script, "tar ") && (strings.Contains(script, "-czf") || strings.Contains(script, "-cf")):
		return f.runTar(ctx, serverID, script)
	}
	return "", 1, fmt.Errorf("fake transport does not understand command: %s", trimmed)
}

func (f *fakeTransport) runTar(ctx context.Context, serverID, script string) (string, int, error) {
	flag := "-czf"
	if !strings.Contains(script, "-czf") && strings.Contains(script, "-cf") {
		flag = "-cf"
	}
	target := quotedAfter(script, flag)
	src := quotedAfter(script, "-C ")
	// allQuotedAfter "-C " returns source, then "."; our quotedAfter stops at first quote.
	excludes := []string{}
	rest := script
	for {
		idx := strings.Index(rest, "--exclude='")
		if idx < 0 {
			break
		}
		rest = rest[idx+len("--exclude='"):]
		end := strings.Index(rest, "'")
		if end < 0 {
			break
		}
		excludes = append(excludes, rest[:end])
		rest = rest[end+1:]
	}
	f.mu.Lock()
	exists := f.dirs[serverID][src]
	var rels []string
	if f.files[serverID] != nil {
		for full := range f.files[serverID] {
			prefix := src + "/"
			if strings.HasPrefix(full, prefix) {
				rel := strings.TrimPrefix(full, prefix)
				if !excludedFromTar(rel, excludes) {
					rels = append(rels, rel)
				}
			}
		}
	}
	files := map[string][]byte{}
	for _, rel := range rels {
		files[rel] = append([]byte{}, f.files[serverID][path.Join(src, rel)]...)
	}
	f.mu.Unlock()
	if !exists {
		return "source folder was not found", 12, nil
	}
	sort.Strings(rels)
	var buf bytes.Buffer
	var tw *tar.Writer
	var gz *gzip.Writer
	if flag == "-czf" {
		gz = gzip.NewWriter(&buf)
		tw = tar.NewWriter(gz)
	} else {
		tw = tar.NewWriter(&buf)
	}
	for _, rel := range rels {
		_ = ctx.Err()
		data := files[rel]
		hdr := &tar.Header{Name: "./" + rel, Mode: 0o644, Size: int64(len(data)), ModTime: time.Now()}
		if err := tw.WriteHeader(hdr); err != nil {
			return err.Error(), 1, nil
		}
		if _, err := tw.Write(data); err != nil {
			return err.Error(), 1, nil
		}
	}
	_ = tw.Close()
	if gz != nil {
		_ = gz.Close()
	}
	f.writeRemote(serverID, target, buf.Bytes())
	return "", 0, nil
}

func excludedFromTar(rel string, patterns []string) bool {
	for _, pattern := range patterns {
		pat := strings.TrimSpace(pattern)
		if pat == "" {
			continue
		}
		if strings.HasPrefix(pat, "/") {
			pat = strings.TrimPrefix(pat, "/")
		}
		if strings.HasPrefix(rel, pat+"/") || rel == pat {
			return true
		}
		if matched, _ := path.Match(pat, rel); matched {
			return true
		}
		if matched, _ := path.Match(pat, path.Base(rel)); matched {
			return true
		}
		for _, segment := range strings.Split(rel, "/") {
			if matched, _ := path.Match(pat, segment); matched {
				return true
			}
		}
	}
	return false
}

func (f *fakeTransport) listTar(serverID, target string, compressed bool) (string, int, error) {
	data, ok := f.file(serverID, target)
	if !ok {
		return "file not found", 1, nil
	}
	var reader io.Reader = bytes.NewReader(data)
	if compressed {
		gz, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			return "not in gzip format", 1, nil
		}
		defer gz.Close()
		reader = gz
	}
	tr := tar.NewReader(reader)
	var names []string
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err.Error(), 1, nil
		}
		if hdr.Name != "." && hdr.Name != "./" {
			names = append(names, hdr.Name)
		}
	}
	return strings.Join(names, "\n") + "\n", 0, nil
}

func (f *fakeTransport) DownloadBackupFile(ctx context.Context, serverID, remotePath, localPath string, progress func(done, total int64)) error {
	f.mu.Lock()
	f.downloads++
	hook := f.downloadHook
	f.mu.Unlock()
	if hook != nil {
		return hook(ctx, serverID, remotePath, localPath, progress)
	}
	data, ok := f.file(serverID, remotePath)
	if !ok {
		return errors.New("remote file not found")
	}
	if err := os.MkdirAll(filepath.Dir(localPath), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(localPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer out.Close()
	total := int64(len(data))
	var done int64
	chunk := 7
	for done < total {
		select {
		case <-ctx.Done():
			_ = os.Remove(localPath)
			return ctx.Err()
		default:
		}
		end := done + int64(chunk)
		if end > total {
			end = total
		}
		if _, err := out.Write(data[done:end]); err != nil {
			_ = os.Remove(localPath)
			return err
		}
		done = end
		if progress != nil {
			progress(done, total)
		}
	}
	return nil
}

func (f *fakeTransport) UploadBackupFile(ctx context.Context, serverID, localPath, remotePath string, mode os.FileMode, progress func(done, total int64)) error {
	data, err := os.ReadFile(localPath)
	if err != nil {
		return err
	}
	f.writeRemote(serverID, remotePath, data)
	if progress != nil {
		progress(int64(len(data)), int64(len(data)))
	}
	return nil
}

func (f *fakeTransport) WriteBackupFile(ctx context.Context, serverID, remotePath string, data []byte, mode os.FileMode) error {
	if mode != 0o600 {
		return fmt.Errorf("secret file mode = %o, want 600", mode)
	}
	f.mu.Lock()
	f.secretFiles = append(f.secretFiles, remotePath)
	f.mu.Unlock()
	f.writeRemote(serverID, remotePath, data)
	return nil
}

func (f *fakeTransport) StatBackupFile(ctx context.Context, serverID, remotePath string) (int64, error) {
	f.mu.Lock()
	huge := f.hugeStat
	f.mu.Unlock()
	if huge {
		return 1 << 60, nil
	}
	data, ok := f.file(serverID, remotePath)
	if !ok {
		return 0, errors.New("remote file not found")
	}
	return int64(len(data)), nil
}

func (f *fakeTransport) RemoveBackupFile(ctx context.Context, serverID, remotePath string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.removeErr != nil {
		return f.removeErr
	}
	if _, ok := f.files[serverID][remotePath]; !ok {
		return errors.New("remote file not found")
	}
	delete(f.files[serverID], remotePath)
	return nil
}

type fakeNotifier struct {
	mu    sync.Mutex
	calls []string
}

func (n *fakeNotifier) Notify(title, body string) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.calls = append(n.calls, title+" | "+body)
	return nil
}

type runTestEnv struct {
	svc      *backups.Service
	st       *store.Store
	fake     *fakeTransport
	notifier *fakeNotifier
	mu       sync.Mutex
	events   []string
	progress []backups.Progress
	runs     []backups.Run
}

func newRunEnv(t *testing.T, now time.Time) (*runTestEnv, func()) {
	t.Helper()
	svc, st, closeStore := newService(t, now)
	fake := newFakeTransport()
	notifier := &fakeNotifier{}
	env := &runTestEnv{svc: svc, st: st, fake: fake, notifier: notifier}
	svc.SetTransport(fake)
	svc.SetNotifier(notifier)
	svc.SetEventSink(func(event string, payload any) {
		env.mu.Lock()
		defer env.mu.Unlock()
		env.events = append(env.events, event)
		switch event {
		case "backups:progress":
			if p, ok := payload.(backups.Progress); ok {
				env.progress = append(env.progress, p)
			}
		case "backups:run":
			if r, ok := payload.(backups.Run); ok {
				env.runs = append(env.runs, r)
			}
		}
	})
	return env, closeStore
}

func waitRunDone(t *testing.T, svc *backups.Service, runID string) backups.Run {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		r, err := svc.GetRun(context.Background(), runID)
		if err != nil {
			t.Fatal(err)
		}
		if r.Status != "running" {
			return r
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("run %s did not finish", runID)
	return backups.Run{}
}

func TestPostgresBackupRunNowDownloadsVerifiesAndStoresRemote(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	env, closeStore := newRunEnv(t, now)
	defer closeStore()
	seedServer(t, env.st, "srv-1", "Production VPS")
	localDir := filepath.Join(t.TempDir(), "local")

	job, err := env.svc.SaveJob(ctx, backups.JobInput{
		Name: "PostgreSQL nightly", Type: "database", ServerID: "srv-1",
		DatabaseRef:    &backups.DatabaseRef{DatabaseID: "db-pg"},
		TargetLocalDir: localDir, TargetRemoteDir: "/var/backups/decora",
		KeepLastN: 3,
	})
	if err != nil {
		t.Fatal(err)
	}
	run, err := env.svc.RunNow(ctx, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if run.Status != "running" {
		t.Errorf("initial run status = %q, want running", run.Status)
	}
	final := waitRunDone(t, env.svc, run.ID)
	if final.Status != "success" || !final.Verified {
		t.Fatalf("run = %+v", final)
	}
	if final.SizeBytes <= 0 || len(final.ChecksumSHA256) != 64 {
		t.Errorf("size/checksum = %d / %q", final.SizeBytes, final.ChecksumSHA256)
	}
	if final.LocalPath == "" || final.RemotePath == "" {
		t.Fatalf("paths missing: %+v", final)
	}
	if _, err := os.Stat(final.LocalPath); err != nil {
		t.Errorf("local file missing: %v", err)
	}
	localData, _ := os.ReadFile(final.LocalPath)
	if !bytes.HasPrefix(localData, []byte("PGDMP")) {
		t.Errorf("local dump header = %q", localData[:min(5, len(localData))])
	}
	if !strings.HasPrefix(final.RemotePath, "/var/backups/decora/") {
		t.Errorf("remote path = %q", final.RemotePath)
	}
	if data, ok := env.fake.file("srv-1", final.RemotePath); !ok || !bytes.HasPrefix(data, []byte("PGDMP")) {
		t.Errorf("remote final file missing or wrong: %v", ok)
	}
	if env.fake.hasPrefix("srv-1", "/tmp/decora-backup-"+run.ID) {
		t.Error("remote temp files were not cleaned")
	}
	scripts := strings.Join(env.fake.scriptList(), "\n---\n")
	if !strings.Contains(scripts, "pg_dump -Fc") || !strings.Contains(scripts, "-d 'appdb'") {
		t.Errorf("pg_dump flags missing: %s", scripts)
	}
	if strings.Contains(scripts, "pg-secret-123") {
		t.Error("database password appeared in a remote command line")
	}
	if len(env.fake.secretFiles) == 0 {
		t.Error("expected a 0600 env file for PGPASSWORD")
	}
	if env.fake.hasPrefix("srv-1", "/tmp/decora-backup-"+run.ID) {
		t.Error("secret env file was not cleaned")
	}

	// History row and TestBackupRun.
	hist, err := env.svc.History(ctx, backups.HistoryFilter{JobID: job.ID})
	if err != nil {
		t.Fatal(err)
	}
	if hist.Total != 1 || hist.Runs[0].ID != run.ID || hist.Runs[0].Verified != true {
		t.Errorf("history = %+v", hist)
	}
	open, err := env.svc.TestBackupRun(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !open.Ok || !strings.Contains(open.Message, "PostgreSQL custom dump header") {
		t.Errorf("test open = %+v", open)
	}
	// Progress phases emitted.
	phases := map[string]bool{}
	for _, p := range env.progress {
		phases[p.Phase] = true
		if p.Phase == "download" && p.BytesTotal == 0 {
			t.Errorf("download progress missing total: %+v", p)
		}
	}
	for _, want := range []string{"queued", "dump", "checksum", "download", "verify", "move", "done"} {
		if !phases[want] {
			t.Errorf("missing progress phase %q; got %v", want, phases)
		}
	}
}

func TestMySQLBackupLocalOnlyAndRestoreCommandPlan(t *testing.T) {
	ctx := context.Background()
	env, closeStore := newRunEnv(t, time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC))
	defer closeStore()
	seedServer(t, env.st, "srv-1", "Prod")
	localDir := filepath.Join(t.TempDir(), "local")
	job, err := env.svc.SaveJob(ctx, backups.JobInput{
		Name: "MySQL local", Type: "database", ServerID: "srv-1",
		DatabaseRef:    &backups.DatabaseRef{DatabaseID: "db-mysql"},
		TargetLocalDir: localDir,
	})
	if err != nil {
		t.Fatal(err)
	}
	run, err := env.svc.RunNow(ctx, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	final := waitRunDone(t, env.svc, run.ID)
	if final.Status != "success" || !final.Verified || final.RemotePath != "" {
		t.Fatalf("run = %+v", final)
	}
	data, err := os.ReadFile(final.LocalPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "MySQL dump") && !strings.Contains(string(data), "MariaDB dump") {
		t.Errorf("dump header = %q", string(data[:min(80, len(data))]))
	}
	scripts := strings.Join(env.fake.scriptList(), "\n---\n")
	for _, want := range []string{"mysqldump --single-transaction --routines --triggers", "-u 'root'", "'analytics'", "MYSQL_PWD"} {
		// MYSQL_PWD is only in the env file/source, not script; keep flag assertions here.
		if want == "MYSQL_PWD" {
			continue
		}
		if !strings.Contains(scripts, want) {
			t.Errorf("mysqldump script missing %q: %s", want, scripts)
		}
	}
	if strings.Contains(scripts, "my-secret-456") {
		t.Error("mysql password appeared in a command line")
	}
	open, err := env.svc.TestBackupRun(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !open.Ok || !strings.Contains(open.Message, "MySQL dump header") {
		t.Errorf("test open = %+v", open)
	}
}

func TestFileBackupTarGzHonoursExcludes(t *testing.T) {
	ctx := context.Background()
	env, closeStore := newRunEnv(t, time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC))
	defer closeStore()
	seedServer(t, env.st, "srv-1", "Prod")
	env.fake.addFile("srv-1", "/var/www/app/storage/data.txt", []byte("hello"))
	env.fake.addFile("srv-1", "/var/www/app/storage/cache/old.bin", []byte("cache"))
	env.fake.addFile("srv-1", "/var/www/app/storage/logs/debug.log", []byte("log"))
	localDir := filepath.Join(t.TempDir(), "local")
	job, err := env.svc.SaveJob(ctx, backups.JobInput{
		Name: "App files", Type: "files", ServerID: "srv-1",
		SourcePath: "/var/www/app/storage", ExcludePatterns: []string{"*.log", "cache"},
		TargetLocalDir: localDir,
	})
	if err != nil {
		t.Fatal(err)
	}
	run, err := env.svc.RunNow(ctx, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	final := waitRunDone(t, env.svc, run.ID)
	if final.Status != "success" || !final.Verified {
		t.Fatalf("run = %+v", final)
	}
	if !strings.HasSuffix(final.LocalPath, ".tar.gz") {
		t.Errorf("local path = %q, want .tar.gz", final.LocalPath)
	}
	open, err := env.svc.TestBackupRun(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !open.Ok {
		t.Fatalf("test open = %+v", open)
	}
	joined := strings.Join(open.Entries, "\n")
	if !strings.Contains(joined, "data.txt") {
		t.Errorf("archive entries missing data.txt: %v", open.Entries)
	}
	if strings.Contains(joined, "debug.log") || strings.Contains(joined, "old.bin") {
		t.Errorf("excluded files present in archive: %v", open.Entries)
	}
	scripts := strings.Join(env.fake.scriptList(), "\n---\n")
	for _, want := range []string{"-czf", "--exclude='*.log'", "--exclude='cache'", "-C '/var/www/app/storage'"} {
		if !strings.Contains(scripts, want) {
			t.Errorf("tar script missing %q: %s", want, scripts)
		}
	}
}

func TestBackupFailurePlainErrorAndIsolation(t *testing.T) {
	ctx := context.Background()
	env, closeStore := newRunEnv(t, time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC))
	defer closeStore()
	seedServer(t, env.st, "srv-1", "Prod")
	localDir := filepath.Join(t.TempDir(), "local")
	badJob, _ := env.svc.SaveJob(ctx, backups.JobInput{
		Name: "Bad MySQL", Type: "database", ServerID: "srv-1",
		DatabaseRef: &backups.DatabaseRef{DatabaseID: "db-mysql"}, TargetLocalDir: localDir,
	})
	goodJob, _ := env.svc.SaveJob(ctx, backups.JobInput{
		Name: "Good MySQL", Type: "database", ServerID: "srv-1",
		DatabaseRef: &backups.DatabaseRef{DatabaseID: "db-good"}, TargetLocalDir: localDir,
	})
	env.fake.failures = append(env.fake.failures, fakeFailure{
		match:  "'analytics'",
		output: "mysqldump: Got error: 1045: Access denied for user 'root'@'localhost' (using password: YES) when trying to connect\n",
		code:   2,
	})
	badRun, err := env.svc.RunNow(ctx, badJob.ID)
	if err != nil {
		t.Fatal(err)
	}
	bad := waitRunDone(t, env.svc, badRun.ID)
	if bad.Status != "failed" || bad.Verified {
		t.Fatalf("bad run = %+v", bad)
	}
	if bad.ErrorMessage != "Database password was refused." {
		t.Errorf("plain error = %q", bad.ErrorMessage)
	}
	if !strings.Contains(bad.ErrorDetail, "Access denied") {
		t.Errorf("error detail = %q", bad.ErrorDetail)
	}
	if bad.LocalPath != "" || bad.RemotePath != "" {
		t.Errorf("failed run recorded paths: %+v", bad)
	}
	if env.fake.hasPrefix("srv-1", "/tmp/decora-backup-"+badRun.ID) {
		t.Error("failed run left remote temp files")
	}

	// The other job still succeeds.
	goodRun, err := env.svc.RunNow(ctx, goodJob.ID)
	if err != nil {
		t.Fatal(err)
	}
	good := waitRunDone(t, env.svc, goodRun.ID)
	if good.Status != "success" || !good.Verified {
		t.Errorf("good job should succeed: %+v", good)
	}
	if len(env.notifier.calls) != 0 {
		t.Errorf("manual run failure should not notify: %v", env.notifier.calls)
	}
}

func TestCancelMidDownloadCleansTempFiles(t *testing.T) {
	ctx := context.Background()
	env, closeStore := newRunEnv(t, time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC))
	defer closeStore()
	seedServer(t, env.st, "srv-1", "Prod")
	env.fake.addFile("srv-1", "/data/file.txt", []byte("hello world"))
	localDir := filepath.Join(t.TempDir(), "local")
	started := make(chan struct{})
	env.fake.downloadHook = func(ctx context.Context, serverID, remotePath, localPath string, progress func(done, total int64)) error {
		if err := os.WriteFile(localPath, []byte("partial"), 0o600); err != nil {
			return err
		}
		close(started)
		<-ctx.Done()
		return ctx.Err()
	}
	job, err := env.svc.SaveJob(ctx, backups.JobInput{
		Name: "Cancel files", Type: "files", ServerID: "srv-1",
		SourcePath: "/data", TargetLocalDir: localDir,
	})
	if err != nil {
		t.Fatal(err)
	}
	run, err := env.svc.RunNow(ctx, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("download did not start")
	}
	if err := env.svc.CancelBackupRun(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	final := waitRunDone(t, env.svc, run.ID)
	if final.Status != "cancelled" || final.Verified || final.SizeBytes != 0 {
		t.Errorf("cancelled run = %+v", final)
	}
	entries, err := os.ReadDir(localDir)
	if err == nil {
		for _, entry := range entries {
			if !entry.IsDir() {
				t.Errorf("partial local file left behind: %s", entry.Name())
			}
		}
	}
	if env.fake.hasPrefix("srv-1", "/tmp/decora-backup-"+run.ID) {
		t.Error("partial remote temp files left behind")
	}
}

func TestDiskSpaceCheckStopsDownload(t *testing.T) {
	ctx := context.Background()
	env, closeStore := newRunEnv(t, time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC))
	defer closeStore()
	seedServer(t, env.st, "srv-1", "Prod")
	env.fake.addFile("srv-1", "/data/file.txt", []byte("hello"))
	env.fake.hugeStat = true
	job, err := env.svc.SaveJob(ctx, backups.JobInput{
		Name: "Huge files", Type: "files", ServerID: "srv-1",
		SourcePath: "/data", TargetLocalDir: filepath.Join(t.TempDir(), "local"),
	})
	if err != nil {
		t.Fatal(err)
	}
	run, err := env.svc.RunNow(ctx, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	final := waitRunDone(t, env.svc, run.ID)
	if final.Status != "failed" || final.ErrorMessage != "Not enough space on this computer." {
		t.Fatalf("run = %+v", final)
	}
	if env.fake.downloads != 0 {
		t.Errorf("download attempted despite disk-space failure: %d", env.fake.downloads)
	}
}
