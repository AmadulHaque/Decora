WAILS ?= wails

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
