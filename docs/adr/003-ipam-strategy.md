# ADR-003: IP Address Management (IPAM)

## Status

Accepted

## Context

Each node needs a unique IP address in the VPN subnet. We need a strategy for IP allocation.

## Decision

**Centralized IPAM via Coordinator**

The coordinator assigns IP addresses from a predefined subnet (default: `10.10.170.0/24`).

### Allocation Rules

1. **Coordinator assigns** - First registration gets first available IP
2. **Persistent assignments** - IPs are stored in SQLite, persist across restarts
3. **Conflict prevention** - Coordinator tracks assigned IPs
4. **Max 253 nodes** - /24 subnet provides 253 usable IPs

### Subnet Design

```
10.10.170.0/24
├── 10.10.170.0     - Network address (reserved)
├── 10.10.170.1     - Coordinator (optional)
├── 10.10.170.2-254 - Node addresses
└── 10.10.170.255   - Broadcast (reserved)
```

## Consequences

### Pros
- No IP conflicts
- Centralized management
- Simple to implement

### Cons
- Single point of failure (coordinator)
- Requires coordinator for initial connection
