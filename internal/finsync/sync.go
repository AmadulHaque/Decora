package finsync

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Status struct {
	Mode          string `json:"mode"`
	Configured    bool   `json:"configured"`
	Connected     bool   `json:"connected"`
	SecretStored  bool   `json:"secretStored"`
	ClientID      string `json:"clientId"`
	SheetName     string `json:"sheetName"`
	SheetID       string `json:"sheetId"`
	SheetURL      string `json:"sheetUrl"`
	Email         string `json:"email"`
	LastSyncedAt  string `json:"lastSyncedAt"`
	Pending       int    `json:"pending"`
	State         string `json:"state"`
	Error         string `json:"error,omitempty"`
	SchemaVersion string `json:"schemaVersion"`
	InitError     string `json:"initError,omitempty"`
}

type LogEntry struct {
	ID      int64  `json:"id"`
	At      string `json:"at"`
	Level   string `json:"level"`
	Message string `json:"message"`
}

func (s *Service) Configure(ctx context.Context, clientID, clientSecret, sheetName string) (Status, error) {
	clientID = strings.TrimSpace(clientID)
	clientSecret = strings.TrimSpace(clientSecret)
	sheetName = strings.TrimSpace(sheetName)
	if clientID == "" {
		return s.statusOrZero(ctx), errors.New("enter the Google OAuth Client ID")
	}
	if !strings.HasSuffix(clientID, ".apps.googleusercontent.com") {
		return s.statusOrZero(ctx), errors.New("the Google OAuth Client ID should end with .apps.googleusercontent.com")
	}
	existingSecret, _ := s.secrets.Get(KeychainService, SecretClientSecret)
	if clientSecret == "" && strings.TrimSpace(existingSecret) == "" {
		return s.statusOrZero(ctx), errors.New("enter the Google OAuth Client secret")
	}
	if sheetName == "" {
		sheetName = SpreadsheetTitle
	}
	if strings.ContainsAny(sheetName, "\r\n") || len(sheetName) > 100 {
		return s.statusOrZero(ctx), errors.New("the spreadsheet name must be one line of at most 100 characters")
	}
	previous, _, _ := s.settings.Get(ctx, SettingClientID)
	if clientSecret != "" {
		if err := s.secrets.Set(KeychainService, SecretClientSecret, clientSecret); err != nil {
			return s.statusOrZero(ctx), fmt.Errorf("store the Google client secret in the OS keychain: %w", err)
		}
	}
	if err := s.settings.Set(ctx, SettingClientID, clientID); err != nil {
		return s.statusOrZero(ctx), err
	}
	if err := s.settings.Set(ctx, SettingSheetName, sheetName); err != nil {
		return s.statusOrZero(ctx), err
	}
	// A different OAuth client cannot use the previous refresh token.
	if previous != "" && previous != clientID {
		_ = s.Disconnect()
		_ = s.settings.Set(ctx, SettingStorage, "local")
		_ = s.clearConnection(ctx)
	}
	return s.Status(ctx)
}

func (s *Service) Status(ctx context.Context) (Status, error) {
	status := Status{Mode: "local", SheetName: SpreadsheetTitle, SchemaVersion: SchemaVersion}
	if s.schemaErr != nil {
		status.InitError = s.schemaErr.Error()
	}
	if s.db == nil || s.settings == nil {
		return status, nil
	}
	mode, err := s.getSetting(ctx, SettingStorage, "local")
	if err != nil {
		return status, err
	}
	if mode != "google" {
		mode = "local"
	}
	status.Mode = mode
	if status.ClientID, err = s.getSetting(ctx, SettingClientID, ""); err != nil {
		return status, err
	}
	if status.SheetName, err = s.getSetting(ctx, SettingSheetName, SpreadsheetTitle); err != nil {
		return status, err
	}
	if status.SheetID, err = s.getSetting(ctx, SettingSheetID, ""); err != nil {
		return status, err
	}
	if status.SheetURL, err = s.getSetting(ctx, SettingSheetURL, ""); err != nil {
		return status, err
	}
	if status.Email, err = s.getSetting(ctx, SettingEmail, ""); err != nil {
		return status, err
	}
	status.LastSyncedAt = s.stateValue(ctx, StateLastSynced)
	status.Pending = s.pendingCount(ctx)
	_, secretErr := s.secrets.Get(KeychainService, SecretClientSecret)
	status.SecretStored = secretErr == nil
	_, refreshErr := s.secrets.Get(KeychainService, SecretRefreshToken)
	status.Connected = refreshErr == nil && status.SheetID != ""
	status.Configured = status.ClientID != "" && status.SecretStored
	status.Error = s.stateValue(ctx, "last_error")
	status.State = s.stateValue(ctx, "status_state")
	if status.Mode != "google" {
		status.State = "local"
	} else if !status.Connected {
		status.State = "disconnected"
	} else if status.State == "" {
		if status.Pending > 0 {
			status.State = "pending"
		} else {
			status.State = "synced"
		}
	}
	if s.isRunning() {
		status.State = "syncing"
	}
	return status, nil
}

func (s *Service) SetStorage(ctx context.Context, mode string) (Status, error) {
	mode = strings.ToLower(strings.TrimSpace(mode))
	switch mode {
	case "local":
		if err := s.settings.Set(ctx, SettingStorage, "local"); err != nil {
			return s.statusOrZero(ctx), err
		}
		_ = s.setState(ctx, "status_state", "local")
		s.appendLog(ctx, "info", "Finance storage set to this device.")
		return s.Status(ctx)
	case "google":
		status, err := s.Status(ctx)
		if err != nil {
			return status, err
		}
		if !status.Connected {
			return status, errors.New("connect Google Sheets before selecting it as the storage location")
		}
		if err := s.settings.Set(ctx, SettingStorage, "google"); err != nil {
			return status, err
		}
		if err := s.setState(ctx, "status_state", ""); err != nil {
			return status, err
		}
		return s.Status(ctx)
	default:
		return s.statusOrZero(ctx), errors.New("choose this device or Google Sheets")
	}
}

// Connect runs OAuth, creates/reuses the Daystack sheet, backs up SQLite, pushes
// all local finance rows, verifies counts, and only then flips to Google mode.
func (s *Service) Connect(ctx context.Context) (Status, error) {
	if !s.IsConfigured() {
		return s.statusOrZero(ctx), ErrClientNotConfigured
	}
	if _, err := s.oauthConnect(ctx); err != nil {
		return s.statusOrZero(ctx), err
	}
	if err := s.backup(ctx, "pre-google"); err != nil {
		return s.statusOrZero(ctx), err
	}
	sheetName, err := s.getSetting(ctx, SettingSheetName, SpreadsheetTitle)
	if err != nil {
		return s.statusOrZero(ctx), err
	}
	sheetID, err := s.getSetting(ctx, SettingSheetID, "")
	if err != nil {
		return s.statusOrZero(ctx), err
	}
	if sheetID != "" {
		if err := s.EnsureTabs(ctx, sheetID, allTabs()); err != nil {
			return s.statusOrZero(ctx), err
		}
	} else {
		sheet, err := s.CreateSpreadsheet(ctx, sheetName, allTabs())
		if err != nil {
			return s.statusOrZero(ctx), err
		}
		sheetID = sheet.ID
		if err := s.settings.Set(ctx, SettingSheetID, sheet.ID); err != nil {
			return s.statusOrZero(ctx), err
		}
		if err := s.settings.Set(ctx, SettingSheetURL, sheet.URL); err != nil {
			return s.statusOrZero(ctx), err
		}
	}
	if err := s.writeHeaders(ctx, sheetID, sheetName); err != nil {
		return s.statusOrZero(ctx), err
	}
	if email, err := s.OwnerEmail(ctx, sheetID); err == nil && email != "" {
		_ = s.settings.Set(ctx, SettingEmail, email)
	}
	if err := s.pushAll(ctx, sheetID); err != nil {
		return s.statusOrZero(ctx), err
	}
	if err := s.verifyCounts(ctx, sheetID); err != nil {
		return s.statusOrZero(ctx), err
	}
	if err := s.settings.Set(ctx, SettingStorage, "google"); err != nil {
		return s.statusOrZero(ctx), err
	}
	_ = s.clearOutbox(ctx)
	now := s.now()
	_ = s.setState(ctx, StateLastPush, now)
	_ = s.setState(ctx, StateLastSynced, now)
	_ = s.setState(ctx, "last_error", "")
	_ = s.setState(ctx, "sync_blocked", "")
	_ = s.setState(ctx, "status_state", "")
	s.appendLog(ctx, "info", "Connected to Google Sheets and pushed local finance data.")
	return s.Status(ctx)
}

func (s *Service) DisconnectGoogle(ctx context.Context) (Status, error) {
	if err := s.Disconnect(); err != nil {
		return s.statusOrZero(ctx), err
	}
	if s.settings != nil {
		_ = s.settings.Set(ctx, SettingStorage, "local")
	}
	_ = s.clearConnection(ctx)
	s.appendLog(ctx, "info", "Disconnected from Google Sheets. The spreadsheet was left untouched.")
	return s.Status(ctx)
}

func (s *Service) TestConnection(ctx context.Context) (string, error) {
	if !s.IsConfigured() {
		return "", errors.New("save the Google OAuth Client ID and secret first")
	}
	if !s.RefreshTokenStored() {
		return "", errors.New("not connected: click Connect to sign in to Google")
	}
	sheetID, err := s.getSetting(ctx, SettingSheetID, "")
	if err != nil {
		return "", err
	}
	if sheetID == "" {
		return "", errors.New("no Daystack spreadsheet yet: click Connect to create it")
	}
	values, err := s.BatchGetValues(ctx, sheetID, []string{SpreadsheetTabMeta})
	if err != nil {
		return "", err
	}
	rows := values[SpreadsheetTabMeta]
	if len(rows) == 0 || !headerMatches(rows[0], []string{"key", "value"}) {
		return "", fmt.Errorf("%w: the _meta tab is missing or changed", ErrSchemaChanged)
	}
	email, _ := s.getSetting(ctx, SettingEmail, "")
	if email != "" {
		return "Connected as " + email, nil
	}
	return "Connected to Google Sheets", nil
}

func (s *Service) RunOnce(ctx context.Context) (Status, error) {
	s.runMu.Lock()
	defer s.runMu.Unlock()
	return s.runLocked(ctx)
}

func (s *Service) runLocked(ctx context.Context) (Status, error) {
	status, err := s.Status(ctx)
	if err != nil {
		return status, err
	}
	if status.Mode != "google" {
		return status, errors.New("finance storage is set to this device")
	}
	if !status.Connected {
		return status, ErrNotConnected
	}
	_ = s.setState(ctx, "status_state", "syncing")
	if _, err := s.push(ctx); err != nil {
		s.recordError(ctx, err)
		return s.Status(ctx)
	}
	if _, err := s.pull(ctx); err != nil {
		s.recordError(ctx, err)
		return s.Status(ctx)
	}
	_ = s.setState(ctx, "last_error", "")
	_ = s.setState(ctx, "sync_blocked", "")
	_ = s.setState(ctx, "status_state", "")
	status, err = s.Status(ctx)
	if err != nil {
		return status, err
	}
	if status.Pending == 0 {
		_ = s.setState(ctx, "status_state", "synced")
	} else {
		_ = s.setState(ctx, "status_state", "pending")
	}
	return s.Status(ctx)
}

func (s *Service) Start(ctx context.Context) {
	s.stateMu.Lock()
	if s.started {
		s.stateMu.Unlock()
		return
	}
	s.started = true
	stop := s.stopCh
	s.stateMu.Unlock()
	if s.stateValue(ctx, "status_state") == "syncing" {
		_ = s.setState(ctx, "status_state", "")
	}
	go func() {
		if s.autoSyncAllowed(ctx) {
			s.autoRun(ctx)
		}
		pushTicker := time.NewTicker(15 * time.Second)
		pullTicker := time.NewTicker(5 * time.Minute)
		defer pushTicker.Stop()
		defer pullTicker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-stop:
				return
			case <-pushTicker.C:
				if s.autoSyncAllowed(ctx) && s.pendingCount(ctx) > 0 {
					s.autoRun(ctx)
				}
			case <-pullTicker.C:
				if s.autoSyncAllowed(ctx) {
					s.autoRun(ctx)
				}
			}
		}
	}()
}

func (s *Service) autoSyncAllowed(ctx context.Context) bool {
	status, err := s.Status(ctx)
	if err != nil {
		return false
	}
	return status.Mode == "google" && status.Connected && s.stateValue(ctx, "sync_blocked") == ""
}

func (s *Service) autoRun(ctx context.Context) {
	if !s.runMu.TryLock() {
		return
	}
	defer s.runMu.Unlock()
	_, _ = s.runLocked(ctx)
}

func (s *Service) Stop() {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	if !s.started {
		return
	}
	s.started = false
	close(s.stopCh)
	s.stopCh = make(chan struct{})
}

func (s *Service) Log(ctx context.Context) ([]LogEntry, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, at, level, message FROM finance_sync_log ORDER BY id DESC LIMIT 100`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LogEntry{}
	for rows.Next() {
		var entry LogEntry
		if err := rows.Scan(&entry.ID, &entry.At, &entry.Level, &entry.Message); err != nil {
			return nil, err
		}
		out = append(out, entry)
	}
	return out, rows.Err()
}

func (s *Service) ensureSchema() error {
	if s.db == nil {
		return nil
	}
	triggers := []string{
		`CREATE TRIGGER IF NOT EXISTS finance_accounts_insert AFTER INSERT ON accounts BEGIN
			INSERT INTO finance_sync_outbox (entity, row_id, op, created_at) VALUES ('accounts', NEW.id, 'upsert', strftime('%Y-%m-%dT%H:%M:%fZ','now'));
		END`,
		`CREATE TRIGGER IF NOT EXISTS finance_accounts_update AFTER UPDATE ON accounts BEGIN
			INSERT INTO finance_sync_outbox (entity, row_id, op, created_at) VALUES ('accounts', NEW.id, 'upsert', strftime('%Y-%m-%dT%H:%M:%fZ','now'));
		END`,
		`CREATE TRIGGER IF NOT EXISTS finance_accounts_delete AFTER DELETE ON accounts BEGIN
			INSERT INTO finance_sync_outbox (entity, row_id, op, created_at) VALUES ('accounts', OLD.id, 'delete', strftime('%Y-%m-%dT%H:%M:%fZ','now'));
		END`,
		`CREATE TRIGGER IF NOT EXISTS finance_categories_insert AFTER INSERT ON categories BEGIN
			INSERT INTO finance_sync_outbox (entity, row_id, op, created_at) VALUES ('categories', NEW.id, 'upsert', strftime('%Y-%m-%dT%H:%M:%fZ','now'));
		END`,
		`CREATE TRIGGER IF NOT EXISTS finance_categories_update AFTER UPDATE ON categories BEGIN
			INSERT INTO finance_sync_outbox (entity, row_id, op, created_at) VALUES ('categories', NEW.id, 'upsert', strftime('%Y-%m-%dT%H:%M:%fZ','now'));
		END`,
		`CREATE TRIGGER IF NOT EXISTS finance_categories_delete AFTER DELETE ON categories BEGIN
			INSERT INTO finance_sync_outbox (entity, row_id, op, created_at) VALUES ('categories', OLD.id, 'delete', strftime('%Y-%m-%dT%H:%M:%fZ','now'));
		END`,
		`CREATE TRIGGER IF NOT EXISTS finance_transactions_insert AFTER INSERT ON transactions BEGIN
			INSERT INTO finance_sync_outbox (entity, row_id, op, created_at) VALUES ('transactions', NEW.id, 'upsert', strftime('%Y-%m-%dT%H:%M:%fZ','now'));
		END`,
		`CREATE TRIGGER IF NOT EXISTS finance_transactions_update AFTER UPDATE ON transactions BEGIN
			INSERT INTO finance_sync_outbox (entity, row_id, op, created_at) VALUES ('transactions', NEW.id, 'upsert', strftime('%Y-%m-%dT%H:%M:%fZ','now'));
		END`,
		`CREATE TRIGGER IF NOT EXISTS finance_transactions_delete AFTER DELETE ON transactions BEGIN
			INSERT INTO finance_sync_outbox (entity, row_id, op, created_at) VALUES ('transactions', OLD.id, 'delete', strftime('%Y-%m-%dT%H:%M:%fZ','now'));
		END`,
	}
	for _, statement := range triggers {
		if _, err := s.db.Exec(statement); err != nil {
			return fmt.Errorf("create finance sync trigger: %w", err)
		}
	}
	return nil
}

func (s *Service) writeHeaders(ctx context.Context, sheetID, sheetName string) error {
	for _, spec := range entitySpecs {
		if err := s.SetValues(ctx, sheetID, spec.tab+"!A1", [][]string{spec.headers}); err != nil {
			return err
		}
	}
	meta := [][]string{
		{"key", "value"},
		{"schema_version", SchemaVersion},
		{"spreadsheet", sheetName},
		{"app", "Daystack"},
	}
	return s.SetValues(ctx, sheetID, SpreadsheetTabMeta+"!A1", meta)
}

func (s *Service) backup(ctx context.Context, reason string) error {
	if s.cfg.BackupDir == "" {
		return nil
	}
	if err := os.MkdirAll(s.cfg.BackupDir, 0o755); err != nil {
		return fmt.Errorf("create backup folder: %w", err)
	}
	name := "Daystack-" + reason + "-" + s.cfg.Now().UTC().Format("20060102-150405.000000000")
	dest := filepath.Join(s.cfg.BackupDir, name+".db")
	for suffix := 1; ; suffix++ {
		_, statErr := os.Stat(dest)
		if statErr == nil {
			dest = filepath.Join(s.cfg.BackupDir, fmt.Sprintf("%s-%d.db", name, suffix))
			continue
		}
		if os.IsNotExist(statErr) {
			break
		}
		return fmt.Errorf("check backup path: %w", statErr)
	}
	if _, err := s.db.ExecContext(ctx, `VACUUM INTO ?`, dest); err != nil {
		return fmt.Errorf("backup database: %w", err)
	}
	s.appendLog(ctx, "info", "Backed up the local database to "+filepath.Base(dest))
	return nil
}

func (s *Service) pushAll(ctx context.Context, sheetID string) error {
	for _, spec := range phase1Specs() {
		rows, err := readAllEntityRows(ctx, s.db, spec)
		if err != nil {
			return err
		}
		for start := 0; start < len(rows); start += 500 {
			end := start + 500
			if end > len(rows) {
				end = len(rows)
			}
			if err := s.pushRows(ctx, sheetID, spec, rows[start:end]); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Service) pushRows(ctx context.Context, sheetID string, spec entitySpec, rows [][]string) error {
	if len(rows) == 0 {
		return nil
	}
	values, err := s.BatchGetValues(ctx, sheetID, []string{spec.tab})
	if err != nil {
		return err
	}
	sheetRows := values[spec.tab]
	if len(sheetRows) == 0 || !headerMatches(sheetRows[0], spec.headers) {
		return fmt.Errorf("%w: %s header row", ErrSchemaChanged, spec.tab)
	}
	rowByID := map[string]int{}
	for i := 1; i < len(sheetRows); i++ {
		id := trimmed(sheetRows[i][0])
		if id != "" {
			rowByID[id] = i
		}
	}
	updates := []ValueRange{}
	appends := [][]string{}
	for _, row := range rows {
		id := trimmed(row[0])
		if id == "" {
			continue
		}
		if index, ok := rowByID[id]; ok {
			updates = append(updates, ValueRange{
				Range:  fmt.Sprintf("%s!A%d:%s%d", spec.tab, index+1, columnLetter(len(spec.headers)), index+1),
				Values: [][]string{row},
			})
		} else {
			appends = append(appends, row)
		}
	}
	if err := s.BatchUpdateValues(ctx, sheetID, updates); err != nil {
		return err
	}
	if err := s.AppendValues(ctx, sheetID, spec.tab, appends); err != nil {
		return err
	}
	return nil
}

func (s *Service) verifyCounts(ctx context.Context, sheetID string) error {
	specs := phase1Specs()
	ranges := make([]string, 0, len(specs))
	for _, spec := range specs {
		ranges = append(ranges, spec.tab)
	}
	values, err := s.BatchGetValues(ctx, sheetID, ranges)
	if err != nil {
		return err
	}
	for _, spec := range specs {
		rows := values[spec.tab]
		if len(rows) == 0 || !headerMatches(rows[0], spec.headers) {
			return fmt.Errorf("%w: %s header row", ErrSchemaChanged, spec.tab)
		}
		var local int
		if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+spec.name).Scan(&local); err != nil {
			return err
		}
		remote := 0
		for i := 1; i < len(rows); i++ {
			if trimmed(rows[i][0]) != "" {
				remote++
			}
		}
		if local != remote {
			return fmt.Errorf("verify %s: local %d rows, sheet %d rows", spec.name, local, remote)
		}
	}
	return nil
}

type outboxEntry struct {
	id        int64
	entity    string
	rowID     string
	op        string
	createdAt string
}

func (s *Service) pendingEntries(ctx context.Context, limit int) ([]outboxEntry, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT o.id, o.entity, o.row_id, o.op, o.created_at
		FROM finance_sync_outbox o
		JOIN (
			SELECT entity, row_id, MAX(id) AS max_id
			FROM finance_sync_outbox
			GROUP BY entity, row_id
		) latest ON latest.max_id = o.id
		ORDER BY o.id
		LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []outboxEntry{}
	for rows.Next() {
		var entry outboxEntry
		if err := rows.Scan(&entry.id, &entry.entity, &entry.rowID, &entry.op, &entry.createdAt); err != nil {
			return nil, err
		}
		out = append(out, entry)
	}
	return out, rows.Err()
}

func (s *Service) push(ctx context.Context) (int, error) {
	status, err := s.Status(ctx)
	if err != nil {
		return 0, err
	}
	if !status.Connected {
		return 0, ErrNotConnected
	}
	sheetID, err := s.getSetting(ctx, SettingSheetID, "")
	if err != nil {
		return 0, err
	}
	if sheetID == "" {
		return 0, ErrNotConnected
	}
	pushed := 0
	for {
		entries, err := s.pendingEntries(ctx, 500)
		if err != nil {
			return pushed, err
		}
		if len(entries) == 0 {
			break
		}
		byEntity := map[string][]outboxEntry{}
		order := []string{}
		for _, entry := range entries {
			if _, ok := byEntity[entry.entity]; !ok {
				order = append(order, entry.entity)
			}
			byEntity[entry.entity] = append(byEntity[entry.entity], entry)
		}
		progressed := false
		for _, entity := range order {
			spec, ok := specFor(entity)
			if !ok || spec.phase != 1 {
				continue
			}
			count, err := s.pushEntity(ctx, sheetID, spec, byEntity[entity])
			if err != nil {
				return pushed, err
			}
			if count > 0 {
				progressed = true
				pushed += count
			}
		}
		if !progressed || len(entries) < 500 {
			break
		}
	}
	if pushed > 0 {
		now := s.now()
		_ = s.setState(ctx, StateLastPush, now)
		_ = s.setState(ctx, StateLastSynced, now)
	}
	return pushed, nil
}

func (s *Service) pushEntity(ctx context.Context, sheetID string, spec entitySpec, entries []outboxEntry) (int, error) {
	values, err := s.BatchGetValues(ctx, sheetID, []string{spec.tab})
	if err != nil {
		return 0, err
	}
	sheetRows := values[spec.tab]
	if len(sheetRows) == 0 || !headerMatches(sheetRows[0], spec.headers) {
		return 0, fmt.Errorf("%w: %s header row", ErrSchemaChanged, spec.tab)
	}
	rowByID := map[string]int{}
	updatedByID := map[string]string{}
	for i := 1; i < len(sheetRows); i++ {
		id := trimmed(sheetRows[i][0])
		if id == "" {
			continue
		}
		rowByID[id] = i
		updatedByID[id] = rowUpdatedAt(sheetRows[i])
	}
	updates := []ValueRange{}
	appends := [][]string{}
	skipIDs := []int64{}
	writeIDs := []int64{}
	for _, entry := range entries {
		row, err := readEntityRow(ctx, s.db, spec, entry.rowID)
		if err != nil {
			return 0, err
		}
		if row == nil {
			row = tombstoneRow(spec, entry.rowID, entry.createdAt)
		}
		localUpdated := rowUpdatedAt(row)
		if index, ok := rowByID[entry.rowID]; ok {
			if isNewer(updatedByID[entry.rowID], localUpdated) {
				skipIDs = append(skipIDs, entry.id)
				s.appendLog(ctx, "info", spec.name+" "+entry.rowID+" skipped: the sheet is newer")
				continue
			}
			updates = append(updates, ValueRange{
				Range:  fmt.Sprintf("%s!A%d:%s%d", spec.tab, index+1, columnLetter(len(spec.headers)), index+1),
				Values: [][]string{row},
			})
		} else {
			appends = append(appends, row)
		}
		writeIDs = append(writeIDs, entry.id)
	}
	if err := s.BatchUpdateValues(ctx, sheetID, updates); err != nil {
		_ = s.deleteOutbox(ctx, skipIDs)
		return 0, err
	}
	if err := s.AppendValues(ctx, sheetID, spec.tab, appends); err != nil {
		_ = s.deleteOutbox(ctx, skipIDs)
		return 0, err
	}
	processed := append(skipIDs, writeIDs...)
	if err := s.deleteOutbox(ctx, processed); err != nil {
		return 0, err
	}
	if len(updates)+len(appends) > 0 {
		s.appendLog(ctx, "info", fmt.Sprintf("%s: %d updated, %d appended", spec.name, len(updates), len(appends)))
	}
	return len(processed), nil
}

func (s *Service) pull(ctx context.Context) (int, error) {
	status, err := s.Status(ctx)
	if err != nil {
		return 0, err
	}
	if !status.Connected {
		return 0, ErrNotConnected
	}
	sheetID, err := s.getSetting(ctx, SettingSheetID, "")
	if err != nil {
		return 0, err
	}
	if sheetID == "" {
		return 0, ErrNotConnected
	}
	values, err := s.BatchGetValues(ctx, sheetID, allTabs())
	if err != nil {
		return 0, err
	}
	meta := values[SpreadsheetTabMeta]
	if len(meta) == 0 || !headerMatches(meta[0], []string{"key", "value"}) {
		return 0, fmt.Errorf("%w: the _meta tab is missing or changed", ErrSchemaChanged)
	}
	version := ""
	for i := 1; i < len(meta); i++ {
		if len(meta[i]) >= 2 && trimmed(meta[i][0]) == "schema_version" {
			version = trimmed(meta[i][1])
		}
	}
	if version != SchemaVersion {
		return 0, fmt.Errorf("%w: schema version is %q", ErrSchemaChanged, version)
	}
	for _, spec := range entitySpecs {
		rows := values[spec.tab]
		if len(rows) == 0 || !headerMatches(rows[0], spec.headers) {
			return 0, fmt.Errorf("%w: %s header row", ErrSchemaChanged, spec.tab)
		}
	}
	applied := 0
	for _, spec := range phase1Specs() {
		count, err := s.pullEntity(ctx, spec, values[spec.tab])
		if err != nil {
			return applied, err
		}
		applied += count
	}
	if applied > 0 {
		now := s.now()
		_ = s.setState(ctx, StateLastPull, now)
		_ = s.setState(ctx, StateLastSynced, now)
	}
	return applied, nil
}

func (s *Service) pullEntity(ctx context.Context, spec entitySpec, sheetRows [][]string) (int, error) {
	localRows, err := readAllEntityRows(ctx, s.db, spec)
	if err != nil {
		return 0, err
	}
	localUpdated := map[string]string{}
	for _, row := range localRows {
		localUpdated[trimmed(row[0])] = rowUpdatedAt(row)
	}
	applied := 0
	for i := 1; i < len(sheetRows); i++ {
		row := sheetRows[i]
		if len(row) == 0 {
			continue
		}
		id := trimmed(row[0])
		if id == "" {
			continue
		}
		sheetUpdated := rowUpdatedAt(row)
		if !isNewer(sheetUpdated, localUpdated[id]) {
			continue
		}
		var ok bool
		switch spec.name {
		case "accounts":
			ok, err = s.upsertAccount(ctx, row)
		case "categories":
			ok, err = s.upsertCategory(ctx, row)
		case "transactions":
			ok, err = s.upsertTransaction(ctx, row)
		}
		if err != nil {
			s.appendLog(ctx, "warn", spec.name+" "+id+" not applied: "+err.Error())
			continue
		}
		if !ok {
			continue
		}
		applied++
		_, _ = s.db.ExecContext(ctx, `DELETE FROM finance_sync_outbox WHERE entity = ? AND row_id = ?`, spec.name, id)
		s.appendLog(ctx, "info", spec.name+" "+id+" updated from the sheet")
	}
	return applied, nil
}

func (s *Service) upsertAccount(ctx context.Context, row []string) (bool, error) {
	if len(row) < len(entitySpecs[0].headers) {
		return false, nil
	}
	id := trimmed(row[0])
	name := trimmed(row[3])
	accountType := trimmed(row[4])
	updated := updatedOrDefault(row[1], s.now())
	deleted := parseBool(row[2]) || parseBool(row[9])
	if name == "" || !validAccountType(accountType) {
		if !deleted {
			return false, nil
		}
		_, err := s.db.ExecContext(ctx, `UPDATE accounts SET is_archived = 1, updated_at = ? WHERE id = ?`, updated, id)
		return err == nil, err
	}
	currency := trimmed(row[8])
	if currency == "" {
		currency = "BDT"
	}
	created := updatedOrDefault(row[11], updated)
	_, err := s.db.ExecContext(ctx, `INSERT INTO accounts
		(id, name, type, provider, identifier, opening_balance, currency, is_archived, sort_order, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name = excluded.name, type = excluded.type, provider = excluded.provider,
			identifier = excluded.identifier, opening_balance = excluded.opening_balance,
			currency = excluded.currency, is_archived = excluded.is_archived,
			sort_order = excluded.sort_order, updated_at = excluded.updated_at`,
		id, name, accountType, nullIfEmpty(row[5]), nullIfEmpty(row[6]),
		parseInt(row[7]), currency, boolInt(deleted), parseInt(row[10]), created, updated)
	if err != nil {
		return false, err
	}
	return true, nil
}

func (s *Service) upsertCategory(ctx context.Context, row []string) (bool, error) {
	if len(row) < 11 {
		return false, nil
	}
	id := trimmed(row[0])
	name := trimmed(row[3])
	kind := trimmed(row[4])
	updated := updatedOrDefault(row[1], s.now())
	deleted := parseBool(row[2]) || parseBool(row[8])
	if name == "" || (kind != "income" && kind != "expense" && kind != "transfer") {
		if !deleted {
			return false, nil
		}
		_, err := s.db.ExecContext(ctx, `UPDATE categories SET is_archived = 1, updated_at = ? WHERE id = ?`, updated, id)
		return err == nil, err
	}
	color := trimmed(row[6])
	if color == "" {
		color = "#64748b"
	}
	created := updatedOrDefault(row[10], updated)
	_, err := s.db.ExecContext(ctx, `INSERT INTO categories
		(id, name, kind, icon, color, is_system, is_archived, sort_order, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name = excluded.name, kind = excluded.kind, icon = excluded.icon, color = excluded.color,
			is_system = excluded.is_system, is_archived = excluded.is_archived,
			sort_order = excluded.sort_order, updated_at = excluded.updated_at`,
		id, name, kind, nullIfEmpty(row[5]), color, boolInt(parseBool(row[7])),
		boolInt(deleted), parseInt(row[9]), created, updated)
	if err != nil {
		return false, err
	}
	return true, nil
}

func (s *Service) upsertTransaction(ctx context.Context, row []string) (bool, error) {
	if len(row) < 15 {
		return false, nil
	}
	id := trimmed(row[0])
	kind := trimmed(row[3])
	amount := parseInt(row[5])
	date := trimmed(row[6])
	accountID := trimmed(row[7])
	updated := updatedOrDefault(row[1], s.now())
	deleted := parseBool(row[2])
	valid := validTransactionKind(kind) && amount > 0 && accountID != ""
	if valid {
		_, parseErr := time.Parse("2006-01-02", date)
		valid = parseErr == nil
	}
	if !valid {
		if !deleted {
			return false, nil
		}
		_, err := s.db.ExecContext(ctx, `UPDATE transactions SET deleted_at = COALESCE(deleted_at, ?), updated_at = ? WHERE id = ?`, updated, updated, id)
		return err == nil, err
	}
	created := updatedOrDefault(row[14], updated)
	var deletedAt any
	if deleted {
		deletedAt = updated
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO transactions
		(id, kind, direction, amount, date, account_id, to_account_id, category_id, person_id,
		 loan_id, bill_id, note, created_at, updated_at, deleted_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			kind = excluded.kind, direction = excluded.direction, amount = excluded.amount,
			date = excluded.date, account_id = excluded.account_id, to_account_id = excluded.to_account_id,
			category_id = excluded.category_id, person_id = excluded.person_id, loan_id = excluded.loan_id,
			bill_id = excluded.bill_id, note = excluded.note, updated_at = excluded.updated_at,
			deleted_at = excluded.deleted_at`,
		id, kind, nullIfEmpty(row[4]), amount, date, accountID,
		nullIfEmpty(row[8]), nullIfEmpty(row[9]), nullIfEmpty(row[10]),
		nullIfEmpty(row[11]), nullIfEmpty(row[12]), nullIfEmpty(row[13]),
		created, updated, deletedAt)
	if err != nil {
		return false, err
	}
	return true, nil
}

func (s *Service) recordError(ctx context.Context, err error) {
	message := err.Error()
	switch {
	case errors.Is(err, ErrReconnectNeeded):
		_ = s.setState(ctx, "status_state", "reconnect")
		_ = s.setState(ctx, "sync_blocked", "1")
	case errors.Is(err, ErrSchemaChanged):
		_ = s.setState(ctx, "status_state", "error")
		_ = s.setState(ctx, "sync_blocked", "1")
	case errors.Is(err, ErrNotConnected):
		_ = s.setState(ctx, "status_state", "disconnected")
	default:
		_ = s.setState(ctx, "status_state", "offline")
	}
	_ = s.setState(ctx, "last_error", message)
	s.appendLog(ctx, "error", message)
}

func (s *Service) appendLog(ctx context.Context, level, message string) {
	if s.db == nil {
		return
	}
	_, _ = s.db.ExecContext(ctx, `INSERT INTO finance_sync_log (at, level, message) VALUES (?, ?, ?)`,
		s.cfg.Now().UTC().Format(time.RFC3339), level, message)
	_, _ = s.db.ExecContext(ctx, `DELETE FROM finance_sync_log WHERE id NOT IN (SELECT id FROM finance_sync_log ORDER BY id DESC LIMIT 500)`)
}

func (s *Service) pendingCount(ctx context.Context) int {
	if s.db == nil {
		return 0
	}
	var count int
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM (SELECT 1 FROM finance_sync_outbox GROUP BY entity, row_id)`).Scan(&count)
	return count
}

func (s *Service) deleteOutbox(ctx context.Context, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	placeholders := make([]string, len(ids))
	args := make([]any, len(ids))
	for i, id := range ids {
		placeholders[i] = "?"
		args[i] = id
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM finance_sync_outbox WHERE id IN (`+strings.Join(placeholders, ",")+`)`, args...)
	return err
}

func (s *Service) clearOutbox(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM finance_sync_outbox`)
	return err
}

func (s *Service) clearConnection(ctx context.Context) error {
	keys := []string{SettingSheetID, SettingSheetURL, SettingEmail, StateLastSynced, StateLastPush, StateLastPull}
	for _, key := range keys {
		_, _ = s.db.ExecContext(ctx, `DELETE FROM finance_sync_state WHERE key = ?`, key)
	}
	for _, key := range []string{SettingSheetID, SettingSheetURL, SettingEmail} {
		_, _ = s.db.ExecContext(ctx, `DELETE FROM settings WHERE key = ?`, key)
	}
	_ = s.setState(ctx, "last_error", "")
	_ = s.setState(ctx, "sync_blocked", "")
	_ = s.setState(ctx, "status_state", "local")
	return nil
}

func (s *Service) getSetting(ctx context.Context, key, fallback string) (string, error) {
	value, ok, err := s.settings.Get(ctx, key)
	if err != nil {
		return "", err
	}
	if !ok || strings.TrimSpace(value) == "" {
		return fallback, nil
	}
	return value, nil
}

func (s *Service) stateValue(ctx context.Context, key string) string {
	if s.db == nil {
		return ""
	}
	var value string
	_ = s.db.QueryRowContext(ctx, `SELECT value FROM finance_sync_state WHERE key = ?`, key).Scan(&value)
	return value
}

func (s *Service) setState(ctx context.Context, key, value string) error {
	if s.db == nil {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO finance_sync_state (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

func (s *Service) statusOrZero(ctx context.Context) Status {
	status, _ := s.Status(ctx)
	return status
}

func (s *Service) isRunning() bool {
	return s.stateValue(context.Background(), "status_state") == "syncing"
}

func (s *Service) now() string {
	return s.cfg.Now().UTC().Format(time.RFC3339)
}

func nullIfEmpty(value string) any {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	return value
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func updatedOrDefault(value, fallback string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return fallback
	}
	return value
}

func validAccountType(value string) bool {
	switch value {
	case "cash", "mobile", "bank", "card", "other":
		return true
	}
	return false
}

func validTransactionKind(value string) bool {
	switch value {
	case "income", "expense", "transfer", "adjustment",
		"loan_out", "loan_in", "loan_repayment_in", "loan_repayment_out":
		return true
	}
	return false
}
