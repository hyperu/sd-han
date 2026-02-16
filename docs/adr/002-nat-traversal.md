# ADR-002: NAT Traversal Strategy

## Status

Accepted

## Context

Peers behind NAT cannot accept incoming connections directly. We need a strategy for establishing P2P connections.

## Decision

Use a layered approach:

1. **UDP Hole Punching** - First attempt for P2P
2. **STUN for NAT Detection** - Determine NAT type
3. **Relay Fallback** - TURN-based relay when P2P fails

### NAT Type Detection

STUN binding requests determine:
- **Full Cone**: Same external IP:port for all destinations
- **Port Restricted Cone**: Same IP, different ports allowed
- **Symmetric**: Different external ports per destination

### Hole Punching Process

```
1. Both peers register with coordinator
2. Coordinator shares peer info (NAT type, IP, port)
3. Both peers send UDP packets to each other
4. NAT mappings created ("holes punched")
5. WireGuard tunnel established over UDP
```

### Fallback Strategy

| Local NAT | Peer NAT | Strategy |
|-----------|----------|----------|
| Full Cone | Any | Direct P2P |
| Port Restricted | Full Cone/Port Restricted | Direct P2P |
| Port Restricted | Symmetric | Relay |
| Symmetric | Symmetric | Relay |
| Symmetric | Port Restricted | Relay |

## Consequences

### Pros
- Most connections are P2P (low latency)
- Coordinator handles discovery
- Graceful fallback to relay

### Cons
- Symmetric NAT pairs cannot P2P
- Requires NAT type detection accuracy
