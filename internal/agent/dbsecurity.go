package agent

import (
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"

	"decora/internal/dbstudio"
)

const (
	providerMaxRows  = 25
	providerMaxBytes = 12000
)

var (
	sensitiveColumnRe = regexp.MustCompile(`(?i)(pass(word|wd)|pwd|secret|token|hash|salt|phone|mobile|email|e_mail|ssn|nid|national|passport|card|cvv|iban|api[_-]?key|private[_-]?key|access[_-]?key|auth|session|cookie)`)
	blocklistEntryRe  = regexp.MustCompile(`^[a-z0-9_.*-]+$`)
	blocklistPartRe   = regexp.MustCompile(`^[a-z0-9_*-]+$`)
)

// normalizeSensitiveBlocklist trims/dedupes owner-entered table/column entries.
// Syntax: table, table.column or schema.table.column.
func normalizeSensitiveBlocklist(entries []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, raw := range entries {
		for _, part := range strings.FieldsFunc(raw, func(r rune) bool {
			return r == '\n' || r == '\r' || r == ',' || r == ';'
		}) {
			entry := strings.ToLower(strings.TrimSpace(part))
			entry = strings.Trim(entry, "`\"' ")
			if entry == "" {
				continue
			}
			if len(entry) > 120 || !blocklistEntryRe.MatchString(entry) {
				continue
			}
			valid := true
			segments := strings.Split(entry, ".")
			if len(segments) < 1 || len(segments) > 3 {
				valid = false
			}
			for _, segment := range segments {
				if segment == "" || !blocklistPartRe.MatchString(segment) {
					valid = false
				}
			}
			if !valid || seen[entry] {
				continue
			}
			seen[entry] = true
			out = append(out, entry)
			if len(out) >= 100 {
				return out
			}
		}
	}
	return out
}

func blocklistSegments(blocklist []string) [][]string {
	out := make([][]string, 0, len(blocklist))
	for _, entry := range blocklist {
		segments := strings.Split(strings.ToLower(strings.TrimSpace(entry)), ".")
		clean := make([]string, 0, len(segments))
		for _, segment := range segments {
			segment = strings.Trim(segment, "`\"' ")
			if segment != "" {
				clean = append(clean, segment)
			}
		}
		if len(clean) > 0 {
			out = append(out, clean)
		}
	}
	return out
}

func schemaEquals(a, b string) bool {
	a, b = strings.ToLower(strings.TrimSpace(a)), strings.ToLower(strings.TrimSpace(b))
	return a == "" || a == b || a == "*"
}

// tableReferencedByBlocklist is intentionally strict for database_tables: a
// table is hidden when either the table or any of its columns is blocked.
func tableReferencedByBlocklist(blocklist []string, schema, table string) bool {
	t := strings.ToLower(strings.TrimSpace(table))
	s := strings.ToLower(strings.TrimSpace(schema))
	for _, segments := range blocklistSegments(blocklist) {
		switch len(segments) {
		case 1:
			if segments[0] == t || segments[0] == "*" {
				return true
			}
		case 2:
			if segments[0] == t || (segments[1] == t && schemaEquals(segments[0], s)) {
				return true
			}
		case 3:
			if segments[1] == t && schemaEquals(segments[0], s) {
				return true
			}
		}
	}
	return false
}

func columnBlockedByBlocklist(blocklist []string, table, column string) bool {
	t := strings.ToLower(strings.TrimSpace(table))
	c := strings.ToLower(strings.TrimSpace(column))
	for _, segments := range blocklistSegments(blocklist) {
		switch len(segments) {
		case 1:
			if segments[0] == c || segments[0] == "*" {
				return true
			}
		case 2:
			if (segments[0] == t || segments[0] == "*") && (segments[1] == c || segments[1] == "*") {
				return true
			}
		case 3:
			if (segments[1] == t || segments[1] == "*") && (segments[2] == c || segments[2] == "*") {
				return true
			}
		}
	}
	return false
}

func columnReferencedByBlocklist(blocklist []string, column string) bool {
	c := strings.ToLower(strings.TrimSpace(column))
	for _, segments := range blocklistSegments(blocklist) {
		if len(segments) >= 2 && segments[len(segments)-1] == c {
			return true
		}
	}
	return false
}

func sensitiveColumnName(name string) bool {
	return sensitiveColumnRe.MatchString(strings.TrimSpace(name))
}

// validateSensitiveSQL refuses queries that reference a blocked table or
// column. It is conservative: SELECT * from a table with blocked columns is
// refused because the star could read those columns.
func validateSensitiveSQL(statement string, blocklist []string) error {
	if len(blocklist) == 0 {
		return nil
	}
	tokens, err := tokenizeSQL(statement)
	if err != nil {
		return err
	}
	words := map[string]bool{}
	star := false
	for _, token := range tokens {
		switch token.Kind {
		case "word", "ident":
			words[strings.ToLower(token.Text)] = true
			words[strings.ToLower(strings.Trim(token.Text, "`\"[]"))] = true
		case "punct":
			if token.Text == "*" {
				star = true
			}
		}
	}
	for _, segments := range blocklistSegments(blocklist) {
		switch len(segments) {
		case 1:
			if words[segments[0]] {
				return fmt.Errorf("query references sensitive blocked table/column %q", segments[0])
			}
		case 2:
			table, column := segments[0], segments[1]
			if table == "*" && words[column] {
				return fmt.Errorf("query references sensitive blocked column %q", column)
			}
			if table != "*" && words[table] {
				if column == "*" {
					return fmt.Errorf("query references sensitive blocked table %q", table)
				}
				if words[column] || star {
					return fmt.Errorf("query references sensitive blocked column %q", table+"."+column)
				}
			}
		case 3:
			table, column := segments[1], segments[2]
			if (table == "*" || words[table]) && (column == "*" || words[column] || star) {
				return fmt.Errorf("query references sensitive blocked column %q", strings.Join(segments, "."))
			}
		}
	}
	return nil
}

var terminalCredentialPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)(^|[\s/'"=;|&])\.env(\.[A-Za-z0-9_-]+)?($|[\s'"|&;])`),
	regexp.MustCompile(`(?i)(^|[\s/'"=;|&])\.pgpass($|[\s'"|&;])`),
	regexp.MustCompile(`(?i)(^|[\s/'"=;|&])\.my\.cnf($|[\s'"|&;])`),
	regexp.MustCompile(`(?i)(^|[\s/'"=;|&])pg_service\.conf($|[\s'"|&;])`),
	regexp.MustCompile(`(?i)(^|[\s/'"=;|&])wp-config(-sample)?\.php($|[\s'"|&;])`),
	regexp.MustCompile(`(?i)(^|[\s/'"=;|&])(config/)?database\.php($|[\s'"|&;])`),
	regexp.MustCompile(`(?i)(^|[\s/'"=;|&])credentials\.json($|[\s'"|&;])`),
	regexp.MustCompile(`(?i)(^|[\s/'"=;|&])service[-_]?account[^/\s]*\.json($|[\s'"|&;])`),
	regexp.MustCompile(`(?i)(^|[\s/'"=;|&])secrets?\.(json|ya?ml)($|[\s'"|&;])`),
	regexp.MustCompile(`(?i)(^|[\s/'"=;|&])id_(rsa|ed25519|ecdsa|dsa)($|[\s'"|&;])`),
	regexp.MustCompile(`(?i)\bprintenv\b`),
	regexp.MustCompile(`(?i)(^|[;&|]\s*)env(\s|$)`),
}

func isSensitiveCredentialPath(filePath string) bool {
	clean := strings.ToLower(path.Clean(strings.TrimSpace(filePath)))
	if clean == "" || clean == "." {
		return false
	}
	base := path.Base(clean)
	switch {
	case base == ".env", strings.HasPrefix(base, ".env."), base == ".envrc":
		return true
	case base == ".pgpass", base == ".my.cnf", base == "pgpass.conf", base == ".pg_service.conf":
		return true
	case base == "wp-config.php", base == "wp-config-sample.php":
		return true
	case base == "database.php", strings.HasSuffix(clean, "/config/database.php"):
		return true
	case base == "credentials.json", base == "secrets.json", base == "secrets.yml", base == "secrets.yaml":
		return true
	case strings.HasPrefix(base, "service-account") && strings.HasSuffix(base, ".json"):
		return true
	case strings.HasPrefix(base, "serviceaccount") && strings.HasSuffix(base, ".json"):
		return true
	case base == "id_rsa" || base == "id_ed25519" || base == "id_ecdsa" || base == "id_dsa":
		return true
	case strings.HasSuffix(base, ".pem") || strings.HasSuffix(base, ".key") || strings.HasSuffix(base, ".p12") || strings.HasSuffix(base, ".pfx"):
		return true
	}
	return false
}

func validateTerminalCredentialCommand(command string) error {
	for _, pattern := range terminalCredentialPatterns {
		if pattern.MatchString(command) {
			return fmt.Errorf("command blocked: Decora Chat cannot read .env, database credential files or private keys through terminal_exec; ask the owner to inspect them in Decora")
		}
	}
	return nil
}

func redactPIIString(value string) string {
	out := RedactSecrets(value)
	out = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`).ReplaceAllString(out, "[masked email]")
	out = regexp.MustCompile(`\+?\d[\d\-\s]{8,14}\d`).ReplaceAllStringFunc(out, func(match string) string {
		digits := 0
		for _, r := range match {
			if r >= '0' && r <= '9' {
				digits++
			}
		}
		if digits >= 9 {
			return "[masked phone]"
		}
		return match
	})
	return out
}

func maskCellValue(value any) any {
	switch typed := value.(type) {
	case nil:
		return nil
	case string:
		return redactPIIString(typed)
	case []byte:
		return redactPIIString(string(typed))
	default:
		if bytes, err := json.Marshal(typed); err == nil {
			return redactPIIString(string(bytes))
		}
		return "[masked]"
	}
}

// providerSafeDatabaseResult masks sensitive columns and hard-caps rows AND
// total bytes before a database result is sent back to an AI provider.
func providerSafeDatabaseResult(result dbstudio.QueryResult, blocklist []string) (dbstudio.QueryResult, bool) {
	clean := dbstudio.QueryResult{
		Columns: append([]string{}, result.Columns...), Rows: [][]any{},
		RowsAffected: result.RowsAffected, Message: result.Message, DurationMs: result.DurationMs,
	}
	originalRows := len(result.Rows)
	maskedColumns := []bool{}
	for _, column := range clean.Columns {
		maskedColumns = append(maskedColumns, sensitiveColumnName(column) || columnReferencedByBlocklist(blocklist, column))
	}
	truncated := false
	maxRows := result.Rows
	if len(maxRows) > providerMaxRows {
		maxRows = maxRows[:providerMaxRows]
		truncated = true
	}
	for _, row := range maxRows {
		next := make([]any, len(clean.Columns))
		for i := range clean.Columns {
			var value any
			if i < len(row) {
				value = row[i]
			}
			if maskedColumns[i] {
				if value == nil {
					next[i] = nil
				} else {
					next[i] = "[masked]"
				}
			} else {
				next[i] = maskCellValue(value)
			}
		}
		clean.Rows = append(clean.Rows, next)
	}
	// Byte cap: shrink rows from the end until valid JSON fits.
	for len(clean.Rows) > 0 {
		raw, _ := json.Marshal(clean)
		if len(raw) <= providerMaxBytes {
			break
		}
		clean.Rows = clean.Rows[:len(clean.Rows)-1]
		truncated = true
	}
	if len(clean.Rows) == 0 && len(result.Rows) > 0 {
		// Even metadata alone exceeded the cap; keep a minimal safe summary.
		clean.Columns = []string{}
		clean.Rows = [][]any{}
	}
	raw, _ := json.Marshal(clean)
	if len(raw) > providerMaxBytes {
		clean = dbstudio.QueryResult{Columns: []string{}, Rows: [][]any{}, RowsAffected: result.RowsAffected, Message: "provider copy omitted (metadata exceeded byte cap)", DurationMs: result.DurationMs}
	}
	suffix := ""
	if truncated || len(clean.Rows) < originalRows {
		suffix = fmt.Sprintf(" (provider copy limited to %d of %d rows, sensitive columns masked)", len(clean.Rows), originalRows)
	} else {
		suffix = " (sensitive columns masked)"
	}
	clean.Message = strings.TrimSpace(clean.Message + suffix)
	if len(clean.Message) > 240 {
		clean.Message = clean.Message[:240] + "…"
	}
	return clean, truncated
}

func maskGenericValue(value any, keyName string, blocklist []string) any {
	if keyName != "" && (sensitiveColumnName(keyName) || columnReferencedByBlocklist(blocklist, keyName)) {
		if value == nil {
			return nil
		}
		return "[masked]"
	}
	switch typed := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(typed))
		keys := make([]string, 0, len(typed))
		for key := range typed {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			out[key] = maskGenericValue(typed[key], key, blocklist)
		}
		return out
	case []any:
		out := make([]any, len(typed))
		for i, item := range typed {
			out[i] = maskGenericValue(item, keyName, blocklist)
		}
		return out
	case string:
		return redactPIIString(typed)
	case nil, bool, float64:
		return typed
	default:
		return redactPIIString(fmt.Sprint(typed))
	}
}

// providerSafeToolJSON returns the minimized provider copy of any read tool
// result. Database query results get database-specific row/byte caps.
func providerSafeToolJSON(result any, blocklist []string) string {
	switch typed := result.(type) {
	case dbstudio.QueryResult:
		safe, _ := providerSafeDatabaseResult(typed, blocklist)
		raw, _ := json.Marshal(safe)
		return string(raw)
	case *dbstudio.QueryResult:
		if typed != nil {
			safe, _ := providerSafeDatabaseResult(*typed, blocklist)
			raw, _ := json.Marshal(safe)
			return string(raw)
		}
	}
	raw, _ := json.Marshal(result)
	var generic any
	if err := json.Unmarshal(raw, &generic); err == nil {
		masked := maskGenericValue(generic, "", blocklist)
		raw, _ = json.Marshal(masked)
	}
	text := redactPIIString(string(raw))
	if len(text) > providerMaxBytes {
		return fmt.Sprintf(`{"truncated":true,"note":"Provider copy truncated to %d bytes; ask the owner for richer details in Decora.","preview":%q}`,
			providerMaxBytes, text[:providerMaxBytes-600])
	}
	return text
}

func readResultRows(result any) int {
	switch typed := result.(type) {
	case dbstudio.QueryResult:
		if len(typed.Columns) > 0 {
			return len(typed.Rows)
		}
		return int(typed.RowsAffected)
	case *dbstudio.QueryResult:
		if typed != nil {
			return readResultRows(*typed)
		}
	case []dbstudio.TableInfo:
		return len(typed)
	}
	raw, err := json.Marshal(result)
	if err != nil {
		return 0
	}
	var generic any
	if err := json.Unmarshal(raw, &generic); err != nil {
		return 0
	}
	switch typed := generic.(type) {
	case []any:
		return len(typed)
	case map[string]any:
		for _, key := range []string{"rows", "items", "tables", "processes", "entries", "files", "services"} {
			if list, ok := typed[key].([]any); ok {
				return len(list)
			}
		}
	}
	return 0
}
