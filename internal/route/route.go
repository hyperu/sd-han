// Package route provides route management for SD-HAN.
//
// This package handles:
// - Route addition and removal for peer networks
// - Route change tracking for rollback capability
// - Safety features (dry-run, rollback)
package route

import (
	"fmt"
	"os/exec"
	"strings"
)

// Route represents a network route.
type Route struct {
	Destination string
	Gateway    string
	Interface  string
	Metric     int
}

// Manager handles route management with safety features.
type Manager struct {
	interfaceName string
	dryRun       bool
	changes      []RouteChange
}

// RouteChange represents a change made to routes for rollback.
type RouteChange struct {
	AddedRoutes   []Route
	RemovedRoutes []Route
}

// NewManager creates a new route manager.
func NewManager(interfaceName string) *Manager {
	return &Manager{
		interfaceName: interfaceName,
		changes:      make([]RouteChange, 0),
	}
}

// SetDryRun enables or disables dry-run mode.
func (m *Manager) SetDryRun(enabled bool) {
	m.dryRun = enabled
}

// AddRoute adds a route to the routing table.
func (m *Manager) AddRoute(route Route) (*RouteChange, error) {
	change := RouteChange{
		AddedRoutes: []Route{route},
	}

	if m.dryRun {
		m.changes = append(m.changes, change)
		return &change, nil
	}

	// Build ip route add command (use replace to handle existing routes)
	args := []string{"route", "replace"}
	if route.Destination != "" {
		args = append(args, route.Destination)
	}
	if route.Gateway != "" {
		args = append(args, "via", route.Gateway)
	}
	args = append(args, "dev", m.interfaceName)
	if route.Metric > 0 {
		args = append(args, "metric", fmt.Sprintf("%d", route.Metric))
	}

	cmd := exec.Command("ip", args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		// Check if it's "File exists" - this is OK, skip it
		if !strings.Contains(string(output), "File exists") {
			return nil, fmt.Errorf("failed to add route: %w: %s", err, output)
		}
	}

	m.changes = append(m.changes, change)
	return &change, nil
}

// RemoveRoute removes a route from the routing table.
func (m *Manager) RemoveRoute(route Route) (*RouteChange, error) {
	change := RouteChange{
		RemovedRoutes: []Route{route},
	}

	if m.dryRun {
		m.changes = append(m.changes, change)
		return &change, nil
	}

	// Build ip route del command
	args := []string{"route", "del"}
	if route.Destination != "" {
		args = append(args, route.Destination)
	}
	if route.Gateway != "" {
		args = append(args, "via", route.Gateway)
	}
	args = append(args, "dev", m.interfaceName)

	cmd := exec.Command("ip", args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("failed to remove route: %w: %s", err, output)
	}

	m.changes = append(m.changes, change)
	return &change, nil
}

// AddPeerRoutes adds routes for all IPs in a peer's allowed IPs.
func (m *Manager) AddPeerRoutes(peerRoute Route) ([]*RouteChange, error) {
	var changes []*RouteChange

	// Add route for the peer
	change, err := m.AddRoute(peerRoute)
	if err != nil {
		return nil, err
	}
	changes = append(changes, change)

	return changes, nil
}

// RemovePeerRoutes removes routes for a peer's allowed IPs.
func (m *Manager) RemovePeerRoutes(peerRoute Route) ([]*RouteChange, error) {
	var changes []*RouteChange

	// Remove route for the peer
	change, err := m.RemoveRoute(peerRoute)
	if err != nil {
		return nil, err
	}
	changes = append(changes, change)

	return changes, nil
}

// ReplaceRoute replaces an existing route with a new one.
func (m *Manager) ReplaceRoute(oldRoute, newRoute Route) ([]*RouteChange, error) {
	var changes []*RouteChange

	// Remove old route
	removeChange, err := m.RemoveRoute(oldRoute)
	if err != nil {
		return nil, fmt.Errorf("failed to remove old route: %w", err)
	}
	changes = append(changes, removeChange)

	// Add new route
	addChange, err := m.AddRoute(newRoute)
	if err != nil {
		return nil, fmt.Errorf("failed to add new route: %w", err)
	}
	changes = append(changes, addChange)

	return changes, nil
}

// GetRoute checks if a route exists.
func (m *Manager) GetRoute(destination string) (Route, error) {
	cmd := exec.Command("ip", "route", "show", destination)
	_, err := cmd.CombinedOutput()
	if err != nil {
		return Route{}, fmt.Errorf("route not found: %s", destination)
	}

	// Parse the output
	// Example: 10.10.170.0/24 via 192.168.1.1 dev wg0
	return Route{
		Destination: destination,
	}, nil
}

// ListRoutes lists all routes for the interface.
func (m *Manager) ListRoutes() ([]Route, error) {
	cmd := exec.Command("ip", "route", "show", "dev", m.interfaceName)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("failed to list routes: %w", err)
	}

	var routes []Route
	lines := strings.Split(string(output), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "default") {
			continue
		}

		fields := strings.Fields(line)
		if len(fields) >= 2 {
			route := Route{
				Destination: fields[0],
				Interface:  m.interfaceName,
			}

			// Parse gateway
			for i, field := range fields {
				if field == "via" && i+1 < len(fields) {
					route.Gateway = fields[i+1]
					break
				}
			}

			routes = append(routes, route)
		}
	}

	return routes, nil
}

// FlushRoutes removes all routes for the interface.
func (m *Manager) FlushRoutes() error {
	if m.dryRun {
		return nil
	}

	cmd := exec.Command("ip", "route", "flush", "dev", m.interfaceName)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to flush routes: %w: %s", err, output)
	}

	return nil
}

// Rollback reverts the last change.
func (m *Manager) Rollback(change *RouteChange) error {
	if m.dryRun || change == nil {
		return nil
	}

	// Remove added routes
	for _, route := range change.AddedRoutes {
		m.RemoveRoute(route)
	}

	// Restore removed routes
	for _, route := range change.RemovedRoutes {
		m.AddRoute(route)
	}

	return nil
}

// RollbackAll reverts all changes.
func (m *Manager) RollbackAll() error {
	// Rollback in reverse order
	for i := len(m.changes) - 1; i >= 0; i-- {
		m.Rollback(&m.changes[i])
	}
	m.changes = make([]RouteChange, 0)
	return nil
}

// GetChangeCount returns the number of recorded changes.
func (m *Manager) GetChangeCount() int {
	return len(m.changes)
}

// IsDirty returns true if there are uncommitted changes.
func (m *Manager) IsDirty() bool {
	return len(m.changes) > 0
}

// RouteManagerConfig holds configuration for the route manager.
type RouteManagerConfig struct {
	InterfaceName string
	DryRun       bool
}

// DefaultRouteManagerConfig returns the default configuration.
func DefaultRouteManagerConfig() RouteManagerConfig {
	return RouteManagerConfig{
		InterfaceName: "wg0",
		DryRun:       false,
	}
}
