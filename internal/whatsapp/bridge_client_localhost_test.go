package whatsapp

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

// The bridge listens on 127.0.0.1 only. A WATUI_BRIDGE_URL that says localhost,
// the default of older WaTUI releases, must still reach it even where localhost
// resolves to ::1 first.
func TestLocalhostURLReachesBridgeOnIPv4Loopback(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	srv.Listener.Close()
	srv.Listener = ln
	srv.Start()
	defer srv.Close()

	_, port, _ := net.SplitHostPort(ln.Addr().String())
	if !NewBridgeClient("http://localhost:" + port).IsHealthy() {
		t.Fatal("a localhost URL didn't reach a bridge listening on 127.0.0.1")
	}
}
