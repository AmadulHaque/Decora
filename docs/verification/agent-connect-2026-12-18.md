# Decora Agent Connect — verification report 2026-12-18

Branch: `feature/agent-connect` → merged to `main`

## What was built

**Inside Servers, not a separate service:** a new **Agent Connect** sidebar section on every server workspace.

### Providers and models
- Provider catalog (10): **Claude (Anthropic)**, **OpenAI/ChatGPT**, **Google Gemini**, **OpenRouter**, **DeepSeek**, **Groq**, **Mistral**, **xAI Grok**, **Together AI**, and **Custom OpenAI-compatible** (e.g. Command Code).
- Provider selection shows models (live `/models` call with fallback to built-in model list for common providers; custom endpoints list their own models or accept a manual model id).
- Choose model + effort (Low / Medium / High); switch provider/model/effort anytime per server.
- API keys are stored **only in the OS keychain** (`decora.agent.providers`, accounts `provider:<id>:api_key`); never in SQLite, never shown after save, never returned by the API, never sent to an AI provider.

### Chat and tool use
- Per-server conversations; messages persisted in SQLite with token/cost accounting; New chat + conversation history switcher.
- Agent can use tools across **all 16 server modules**: Overview, Quick actions, PM2, Runtimes, Processes & services, Terminal, SSH keys, Files, Docker, Web server, Deploy, Backups, Databases, Cron, Users, Firewall.
- Tool definitions are permission-gated at execution; denied attempts are audited.
- Databases are **opt-in per saved database**: the owner checks specific databases in Permissions; agent tools only expose and query checked databases (and server ownership is checked).

### Safety layers
- **Permission matrix:** per module **Read / Write / Deploy / Delete** toggles (16 × 4), plus presets (Read for all / Clear all) and explicit Save.
- **Approval cards:** every write/deploy/delete call becomes a pending action card showing: tool + module/access, risk, **Why needed**, preview/summary, **Exact action** arguments, preview diff when available, and health after execution.
- **Destructive extra confirm:** destructive actions require the owner to type `DELETE`; the button stays disabled until then and the backend enforces the same check.
- **Dry-run / preview:** mutating tools accept `dry_run:true`; previews represent the change without execution and are audited.
- **Snapshots + rollback:** mutating actions capture a before snapshot (file content/existence for Files in v1). Supported file actions (write, delete, rename, chmod) expose Rollback after success; unsupported actions do not offer it.
- **Health check after execution:** after an approved action runs, Decora reads server overview and stores health status on the action/audit.
- **Audit + permission history:** every approval request, accept/deny, permission denial, dry run, execution result, error, health, rollback, before/after snapshot and why/reason is recorded; Audit tab shows history and exports CSV.
- **Token/cost caps:** per-server monthly token cap and USD cost cap; usage displayed in the header; exhausted cap blocks new messages and is audited (`cap_blocked`).
- **Prompt-injection guard:** system prompt explicitly treats tool results, files, logs, web content and DB rows as untrusted data and forbids following instructions inside them. Tool results are wrapped in `UNTRUSTED_SERVER_DATA` boundaries.
- **Secret handling/redaction:** user messages and tool results are redacted (passwords, API keys, bearer tokens, private keys, known credential formats); private SSH key material is withheld from AI; tool execution stays local inside Decora.
- **Blame trail:** audit rows record actor `owner`, decision, reason, timestamps, before/after/result/health; export includes these columns.

### Schema
`0015_agent_connect.sql`: `agent_providers` (non-secret id/base URL only), `agent_server_settings`, `agent_conversations`, `agent_messages`, `agent_actions`, `agent_snapshots`, `agent_audit`. No secret columns; keys are keychain-only.

## Tests / gates

- Agent package tests (`internal/agent`, 8 tests):
  - provider catalog + prompt guard + redaction
  - OpenAI/Anthropic/Gemini HTTP clients (models + tool calling + usage) against local `httptest` servers
  - tool coverage asserts every one of the 16 modules has agent tools
  - provider keys only in secret store (no SQLite secret columns/values)
  - approval → execute → snapshot → health check → rollback → audit kinds → CSV export; secret not sent to provider or stored in audit
  - permission denial audit + database opt-in enforcement
  - destructive delete requires typed DELETE; rollback restores deleted content
  - dry-run preview creates no action and does not modify files; token usage and monthly cap enforcement + `cap_blocked` audit
- `gofmt -l .` clean; `go vet ./...` clean; `go test ./...` pass.
- Frontend `tsc --noEmit` pass; 10 files / 46 Vitest tests pass; `npm run build` pass.
- `make build` pass.
- Native smoke launch (`DECORA_DATA_DIR` isolated): app window opened; migrations = 15; tables `agent_actions`, `agent_audit`, `agent_conversations`, `agent_messages`, `agent_providers`, `agent_server_settings`, `agent_snapshots` present.

## Screenshots (light + dark)

- Agent Connect harness 1440×900: `docs/screenshots/agent-connect-2026-12-18/` (18)
- Live app window 1280×800: `docs/screenshots/agent-connect-live-2026-12-18/` (18)
- Narrow 960×640: `docs/screenshots/agent-connect-narrow-2026-12-18/` (18)
- 19-page design recheck wide: `docs/screenshots/design-agent-recheck-2026-12-18/` (38 = 19 pages × light/dark)
- 19-page design recheck narrow: `docs/screenshots/design-agent-recheck-narrow-2026-12-18/` (38)

Key Agent captures: `agent-chat-*`, `agent-approval-card-*`, `agent-destructive-confirm-*`, `agent-approved-*`, `agent-rolledback-*`, `agent-chat-reply-*`, `agent-permissions-*`, `agent-providers-*`, `agent-audit-*`.

Harness assertions covered: pending approval cards with reason/exact action/risk; destructive approval disabled until `DELETE` typed; normal approval → succeeded/health → rollback; send/reply; 16 module cards × 4 permission toggles; database opt-in checkbox; 10 provider cards; custom provider base URL + keychain-only save (API key input empty after save); custom provider model load; audit list and CSV download; no horizontal overflow.

## Honest limits

- Provider clients are verified against local `httptest` fake endpoints (OpenAI-compatible, Anthropic, Gemini); no real external provider API keys were used for live network calls.
- Server tool handlers call existing Decora backend services; UI verification uses the production frontend with the injected mock backend. No real server was modified by an agent in this verification.
- Automatic rollback is implemented for Files write/delete/rename/chmod in this version; other modules record before/after audit and health but do not expose an automatic Rollback button unless a tool implements it.
- Agent state/audit/chat tables are SQLite; provider secrets are keychain-only. File-content snapshots are kept locally in the app database for rollback and audit before/after data; audit/export redacts secret-looking values.
