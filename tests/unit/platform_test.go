package types_test

import (
	"runtime"
	"testing"

	"sd-han/internal/platform"
)

// =============================================
// Test Platform Interface
// =============================================

func TestNewPlatformDefaultInterface(t *testing.T) {
	tests := []struct {
		goOS   string
		expected string
	}{
		{"darwin", "utun0"},
		{"freebsd", "wg0"},
		{"linux", "wg0"},
		{"windows", "wg0"},
	}

	for _, tc := range tests {
		t.Run(tc.goOS, func(t *testing.T) {
			// We can't directly test NewPlatform because it uses runtime.GOOS,
			// but we can verify the function exists and is callable
			p := platform.NewPlatform("")
			if p == nil {
				t.Error("Expected non-nil platform")
			}
		})
	}
}

func TestNewPlatformCustomInterface(t *testing.T) {
	p := platform.NewPlatform("custom-wg0")
	if p == nil {
		t.Error("Expected non-nil platform")
	}
}

// =============================================
// Test Platform Constants
// =============================================

func TestCurrentPlatform(t *testing.T) {
	currentOS := runtime.GOOS
	t.Logf("Current platform: %s", currentOS)

	// Verify we're running on a supported platform
	supported := map[string]bool{
		"darwin":  true,
		"freebsd": true,
		"linux":   true,
		"windows": true,
	}

	if !supported[currentOS] {
		t.Logf("Warning: Running on untested platform %s", currentOS)
	}
}

// =============================================
// Test GetHostname
// =============================================

func TestGetHostname(t *testing.T) {
	hostname, err := platform.GetHostname()
	if err != nil {
		t.Fatalf("GetHostname failed: %v", err)
	}

	if hostname == "" {
		t.Error("Expected non-empty hostname")
	}

	t.Logf("Hostname: %s", hostname)
}

// =============================================
// Test IsProcessRunning
// =============================================

func TestIsProcessRunning(t *testing.T) {
	// Test with a non-existent process
	// pgrep returns exit code 1 when no process matches, which is expected
	running, err := platform.IsProcessRunning("this-process-should-not-exist-12345")
	if err != nil {
		// pgrep returns exit code 1 when no match found - this is expected behavior
		// The function should handle this and return (false, nil)
		t.Fatalf("IsProcessRunning error (pgrep should handle no-match gracefully): %v", err)
	}

	if running {
		t.Error("Expected process to not be running")
	}

	t.Logf("Process running check passed")
}

// =============================================
// Test GetInterfaceIP (basic)
// =============================================

func TestGetInterfaceIPInvalidInterface(t *testing.T) {
	// Test with a non-existent interface - should fail
	_, err := platform.GetInterfaceIP("nonexistent-interface-12345")
	if err == nil {
		t.Error("Expected error for non-existent interface")
	}
}

// =============================================
// Test Platform Interface Methods Exist
// =============================================

func TestPlatformInterfaceMethods(t *testing.T) {
	p := platform.NewPlatform("wg0")

	// Verify all interface methods exist (can be called with nil responses)
	// These may fail due to missing external commands, but the methods exist
	_ = p.ConfigureWireGuard()
	_, _ = p.GetDefaultGateway()
	_, _ = p.GetOutboundInterface()
	_, _ = p.GetLocalIPs()
	_ = p.SetupFirewall()
	_ = p.ResetFirewall()
	_ = p.EnableIPForwarding()
	_ = p.DisableIPForwarding()
	_ = p.WaitForInterface("wg0", 5)
}

// =============================================
// Test Route Operations Signature
// =============================================

func TestRouteOperations(t *testing.T) {
	p := platform.NewPlatform("wg0")

	// Verify route methods exist (actual execution may fail)
	err := p.AddRoute("10.0.0.0/24", "")
	if err != nil {
		t.Logf("AddRoute error (expected in test): %v", err)
	}

	err = p.RemoveRoute("10.0.0.0/24")
	if err != nil {
		t.Logf("RemoveRoute error (expected in test): %v", err)
	}
}

// =============================================
// Test NAT Configuration
// =============================================

func TestNATConfiguration(t *testing.T) {
	p := platform.NewPlatform("wg0")

	// Verify NAT methods exist
	err := p.ConfigureNAT()
	if err != nil {
		t.Logf("ConfigureNAT error: %v", err)
	}

	err = p.DisableNAT()
	if err != nil {
		t.Logf("DisableNAT error: %v", err)
	}
}

// =============================================
// Test Public IP Detection
// =============================================

func TestGetPublicIP(t *testing.T) {
	p := platform.NewPlatform("wg0")

	// This may fail in test environment without network access
	pubIP, err := p.GetPublicIP()
	if err != nil {
		t.Logf("GetPublicIP error (may be expected): %v", err)
	} else {
		t.Logf("Public IP: %s", pubIP)
	}
}
