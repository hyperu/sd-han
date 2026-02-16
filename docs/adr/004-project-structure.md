# ADR-004: Project Structure and Module Organization

## Status

Accepted

## Context

How should we organize the Go project structure?

## Decision

**Standard Go layout with slight modifications**

```
sd-han/
├── cmd/              # Entry points (daemon, cli)
├── internal/         # Private packages (not exported)
│   ├── config/       # Configuration
│   ├── daemon/       # Daemon logic
│   ├── nat/         # NAT traversal
│   ├── wireguard/   # WireGuard
│   ├── mtu/         # MTU
│   ├── route/       # Routing
│   └── platform/    # OS abstraction
├── pkg/              # Public packages
│   ├── socket/      # IPC
│   ├── utils/       # Utilities
│   └── types/       # Shared types
├── coordinator/      # Python server
├── tests/           # Test files
├── docs/            # Documentation
└── Makefile         # Build targets
```

### Rationale

- **`internal/`** - Enforces encapsulation, can't be imported by external code
- **`pkg/`** - For truly reusable packages
- **`cmd/`** - Clear entry points
- **`coordinator/`** - Separate language (Python), separate directory

## Consequences

### Pros
- Standard Go conventions
- Clear separation of concerns
- Easy to navigate
- `go mod tidy` works well

### Cons
- Coordinator (Python) is separate from Go modules
