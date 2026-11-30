DEV_IMG := porthole-dev
T ?= ./...

.PHONY: dev-image test web image ext-test cli

dev-image:
	docker build --target dev -t $(DEV_IMG) .

test: dev-image
	docker run --rm -v $(CURDIR):/src -w /src -v porthole-gomod:/go/pkg/mod -v porthole-gocache:/root/.cache/go-build \
	  $(DEV_IMG) go test $(T) $(if $(R),-run '$(R)') -count=1

# UI tests + build into web/dist (embedded by the Go binary). vite empties dist, so .gitkeep is restored.
web:
	docker run --rm -v $(CURDIR)/web:/web -w /web node:22.12-alpine3.19 sh -c "npm ci || npm i; npm test && npm run build && touch dist/.gitkeep"

# Chrome extension unit tests (lib.mjs)
ext-test:
	docker run --rm -v $(CURDIR)/extension:/e -w /e node:22.12-alpine3.19 node --test

# Production image via compose
image:
	docker compose build

# Host CLI for macOS -> bin/porthole (arch from uname -m: arm64 -> arm64, x86_64 -> amd64)
cli:
	mkdir -p bin
	docker run --rm -v $(CURDIR):/src -w /src -v porthole-gomod:/go/pkg/mod -v porthole-gocache:/root/.cache/go-build \
	  -e CGO_ENABLED=0 -e GOOS=darwin -e GOARCH=$(if $(filter x86_64,$(shell uname -m)),amd64,arm64) \
	  golang:1.27.4-alpine go build -o bin/porthole ./cmd/porthole
