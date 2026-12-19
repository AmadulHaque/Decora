package agent

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

type StopResult struct {
	Stopped        bool                `json:"stopped"`
	RunID          string              `json:"runId,omitempty"`
	ConversationID string              `json:"conversationId,omitempty"`
	Detail         *ConversationDetail `json:"detail,omitempty"`
	StoppedRuns    int                 `json:"stoppedRuns,omitempty"`
}

type StreamEvent struct {
	RunID          string `json:"runId"`
	ServerID       string `json:"serverId"`
	ConversationID string `json:"conversationId"`
	Type           string `json:"type"`
	Stage          string `json:"stage,omitempty"`
	Message        string `json:"message,omitempty"`
	Text           string `json:"text,omitempty"`
	Tool           string `json:"tool,omitempty"`
	ToolStatus     string `json:"toolStatus,omitempty"`
}

type activeRun struct {
	id             string
	serverID       string
	cancel         context.CancelFunc
	done           chan struct{}
	conversationID string
	closeOnce      sync.Once
}

func (s *Service) SetStreamSink(sink func(event string, payload any)) {
	s.runMu.Lock()
	defer s.runMu.Unlock()
	s.streamSink = sink
}

func (s *Service) beginRun(runID, serverID string, cancel context.CancelFunc) *activeRun {
	if strings.TrimSpace(runID) == "" {
		runID = uuid.NewString()
	}
	run := &activeRun{id: runID, serverID: serverID, cancel: cancel, done: make(chan struct{})}
	s.runMu.Lock()
	if s.runs == nil {
		s.runs = map[string]*activeRun{}
	}
	s.runs[run.id] = run
	s.runMu.Unlock()
	return run
}

func (s *Service) setRunConversation(run *activeRun, conversationID string) {
	s.runMu.Lock()
	defer s.runMu.Unlock()
	if current := s.runs[run.id]; current == run {
		run.conversationID = conversationID
	}
}

func (s *Service) finishRun(run *activeRun) {
	s.runMu.Lock()
	if current := s.runs[run.id]; current == run {
		delete(s.runs, run.id)
	}
	s.runMu.Unlock()
	run.closeOnce.Do(func() { close(run.done) })
}

func (s *Service) emitStream(event StreamEvent) {
	s.runMu.Lock()
	sink := s.streamSink
	s.runMu.Unlock()
	if sink == nil {
		return
	}
	sink("agent:stream", event)
}

func (s *Service) Stop(ctx context.Context, serverID, runID string) StopResult {
	s.runMu.Lock()
	targets := []*activeRun{}
	if strings.TrimSpace(runID) != "" {
		if run := s.runs[runID]; run != nil && run.serverID == serverID {
			targets = append(targets, run)
		}
	} else {
		for _, run := range s.runs {
			if run.serverID == serverID {
				targets = append(targets, run)
			}
		}
	}
	s.runMu.Unlock()
	if len(targets) == 0 {
		return StopResult{Stopped: false}
	}
	for _, run := range targets {
		run.cancel()
	}
	waitCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, run := range targets {
		select {
		case <-run.done:
		case <-waitCtx.Done():
		case <-ctx.Done():
		}
	}
	result := StopResult{Stopped: true, RunID: runID, StoppedRuns: len(targets)}
	conversationID := ""
	s.runMu.Lock()
	if runID != "" {
		conversationID = targets[0].conversationID
	} else {
		for _, run := range targets {
			if run.id == "" {
				continue
			}
		}
		for _, run := range targets {
			if run.conversationID != "" {
				conversationID = run.conversationID
				break
			}
		}
	}
	s.runMu.Unlock()
	result.ConversationID = conversationID
	if conversationID != "" {
		readCtx, readCancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer readCancel()
		if detail, err := s.GetConversation(readCtx, serverID, conversationID); err == nil {
			result.Detail = &detail
		}
	}
	return result
}

func cleanMarkdownText(value string) string {
	return strings.TrimSpace(strings.ReplaceAll(value, "\r\n", "\n"))
}

func (s *Service) stoppedDetail(serverID, conversationID, partialContent string, notes []string) (ConversationDetail, error) {
	if conversationID == "" {
		return ConversationDetail{}, context.Canceled
	}
	content := "### Stopped\n\nThe owner stopped this response before it completed.\n\n"
	if trimmed := cleanMarkdownText(partialContent); trimmed != "" {
		content += "**Partial answer before stopping**\n\n" + trimmed + "\n\n"
	}
	if len(notes) > 0 {
		content += "**What already happened**\n\n"
		for _, note := range notes {
			content += "- " + cleanMarkdownText(note) + "\n"
		}
		content += "\n"
	} else {
		content += "No server actions were executed.\n\n"
	}
	content += "_Run stopped by owner._"

	bg, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	now := s.now().UTC().Format(time.RFC3339)
	if _, err := s.db.ExecContext(bg, `INSERT INTO agent_messages
		(id, conversation_id, server_id, role, content, tokens_in, tokens_out, cost_usd, model, created_at)
		VALUES (?, ?, ?, 'assistant', ?, 0, 0, 0, '', ?)`,
		uuid.NewString(), conversationID, serverID, RedactSecrets(content), now); err != nil {
		return ConversationDetail{}, err
	}
	_, _ = s.db.ExecContext(bg, `UPDATE agent_conversations SET updated_at = ? WHERE id = ?`, now, conversationID)
	s.insertAudit(bg, AuditEvent{
		ServerID: serverID, ConversationID: conversationID, Kind: "chat", Summary: "Decora Chat reply stopped",
		Decision: "stopped", Result: "Owner stopped the in-flight run.",
	})
	return s.GetConversation(bg, serverID, conversationID)
}

func (s *Service) RenameConversation(ctx context.Context, serverID, conversationID, title string) error {
	title = strings.TrimSpace(title)
	if title == "" {
		return errors.New("title is required")
	}
	if len([]rune(title)) > 80 {
		title = string([]rune(title)[:80])
	}
	res, err := s.db.ExecContext(ctx, `UPDATE agent_conversations SET title = ?, updated_at = ? WHERE id = ? AND server_id = ?`,
		title, s.now().UTC().Format(time.RFC3339), conversationID, serverID)
	if err != nil {
		return err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return errors.New("conversation not found")
	}
	return nil
}

func (s *Service) DeleteConversation(ctx context.Context, serverID, conversationID string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM agent_conversations WHERE id = ? AND server_id = ?`, conversationID, serverID)
	if err != nil {
		return err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return errors.New("conversation not found")
	}
	return nil
}

func (s *Service) SearchConversations(ctx context.Context, serverID, query string, page, pageSize int) (ConversationPage, error) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 50 {
		pageSize = DefaultConversationPageSize
	}
	query = strings.TrimSpace(query)
	if query == "" {
		return s.ConversationsPage(ctx, serverID, page, pageSize)
	}
	like := "%" + query + "%"
	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM agent_conversations WHERE server_id = ? AND title LIKE ? COLLATE NOCASE`, serverID, like).Scan(&total); err != nil {
		return ConversationPage{}, err
	}
	offset := (page - 1) * pageSize
	pageOut := ConversationPage{Conversations: []ConversationSummary{}, Total: total, Page: page, PageSize: pageSize}
	if offset >= total {
		return pageOut, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM agent_conversations WHERE server_id = ? AND title LIKE ? COLLATE NOCASE ORDER BY updated_at DESC, id DESC LIMIT ? OFFSET ?`, serverID, like, pageSize, offset)
	if err != nil {
		return ConversationPage{}, err
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err == nil {
			ids = append(ids, id)
		}
	}
	_ = rows.Close()
	for _, id := range ids {
		if summary, err := s.conversationSummary(ctx, id); err == nil {
			pageOut.Conversations = append(pageOut.Conversations, summary)
		}
	}
	pageOut.HasMore = offset+len(pageOut.Conversations) < total
	return pageOut, nil
}

func (s *Service) EditAndResend(ctx context.Context, serverID, conversationID, messageID, text string, attachments []AttachmentInput, runID string) (ConversationDetail, error) {
	var rowid int64
	var role, createdAt string
	err := s.db.QueryRowContext(ctx, `SELECT rowid, role, created_at FROM agent_messages WHERE id = ? AND conversation_id = ?`, messageID, conversationID).Scan(&rowid, &role, &createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		return ConversationDetail{}, errors.New("message not found")
	}
	if err != nil {
		return ConversationDetail{}, err
	}
	if role != "user" {
		return ConversationDetail{}, errors.New("only user messages can be edited and resent")
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM agent_messages WHERE conversation_id = ? AND rowid >= ?`, conversationID, rowid); err != nil {
		return ConversationDetail{}, err
	}
	_, _ = s.db.ExecContext(ctx, `DELETE FROM agent_actions WHERE conversation_id = ? AND created_at >= ?`, conversationID, createdAt)
	return s.SendMessageRun(ctx, serverID, conversationID, text, attachments, runID)
}
