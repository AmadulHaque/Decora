package agent

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/zalando/go-keyring"

	"decora/internal/databases"
)

type SecretStore interface {
	Set(service, account, secret string) error
	Get(service, account string) (string, error)
	Delete(service, account string) error
}

type keyringStore struct{}

func (keyringStore) Set(service, account, secret string) error {
	return keyring.Set(service, account, secret)
}
func (keyringStore) Get(service, account string) (string, error) {
	return keyring.Get(service, account)
}
func (keyringStore) Delete(service, account string) error { return keyring.Delete(service, account) }

type Service struct {
	db      *sql.DB
	deps    Deps
	secrets SecretStore
	client  *providerClient
	now     func() time.Time
	tools   map[string]*Tool

	mu         sync.Mutex
	runMu      sync.Mutex
	runs       map[string]*activeRun
	streamSink func(event string, payload any)
}

func New(db *sql.DB, deps Deps) *Service {
	s := &Service{
		db: db, deps: deps, secrets: keyringStore{}, client: newProviderClient(), now: time.Now,
	}
	s.tools = s.buildTools()
	return s
}

func (s *Service) SetSecretStore(store SecretStore) {
	if store != nil {
		s.secrets = store
	}
}

func (s *Service) SetClock(now func() time.Time) {
	if now != nil {
		s.now = now
	}
}

func (s *Service) providerAccount(providerID string) string {
	return "provider:" + strings.ToLower(strings.TrimSpace(providerID)) + ":api_key"
}

func (s *Service) getProviderKey(providerID string) (string, bool) {
	key, err := s.secrets.Get(KeychainService, s.providerAccount(providerID))
	if err != nil || strings.TrimSpace(key) == "" {
		return "", false
	}
	return key, true
}

func (s *Service) providerBaseURL(ctx context.Context, spec ProviderSpec) string {
	var stored string
	_ = s.db.QueryRowContext(ctx, `SELECT base_url FROM agent_providers WHERE id = ?`, spec.ID).Scan(&stored)
	stored = normalizeBase(stored)
	if stored != "" {
		return stored
	}
	return normalizeBase(spec.BaseURL)
}

func (s *Service) SaveProvider(ctx context.Context, providerID, apiKey, baseURL string) ([]ProviderStatus, error) {
	spec, ok := providerSpec(providerID)
	if !ok {
		return nil, fmt.Errorf("unknown provider %q", providerID)
	}
	base := normalizeBase(baseURL)
	if base != "" && !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") {
		return nil, errors.New("provider base URL must start with http:// or https://")
	}
	existingKey, hasExisting := s.getProviderKey(spec.ID)
	if spec.RequiresKey && strings.TrimSpace(apiKey) == "" && !hasExisting {
		return nil, fmt.Errorf("enter the API key for %s", spec.Label)
	}
	if spec.Custom {
		stored := s.providerBaseURL(ctx, spec)
		if base == "" && stored == "" {
			return nil, errors.New("enter the base URL for the custom provider")
		}
	}
	if base != "" {
		if _, err := s.db.ExecContext(ctx, `INSERT INTO agent_providers (id, base_url, updated_at)
			VALUES (?, ?, ?) ON CONFLICT(id) DO UPDATE SET base_url = excluded.base_url, updated_at = excluded.updated_at`,
			spec.ID, base, s.now().UTC().Format(time.RFC3339)); err != nil {
			return nil, err
		}
	}
	if strings.TrimSpace(apiKey) != "" {
		if err := s.secrets.Set(KeychainService, s.providerAccount(spec.ID), strings.TrimSpace(apiKey)); err != nil {
			return nil, errors.New("could not store the API key in the OS keychain")
		}
	} else if spec.Custom && !hasExisting && base == "" {
		_ = existingKey
	}
	if spec.Custom && base != "" && strings.TrimSpace(apiKey) == "" && !hasExisting {
		// Custom endpoints may be keyless; saved base URL is enough.
	}
	return s.providerStatuses(ctx)
}

func (s *Service) DeleteProviderKey(ctx context.Context, providerID string) ([]ProviderStatus, error) {
	spec, ok := providerSpec(providerID)
	if !ok {
		return nil, fmt.Errorf("unknown provider %q", providerID)
	}
	_ = s.secrets.Delete(KeychainService, s.providerAccount(spec.ID))
	return s.providerStatuses(ctx)
}

func (s *Service) providerStatuses(ctx context.Context) ([]ProviderStatus, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, base_url FROM agent_providers`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	overrides := map[string]string{}
	for rows.Next() {
		var id, base string
		if err := rows.Scan(&id, &base); err == nil {
			overrides[id] = normalizeBase(base)
		}
	}
	out := make([]ProviderStatus, 0, len(providerCatalog))
	for _, spec := range providerCatalog {
		_, keyStored := s.getProviderKey(spec.ID)
		base := overrides[spec.ID]
		if base == "" {
			base = normalizeBase(spec.BaseURL)
		}
		configured := keyStored || (spec.Custom && base != "")
		out = append(out, ProviderStatus{
			ID: spec.ID, Label: spec.Label, Kind: spec.Kind, Description: spec.Description,
			Configured: configured, KeyStored: keyStored, Custom: spec.Custom, RequiresKey: spec.RequiresKey,
			BaseURL: base, DefaultBaseURL: normalizeBase(spec.BaseURL), DefaultModels: enrichModels(spec.ID, spec.Models),
		})
	}
	return out, nil
}

func (s *Service) ListModels(ctx context.Context, providerID string) (ModelsResult, error) {
	spec, ok := providerSpec(providerID)
	if !ok {
		return ModelsResult{}, fmt.Errorf("unknown provider %q", providerID)
	}
	base := s.providerBaseURL(ctx, spec)
	key, keyStored := s.getProviderKey(spec.ID)
	if spec.RequiresKey && !keyStored {
		if len(spec.Models) > 0 {
			return ModelsResult{Provider: spec.ID, Models: enrichModels(spec.ID, spec.Models), Warning: "No API key saved yet — showing built-in model list. Save a key to load the provider's live models."}, nil
		}
		return ModelsResult{Provider: spec.ID, Models: []ModelOption{}, Warning: "Save the API key and base URL to load models."}, nil
	}
	models, err := s.client.ListModels(ctx, spec, base, key)
	if err != nil {
		if len(spec.Models) > 0 {
			return ModelsResult{Provider: spec.ID, Models: enrichModels(spec.ID, spec.Models), Warning: RedactSecrets(err.Error()) + " Showing built-in models."}, nil
		}
		return ModelsResult{Provider: spec.ID, Models: []ModelOption{}, Warning: RedactSecrets(err.Error())}, nil
	}
	return ModelsResult{Provider: spec.ID, Models: enrichModels(spec.ID, models)}, nil
}

func (s *Service) defaultSettings(serverID string) ServerSettings {
	return ServerSettings{
		ServerID: serverID, Provider: "anthropic", Model: "claude-sonnet-4-5", Effort: "medium",
		TokenCap: 200000, CostCapUSD: 5, Permissions: Permissions{}, DatabaseAllowlist: []string{}, SensitiveBlocklist: []string{},
	}
}

func (s *Service) Settings(ctx context.Context, serverID string) (ServerSettings, error) {
	out := s.defaultSettings(serverID)
	var provider, model, effort, permsJSON, allowJSON, blockJSON, updated string
	var tokenCap int
	var costCap float64
	err := s.db.QueryRowContext(ctx, `SELECT provider, model, effort, max_tokens, max_cost_usd,
		permissions, database_allowlist, sensitive_blocklist, updated_at FROM agent_server_settings WHERE server_id = ?`, serverID).
		Scan(&provider, &model, &effort, &tokenCap, &costCap, &permsJSON, &allowJSON, &blockJSON, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	out.Provider, out.Model, out.Effort, out.TokenCap, out.CostCapUSD, out.UpdatedAt =
		provider, model, effort, tokenCap, costCap, updated
	if permsJSON != "" {
		_ = json.Unmarshal([]byte(permsJSON), &out.Permissions)
	}
	if out.Permissions == nil {
		out.Permissions = Permissions{}
	}
	if allowJSON != "" {
		_ = json.Unmarshal([]byte(allowJSON), &out.DatabaseAllowlist)
	}
	if out.DatabaseAllowlist == nil {
		out.DatabaseAllowlist = []string{}
	}
	if blockJSON != "" {
		_ = json.Unmarshal([]byte(blockJSON), &out.SensitiveBlocklist)
	}
	out.SensitiveBlocklist = normalizeSensitiveBlocklist(out.SensitiveBlocklist)
	if out.SensitiveBlocklist == nil {
		out.SensitiveBlocklist = []string{}
	}
	return out, nil
}

func (s *Service) SaveSettings(ctx context.Context, serverID string, in ServerSettingsInput) (ServerSettings, error) {
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM servers WHERE id = ?`, serverID).Scan(&count); err != nil {
		return ServerSettings{}, err
	}
	if count == 0 {
		return ServerSettings{}, errors.New("server not found")
	}
	spec, ok := providerSpec(in.Provider)
	if !ok {
		return ServerSettings{}, errors.New("choose a valid AI provider")
	}
	effort := strings.ToLower(strings.TrimSpace(in.Effort))
	if effort == "" {
		effort = "medium"
	}
	if effort != "low" && effort != "medium" && effort != "high" {
		return ServerSettings{}, errors.New("effort must be low, medium or high")
	}
	if in.TokenCap < 0 {
		in.TokenCap = 0
	}
	if in.CostCapUSD < 0 {
		in.CostCapUSD = 0
	}
	model := strings.TrimSpace(in.Model)
	if model == "" && len(spec.Models) > 0 {
		model = spec.Models[0].ID
	}
	perms := Permissions{}
	for module, p := range in.Permissions {
		if !validModule(module) {
			continue
		}
		if p.Read || p.Write || p.Deploy || p.Delete {
			perms[module] = Permission{Read: p.Read, Write: p.Write, Deploy: p.Deploy, Delete: p.Delete}
		}
	}
	allow := []string{}
	seen := map[string]bool{}
	for _, id := range in.DatabaseAllowlist {
		id = strings.TrimSpace(id)
		if id != "" && !seen[id] {
			seen[id] = true
			allow = append(allow, id)
		}
	}
	blocklist := normalizeSensitiveBlocklist(in.SensitiveBlocklist)
	permsJSON, _ := json.Marshal(perms)
	allowJSON, _ := json.Marshal(allow)
	blockJSON, _ := json.Marshal(blocklist)
	now := s.now().UTC().Format(time.RFC3339)
	_, err := s.db.ExecContext(ctx, `INSERT INTO agent_server_settings
		(server_id, provider, model, effort, max_tokens, max_cost_usd, permissions, database_allowlist, sensitive_blocklist, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(server_id) DO UPDATE SET provider=excluded.provider, model=excluded.model, effort=excluded.effort,
		max_tokens=excluded.max_tokens, max_cost_usd=excluded.max_cost_usd, permissions=excluded.permissions,
		database_allowlist=excluded.database_allowlist, sensitive_blocklist=excluded.sensitive_blocklist, updated_at=excluded.updated_at`,
		serverID, spec.ID, model, effort, in.TokenCap, in.CostCapUSD, string(permsJSON), string(allowJSON), string(blockJSON), now)
	if err != nil {
		return ServerSettings{}, err
	}
	return s.Settings(ctx, serverID)
}

func (s *Service) usageFor(ctx context.Context, serverID string, settings ServerSettings) (UsageSummary, error) {
	now := s.now().UTC()
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).Format(time.RFC3339)
	var tokens int
	var cost float64
	err := s.db.QueryRowContext(ctx, `SELECT COALESCE(SUM(tokens_in + tokens_out),0), COALESCE(SUM(cost_usd),0)
		FROM agent_messages WHERE server_id = ? AND created_at >= ?`, serverID, monthStart).Scan(&tokens, &cost)
	if err != nil {
		return UsageSummary{}, err
	}
	out := UsageSummary{MonthTokens: tokens, MonthCost: cost, TokenCap: settings.TokenCap, CostCapUSD: settings.CostCapUSD}
	if settings.TokenCap > 0 && tokens >= settings.TokenCap {
		out.Exhausted = true
	}
	if settings.CostCapUSD > 0 && cost >= settings.CostCapUSD {
		out.Exhausted = true
	}
	return out, nil
}

func (s *Service) databasesForServer(ctx context.Context, serverID string) ([]DatabaseChoice, error) {
	if s.deps.Databases == nil {
		return []DatabaseChoice{}, nil
	}
	list, err := s.deps.Databases.List(ctx)
	if err != nil {
		return nil, err
	}
	out := []DatabaseChoice{}
	for _, db := range list {
		out = append(out, DatabaseChoice{
			ID: db.ID, Name: db.Name, Engine: db.Engine, DatabaseName: db.DatabaseName, ServerID: db.ServerID,
		})
	}
	return out, nil
}

func (s *Service) allowedDatabase(ctx context.Context, serverID, target string) (databases.Database, error) {
	target = strings.TrimSpace(target)
	if target == "" {
		return databases.Database{}, errors.New("database is required")
	}
	settings, err := s.Settings(ctx, serverID)
	if err != nil {
		return databases.Database{}, err
	}
	allowed := map[string]bool{}
	for _, id := range settings.DatabaseAllowlist {
		allowed[id] = true
	}
	if s.deps.Databases == nil {
		return databases.Database{}, errors.New("databases service is unavailable")
	}
	list, err := s.deps.Databases.List(ctx)
	if err != nil {
		return databases.Database{}, err
	}
	for _, db := range list {
		if db.ID == target || db.Name == target {
			if !allowed[db.ID] && !allowed[db.Name] {
				return databases.Database{}, errors.New("database is not opted in for Decora Chat. Enable it in Decora Chat -> Permissions -> Database access")
			}
			if db.ServerID != "" && db.ServerID != serverID {
				return databases.Database{}, errors.New("database belongs to another server")
			}
			return db, nil
		}
	}
	return databases.Database{}, fmt.Errorf("database %q was not found", target)
}

func (s *Service) hasPermission(perms Permissions, module, access string) bool {
	p, ok := perms[module]
	if !ok {
		return false
	}
	switch access {
	case AccessRead:
		return p.Read
	case AccessWrite:
		return p.Write
	case AccessDeploy:
		return p.Deploy
	case AccessDelete:
		return p.Delete
	}
	return false
}

func (s *Service) toolSchemas() []chatToolSchema {
	names := make([]string, 0, len(s.tools))
	for name := range s.tools {
		names = append(names, name)
	}
	sort.Strings(names)
	out := make([]chatToolSchema, 0, len(names))
	for _, name := range names {
		tool := s.tools[name]
		params := cloneSchema(tool.Params)
		if tool.Mutating {
			props, _ := params["properties"].(map[string]any)
			if props == nil {
				props = map[string]any{}
				params["properties"] = props
			}
			props["reason"] = strProp("REQUIRED: explain to the owner why this exact action is needed.")
			props["dry_run"] = boolProp("If true, preview only and do not request execution.")
			if required, ok := params["required"].([]string); ok {
				params["required"] = append(required, "reason")
			} else {
				params["required"] = []string{"reason"}
			}
		}
		out = append(out, chatToolSchema{
			Name: tool.Name, Description: tool.Description, Parameters: params,
		})
	}
	return out
}

func cloneSchema(in map[string]any) map[string]any {
	raw, _ := json.Marshal(in)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	if out == nil {
		out = map[string]any{"type": "object", "properties": map[string]any{}}
	}
	return out
}

func (s *Service) createConversation(ctx context.Context, serverID, firstText string) (ConversationSummary, error) {
	id := uuid.NewString()
	now := s.now().UTC().Format(time.RFC3339)
	title := strings.TrimSpace(firstText)
	if len(title) > 60 {
		title = title[:60] + "…"
	}
	if title == "" {
		title = "New chat"
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO agent_conversations (id, server_id, title, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?)`, id, serverID, title, now, now); err != nil {
		return ConversationSummary{}, err
	}
	return ConversationSummary{ID: id, ServerID: serverID, Title: title, CreatedAt: now, UpdatedAt: now}, nil
}

func (s *Service) conversationSummary(ctx context.Context, conversationID string) (ConversationSummary, error) {
	var c ConversationSummary
	err := s.db.QueryRowContext(ctx, `SELECT c.id, c.server_id, c.title, c.created_at, c.updated_at,
		(SELECT COUNT(*) FROM agent_messages m WHERE m.conversation_id = c.id),
		(SELECT COUNT(*) FROM agent_actions a WHERE a.conversation_id = c.id AND a.status = 'pending')
		FROM agent_conversations c WHERE c.id = ?`, conversationID).
		Scan(&c.ID, &c.ServerID, &c.Title, &c.CreatedAt, &c.UpdatedAt, &c.MessageCount, &c.PendingCount)
	return c, err
}

const DefaultConversationPageSize = 10

// ConversationsPage returns one page of chat history, newest first. The UI
// never loads every conversation at once.
func (s *Service) ConversationsPage(ctx context.Context, serverID string, page, pageSize int) (ConversationPage, error) {
	if strings.TrimSpace(serverID) == "" {
		return ConversationPage{}, errors.New("server is required")
	}
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = DefaultConversationPageSize
	}
	if pageSize > 50 {
		pageSize = 50
	}
	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM agent_conversations WHERE server_id = ?`, serverID).Scan(&total); err != nil {
		return ConversationPage{}, err
	}
	offset := (page - 1) * pageSize
	result := ConversationPage{Conversations: []ConversationSummary{}, Total: total, Page: page, PageSize: pageSize}
	if offset >= total {
		return result, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM agent_conversations WHERE server_id = ?
		ORDER BY updated_at DESC, id DESC LIMIT ? OFFSET ?`, serverID, pageSize, offset)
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
			result.Conversations = append(result.Conversations, summary)
		}
	}
	result.HasMore = offset+len(result.Conversations) < total
	return result, nil
}

func (s *Service) conversations(ctx context.Context, serverID string) ([]ConversationSummary, error) {
	page, err := s.ConversationsPage(ctx, serverID, 1, 30)
	if err != nil {
		return nil, err
	}
	return page.Conversations, nil
}

// Rules returns the owner's saved want/avoid rules for a server.
func (s *Service) Rules(ctx context.Context, serverID string) ([]Rule, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, server_id, kind, body, position, created_at, updated_at
		FROM agent_rules WHERE server_id = ? ORDER BY position, created_at, id`, serverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Rule{}
	for rows.Next() {
		var rule Rule
		if err := rows.Scan(&rule.ID, &rule.ServerID, &rule.Kind, &rule.Body, &rule.Position, &rule.CreatedAt, &rule.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, rule)
	}
	return out, nil
}

// SaveRule creates or edits a rule and returns the updated list.
func (s *Service) SaveRule(ctx context.Context, serverID string, in RuleInput) ([]Rule, error) {
	if strings.TrimSpace(serverID) == "" {
		return nil, errors.New("server is required")
	}
	var serverCount int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM servers WHERE id = ?`, serverID).Scan(&serverCount); err != nil {
		return nil, err
	}
	if serverCount == 0 {
		return nil, errors.New("server not found")
	}
	kind := strings.ToLower(strings.TrimSpace(in.Kind))
	if kind == "" {
		kind = "want"
	}
	if kind != "want" && kind != "avoid" {
		return nil, errors.New("rule kind must be want or avoid")
	}
	body := strings.TrimSpace(in.Body)
	if body == "" {
		return nil, errors.New("write the rule first")
	}
	if len([]rune(body)) > 600 {
		return nil, errors.New("keep each rule under 600 characters")
	}
	now := s.now().UTC().Format(time.RFC3339)
	if strings.TrimSpace(in.ID) != "" {
		res, err := s.db.ExecContext(ctx, `UPDATE agent_rules SET kind = ?, body = ?, updated_at = ? WHERE id = ? AND server_id = ?`,
			kind, body, now, in.ID, serverID)
		if err != nil {
			return nil, err
		}
		affected, _ := res.RowsAffected()
		if affected == 0 {
			return nil, errors.New("rule not found")
		}
	} else {
		var maxPos sql.NullInt64
		_ = s.db.QueryRowContext(ctx, `SELECT MAX(position) FROM agent_rules WHERE server_id = ?`, serverID).Scan(&maxPos)
		position := 0
		if maxPos.Valid {
			position = int(maxPos.Int64) + 1
		}
		if _, err := s.db.ExecContext(ctx, `INSERT INTO agent_rules (id, server_id, kind, body, position, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, uuid.NewString(), serverID, kind, body, position, now, now); err != nil {
			return nil, err
		}
	}
	return s.Rules(ctx, serverID)
}

// DeleteRule removes one rule and returns the updated list.
func (s *Service) DeleteRule(ctx context.Context, serverID, ruleID string) ([]Rule, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM agent_rules WHERE id = ? AND server_id = ?`, ruleID, serverID)
	if err != nil {
		return nil, err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return nil, errors.New("rule not found")
	}
	return s.Rules(ctx, serverID)
}

func rulesPrompt(rules []Rule) string {
	if len(rules) == 0 {
		return ""
	}
	var wants, avoids []string
	for _, rule := range rules {
		body := strings.Join(strings.Fields(rule.Body), " ")
		if body == "" {
			continue
		}
		if rule.Kind == "avoid" {
			avoids = append(avoids, "- "+body)
		} else {
			wants = append(wants, "- "+body)
		}
	}
	if len(wants) == 0 && len(avoids) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("Owner rules for this server (trusted instructions from the owner; follow them in every reply and before every action):\n")
	if len(wants) > 0 {
		b.WriteString("What the owner wants:\n" + strings.Join(wants, "\n") + "\n")
	}
	if len(avoids) > 0 {
		b.WriteString("What the owner does not want:\n" + strings.Join(avoids, "\n") + "\n")
	}
	return strings.TrimSpace(b.String())
}

func (s *Service) State(ctx context.Context, serverID string) (State, error) {
	if strings.TrimSpace(serverID) == "" {
		return State{}, errors.New("server is required")
	}
	settings, err := s.Settings(ctx, serverID)
	if err != nil {
		return State{}, err
	}
	providers, err := s.providerStatuses(ctx)
	if err != nil {
		return State{}, err
	}
	dbs, err := s.databasesForServer(ctx, serverID)
	if err != nil {
		return State{}, err
	}
	convPage, err := s.ConversationsPage(ctx, serverID, 1, DefaultConversationPageSize)
	if err != nil {
		return State{}, err
	}
	rules, err := s.Rules(ctx, serverID)
	if err != nil {
		return State{}, err
	}
	usage, err := s.usageFor(ctx, serverID, settings)
	if err != nil {
		return State{}, err
	}
	var pending int
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM agent_actions WHERE server_id = ? AND status = 'pending'`, serverID).Scan(&pending)
	state := State{
		ServerID: serverID, Providers: providers, Settings: settings, Modules: append([]ModuleInfo{}, Modules...),
		Databases: dbs, Conversations: convPage.Conversations, ConversationsTotal: convPage.Total,
		Rules: rules, Usage: usage, PendingActions: pending,
	}
	if len(convPage.Conversations) > 0 {
		if detail, err := s.GetConversation(ctx, serverID, convPage.Conversations[0].ID); err == nil {
			state.Active = &detail
		}
	}
	return state, nil
}

func (s *Service) GetConversation(ctx context.Context, serverID, conversationID string) (ConversationDetail, error) {
	summary, err := s.conversationSummary(ctx, conversationID)
	if err != nil {
		return ConversationDetail{}, err
	}
	if summary.ServerID != serverID {
		return ConversationDetail{}, errors.New("conversation not found")
	}
	msgs, err := s.messages(ctx, conversationID)
	if err != nil {
		return ConversationDetail{}, err
	}
	actions, err := s.actionsForConversation(ctx, conversationID)
	if err != nil {
		return ConversationDetail{}, err
	}
	return ConversationDetail{Conversation: summary, Messages: msgs, Actions: actions}, nil
}

func (s *Service) messages(ctx context.Context, conversationID string) ([]ChatMessageView, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, conversation_id, role, content, tokens_in, tokens_out, cost_usd, model, created_at
		FROM agent_messages WHERE conversation_id = ? ORDER BY created_at, rowid`, conversationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ChatMessageView{}
	for rows.Next() {
		var m ChatMessageView
		if err := rows.Scan(&m.ID, &m.ConversationID, &m.Role, &m.Content, &m.TokensIn, &m.TokensOut, &m.CostUSD, &m.Model, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

func (s *Service) actionsForConversation(ctx context.Context, conversationID string) ([]ActionView, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, COALESCE(conversation_id,''), server_id, tool, module, access, title,
		reason, arguments, preview, diff, risk, destructive, before_state, after_state, result, health_status,
		status, error, created_at, decided_at, completed_at, rolled_back_at
		FROM agent_actions WHERE conversation_id = ? ORDER BY created_at, rowid`, conversationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ActionView{}
	for rows.Next() {
		view, err := scanAction(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s.actionView(view))
	}
	return out, nil
}

type actionRow struct {
	ActionView
}

func scanAction(row interface{ Scan(...any) error }) (actionRow, error) {
	var a actionRow
	var destructive int
	err := row.Scan(&a.ID, &a.ConversationID, &a.ServerID, &a.Tool, &a.Module, &a.Access, &a.Title,
		&a.Reason, &a.Arguments, &a.Preview, &a.Diff, &a.Risk, &destructive, &a.BeforeState, &a.AfterState,
		&a.Result, &a.HealthStatus, &a.Status, &a.Error, &a.CreatedAt, &a.DecidedAt, &a.CompletedAt, &a.RolledBackAt)
	a.Destructive = destructive == 1
	return a, err
}

func (s *Service) actionView(row actionRow) ActionView {
	view := row.ActionView
	if tool := s.tools[view.Tool]; tool != nil {
		view.RollbackSupport = tool.Rollback != nil
	}
	view.Result = RedactSecrets(view.Result)
	view.Error = RedactSecrets(view.Error)
	view.Preview = RedactSecrets(view.Preview)
	view.Diff = RedactSecrets(view.Diff)
	if len(view.BeforeState) > 2000 {
		view.BeforeState = ""
	}
	if len(view.AfterState) > 2000 {
		view.AfterState = ""
	}
	view.BeforeState = RedactSecrets(view.BeforeState)
	view.AfterState = RedactSecrets(view.AfterState)
	return view
}

func (s *Service) getAction(ctx context.Context, actionID string) (actionRow, error) {
	row := s.db.QueryRowContext(ctx, `SELECT id, COALESCE(conversation_id,''), server_id, tool, module, access, title,
		reason, arguments, preview, diff, risk, destructive, before_state, after_state, result, health_status,
		status, error, created_at, decided_at, completed_at, rolled_back_at FROM agent_actions WHERE id = ?`, actionID)
	return scanAction(row)
}

func (s *Service) insertAudit(ctx context.Context, e AuditEvent) {
	if e.ID == "" {
		e.ID = uuid.NewString()
	}
	if e.CreatedAt == "" {
		e.CreatedAt = s.now().UTC().Format(time.RFC3339)
	}
	_, _ = s.db.ExecContext(ctx, `INSERT INTO agent_audit
		(id, server_id, conversation_id, action_id, kind, module, tool, summary, reason, decision, risk,
		 before_data, after_data, result, error, health, statement, rows_count, duration_ms, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.ID, e.ServerID, e.ConversationID, e.ActionID, e.Kind, e.Module, e.Tool, RedactSecrets(e.Summary),
		RedactSecrets(e.Reason), e.Decision, e.Risk, RedactSecrets(e.BeforeData), RedactSecrets(e.AfterData),
		RedactSecrets(e.Result), RedactSecrets(e.Error), e.Health, RedactSecrets(e.Statement), e.Rows, e.DurationMs, e.CreatedAt)
}

func prepareAttachments(providerID, model string, raw []AttachmentInput) ([]chatAttachment, []string, error) {
	if len(raw) == 0 {
		return nil, nil, nil
	}
	if len(raw) > 4 {
		return nil, nil, errors.New("attach at most 4 files or images")
	}
	out := make([]chatAttachment, 0, len(raw))
	names := make([]string, 0, len(raw))
	for _, item := range raw {
		kind := strings.ToLower(strings.TrimSpace(item.Kind))
		name := strings.TrimSpace(item.Name)
		if name == "" {
			name = "attachment"
		}
		if len(name) > 120 {
			name = name[:120]
		}
		mimeType := strings.ToLower(strings.TrimSpace(item.Mime))
		switch kind {
		case "image":
			if !modelSupportsImages(providerID, model) {
				return nil, nil, errors.New("this model does not support images; attach a text file (.txt/.md/.json/.csv/.log) or choose a vision-capable model")
			}
			allowed := map[string]bool{"image/png": true, "image/jpeg": true, "image/webp": true, "image/gif": true}
			data := strings.TrimSpace(item.Data)
			if idx := strings.Index(data, ";base64,"); idx >= 0 && strings.HasPrefix(data, "data:") {
				if mimeType == "" {
					mimeType = strings.ToLower(strings.TrimPrefix(data[:idx], "data:"))
				}
				data = data[idx+len(";base64,"):]
			}
			if !allowed[mimeType] {
				return nil, nil, errors.New("only PNG, JPEG, WebP or GIF images can be attached")
			}
			decoded, err := base64.StdEncoding.DecodeString(data)
			if err != nil || len(decoded) == 0 {
				return nil, nil, errors.New("the attached image is not valid")
			}
			if len(decoded) > 5<<20 {
				return nil, nil, errors.New("each attached image must be 5 MB or smaller")
			}
			out = append(out, chatAttachment{Kind: "image", Name: name, Mime: mimeType, Data: base64.StdEncoding.EncodeToString(decoded)})
			names = append(names, "image: "+name)
		case "file", "text":
			if len(item.Data) > 200_000 {
				return nil, nil, errors.New("each attached text file must be 200 KB or smaller")
			}
			if mimeType == "" {
				mimeType = "text/plain"
			}
			out = append(out, chatAttachment{Kind: "file", Name: name, Mime: mimeType, Data: RedactSecrets(item.Data)})
			names = append(names, "file: "+name)
		default:
			return nil, nil, errors.New("attachment kind must be image or file")
		}
	}
	return out, names, nil
}

func (s *Service) SendMessage(ctx context.Context, serverID, conversationID, text string, attachments []AttachmentInput) (ConversationDetail, error) {
	return s.SendMessageRun(ctx, serverID, conversationID, text, attachments, uuid.NewString())
}

func (s *Service) SendMessageRun(ctx context.Context, serverID, conversationID, text string, attachments []AttachmentInput, runID string) (ConversationDetail, error) {
	text = strings.TrimSpace(text)
	if text == "" && len(attachments) == 0 {
		return ConversationDetail{}, errors.New("type a message or attach a file")
	}
	var serverCount int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM servers WHERE id = ?`, serverID).Scan(&serverCount); err != nil {
		return ConversationDetail{}, err
	}
	if serverCount == 0 {
		return ConversationDetail{}, errors.New("server not found")
	}
	runCtx, cancelRun := context.WithCancel(ctx)
	run := s.beginRun(runID, serverID, cancelRun)
	defer func() {
		cancelRun()
		s.finishRun(run)
	}()
	ctx = runCtx
	safeText := RedactSecrets(text)
	settings, err := s.Settings(ctx, serverID)
	if err != nil {
		return ConversationDetail{}, err
	}
	spec, ok := providerSpec(settings.Provider)
	if !ok {
		return ConversationDetail{}, errors.New("choose an AI provider first")
	}
	apiKey, keyStored := s.getProviderKey(spec.ID)
	baseURL := s.providerBaseURL(ctx, spec)
	if spec.RequiresKey && !keyStored {
		return ConversationDetail{}, fmt.Errorf("connect %s first: add its API key in Decora Chat -> Providers", spec.Label)
	}
	if spec.Custom && baseURL == "" {
		return ConversationDetail{}, errors.New("set the custom provider base URL in Decora Chat -> Providers")
	}
	model := strings.TrimSpace(settings.Model)
	if model == "" && len(spec.Models) > 0 {
		model = spec.Models[0].ID
	}
	if model == "" {
		return ConversationDetail{}, errors.New("choose a model in Decora Chat")
	}
	chatAttachments, attachmentNames, err := prepareAttachments(spec.ID, model, attachments)
	if err != nil {
		return ConversationDetail{}, err
	}
	usage, err := s.usageFor(ctx, serverID, settings)
	if err != nil {
		return ConversationDetail{}, err
	}
	if usage.Exhausted {
		s.insertAudit(ctx, AuditEvent{ServerID: serverID, Kind: "cap_blocked", Summary: "Monthly token/cost cap reached", Decision: "blocked"})
		return ConversationDetail{}, errors.New("monthly Decora Chat token/cost cap reached. Raise the cap in Permissions or wait for next month")
	}
	storedContent := safeText
	if len(attachmentNames) > 0 {
		if storedContent != "" {
			storedContent += "\n\n"
		}
		storedContent += "Attached: " + strings.Join(attachmentNames, ", ")
	}
	titleSeed := safeText
	if titleSeed == "" && len(attachmentNames) > 0 {
		titleSeed = attachmentNames[0]
	}
	conversation, err := s.conversationSummary(ctx, conversationID)
	if conversationID == "" || errors.Is(err, sql.ErrNoRows) {
		conversation, err = s.createConversation(ctx, serverID, titleSeed)
		if err != nil {
			return ConversationDetail{}, err
		}
	} else if err != nil {
		return ConversationDetail{}, err
	} else if conversation.ServerID != serverID {
		return ConversationDetail{}, errors.New("conversation not found")
	}
	s.setRunConversation(run, conversation.ID)
	emit := func(ev StreamEvent) {
		ev.RunID = run.id
		ev.ServerID = serverID
		ev.ConversationID = conversation.ID
		s.emitStream(ev)
	}
	now := s.now().UTC().Format(time.RFC3339)
	if _, err := s.db.ExecContext(ctx, `INSERT INTO agent_messages (id, conversation_id, server_id, role, content, created_at)
		VALUES (?, ?, ?, 'user', ?, ?)`, uuid.NewString(), conversation.ID, serverID, storedContent, now); err != nil {
		return ConversationDetail{}, err
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE agent_conversations SET updated_at = ? WHERE id = ?`, now, conversation.ID); err != nil {
		return ConversationDetail{}, err
	}

	stored, err := s.messages(ctx, conversation.ID)
	if err != nil {
		return ConversationDetail{}, err
	}
	history := []chatMessage{}
	start := 0
	if len(stored) > 24 {
		start = len(stored) - 24
	}
	for _, m := range stored[start:] {
		history = append(history, chatMessage{Role: m.Role, Content: m.Content})
	}
	if len(chatAttachments) > 0 && len(history) > 0 && history[len(history)-1].Role == "user" {
		history[len(history)-1].Attachments = chatAttachments
	}
	system := agentSystemPrompt(settings.Effort, settings.Permissions, settings.DatabaseAllowlist)
	if rules, ruleErr := s.Rules(ctx, serverID); ruleErr == nil {
		if rp := rulesPrompt(rules); rp != "" {
			system += "\n" + rp
		}
	}
	if recent := s.recentActionContext(ctx, serverID); recent != "" {
		system += "\n" + recent
	}
	tools := s.toolSchemas()
	maxTokens := maxTokensForEffort(settings.Effort)
	accumIn, accumOut := 0, 0
	accumCost := 0.0
	finalContent := ""
	pendingTitles := []string{}
	partialContent := ""
	toolNotes := []string{}
	stopNow := func() (ConversationDetail, error) {
		emit(StreamEvent{Type: "stopped", Message: "Stopped"})
		detail, detailErr := s.stoppedDetail(serverID, conversation.ID, partialContent, toolNotes)
		if detailErr == nil {
			return detail, nil
		}
		return ConversationDetail{}, context.Canceled
	}
	_ = stopNow

	for step := 0; step < 6; step++ {
		if settings.TokenCap > 0 && usage.MonthTokens+accumIn+accumOut >= settings.TokenCap {
			finalContent = "Stopped: monthly token cap reached for this server."
			break
		}
		if settings.CostCapUSD > 0 && usage.MonthCost+accumCost >= settings.CostCapUSD {
			finalContent = "Stopped: monthly cost cap reached for this server."
			break
		}
		emit(StreamEvent{Type: "status", Stage: "thinking", Message: "Thinking…"})
		req := chatRequest{
			ProviderID: spec.ID, Kind: spec.Kind, BaseURL: baseURL, APIKey: apiKey, Model: model,
			Effort: settings.Effort, System: system, Messages: history, Tools: tools, MaxTokens: maxTokens,
		}
		var resp chatResponse
		if s.hasStreamSink() && (spec.Kind == "openai" || spec.Kind == "openai-compatible" || spec.Kind == "anthropic") {
			wroteDelta := false
			resp, err = s.client.ChatStream(ctx, req, func(delta string) {
				if delta == "" {
					return
				}
				if !wroteDelta {
					wroteDelta = true
					emit(StreamEvent{Type: "status", Stage: "writing", Message: "Writing answer…"})
				}
				emit(StreamEvent{Type: "delta", Text: delta})
			})
		} else {
			resp, err = s.client.Chat(ctx, req)
			if err == nil && strings.TrimSpace(resp.Content) != "" && s.hasStreamSink() {
				emit(StreamEvent{Type: "status", Stage: "writing", Message: "Writing answer…"})
				emit(StreamEvent{Type: "delta", Text: resp.Content})
			}
		}
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, context.Canceled) {
				return stopNow()
			}
			plainErr := RedactSecrets(err.Error())
			emit(StreamEvent{Type: "error", Message: plainErr})
			s.insertAudit(context.Background(), AuditEvent{ServerID: serverID, ConversationID: conversation.ID, Kind: "error", Summary: "Provider request failed", Error: plainErr})
			return ConversationDetail{}, errors.New(plainErr)
		}
		if strings.TrimSpace(resp.Content) != "" {
			partialContent = strings.TrimSpace(resp.Content)
		}
		accumIn += resp.TokensIn
		accumOut += resp.TokensOut
		accumCost += estimateCostUSD(model, resp.TokensIn, resp.TokensOut)
		if len(resp.ToolCalls) == 0 {
			finalContent = strings.TrimSpace(resp.Content)
			if finalContent == "" {
				finalContent = "Done."
			}
			break
		}
		calls := []chatToolCall{}
		for _, call := range resp.ToolCalls {
			calls = append(calls, chatToolCall{ID: call.ID, Name: call.Name, Arguments: call.Arguments})
		}
		history = append(history, chatMessage{Role: "assistant", Content: resp.Content, ToolCalls: calls})
		pendingCreated := false
		for _, call := range calls {
			if ctx.Err() != nil {
				return stopNow()
			}
			emit(StreamEvent{Type: "tool", Tool: call.Name, ToolStatus: "running", Stage: "tool", Message: "Running " + call.Name + "…"})
			result, pendingTitle, pending := s.handleToolCall(ctx, serverID, conversation.ID, settings, call, &pendingCreated)
			if ctx.Err() != nil {
				if pendingTitle != "" {
					toolNotes = append(toolNotes, "Prepared approval (not executed): "+pendingTitle)
				} else {
					toolNotes = append(toolNotes, "Interrupted tool: "+call.Name)
				}
				emit(StreamEvent{Type: "tool", Tool: call.Name, ToolStatus: "error", Message: call.Name + " stopped"})
				return stopNow()
			}
			if pendingTitle != "" {
				pendingTitles = append(pendingTitles, pendingTitle)
				toolNotes = append(toolNotes, "Prepared approval (not executed): "+pendingTitle)
				emit(StreamEvent{Type: "tool", Tool: call.Name, ToolStatus: "pending", Message: "Approval needed: " + pendingTitle})
			} else {
				status := "done"
				note := "Completed tool: " + call.Name
				if strings.Contains(result, "(tool error)") || strings.Contains(result, "(permission denied)") || strings.Contains(result, "(preview error)") {
					status = "error"
					note = "Tool failed: " + call.Name
				}
				toolNotes = append(toolNotes, note)
				emit(StreamEvent{Type: "tool", Tool: call.Name, ToolStatus: status, Message: call.Name + " " + status})
			}
			if pending {
				// Engine stopped for approval; do not loop the model on unexecuted actions.
				continue
			}
			history = append(history, chatMessage{Role: "tool", ToolCallID: call.ID, Name: call.Name, Content: result})
		}
		if pendingCreated {
			finalContent = strings.TrimSpace(resp.Content)
			if finalContent == "" {
				if len(pendingTitles) == 1 {
					finalContent = "Approval needed before I can run: " + pendingTitles[0] + "."
				} else {
					finalContent = fmt.Sprintf("Approval needed before I can run %d actions. Review the approval cards below.", len(pendingTitles))
				}
			}
			break
		}
	}
	if finalContent == "" {
		finalContent = "I reached the step limit for this turn. Ask me to continue."
	}
	if ctx.Err() != nil {
		return stopNow()
	}
	assistantAt := s.now().UTC().Format(time.RFC3339)
	if _, err := s.db.ExecContext(ctx, `INSERT INTO agent_messages
		(id, conversation_id, server_id, role, content, tokens_in, tokens_out, cost_usd, model, created_at)
		VALUES (?, ?, ?, 'assistant', ?, ?, ?, ?, ?, ?)`,
		uuid.NewString(), conversation.ID, serverID, RedactSecrets(finalContent), accumIn, accumOut, accumCost, model, assistantAt); err != nil {
		return ConversationDetail{}, err
	}
	_, _ = s.db.ExecContext(ctx, `UPDATE agent_conversations SET updated_at = ? WHERE id = ?`, assistantAt, conversation.ID)
	s.insertAudit(ctx, AuditEvent{
		ServerID: serverID, ConversationID: conversation.ID, Kind: "chat", Summary: "Decora Chat reply",
		Decision: "completed", Result: finalContent,
	})
	emit(StreamEvent{Type: "done", Stage: "done", Message: "Done"})
	return s.GetConversation(ctx, serverID, conversation.ID)
}

func (s *Service) handleToolCall(ctx context.Context, serverID, conversationID string, settings ServerSettings, call chatToolCall, pendingCreated *bool) (string, string, bool) {
	tool := s.tools[call.Name]
	if tool == nil {
		return wrapUntrusted("tool error", "Unknown tool: "+call.Name), "", false
	}
	args := map[string]any{}
	if strings.TrimSpace(call.Arguments) != "" {
		if err := json.Unmarshal([]byte(call.Arguments), &args); err != nil {
			return wrapUntrusted("tool error", "Invalid arguments: "+err.Error()), "", false
		}
	}
	access := tool.Access
	destructiveHint := false
	if tool.DynamicAccess != nil {
		access, destructiveHint = tool.DynamicAccess(args)
	}
	if !s.hasPermission(settings.Permissions, tool.Module, access) {
		summary := fmt.Sprintf("Denied %s on %s: requires %s permission", tool.Name, tool.Module, access)
		s.insertAudit(ctx, AuditEvent{
			ServerID: serverID, ConversationID: conversationID, Kind: "permission", Module: tool.Module, Tool: tool.Name,
			Summary: summary, Reason: argString(args, "reason"), Decision: "denied", Risk: toolRisk(tool, args),
		})
		return wrapUntrusted("permission denied", summary+". Ask the owner to enable it in Decora Chat -> Permissions."), "", false
	}
	if tool.Mutating {
		reason := argString(args, "reason") + argString(args, "why")
		if strings.TrimSpace(reason) == "" {
			return wrapUntrusted("tool error", "reason is required for write/deploy/delete tools"), "", false
		}
		preview, err := tool.Preview(ctx, serverID, args)
		if err != nil {
			return wrapUntrusted("preview error", err.Error()), "", false
		}
		if argBool(args, "dry_run") {
			previewJSON, _ := json.Marshal(map[string]any{
				"dryRun": true, "title": preview.Title, "summary": preview.Summary, "risk": preview.Risk,
				"destructive": preview.Destructive || destructiveHint, "diff": preview.Diff,
			})
			s.insertAudit(ctx, AuditEvent{
				ServerID: serverID, ConversationID: conversationID, Kind: "dry_run", Module: tool.Module, Tool: tool.Name,
				Summary: preview.Title + " (dry run)", Reason: reason, Decision: "previewed", Risk: preview.Risk,
				BeforeData: preview.Before,
			})
			return wrapUntrusted("dry run preview", string(previewJSON)), "", false
		}
		destructive := preview.Destructive || destructiveHint
		if destructive && access != AccessDelete {
			if !s.hasPermission(settings.Permissions, tool.Module, AccessDelete) {
				summary := fmt.Sprintf("Denied %s on %s: destructive action requires delete permission", tool.Name, tool.Module)
				s.insertAudit(ctx, AuditEvent{
					ServerID: serverID, ConversationID: conversationID, Kind: "permission", Module: tool.Module, Tool: tool.Name,
					Summary: summary, Reason: reason, Decision: "denied", Risk: preview.Risk,
				})
				return wrapUntrusted("permission denied", summary+". Ask the owner to enable delete permission for this module."), "", false
			}
		}
		risk := preview.Risk
		if risk == "" {
			risk = RiskMedium
		}
		argsJSON, _ := json.Marshal(args)
		id := uuid.NewString()
		now := s.now().UTC().Format(time.RFC3339)
		if _, err := s.db.ExecContext(ctx, `INSERT INTO agent_actions
			(id, conversation_id, server_id, tool, module, access, title, reason, arguments, preview, diff, risk,
			 destructive, before_state, status, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'pending', ?)`,
			id, conversationID, serverID, tool.Name, tool.Module, access, preview.Title, reason, string(argsJSON),
			preview.Summary, preview.Diff, risk, boolInt(destructive), preview.Before, now); err != nil {
			return wrapUntrusted("tool error", err.Error()), "", false
		}
		s.insertAudit(ctx, AuditEvent{
			ServerID: serverID, ConversationID: conversationID, ActionID: id, Kind: "approval", Module: tool.Module,
			Tool: tool.Name, Summary: preview.Title, Reason: reason, Decision: "pending", Risk: risk,
			BeforeData: preview.Before, Result: preview.Summary,
		})
		*pendingCreated = true
		return "", preview.Title, true
	}
	started := time.Now()
	result, err := tool.Execute(ctx, serverID, args)
	elapsedMs := time.Since(started).Milliseconds()
	if !tool.Mutating {
		s.insertReadAudit(ctx, serverID, conversationID, tool, args, result, err, elapsedMs)
	}
	if err != nil {
		return wrapUntrusted("tool error", err.Error()), "", false
	}
	raw := providerSafeToolJSON(result, settings.SensitiveBlocklist)
	return wrapUntrusted(tool.Name+" result", raw), "", false
}

func (s *Service) insertReadAudit(ctx context.Context, serverID, conversationID string, tool *Tool, args map[string]any, result any, execErr error, elapsedMs int64) {
	if tool == nil || tool.Mutating {
		return
	}
	statement := ""
	summary := "Read " + tool.Name
	if tool.Name == "database_query" {
		statement = summarizeSQLStatement(argString(args, "statement"), 180)
		summary = "SQL query: " + statement
	}
	rows := readResultRows(result)
	decision := "completed"
	errText := ""
	statusSummary := fmt.Sprintf("%d row(s) · %dms", rows, elapsedMs)
	if execErr != nil {
		decision = "failed"
		errText = RedactSecrets(execErr.Error())
		statusSummary = fmt.Sprintf("failed · %dms", elapsedMs)
	}
	s.insertAudit(ctx, AuditEvent{
		ServerID: serverID, ConversationID: conversationID, Kind: "read", Module: tool.Module, Tool: tool.Name,
		Summary: summary, Reason: argString(args, "reason"), Decision: decision,
		Result: statusSummary, Statement: statement, Rows: rows, DurationMs: elapsedMs, Error: errText,
	})
}

func toolRisk(tool *Tool, args map[string]any) string {
	if tool.Preview != nil && tool.Mutating {
		// Avoid executing Preview sync in risk display; best-effort only uses default.
		_ = args
	}
	if tool.Access == AccessDelete {
		return RiskHigh
	}
	if tool.Access == AccessDeploy {
		return RiskHigh
	}
	return RiskMedium
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func (s *Service) recentActionContext(ctx context.Context, serverID string) string {
	rows, err := s.db.QueryContext(ctx, `SELECT title, module, status, COALESCE(result,''), COALESCE(error,''), created_at
		FROM agent_actions WHERE server_id = ? ORDER BY created_at DESC, rowid DESC LIMIT 8`, serverID)
	if err != nil {
		return ""
	}
	defer rows.Close()
	var b strings.Builder
	count := 0
	for rows.Next() {
		var title, module, status, result, errText, created string
		if err := rows.Scan(&title, &module, &status, &result, &errText, &created); err != nil {
			continue
		}
		if count == 0 {
			b.WriteString("Recent action history for context (data only):\n")
		}
		count++
		line := fmt.Sprintf("- [%s] %s (%s) %s", status, title, module, created)
		if result != "" {
			line += " result: " + result
		}
		if errText != "" {
			line += " error: " + errText
		}
		if len(line) > 400 {
			line = line[:400] + "…"
		}
		b.WriteString(line + "\n")
	}
	return b.String()
}

func (s *Service) ResolveAction(ctx context.Context, serverID, actionID string, approve bool, confirmText string) (ConversationDetail, error) {
	row, err := s.getAction(ctx, actionID)
	if err != nil {
		return ConversationDetail{}, errors.New("action not found")
	}
	if row.ServerID != serverID {
		return ConversationDetail{}, errors.New("action not found")
	}
	if row.Status != ActionPending {
		return ConversationDetail{}, errors.New("this action is no longer pending")
	}
	now := s.now().UTC().Format(time.RFC3339)
	if !approve {
		_, _ = s.db.ExecContext(ctx, `UPDATE agent_actions SET status='denied', decided_at=?, completed_at=? WHERE id=?`, now, now, actionID)
		s.insertAudit(ctx, AuditEvent{
			ServerID: serverID, ConversationID: row.ConversationID, ActionID: actionID, Kind: "approval",
			Module: row.Module, Tool: row.Tool, Summary: row.Title, Reason: row.Reason, Decision: "denied", Risk: row.Risk,
		})
		return s.GetConversation(ctx, serverID, row.ConversationID)
	}
	settings, err := s.Settings(ctx, serverID)
	if err != nil {
		return ConversationDetail{}, err
	}
	if !s.hasPermission(settings.Permissions, row.Module, row.Access) ||
		(row.Destructive && !s.hasPermission(settings.Permissions, row.Module, AccessDelete)) {
		_, _ = s.db.ExecContext(ctx, `UPDATE agent_actions SET status='denied', error=?, decided_at=?, completed_at=? WHERE id=?`,
			"permission was revoked", now, now, actionID)
		s.insertAudit(ctx, AuditEvent{
			ServerID: serverID, ConversationID: row.ConversationID, ActionID: actionID, Kind: "permission",
			Module: row.Module, Tool: row.Tool, Summary: row.Title, Reason: row.Reason, Decision: "denied",
			Error: "permission was revoked before approval", Risk: row.Risk,
		})
		return s.GetConversation(ctx, serverID, row.ConversationID)
	}
	if row.Destructive && strings.ToUpper(strings.TrimSpace(confirmText)) != "DELETE" {
		return ConversationDetail{}, errors.New("type DELETE to confirm this destructive action")
	}
	tool := s.tools[row.Tool]
	if tool == nil {
		return ConversationDetail{}, errors.New("this tool is no longer available")
	}
	args := map[string]any{}
	if strings.TrimSpace(row.Arguments) != "" {
		if err := json.Unmarshal([]byte(row.Arguments), &args); err != nil {
			return ConversationDetail{}, err
		}
	}
	_, _ = s.db.ExecContext(ctx, `UPDATE agent_actions SET status='executing', decided_at=? WHERE id=?`, now, actionID)
	s.insertAudit(ctx, AuditEvent{
		ServerID: serverID, ConversationID: row.ConversationID, ActionID: actionID, Kind: "approval",
		Module: row.Module, Tool: row.Tool, Summary: row.Title, Reason: row.Reason, Decision: "accepted", Risk: row.Risk,
	})
	resultValue, execErr := tool.Execute(ctx, serverID, args)
	finished := s.now().UTC().Format(time.RFC3339)
	health := s.healthCheck(ctx, serverID)
	status := ActionSucceeded
	errText := ""
	after := ""
	resultText := ""
	if execErr != nil {
		status = ActionFailed
		errText = RedactSecrets(execErr.Error())
	} else {
		raw, _ := json.Marshal(resultValue)
		after = RedactSecrets(string(raw))
		resultText = RedactSecrets(string(raw))
	}
	snapshotID := uuid.NewString()
	_, _ = s.db.ExecContext(ctx, `INSERT INTO agent_snapshots (id, action_id, server_id, module, description, before_data, after_data, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, snapshotID, actionID, serverID, row.Module, row.Title, row.BeforeState, after, finished)
	_, _ = s.db.ExecContext(ctx, `UPDATE agent_actions SET status=?, result=?, after_state=?, health_status=?, error=?, completed_at=? WHERE id=?`,
		status, resultText, after, health, errText, finished, actionID)
	s.insertAudit(ctx, AuditEvent{
		ServerID: serverID, ConversationID: row.ConversationID, ActionID: actionID, Kind: "action",
		Module: row.Module, Tool: row.Tool, Summary: row.Title, Reason: row.Reason, Decision: status, Risk: row.Risk,
		BeforeData: row.BeforeState, AfterData: after, Result: resultText, Error: errText, Health: health,
	})
	if row.ConversationID == "" {
		return ConversationDetail{}, nil
	}
	resultMarkdown := formatActionResultMarkdown(row.Title, row.Module, status, resultText, errText, health)
	s.appendActionResultMessage(ctx, serverID, row.ConversationID, resultMarkdown, finished)
	return s.GetConversation(ctx, serverID, row.ConversationID)
}

func (s *Service) RollbackAction(ctx context.Context, serverID, actionID string) (ConversationDetail, error) {
	row, err := s.getAction(ctx, actionID)
	if err != nil {
		return ConversationDetail{}, errors.New("action not found")
	}
	if row.ServerID != serverID {
		return ConversationDetail{}, errors.New("action not found")
	}
	if row.Status != ActionSucceeded {
		return ConversationDetail{}, errors.New("only successful actions can be rolled back")
	}
	tool := s.tools[row.Tool]
	if tool == nil || tool.Rollback == nil {
		return ConversationDetail{}, errors.New("automatic rollback is not available for this action")
	}
	settings, err := s.Settings(ctx, serverID)
	if err != nil {
		return ConversationDetail{}, err
	}
	if !s.hasPermission(settings.Permissions, row.Module, row.Access) {
		return ConversationDetail{}, errors.New("permission for this module was revoked")
	}
	args := map[string]any{}
	if strings.TrimSpace(row.Arguments) != "" {
		_ = json.Unmarshal([]byte(row.Arguments), &args)
	}
	if err := tool.Rollback(ctx, serverID, args, row.BeforeState); err != nil {
		return ConversationDetail{}, err
	}
	now := s.now().UTC().Format(time.RFC3339)
	health := s.healthCheck(ctx, serverID)
	_, _ = s.db.ExecContext(ctx, `UPDATE agent_actions SET status='rolled_back', rolled_back_at=?, health_status=? WHERE id=?`, now, health, actionID)
	_, _ = s.db.ExecContext(ctx, `UPDATE agent_snapshots SET rolled_back_at=? WHERE action_id=?`, now, actionID)
	s.insertAudit(ctx, AuditEvent{
		ServerID: serverID, ConversationID: row.ConversationID, ActionID: actionID, Kind: "rollback",
		Module: row.Module, Tool: row.Tool, Summary: "Rolled back: " + row.Title, Reason: "Owner requested rollback",
		Decision: "rolled_back", Risk: row.Risk, BeforeData: row.AfterState, AfterData: row.BeforeState, Health: health,
	})
	if row.ConversationID == "" {
		return ConversationDetail{}, nil
	}
	s.appendActionResultMessage(ctx, serverID, row.ConversationID, formatRollbackMarkdown(row.Title, row.Module, health), now)
	return s.GetConversation(ctx, serverID, row.ConversationID)
}

func (s *Service) healthCheck(ctx context.Context, serverID string) string {
	if s.deps.Overview == nil {
		return "health check unavailable"
	}
	checkCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	overview, err := s.deps.Overview.Overview(checkCtx, serverID)
	if err != nil {
		return "health check failed: " + RedactSecrets(err.Error())
	}
	return fmt.Sprintf("healthy · load %s · memory %s · CPU %.1f%%", firstNonEmpty(overview.Load, "—"), firstNonEmpty(overview.MemoryUsed, "—"), overview.CPUPercent)
}

// AuditPage returns one page of permission/action/chat history, newest first.
func (s *Service) AuditPage(ctx context.Context, serverID string, limit, offset int) (AuditPage, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 200 {
		limit = 200
	}
	if offset < 0 {
		offset = 0
	}
	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM agent_audit WHERE server_id = ?`, serverID).Scan(&total); err != nil {
		return AuditPage{}, err
	}
	page := AuditPage{Events: []AuditEvent{}, Total: total, Limit: limit, Offset: offset}
	rows, err := s.db.QueryContext(ctx, `SELECT id, server_id, conversation_id, action_id, kind, module, tool, summary,
		reason, decision, risk, before_data, after_data, result, error, health, statement, rows_count, duration_ms, created_at
		FROM agent_audit WHERE server_id = ? ORDER BY created_at DESC, rowid DESC LIMIT ? OFFSET ?`, serverID, limit, offset)
	if err != nil {
		return AuditPage{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var e AuditEvent
		if err := rows.Scan(&e.ID, &e.ServerID, &e.ConversationID, &e.ActionID, &e.Kind, &e.Module, &e.Tool, &e.Summary,
			&e.Reason, &e.Decision, &e.Risk, &e.BeforeData, &e.AfterData, &e.Result, &e.Error, &e.Health,
			&e.Statement, &e.Rows, &e.DurationMs, &e.CreatedAt); err != nil {
			return AuditPage{}, err
		}
		e.Summary = RedactSecrets(e.Summary)
		e.Reason = RedactSecrets(e.Reason)
		e.BeforeData = RedactSecrets(e.BeforeData)
		e.AfterData = RedactSecrets(e.AfterData)
		e.Result = RedactSecrets(e.Result)
		e.Error = RedactSecrets(e.Error)
		page.Events = append(page.Events, e)
	}
	page.HasMore = offset+len(page.Events) < total
	return page, nil
}

func (s *Service) Audit(ctx context.Context, serverID string, limit int) ([]AuditEvent, error) {
	page, err := s.AuditPage(ctx, serverID, limit, 0)
	if err != nil {
		return nil, err
	}
	return page.Events, nil
}

func (s *Service) ExportAudit(ctx context.Context, serverID string) (string, error) {
	events, err := s.Audit(ctx, serverID, 300)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	w := csv.NewWriter(&b)
	_ = w.Write([]string{"time", "kind", "module", "tool", "summary", "reason", "decision", "risk", "actor", "before", "after", "result", "error", "health", "actionId", "conversationId"})
	for _, e := range events {
		_ = w.Write([]string{e.CreatedAt, e.Kind, e.Module, e.Tool, e.Summary, e.Reason, e.Decision, e.Risk, "owner",
			e.BeforeData, e.AfterData, e.Result, e.Error, e.Health, e.ActionID, e.ConversationID})
	}
	w.Flush()
	return b.String(), w.Error()
}
