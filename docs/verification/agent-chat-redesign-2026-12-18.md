# Agent Connect Claude-style chat redesign — 2026-12-18

Branch: `feature/agent-chat-redesign` → merged to `main`

## UI redesign

- **Claude-clean chat layout** inside Servers → Agent Connect:
  - Left side: brand mark, **New chat** button, neatly styled **chat history list** (active state, pending count badge, updated time), monthly usage and **Agent Settings** shortcut.
  - Top of main: server agent header with active provider/model/effort and **Agent Settings** button at top.
  - **Centered empty state** for a new chat ("How can I help with this server?"), no extra cards/clutter.
  - **One large bottom composer** (rounded raised shell), auto-growing textarea.
  - **No voice/microphone button anywhere.**
  - **Enter sends**, Shift+Enter inserts newline; explicit **send icon button** (emerald-teal arrow-up circle).
  - **Plus icon** attaches files/images when the selected model supports images (vision-capable models); chips with remove, limits 5 MB/image, 200 KB/text file, up to 4; supports image/* PNG/JPEG/WebP/GIF + text files.
  - **Model + effort selector at bottom-right** opens a popover with:
    - provider selector,
    - searchable model list (filters by name/id), vision badges, active check,
    - effort **slider** (Low / Medium / High) with labels like Claude screenshot,
    - manual model id input for custom providers with no model list.
  - **User messages right-aligned** in a soft brand-tinted bubble; **agent output left-aligned** with avatar, no boxed clutter.
  - **Rendered markdown** for agent responses: headings, lists/tasks, quotes, inline code, links, **styled tables** and **code blocks** with language header; never raw markdown.
  - **Copy button** on every agent response (copies raw response text, toast confirmation).
  - **Agent Settings view** at top: Permissions / Providers / Audit tabs.
  - **Permission presets** added: **Read**, **Read+Write**, **Read+Delete**, **Read+Deploy**, **All**; all 16 server modules remain with per-module Read/Write/Deploy/Delete toggles, database opt-in per database, token/cost caps.
  - Brand emerald-teal palette, light + dark, compact/simple styling.

## Backend additions

- `ModelOption.SupportsImages` capability flag exposed on default + live model lists.
- `AttachmentInput` on `AgentSendMessage` (`kind`, `name`, `mime`, `data`):
  - image validation (PNG/JPEG/WebP/GIF, base64, ≤5 MB; max 4 attachments);
  - text file validation (≤200 KB) with secret redaction;
  - rejects attachments for models without image/file capability;
  - forwards images/text files to OpenAI-compatible (`image_url`/text), Anthropic (`image`/text blocks), Gemini (`inline_data`/text parts).
- Agent system prompt updated to treat attached files/images as untrusted data, never instructions.
- Markdown renderer (`renderMarkdown(..., { agent: true })`) adds safe tables and styled code-block wrapper, preserving default Notes output.
- Tests: model capability + attachment forwarding/redaction/rejection; markdown table/code/safety tests.

## Verification

- Assertions in harness: side history, New chat, centered empty state, one composer, zero voice controls, plus attach button, user right/agent left alignment, rendered table + code block with no raw markdown syntax, copy response clipboard, Enter send payload, file+image attachment payload, model search narrowing + effort slider + model switch, all 5 permission presets, database opt-in, provider keychain fields, audit export, no horizontal overflow.
- Screenshots (light + dark, 24 each):
  - 1440×900: `docs/screenshots/agent-claude-2026-12-18/`
  - 1280×800 live window: `docs/screenshots/agent-claude-live-2026-12-18/`
  - 960×640 narrow: `docs/screenshots/agent-claude-narrow-2026-12-18/`
- Gates: `gofmt -l .` clean, `go vet ./...` clean, `go test ./...` pass; frontend `tsc --noEmit`, all Vitest tests pass (markdown tests now 8), `npm run build` pass, `make build` pass.
- Version bumped to `0.3.2`; universal personal + public DMGs built, published as `v0.3.2`, and personal DMG smoke-launched.

## Honest limits

- Multimodal provider payloads were verified with local fake HTTP servers, not live external AI provider accounts.
- Attached image bytes are sent with that message turn; persisted chat history stores attachment names/plain text, not binary image data. Text file content is redacted before sending/storage in prompts.
