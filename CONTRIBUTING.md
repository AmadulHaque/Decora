# Contributing to Decora

Thanks for helping improve Decora. Bug reports, fixes, docs and small quality-of-life
changes are all welcome.

## Getting started

1. **Fork** the repository on GitHub, then clone your fork:
   ```bash
   git clone https://github.com/<your-username>/Decora.git
   cd Decora
   ```
2. Add the upstream remote so you can rebase later:
   ```bash
   git remote add upstream https://github.com/AmadulHaque/Decora.git
   ```
3. **Create a branch** from `main`:
   ```bash
   git switch -c feature/short-description
   ```
   Use a short descriptive name such as `feature/deploy-health-check` or
   `fix/terminal-paste`.

## Prerequisites

- Go 1.27.4+ (see `go.mod`)
- Node 20+
- Wails CLI:
  ```bash
  go install github.com/wailsapp/wails/v2/cmd/wails@latest
  export PATH="$PATH:$(go env GOPATH)/bin"
  ```

Install frontend dependencies once:

```bash
cd frontend && npm install --include=dev && cd ..
```

## Run and test

From the repository root:

```bash
make dev        # Wails dev with hot reload
make test       # Go tests + Vitest
make lint       # gofmt check, go vet, frontend typecheck
make build-public
```

Frontend-only checks:

```bash
cd frontend
npm test
npm run typecheck
npm run build
```

## Pull requests

Keep PRs small and focused. A PR that fixes one bug or adds one clearly-scoped feature is
much easier to review and merge than a large mixed change.

Before opening a PR:

- Rebase on `main` and make sure the branch builds cleanly.
- Run `make test` and `make lint`; both must pass.
- Add or update tests for behavior changes.
- For UI changes, verify both **light and dark** themes and include screenshots (before/after
  or the new state) in the PR description.
- **Never put real credentials, tokens, keys, server IPs/hostnames, private notes or
  database contents in screenshots, fixtures or test data.** Use dummy values such as
  `demo-server`, `203.0.113.x` and `example.com`.
- Update docs (including the README when user-facing behavior changes).
- Keep unrelated refactors out of the PR.

### Screenshot harness

The visual harness serves the built frontend with an injected in-memory backend and demo
fixtures:

```bash
cd frontend
VITE_EDITION=public npm run build
EDITION=public DOCS_SHOTS=1 node scripts/screenshots.mjs docs   # curated set -> docs/assets/screenshots
```

For ad-hoc verification runs, use any phase name:

```bash
node scripts/screenshots.mjs local-check
```

Those captures go to the git-ignored `docs/screenshots/` folder. Only add curated PNGs under
`docs/assets/screenshots/` when they are part of a documented change. The harness captures
every screen in both light and dark themes, so check both before opening a UI PR.

All demo data in `frontend/scripts/screenshots.mjs` must stay obviously fake. Do not add
real hostnames, IPs, usernames, repository names, paths, emails, credentials or private
content.

## Good first issues

Start with issues labeled **good first issue** — they are scoped to be approachable without
deep knowledge of the whole app. A good path is:

- Comment on the issue to say you are picking it up and ask any clarifying questions.
- Read the relevant files and confirm your plan in the issue before a large change.
- Fix, test, and open a small PR that references the issue (`Fixes #123`).

If you are unsure where to begin, documentation fixes, small UI polish, test coverage and
reproducing reported bugs are useful contributions too. If an issue lacks enough detail,
ask for the missing steps rather than guessing.

## License

By contributing, you agree that your contributions are licensed under the MIT License
(see `LICENSE`).
