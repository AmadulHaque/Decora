# Structured pages recheck — 2026-12-18

After the Domains removal + in-server Backups release work, all structured server pages were re-run through their dedicated light/dark harness modes.

Evidence directory: `docs/screenshots/structured-recheck-2026-12-18/` (178 captures)

| Page | Mode | Result | Captures |
| --- | --- | --- | --- |
| Docker | `DOCKER_SHOTS=1` | PASS | 50 (25 light + 25 dark) |
| Runtimes | `RUNTIMES_SHOTS=1` | PASS | 14 (7 light + 7 dark) |
| Cron jobs | `CRON_SHOTS=1` | PASS | 20 (10 light + 10 dark) |
| Processes | `PROCESSES_SHOTS=1` | PASS | 36 (18 light + 18 dark) |
| Users | `USERS_SHOTS=1` | PASS | 32 (16 light + 16 dark) |
| Firewall | `FIREWALL_SHOTS=1` | PASS | 26 (13 light + 13 dark) |

Each mode completed without console errors or horizontal-overflow assertions and exercised its structured list/detail, filters, confirmations, error/states flows. No product code changes were required.

Base: `a775063` / recheck branch started at `bf298d8` (main)
