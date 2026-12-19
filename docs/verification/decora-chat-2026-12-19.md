# Decora Chat redesign — 2026-12-19

Branch: `feature/decora-chat` → merged to `main`; release `0.3.4`.

## What changed

1. **Renamed everywhere to Decora Chat**: server sidebar entry, toolbar, chat header, sidebar brand, loader (`Opening Decora Chat`), composer placeholder (`Message Decora Chat...`), cap/error copy, permissions copy, audit copy. No visible `Agent Connect` text remains. Backend system prompt/errors now say Decora Chat; audit summary is `Decora Chat reply`.
2. **Single settings entry**: removed the top-right header settings button completely. Only one entry remains: bottom-left below the chat history list, named **Decora AI Settings**.
3. **Recent actions as compact chips**: completed/denied/rolled-back actions are no longer full cards in the conversation. They appear in one compact `Recent` chip row (collapsed by default); clicking a chip opens an **Action details** modal with rendered result markdown. Pending approvals still use full approval cards. Card arguments are pretty-printed (no literal `\n` escapes).
4. **Streaming/typing response delivery**: sending shows typing dots; new assistant messages (chat replies, executed action results, rollbacks) reveal progressively line-by-line with a blinking caret, including tables and code blocks as complete markdown; copy button remains per response.
5. **Clean loader**: dedicated centered `.agent-loading-shell` / `.agent-loader` with one spinner and label only, no overlapping icon. Verified by a delayed-mock load test and overlap bounding-box assertion.
6. **Action execution result as chat output**: backend appends a markdown assistant message when an action executes (and on rollback), with heading, summary table, field table, fenced code blocks for multiline output/errors, and health check. `result` JSON is never shown raw in chat; tests assert no literal `\n`, raw JSON or raw markdown markers in rendered chat output. The action detail modal renders the same markdown too.
7. **Rules section**: new Decora AI Settings → **Rules** tab (add/edit/delete Want / Do not want rules) backed by migration `0016_decora_chat.sql` (`agent_rules`) and APIs `AgentSaveRule` / `AgentDeleteRule`. Rules are loaded in `State` and injected into the system prompt for every chat on that server; tested against the fake provider request.
8. **Permissions audit + presets**: added the missing **Decora Chat** module so the permission page covers all 17 server/nav modules (16 server operation modules + Decora Chat) with 4 toggles each. Presets renamed/added exactly: **Read only**, **Read+Write**, **Read+Delete**, **Read+Deploy**, **All**. Existing per-module toggles, database opt-in, caps and save behavior kept.
9. **Pagination**: chat history sidebar renders 10 chats per page with `1 / 2` Prev/Next (backend `AgentConversations`, `ConversationsTotal`); Audit renders 10 events per page with Page X of Y, Previous/Next, total count and CSV export (backend `AgentAudit(limit, offset)` returning `AuditPage`). Never loads/renders all chats or audit events at once.
10. **Sidebar collapse on open**: clicking **Decora Chat** from any other server page immediately sets the server sidebar collapsed (icon-only), giving chat full width. App passes `onCollapseSidebar`; `ServerTab` invokes it only for Decora Chat.
11. **Claude-like spec kept**: centered empty state, one large bottom composer, no voice/mic button, Enter sends, send icon button, plus attach for vision models (file+image verified), model selector with search + effort slider, copy button, user right/agent left, new chat + side history, emerald-teal light/dark, compact styling.
12. **Owner corrections honored**: no separate security-violation alert added (Firewall stays the security surface); no context used/remaining meter added (removed the old sidebar usage block).

## Backend changes

- `internal/store/migrations/0016_decora_chat.sql`: `agent_rules` table.
- `internal/agent/types.go`: `Rule`, `RuleInput`, `ConversationPage`, `AuditPage`, `State.Rules`, `State.ConversationsTotal`, `chat` module.
- `internal/agent/service.go`: `Rules`, `SaveRule`, `DeleteRule`, `rulesPrompt` appended to every chat system context; `ConversationsPage`; `AuditPage`; action-result/rollback assistant message append.
- `internal/agent/results.go`: `formatActionResultMarkdown` / `formatRollbackMarkdown` / JSON-to-markdown conversion; decodes `\n`, never emits raw JSON/literal escapes.
- `app.go`: `AgentConversations`, `AgentRules`, `AgentSaveRule`, `AgentDeleteRule`; `AgentAudit(serverID, limit, offset)` returns `AuditPage`.
- Tests: rules CRUD + prompt inclusion; conversation/audit pagination non-overlapping; action result message markdown; migration count 16; tool coverage for all 17 permission modules.

## Verification

- Gates: `gofmt -l .` clean, `go vet ./...` clean, `go test ./...` pass; frontend `tsc --noEmit`, Vitest all pass (new `agentMarkdown.test.ts`, markdown tests), `npm run build`, `make build`.
- Harness assertions include: Decora Chat rename/no visible Agent Connect; collapsed sidebar width; zero top settings buttons and exactly one bottom-left Decora AI Settings; no voice; no usage meter; loader single icon/no overlap; rendered table/code/no raw markdown; copy; recent chips collapsed + chip modal rendered result; approve streams result message growth → rendered markdown action output with table/code and no JSON/literal `\n`/`**`; rollback streams message and modal rolled-back result; model search + effort slider; file+image attach + Enter send + streaming reply; centered empty state; chat history 10 per page → 2/2 page with 8 → back; 17 permission cards/68 toggles + all 5 presets; database opt-in; rules add/edit/delete; provider keychain flow; audit 10 per page → page 2 → CSV export; no horizontal overflow.
- Evidence screenshots (light + dark):
  - 1440×900: `docs/screenshots/decora-chat-2026-12-19/` (36 captures)
  - 1280×800 live window: `docs/screenshots/decora-chat-live-2026-12-19/` (36 captures)
  - 960×640 narrow: `docs/screenshots/decora-chat-narrow-2026-12-19/` (36 captures)
- Full 19-page regression harness passed **352 captures** light/dark (temporary wide run; relevant chat evidence above kept).

## Exact click path for each check

| Check | Click path |
| --- | --- |
| Rename + collapsed sidebar | Open a saved server → click any server page e.g. **Quick actions** in left server sidebar → click **Decora Chat**. Sidebar collapses to icons; page toolbar, chat header, sidebar brand, composer placeholder all read **Decora Chat**. |
| Clean loader | In the same step, the centered **Opening Decora Chat** loader shows one spinner beside its label (no icon overlap). |
| Single settings entry | In chat, no top-right settings button; look at bottom-left below **Chats** → **Decora AI Settings** (only entry). |
| Recent action chips | Active chat → compact **RECENT** chip row above composer → click a chip (e.g. **Restart queue worker**) → **Action details** modal renders heading/table/code. |
| Streaming + action output | Approval card → **Approve** (e.g. Update .env queue config) → typing dots → result streams into chat as rendered markdown heading/table/code + Copy; or send a message with Enter. |
| Rollback | Recent chip → Action details modal → **Rollback** → modal and chat both show rolled-back output. |
| Rules | Decora AI Settings → **Rules** → choose Want / Do not want → type rule → **Add rule**; pencil edits (Save rule), trash deletes. Rules are sent in every chat context. |
| Permissions presets | Decora AI Settings → **Permissions** → buttons **Read only**, **Read+Write**, **Read+Delete**, **Read+Deploy**, **All**; 17 module cards (incl. Decora Chat) + database opt-in → **Save permissions**. |
| Chat history pagination | Chat sidebar **Chats** list (10 per page) → bottom `1 / 2` prev/next arrows. |
| Audit pagination | Decora AI Settings → **Audit** → `Page 1 of N · total events`, **Previous** / **Next** (10 per page), **Export CSV**. |
| Model + effort + attach | Composer bottom-right model trigger → provider select / **Search models** / effort slider Low–Medium–High → pick model; plus icon attaches image/text file on vision model; Enter or arrow-up button sends. |
| Empty state / new chat | Chat sidebar top **+** (New chat) → centered **How can I help with this server?** |
| History | Decora AI Settings → Audit pagination + chat sidebar pages; recent chips only show latest 6 completed actions, not all. |

## Honest limits

- Verification used the injected live harness fake backend for chat history/rules/actions; provider rules-in-context and action-result messages were also verified with local httptest provider servers, not live external AI accounts.
- Streaming is a smooth client-side progressive reveal of the completed provider response (provider APIs remain non-streaming); it still shows typing dots while waiting and reveals markdown line-by-line.
- Audit export still exports the top 300 events as CSV while the on-screen audit list is paginated 10 at a time.
- The `chat` permission module is a settings/history permission surface (no server mutation tools), while all 16 server modules have tool coverage verified by test.
