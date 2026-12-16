package finsync

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zalando/go-keyring"

	"decora/internal/accounts"
	"decora/internal/bills"
	"decora/internal/budgets"
	"decora/internal/categories"
	"decora/internal/goals"
	"decora/internal/ledger"
	"decora/internal/loans"
	"decora/internal/settings"
	"decora/internal/store"
)

var fixedNow = time.Date(2026, 12, 13, 1, 12, 0, 0, time.UTC)

type fakeSecrets struct {
	mu     sync.Mutex
	values map[string]string
	getErr error
}

func newFakeSecrets() *fakeSecrets { return &fakeSecrets{values: map[string]string{}} }

func secretKey(service, user string) string { return service + "/" + user }

func (f *fakeSecrets) Set(service, user, secret string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.values[secretKey(service, user)] = secret
	return nil
}

func (f *fakeSecrets) Get(service, user string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.getErr != nil {
		return "", f.getErr
	}
	value, ok := f.values[secretKey(service, user)]
	if !ok {
		return "", keyring.ErrNotFound
	}
	return value, nil
}

func (f *fakeSecrets) Delete(service, user string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.values, secretKey(service, user))
	return nil
}

type fakeGoogle struct {
	mu          sync.Mutex
	tabs        map[string]bool
	values      map[string][][]any
	codes       map[string]string
	requests    []string
	lastBody    map[string]any
	refreshUsed bool
	title       string
	creates     int
}

func newFakeGoogle() *fakeGoogle {
	return &fakeGoogle{tabs: map[string]bool{}, values: map[string][][]any{}, codes: map[string]string{}}
}

func (f *fakeGoogle) sheet(tab string) [][]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	rows := f.values[tab]
	out := make([][]any, len(rows))
	copy(out, rows)
	return out
}

func (f *fakeGoogle) setSheet(tab string, rows [][]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.values[tab] = rows
}

func (f *fakeGoogle) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, r.Method+" "+r.URL.Path+"?"+r.URL.RawQuery)

	if r.URL.Path == "/token" {
		f.handleToken(w, r)
		return
	}
	if r.Header.Get("Authorization") != "Bearer access-token" {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"code":401,"message":"missing token"}}`))
		return
	}
	switch {
	case r.URL.Path == "/v4/spreadsheets" && r.Method == http.MethodPost:
		var payload struct {
			Properties struct {
				Title string `json:"title"`
			} `json:"properties"`
			Sheets []struct {
				Properties struct {
					Title string `json:"title"`
				} `json:"properties"`
			} `json:"sheets"`
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		f.title = payload.Properties.Title
		f.creates++
		for _, sheet := range payload.Sheets {
			f.tabs[sheet.Properties.Title] = true
		}
		writeJSON(w, map[string]any{
			"spreadsheetId":  "sheet-123",
			"spreadsheetUrl": "https://docs.google.com/spreadsheets/d/sheet-123/edit",
		})
	case r.URL.Path == "/v4/spreadsheets/sheet-123" && r.Method == http.MethodGet:
		sheets := []any{}
		for tab := range f.tabs {
			sheets = append(sheets, map[string]any{"properties": map[string]any{"title": tab}})
		}
		writeJSON(w, map[string]any{"sheets": sheets})
	case r.URL.Path == "/v4/spreadsheets/sheet-123:batchUpdate" && r.Method == http.MethodPost:
		var payload struct {
			Requests []struct {
				AddSheet struct {
					Properties struct {
						Title string `json:"title"`
					} `json:"properties"`
				} `json:"addSheet"`
			} `json:"requests"`
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		for _, request := range payload.Requests {
			f.tabs[request.AddSheet.Properties.Title] = true
		}
		writeJSON(w, map[string]any{})
	case strings.HasPrefix(r.URL.Path, "/v4/spreadsheets/sheet-123/values/") && strings.HasSuffix(r.URL.Path, ":append"):
		tab := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/v4/spreadsheets/sheet-123/values/"), ":append")
		var payload struct {
			Values [][]any `json:"values"`
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		f.values[tab] = append(f.values[tab], payload.Values...)
		writeJSON(w, map[string]any{})
	case r.URL.Path == "/v4/spreadsheets/sheet-123/values:batchGet":
		ranges := r.URL.Query()["ranges"]
		valueRanges := []any{}
		for _, sheetRange := range ranges {
			tab := rangeTab(sheetRange)
			rows := f.values[tab]
			if rows == nil {
				rows = [][]any{}
			}
			valueRanges = append(valueRanges, map[string]any{"range": fakeA1(tab), "values": rows})
		}
		writeJSON(w, map[string]any{"valueRanges": valueRanges})
	case r.URL.Path == "/v4/spreadsheets/sheet-123/values:batchUpdate" && r.Method == http.MethodPost:
		var payload struct {
			ValueInputOption string `json:"valueInputOption"`
			Data             []struct {
				Range  string  `json:"range"`
				Values [][]any `json:"values"`
			} `json:"data"`
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		for _, update := range payload.Data {
			f.applyRange(update.Range, update.Values)
		}
		f.lastBody = map[string]any{"valueInputOption": payload.ValueInputOption}
		writeJSON(w, map[string]any{})
	case strings.HasPrefix(r.URL.Path, "/v4/spreadsheets/sheet-123/values/") && r.Method == http.MethodPut:
		sheetRange, _ := url.PathUnescape(strings.TrimPrefix(r.URL.Path, "/v4/spreadsheets/sheet-123/values/"))
		var payload struct {
			Values [][]any `json:"values"`
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		f.applyRange(sheetRange, payload.Values)
		f.lastBody = map[string]any{"valueInputOption": r.URL.Query().Get("valueInputOption")}
		writeJSON(w, map[string]any{})
	case strings.HasPrefix(r.URL.Path, "/drive/v3/files/sheet-123") && r.Method == http.MethodGet:
		writeJSON(w, map[string]any{"owners": []any{map[string]any{"emailAddress": "owner@example.com", "displayName": "Owner"}}})
	default:
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"code":404,"message":"not found"}}`))
	}
}

// fakeA1 mimics Google's range serialization: sheet names that are not plain
// identifiers are quoted, which is what happens to "_meta".
func fakeA1(tab string) string {
	if strings.HasPrefix(tab, "_") {
		return "'" + strings.ReplaceAll(tab, "'", "''") + "'!A1:Z"
	}
	return tab + "!A1:Z"
}

func (f *fakeGoogle) applyRange(sheetRange string, rows [][]any) {
	tab := rangeTab(sheetRange)
	rowIndex := 1
	if index := strings.Index(sheetRange, "!"); index >= 0 {
		cell := sheetRange[index+1:]
		cell = strings.TrimPrefix(cell, "A")
		if end := strings.IndexAny(cell, ":"); end >= 0 {
			cell = cell[:end]
		}
		if parsed, err := strconv.Atoi(cell); err == nil && parsed >= 1 {
			rowIndex = parsed
		}
	}
	current := f.values[tab]
	if rowIndex == 1 && len(rows) > 1 {
		f.values[tab] = rows
		return
	}
	for len(current) < rowIndex {
		current = append(current, []any{})
	}
	for i, row := range rows {
		index := rowIndex - 1 + i
		for len(current) <= index {
			current = append(current, []any{})
		}
		current[index] = row
	}
	f.values[tab] = current
}

func (f *fakeGoogle) handleToken(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	switch r.Form.Get("grant_type") {
	case "authorization_code":
		code := r.Form.Get("code")
		expected, ok := f.codes[code]
		if !ok {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
			return
		}
		sum := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
		if base64.RawURLEncoding.EncodeToString(sum[:]) != expected {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_grant","error_description":"pkce mismatch"}`))
			return
		}
		if !strings.HasPrefix(r.Form.Get("redirect_uri"), "http://127.0.0.1:") {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_grant","error_description":"bad redirect"}`))
			return
		}
		writeJSON(w, map[string]any{"access_token": "access-token", "refresh_token": "refresh-token", "expires_in": 3600, "token_type": "Bearer", "scope": DriveFileScope})
	case "refresh_token":
		if r.Form.Get("refresh_token") != "refresh-token" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
			return
		}
		f.refreshUsed = true
		writeJSON(w, map[string]any{"access_token": "access-token", "expires_in": 3600, "token_type": "Bearer"})
	default:
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"unsupported_grant_type"}`))
	}
}

func writeJSON(w http.ResponseWriter, payload any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(payload)
}

func (f *fakeGoogle) registerCode(code, challenge string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.codes[code] = challenge
}

func (f *fakeGoogle) browser(t *testing.T) func(string) error {
	return func(authURL string) error {
		parsed, err := url.Parse(authURL)
		if err != nil {
			return err
		}
		query := parsed.Query()
		if query.Get("scope") != DriveFileScope {
			t.Errorf("scope = %q", query.Get("scope"))
		}
		if query.Get("code_challenge_method") != "S256" || query.Get("code_challenge") == "" {
			t.Errorf("PKCE flags missing: %v", query)
		}
		if query.Get("access_type") != "offline" || query.Get("prompt") != "consent" {
			t.Errorf("offline consent flags missing: %v", query)
		}
		redirect := query.Get("redirect_uri")
		state := query.Get("state")
		f.registerCode("test-code", query.Get("code_challenge"))
		go func() {
			response, err := http.Get(redirect + "?code=test-code&state=" + url.QueryEscape(state))
			if err == nil {
				_, _ = io.Copy(io.Discard, response.Body)
				response.Body.Close()
			}
		}()
		return nil
	}
}

type testEnv struct {
	service  *Service
	secrets  *fakeSecrets
	fake     *fakeGoogle
	store    *store.Store
	settings *settings.Service
	backups  string
}

func setup(t *testing.T) *testEnv {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	settingsSvc := settings.New(st.DB)
	fake := newFakeGoogle()
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	secrets := newFakeSecrets()
	backups := filepath.Join(t.TempDir(), "backups")
	service := New(st.DB, settingsSvc, secrets, Config{
		AuthURL:       server.URL + "/o/oauth2/auth",
		TokenURL:      server.URL + "/token",
		SheetsBaseURL: server.URL,
		DriveBaseURL:  server.URL,
		BackupDir:     backups,
		HTTPClient:    server.Client(),
		OpenBrowser:   fake.browser(t),
		Now:           func() time.Time { return fixedNow },
		Sleep:         func(time.Duration) {},
	})
	return &testEnv{service: service, secrets: secrets, fake: fake, store: st, settings: settingsSvc, backups: backups}
}

func (e *testEnv) configure(t *testing.T) {
	t.Helper()
	if _, err := e.service.Configure(context.Background(), "client-id.apps.googleusercontent.com", "client-secret", "Decora Finance"); err != nil {
		t.Fatalf("configure: %v", err)
	}
}

func TestConfigureStoresSecretOnlyInKeychain(t *testing.T) {
	env := setup(t)
	env.configure(t)

	all, err := env.settings.All(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if all[SettingClientID] != "client-id.apps.googleusercontent.com" {
		t.Fatalf("client id = %q", all[SettingClientID])
	}
	if all[SettingSheetName] != "Decora Finance" {
		t.Fatalf("sheet name = %q", all[SettingSheetName])
	}
	for key, value := range all {
		if strings.Contains(value, "client-secret") {
			t.Fatalf("client secret leaked into settings[%s]", key)
		}
	}
	if got := env.secrets.values[secretKey(KeychainService, SecretClientSecret)]; got != "client-secret" {
		t.Fatalf("keychain client secret = %q", got)
	}
	status, err := env.service.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !status.Configured || !status.SecretStored || status.Connected {
		t.Fatalf("unexpected status: %+v", status)
	}
	if status.Mode != "local" {
		t.Fatalf("mode = %q", status.Mode)
	}

	if err := env.secrets.Delete(KeychainService, SecretClientSecret); err != nil {
		t.Fatal(err)
	}
	if _, err := env.service.Configure(context.Background(), "client-id.apps.googleusercontent.com", "", "Decora Finance"); err == nil {
		t.Fatal("expected missing secret error")
	}
	if _, err := env.service.Configure(context.Background(), "not-a-client-id", "secret", "Decora Finance"); err == nil {
		t.Fatal("expected invalid client id error")
	}
}

func (e *testEnv) seed(t *testing.T) (accounts.Account, categories.Category, ledger.Transaction) {
	t.Helper()
	ctx := context.Background()
	accountSvc := accounts.New(e.store.DB)
	categorySvc := categories.New(e.store.DB)
	ledgerSvc := ledger.New(e.store.DB)

	account, err := accountSvc.Create(ctx, accounts.Input{Name: "Cash", Type: "cash", OpeningBalance: 10000})
	if err != nil {
		t.Fatalf("create account: %v", err)
	}
	category, err := categorySvc.Create(ctx, categories.Input{Name: "Food", Kind: "expense"})
	if err != nil {
		t.Fatalf("create category: %v", err)
	}
	tx, err := ledgerSvc.Create(ctx, ledger.Input{
		Kind: "expense", Amount: 2500, Date: "2026-12-13",
		AccountID: account.ID, CategoryID: category.ID, Note: "Lunch",
	})
	if err != nil {
		t.Fatalf("create transaction: %v", err)
	}
	return account, category, tx
}

func TestConnectMigratesAndFlips(t *testing.T) {
	env := setup(t)
	account, _, tx := env.seed(t)
	env.configure(t)

	ctx := context.Background()
	before, err := env.service.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if before.Pending == 0 {
		t.Fatal("expected queued changes before connecting")
	}

	status, err := env.service.Connect(ctx)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	if status.Mode != "google" || !status.Connected || status.Email != "owner@example.com" {
		t.Fatalf("unexpected status: %+v", status)
	}
	if status.SheetID != "sheet-123" || status.Pending != 0 {
		t.Fatalf("sheet=%q pending=%d", status.SheetID, status.Pending)
	}
	if status.State != "synced" {
		t.Fatalf("state = %q", status.State)
	}

	var storage string
	if err := env.store.DB.QueryRow(`SELECT value FROM settings WHERE key = ?`, SettingStorage).Scan(&storage); err != nil {
		t.Fatal(err)
	}
	if storage != "google" {
		t.Fatalf("finance_storage = %q", storage)
	}

	accountsSheet := env.fake.sheet("accounts")
	if len(accountsSheet) != 2 || accountsSheet[1][0] != account.ID {
		t.Fatalf("accounts sheet = %#v", accountsSheet)
	}
	transactionsSheet := env.fake.sheet("transactions")
	if len(transactionsSheet) != 2 || transactionsSheet[1][0] != tx.ID {
		t.Fatalf("transactions sheet = %#v", transactionsSheet)
	}
	metaSheet := env.fake.sheet(SpreadsheetTabMeta)
	foundVersion := false
	for _, row := range metaSheet {
		if len(row) >= 2 && row[0] == "schema_version" && row[1] == SchemaVersion {
			foundVersion = true
		}
	}
	if !foundVersion {
		t.Fatalf("meta sheet = %#v", metaSheet)
	}

	entries, err := os.ReadDir(env.backups)
	if err != nil || len(entries) == 0 {
		t.Fatalf("backup missing: %v %v", entries, err)
	}

	// A write after connecting queues and then pushes on SyncNow.
	accountSvc := accounts.New(env.store.DB)
	if _, err := accountSvc.Update(ctx, account.ID, accounts.Input{Name: "Wallet", Type: "cash", OpeningBalance: 10000}); err != nil {
		t.Fatal(err)
	}
	pending, err := env.service.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if pending.Pending != 1 {
		t.Fatalf("pending = %d, want 1", pending.Pending)
	}
	status, err = env.service.RunOnce(ctx)
	if err != nil {
		t.Fatalf("sync now: %v", err)
	}
	if status.Pending != 0 {
		t.Fatalf("pending after sync = %d", status.Pending)
	}
	accountsSheet = env.fake.sheet("accounts")
	if len(accountsSheet) != 2 || accountsSheet[1][3] != "Wallet" {
		t.Fatalf("updated sheet = %#v", accountsSheet)
	}

	// Retry Connect reuses the sheet instead of creating another one.
	if _, err := env.service.Connect(ctx); err != nil {
		t.Fatalf("reconnect: %v", err)
	}
	if env.fake.creates != 1 {
		t.Fatalf("spreadsheet creates = %d, want 1", env.fake.creates)
	}
}

func TestPhaseTwoEntitiesSync(t *testing.T) {
	env := setup(t)
	account, category, _ := env.seed(t)
	ctx := context.Background()

	loan, err := loans.New(env.store.DB).Create(ctx, loans.Input{
		PersonName: "Karim", Direction: "receivable", Principal: 50000,
		Date: "2026-12-01", AccountID: account.ID,
	})
	if err != nil {
		t.Fatalf("create loan: %v", err)
	}
	bill, err := bills.New(env.store.DB).Create(ctx, bills.Input{
		Name: "Internet", Amount: 1200, AccountID: account.ID, CategoryID: category.ID,
		Recurrence: "monthly", DueDate: "2026-12-20", ReminderDays: 3,
	})
	if err != nil {
		t.Fatalf("create bill: %v", err)
	}
	budgetSvc := budgets.New(env.store.DB)
	budget, err := budgetSvc.Create(ctx, budgets.Input{
		Name: "Food", CategoryID: category.ID, Period: "monthly", Limit: 15000, StartDate: "2026-12-01",
	})
	if err != nil {
		t.Fatalf("create budget: %v", err)
	}
	goalSvc := goals.New(env.store.DB)
	goal, err := goalSvc.Create(ctx, goals.Input{Name: "Laptop", TargetAmount: 120000, TargetDate: "2027-06-01"})
	if err != nil {
		t.Fatalf("create goal: %v", err)
	}

	env.configure(t)
	if _, err := env.service.Connect(ctx); err != nil {
		t.Fatalf("connect: %v", err)
	}
	for tab, id := range map[string]string{
		"loans": loan.ID, "bills": bill.ID, "budgets": budget.ID, "goals": goal.ID,
	} {
		rows := env.fake.sheet(tab)
		if len(rows) != 2 || rows[1][0] != id {
			t.Fatalf("%s sheet = %#v", tab, rows)
		}
	}

	// A newer row edited in the sheet is applied locally.
	budgetsSheet := env.fake.sheet("budgets")
	editedRow := append([]any(nil), budgetsSheet[1]...)
	editedRow[1] = "2027-01-01T00:00:00Z"
	editedRow[3] = "Food edited"
	env.fake.setSheet("budgets", [][]any{budgetsSheet[0], editedRow})
	if _, err := env.service.pull(ctx); err != nil {
		t.Fatalf("pull: %v", err)
	}
	var budgetName string
	if err := env.store.DB.QueryRow(`SELECT name FROM budgets WHERE id = ?`, budget.ID).Scan(&budgetName); err != nil {
		t.Fatal(err)
	}
	if budgetName != "Food edited" {
		t.Fatalf("budget name = %q", budgetName)
	}

	// Deleting locally queues a push and writes a tombstone to the sheet.
	if err := goalSvc.Delete(ctx, goal.ID); err != nil {
		t.Fatalf("delete goal: %v", err)
	}
	status, err := env.service.RunOnce(ctx)
	if err != nil {
		t.Fatalf("sync now: %v", err)
	}
	if status.Pending != 0 {
		t.Fatalf("pending = %d", status.Pending)
	}
	tombstoned := false
	for _, row := range env.fake.sheet("goals")[1:] {
		if len(row) >= 3 && row[0] == goal.ID && row[2] == "1" {
			tombstoned = true
		}
	}
	if !tombstoned {
		t.Fatalf("goals sheet = %#v", env.fake.sheet("goals"))
	}
}

func TestPullMergesNewerRowsAndStopsOnSchemaChange(t *testing.T) {
	env := setup(t)
	env.seed(t)
	env.configure(t)
	ctx := context.Background()
	if _, err := env.service.Connect(ctx); err != nil {
		t.Fatalf("connect: %v", err)
	}

	header := env.fake.sheet("accounts")[0]
	pulledRow := []any{
		"acct-pulled", "2026-12-13T02:00:00Z", "0", "Pulled", "bank", "", "",
		"5000", "BDT", "0", "0", "2026-12-13T02:00:00Z",
	}
	env.fake.setSheet("accounts", [][]any{header, pulledRow})
	if _, err := env.service.pull(ctx); err != nil {
		t.Fatalf("pull: %v", err)
	}
	var name string
	if err := env.store.DB.QueryRow(`SELECT name FROM accounts WHERE id = ?`, "acct-pulled").Scan(&name); err != nil {
		t.Fatalf("pulled row missing: %v", err)
	}
	if name != "Pulled" {
		t.Fatalf("name = %q", name)
	}

	// Local newer wins.
	if _, err := env.store.DB.Exec(`UPDATE accounts SET name = 'Local', updated_at = '2026-12-13T03:00:00Z' WHERE id = ?`, "acct-pulled"); err != nil {
		t.Fatal(err)
	}
	sheetOlder := []any{
		"acct-pulled", "2026-12-13T02:30:00Z", "0", "SheetOlder", "bank", "", "",
		"5000", "BDT", "0", "0", "2026-12-13T02:00:00Z",
	}
	env.fake.setSheet("accounts", [][]any{header, sheetOlder})
	if _, err := env.service.pull(ctx); err != nil {
		t.Fatal(err)
	}
	if err := env.store.DB.QueryRow(`SELECT name FROM accounts WHERE id = ?`, "acct-pulled").Scan(&name); err != nil {
		t.Fatal(err)
	}
	if name != "Local" {
		t.Fatalf("local row overwritten: %q", name)
	}

	// Sheet newer wins.
	sheetNewer := []any{
		"acct-pulled", "2026-12-13T04:00:00Z", "0", "SheetNewer", "bank", "", "",
		"5000", "BDT", "0", "0", "2026-12-13T02:00:00Z",
	}
	env.fake.setSheet("accounts", [][]any{header, sheetNewer})
	if _, err := env.service.pull(ctx); err != nil {
		t.Fatal(err)
	}
	if err := env.store.DB.QueryRow(`SELECT name FROM accounts WHERE id = ?`, "acct-pulled").Scan(&name); err != nil {
		t.Fatal(err)
	}
	if name != "SheetNewer" {
		t.Fatalf("sheet did not win: %q", name)
	}

	// A hard-delete tombstone archives the local row.
	tombstone := []any{
		"acct-pulled", "2026-12-13T05:00:00Z", "1", "", "", "", "",
		"", "", "", "", "2026-12-13T02:00:00Z",
	}
	env.fake.setSheet("accounts", [][]any{header, tombstone})
	if _, err := env.service.pull(ctx); err != nil {
		t.Fatal(err)
	}
	var archived int
	if err := env.store.DB.QueryRow(`SELECT is_archived FROM accounts WHERE id = ?`, "acct-pulled").Scan(&archived); err != nil {
		t.Fatal(err)
	}
	if archived != 1 {
		t.Fatalf("tombstone did not archive the local row: %d", archived)
	}

	// Header change stops the pull.
	env.fake.setSheet("accounts", [][]any{{"wrong", "header"}})
	if _, err := env.service.pull(ctx); !errors.Is(err, ErrSchemaChanged) {
		t.Fatalf("pull after header change = %v", err)
	}

	// Schema version change stops the pull.
	env.fake.setSheet("accounts", [][]any{header})
	env.fake.setSheet(SpreadsheetTabMeta, [][]any{{"key", "value"}, {"schema_version", "2"}})
	if _, err := env.service.pull(ctx); !errors.Is(err, ErrSchemaChanged) {
		t.Fatalf("pull after schema change = %v", err)
	}
}

func TestConnectionActions(t *testing.T) {
	env := setup(t)
	ctx := context.Background()
	if _, err := env.service.TestConnection(ctx); err == nil {
		t.Fatal("expected not configured error")
	}
	env.configure(t)
	if _, err := env.service.TestConnection(ctx); err == nil {
		t.Fatal("expected not connected error")
	}
	if _, err := env.service.Connect(ctx); err != nil {
		t.Fatalf("connect: %v", err)
	}
	message, err := env.service.TestConnection(ctx)
	if err != nil || !strings.Contains(message, "owner@example.com") {
		t.Fatalf("test connection = %q, %v", message, err)
	}
	status, err := env.service.DisconnectGoogle(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if status.Mode != "local" || status.Connected {
		t.Fatalf("status after disconnect: %+v", status)
	}
	if env.service.RefreshTokenStored() {
		t.Fatal("refresh token still stored")
	}
	if len(env.fake.sheet("accounts")) == 0 {
		t.Fatal("disconnect should leave the sheet untouched")
	}
}

func TestOutboxCoalescesByEntityAndRow(t *testing.T) {
	env := setup(t)
	accountSvc := accounts.New(env.store.DB)
	ctx := context.Background()
	account, err := accountSvc.Create(ctx, accounts.Input{Name: "Cash", Type: "cash"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := accountSvc.Update(ctx, account.ID, accounts.Input{Name: "Wallet", Type: "cash"}); err != nil {
		t.Fatal(err)
	}
	if err := accountSvc.SetArchived(ctx, account.ID, true); err != nil {
		t.Fatal(err)
	}
	entries, err := env.service.pendingEntries(ctx, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].op != "upsert" {
		t.Fatalf("coalesced entries = %+v", entries)
	}
	if status, err := env.service.Status(ctx); err != nil || status.Pending != 1 {
		t.Fatalf("pending = %+v, %v", status, err)
	}
	if err := accountSvc.Delete(ctx, account.ID); err != nil {
		t.Fatal(err)
	}
	entries, err = env.service.pendingEntries(ctx, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].op != "delete" {
		t.Fatalf("entries after delete = %+v", entries)
	}
}

func TestClientNotConfigured(t *testing.T) {
	env := setup(t)
	if _, err := env.service.Connect(context.Background()); !errors.Is(err, ErrClientNotConfigured) {
		t.Fatalf("connect = %v", err)
	}
}

func TestOAuthRefreshUsesKeychainToken(t *testing.T) {
	env := setup(t)
	env.configure(t)
	ctx := context.Background()
	if _, err := env.service.oauthConnect(ctx); err != nil {
		t.Fatalf("oauth connect: %v", err)
	}
	if got := env.secrets.values[secretKey(KeychainService, SecretRefreshToken)]; got != "refresh-token" {
		t.Fatalf("refresh token = %q", got)
	}
	env.service.invalidateAccess()
	token, err := env.service.AccessToken(ctx)
	if err != nil || token != "access-token" {
		t.Fatalf("access token = %q, %v", token, err)
	}
	if !env.fake.refreshUsed {
		t.Fatal("refresh grant was not used")
	}
}

func TestRangeTabStripsA1Quoting(t *testing.T) {
	cases := map[string]string{
		"accounts!A1:Z1000": "accounts",
		"'_meta'!A1:Z1000":  "_meta",
		"'My Sheet'!A1:B2":  "My Sheet",
		"'O''Brien'!A1":     "O'Brien",
		"_meta":             "_meta",
	}
	for input, want := range cases {
		if got := rangeTab(input); got != want {
			t.Fatalf("rangeTab(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestCellStringAndBackoff(t *testing.T) {
	cases := []struct {
		value any
		want  string
	}{
		{nil, ""}, {"hello", "hello"}, {true, "true"}, {false, "false"},
		{float64(123400), "123400"}, {json.Number("42"), "42"},
	}
	for _, tc := range cases {
		if got := cellString(tc.value); got != tc.want {
			t.Fatalf("cellString(%v) = %q, want %q", tc.value, got, tc.want)
		}
	}
	if got := backoffDelay(0, 2*time.Second); got != 2*time.Second {
		t.Fatalf("retry-after = %v", got)
	}
	if got := backoffDelay(2, 0); got < 2*time.Second {
		t.Fatalf("backoff too small: %v", got)
	}
	err := parseAPIError(403, []byte(`{"error":{"code":403,"message":"PERMISSION_DENIED","status":"PERMISSION_DENIED"}}`))
	var apiError *APIError
	if !errors.As(err, &apiError) || apiError.Status != 403 || apiError.Code != "PERMISSION_DENIED" {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestFinanceKeychainSecretsMigrateFromLegacy(t *testing.T) {
	env := setup(t)
	ctx := context.Background()
	if err := env.settings.Set(ctx, SettingClientID, "client-id.apps.googleusercontent.com"); err != nil {
		t.Fatal(err)
	}
	if err := env.settings.Set(ctx, SettingSheetName, "Daystack Finance"); err != nil {
		t.Fatal(err)
	}
	if err := env.settings.Set(ctx, SettingSheetID, "sheet-1"); err != nil {
		t.Fatal(err)
	}
	legacyClient := secretKey(legacyKeychainService, SecretClientSecret)
	legacyRefresh := secretKey(legacyKeychainService, SecretRefreshToken)
	newClient := secretKey(KeychainService, SecretClientSecret)
	newRefresh := secretKey(KeychainService, SecretRefreshToken)
	env.secrets.values[legacyClient] = "legacy-client-secret"
	env.secrets.values[legacyRefresh] = "legacy-refresh-token"

	if err := env.service.MigrateSecrets(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if env.secrets.values[newClient] != "legacy-client-secret" || env.secrets.values[newRefresh] != "legacy-refresh-token" {
		t.Fatalf("new keychain entries missing: %+v", env.secrets.values)
	}
	if env.secrets.values[legacyClient] != "legacy-client-secret" || env.secrets.values[legacyRefresh] != "legacy-refresh-token" {
		t.Fatal("legacy keychain entries were changed/removed")
	}
	status, err := env.service.Status(ctx)
	if err != nil || !status.SecretStored || !status.Connected {
		t.Fatalf("status after migration = %+v (%v)", status, err)
	}
	if err := env.service.Disconnect(); err != nil {
		t.Fatal(err)
	}
	if _, ok := env.secrets.values[newRefresh]; ok {
		t.Fatal("new refresh token was not deleted on disconnect")
	}
	if _, ok := env.secrets.values[legacyRefresh]; !ok {
		t.Fatal("legacy refresh token entry was deleted")
	}
	if env.service.RefreshTokenStored() {
		t.Fatal("legacy refresh token was resurrected after disconnect")
	}
}

func TestFinanceKeychainDeniedFailsClosed(t *testing.T) {
	env := setup(t)
	ctx := context.Background()
	if err := env.settings.Set(ctx, SettingClientID, "client-id.apps.googleusercontent.com"); err != nil {
		t.Fatal(err)
	}
	env.secrets.values[secretKey(legacyKeychainService, SecretClientSecret)] = "legacy-client-secret"
	env.secrets.getErr = errors.New("keychain access denied")

	status, err := env.service.Status(ctx)
	if err == nil || !strings.Contains(err.Error(), "keychain access denied") {
		t.Fatalf("expected fail-closed keychain error, got %v", err)
	}
	if status.SecretStored || status.Connected {
		t.Fatalf("status was not failed closed: %+v", status)
	}
	all, err := env.settings.All(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for key, value := range all {
		if strings.Contains(value, "legacy-client-secret") {
			t.Fatalf("secret written to SQLite settings[%s]", key)
		}
	}
}
