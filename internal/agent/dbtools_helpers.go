package agent

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"decora/internal/backups"
	"decora/internal/databases"
)

func (s *Service) estimateAffectedRows(ctx context.Context, db databases.Database, schema, statement string) (int64, bool) {
	if s.deps.Studio == nil {
		return 0, false
	}
	analysis := analyzeWriteSQL(statement)
	if analysis.Table == "" {
		return 0, false
	}
	countSQL := "SELECT COUNT(*) AS count FROM " + analysis.Table
	if analysis.WhereClause != "" {
		countSQL += " " + analysis.WhereClause
	}
	res, err := s.deps.Studio.QueryReadOnly(ctx, db.ID, db.DatabaseName, schema, countSQL)
	if err != nil || len(res.Rows) == 0 || len(res.Rows[0]) == 0 {
		return 0, false
	}
	raw := strings.TrimSuffix(strings.TrimSpace(fmt.Sprint(res.Rows[0][0])), ".0")
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}

func (s *Service) findDatabaseBackupJob(ctx context.Context, serverID string, db databases.Database) *backups.Job {
	if s.deps.Backups == nil {
		return nil
	}
	jobs, err := s.deps.Backups.ListJobs(ctx)
	if err != nil {
		return nil
	}
	for i := range jobs {
		job := jobs[i]
		if job.ServerID != "" && job.ServerID != serverID {
			continue
		}
		if job.Type != "database" || job.DatabaseRef == nil {
			continue
		}
		if (job.DatabaseRef.DatabaseID != "" && job.DatabaseRef.DatabaseID == db.ID) ||
			strings.EqualFold(job.DatabaseRef.Database, db.DatabaseName) {
			return &job
		}
	}
	return nil
}

func validateNoDatabaseOverride(args map[string]any) error {
	if override := argString(args, "database_name"); override != "" {
		return errors.New("database_name override is not allowed; only the opted-in saved database connection can be used")
	}
	return nil
}

func isNoRowsErr(err error) bool {
	return errors.Is(err, sql.ErrNoRows)
}
