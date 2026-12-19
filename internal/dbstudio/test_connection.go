package dbstudio

import (
	"context"
	"fmt"
	"time"

	"decora/internal/databases"
)

type TestResult struct {
	OK         bool   `json:"ok"`
	Message    string `json:"message"`
	DurationMs int64  `json:"durationMs"`
}

// TestConnection opens the saved connection and performs a real trivial query.
// It reports success only when both the connection and query succeed.
func (s *Service) TestConnection(ctx context.Context, id string) (TestResult, error) {
	creds, err := s.databases.Credentials(ctx, id)
	if err != nil {
		return TestResult{}, err
	}
	return s.testCredentials(ctx, creds)
}

// TestDraft tests unsaved form values (or edited values for an existing record)
// without writing anything to SQLite or the keychain.
func (s *Service) TestDraft(ctx context.Context, id string, in databases.Input) (TestResult, error) {
	creds, err := s.databases.DraftCredentials(ctx, id, in)
	if err != nil {
		return TestResult{}, err
	}
	return s.testCredentials(ctx, creds)
}

func (s *Service) testCredentials(ctx context.Context, creds databases.Credentials) (TestResult, error) {
	start := time.Now()
	qctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	h, err := s.openCredentials(qctx, creds, "")
	if err != nil {
		return TestResult{}, err
	}
	defer h.cleanup()
	rows, err := h.db.QueryContext(qctx, "SELECT 1")
	if err != nil {
		return TestResult{}, friendlyConnectionError(err, creds)
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return TestResult{}, friendlyConnectionError(err, creds)
		}
		return TestResult{}, fmt.Errorf("The database connected but did not return a result for SELECT 1. Check the server health.")
	}
	var one any
	if err := rows.Scan(&one); err != nil {
		return TestResult{}, friendlyConnectionError(err, creds)
	}
	if err := rows.Err(); err != nil {
		return TestResult{}, friendlyConnectionError(err, creds)
	}
	ms := time.Since(start).Milliseconds()
	return TestResult{OK: true, Message: fmt.Sprintf("Connected successfully — the database answered SELECT 1 in %d ms.", ms), DurationMs: ms}, nil
}
