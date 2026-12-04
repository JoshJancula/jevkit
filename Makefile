VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X main.version=$(VERSION)
INSTALL_DIR ?= $(HOME)/.local/bin

.PHONY: build clean test lint install snapshot plugins sync-agent-assets sync-agent-assets-check

build:
	go build -ldflags "$(LDFLAGS)" -o bin/jevkit ./cmd/jevkit

clean:
	rm -f jevkit bin/jevkit

install: build
	mkdir -p "$(INSTALL_DIR)"
	install -m 0755 bin/jevkit "$(INSTALL_DIR)/jevkit"
	@echo "installed $(INSTALL_DIR)/jevkit"

test:
	go test ./...

lint:
	golangci-lint run ./...

snapshot:
	goreleaser release --snapshot --clean

plugins:
	go run ./internal/plugins/cmd/gen

# Canonical agents/skills live under agents/; runtime copies are gitignored.
sync-agent-assets:
	bash scripts/sync-agent-assets.sh

sync-agent-assets-check:
	bash scripts/sync-agent-assets.sh --check
