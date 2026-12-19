package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"decora/internal/accounts"
	"decora/internal/agent"
	"decora/internal/backups"
	"decora/internal/bills"
	"decora/internal/budgets"
	"decora/internal/categories"
	"decora/internal/databases"
	"decora/internal/dbstudio"
	"decora/internal/deploy"
	"decora/internal/finsync"
	"decora/internal/goals"
	"decora/internal/ledger"
	"decora/internal/loans"
	"decora/internal/notes"
	"decora/internal/notessync"
	"decora/internal/remote"
	"decora/internal/servers"
	"decora/internal/settings"
	"decora/internal/sshkeys"
	"decora/internal/store"
	"decora/internal/tasks"
)

type App struct {
	store      *store.Store
	accounts   *accounts.Service
	ledger     *ledger.Service
	categories *categories.Service
	settings   *settings.Service
	servers    *servers.Service
	databases  *databases.Service
	notes      *notes.Service
	backups    *backups.Service
	budgets    *budgets.Service
	bills      *bills.Service
	goals      *goals.Service
	loans      *loans.Service
	tasks      *tasks.Service
	remote     *remote.Service
	deploy     *deploy.Service
	sshKeys    *sshkeys.Service
	studio     *dbstudio.Service
	agent      *agent.Service
	finsync    *finsync.Service
	notesSync  *notessync.Service

	ctx        context.Context
	openTabs   int
	allowClose bool

	termMu    sync.Mutex
	terminals map[string]*remote.PtySession
}

func newApp(st *store.Store) *App {
	serverSvc := servers.New(st.DB)
	databaseSvc := databases.New(st.DB)
	remoteSvc := remote.New(serverSvc)
	sshKeySvc := sshkeys.New(st.DB)
	sshKeySvc.SetRemote(remoteSvc)
	remoteSvc.SetKeyProvider(sshKeySvc)
	settingsSvc := settings.New(st.DB)
	deploySvc := deploy.NewWithKeyring(st.DB, remoteSvc, settingsSvc)
	backupsSvc := backups.New(st.DB, databaseSvc, settingsSvc, backups.Config{
		DefaultLocalDir: filepath.Join(filepath.Dir(st.Path), "backups"),
	})
	backupsSvc.SetTransport(remoteSvc)
	finsyncSvc := finsync.NewWithKeychain(st.DB, settingsSvc, finsync.Config{
		BackupDir: filepath.Join(filepath.Dir(st.Path), "backups"),
	})
	notesSyncSvc := notessync.NewWithKeychain(st.DB, settingsSvc)
	studioSvc := dbstudio.New(databaseSvc, remoteSvc)
	agentSvc := agent.New(st.DB, agent.Deps{
		Overview: remoteSvc, Quick: remoteSvc, Pm2: remoteSvc, Runtimes: remoteSvc,
		Processes: remoteSvc, Terminal: remoteSvc, SSHServer: remoteSvc, SSHKeys: sshKeySvc,
		Files: remoteSvc, Docker: remoteSvc, Web: remoteSvc, Deploy: deploySvc,
		Backups: backupsSvc, Databases: databaseSvc, Studio: studioSvc, DBEngines: remoteSvc,
		Cron: remoteSvc, Users: remoteSvc, Firewall: remoteSvc,
	})
	return &App{
		store:      st,
		accounts:   accounts.New(st.DB),
		ledger:     ledger.New(st.DB),
		categories: categories.New(st.DB),
		settings:   settingsSvc,
		servers:    serverSvc,
		databases:  databaseSvc,
		notes:      notes.New(st.DB),
		backups:    backupsSvc,
		budgets:    budgets.New(st.DB),
		bills:      bills.New(st.DB),
		goals:      goals.New(st.DB),
		loans:      loans.New(st.DB),
		tasks:      tasks.New(st.DB),
		remote:     remoteSvc,
		deploy:     deploySvc,
		sshKeys:    sshKeySvc,
		studio:     studioSvc,
		agent:      agentSvc,
		finsync:    finsyncSvc,
		notesSync:  notesSyncSvc,
		terminals:  map[string]*remote.PtySession{},
	}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	if err := a.ensureDefaults(ctx); err != nil {
		println("startup defaults:", err.Error())
	}
	if err := a.servers.MigrateSecrets(ctx); err != nil {
		println("server secret migration:", err.Error())
	}
	if err := a.sshKeys.MigrateSecrets(ctx); err != nil {
		println("ssh key secret migration:", err.Error())
	}
	if err := a.deploy.MigrateSecrets(ctx); err != nil {
		println("deploy secret migration:", err.Error())
	}
	if _, err := a.databases.MigrateSecrets(ctx); err != nil {
		println("database secret migration:", err.Error())
	}
	a.agent.SetStreamSink(func(event string, payload any) {
		runtime.EventsEmit(ctx, event, payload)
	})
	a.deploy.SetEventSink(func(event string, payload any) {
		runtime.EventsEmit(ctx, event, payload)
	})
	a.backups.SetEventSink(func(event string, payload any) {
		runtime.EventsEmit(ctx, event, payload)
	})
	a.backups.StartScheduler(ctx)
	if err := a.deploy.RecoverInterrupted(ctx); err != nil {
		println("deploy recovery:", err.Error())
	}
	if financeEnabled() {
		if err := a.finsync.MigrateSecrets(ctx); err != nil {
			println("finance secret migration:", err.Error())
		}
		a.finsync.Start(ctx)
	}
}

func (a *App) shutdown(ctx context.Context) {
	a.backups.StopScheduler()
	a.finsync.Stop()
	a.sshKeys.LockAll()
	a.closeTerminals()
	_ = a.store.Close()
}

func (a *App) ensureDefaults(ctx context.Context) error {
	if err := a.migrateSettings(ctx); err != nil {
		return err
	}

	list, err := a.accounts.List(ctx, true)
	if err != nil {
		return err
	}
	if len(list) == 0 {
		if _, err := a.accounts.Create(ctx, accounts.Input{
			Name: "নগদ", Type: string(accounts.Cash), SortOrder: 1,
		}); err != nil {
			return err
		}
	}

	defaults := map[string]string{
		"language":             "en",
		"numerals":             "latin",
		"theme":                "system",
		"brand_name":           defaultBrandName,
		"brand_icon":           "",
		"confirm_quit":         "true",
		"lock_timeout":         "15",
		"backup_enabled":       "true",
		"backup_keep":          "30",
		"backups_local_dir":    filepath.Join(filepath.Dir(a.store.Path), "backups"),
		"backups_notify":       "true",
		"backups_missed_mode":  "ask",
		"enabled_services":     encodeEnabledServices(defaultEnabledServices()),
		"services_initialized": "true",
		"onboarding_done":      "true",
	}
	if financeEnabled() {
		defaults["sync_enabled"] = "false"
		defaults["finance_storage"] = "local"
		defaults["google_sheet_name"] = defaultSheetName
	}
	for k, v := range defaults {
		if _, ok, err := a.settings.Get(ctx, k); err != nil {
			return err
		} else if !ok {
			if err := a.settings.Set(ctx, k, v); err != nil {
				return err
			}
		}
	}
	return nil
}

// migrateSettings upgrades legacy defaults without touching user choices.
// Old default brand names become Decora; a custom name such as "Test" is
// preserved. Existing google_sheet_name is preserved because it points at the
// user's real spreadsheet. The old finance-only enabled_services value was never
// exposed in the UI, so on first run with this build we enable Finance plus
// every service that already has data. That keeps existing Home pages,
// servers, databases and notes visible instead of hiding them.
func (a *App) migrateSettings(ctx context.Context) error {
	if value, ok, err := a.settings.Get(ctx, "brand_name"); err != nil {
		return err
	} else if ok && isLegacyDefaultBrand(value) {
		if err := a.settings.Set(ctx, "brand_name", defaultBrandName); err != nil {
			return err
		}
	}

	if _, ok, err := a.settings.Get(ctx, "services_initialized"); err != nil {
		return err
	} else if ok {
		return a.normalizeEnabledServices(ctx)
	}

	enabled := map[string]bool{}
	if financeEnabled() {
		enabled["finance"] = true
	}
	hadSavedServices := false
	if raw, ok, err := a.settings.Get(ctx, "enabled_services"); err != nil {
		return err
	} else if ok {
		hadSavedServices = true
		var list []string
		if json.Unmarshal([]byte(raw), &list) == nil {
			for _, id := range list {
				if validService(id) {
					enabled[id] = true
				}
			}
		}
	}
	if !hadSavedServices {
		raw, err := json.Marshal(defaultEnabledServices())
		if err != nil {
			return err
		}
		if err := a.settings.Set(ctx, "enabled_services", string(raw)); err != nil {
			return err
		}
		return a.settings.Set(ctx, "services_initialized", "true")
	}
	for _, id := range []string{"servers", "databases", "notes"} {
		used, err := a.serviceHasData(ctx, id)
		if err != nil {
			return err
		}
		if used {
			enabled[id] = true
		}
	}
	list := []string{}
	for _, id := range []string{"finance", "servers", "databases", "notes"} {
		if enabled[id] && validService(id) {
			list = append(list, id)
		}
	}
	if len(list) == 0 {
		list = defaultEnabledServices()
	}
	raw, err := json.Marshal(list)
	if err != nil {
		return err
	}
	if err := a.settings.Set(ctx, "enabled_services", string(raw)); err != nil {
		return err
	}
	if err := a.settings.Set(ctx, "services_initialized", "true"); err != nil {
		return err
	}
	return nil
}

// normalizeEnabledServices drops removed services and keeps only valid ones.
func (a *App) normalizeEnabledServices(ctx context.Context) error {
	raw, ok, err := a.settings.Get(ctx, "enabled_services")
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}
	var parsed []string
	if json.Unmarshal([]byte(raw), &parsed) != nil {
		return nil
	}
	set := map[string]bool{}
	for _, id := range parsed {
		if validService(id) {
			set[id] = true
		}
	}
	list := []string{}
	for _, id := range []string{"finance", "servers", "databases", "notes"} {
		if set[id] && validService(id) {
			list = append(list, id)
		}
	}
	if len(list) == 0 {
		list = defaultEnabledServices()
	}
	encoded, err := json.Marshal(list)
	if err != nil {
		return err
	}
	return a.settings.Set(ctx, "enabled_services", string(encoded))
}

func (a *App) normalizePublicServices(ctx context.Context) error {
	return a.normalizeEnabledServices(ctx)
}

func containsString(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}

// financeEnabled reports whether this build includes Finance. The personal
// edition (default) includes it; the public edition excludes it.
func financeEnabled() bool {
	return edition != "public"
}

func defaultEnabledServices() []string {
	if financeEnabled() {
		return []string{"finance", "servers", "databases", "notes"}
	}
	return []string{"servers", "databases", "notes"}
}

func encodeEnabledServices(list []string) string {
	raw, _ := json.Marshal(list)
	return string(raw)
}

// financeUnavailable is a silent no-op in the public build (Finance is omitted
// from the UI and service list; no banner or error message is shown).
func financeUnavailable() error {
	return nil
}

func validService(id string) bool {
	switch id {
	case "servers", "databases", "notes":
		return true
	case "finance":
		return financeEnabled()
	}
	return false
}

// isLegacyDefaultBrand reports whether a stored brand is one of the old default
// names, so it can be upgraded to Decora. Any custom brand is left untouched.
func isLegacyDefaultBrand(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "daystack", "amarhisab", "amar hisab":
		return true
	}
	return false
}

const (
	defaultBrandName = "Decora"
	defaultSheetName = "Decora Finance"
)

func (a *App) serviceHasData(ctx context.Context, id string) (bool, error) {
	var query string
	switch id {
	case "servers":
		query = `SELECT COUNT(*) FROM servers`
	case "databases":
		query = `SELECT COUNT(*) FROM databases`
	case "notes":
		query = `SELECT COUNT(*) FROM notes WHERE deleted_at IS NULL`
	default:
		return false, nil
	}
	var count int
	if err := a.store.DB.QueryRowContext(ctx, query).Scan(&count); err != nil {
		return false, err
	}
	return count > 0, nil
}

// GetVersion returns the build version injected with -ldflags "-X main.version=...".
func (a *App) GetVersion() string {
	return version
}

func (a *App) GetAccounts(includeArchived bool) ([]accounts.Account, error) {
	if !financeEnabled() {
		var zero []accounts.Account
		return zero, financeUnavailable()
	}
	return a.accounts.List(context.Background(), includeArchived)
}

func (a *App) GetAccountViews(includeArchived bool) ([]ledger.AccountView, error) {
	if !financeEnabled() {
		var zero []ledger.AccountView
		return zero, financeUnavailable()
	}
	ctx := context.Background()
	list, err := a.accounts.List(ctx, includeArchived)
	if err != nil {
		return nil, err
	}
	balances, err := a.ledger.Balances(ctx, "")
	if err != nil {
		return nil, err
	}
	out := make([]ledger.AccountView, 0, len(list))
	for _, acc := range list {
		out = append(out, ledger.AccountView{
			ID:             acc.ID,
			Name:           acc.Name,
			Type:           acc.Type,
			Provider:       acc.Provider,
			Identifier:     acc.Identifier,
			OpeningBalance: acc.OpeningBalance,
			SortOrder:      acc.SortOrder,
			IsArchived:     acc.IsArchived,
			Balance:        balances[acc.ID],
		})
	}
	return out, nil
}

func (a *App) CreateAccount(in accounts.Input) (accounts.Account, error) {
	if !financeEnabled() {
		var zero accounts.Account
		return zero, financeUnavailable()
	}
	return a.accounts.Create(context.Background(), in)
}

func (a *App) UpdateAccount(id string, in accounts.Input) (accounts.Account, error) {
	if !financeEnabled() {
		var zero accounts.Account
		return zero, financeUnavailable()
	}
	return a.accounts.Update(context.Background(), id, in)
}

func (a *App) SetAccountArchived(id string, archived bool) error {
	if !financeEnabled() {
		return financeUnavailable()
	}
	return a.accounts.SetArchived(context.Background(), id, archived)
}

func (a *App) DeleteAccount(id string) error {
	if !financeEnabled() {
		return financeUnavailable()
	}
	return a.accounts.Delete(context.Background(), id)
}

func (a *App) GetCategories(kind string) ([]categories.Category, error) {
	if !financeEnabled() {
		var zero []categories.Category
		return zero, financeUnavailable()
	}
	return a.categories.List(context.Background(), kind)
}

func (a *App) CreateCategory(in categories.Input) (categories.Category, error) {
	if !financeEnabled() {
		var zero categories.Category
		return zero, financeUnavailable()
	}
	return a.categories.Create(context.Background(), in)
}

func (a *App) DeleteCategory(id string) error {
	if !financeEnabled() {
		return financeUnavailable()
	}
	return a.categories.Delete(context.Background(), id)
}

func (a *App) ArchiveCategory(id string) error {
	if !financeEnabled() {
		return financeUnavailable()
	}
	return a.categories.SetArchived(context.Background(), id, true)
}

func (a *App) CreateTransaction(in ledger.Input) (ledger.Transaction, error) {
	if !financeEnabled() {
		var zero ledger.Transaction
		return zero, financeUnavailable()
	}
	return a.ledger.Create(context.Background(), in)
}

func (a *App) UpdateTransaction(id string, in ledger.Input) (ledger.Transaction, error) {
	if !financeEnabled() {
		var zero ledger.Transaction
		return zero, financeUnavailable()
	}
	return a.ledger.Update(context.Background(), id, in)
}

func (a *App) DeleteTransaction(id string) error {
	if !financeEnabled() {
		return financeUnavailable()
	}
	return a.ledger.Delete(context.Background(), id)
}

func (a *App) DeleteTransactions(ids []string) error {
	if !financeEnabled() {
		return financeUnavailable()
	}
	return a.ledger.DeleteMany(context.Background(), ids)
}

func (a *App) RestoreTransaction(id string) error {
	if !financeEnabled() {
		return financeUnavailable()
	}
	return a.ledger.Restore(context.Background(), id)
}

func (a *App) RestoreTransactions(ids []string) error {
	if !financeEnabled() {
		return financeUnavailable()
	}
	return a.ledger.RestoreMany(context.Background(), ids)
}

func (a *App) PurgeTransaction(id string) error {
	if !financeEnabled() {
		return financeUnavailable()
	}
	return a.ledger.Purge(context.Background(), id)
}

func (a *App) PurgeTransactions(ids []string) error {
	if !financeEnabled() {
		return financeUnavailable()
	}
	return a.ledger.PurgeMany(context.Background(), ids)
}

func (a *App) GetTransactions(f ledger.Filter) ([]ledger.Transaction, error) {
	if !financeEnabled() {
		var zero []ledger.Transaction
		return zero, financeUnavailable()
	}
	return a.ledger.List(context.Background(), f)
}

func (a *App) GetDashboard() (ledger.Dashboard, error) {
	if !financeEnabled() {
		var zero ledger.Dashboard
		return zero, financeUnavailable()
	}
	return a.ledger.Dashboard(context.Background())
}

// FinanceDashboard returns period-scoped income, expense, savings, and an
// account overview. Period is today, month or all; Month is YYYY-MM.
func (a *App) FinanceDashboard(q ledger.DashboardQuery) (ledger.PeriodDashboard, error) {
	if !financeEnabled() {
		var zero ledger.PeriodDashboard
		return zero, financeUnavailable()
	}
	return a.ledger.DashboardFor(context.Background(), q)
}

// FinanceToday returns today's date in Asia/Dhaka as YYYY-MM-DD.
func (a *App) FinanceToday() string {
	if !financeEnabled() {
		return ""
	}
	return ledger.Today()
}

func (a *App) GetCashFlow(months int) ([]ledger.CashFlowPoint, error) {
	if !financeEnabled() {
		var zero []ledger.CashFlowPoint
		return zero, financeUnavailable()
	}
	return a.ledger.CashFlow(context.Background(), months)
}

func (a *App) GetMonthlySummary(year, month int) (ledger.Summary, error) {
	if !financeEnabled() {
		var zero ledger.Summary
		return zero, financeUnavailable()
	}
	return a.ledger.MonthlySummary(context.Background(), year, time.Month(month))
}

func (a *App) GetAccountSummary(year, month int) ([]ledger.AccountSummary, error) {
	if !financeEnabled() {
		var zero []ledger.AccountSummary
		return zero, financeUnavailable()
	}
	return a.ledger.AccountSummary(context.Background(), year, time.Month(month))
}

func (a *App) GetSettings() (map[string]string, error) {
	out, err := a.settings.All(context.Background())
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (a *App) SetSetting(key, value string) error {
	return a.settings.Set(context.Background(), key, value)
}

// ---- Servers ----

func (a *App) GetServers() ([]servers.Server, error) {
	return a.servers.List(context.Background())
}

func (a *App) CreateServer(in servers.Input) (servers.Server, error) {
	return a.servers.Create(context.Background(), in)
}

func (a *App) UpdateServer(id string, in servers.Input) (servers.Server, error) {
	return a.servers.Update(context.Background(), id, in)
}

func (a *App) DeleteServer(id string) error {
	return a.servers.Delete(context.Background(), id)
}

func (a *App) ReorderServers(ids []string) error {
	return a.servers.Reorder(context.Background(), ids)
}

func (a *App) ResetHostKey(id string) error {
	return a.servers.ClearHostKey(context.Background(), id)
}

// ---- SSH keys ----

func (a *App) GetSshKeys() ([]sshkeys.Key, error) {
	return a.sshKeys.List(context.Background())
}

func (a *App) GetSshKey(id string) (sshkeys.Key, error) {
	return a.sshKeys.Get(context.Background(), id)
}

func (a *App) CreateSshKey(in sshkeys.CreateInput) (sshkeys.Key, error) {
	return a.sshKeys.Create(context.Background(), in)
}

func (a *App) ImportSshKey(in sshkeys.ImportInput) (sshkeys.Key, error) {
	return a.sshKeys.ImportPrivate(context.Background(), in)
}

func (a *App) ImportSshPublicKey(in sshkeys.PublicInput) (sshkeys.Key, error) {
	return a.sshKeys.ImportPublic(context.Background(), in)
}

func (a *App) RenameSshKey(id, name, comment string) (sshkeys.Key, error) {
	return a.sshKeys.Rename(context.Background(), id, name, comment)
}

func (a *App) DeleteSshKey(id string) error {
	return a.sshKeys.Delete(context.Background(), id)
}

func (a *App) RevealSshKey(id string) (string, error) {
	return a.sshKeys.RevealPrivate(context.Background(), id)
}

func (a *App) UnlockSshKey(id, passphrase string) error {
	return a.sshKeys.Unlock(context.Background(), id, passphrase)
}

func (a *App) LockSshKey(id string) {
	a.sshKeys.Lock(id)
}

func (a *App) InstallSshKey(keyID, serverID, remoteUser string) (sshkeys.InstallResult, error) {
	return a.sshKeys.Install(context.Background(), keyID, serverID, remoteUser)
}

func (a *App) RemoveSshKeyInstall(keyID, serverID, remoteUser string) (sshkeys.InstallResult, error) {
	return a.sshKeys.Remove(context.Background(), keyID, serverID, remoteUser)
}

// InstallSshKeyBulk installs one key on many servers and emits a progress
// event per target. One failing server never stops the rest.
func (a *App) InstallSshKeyBulk(keyID string, targets []sshkeys.Target) ([]sshkeys.InstallResult, error) {
	out := make([]sshkeys.InstallResult, 0, len(targets))
	for i, target := range targets {
		result, err := a.sshKeys.Install(context.Background(), keyID, target.ServerID, target.RemoteUser)
		if err != nil {
			result = sshkeys.InstallResult{
				ServerID:   target.ServerID,
				RemoteUser: target.RemoteUser,
				Error:      err.Error(),
			}
		}
		out = append(out, result)
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, "sshkeys:install", map[string]any{
				"keyId":  keyID,
				"index":  i + 1,
				"total":  len(targets),
				"result": result,
			})
		}
	}
	return out, nil
}

// PickSshKeyFile opens the native file picker and returns the file contents.
// The private key stays in the app process; it is never logged.
func (a *App) PickSshKeyFile() (string, error) {
	options := runtime.OpenDialogOptions{Title: "Choose a private key file"}
	if dir := sshkeys.DefaultSSHDir(); dir != "" {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			options.DefaultDirectory = dir
		}
	}
	file, err := runtime.OpenFileDialog(a.ctx, options)
	if err != nil || file == "" {
		return "", err
	}
	return sshkeys.ReadLocal(file)
}

// PickSshKeyFolder lets the user pick a folder that contains SSH key files.
func (a *App) PickSshKeyFolder() (string, error) {
	options := runtime.OpenDialogOptions{Title: "Choose a folder with SSH keys"}
	if dir := sshkeys.DefaultSSHDir(); dir != "" {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			options.DefaultDirectory = dir
		}
	}
	return runtime.OpenDirectoryDialog(a.ctx, options)
}

// ListLocalSshKeys scans a local folder for SSH keys. An empty folder scans
// the user's ~/.ssh directory.
func (a *App) ListLocalSshKeys(folder string) ([]sshkeys.LocalKey, error) {
	return sshkeys.ListLocal(folder)
}

// ReadLocalSshKey reads a key file selected from the local key list.
func (a *App) ReadLocalSshKey(path string) (string, error) {
	return sshkeys.ReadLocal(path)
}

// GetSshKeySources lists the remote SSH folders configured per user.
func (a *App) GetSshKeySources(serverID string) ([]sshkeys.KeySource, error) {
	return a.sshKeys.ListSources(context.Background(), serverID)
}

// SaveSshKeySource stores the SSH key source folder for one server user.
func (a *App) SaveSshKeySource(serverID, username, folder string) (sshkeys.KeySource, error) {
	return a.sshKeys.SaveSource(context.Background(), serverID, username, folder)
}

// ListServerSshKeys scans a folder on the remote server for SSH keys. When
// folder is empty, the user's default SSH folder is used.
func (a *App) ListServerSshKeys(serverID, username, folder string) ([]remote.RemoteSSHKey, error) {
	folder = strings.TrimSpace(folder)
	if folder == "" {
		username = strings.TrimSpace(username)
		if username == "" {
			return nil, fmt.Errorf("enter a server username")
		}
		if username == "root" {
			folder = "/root/.ssh"
		} else {
			folder = "/home/" + username + "/.ssh"
		}
	}
	return a.remote.ListSSHKeys(context.Background(), serverID, folder)
}

// ReadServerSshKey reads one key file from the remote server.
func (a *App) ReadServerSshKey(serverID, path string) (string, error) {
	return a.remote.ReadSSHKey(context.Background(), serverID, path)
}

// ExportSshPublicKey saves a .pub file for the key.
func (a *App) ExportSshPublicKey(id string) (string, error) {
	key, err := a.sshKeys.Get(context.Background(), id)
	if err != nil {
		return "", err
	}
	target, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "Save public key",
		DefaultFilename: keyFileBase(key.Name) + ".pub",
	})
	if err != nil || target == "" {
		return "", err
	}
	if err := os.WriteFile(target, []byte(strings.TrimSpace(key.PublicKey)+"\n"), 0o644); err != nil {
		return "", err
	}
	return target, nil
}

func keyFileBase(name string) string {
	base := strings.NewReplacer(" ", "-", "/", "-", "\\", "-", ":", "-").Replace(strings.TrimSpace(name))
	if base == "" {
		return "ssh-key"
	}
	return base
}

func (a *App) ServerTest(id string) (string, error) {
	result, err := a.remote.Exec(context.Background(), id, `echo connected; uname -a`)
	if err != nil {
		return "", err
	}
	if result.ExitCode != 0 {
		return result.Output, fmt.Errorf("command exited with %d", result.ExitCode)
	}
	return strings.TrimSpace(result.Output), nil
}

// TestServerConnection dials with unsaved form details, without storing them.
func (a *App) TestServerConnection(in servers.Input, existingID string) (remote.TestResult, error) {
	return a.remote.Test(context.Background(), in, existingID)
}

func (a *App) ServerProbe(id string) (remote.Probe, error) {
	return a.remote.Probe(context.Background(), id)
}

func (a *App) ServerOverview(id string) (remote.Overview, error) {
	return a.remote.Overview(context.Background(), id)
}

func (a *App) LocalOverview() (remote.Overview, error) {
	return a.remote.LocalOverview()
}

func (a *App) ServerStorageDetail(serverID, mount, path string) (remote.StorageDetail, error) {
	return a.remote.StorageDetail(context.Background(), serverID, mount, path)
}

func (a *App) ServerStorageDelete(serverID, mount string, paths []string) (remote.StorageDeleteResult, error) {
	return a.remote.StorageDelete(context.Background(), serverID, mount, paths)
}

func (a *App) ServerHealthDetail(serverID string) (remote.HealthDetail, error) {
	return a.remote.HealthDetail(context.Background(), serverID)
}

func (a *App) ServerSection(id, section string) (string, error) {
	return a.remote.Section(context.Background(), id, section)
}

func (a *App) ServerExec(id, command string) (remote.TerminalResult, error) {
	return a.remote.Exec(context.Background(), id, command)
}

func (a *App) QuickActionsStatus(serverID string) (remote.QuickActionsStatus, error) {
	return a.remote.QuickActionsStatus(context.Background(), serverID)
}

func (a *App) QuickAction(serverID, action string, params map[string]string) (remote.QuickActionResult, error) {
	return a.remote.QuickAction(context.Background(), serverID, action, params)
}

func (a *App) DockerStatus(serverID string) (remote.DockerStatus, error) {
	return a.remote.DockerStatus(context.Background(), serverID)
}

func (a *App) DockerApps() ([]remote.DockerApp, error) {
	return remote.DockerApps(), nil
}

func (a *App) DockerAction(serverID string, in remote.DockerActionInput) (remote.SystemActionResult, error) {
	return a.remote.DockerAction(context.Background(), serverID, in)
}

func (a *App) FirewallStatus(serverID string) (remote.FirewallStatus, error) {
	return a.remote.FirewallStatus(context.Background(), serverID)
}

func (a *App) FirewallAction(serverID string, in remote.FirewallActionInput) (remote.SystemActionResult, error) {
	return a.remote.FirewallAction(context.Background(), serverID, in)
}

func (a *App) WebServerStatus(serverID string) (remote.WebServerStatus, error) {
	return a.remote.WebServerStatus(context.Background(), serverID)
}

func (a *App) WebServerAction(serverID, action, name string) (remote.WebServerActionResult, error) {
	return a.remote.WebServerAction(context.Background(), serverID, action, name)
}

func (a *App) WebServerConfigure(serverID string, input remote.WebServerConfigureInput) (remote.WebServerActionResult, error) {
	return a.remote.WebServerConfigure(context.Background(), serverID, input)
}

func (a *App) WebServerLogs(serverID, name, kind string) (string, error) {
	return a.remote.WebServerLogs(context.Background(), serverID, name, kind)
}

func (a *App) AddWebServerSite(serverID string, in remote.WebServerAddSiteInput) (remote.WebServerActionResult, error) {
	return a.remote.AddWebServerSite(context.Background(), serverID, in)
}

func (a *App) UpdateWebServerSite(serverID, name string, in remote.WebServerAddSiteInput) (remote.WebServerActionResult, error) {
	return a.remote.UpdateWebServerSite(context.Background(), serverID, name, in)
}

func (a *App) DeleteWebServerSite(serverID, name string) (remote.WebServerActionResult, error) {
	return a.remote.DeleteWebServerSite(context.Background(), serverID, name)
}

func (a *App) WebServerSitePreview(in remote.WebServerAddSiteInput) (string, error) {
	return a.remote.PreviewWebServerSite(in)
}

// ---- System databases ----

func (a *App) DatabasesStatus(serverID, engine string) (remote.DatabasesStatus, error) {
	return a.remote.DatabasesStatus(context.Background(), serverID, engine)
}

func (a *App) DatabaseAction(serverID, engine, action string) (remote.SystemActionResult, error) {
	return a.remote.DatabaseAction(context.Background(), serverID, engine, action)
}

func (a *App) DatabaseConsole(serverID, engine, database, statement string) (remote.SystemActionResult, error) {
	return a.remote.DatabaseConsole(context.Background(), serverID, engine, database, statement)
}

func (a *App) DatabaseLogs(serverID, engine string) (string, error) {
	return a.remote.DatabaseLogs(context.Background(), serverID, engine)
}

func (a *App) DatabaseUserGrants(serverID, engine, user string) (string, error) {
	return a.remote.DatabaseUserGrants(context.Background(), serverID, engine, user)
}

func (a *App) ReadSystemFile(serverID, path string) (string, error) {
	return a.remote.ReadSystemFile(context.Background(), serverID, path)
}

func (a *App) CreateSystemDatabase(serverID string, in remote.CreateDatabaseInput) (remote.SystemActionResult, error) {
	return a.remote.CreateDatabase(context.Background(), serverID, in)
}

func (a *App) DeleteSystemDatabase(serverID, engine, name string) (remote.SystemActionResult, error) {
	return a.remote.DeleteDatabase(context.Background(), serverID, engine, name)
}

func (a *App) CreateDatabaseUser(serverID string, in remote.CreateDatabaseUserInput) (remote.SystemActionResult, error) {
	return a.remote.CreateDatabaseUser(context.Background(), serverID, in)
}

func (a *App) DeleteDatabaseUser(serverID, engine, name string) (remote.SystemActionResult, error) {
	return a.remote.DeleteDatabaseUser(context.Background(), serverID, engine, name)
}

func (a *App) SetDatabaseUserPassword(serverID, engine, user, password string) (remote.SystemActionResult, error) {
	return a.remote.SetDatabaseUserPassword(context.Background(), serverID, engine, user, password)
}

func (a *App) RenameDatabaseUser(serverID, engine, user, newName string) (remote.SystemActionResult, error) {
	return a.remote.RenameDatabaseUser(context.Background(), serverID, engine, user, newName)
}

func (a *App) GrantDatabaseUser(serverID string, in remote.GrantDatabaseInput) (remote.SystemActionResult, error) {
	return a.remote.GrantDatabaseUser(context.Background(), serverID, in)
}

func (a *App) CreateDatabaseAndUser(serverID string, in remote.CreateDatabaseAndUserInput) (remote.SystemActionResult, error) {
	return a.remote.CreateDatabaseAndUser(context.Background(), serverID, in)
}

// ---- Runtimes ----

func (a *App) RuntimesStatus(serverID string) (remote.RuntimesStatus, error) {
	return a.remote.RuntimesStatus(context.Background(), serverID)
}

func (a *App) AvailableRuntimeVersions(runtime string) ([]remote.RuntimeVersionOption, error) {
	return a.remote.AvailableRuntimeVersions(runtime)
}

func (a *App) InstallRuntimeVersion(serverID string, in remote.InstallRuntimeInput) (remote.SystemActionResult, error) {
	return a.remote.InstallRuntimeVersion(context.Background(), serverID, in)
}

func (a *App) SetRuntimeDefault(serverID, runtime, version string) (remote.SystemActionResult, error) {
	return a.remote.SetRuntimeDefault(context.Background(), serverID, runtime, version)
}

func (a *App) UninstallRuntimeVersion(serverID, runtime, version string) (remote.SystemActionResult, error) {
	return a.remote.UninstallRuntimeVersion(context.Background(), serverID, runtime, version)
}

func (a *App) InstallNvm(serverID, user string) (remote.SystemActionResult, error) {
	return a.remote.InstallNvm(context.Background(), serverID, user)
}

// ---- Cron ----

func (a *App) CronStatus(serverID, user string) (remote.CronStatus, error) {
	return a.remote.CronStatus(context.Background(), serverID, user)
}

func (a *App) AddCronJob(serverID, user string, in remote.CronJobInput) (remote.SystemActionResult, error) {
	return a.remote.AddCronJob(context.Background(), serverID, user, in)
}

func (a *App) AddCronVariable(serverID, user, name, value string) (remote.SystemActionResult, error) {
	return a.remote.AddCronVariable(context.Background(), serverID, user, name, value)
}

func (a *App) DeleteCronJob(serverID, user string, line, commentLine int) (remote.SystemActionResult, error) {
	return a.remote.DeleteCronJob(context.Background(), serverID, user, line, commentLine)
}

func (a *App) SaveCronRaw(serverID, user, raw string) (remote.SystemActionResult, error) {
	return a.remote.SaveCronRaw(context.Background(), serverID, user, raw)
}

func (a *App) CronLogs(serverID string) (string, error) {
	return a.remote.CronLogs(context.Background(), serverID)
}

// ---- Processes & services ----

func (a *App) ProcessesStatus(serverID string) (remote.ProcessesStatus, error) {
	return a.remote.ProcessesStatus(context.Background(), serverID)
}

func (a *App) ProcessAction(serverID string, pid int, action string) (remote.SystemActionResult, error) {
	return a.remote.ProcessAction(context.Background(), serverID, pid, action)
}

func (a *App) ProcessDetails(serverID string, pid int) (string, error) {
	return a.remote.ProcessDetails(context.Background(), serverID, pid)
}

func (a *App) ServicesStatus(serverID string) (remote.ServicesStatus, error) {
	return a.remote.ServicesStatus(context.Background(), serverID)
}

func (a *App) ServiceAction(serverID, name, action string) (remote.SystemActionResult, error) {
	return a.remote.ServiceAction(context.Background(), serverID, name, action)
}

func (a *App) ListeningPorts(serverID string) ([]remote.ListeningPortInfo, error) {
	return a.remote.ListeningPorts(context.Background(), serverID)
}

// ---- PM2 ----

func (a *App) Pm2Status(serverID string) (remote.Pm2Status, error) {
	return a.remote.Pm2Status(context.Background(), serverID)
}

func (a *App) Pm2Action(serverID string, in remote.Pm2ActionInput) (remote.SystemActionResult, error) {
	return a.remote.Pm2Action(context.Background(), serverID, in)
}

// ---- Users & groups ----

func (a *App) UserFolderPermissions(serverID, user string) (remote.UserFolderPermissions, error) {
	return a.remote.UserFolderPermissions(context.Background(), serverID, user)
}

func (a *App) ApplyUserFolderPermission(serverID, user, folder, access string, revoke, confirm bool) (remote.FolderPermissionResult, error) {
	return a.remote.ApplyUserFolderPermission(context.Background(), serverID, user, folder, access, revoke, confirm)
}

func (a *App) UsersStatus(serverID string) (remote.UsersStatus, error) {
	return a.remote.UsersStatus(context.Background(), serverID)
}

func (a *App) SudoRules(serverID string) (string, error) {
	return a.remote.SudoRules(context.Background(), serverID)
}

func (a *App) UserSessions(serverID string) ([]remote.SessionInfo, error) {
	return a.remote.UserSessions(context.Background(), serverID)
}

func (a *App) CreateUser(serverID string, in remote.CreateUserInput) (remote.SystemActionResult, error) {
	return a.remote.CreateUser(context.Background(), serverID, in)
}

func (a *App) UpdateUser(serverID string, in remote.UpdateUserInput) (remote.SystemActionResult, error) {
	return a.remote.UpdateUser(context.Background(), serverID, in)
}

func (a *App) DeleteUser(serverID, name string, removeHome bool) (remote.SystemActionResult, error) {
	return a.remote.DeleteUser(context.Background(), serverID, name, removeHome)
}

func (a *App) SetUserPassword(serverID, name, password string) (remote.SystemActionResult, error) {
	return a.remote.SetUserPassword(context.Background(), serverID, name, password)
}

func (a *App) SetUserLocked(serverID, name string, locked bool) (remote.SystemActionResult, error) {
	return a.remote.SetUserLocked(context.Background(), serverID, name, locked)
}

func (a *App) CreateGroup(serverID string, in remote.CreateGroupInput) (remote.SystemActionResult, error) {
	return a.remote.CreateGroup(context.Background(), serverID, in)
}

func (a *App) DeleteGroup(serverID, name string) (remote.SystemActionResult, error) {
	return a.remote.DeleteGroup(context.Background(), serverID, name)
}

// ---- Notes Google Drive sync ----

func (a *App) NotesSyncStatus() (notessync.Status, error) {
	if a.notesSync == nil {
		return notessync.Status{}, nil
	}
	return a.notesSync.Status(context.Background())
}

func (a *App) NotesSyncConfigure(clientID, clientSecret, folderName string) (notessync.Status, error) {
	if a.notesSync == nil {
		return notessync.Status{}, nil
	}
	return a.notesSync.Configure(context.Background(), clientID, clientSecret, folderName)
}

func (a *App) NotesSyncConnect() (notessync.Status, error) {
	if a.notesSync == nil {
		return notessync.Status{}, nil
	}
	return a.notesSync.Connect(context.Background())
}

func (a *App) NotesSyncDisconnect() (notessync.Status, error) {
	if a.notesSync == nil {
		return notessync.Status{}, nil
	}
	return a.notesSync.Disconnect(context.Background())
}

func (a *App) NotesSyncNow() (notessync.Status, error) {
	if a.notesSync == nil {
		return notessync.Status{}, nil
	}
	return a.notesSync.SyncNow(context.Background())
}

func (a *App) NotesSyncTestConnection() (string, error) {
	if a.notesSync == nil {
		return "", nil
	}
	return a.notesSync.TestConnection(context.Background())
}

// ---- Finance storage (Google Sheets) ----

func (a *App) FinanceStatus() (finsync.Status, error) {
	if !financeEnabled() {
		var zero finsync.Status
		return zero, financeUnavailable()
	}
	return a.finsync.Status(context.Background())
}

func (a *App) FinanceConfigure(clientID, clientSecret, sheetName string) (finsync.Status, error) {
	if !financeEnabled() {
		var zero finsync.Status
		return zero, financeUnavailable()
	}
	return a.finsync.Configure(context.Background(), clientID, clientSecret, sheetName)
}

func (a *App) FinanceConnect() (finsync.Status, error) {
	if !financeEnabled() {
		var zero finsync.Status
		return zero, financeUnavailable()
	}
	return a.finsync.Connect(context.Background())
}

func (a *App) FinanceDisconnect() (finsync.Status, error) {
	if !financeEnabled() {
		var zero finsync.Status
		return zero, financeUnavailable()
	}
	return a.finsync.DisconnectGoogle(context.Background())
}

func (a *App) FinanceTestConnection() (string, error) {
	if !financeEnabled() {
		var zero string
		return zero, financeUnavailable()
	}
	return a.finsync.TestConnection(context.Background())
}

func (a *App) FinanceSyncNow() (finsync.Status, error) {
	if !financeEnabled() {
		var zero finsync.Status
		return zero, financeUnavailable()
	}
	return a.finsync.RunOnce(context.Background())
}

func (a *App) FinanceSetStorage(mode string) (finsync.Status, error) {
	if !financeEnabled() {
		var zero finsync.Status
		return zero, financeUnavailable()
	}
	return a.finsync.SetStorage(context.Background(), mode)
}

func (a *App) FinanceSyncLog() ([]finsync.LogEntry, error) {
	if !financeEnabled() {
		var zero []finsync.LogEntry
		return zero, financeUnavailable()
	}
	return a.finsync.Log(context.Background())
}

type terminalDataEvent struct {
	SessionID string `json:"sessionId"`
	Data      string `json:"data"`
}

type terminalExitEvent struct {
	SessionID string `json:"sessionId"`
	Code      int    `json:"code"`
	Error     string `json:"error,omitempty"`
}

// OpenTerminal starts a real PTY shell. An empty serverID opens a local shell.
func (a *App) OpenTerminal(sessionID, serverID string, cols, rows int) error {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return fmt.Errorf("missing terminal session id")
	}
	handlers := remote.TerminalHandlers{
		Data: func(data []byte) {
			if a.ctx == nil || len(data) == 0 {
				return
			}
			runtime.EventsEmit(a.ctx, "terminal:data", terminalDataEvent{
				SessionID: sessionID,
				Data:      base64.StdEncoding.EncodeToString(data),
			})
		},
		Exit: func(code int, message string) {
			a.termMu.Lock()
			delete(a.terminals, sessionID)
			a.termMu.Unlock()
			if a.ctx == nil {
				return
			}
			runtime.EventsEmit(a.ctx, "terminal:exit", terminalExitEvent{
				SessionID: sessionID,
				Code:      code,
				Error:     message,
			})
		},
	}

	var (
		terminal *remote.PtySession
		err      error
	)
	if strings.TrimSpace(serverID) == "" {
		terminal, err = a.remote.OpenLocalTerminal(cols, rows, handlers)
	} else {
		terminal, err = a.remote.OpenSSHTerminal(context.Background(), serverID, cols, rows, handlers)
	}
	if err != nil {
		return err
	}

	a.termMu.Lock()
	a.terminals[sessionID] = terminal
	a.termMu.Unlock()
	return nil
}

func (a *App) TerminalWrite(sessionID, data string) error {
	terminal := a.terminalSession(sessionID)
	if terminal == nil {
		return fmt.Errorf("terminal session not found")
	}
	return terminal.Write([]byte(data))
}

func (a *App) TerminalResize(sessionID string, cols, rows int) error {
	terminal := a.terminalSession(sessionID)
	if terminal == nil {
		return fmt.Errorf("terminal session not found")
	}
	return terminal.Resize(cols, rows)
}

func (a *App) TerminalClose(sessionID string) error {
	a.termMu.Lock()
	terminal := a.terminals[sessionID]
	delete(a.terminals, sessionID)
	a.termMu.Unlock()
	if terminal == nil {
		return nil
	}
	return terminal.Close()
}

func (a *App) terminalSession(sessionID string) *remote.PtySession {
	a.termMu.Lock()
	defer a.termMu.Unlock()
	return a.terminals[sessionID]
}

func (a *App) closeTerminals() {
	a.termMu.Lock()
	terminals := a.terminals
	a.terminals = map[string]*remote.PtySession{}
	a.termMu.Unlock()
	for _, terminal := range terminals {
		_ = terminal.Close()
	}
}

func (a *App) ServerFiles(id, dir string) ([]remote.FileEntry, error) {
	return a.remote.Files(context.Background(), id, dir)
}

func (a *App) ServerReadFile(id, file string) (string, error) {
	return a.remote.ReadFile(context.Background(), id, file)
}

func (a *App) ServerWriteFile(id, file, content string) error {
	return a.remote.WriteFile(context.Background(), id, file, content)
}

func (a *App) CreateServerFolder(id, dir, name string) (string, error) {
	return a.remote.CreateFolder(context.Background(), id, dir, name)
}

func (a *App) CreateServerFile(id, dir, name string) (string, error) {
	return a.remote.CreateFile(context.Background(), id, dir, name)
}

func (a *App) RenameServerFile(id, oldPath, newPath string) error {
	return a.remote.RenameFile(context.Background(), id, oldPath, newPath)
}

func (a *App) DeleteServerFile(id, path string) error {
	return a.remote.DeleteFile(context.Background(), id, path)
}

func (a *App) ChmodServerFile(id, path, mode string) error {
	return a.remote.ChmodFile(context.Background(), id, path, mode)
}

func (a *App) CopyServerFile(id, source, destDir string) (string, error) {
	return a.remote.CopyFile(context.Background(), id, source, destDir)
}

func (a *App) MoveServerFile(id, source, destDir string) (string, error) {
	return a.remote.MoveFile(context.Background(), id, source, destDir)
}

func (a *App) UploadServerFolder(id, dir string) (string, error) {
	folder, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "Choose a folder to upload"})
	if err != nil || folder == "" {
		return "", err
	}
	return a.remote.UploadFolder(context.Background(), id, dir, folder)
}

func (a *App) UploadServerFile(id, dir string) (string, error) {
	file, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: "Choose a file to upload"})
	if err != nil || file == "" {
		return "", err
	}
	info, err := os.Stat(file)
	if err != nil {
		return "", err
	}
	if info.Size() > 50*1024*1024 {
		return "", fmt.Errorf("file is larger than 50 MB")
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	return a.remote.UploadFile(context.Background(), id, dir, filepath.Base(file), data)
}

func (a *App) DownloadServerFile(id, file string) (string, error) {
	data, err := a.remote.DownloadFile(context.Background(), id, file)
	if err != nil {
		return "", err
	}
	target, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "Save file",
		DefaultFilename: filepath.Base(file),
	})
	if err != nil || target == "" {
		return "", err
	}
	if err := os.WriteFile(target, data, 0o600); err != nil {
		return "", err
	}
	return target, nil
}

// ---- Databases ----

func (a *App) GetDatabases() ([]databases.Database, error) {
	return a.databases.List(context.Background())
}

func (a *App) CreateDatabase(in databases.Input) (databases.Database, error) {
	return a.databases.Create(context.Background(), in)
}

func (a *App) UpdateDatabase(id string, in databases.Input) (databases.Database, error) {
	return a.databases.Update(context.Background(), id, in)
}

func (a *App) DeleteDatabase(id string) error {
	return a.databases.Delete(context.Background(), id)
}

func (a *App) GetDatabaseInfo(id string) (dbstudio.Info, error) {
	return a.studio.Info(context.Background(), id)
}

func (a *App) GetDatabaseSchemas(id, database string) ([]string, error) {
	return a.studio.Schemas(context.Background(), id, database)
}

func (a *App) GetDatabaseTables(id, database, schema string) ([]dbstudio.TableInfo, error) {
	return a.studio.Tables(context.Background(), id, database, schema)
}

func (a *App) RunDatabaseQuery(id, database, schema, statement string) (dbstudio.QueryResult, error) {
	return a.studio.Query(context.Background(), id, database, schema, statement)
}

func (a *App) GetDatabaseTableData(id, database, schema, table string, limit int) (dbstudio.QueryResult, error) {
	return a.studio.TableData(context.Background(), id, database, schema, table, limit)
}

func (a *App) GetDatabaseTablePage(id, database, schema, table string, limit, offset int) (dbstudio.QueryResult, error) {
	return a.studio.TablePage(context.Background(), id, database, schema, table, limit, offset)
}

func (a *App) GetDatabaseTableSchema(id, database, schema, table string) (dbstudio.TableSchema, error) {
	return a.studio.TableSchema(context.Background(), id, database, schema, table)
}

func (a *App) UpdateDatabaseRow(id, database string, in dbstudio.RowUpdateInput) (dbstudio.WriteResult, error) {
	return a.studio.UpdateRow(context.Background(), id, database, in)
}

func (a *App) InsertDatabaseRow(id, database string, in dbstudio.RowInsertInput) (dbstudio.WriteResult, error) {
	return a.studio.InsertRow(context.Background(), id, database, in)
}

func (a *App) TestDatabaseConnection(id string) (dbstudio.TestResult, error) {
	return a.studio.TestConnection(context.Background(), id)
}

func (a *App) TestDatabaseDraft(id string, in databases.Input) (dbstudio.TestResult, error) {
	return a.studio.TestDraft(context.Background(), id, in)
}

func (a *App) ExportDatabaseCSV(id, database, schema, table string) (string, error) {
	return a.studio.ExportCSV(context.Background(), id, database, schema, table)
}

func (a *App) ImportDatabaseCSV(id, database, schema, table, content string) (int, error) {
	return a.studio.ImportCSV(context.Background(), id, database, schema, table, content)
}

func (a *App) CreateDatabaseTable(id, database, schema, name string, columns []dbstudio.ColumnInput) error {
	return a.studio.CreateTable(context.Background(), id, database, schema, name, columns)
}

func (a *App) GetDatabaseRoles(id, database string) ([]string, error) {
	return a.studio.Roles(context.Background(), id, database)
}

// ---- Notes ----

func (a *App) GetNotes() ([]notes.Meta, error) {
	return a.notes.List(context.Background())
}

func (a *App) GetNote(id string) (notes.Note, error) {
	return a.notes.Get(context.Background(), id)
}

func (a *App) CreateNote(title, content, icon string) (notes.Note, error) {
	return a.notes.Create(context.Background(), title, content, icon)
}

func (a *App) UpdateNote(id, title, content, icon string) (notes.Note, error) {
	return a.notes.Update(context.Background(), id, title, content, icon)
}

func (a *App) DeleteNote(id string) error {
	return a.notes.Delete(context.Background(), id)
}

func (a *App) CreateNoteIn(folderID, title, content, icon string) (notes.Note, error) {
	return a.notes.CreateIn(context.Background(), folderID, title, content, icon)
}

func (a *App) MoveNote(id, folderID string) error {
	return a.notes.MoveNote(context.Background(), id, folderID)
}

func (a *App) SearchNotes(query string) ([]notes.SearchResult, error) {
	return a.notes.Search(context.Background(), query)
}

func (a *App) GetNoteFolders() ([]notes.Folder, error) {
	return a.notes.ListFolders(context.Background())
}

func (a *App) CreateNoteFolder(name, parentID string) (notes.Folder, error) {
	return a.notes.CreateFolder(context.Background(), name, parentID)
}

func (a *App) RenameNoteFolder(id, name string) (notes.Folder, error) {
	return a.notes.RenameFolder(context.Background(), id, name)
}

func (a *App) MoveNoteFolder(id, parentID string) error {
	return a.notes.MoveFolder(context.Background(), id, parentID)
}

func (a *App) DeleteNoteFolder(id, mode string) error {
	return a.notes.DeleteFolder(context.Background(), id, mode)
}

// ---- Backups ----

func (a *App) GetBackupJobs() ([]backups.Job, error) {
	return a.backups.ListJobs(context.Background())
}

func (a *App) SaveBackupJob(in backups.JobInput) (backups.Job, error) {
	return a.backups.SaveJob(context.Background(), in)
}

func (a *App) DeleteBackupJob(id string) error {
	return a.backups.DeleteJob(context.Background(), id)
}

func (a *App) SetBackupJobEnabled(id string, enabled bool) (backups.Job, error) {
	return a.backups.SetJobEnabled(context.Background(), id, enabled)
}

func (a *App) GetBackupsSummary() (backups.BackupsSummary, error) {
	return a.backups.Summary(context.Background())
}

func (a *App) GetBackupHistory(filter backups.HistoryFilter) (backups.HistoryResult, error) {
	return a.backups.History(context.Background(), filter)
}

func (a *App) GetBackupRun(id string) (backups.Run, error) {
	return a.backups.GetRun(context.Background(), id)
}

func (a *App) RunBackupJob(id string) (backups.Run, error) {
	return a.backups.RunNow(context.Background(), id)
}

func (a *App) CancelBackupRun(id string) error {
	return a.backups.CancelBackupRun(context.Background(), id)
}

func (a *App) TestBackupRun(id string) (backups.ArchiveTestResult, error) {
	return a.backups.TestBackupRun(context.Background(), id)
}

func (a *App) GetMissedBackupJobs() ([]backups.MissedDue, error) {
	return a.backups.MissedDue(context.Background())
}

func (a *App) RunAllDueBackups() ([]backups.Run, error) {
	return a.backups.RunAllDue(context.Background())
}

func (a *App) PreviewBackupRetention(jobID string) ([]backups.RetentionItem, error) {
	return a.backups.PreviewRetention(context.Background(), jobID)
}

func (a *App) CleanBackupRetention(jobID string, runIDs []string) (backups.RetentionResult, error) {
	return a.backups.CleanRetention(context.Background(), jobID, runIDs)
}

func (a *App) TestBackupSource(in backups.JobInput) (backups.SourceCheck, error) {
	return a.backups.TestSource(context.Background(), in)
}

func (a *App) DownloadBackupRun(id string) (backups.Run, error) {
	return a.backups.DownloadRun(context.Background(), id)
}

func (a *App) RevealBackupRun(id string) error {
	run, err := a.backups.GetRun(context.Background(), id)
	if err != nil {
		return err
	}
	if run.LocalPath == "" {
		return fmt.Errorf("this backup has no local copy; download it first")
	}
	if _, err := os.Stat(run.LocalPath); err != nil {
		return fmt.Errorf("the local backup file was not found")
	}
	return openFolder(filepath.Dir(run.LocalPath))
}

func (a *App) DeleteBackupRun(id string, confirm bool) error {
	return a.backups.DeleteRun(context.Background(), id, confirm)
}

func (a *App) StartBackupRestore(runID string, input backups.RestoreInput) (backups.Restore, error) {
	return a.backups.StartRestore(context.Background(), runID, input)
}

func (a *App) CancelBackupRestore(id string) error {
	return a.backups.CancelRestore(context.Background(), id)
}

func (a *App) GetBackupRestore(id string) (backups.Restore, error) {
	return a.backups.GetRestore(context.Background(), id)
}

func (a *App) ListBackupRestores(runID string) ([]backups.Restore, error) {
	return a.backups.ListRestores(context.Background(), runID)
}

func (a *App) PickBackupFolder() (string, error) {
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Choose a backup folder",
	})
}

// ---- Budgets ----

func (a *App) GetBudgets() ([]budgets.Budget, error) {
	if !financeEnabled() {
		var zero []budgets.Budget
		return zero, financeUnavailable()
	}
	return a.budgets.List(context.Background())
}

func (a *App) CreateBudget(in budgets.Input) (budgets.Budget, error) {
	if !financeEnabled() {
		var zero budgets.Budget
		return zero, financeUnavailable()
	}
	return a.budgets.Create(context.Background(), in)
}

func (a *App) UpdateBudget(id string, in budgets.Input) (budgets.Budget, error) {
	if !financeEnabled() {
		var zero budgets.Budget
		return zero, financeUnavailable()
	}
	return a.budgets.Update(context.Background(), id, in)
}

func (a *App) DeleteBudget(id string) error {
	if !financeEnabled() {
		return financeUnavailable()
	}
	return a.budgets.Delete(context.Background(), id)
}

func (a *App) RestoreBudget(id string) error {
	if !financeEnabled() {
		return financeUnavailable()
	}
	return a.budgets.Restore(context.Background(), id)
}

// ---- Bills & reminders ----

func (a *App) GetBills() ([]bills.Bill, error) {
	if !financeEnabled() {
		var zero []bills.Bill
		return zero, financeUnavailable()
	}
	return a.bills.List(context.Background())
}

func (a *App) CreateBill(in bills.Input) (bills.Bill, error) {
	if !financeEnabled() {
		var zero bills.Bill
		return zero, financeUnavailable()
	}
	return a.bills.Create(context.Background(), in)
}

func (a *App) UpdateBill(id string, in bills.Input) (bills.Bill, error) {
	if !financeEnabled() {
		var zero bills.Bill
		return zero, financeUnavailable()
	}
	return a.bills.Update(context.Background(), id, in)
}

func (a *App) DeleteBill(id string) error {
	if !financeEnabled() {
		return financeUnavailable()
	}
	return a.bills.Delete(context.Background(), id)
}

func (a *App) PayBill(id string) (bills.Bill, error) {
	if !financeEnabled() {
		var zero bills.Bill
		return zero, financeUnavailable()
	}
	return a.bills.Pay(context.Background(), id)
}

// ---- Savings goals ----

func (a *App) GetGoals() ([]goals.Goal, error) {
	if !financeEnabled() {
		var zero []goals.Goal
		return zero, financeUnavailable()
	}
	return a.goals.List(context.Background())
}

func (a *App) GetGoal(id string) (goals.Goal, error) {
	if !financeEnabled() {
		var zero goals.Goal
		return zero, financeUnavailable()
	}
	return a.goals.Get(context.Background(), id)
}

func (a *App) CreateGoal(in goals.Input) (goals.Goal, error) {
	if !financeEnabled() {
		var zero goals.Goal
		return zero, financeUnavailable()
	}
	return a.goals.Create(context.Background(), in)
}

func (a *App) UpdateGoal(id string, in goals.Input) (goals.Goal, error) {
	if !financeEnabled() {
		var zero goals.Goal
		return zero, financeUnavailable()
	}
	return a.goals.Update(context.Background(), id, in)
}

func (a *App) DeleteGoal(id string) error {
	if !financeEnabled() {
		return financeUnavailable()
	}
	return a.goals.Delete(context.Background(), id)
}

func (a *App) AddGoalContribution(in goals.ContributionInput) (goals.Goal, error) {
	if !financeEnabled() {
		var zero goals.Goal
		return zero, financeUnavailable()
	}
	return a.goals.AddContribution(context.Background(), in)
}

func (a *App) WithdrawGoalContribution(id string) (goals.Goal, error) {
	if !financeEnabled() {
		var zero goals.Goal
		return zero, financeUnavailable()
	}
	return a.goals.WithdrawContribution(context.Background(), id)
}

// ---- Loans ----

func (a *App) GetLoans() ([]loans.Loan, error) {
	if !financeEnabled() {
		var zero []loans.Loan
		return zero, financeUnavailable()
	}
	return a.loans.List(context.Background())
}

func (a *App) GetLoan(id string) (loans.Detail, error) {
	if !financeEnabled() {
		var zero loans.Detail
		return zero, financeUnavailable()
	}
	return a.loans.Get(context.Background(), id)
}

func (a *App) GetPeople(search string) ([]loans.Person, error) {
	if !financeEnabled() {
		var zero []loans.Person
		return zero, financeUnavailable()
	}
	return a.loans.ListPeople(context.Background(), search)
}

func (a *App) CreatePerson(name, phone, note string) (loans.Person, error) {
	if !financeEnabled() {
		var zero loans.Person
		return zero, financeUnavailable()
	}
	return a.loans.CreatePerson(context.Background(), name, phone, note)
}

func (a *App) CreateLoan(in loans.Input) (loans.Loan, error) {
	if !financeEnabled() {
		var zero loans.Loan
		return zero, financeUnavailable()
	}
	return a.loans.Create(context.Background(), in)
}

func (a *App) UpdateLoan(id string, in loans.Input) (loans.Loan, error) {
	if !financeEnabled() {
		var zero loans.Loan
		return zero, financeUnavailable()
	}
	return a.loans.Update(context.Background(), id, in)
}

func (a *App) AddLoanPayment(in loans.PaymentInput) (loans.Loan, error) {
	if !financeEnabled() {
		var zero loans.Loan
		return zero, financeUnavailable()
	}
	return a.loans.AddPayment(context.Background(), in)
}

func (a *App) WriteOffLoan(id, reason string) error {
	if !financeEnabled() {
		return financeUnavailable()
	}
	return a.loans.WriteOff(context.Background(), id, reason)
}

func (a *App) DeleteLoan(id string) error {
	if !financeEnabled() {
		return financeUnavailable()
	}
	return a.loans.Delete(context.Background(), id)
}

// ---- Tasks ----

func (a *App) GetTasks() ([]tasks.Task, error) {
	if !financeEnabled() {
		var zero []tasks.Task
		return zero, financeUnavailable()
	}
	return a.tasks.List(context.Background())
}

func (a *App) CreateTask(title string) (tasks.Task, error) {
	if !financeEnabled() {
		var zero tasks.Task
		return zero, financeUnavailable()
	}
	return a.tasks.Create(context.Background(), title)
}

func (a *App) SetTaskDone(id string, done bool) error {
	if !financeEnabled() {
		return financeUnavailable()
	}
	return a.tasks.SetDone(context.Background(), id, done)
}

func (a *App) DeleteTask(id string) error {
	if !financeEnabled() {
		return financeUnavailable()
	}
	return a.tasks.Delete(context.Background(), id)
}

// ---- Window lifecycle ----

// SetOpenTabCount lets the shell tell the backend how many closable tabs are
// open so OnBeforeClose can honor the "ask before quitting" setting.
func (a *App) SetOpenTabCount(n int) {
	a.openTabs = n
}

// ConfirmQuitOnClose is called from main.OnBeforeClose.
func (a *App) confirmQuitOnClose() bool {
	if a.allowClose || a.openTabs <= 0 {
		return false
	}
	value, ok, err := a.settings.Get(context.Background(), "confirm_quit")
	if err != nil {
		return false
	}
	return !ok || value == "true"
}

func (a *App) emitQuitPrompt() {
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "confirm-quit")
	}
}

// QuitApp bypasses the close confirmation and exits immediately.
func (a *App) QuitApp() {
	a.allowClose = true
	if a.ctx != nil {
		runtime.Quit(a.ctx)
	}
}

// ---- Backup ----

type BackupInfo struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	ModTime string `json:"modTime"`
}

func (a *App) backupsDir() string {
	return filepath.Join(filepath.Dir(a.store.Path), "backups")
}

// BackupNow writes a consistent snapshot with SQLite's VACUUM INTO.
func (a *App) BackupNow() (BackupInfo, error) {
	dir := a.backupsDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return BackupInfo{}, fmt.Errorf("create backup folder: %w", err)
	}
	now := time.Now()
	name := "Decora-" + now.Format("20060102-150405") + fmt.Sprintf("-%03d", now.Nanosecond()/1e6) + ".db"
	dest := filepath.Join(dir, name)
	if _, err := a.store.DB.Exec(`VACUUM INTO ?`, dest); err != nil {
		return BackupInfo{}, fmt.Errorf("backup database: %w", err)
	}
	info, err := os.Stat(dest)
	if err != nil {
		return BackupInfo{}, err
	}
	return BackupInfo{
		Name:    name,
		Path:    dest,
		Size:    info.Size(),
		ModTime: info.ModTime().UTC().Format(time.RFC3339),
	}, nil
}

func (a *App) ListBackups() ([]BackupInfo, error) {
	dir := a.backupsDir()
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return []BackupInfo{}, nil
	}
	if err != nil {
		return nil, err
	}
	list := []BackupInfo{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".db") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		list = append(list, BackupInfo{
			Name:    entry.Name(),
			Path:    filepath.Join(dir, entry.Name()),
			Size:    info.Size(),
			ModTime: info.ModTime().UTC().Format(time.RFC3339),
		})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].ModTime > list[j].ModTime })
	return list, nil
}

func (a *App) DataFolder() string {
	return filepath.Dir(a.store.Path)
}

// LogClientError appends a frontend crash/rejection report to client-errors.log
// next to the database. It never includes credentials or ledger data.
func (a *App) LogClientError(message, stack string) error {
	dir := a.DataFolder()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if len(message) > 2000 {
		message = message[:2000]
	}
	if len(stack) > 8000 {
		stack = stack[:8000]
	}
	f, err := os.OpenFile(filepath.Join(dir, "client-errors.log"),
		os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = fmt.Fprintf(f, "%s\t%s\n%s\n---\n",
		time.Now().UTC().Format(time.RFC3339), message, stack)
	return err
}

func (a *App) RevealDataFolder() error {
	dir := a.DataFolder()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return openFolder(dir)
}

func openFolder(dir string) error {
	var cmd *exec.Cmd
	switch {
	case isDarwin():
		cmd = exec.Command("open", dir)
	case isWindows():
		cmd = exec.Command("explorer", dir)
	default:
		cmd = exec.Command("xdg-open", dir)
	}
	return cmd.Start()
}

func isDarwin() bool  { return goruntime.GOOS == "darwin" }
func isWindows() bool { return goruntime.GOOS == "windows" }

// GetEnabledServices returns the enabled service ids as stored in settings.
func (a *App) GetEnabledServices() ([]string, error) {
	raw, ok, err := a.settings.Get(context.Background(), "enabled_services")
	if err != nil {
		return nil, err
	}
	if !ok {
		return defaultEnabledServices(), nil
	}
	var ids []string
	if err := json.Unmarshal([]byte(raw), &ids); err != nil {
		return defaultEnabledServices(), nil
	}
	if !financeEnabled() {
		filtered := []string{}
		for _, id := range ids {
			if validService(id) && !containsString(filtered, id) {
				filtered = append(filtered, id)
			}
		}
		if len(filtered) == 0 {
			return defaultEnabledServices(), nil
		}
		return filtered, nil
	}
	return ids, nil
}

// ---- Deploy ----

func (a *App) PickDeployZip() (deploy.DeployZipScan, error) {
	file, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: "Choose a deployment zip"})
	if err != nil || file == "" {
		return deploy.DeployZipScan{}, err
	}
	return deploy.ScanZip(file)
}

func (a *App) ScanDeployZip(path string) (deploy.DeployZipScan, error) {
	return deploy.ScanZip(path)
}

func (a *App) DeployStatus(serverID string) (deploy.DeployStatus, error) {
	return a.deploy.DeployStatus(context.Background(), serverID)
}

func (a *App) DeployZip(serverID string, input deploy.DeployZipInput) (deploy.DeployResult, error) {
	return a.deploy.DeployZip(context.Background(), serverID, input)
}

func (a *App) DeployRollback(serverID, targetPath, rootFolder, release string) (deploy.DeployResult, error) {
	return a.deploy.DeployRollback(context.Background(), serverID, targetPath, rootFolder, release)
}

func (a *App) DeployTemplate(input deploy.DeployTemplateInput) (deploy.DeployTemplateResult, error) {
	return deploy.GenerateTemplate(input)
}

func (a *App) GenerateDeployKey(repository, title string) (deploy.DeployKeyResult, error) {
	return a.deploy.GenerateDeployKey(repository, title)
}

func (a *App) SaveDeployKey(privateKey, repository string) (string, error) {
	if strings.TrimSpace(privateKey) == "" {
		return "", fmt.Errorf("there is no private key to save")
	}
	filename := "decora-deploy-key.pem"
	if repo := strings.TrimSpace(repository); repo != "" {
		filename = strings.ReplaceAll(repo, "/", "-") + "-deploy-key.pem"
	}
	target, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "Save deploy private key",
		DefaultFilename: filename,
	})
	if err != nil || target == "" {
		return "", err
	}
	if err := os.WriteFile(target, []byte(privateKey), 0o600); err != nil {
		return "", err
	}
	return target, nil
}

func (a *App) ConnectGitHub(token string) (deploy.GitHubStatus, error) {
	return a.deploy.ConnectGitHub(context.Background(), token)
}

func (a *App) DisconnectGitHub() error {
	return a.deploy.DisconnectGitHub(context.Background())
}

func (a *App) AddGitHubDeployKey(repository, publicKey, title string) error {
	return a.deploy.AddGitHubDeployKey(context.Background(), repository, publicKey, title)
}

func (a *App) TestGitHubConnection(repository, publicKey string) (deploy.GitHubTestResult, error) {
	return a.deploy.TestGitHubConnection(context.Background(), repository, publicKey)
}

// ---- Deploy projects & smooth flow ----

func (a *App) DeployHome(serverID string) (deploy.DeployHome, error) {
	return a.deploy.DeployHome(context.Background(), serverID)
}

func (a *App) SaveDeployProject(project deploy.DeployProject) (deploy.DeployProject, error) {
	return a.deploy.SaveDeployProject(context.Background(), project)
}

func (a *App) GetDeployProject(id string) (deploy.DeployProject, error) {
	return a.deploy.GetDeployProject(context.Background(), id)
}

func (a *App) DeleteDeployProject(id string, deleteServerFiles bool) error {
	return a.deploy.DeleteDeployProject(context.Background(), id, deleteServerFiles)
}

func (a *App) StartDeploy(project deploy.DeployProject) (deploy.DeployJob, error) {
	return a.deploy.StartDeploy(context.Background(), project)
}

func (a *App) RedeployProject(projectID string) (deploy.DeployJob, error) {
	return a.deploy.RedeployProject(context.Background(), projectID)
}

func (a *App) DeployJob(jobID string) (deploy.DeployJob, error) {
	return a.deploy.DeployJob(context.Background(), jobID)
}

func (a *App) ServerActiveDeployJob(serverID string) (deploy.DeployJob, error) {
	job, err := a.deploy.ActiveDeployJob(context.Background(), serverID)
	if err != nil || job == nil {
		return deploy.DeployJob{}, err
	}
	return *job, nil
}

func (a *App) DeployHistory(projectID string, limit, offset int) ([]deploy.Deployment, error) {
	return a.deploy.DeployHistory(context.Background(), projectID, limit, offset)
}

func (a *App) DeployAccessForProject(serverID, projectID string) (deploy.DeployAccess, error) {
	return a.deploy.AccessForProject(context.Background(), serverID, projectID)
}

func (a *App) DeployExposeProject(serverID, projectID string, input deploy.DeployAccessInput) (deploy.DeployAccess, error) {
	return a.deploy.ExposeProject(context.Background(), serverID, projectID, input)
}

func (a *App) DeployApplyPermissionFix(serverID string, project deploy.DeployProject) (string, error) {
	return a.deploy.ApplyPreflightFix(context.Background(), serverID, project)
}

func (a *App) DeployPreflight(serverID string, project deploy.DeployProject) (deploy.DeployPreflight, error) {
	return a.deploy.Preflight(context.Background(), serverID, project)
}

func (a *App) DeployDockerStatus(serverID, projectID string) (deploy.DockerDeployStatus, error) {
	return a.deploy.DeployDockerStatus(context.Background(), serverID, projectID)
}

func (a *App) DeployDockerLogs(serverID, projectID string, tail int) (string, error) {
	return a.deploy.DeployDockerLogs(context.Background(), serverID, projectID, tail)
}

func (a *App) DeployDockerStop(serverID, projectID string) error {
	return a.deploy.DeployDockerStop(context.Background(), serverID, projectID)
}

func (a *App) DeployDockerRemove(serverID, projectID string) error {
	return a.deploy.DeployDockerRemove(context.Background(), serverID, projectID)
}

func (a *App) DeployPythonStatus(serverID, projectID string) (deploy.DeployPythonStatus, error) {
	return a.deploy.DeployPythonStatus(context.Background(), serverID, projectID)
}

func (a *App) DeployPythonAction(serverID, projectID, action string) (remote.SystemActionResult, error) {
	return a.deploy.DeployPythonAction(context.Background(), serverID, projectID, action)
}

func (a *App) DeployPythonLogs(serverID, projectID string, tail int) (string, error) {
	return a.deploy.DeployPythonLogs(context.Background(), serverID, projectID, tail)
}

func (a *App) TestDeployService(serverID string, service deploy.DeployServiceConfig) (deploy.DeployServiceStatus, error) {
	return a.deploy.TestDeployService(context.Background(), serverID, service)
}

func (a *App) DeployServiceStatuses(serverID string, services []deploy.DeployServiceConfig) ([]deploy.DeployServiceStatus, error) {
	return a.deploy.DeployServiceStatuses(context.Background(), serverID, services)
}

func (a *App) DeployScriptSuggestion(stack string) (deploy.DeployScriptSuggestion, error) {
	return a.deploy.DeployScriptSuggestion(stack)
}

func (a *App) DeployRepositoryScan(repository, branch string) (deploy.DeployRepoScan, error) {
	return a.deploy.ScanRepository(context.Background(), repository, branch)
}

// ---- Agent Connect ----

func (a *App) AgentState(serverID string) (agent.State, error) {
	return a.agent.State(context.Background(), serverID)
}

func (a *App) AgentSaveProvider(providerID, apiKey, baseURL string) ([]agent.ProviderStatus, error) {
	return a.agent.SaveProvider(context.Background(), providerID, apiKey, baseURL)
}

func (a *App) AgentDeleteProviderKey(providerID string) ([]agent.ProviderStatus, error) {
	return a.agent.DeleteProviderKey(context.Background(), providerID)
}

func (a *App) AgentListModels(providerID string) (agent.ModelsResult, error) {
	return a.agent.ListModels(context.Background(), providerID)
}

func (a *App) AgentSaveSettings(serverID string, in agent.ServerSettingsInput) (agent.ServerSettings, error) {
	return a.agent.SaveSettings(context.Background(), serverID, in)
}

func (a *App) AgentGetConversation(serverID, conversationID string) (agent.ConversationDetail, error) {
	return a.agent.GetConversation(context.Background(), serverID, conversationID)
}

func (a *App) AgentSendMessage(serverID, conversationID, text string, attachments []agent.AttachmentInput, runID string) (agent.ConversationDetail, error) {
	return a.agent.SendMessageRun(context.Background(), serverID, conversationID, text, attachments, runID)
}

func (a *App) AgentStop(serverID, runID string) (agent.StopResult, error) {
	return a.agent.Stop(context.Background(), serverID, runID), nil
}

func (a *App) AgentRenameConversation(serverID, conversationID, title string) error {
	return a.agent.RenameConversation(context.Background(), serverID, conversationID, title)
}

func (a *App) AgentDeleteConversation(serverID, conversationID string) error {
	return a.agent.DeleteConversation(context.Background(), serverID, conversationID)
}

func (a *App) AgentSearchConversations(serverID, query string, page, pageSize int) (agent.ConversationPage, error) {
	return a.agent.SearchConversations(context.Background(), serverID, query, page, pageSize)
}

func (a *App) AgentEditAndResend(serverID, conversationID, messageID, text string, attachments []agent.AttachmentInput, runID string) (agent.ConversationDetail, error) {
	return a.agent.EditAndResend(context.Background(), serverID, conversationID, messageID, text, attachments, runID)
}

func (a *App) AgentResolveAction(serverID, actionID string, approve bool, confirmText string) (agent.ConversationDetail, error) {
	return a.agent.ResolveAction(context.Background(), serverID, actionID, approve, confirmText)
}

func (a *App) AgentRollbackAction(serverID, actionID string) (agent.ConversationDetail, error) {
	return a.agent.RollbackAction(context.Background(), serverID, actionID)
}

func (a *App) AgentAudit(serverID string, limit, offset int) (agent.AuditPage, error) {
	return a.agent.AuditPage(context.Background(), serverID, limit, offset)
}

func (a *App) AgentExportAudit(serverID string) (string, error) {
	return a.agent.ExportAudit(context.Background(), serverID)
}

func (a *App) AgentConversations(serverID string, page, pageSize int) (agent.ConversationPage, error) {
	return a.agent.ConversationsPage(context.Background(), serverID, page, pageSize)
}

func (a *App) AgentRules(serverID string) ([]agent.Rule, error) {
	return a.agent.Rules(context.Background(), serverID)
}

func (a *App) AgentSaveRule(serverID string, in agent.RuleInput) ([]agent.Rule, error) {
	return a.agent.SaveRule(context.Background(), serverID, in)
}

func (a *App) AgentDeleteRule(serverID, ruleID string) ([]agent.Rule, error) {
	return a.agent.DeleteRule(context.Background(), serverID, ruleID)
}
