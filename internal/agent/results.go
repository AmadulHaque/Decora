package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
)

type resultBlock struct {
	Title string
	Body  string
	Lang  string
}

func (s *Service) appendActionResultMessage(ctx context.Context, serverID, conversationID, markdown, at string) {
	if strings.TrimSpace(conversationID) == "" || strings.TrimSpace(markdown) == "" {
		return
	}
	if at == "" {
		at = s.now().UTC().Format(time.RFC3339)
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO agent_messages
		(id, conversation_id, server_id, role, content, tokens_in, tokens_out, cost_usd, model, created_at)
		VALUES (?, ?, ?, 'assistant', ?, 0, 0, 0, '', ?)`,
		uuid.NewString(), conversationID, serverID, RedactSecrets(markdown), at); err != nil {
		return
	}
	_, _ = s.db.ExecContext(ctx, `UPDATE agent_conversations SET updated_at = ? WHERE id = ?`, at, conversationID)
}

func actionModuleLabel(id string) string {
	for _, module := range Modules {
		if module.ID == id {
			return module.Label
		}
	}
	if strings.TrimSpace(id) == "" {
		return "Server"
	}
	return humanizeKey(id)
}

func humanizeKey(key string) string {
	key = strings.TrimSpace(key)
	if key == "" {
		return "Value"
	}
	var parts []string
	var current []rune
	flush := func() {
		if len(current) > 0 {
			parts = append(parts, string(current))
			current = nil
		}
	}
	for i, r := range key {
		switch {
		case r == '_' || r == '-' || r == '.':
			flush()
		case unicode.IsUpper(r) && i > 0 && len(current) > 0:
			flush()
			current = append(current, r)
		default:
			current = append(current, r)
		}
	}
	flush()
	for i, part := range parts {
		runes := []rune(strings.ToLower(part))
		if len(runes) > 0 {
			runes[0] = unicode.ToUpper(runes[0])
		}
		parts[i] = string(runes)
	}
	return strings.Join(parts, " ")
}

func tableCell(value string) string {
	value = strings.TrimSpace(strings.ReplaceAll(value, "\r\n", "\n"))
	if value == "" {
		return "—"
	}
	value = strings.ReplaceAll(value, "\n", " ")
	value = strings.ReplaceAll(value, "|", "·")
	value = strings.Join(strings.Fields(value), " ")
	runes := []rune(value)
	if len(runes) > 140 {
		value = string(runes[:140]) + "…"
	}
	return value
}

func unescapeLiteralEscapes(value string) string {
	value = strings.ReplaceAll(value, `\r\n`, "\n")
	value = strings.ReplaceAll(value, `\n`, "\n")
	value = strings.ReplaceAll(value, `\t`, "\t")
	return value
}

func truncateResult(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit]) + "\n… output truncated …"
}

func fencedCode(lang, body string) string {
	fence := "```"
	if strings.Contains(body, "```") {
		fence = "````"
	}
	if strings.TrimSpace(lang) == "" {
		lang = "text"
	}
	return fence + lang + "\n" + strings.TrimRight(body, "\n") + "\n" + fence
}

func collectResult(prefix string, value any, rows *[][]string, blocks *[]resultBlock) {
	label := humanizeKey(prefix)
	switch typed := value.(type) {
	case map[string]any:
		keys := make([]string, 0, len(typed))
		for key := range typed {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			next := key
			if prefix != "" {
				next = prefix + " " + key
			}
			collectResult(next, typed[key], rows, blocks)
		}
	case []any:
		if len(typed) == 0 {
			*rows = append(*rows, []string{label, "None"})
			return
		}
		allScalar := true
		parts := make([]string, 0, len(typed))
		for _, item := range typed {
			switch item.(type) {
			case map[string]any, []any:
				allScalar = false
			default:
				parts = append(parts, tableCell(fmt.Sprintf("%v", item)))
			}
		}
		if allScalar {
			*rows = append(*rows, []string{label, strings.Join(parts, ", ")})
			return
		}
		pretty, _ := json.MarshalIndent(typed, "", "  ")
		*blocks = append(*blocks, resultBlock{Title: label, Body: truncateResult(string(pretty), 2400), Lang: "json"})
	case string:
		text := unescapeLiteralEscapes(typed)
		if strings.Contains(text, "\n") || len([]rune(text)) > 100 {
			*blocks = append(*blocks, resultBlock{Title: label, Body: truncateResult(text, 4000), Lang: "text"})
			return
		}
		*rows = append(*rows, []string{label, tableCell(text)})
	case float64:
		if typed == float64(int64(typed)) {
			*rows = append(*rows, []string{label, fmt.Sprintf("%d", int64(typed))})
		} else {
			*rows = append(*rows, []string{label, fmt.Sprintf("%.2f", typed)})
		}
	case bool:
		if typed {
			*rows = append(*rows, []string{label, "Yes"})
		} else {
			*rows = append(*rows, []string{label, "No"})
		}
	case nil:
		*rows = append(*rows, []string{label, "—"})
	default:
		*rows = append(*rows, []string{label, tableCell(fmt.Sprintf("%v", typed))})
	}
}

// formatActionResultMarkdown turns a tool result into real rendered markdown:
// headings, a summary table, field rows, lists and code blocks. Raw JSON with
// literal \n escapes or raw markdown syntax never reaches the chat bubble.
func formatActionResultMarkdown(title, module, status, resultJSON, errText, health string) string {
	cleanTitle := strings.Join(strings.Fields(strings.ReplaceAll(title, "|", " ")), " ")
	if cleanTitle == "" {
		cleanTitle = "Server action"
	}
	heading := "### Action completed — " + cleanTitle
	if status != ActionSucceeded {
		heading = "### Action failed — " + cleanTitle
	}
	var b strings.Builder
	b.WriteString(heading + "\n\n")
	b.WriteString("| Check | Detail |\n| --- | --- |\n")
	b.WriteString("| Module | " + tableCell(actionModuleLabel(module)) + " |\n")
	statusLabel := "Completed"
	if status == ActionFailed {
		statusLabel = "Failed"
	} else if status != ActionSucceeded {
		statusLabel = strings.ReplaceAll(status, "_", " ")
	}
	b.WriteString("| Status | **" + tableCell(statusLabel) + "** |\n")
	if strings.TrimSpace(health) != "" {
		b.WriteString("| Health check | " + tableCell(unescapeLiteralEscapes(health)) + " |\n")
	}
	b.WriteString("\n")

	if strings.TrimSpace(errText) != "" {
		b.WriteString("**What went wrong**\n\n> " + tableCell(unescapeLiteralEscapes(errText)) + "\n\n")
		detail := truncateResult(unescapeLiteralEscapes(errText), 2400)
		if strings.Contains(detail, "\n") {
			b.WriteString(fencedCode("text", detail) + "\n\n")
		}
	}

	rows := [][]string{}
	blocks := []resultBlock{}
	raw := strings.TrimSpace(resultJSON)
	if raw != "" {
		var decoded any
		if err := json.Unmarshal([]byte(raw), &decoded); err == nil {
			collectResult("", decoded, &rows, &blocks)
		} else {
			blocks = append(blocks, resultBlock{Title: "Output", Body: truncateResult(unescapeLiteralEscapes(raw), 4000), Lang: "text"})
		}
	}
	if len(rows) > 0 {
		b.WriteString("| Field | Value |\n| --- | --- |\n")
		for _, row := range rows {
			b.WriteString("| " + tableCell(row[0]) + " | " + tableCell(row[1]) + " |\n")
		}
		b.WriteString("\n")
	}
	for _, block := range blocks {
		if rows == nil && block.Title == "" {
			b.WriteString(fencedCode(block.Lang, block.Body) + "\n\n")
			continue
		}
		if strings.TrimSpace(block.Title) != "" {
			b.WriteString("#### " + block.Title + "\n\n")
		}
		b.WriteString(fencedCode(block.Lang, block.Body) + "\n\n")
	}
	if errText == "" && raw == "" && len(rows) == 0 && len(blocks) == 0 {
		b.WriteString("The action finished and the server reported no additional details.\n\n")
	}
	return strings.TrimSpace(b.String())
}

func formatRollbackMarkdown(title, module, health string) string {
	cleanTitle := strings.Join(strings.Fields(strings.ReplaceAll(title, "|", " ")), " ")
	if cleanTitle == "" {
		cleanTitle = "Server action"
	}
	var b strings.Builder
	b.WriteString("### Action rolled back — " + cleanTitle + "\n\n")
	b.WriteString("| Check | Detail |\n| --- | --- |\n")
	b.WriteString("| Module | " + tableCell(actionModuleLabel(module)) + " |\n")
	b.WriteString("| Status | **Rolled back** |\n")
	if strings.TrimSpace(health) != "" {
		b.WriteString("| Health check | " + tableCell(unescapeLiteralEscapes(health)) + " |\n")
	}
	b.WriteString("\nThe before-change snapshot was restored from the action history.\n")
	return strings.TrimSpace(b.String())
}
