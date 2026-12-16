WAILS ?= $(shell if command -v wails >/dev/null 2>&1; then command -v wails; else printf '%s/bin/wails' "$$(go env GOPATH)"; fi)
EDITION ?= personal
RELEASE_EDITION ?= all
VERSION ?=

.PHONY: dev build build-personal build-public test lint fmt release-macos screenshots

dev:
	VITE_EDITION=$(EDITION) $(WAILS) dev

build:
	VITE_EDITION=$(EDITION) $(WAILS) build -ldflags "-X main.edition=$(EDITION)"

build-personal:
	$(MAKE) build EDITION=personal

build-public:
	$(MAKE) build EDITION=public

release-macos:
	bash scripts/release-macos.sh "$(VERSION)" "$(RELEASE_EDITION)"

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
