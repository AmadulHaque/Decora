# Processes & services structured page verification — 2026-12-18

Branch: `feature/processes-structured`, cut from clean `main` at `af737f7`.

## Scope

S11 Processes page with three structured tabs: Processes, Services (with failed badge) and
Listening ports. Search/filter, sorting columns, process details, process signals, service
start/stop/disable/enable and status/logs/unit viewers, confirmations, loading/empty/error
states.

## What was completed / fixed

- **Process details** now render as a structured key/value grid (PID, PPID, USER, STAT,
  CPU, MEM, RSS, VSZ, ELAPSED, COMMAND) instead of raw `<pre>` output; log/status/unit
  viewers still use the code block where raw command output is appropriate.
- **Suspend/Resume process now require confirmation** naming the process and PID, the
  exact signal (SIGSTOP/SIGCONT) and effect; confirming updates the suspended row state
  and button icon/title. Stop (SIGTERM) / Kill (SIGKILL) confirmations now include the
  name and PID as well as the signal and cleanup consequence.
- **Disable service at boot now requires confirmation** naming the unit and explaining it
  will not start automatically after a reboot; Stop service confirmation names the unit and
  says it stays stopped until started again.
- Renamed the jargon service “tail” action to **Logs**.
- Added real initial loading state (`Reading processes…`) and structured error state
  (`Could not read processes` + backend message + **Try again** retrying all three queries)
  instead of showing empty tables on initial failure.
- Added `PROCESSES_SHOTS` walk-through with recorded mock process/service actions and mock
  service status/log/unit outputs; mock supports an all-queries error flag.

## Verified behaviours (harness assertions)

- Processes default hides kernel thread (8 rows), summary shows `200 processes, load …`;
  filter `php` narrows to 4 rows; no-match shows `No matching processes.`; unchecking
  Hide kernel threads shows 9 rows including `[kthreadd]`.
- Process details structured rows ≥9, no `<pre>`, includes PID 108434 + COMMAND; cancelable
  close.
- Suspend confirm names `Suspend process`, `SIGSTOP`, `php (PID 108434)`, effect; confirming
  asserts `ProcessAction(108434, stop)`, updates row to Resume; Resume confirm names
  SIGCONT and asserting `ProcessAction(108434, cont)` returns button to Suspend.
- Stop (SIGTERM) and Kill (SIGKILL) confirmations name PID/signal/consequence (cancelled).
- Services tab: 11 rows, `1 failed` tab badge, nginx filter 1 row, Failed state filter 1
  row (caddy); Start service on apparmor asserts `ServiceAction(apparmor.service, start)`;
  Disable confirm names `nginx.service` + reboot consequence (cancelled); Stop service
  confirm names `postgresql.service` + stays stopped consequence (cancelled); Status
  viewer asserts running output; Logs viewer asserts log output.
- Listening ports: 13 rows; filter `nginx` narrows to 4; no-match message asserted.
- Initial error state after reload with all queries failing shows `Could not read processes`
  + Try again; clearing failure and clicking Try again recovers to the processes table.

## Screenshots (light + dark, 18 each)

- Wide 1440×900: `docs/screenshots/processes-structured/` (36 files)
- Narrow 960×640: `docs/screenshots/processes-structured-narrow/` (36 files)

Files (each `-light.png` and `-dark.png`): `processes-list`, `processes-filter`,
`processes-no-match`, `processes-kernel`, `processes-details`,
`processes-suspend-confirm`, `processes-suspended`, `processes-stop-confirm`,
`processes-kill-confirm`, `processes-services`, `processes-services-failed`,
`processes-disable-confirm`, `processes-service-stop-confirm`,
`processes-service-status`, `processes-service-logs`, `processes-ports`,
`processes-ports-filter`, `processes-error`.

## Gate results (all green)

- `go test ./...` — PASS.
- `gofmt -l .` / `go vet ./...` — clean.
- `cd frontend && npm run typecheck` — PASS.
- `cd frontend && npm test` — PASS (10 files, 46 tests).
- `cd frontend && npm run build` — PASS.
- `make build` — PASS.
- Processes screenshot harness — PASS light + dark at 1440×900 and 960×640.

## Honest limits

- No live production server signals/services were touched; the walk-through uses the
  injected mock backend (mirrors Go JSON) and existing Go `internal/remote` tests. The
  suspend/resume actions were confirmed only against the mock; stop/kill/service
  stop/disable were cancellation-tested in the UI.
