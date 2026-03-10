# =============================================
# SDHAN Makefile
# =============================================

# Directory
ROOT_DIR := $(dir $(lastword $(MAKEFILE_LIST)))

# Go
GO := go
GOFMT := gofmt
LINTER := golangci-lint
TEST_COVER := go test -cover

# Build flags
CGO_ENABLED := 0
LDFLAGS := -s -w

# Target OS/Arch
GOOS ?= linux
GOARCH ?= amd64

# Build output directory
BIN_DIR := $(ROOT_DIR)bin

# Colors
GREEN := \033[0;32m
YELLOW := \033[0;33m
RED := \033[0;31m
NC := \033[0m

.PHONY: help all build clean test lint format vet cover run-daemon run-coordinator

# =============================================
# Help
# =============================================

help:
	@echo ""
	@echo "$(GREEN)SDHAN Build System$(NC)"
	@echo "========================"
	@echo ""
	@echo "Build Targets:"
	@echo "  build              - Build all binaries"
	@echo "  build-daemon       - Build daemon binary"
	@echo "  build-cli          - Build CLI binary"
	@echo "  build-p2p          - Build P2P tool binary"
	@echo "  build-all          - Build all platform binaries"
	@echo "  build-linux        - Build for Linux"
	@echo "  build-darwin       - Build for macOS"
	@echo "  build-windows      - Build for Windows"
	@echo "  build-freebsd      - Build for FreeBSD"
	@echo ""
	@echo "Test Targets:"
	@echo "  test               - Run unit tests"
	@echo "  test-cover         - Run tests with coverage"
	@echo "  test-all           - Run all tests"
	@echo ""
	@echo "Code Quality:"
	@echo "  lint               - Run linter"
	@echo "  format             - Format Go code"
	@echo "  vet                - Run vet"
	@echo ""
	@echo "Development:"
	@echo "  run-coordinator    - Run coordinator (dev mode)"
	@echo "  run-daemon        - Run daemon (dev mode)"
	@echo "  tidy              - Tidy go.mod"
	@echo ""
	@echo "Docker:"
	@echo "  docker-build      - Build Docker images"
	@echo "  docker-run        - Run with Docker Compose"
	@echo ""
	@echo "Installation:"
	@echo "  install           - Install binaries and systemd services"
	@echo "  install-binaries  - Install binaries only"
	@echo "  install-systemd   - Install systemd services only"
	@echo "  install-coordinator - Install coordinator service"
	@echo "  enable-services   - Enable services at boot"
	@echo "  start-services    - Start all services"
	@echo "  stop-services    - Stop all services"
	@echo ""
	@echo "Examples:"
	@echo "  make build              # Build daemon + CLI + P2P for Linux"
	@echo "  make build-all          # Build for all platforms"
	@echo "  make test-cover        # Run tests with coverage"
	@echo "  make docker-run         # Start test environment"
	@echo "  sudo make install       # Install binaries + systemd"
	@echo ""

# =============================================
# Build Targets
# =============================================

build: build-daemon build-cli build-p2p build-coordinator
	@echo "$(GREEN)Build complete!$(NC)"

build-p2p:
	@echo "$(GREEN)Building P2P tool for $(GOOS)/$(GOARCH)...$(NC)"
	$(GO) build $(GOFLAGS) -o $(BIN_DIR)/sdhan-p2p-$(GOOS)-$(GOARCH) \
		-ldflags "$(LDFLAGS)" \
		$(ROOT_DIR)cmd/p2p

build-coordinator:
	@echo "$(GREEN)Building coordinator for $(GOOS)/$(GOARCH)...$(NC)"
	$(GO) build $(GOFLAGS) -o $(BIN_DIR)/sdhan-coordinator-$(GOOS)-$(GOARCH) \
		-ldflags "$(LDFLAGS)" \
		$(ROOT_DIR)cmd/sdhand

build-daemon:
	@echo "$(GREEN)Building daemon for $(GOOS)/$(GOARCH)...$(NC)"
	$(GO) build $(GOFLAGS) -o $(BIN_DIR)/sdhan-daemon-$(GOOS)-$(GOARCH) \
		-ldflags "$(LDFLAGS)" \
		$(ROOT_DIR)cmd/daemon

build-cli:
	@echo "$(GREEN)Building CLI for $(GOOS)/$(GOARCH)...$(NC)"
	$(GO) build $(GOFLAGS) -o $(BIN_DIR)/sdhan-cli-$(GOOS)-$(GOARCH) \
		-ldflags "$(LDFLAGS)" \
		$(ROOT_DIR)cmd/cli

build-all: build-linux build-darwin build-windows build-freebsd

build-linux:
	@echo "$(GREEN)Building for Linux...$(NC)"
	$(MAKE) build-daemon GOOS=linux GOARCH=amd64
	$(MAKE) build-cli GOOS=linux GOARCH=amd64
	$(MAKE) build-p2p GOOS=linux GOARCH=amd64
	$(MAKE) build-coordinator GOOS=linux GOARCH=amd64

build-darwin:
	@echo "$(GREEN)Building for macOS...$(NC)"
	$(MAKE) build-daemon GOOS=darwin GOARCH=amd64
	$(MAKE) build-cli GOOS=darwin GOARCH=amd64
	$(MAKE) build-p2p GOOS=darwin GOARCH=amd64
	$(MAKE) build-daemon GOOS=darwin GOARCH=arm64
	$(MAKE) build-cli GOOS=darwin GOARCH=arm64
	$(MAKE) build-p2p GOOS=darwin GOARCH=arm64

build-windows:
	@echo "$(GREEN)Building for Windows...$(NC)"
	$(MAKE) build-daemon GOOS=windows GOARCH=amd64
	$(MAKE) build-cli GOOS=windows GOARCH=amd64
	$(MAKE) build-p2p GOOS=windows GOARCH=amd64

build-freebsd:
	@echo "$(GREEN)Building for FreeBSD...$(NC)"
	$(MAKE) build-daemon GOOS=freebsd GOARCH=amd64
	$(MAKE) build-cli GOOS=freebsd GOARCH=amd64

# =============================================
# Test Targets
# =============================================

test:
	@echo "$(GREEN)Running unit tests...$(NC)"
	$(GO) test -v ./...

test-cover:
	@echo "$(GREEN)Running tests with coverage...$(NC)"
	$(TEST_COVER) -coverprofile=coverage.out ./...
	@echo "$(GREEN)Coverage report generated: coverage.out$(NC)"

test-all: test lint vet
	@echo "$(GREEN)All checks passed!$(NC)"

# =============================================
# Code Quality
# =============================================

format:
	@echo "$(GREEN)Formatting Go code...$(NC)"
	$(GOFMT) -w $(ROOT_DIR)cmd $(ROOT_DIR)internal $(ROOT_DIR)pkg

lint:
	@echo "$(GREEN)Running linter...$(NC)"
	@if command -v $(LINTER) >/dev/null 2>&1; then \
		$(LINTER) run ./...; \
	else \
		echo "$(YELLOW)Linter not installed. Skipping...$(NC)"; \
	fi

vet:
	@echo "$(GREEN)Running vet...$(NC)"
	$(GO) vet ./...

# =============================================
# Dependencies
# =============================================

tidy:
	@echo "$(GREEN)Tidying go.mod...$(NC)"
	$(GO) mod tidy
	@echo "$(GREEN)Dependencies updated!$(NC)"

deps:
	@echo "$(GREEN)Downloading dependencies...$(NC)"
	$(GO) mod download
	@echo "$(GREEN)Dependencies downloaded!$(NC)"

# =============================================
# Development
# =============================================

run-coordinator:
	@echo "$(GREEN)Running coordinator server...$(NC)"
	cd $(ROOT_DIR) && $(GO) run ./cmd/sdhand

run-daemon:
	@echo "$(GREEN)Running daemon...$(NC)"
	$(GO) run $(ROOT_DIR)cmd/daemon

# =============================================
# Docker
# =============================================

docker-build:
	@echo "$(GREEN)Building Docker images...$(NC)"
	cd $(ROOT_DIR)coordinator && docker build -t sdhan-coordinator .
	cd $(ROOT_DIR) && docker build -t sdhan-client -f tests/Dockerfile.client .

docker-run:
	@echo "$(GREEN)Starting test environment...$(NC)"
	cd $(ROOT_DIR)tests && docker-compose up -d

docker-stop:
	@echo "$(GREEN)Stopping test environment...$(NC)"
	cd $(ROOT_DIR)tests && docker-compose down

# =============================================
# Clean
# =============================================

clean:
	@echo "$(GREEN)Cleaning build artifacts...$(NC)"
	rm -rf $(BIN_DIR)/*
	rm -f coverage.out
	cd $(ROOT_DIR)tests && docker-compose down -v --remove-orphans

# =============================================
# Install (for local development)
# =============================================

install: install-binaries install-systemd
	@echo "$(GREEN)Installation complete!$(NC)"

install-binaries:
	@echo "$(GREEN)Installing binaries to /usr/local/bin...$(NC)"
	install -Dm755 $(BIN_DIR)/sdhan-daemon-$(GOOS)-$(GOARCH) /usr/local/bin/sdhan-daemon
	install -Dm755 $(BIN_DIR)/sdhan-cli-$(GOOS)-$(GOARCH) /usr/local/bin/sdhan-cli
	install -Dm755 $(BIN_DIR)/sdhan-p2p-$(GOOS)-$(GOARCH) /usr/local/bin/sdhan-p2p
	install -Dm755 $(BIN_DIR)/sdhan-coordinator-$(GOOS)-$(GOARCH) /usr/local/bin/sdhan-coordinator

install-systemd:
	@echo "$(GREEN)Installing systemd services...$(NC)"
	@if [ -d $(ROOT_DIR)deploy/systemd ]; then \
		mkdir -p /etc/systemd/system; \
		install -Dm644 $(ROOT_DIR)deploy/systemd/sdhan-daemon.service /etc/systemd/system/sdhan-daemon.service; \
		echo "$(GREEN)Installed sdhan-daemon.service$(NC)"; \
	else \
		echo "$(YELLOW)Systemd files not found, skipping...$(NC)"; \
	fi

install-coordinator:
	@echo "$(GREEN)Installing coordinator systemd service...$(NC)"
	@if [ -f $(ROOT_DIR)deploy/systemd/sdhan-coordinator.service ]; then \
		mkdir -p /etc/systemd/system; \
		install -Dm644 $(ROOT_DIR)deploy/systemd/sdhan-coordinator.service /etc/systemd/system/sdhan-coordinator.service; \
		mkdir -p /opt/sdhan; \
		mkdir -p /var/lib/sdhan; \
		mkdir -p /var/log/sdhan; \
		echo "$(GREEN)Installed sdhan-coordinator.service$(NC)"; \
	else \
		echo "$(YELLOW)Coordinator systemd file not found, skipping...$(NC)"; \
	fi

enable-services:
	@echo "$(GREEN)Enabling systemd services...$(NC)"
	systemctl daemon-reload
	systemctl enable sdhan-daemon
	@if [ -f /etc/systemd/system/sdhan-coordinator.service ]; then \
		systemctl enable sdhan-coordinator; \
	fi

start-services:
	@echo "$(GREEN)Starting systemd services...$(NC)"
	systemctl start sdhan-daemon
	@if [ -f /etc/systemd/system/sdhan-coordinator.service ]; then \
		systemctl start sdhan-coordinator; \
	fi

stop-services:
	@echo "$(GREEN)Stopping systemd services...$(NC)"
	systemctl stop sdhan-daemon
	@if [ -f /etc/systemd/system/sdhan-coordinator.service ]; then \
		systemctl stop sdhan-coordinator; \
	fi

# =============================================
# Release
# =============================================

release: clean build-all
	@echo "$(GREEN)Release artifacts created in bin/$(NC)"
	@ls -la $(BIN_DIR)/

# =============================================
# AI Helper Targets
# =============================================

verify-all: deps tidy build test lint vet
	@echo "$(GREEN)All verifications passed!$(NC)"

ai-status:
	@echo "AI Agent Status Check"
	@echo "===================="
	@echo ""
	@echo "Go version: $$(go version)"
	@echo "Modules: $$(go list -m all | wc -l) dependencies"
	@echo "Test files: $$(find . -name '*_test.go' | wc -l)"
	@echo "Source files: $$(find . -name '*.go' ! -path './vendor/*' ! -name '*_test.go' | wc -l)"
	@echo ""
	@echo "Quick checks:"
	@go build ./... && echo "  [✓] Code compiles" || echo "  [✗] Build failed"
	@go vet ./... 2>/dev/null && echo "  [✓] Vet passed" || echo "  [✗] Vet issues"
	@go mod download && echo "  [✓] Dependencies OK" || echo "  [✗] Dependency issues"
