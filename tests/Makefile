# =============================================
# SD-LAN Test Environment Makefile
# =============================================

# Directory for tests
TEST_DIR := $(dir $(lastword $(MAKEFILE_LIST)))
ROOT_DIR := $(TEST_DIR)..
COMPOSE_FILE := $(TEST_DIR)docker-compose.yml

# Docker Compose command
DOCKER_COMPOSE := docker-compose -f $(COMPOSE_FILE)

# Colors for output
GREEN := \033[0;32m
YELLOW := \033[0;33m
RED := \033[0;31m
NC := \033[0m # No Color

# Target OS/Arch for builds
GOOS ?= linux
GOARCH ?= amd64

.PHONY: help up down build clean logs test test-connectivity test-nat

# =============================================
# Help
# =============================================

help:
	@echo ""
	@echo "SD-LAN Test Environment"
	@echo "========================"
	@echo ""
	@echo "Targets:"
	@echo "  up              - Start all test services"
	@echo "  down            - Stop and remove all test services"
	@echo "  build           - Build all Docker images"
	@echo "  build-cli       - Build CLI binary"
	@echo "  build-daemon    - Build daemon binary"
	@echo "  clean           - Clean up Docker containers and volumes"
	@echo "  logs [service]  - Show logs (all or specific service)"
	@echo ""
	@echo "NAT Scenario Tests:"
	@echo "  test-fullcone   - Test P2P between clients behind Full Cone NAT"
	@echo "  test-port-restricted - Test NAT traversal with port restricted"
	@echo "  test-symmetric  - Test fallback to relay with symmetric NAT"
	@echo ""
	@echo "Connectivity Tests:"
	@echo "  test-connectivity - Basic connectivity test"
	@echo "  test-coordinator  - Test coordinator API"
	@echo ""
	@echo "Examples:"
	@echo "  make up                    # Start all services"
	@echo "  make logs client-a         # View client-a logs"
	@echo "  make test-connectivity     # Run connectivity tests"
	@echo ""

# =============================================
# Docker Operations
# =============================================

up: build
	@echo "$(GREEN)Starting SD-LAN test environment...$(NC)"
	$(DOCKER_COMPOSE) up -d

down:
	@echo "$(GREEN)Stopping test environment...$(NC)"
	$(DOCKER_COMPOSE) down --remove-orphans

build:
	@echo "$(GREEN)Building Docker images...$(NC)"
	$(DOCKER_COMPOSE) build

build-cli:
	@echo "$(GREEN)Building CLI binary for $(GOOS)/$(GOARCH)...$(NC)"
	cd $(ROOT_DIR) && CGO_ENABLED=0 GOOS=$(GOOS) GOARCH=$(GOARCH) go build -o bin/sd-lan-cli-$(GOOS)-$(GOARCH) ./cmd/cli

build-daemon:
	@echo "$(GREEN)Building daemon binary for $(GOOS)/$(GOARCH)...$(NC)"
	cd $(ROOT_DIR) && CGO_ENABLED=0 GOOS=$(GOOS) GOARCH=$(GOARCH) go build -o bin/sd-lan-daemon-$(GOOS)-$(GOARCH) ./cmd/daemon

build-all: build-cli build-daemon
	@echo "$(GREEN)All binaries built in bin/ directory$(NC)"

clean:
	@echo "$(GREEN)Cleaning up test environment...$(NC)"
	$(DOCKER_COMPOSE) down -v --remove-orphans
	rm -rf $(TEST_DIR)logs/*

logs:
	@echo "$(GREEN)Showing logs... (Ctrl+C to exit)$(NC)"
	$(DOCKER_COMPOSE) logs -f $(filter-out $@,$(MAKECMDGOALS))

# =============================================
# NAT Scenario Tests
# =============================================

test-fullcone:
	@echo "$(GREEN)Testing Full Cone NAT scenario...$(NC)"
	$(DOCKER_COMPOSE) up -d nat-fullcone client-a client-b coordinator
	@sleep 5
	@echo "$(YELLOW)Waiting for services to be ready...$(NC)"
	$(DOCKER_COMPOSE) exec -T client-a sh -c "until curl -sf http://coordinator:51821/health; do sleep 1; done"
	$(DOCKER_COMPOSE) exec -T client-b sh -c "until curl -sf http://coordinator:51821/health; do sleep 1; done"
	@echo "$(GREEN)Full Cone NAT test environment ready$(NC)"
	@echo "$(YELLOW)Run 'make logs' to monitor$(NC)"

test-port-restricted:
	@echo "$(GREEN)Testing Port Restricted NAT scenario...$(NC)"
	$(DOCKER_COMPOSE) up -d nat-port-restricted client-a client-b coordinator
	@sleep 5
	$(DOCKER_COMPOSE) exec -T client-a sh -c "until curl -sf http://coordinator:51821/health; do sleep 1; done"
	$(DOCKER_COMPOSE) exec -T client-b sh -c "until curl -sf http://coordinator:51821/health; do sleep 1; done"
	@echo "$(GREEN)Port Restricted NAT test environment ready$(NC)"

test-symmetric:
	@echo "$(GREEN)Testing Symmetric NAT scenario...$(NC)"
	$(DOCKER_COMPOSE) up -d nat-symmetric client-a client-b coordinator
	@sleep 5
	$(DOCKER_COMPOSE) exec -T client-a sh -c "until curl -sf http://coordinator:51821/health; do sleep 1; done"
	$(DOCKER_COMPOSE) exec -T client-b sh -c "until curl -sf http://coordinator:51821/health; do sleep 1; done"
	@echo "$(GREEN)Symmetric NAT test environment ready$(NC)"

# =============================================
# Connectivity Tests
# =============================================

test-connectivity:
	@echo "$(GREEN)Running connectivity tests...$(NC)"
	@echo "$(YELLOW)Test 1: Coordinator health check...$(NC)"
	curl -sf http://localhost:51821/health && echo " - OK" || echo " - FAILED"
	@echo "$(YELLOW)Test 2: List registered nodes...$(NC)"
	curl -sf http://localhost:51821/api/v1/nodes | head -c 200 && echo "..."
	@echo ""
	@echo "$(GREEN)Connectivity tests complete$(NC)"

test-coordinator:
	@echo "$(GREEN)Testing coordinator API...$(NC)"
	@echo "$(YELLOW)1. Register test node...$(NC)"
	curl -sf -X POST http://localhost:51821/api/v1/nodes/register \
		-H "Content-Type: application/json" \
		-d '{"node_id": "test-node", "public_key": "test", "alias_ip": "10.10.170.100"}' && echo " - OK"
	@echo "$(YELLOW)2. List nodes...$(NC)"
	curl -sf http://localhost:51821/api/v1/nodes && echo ""
	@echo "$(YELLOW)3. Get subnet info...$(NC)"
	curl -sf http://localhost:51821/api/v1/ipam/subnet && echo ""
	@echo "$(GREEN)Coordinator API tests complete$(NC)"

# =============================================
# Performance Tests
# =============================================

test-latency:
	@echo "$(GREEN)Measuring latency between test clients...$(NC)"
	$(DOCKER_COMPOSE) exec client-a sh -c "ping -c 5 client-b" 2>/dev/null || echo "Clients not running. Run 'make up' first."

# =============================================
# Debug
# =============================================

debug-nat:
	@echo "$(GREEN)Checking NAT configuration...$(NC)"
	$(DOCKER_COMPOSE) exec nat-fullcone sh -c "iptables -t nat -L -n"

debug-routes:
	@echo "$(GREEN)Checking routing tables...$(NC)"
	$(DOCKER_COMPOSE) exec client-a sh -c "ip route"

exec-a:
	$(DOCKER_COMPOSE) exec client-a /bin/sh

exec-b:
	$(DOCKER_COMPOSE) exec client-b /bin/sh

exec-coord:
	$(DOCKER_COMPOSE) exec coordinator /bin/sh

# =============================================
# Default
# =============================================

all: up test-connectivity

# Help text when no target given
default: help
