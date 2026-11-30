export CGO_ENABLED := 0

ifneq ($(shell command -v go),)
GO ?= go
else
GO ?= docker run --rm -u $(shell id -u):$(shell id -g) \
	-e HOME=/tmp -e GOCACHE=/src/.cache/build -e GOMODCACHE=/src/.cache/mod \
	-e GOOS -e GOARCH -e CGO_ENABLED -e GOFLAGS \
	-v $(CURDIR):/src -w /src golang:1.27 go
endif

PKG ?= ./...
ARGS ?=

.PHONY: test test-js vet build agent panel e2e test-install tidy

test:
	$(GO) test $(ARGS) $(PKG)

# Needs Node 22, only for development.
test-js:
	node --test internal/web/jstest/*.test.mjs

vet:
	$(GO) vet ./...

tidy:
	$(GO) mod tidy

agent:
	GOOS=linux GOARCH=amd64 $(GO) build -trimpath -ldflags="-s -w" -o internal/web/dist/ncc-agent-linux-amd64 ./cmd/ncc-agent
	GOOS=linux GOARCH=arm64 $(GO) build -trimpath -ldflags="-s -w" -o internal/web/dist/ncc-agent-linux-arm64 ./cmd/ncc-agent

panel:
	$(GO) build -trimpath -ldflags="-s -w" -o bin/ncc-panel ./cmd/ncc-panel

build: agent panel

e2e: build
	$(GO) test -count=1 -tags e2e -v ./test/e2e/

test-install: build
	./test/systemd/run.sh
