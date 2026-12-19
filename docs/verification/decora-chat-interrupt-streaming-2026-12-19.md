# Decora Chat interrupt, live streaming & advanced interaction — 2026-12-19

Release `0.3.6`; branch `feature/decora-chat-interrupt` → `main`.

## Interrupt / Stop
- Backend tracks runs by `runId` (multiple runs per server supported). `SendMessageRun` registers a cancellable context propagated through provider HTTP calls and tool execution; `Stop(serverID, runID)` cancels only that run, waits briefly, and returns the persisted conversation.
- Cancellation persists an assistant message: `### Stopped`, optional partial answer, bullet list of **what already happened** (completed tools / prepared-but-not-executed approvals / interrupted tool), `_Run stopped by owner._`; audit `chat/stopped`.
- Frontend: while sending the send button becomes a red **Stop** icon button (`aria-label="Stop response"`); **Esc** also stops; composer returns to ready immediately (sending false before awaiting stop); stopped/queued run state never leaves a spinner. Stop + new message immediately works (new send waits for stop promise first).
- Tests: stop during thinking, stop during a blocking read tool call (reports `Interrupted tool: terminal_section`), stop then immediate new message, stopped audit; harness stop button + Esc + queued-after-stop.

## Live streaming + interaction
- Backend emits `agent:stream` Wails events (`status`, `delta`, `tool`, `done`, `stopped`, `error`) with runId/serverId/conversationId. App startup sets the sink via `runtime.EventsEmit`.
- Real token streaming for OpenAI / DeepSeek / OpenAI-compatible providers via SSE `stream:true` + `stream_options.include_usage`; handles `delta.content`, `reasoning_content` (ignored as chain-of-thought), fragmented `delta.tool_calls` (id/name/arguments by index), usage chunks, `[DONE]`, and normal JSON fallback. Anthropic/Gemini fall back to single-delta delivery (existing non-stream client).
- DeepSeek error surfacing: provider JSON error message parsed into plain language (e.g. `provider request failed (HTTP 401): Authentication Fails, Your api key is invalid`) with Retry button in chat.
- Frontend: instant optimistic user bubble; live status line (`Thinking…` → `Running files_list…` → `Writing answer…`) with elapsed timer; real delta text rendered progressively; clickable tool tag chips with detail; no bare spinner in the response path.
- Slash menu (`/`): `/clear`, `/model`, `/permissions`, `/help` (arrow keys + Enter/click). Enter send / Shift+Enter newline.
- Auto-scroll pauses when user scrolls up, with **Jump to latest** button; code blocks have a Copy button; answers have Copy; failure banner has **Retry**.
- Queued message while busy: type + Enter while sending → queued chip; sends automatically after completion or after Stop.
- Chat management: search chats (backend LIKE search), inline rename, delete, edit-and-resend user message (backend deletes target/later messages + actions then resends), multi-run backend support.

## Verification
- Go: `gofmt`, `go vet ./...`, `go test ./...` pass; new DeepSeek SSE/tool-call/error test; stop-thinking/tool/new-message tests.
- Frontend: `tsc --noEmit`, Vitest, build pass; native `make build`.
- Harness: 22 advanced captures light/dark (hi thinking/streaming/reply, tool tag/reply, slash, jump-bottom, stop+queued, stopped, error+retry, chat search); existing 44-capture Decora Chat regression passes.
- Screenshots (ignored by git per new policy): `docs/screenshots/decora-chat-advanced-2026-12-19/`.

## Honest limits
- Real token streaming implemented for OpenAI/DeepSeek/OpenAI-compatible; Anthropic/Gemini use single-delta fallback.
- Backend supports parallel runs by runId; the current chat UI tracks one foreground run at a time (switching chats does not cancel backend runs, but full per-chat parallel run-state UI with working/unread badges is not complete).
- Screenshot cleanup: commit `11261b8` deleted 4,528 tracked screenshots, added ignore rules; kept only `build/appicon.png`, `frontend/public/favicon.svg`, `frontend/src/assets/brand-icons/*.svg`.
