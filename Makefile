DEV_IMG := porthole-dev
T ?= ./...
# Release version: the v* tag on HEAD (e.g. v0.1.0), else "dev". VER drops the "v".
VERSION ?= $(shell git describe --tags --match 'v*' --dirty 2>/dev/null || echo dev)
VER := $(patsubst v%,%,$(VERSION))
LDFLAGS := -s -w -X github.com/codecube01/porthole/internal/version.Version=$(VERSION)
GO_RUN := docker run --rm -v $(CURDIR):/src -w /src -v porthole-gomod:/go/pkg/mod -v porthole-gocache:/root/.cache/go-build
COMPOSE_SRC := docker compose -f docker-compose.yml -f docker-compose.build.yml
DIST_PLATFORMS := darwin/arm64 darwin/amd64 linux/amd64 linux/arm64

.PHONY: dev-image test lint web vitest pac-test demo image up ext-test cli dist check-version

dev-image:
	docker build --target dev -t $(DEV_IMG) .

test: dev-image
	$(GO_RUN) $(DEV_IMG) go test $(T) $(if $(R),-run '$(R)') -count=1

# gofmt + go vet
lint: dev-image
	$(GO_RUN) $(DEV_IMG) sh -c 'test -z "$$(gofmt -l .)" || { gofmt -l .; echo "run gofmt -w"; exit 1; }; go vet ./...'

# UI tests + build into web/dist (embedded by the Go binary). vite empties dist, so .gitkeep is restored.
web:
	docker run --rm -v $(CURDIR)/web:/web -w /web node:22.12-alpine3.19 sh -c "npm ci || npm i; npm test && npm run build && touch dist/.gitkeep"

# UI tests only, optionally one file: make vitest F=src/App.test.tsx
vitest:
	docker run --rm -v $(CURDIR)/web:/web -w /web node:22.12-alpine3.19 npx vitest run $(F)

# The UI with made-up tunnels (fake API, no proxy behind it) for screenshots: http://127.0.0.1:5173/demo.html
demo:
	docker run --rm -it -p 127.0.0.1:5173:5173 -v $(CURDIR)/web:/web -w /web node:22.12-alpine3.19 npx vite --host 0.0.0.0 --port 5173

# Runs the golden PAC files as JavaScript and checks where hosts go
pac-test:
	docker run --rm -v $(CURDIR)/internal/pac:/p -w /p node:22.12-alpine3.19 node --test

# Chrome extension unit tests (lib.mjs)
ext-test:
	docker run --rm -v $(CURDIR)/extension:/e -w /e node:22.12-alpine3.19 node --test

# Production image from this checkout (tagged porthole:local)
image:
	VERSION=$(VERSION) $(COMPOSE_SRC) build

# Build from this checkout and (re)start the container
up:
	VERSION=$(VERSION) $(COMPOSE_SRC) up -d --build

# Host CLI for this machine (macOS or Linux) -> bin/porthole (arch from uname -m: x86_64 -> amd64, else arm64)
cli:
	mkdir -p bin
	$(GO_RUN) -e CGO_ENABLED=0 -e GOOS=$(shell uname -s | tr A-Z a-z) -e GOARCH=$(if $(filter x86_64,$(shell uname -m)),amd64,arm64) \
	  golang:1.27.4-alpine go build -trimpath -ldflags "$(LDFLAGS)" -o bin/porthole ./cmd/porthole

# Release assets -> dist/: CLI binaries, extension zip, compose file pinned to this version, checksums
dist:
	rm -rf dist && mkdir -p dist
	$(GO_RUN) -e CGO_ENABLED=0 golang:1.27.4-alpine sh -c 'for p in $(DIST_PLATFORMS); do \
	  GOOS=$${p%/*} GOARCH=$${p#*/} go build -trimpath -ldflags "$(LDFLAGS)" -o dist/porthole-$${p%/*}-$${p#*/} ./cmd/porthole || exit 1; done'
	cd extension && zip -q -r ../dist/porthole-extension.zip . -x '*.test.mjs' '.*'
	sed 's/:-latest}/:-$(VER)}/' docker-compose.yml > dist/docker-compose.yml
	cd dist && shasum -a 256 * > SHA256SUMS

# The tag must match the versions in the extension and UI manifests
check-version:
	@for f in extension/manifest.json web/package.json; do \
	  v=$$(grep -o '"version": "[^"]*"' $$f | head -1 | cut -d'"' -f4); \
	  [ "$$v" = "$(VER)" ] || { echo "$$f has version $$v, tag says $(VER)"; exit 1; }; done
