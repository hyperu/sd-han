#!/bin/bash
# AI Task Runner - Helper script for AI agents
# Usage: ./scripts/ai-task-runner.sh <task-type>

set -e

TASK_TYPE="${1:-help}"
PROJECT_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$PROJECT_ROOT"

case "$TASK_TYPE" in
    test)
        echo "🧪 Running all tests..."
        go test ./tests/... -v
        ;;
    test-unit)
        echo "🧪 Running unit tests..."
        go test ./tests/unit/...
        ;;
    test-integration)
        echo "🧪 Running integration tests..."
        export COORDINATOR_URL="${COORDINATOR_URL:-http://localhost:51821}"
        go test ./tests/integration/... -v
        ;;
    build)
        echo "🔨 Building project..."
        make build
        ;;
    build-all)
        echo "🔨 Building for all platforms..."
        make build-all
        ;;
    lint)
        echo "🔍 Running linter..."
        if command -v golangci-lint &> /dev/null; then
            golangci-lint run ./...
        else
            echo "Warning: golangci-lint not installed, skipping"
            go vet ./...
        fi
        ;;
    format)
        echo "📝 Formatting code..."
        go fmt ./...
        ;;
    tidy)
        echo "📦 Running go mod tidy..."
        go mod tidy
        ;;
    verify)
        echo "✅ Verifying code..."
        go build ./...
        go vet ./...
        go test -c ./tests/unit
        go test -c ./tests/integration
        rm -f tests.unit.test tests.integration.test
        echo "Verification complete!"
        ;;
    check-mod)
        echo "📦 Checking module status..."
        go mod download
        go mod verify
        ;;
    create-test)
        # Usage: ./scripts/ai-task-runner.sh create-test <module> <test-name>
        # Example: ./scripts/ai-task-runner.sh create-test config TestLoadFromFile
        MODULE="${2:-.}"
        TEST_NAME="${3:-NewTest}"
        FILE=$(find "tests" -name "*_test.go" -path "*$MODULE*" | head -1)
        if [ -z "$FILE" ]; then
            # Create new test file if none exists
            FILE="tests/unit/${MODULE}_test.go"
            mkdir -p "$(dirname "$FILE")"
            cat > "$FILE" <<EOF
package types_test

import (
    "testing"
)

func ${TEST_NAME}(t *testing.T) {
    t.Log("${TEST_NAME} - implementation pending")
}
EOF
            echo "📄 Created new test file: $FILE"
        else
            # Append test to existing file
            cat >> "$FILE" <<EOF

func ${TEST_NAME}(t *testing.T) {
    t.Log("${TEST_NAME} - implementation pending")
}
EOF
            echo "📝 Added test to: $FILE"
        fi
        ;;
    help|*)
        echo "AI Task Runner - SD-HAN"
        echo ""
        echo "Usage: $0 <task> [options]"
        echo ""
        echo "Tasks:"
        echo "  test              Run all tests"
        echo "  test-unit         Run unit tests only"
        echo "  test-integration  Run integration tests"
        echo "  build             Build the project"
        echo "  build-all         Build for all platforms"
        echo "  lint              Run linter"
        echo "  format            Format code"
        echo "  tidy              Run go mod tidy"
        echo "  verify            Verify code compiles"
        echo "  check-mod         Check module status"
        echo "  create-test <mod> <name>  Create a new test"
        echo "  help              Show this message"
        ;;
esac
