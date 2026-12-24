package main

import (
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"syscall"
	"testing"
)

func TestRESTAddrDefaultsToLoopback(t *testing.T) {
	env := map[string]string{}
	addr, err := restAddr(func(k string) string { return env[k] })
	if err != nil || addr != "127.0.0.1:8080" {
		t.Fatalf("default address = %q, %v; want 127.0.0.1:8080", addr, err)
	}

	for _, set := range []string{"0.0.0.0:8080", "127.0.0.1:9090", ":8080", "[::1]:8080", " 0.0.0.0:8080 "} {
		env[addrEnv] = set
		addr, err := restAddr(func(k string) string { return env[k] })
		if err != nil || addr != strings.TrimSpace(set) {
			t.Errorf("%s=%q: got %q, %v", addrEnv, set, addr, err)
		}
	}

	for _, bad := range []string{"8080", "localhost", "127.0.0.1:", "http://127.0.0.1:8080"} {
		env[addrEnv] = bad
		if addr, err := restAddr(func(k string) string { return env[k] }); err == nil {
			t.Errorf("%s=%q: got %q, want an error", addrEnv, bad, addr)
		} else if !strings.Contains(err.Error(), "host:port") {
			t.Errorf("%s=%q: error %q doesn't say how to write it", addrEnv, bad, err)
		}
	}
}

func TestListenRESTPortInUse(t *testing.T) {
	held, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()

	ln, err := listenREST(held.Addr().String())
	if err == nil {
		ln.Close()
		t.Fatal("listening on a port that is already held succeeded")
	}
	if !errors.Is(err, syscall.EADDRINUSE) {
		t.Errorf("error %v doesn't wrap EADDRINUSE", err)
	}
	_, port, _ := net.SplitHostPort(held.Addr().String())
	for _, want := range []string{"port " + port + " is already in use", "another watbridge", addrEnv} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q doesn't mention %q", err, want)
		}
	}
}

// An older watbridge listened on every interface (":8080"). On macOS a new one
// could bind 127.0.0.1 beside it, so the port must still count as taken.
func TestListenRESTSeesABridgeOnEveryInterface(t *testing.T) {
	held, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	_, port, _ := net.SplitHostPort(held.Addr().String())

	ln, err := listenREST("127.0.0.1:" + port)
	if err == nil {
		ln.Close()
		t.Fatalf("127.0.0.1:%s opened beside a listener on every interface", port)
	}
	if !errors.Is(err, syscall.EADDRINUSE) || !strings.Contains(err.Error(), "already in use") {
		t.Errorf("error = %v; want the port-in-use error", err)
	}
}

func TestListenRESTOtherErrorsAsTheyAre(t *testing.T) {
	ln, err := listenREST("127.0.0.1:notaport")
	if err == nil {
		ln.Close()
		t.Fatal("listening on a bad port succeeded")
	}
	var inUse *portInUseError
	if errors.As(err, &inUse) || !strings.Contains(err.Error(), "127.0.0.1:notaport") {
		t.Errorf("error = %v; want the listen error for the address", err)
	}
}

// A free port is opened, and requests through it reach the API behind the guard.
func TestListenRESTServesOnAFreePort(t *testing.T) {
	ln, err := listenREST("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/auth", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "ok") })
	srv := &http.Server{Handler: newRequestGuard(mux, "127.0.0.1:0", nil)}
	go srv.Serve(ln)
	defer srv.Close()

	resp, err := http.Get("http://" + ln.Addr().String() + "/api/auth")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || string(body) != "ok" {
		t.Fatalf("GET /api/auth = %d %q", resp.StatusCode, body)
	}
}

func TestExposureWarning(t *testing.T) {
	for _, addr := range []string{"127.0.0.1:8080", "localhost:8080", "LOCALHOST:8080", "[::1]:8080", "127.0.0.2:8080"} {
		if w := exposureWarning(addr); w != "" {
			t.Errorf("%s is loopback but warns: %q", addr, w)
		}
	}
	for _, addr := range []string{"0.0.0.0:8080", "[::]:8080", ":8080", "192.168.1.20:8080", "mybox.lan:8080"} {
		w := exposureWarning(addr)
		if !strings.Contains(w, "listening on "+addr) || !strings.Contains(w, "Anyone who can reach it can read your chats and send messages as you") {
			t.Errorf("%s: warning = %q", addr, w)
		}
	}
	if w := exposureWarning(":8080"); !strings.Contains(w, "every network interface") {
		t.Errorf(":8080: warning %q doesn't say it means every interface", w)
	}
}

func TestRequestGuard(t *testing.T) {
	type req struct {
		method, host, origin, contentType string
	}
	get := func(host string) req { return req{method: http.MethodGet, host: host} }
	post := func(contentType string) req {
		return req{method: http.MethodPost, host: "127.0.0.1:8080", contentType: contentType}
	}
	cases := []struct {
		name       string
		listen     string
		r          req
		wantStatus int
	}{
		// WaTUI's own requests
		{"GET via 127.0.0.1", "127.0.0.1:8080", get("127.0.0.1:8080"), 200},
		{"GET via localhost", "127.0.0.1:8080", get("localhost:8080"), 200},
		{"GET via ::1", "127.0.0.1:8080", get("[::1]:8080"), 200},
		{"GET through a tunnel on another port", "127.0.0.1:8080", get("127.0.0.1:9000"), 200},
		{"POST with JSON", "127.0.0.1:8080", post("application/json"), 200},
		{"POST with JSON and a charset", "127.0.0.1:8080", post("application/json; charset=utf-8"), 200},

		// What a web page could send
		{"DNS rebinding Host", "127.0.0.1:8080", get("evil.example:8080"), 403},
		{"DNS rebinding Host without port", "127.0.0.1:8080", get("evil.example"), 403},
		{"cross-site POST with Origin", "127.0.0.1:8080",
			req{method: http.MethodPost, host: "127.0.0.1:8080", origin: "https://evil.example", contentType: "application/json"}, 403},
		{"GET with Origin", "127.0.0.1:8080", req{method: http.MethodGet, host: "localhost:8080", origin: "null"}, 403},
		{"POST as text (no-cors fetch)", "127.0.0.1:8080", post("text/plain;charset=UTF-8"), 403},
		{"POST as a form", "127.0.0.1:8080", post("application/x-www-form-urlencoded"), 403},
		{"POST without Content-Type", "127.0.0.1:8080", post(""), 403},
		{"PUT without Content-Type", "127.0.0.1:8080", req{method: http.MethodPut, host: "127.0.0.1:8080"}, 403},

		// Listening where other machines reach it: any Host, but still no web pages
		{"other machine by name", "0.0.0.0:8080", get("mybox.lan:8080"), 200},
		{"other machine by address", ":8080", get("192.168.1.20:8080"), 200},
		{"other machine, Origin", "0.0.0.0:8080", req{method: http.MethodGet, host: "mybox.lan:8080", origin: "https://evil.example"}, 403},
		{"other machine, POST as text", "0.0.0.0:8080", req{method: http.MethodPost, host: "mybox.lan:8080", contentType: "text/plain"}, 403},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var logged []string
			reached := false
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { reached = true })
			guard := newRequestGuard(next, c.listen, func(format string, args ...any) {
				logged = append(logged, format)
			})

			r := httptest.NewRequest(c.r.method, "/api/send", strings.NewReader(`{"recipient":"1","message":"hi"}`))
			r.Host = c.r.host
			if c.r.origin != "" {
				r.Header.Set("Origin", c.r.origin)
			}
			if c.r.contentType != "" {
				r.Header.Set("Content-Type", c.r.contentType)
			}
			rec := httptest.NewRecorder()
			guard.ServeHTTP(rec, r)

			if rec.Code != c.wantStatus {
				t.Fatalf("status = %d, want %d (body %q)", rec.Code, c.wantStatus, rec.Body.String())
			}
			if reached != (c.wantStatus == 200) {
				t.Errorf("handler reached = %v, want %v", reached, c.wantStatus == 200)
			}
			if c.wantStatus == 403 {
				if !strings.HasPrefix(rec.Body.String(), "Forbidden: ") || len(logged) != 1 {
					t.Errorf("refusal body %q, %d log lines; want a reason and one log line", rec.Body.String(), len(logged))
				}
			} else if len(logged) != 0 {
				t.Errorf("allowed request was logged as refused")
			}
		})
	}
}
