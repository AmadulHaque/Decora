WAILS ?= $(shell if command -v wails >/dev/null 2>&1; then command -v wails; else printf '%s/bin/wails' "$$(go env GOPATH)"; fi)

.PHONY: dev build test lint fmt release-macos screenshots

dev:
	$(WAILS) dev

build:
	$(WAILS) build

release-macos:
	bash scripts/release-macos.sh

test:
	go test ./...
	cd frontend && npm test

lint:
	gofmt -l .
	go vet ./...
	cd frontend && npm run typecheck

fmt:
	gofmt -w .

screenshots:
	cd frontend && npm run build && npm run screenshots
