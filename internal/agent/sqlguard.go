package agent

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

type sqlToken struct {
	Text  string
	Upper string
	Kind  string // word, ident, string, number, punct, semicolon
	Start int
	End   int
}

var dollarTagRe = regexp.MustCompile(`^\$[A-Za-z_][A-Za-z0-9_]*\$|^\$\$`)

func tokenizeSQL(statement string) ([]sqlToken, error) {
	tokens := []sqlToken{}
	i := 0
	n := len(statement)
	for i < n {
		c := statement[i]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' {
			i++
			continue
		}
		if i+1 < n && c == '-' && statement[i+1] == '-' {
			i += 2
			for i < n && statement[i] != '\n' {
				i++
			}
			continue
		}
		if i+1 < n && c == '/' && statement[i+1] == '*' {
			end := strings.Index(statement[i+2:], "*/")
			if end < 0 {
				return nil, errors.New("unterminated SQL comment")
			}
			i += 2 + end + 2
			continue
		}
		if c == '\'' {
			start := i
			i++
			closed := false
			for i < n {
				if statement[i] == '\'' {
					if i+1 < n && statement[i+1] == '\'' {
						i += 2
						continue
					}
					i++
					closed = true
					break
				}
				if statement[i] == '\\' && i+1 < n {
					i += 2
					continue
				}
				i++
			}
			if !closed {
				return nil, errors.New("unterminated SQL string")
			}
			tokens = append(tokens, sqlToken{Text: statement[start:i], Kind: "string", Start: start, End: i})
			continue
		}
		if c == '"' || c == '`' || c == '[' {
			closeChar := byte('"')
			if c == '`' {
				closeChar = '`'
			} else if c == '[' {
				closeChar = ']'
			}
			start := i
			i++
			closed := false
			content := strings.Builder{}
			for i < n {
				if statement[i] == closeChar {
					if closeChar != ']' && i+1 < n && statement[i+1] == closeChar {
						content.WriteByte(closeChar)
						i += 2
						continue
					}
					i++
					closed = true
					break
				}
				content.WriteByte(statement[i])
				i++
			}
			if !closed {
				return nil, errors.New("unterminated quoted SQL identifier")
			}
			tokens = append(tokens, sqlToken{Text: statement[start:i], Upper: strings.ToUpper(strings.TrimSpace(content.String())), Kind: "ident", Start: start, End: i})
			continue
		}
		if c == '$' {
			if tag := dollarTagRe.FindString(statement[i:]); tag != "" {
				start := i
				closeAt := strings.Index(statement[i+len(tag):], tag)
				if closeAt < 0 {
					return nil, errors.New("unterminated dollar-quoted SQL string")
				}
				i += len(tag) + closeAt + len(tag)
				tokens = append(tokens, sqlToken{Text: statement[start:i], Kind: "string", Start: start, End: i})
				continue
			}
		}
		if c == ';' {
			tokens = append(tokens, sqlToken{Text: ";", Upper: ";", Kind: "semicolon", Start: i, End: i + 1})
			i++
			continue
		}
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || c == '_' {
			start := i
			for i < n {
				ch := statement[i]
				if (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') || ch == '_' || ch == '$' {
					i++
					continue
				}
				break
			}
			text := statement[start:i]
			tokens = append(tokens, sqlToken{Text: text, Upper: strings.ToUpper(text), Kind: "word", Start: start, End: i})
			continue
		}
		if c >= '0' && c <= '9' {
			start := i
			for i < n && ((statement[i] >= '0' && statement[i] <= '9') || statement[i] == '.' || statement[i] == 'x' || statement[i] == 'X') {
				i++
			}
			tokens = append(tokens, sqlToken{Text: statement[start:i], Upper: strings.ToUpper(statement[start:i]), Kind: "number", Start: start, End: i})
			continue
		}
		// Two-char operators are kept separate enough for validation; single
		// punctuation characters are sufficient to spot assignments and parens.
		tokens = append(tokens, sqlToken{Text: string(c), Upper: string(c), Kind: "punct", Start: i, End: i + 1})
		i++
	}
	return tokens, nil
}

func singleStatementTokens(statement string) ([]sqlToken, error) {
	if strings.TrimSpace(statement) == "" {
		return nil, errors.New("SQL statement is empty")
	}
	tokens, err := tokenizeSQL(statement)
	if err != nil {
		return nil, err
	}
	trimmed := tokens
	if len(trimmed) > 0 && trimmed[len(trimmed)-1].Kind == "semicolon" {
		trimmed = trimmed[:len(trimmed)-1]
	}
	for _, token := range trimmed {
		if token.Kind == "semicolon" {
			return nil, errors.New("multiple SQL statements in one query are not allowed")
		}
	}
	if len(trimmed) == 0 {
		return nil, errors.New("SQL statement is empty")
	}
	return trimmed, nil
}

var sqlForbiddenReadKeywords = map[string]bool{
	"INSERT": true, "UPDATE": true, "DELETE": true, "MERGE": true, "REPLACE": true,
	"CREATE": true, "DROP": true, "ALTER": true, "TRUNCATE": true, "RENAME": true,
	"GRANT": true, "REVOKE": true, "CALL": true, "DO": true, "COPY": true,
	"VACUUM": true, "ATTACH": true, "DETACH": true, "REINDEX": true, "CLUSTER": true,
	"REFRESH": true, "COMMENT": true, "SECURITY": true, "LOCK": true, "SHARE": true,
	"EXECUTE": true, "PREPARE": true, "DEALLOCATE": true, "DISCARD": true,
	"LISTEN": true, "NOTIFY": true, "UNLISTEN": true, "BEGIN": true, "COMMIT": true,
	"ROLLBACK": true, "SAVEPOINT": true, "RELEASE": true, "SET": true, "RESET": true,
	"LOAD": true, "CHECKPOINT": true, "INTO": true, "OUTFILE": true, "DUMPFILE": true,
}

var sqlReadOnlyPragmas = map[string]bool{
	"TABLE_INFO": true, "TABLE_XINFO": true, "INDEX_LIST": true, "INDEX_INFO": true,
	"INDEX_XINFO": true, "FOREIGN_KEY_LIST": true, "DATABASE_LIST": true,
	"COLLATION_LIST": true, "COMPILE_OPTIONS": true, "FUNCTION_LIST": true,
	"MODULE_LIST": true, "PRAGMA_LIST": true, "TABLE_LIST": true,
	"FOREIGN_KEY_CHECK": true,
}

func validateReadOnlyTokens(tokens []sqlToken) error {
	if len(tokens) == 0 {
		return errors.New("SQL statement is empty")
	}
	first := tokens[0].Upper
	if tokens[0].Kind != "word" {
		return errors.New("SQL statement must start with a read-only keyword")
	}
	switch first {
	case "SELECT", "VALUES", "TABLE":
		return validateSelectTokens(tokens[1:])
	case "WITH":
		return validateWithTokens(tokens)
	case "SHOW", "DESCRIBE", "DESC":
		return nil
	case "EXPLAIN":
		return validateExplainTokens(tokens[1:])
	case "PRAGMA":
		return validatePragmaTokens(tokens[1:])
	default:
		return fmt.Errorf("only read-only SELECT / SHOW / EXPLAIN / WITH / PRAGMA queries are allowed (got %s)", tokens[0].Text)
	}
}

func validateSelectTokens(tokens []sqlToken) error {
	for _, token := range tokens {
		if token.Kind != "word" {
			continue
		}
		if sqlForbiddenReadKeywords[token.Upper] {
			return fmt.Errorf("read-only SQL may not contain %s", token.Upper)
		}
	}
	return nil
}

func validateWithTokens(tokens []sqlToken) error {
	if err := validateSelectTokens(tokens[1:]); err != nil {
		return err
	}
	// A WITH query must read data: SELECT, VALUES or TABLE must appear.
	readable := false
	for _, token := range tokens[1:] {
		if token.Kind == "word" && (token.Upper == "SELECT" || token.Upper == "VALUES" || token.Upper == "TABLE") {
			readable = true
			break
		}
	}
	if !readable {
		return errors.New("WITH query must end in a read-only SELECT, VALUES or TABLE")
	}
	return nil
}

func validateExplainTokens(tokens []sqlToken) error {
	if len(tokens) == 0 {
		return errors.New("EXPLAIN requires a statement")
	}
	for _, token := range tokens {
		if token.Kind == "word" && token.Upper == "ANALYZE" {
			return errors.New("EXPLAIN ANALYZE is not allowed for read-only queries")
		}
	}
	// Skip optional EXPLAIN options: (FORMAT JSON), QUERY PLAN, etc. Find the
	// first read-only query keyword and validate the rest.
	start := -1
	for i, token := range tokens {
		if token.Kind != "word" {
			continue
		}
		switch token.Upper {
		case "SELECT", "WITH", "SHOW", "VALUES", "TABLE", "DESCRIBE", "DESC":
			start = i
		}
		if start >= 0 {
			break
		}
		if sqlForbiddenReadKeywords[token.Upper] {
			return fmt.Errorf("read-only SQL may not contain %s", token.Upper)
		}
	}
	if start < 0 {
		return errors.New("EXPLAIN must describe a read-only query")
	}
	return validateReadOnlyTokens(tokens[start:])
}

func validatePragmaTokens(tokens []sqlToken) error {
	if len(tokens) == 0 {
		return errors.New("PRAGMA requires a pragma name")
	}
	for _, token := range tokens {
		if token.Kind == "punct" && token.Text == "=" {
			return errors.New("PRAGMA assignments are not allowed in read-only queries")
		}
	}
	index := 0
	if len(tokens) >= 3 && tokens[1].Kind == "punct" && tokens[1].Text == "." {
		index = 2
	}
	if index >= len(tokens) || tokens[index].Kind != "word" {
		return errors.New("PRAGMA requires a pragma name")
	}
	name := tokens[index].Upper
	if !sqlReadOnlyPragmas[name] {
		return fmt.Errorf("PRAGMA %s is not on the read-only allowlist", tokens[index].Text)
	}
	return nil
}

// validateReadOnlySQL is the strict read-only gate for database_query.
func validateReadOnlySQL(statement string) error {
	tokens, err := singleStatementTokens(statement)
	if err != nil {
		return err
	}
	return validateReadOnlyTokens(tokens)
}

// validateSingleStatement blocks multi-statement execution for database_execute.
func validateSingleStatement(statement string) error {
	_, err := singleStatementTokens(statement)
	return err
}

type writeAnalysis struct {
	Kind        string
	Table       string
	HasWhere    bool
	WhereClause string
	Destructive bool
	Risk        string
	DeletePerm  bool
}

// analyzeWriteSQL inspects a single write statement without executing it.
func analyzeWriteSQL(statement string) writeAnalysis {
	result := writeAnalysis{Kind: "", Risk: RiskHigh}
	tokens, err := singleStatementTokens(statement)
	if err != nil || len(tokens) == 0 {
		result.Destructive = true
		result.Risk = RiskCritical
		return result
	}
	depth := 0
	mainIndex := 0
	if tokens[0].Kind == "word" && tokens[0].Upper == "WITH" {
		for i, token := range tokens {
			if token.Kind == "punct" && token.Text == "(" {
				depth++
			} else if token.Kind == "punct" && token.Text == ")" {
				if depth > 0 {
					depth--
				}
			}
			if depth == 0 && i > 0 && token.Kind == "word" {
				switch token.Upper {
				case "INSERT", "UPDATE", "DELETE", "REPLACE", "MERGE":
					mainIndex = i
					goto found
				}
			}
		}
		return result
	}
found:
	result.Kind = tokens[mainIndex].Upper
	rest := tokens[mainIndex+1:]
	tableFrom := mainIndex + 1
	tableTo := tableFrom
	switch result.Kind {
	case "UPDATE":
		tableTo = tableFrom
		if tableTo < len(tokens) && tokens[tableTo].Kind == "word" && tokens[tableTo].Upper == "ONLY" {
			tableTo++
		}
		if tableTo < len(tokens) {
			start := tokens[tableTo].Start
			end := tokens[tableTo].End
			tableTo++
			if tableTo+1 < len(tokens) && tokens[tableTo].Kind == "punct" && tokens[tableTo].Text == "." {
				end = tokens[tableTo+1].End
				tableTo += 2
			}
			result.Table = strings.TrimSpace(statement[start:end])
		}
	case "DELETE":
		if len(rest) > 0 && rest[0].Kind == "word" && rest[0].Upper == "FROM" {
			idx := mainIndex + 2
			if idx < len(tokens) && tokens[idx].Kind == "word" && tokens[idx].Upper == "ONLY" {
				idx++
			}
			if idx < len(tokens) {
				start := tokens[idx].Start
				end := tokens[idx].End
				idx++
				if idx+1 < len(tokens) && tokens[idx].Kind == "punct" && tokens[idx].Text == "." {
					end = tokens[idx+1].End
					idx += 2
				}
				result.Table = strings.TrimSpace(statement[start:end])
			}
		}
	case "DROP", "TRUNCATE", "ALTER", "REPLACE", "INSERT", "MERGE", "GRANT", "REVOKE", "CREATE":
		// Table extraction is not required for safety classification here.
	}
	// Find a top-level WHERE after the write target.
	depth = 0
	whereIndex := -1
	for i := mainIndex; i < len(tokens); i++ {
		token := tokens[i]
		if token.Kind == "punct" && token.Text == "(" {
			depth++
		} else if token.Kind == "punct" && token.Text == ")" {
			if depth > 0 {
				depth--
			}
		}
		if depth == 0 && token.Kind == "word" && token.Upper == "WHERE" {
			whereIndex = i
			break
		}
	}
	result.HasWhere = whereIndex >= 0
	if whereIndex >= 0 {
		end := len(statement)
		trimmed := strings.TrimSpace(statement)
		if strings.HasSuffix(trimmed, ";") {
			end = strings.LastIndex(statement, ";")
		}
		if tokens[whereIndex].Start < end {
			result.WhereClause = strings.TrimSpace(statement[tokens[whereIndex].Start:end])
		}
	}
	switch result.Kind {
	case "DROP", "TRUNCATE", "DELETE", "UPDATE":
		result.DeletePerm = result.Kind == "DROP" || result.Kind == "TRUNCATE" || result.Kind == "DELETE"
		if result.Kind == "DELETE" || result.Kind == "UPDATE" {
			if !result.HasWhere {
				result.Destructive = true
				result.Risk = RiskCritical
			} else {
				result.Destructive = false
				result.Risk = RiskHigh
			}
		} else {
			result.Destructive = true
			result.Risk = RiskCritical
		}
	case "ALTER", "GRANT", "REVOKE":
		result.DeletePerm = true
		result.Destructive = false
		result.Risk = RiskHigh
	case "INSERT", "REPLACE", "MERGE", "CREATE":
		result.DeletePerm = result.Kind == "CREATE"
		result.Destructive = false
		result.Risk = RiskHigh
	default:
		// Unknown write shape: keep high risk and require delete permission.
		result.DeletePerm = true
		result.Destructive = true
		result.Risk = RiskCritical
	}
	return result
}

func summarizeSQLStatement(statement string, max int) string {
	clean := strings.Join(strings.Fields(strings.TrimSpace(statement)), " ")
	if max <= 0 {
		max = 140
	}
	if len(clean) > max {
		clean = clean[:max] + "…"
	}
	return clean
}
