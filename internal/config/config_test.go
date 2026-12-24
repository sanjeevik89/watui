package config

import "testing"

// The bridge listens on 127.0.0.1 only, so WaTUI looks for it there rather than
// at "localhost", which may resolve to ::1 first.
func TestDefaultBridgeURLIsLoopbackIPv4(t *testing.T) {
	t.Setenv("WATUI_BRIDGE_URL", "")
	if got := DefaultConfig().BridgeURL; got != "http://127.0.0.1:8080" {
		t.Errorf("default bridge URL = %q, want http://127.0.0.1:8080", got)
	}

	t.Setenv("WATUI_BRIDGE_URL", "http://localhost:9000")
	if got := DefaultConfig().BridgeURL; got != "http://localhost:9000" {
		t.Errorf("WATUI_BRIDGE_URL ignored: got %q", got)
	}
}
