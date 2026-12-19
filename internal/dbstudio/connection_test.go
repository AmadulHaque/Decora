package dbstudio

import (
	"context"
	"testing"
	"time"

	"decora/internal/databases"
)

func TestFriendlyConnectionErrorsArePlainAndNeverLeakPassword(t *testing.T) {
	creds := databases.Credentials{Host: "db.example.com", Port: 5432, DatabaseName: "app", Password: "s3cret-pw"}
	cases := []struct{ raw, want string }{
		{"dial tcp 10.0.0.5:5432: connect: connection refused", "refused the connection"},
		{"dial tcp: lookup db.example.com: no such host", "could not be found"},
		{"pq: password authentication failed for user app s3cret-pw", "rejected the username or password"},
		{"Error 1045 (28000): Access denied for user app using s3cret-pw", "rejected the username or password"},
		{"database \"app\" does not exist", "was not found on this server"},
		{"x509: certificate signed by unknown authority", "TLS connection failed"},
		{"ssh: handshake failed: unable to authenticate", "SSH tunnel"},
		{context.DeadlineExceeded.Error(), "timed out"},
	}
	for _, tc := range cases {
		err := friendlyConnectionError(errorString(tc.raw), creds)
		if err == nil || !contains(err.Error(), tc.want) {
			t.Errorf("raw %q -> %v, want %q", tc.raw, err, tc.want)
		}
		if contains(err.Error(), "s3cret-pw") {
			t.Errorf("password leaked in %q", err.Error())
		}
	}
}

type errorString string

func (e errorString) Error() string { return string(e) }

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestFriendlyConnectionTimeoutContext(t *testing.T) {
	err := friendlyConnectionError(context.DeadlineExceeded, databases.Credentials{Host: "127.0.0.1", Port: 1})
	_ = time.Second
	if err == nil || !contains(err.Error(), "timed out") {
		t.Fatalf("err = %v", err)
	}
}
