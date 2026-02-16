# ADR-001: WireGuard Implementation Choice

## Status

Accepted

## Context

We need to implement WireGuard VPN functionality. WireGuard can be implemented in several ways:
- `wireguard-go` - Userspace implementation
- `wg-go` - Another userspace implementation
- Kernel WireGuard (linux) - Built into kernel 5.6+
- `golang.org/x/crypto` - For key operations only

## Decision

Use `wireguard-go` (userspace implementation) for maximum compatibility:
- Works on Linux 5.6+ and older kernels
- Works on macOS, Windows, FreeBSD
- No kernel module dependencies
- Easier to debug and log

## Consequences

### Pros
- Cross-platform compatibility
- No kernel module requirements
- Easier to distribute (single binary)
- Better debugging capabilities

### Cons
- Slightly higher CPU overhead than kernel implementation
- Slightly higher latency

## References

- [wireguard-go GitHub](https://github.com/WireGuard/wireguard-go)
- [WireGuard main site](https://www.wireguard.com/)
