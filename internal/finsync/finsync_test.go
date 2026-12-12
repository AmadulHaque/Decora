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
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zalando/go-keyring"
)

type fakeSecrets struct {
	mu     sync.Mutex
	values map[string]string
}

func newFakeSecrets() *fakeSecrets {
	return &fakeSecrets{values: map[string]string{}}
}

func key(service, user string) string { return service + "/" + user }

func (f *fakeSecrets) Set(service, user, secret string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.values[key(service, user)] = secret
	return nil
}

func (f *fakeSecrets) Get(service, user string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	value, ok := f.values[key(service, user)]
	if !ok {
		return "", keyring.ErrNotFound
	}
	return value, nil
}

func (f *fakeSecrets) Delete(service, user string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.values, key(service, user))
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
}

func newFakeGoogle() *fakeGoogle {
	return &fakeGoogle{
		tabs:   map[string]bool{},
		values: map[string][][]any{},
		codes:  map[string]string{},
	}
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
		for _, sheet := range payload.Sheets {
			f.tabs[sheet.Properties.Title] = true
		}
		writeJSON(w, map[string]any{
			"spreadsheetId":  "sheet-123",
			"spreadsheetUrl": "https://docs.google.com/spreadsheets/d/sheet-123/edit",
			"sheets":         []any{},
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
			tab := sheetRange
			if index := strings.Index(tab, "!"); index >= 0 {
				tab = tab[:index]
			}
			rows := f.values[tab]
			if rows == nil {
				rows = [][]any{}
			}
			valueRanges = append(valueRanges, map[string]any{"range": tab + "!A1:Z", "values": rows})
		}
		writeJSON(w, map[string]any{"valueRanges": valueRanges})
	case r.URL.Path == "/v4/spreadsheets/sheet-123/values:batchUpdate" && r.Method == http.MethodPost:
		var payload map[string]any
		_ = json.NewDecoder(r.Body).Decode(&payload)
		f.lastBody = payload
		writeJSON(w, map[string]any{})
	case strings.HasPrefix(r.URL.Path, "/v4/spreadsheets/sheet-123/values/") && r.Method == http.MethodPut:
		var payload map[string]any
		_ = json.NewDecoder(r.Body).Decode(&payload)
		f.lastBody = payload
		writeJSON(w, map[string]any{})
	case strings.HasPrefix(r.URL.Path, "/drive/v3/files/sheet-123") && r.Method == http.MethodGet:
		writeJSON(w, map[string]any{"owners": []any{map[string]any{"emailAddress": "owner@example.com", "displayName": "Owner"}}})
	default:
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"code":404,"message":"not found"}}`))
	}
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
		if query.Get("code_challenge_method") != "S256" {
			t.Errorf("code_challenge_method = %q", query.Get("code_challenge_method"))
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

func newTestService(t *testing.T, fake *fakeGoogle, secrets *fakeSecrets, server *httptest.Server) *Service {
	t.Helper()
	return New(secrets, Config{
		ClientID:      "client-id",
		ClientSecret:  "client-secret",
		AuthURL:       server.URL + "/o/oauth2/auth",
		TokenURL:      server.URL + "/token",
		SheetsBaseURL: server.URL,
		DriveBaseURL:  server.URL,
		HTTPClient:    server.Client(),
		OpenBrowser:   fake.browser(t),
		Now:           func() time.Time { return time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC) },
		Sleep:         func(time.Duration) {},
	})
}

func TestOAuthAndSheetsSpike(t *testing.T) {
	fake := newFakeGoogle()
	server := httptest.NewServer(fake)
	defer server.Close()
	secrets := newFakeSecrets()
	service := newTestService(t, fake, secrets, server)
	ctx := context.Background()

	if !service.IsConfigured() {
		t.Fatal("service should be configured")
	}
	if _, err := service.Connect(ctx); err != nil {
		t.Fatalf("connect: %v", err)
	}
	if stored, ok := secrets.values[key(KeychainService, RefreshTokenAccount)]; !ok || stored != "refresh-token" {
		t.Fatalf("refresh token not stored in keychain: %q", stored)
	}

	// Force a refresh to prove the keychain token is used.
	service.invalidateAccess()
	token, err := service.AccessToken(ctx)
	if err != nil || token != "access-token" {
		t.Fatalf("refresh access token = %q, %v", token, err)
	}
	if !fake.refreshUsed {
		t.Fatal("refresh_token grant was not used")
	}

	sheet, err := service.CreateSpreadsheet(ctx, SpreadsheetTitle, []string{"accounts", "categories", "transactions", SpreadsheetTabMeta})
	if err != nil {
		t.Fatalf("create spreadsheet: %v", err)
	}
	if sheet.ID != "sheet-123" || !strings.Contains(sheet.URL, "sheet-123") {
		t.Fatalf("unexpected spreadsheet: %+v", sheet)
	}
	if fake.title != SpreadsheetTitle {
		t.Fatalf("title = %q", fake.title)
	}
	if err := service.EnsureTabs(ctx, sheet.ID, []string{"accounts", "loans"}); err != nil {
		t.Fatalf("ensure tabs: %v", err)
	}
	if !fake.tabs["loans"] {
		t.Fatal("loans tab was not added")
	}

	email, err := service.OwnerEmail(ctx, sheet.ID)
	if err != nil {
		t.Fatalf("owner email: %v", err)
	}
	if email != "owner@example.com" {
		t.Fatalf("email = %q", email)
	}

	rows := [][]string{
		{"acct-1", "2026-12-13T12:00:00Z", "0", "Cash", "cash", "", "", "0", "BDT", "0", "0", "2026-12-13T12:00:00Z"},
	}
	if err := service.AppendValues(ctx, sheet.ID, "accounts", rows); err != nil {
		t.Fatalf("append: %v", err)
	}
	values, err := service.BatchGetValues(ctx, sheet.ID, []string{"accounts"})
	if err != nil {
		t.Fatalf("batch get: %v", err)
	}
	if len(values["accounts"]) != 1 || len(values["accounts"][0]) != len(rows[0]) {
		t.Fatalf("batch get rows = %#v", values)
	}
	if values["accounts"][0][3] != "Cash" {
		t.Fatalf("cell = %q", values["accounts"][0][3])
	}

	if err := service.BatchUpdateValues(ctx, sheet.ID, []ValueRange{{Range: "accounts!A2:C2", Values: [][]string{{"acct-1", "2026-12-13T12:30:00Z", "0"}}}}); err != nil {
		t.Fatalf("batch update: %v", err)
	}
	if fake.lastBody == nil || fake.lastBody["valueInputOption"] != "RAW" {
		t.Fatalf("batch update body = %#v", fake.lastBody)
	}
	if err := service.SetValues(ctx, sheet.ID, "accounts!A1:C1", rows); err != nil {
		t.Fatalf("set values: %v", err)
	}

	if err := service.Disconnect(); err != nil {
		t.Fatalf("disconnect: %v", err)
	}
	if service.RefreshTokenStored() {
		t.Fatal("refresh token still present after disconnect")
	}
	if _, err := service.AccessToken(ctx); !errors.Is(err, ErrNotConnected) {
		t.Fatalf("access token after disconnect = %v", err)
	}
}

func TestClientNotConfigured(t *testing.T) {
	service := New(newFakeSecrets(), Config{})
	if service.IsConfigured() {
		t.Fatal("empty config should not be configured")
	}
	if _, err := service.Connect(context.Background()); !errors.Is(err, ErrClientNotConfigured) {
		t.Fatalf("connect = %v", err)
	}
}

func TestCellString(t *testing.T) {
	cases := []struct {
		value any
		want  string
	}{
		{nil, ""},
		{"hello", "hello"},
		{true, "true"},
		{false, "false"},
		{float64(123400), "123400"},
		{json.Number("42"), "42"},
	}
	for _, tc := range cases {
		if got := cellString(tc.value); got != tc.want {
			t.Fatalf("cellString(%v) = %q, want %q", tc.value, got, tc.want)
		}
	}
}

func TestBackoffDelay(t *testing.T) {
	if got := backoffDelay(0, 2*time.Second); got != 2*time.Second {
		t.Fatalf("retry-after = %v", got)
	}
	if got := backoffDelay(2, 0); got < 2*time.Second {
		t.Fatalf("backoff too small: %v", got)
	}
}

func TestAPIErrorMessage(t *testing.T) {
	err := parseAPIError(403, []byte(`{"error":{"code":403,"message":"PERMISSION_DENIED","status":"PERMISSION_DENIED"}}`))
	var apiError *APIError
	if !errors.As(err, &apiError) {
		t.Fatalf("unexpected error type: %T", err)
	}
	if apiError.Status != 403 || apiError.Code != "PERMISSION_DENIED" {
		t.Fatalf("unexpected error: %+v", apiError)
	}
	if !strings.Contains(err.Error(), "PERMISSION_DENIED") {
		t.Fatalf("error text = %q", err.Error())
	}
}
