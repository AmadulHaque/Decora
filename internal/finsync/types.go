package finsync

import (
	"errors"
	"net/http"
	"time"
)

const (
	KeychainService     = "daystack.finance.google"
	RefreshTokenAccount = "refresh_token"

	DriveFileScope = "https://www.googleapis.com/auth/drive.file"

	SchemaVersion      = "1"
	SpreadsheetTitle   = "Daystack Finance"
	SpreadsheetTabMeta = "_meta"

	DefaultAuthURL       = "https://accounts.google.com/o/oauth2/v2/auth"
	DefaultTokenURL      = "https://oauth2.googleapis.com/token"
	DefaultSheetsBaseURL = "https://sheets.googleapis.com"
	DefaultDriveBaseURL  = "https://www.googleapis.com"
)

const (
	maxRetries = 3
)

var (
	ErrNotConnected        = errors.New("google_not_connected")
	ErrReconnectNeeded     = errors.New("google_reconnect_needed")
	ErrClientNotConfigured = errors.New("google_client_not_configured")
)

// Config controls the OAuth client and the Google endpoints. Empty fields use
// the production defaults; tests inject their own httptest servers.
type Config struct {
	ClientID      string
	ClientSecret  string
	AuthURL       string
	TokenURL      string
	SheetsBaseURL string
	DriveBaseURL  string
	HTTPClient    *http.Client
	OpenBrowser   func(url string) error
	Now           func() time.Time
	Sleep         func(time.Duration)
}

// SecretStore abstracts the OS keychain so tests can use memory.
type SecretStore interface {
	Set(service, user, secret string) error
	Get(service, user string) (string, error)
	Delete(service, user string) error
}

type Connection struct {
	Email string `json:"email"`
}

type Spreadsheet struct {
	ID    string `json:"id"`
	URL   string `json:"url"`
	Email string `json:"email"`
}

type ValueRange struct {
	Range  string     `json:"range"`
	Values [][]string `json:"values"`
}

// APIError is a non-retryable Google API failure.
type APIError struct {
	Status  int
	Code    string
	Message string
}

func (e *APIError) Error() string {
	if e.Code != "" {
		return "google api: " + e.Code + ": " + e.Message
	}
	return "google api: " + e.Message
}
