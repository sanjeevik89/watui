package main

// Where the REST API listens, and which requests it accepts.
//
// The API has no authentication: whoever can call it can read your chats and
// send messages as you. So it listens on 127.0.0.1 unless WATBRIDGE_ADDR says
// otherwise, and it turns away requests that a web page could make. The port is
// opened before the bridge connects to WhatsApp, so a second watbridge stops at
// once instead of connecting and then running without its API.

import (
	"errors"
	"fmt"
	"mime"
	"net"
	"net/http"
	"strings"
	"syscall"
	"time"
)

// defaultRESTAddr is where the API listens unless WATBRIDGE_ADDR is set.
const defaultRESTAddr = "127.0.0.1:8080"

// addrEnv names the setting that chooses another address, such as 0.0.0.0:8080
// to reach the bridge from other machines.
const addrEnv = "WATBRIDGE_ADDR"

// restAddr is the address the API listens on: WATBRIDGE_ADDR, or 127.0.0.1:8080.
func restAddr(getenv func(string) string) (string, error) {
	addr := strings.TrimSpace(getenv(addrEnv))
	if addr == "" {
		return defaultRESTAddr, nil
	}
	if _, port, err := net.SplitHostPort(addr); err != nil || port == "" {
		return "", fmt.Errorf("%s=%q is not an address: use host:port, such as 127.0.0.1:8080", addrEnv, addr)
	}
	return addr, nil
}

// listenREST opens the API's port. When something else holds it, usually another
// watbridge, the error says so.
func listenREST(addr string) (net.Listener, error) {
	// Something may answer on the port even though binding it would succeed: on
	// macOS a 127.0.0.1 listener can sit beside one on every interface, such as
	// an older watbridge's ":8080", and only one of them would get the requests.
	if portAnswers(addr) {
		_, port, _ := net.SplitHostPort(addr)
		return nil, &portInUseError{port: port, err: syscall.EADDRINUSE}
	}
	ln, err := net.Listen("tcp", addr)
	if err == nil {
		return ln, nil
	}
	if errors.Is(err, syscall.EADDRINUSE) {
		_, port, _ := net.SplitHostPort(addr)
		return nil, &portInUseError{port: port, err: err}
	}
	return nil, fmt.Errorf("can't listen on %s: %w", addr, err)
}

// portAnswers reports whether something already accepts connections on addr's
// port; an address on every interface is tried at 127.0.0.1.
func portAnswers(addr string) bool {
	host, port, err := net.SplitHostPort(addr)
	if err != nil || port == "0" {
		return false
	}
	if ip := net.ParseIP(host); host == "" || (ip != nil && ip.IsUnspecified()) {
		host = "127.0.0.1"
	}
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, port), 500*time.Millisecond)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

// portInUseError is listenREST's error for a port that something else holds.
type portInUseError struct {
	port string
	err  error
}

func (e *portInUseError) Error() string {
	return fmt.Sprintf("port %s is already in use, perhaps by another watbridge: stop it and try again, or choose another address with %s", e.port, addrEnv)
}

func (e *portInUseError) Unwrap() error { return e.err }

// isLoopback reports whether host reaches only this machine: localhost, or an
// address such as 127.0.0.1 or ::1. An empty host means every network interface.
func isLoopback(host string) bool {
	host = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// loopbackAddr reports whether addr (host:port) is reachable from this machine only.
func loopbackAddr(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	return err == nil && isLoopback(host)
}

// exposureWarning is printed when the API listens where other machines can reach
// it, and is empty for a loopback address.
func exposureWarning(addr string) string {
	if loopbackAddr(addr) {
		return ""
	}
	where := addr
	if host, _, err := net.SplitHostPort(addr); err == nil && host == "" {
		where += " (every network interface)"
	}
	return fmt.Sprintf("watbridge: warning: listening on %s, so other machines can reach the API. "+
		"Anyone who can reach it can read your chats and send messages as you.", where)
}

// requestGuard turns away requests that a web page open in your browser could
// make, so a site can't read your chats or send messages through the bridge:
//
//   - a Host that isn't a loopback name or address, which is what a page on a
//     domain that resolves to 127.0.0.1 (DNS rebinding) sends. Skipped when a
//     non-loopback address was chosen, since other machines may use any name;
//   - any Origin header, which browsers send on cross-site requests;
//   - a request with a body (anything but GET and HEAD) that isn't JSON, since a
//     page can POST text or a form to another site without asking first. The one
//     exception is /api/send-file, whose body is the file itself
//     (application/octet-stream): that type isn't one a page may send cross-site
//     without asking first, and its asking (a preflight OPTIONS with an Origin)
//     is refused above.
//
// WaTUI's own requests pass: they name the bridge by 127.0.0.1 or localhost,
// never carry an Origin, and send JSON, or a file's bytes to /api/send-file.
type requestGuard struct {
	next      http.Handler
	checkHost bool
	log       func(format string, args ...any)
}

func newRequestGuard(next http.Handler, listenAddr string, log func(string, ...any)) http.Handler {
	return &requestGuard{next: next, checkHost: loopbackAddr(listenAddr), log: log}
}

func (g *requestGuard) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if reason := g.refuse(r); reason != "" {
		if g.log != nil {
			g.log("Refused %s %s: %s", r.Method, r.URL.Path, reason)
		}
		http.Error(w, "Forbidden: "+reason, http.StatusForbidden)
		return
	}
	g.next.ServeHTTP(w, r)
}

// refuse says why a request is turned away, or "" to let it through.
func (g *requestGuard) refuse(r *http.Request) string {
	if g.checkHost && !loopbackHost(r.Host) {
		return fmt.Sprintf("Host %q is not this machine; use 127.0.0.1 or localhost", r.Host)
	}
	if origin := r.Header.Get("Origin"); origin != "" {
		return fmt.Sprintf("requests from web pages are not accepted (Origin %q)", origin)
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if r.URL.Path == sendFilePath {
			if err != nil || mediaType != "application/octet-stream" {
				return "the body must be the file's bytes (Content-Type: application/octet-stream)"
			}
		} else if err != nil || mediaType != "application/json" {
			return "the body must be JSON (Content-Type: application/json)"
		}
	}
	return ""
}

// loopbackHost reports whether a Host header names this machine. Its port isn't
// checked: a tunnel to the bridge (ssh -L 9000:127.0.0.1:8080) arrives with its
// own port, and a web page can't make itself 127.0.0.1 whatever the port.
func loopbackHost(hostHeader string) bool {
	host, _, err := net.SplitHostPort(hostHeader)
	if err != nil {
		host = hostHeader // no port
	}
	return isLoopback(host)
}
