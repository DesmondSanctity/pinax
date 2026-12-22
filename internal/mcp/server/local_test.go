package server

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	mcpsrv "github.com/mark3labs/mcp-go/server"
)

func TestIsLocal(t *testing.T) {
	for host, want := range map[string]bool{
		"127.0.0.1": true, "127.0.0.2": true, "localhost": true, "LocalHost": true, "::1": true, "[::1]": true,
		"": false, "0.0.0.0": false, "::": false, "192.168.1.5": false, "localhost.evil.com": false, "127.0.0.1.evil.com": false,
	} {
		if got := IsLocal(host); got != want {
			t.Errorf("IsLocal(%q) = %v, want %v", host, got, want)
		}
	}
}

func TestLocalOnly(t *testing.T) {
	h := localOnly(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	for _, c := range []struct {
		name, host, origin string
		want               int
	}{
		{"an MCP client", "localhost:8080", "", http.StatusOK},
		{"the log viewer", "127.0.0.1:8080", "http://127.0.0.1:8080", http.StatusOK},
		{"IPv6", "[::1]:8080", "http://[::1]:8080", http.StatusOK},
		{"IPv6 on the default port", "[::1]", "", http.StatusOK},
		{"another local tool", "localhost:8080", "http://localhost:6274", http.StatusOK},
		{"a website", "localhost:8080", "https://evil.com", http.StatusForbidden},
		{"a website that hides its name", "localhost:8080", "null", http.StatusForbidden},
		{"a website whose domain points here", "evil.com:8080", "", http.StatusForbidden},
	} {
		r := httptest.NewRequest(http.MethodDelete, "/api/logs", nil)
		r.Host = c.host
		if c.origin != "" {
			r.Header.Set("Origin", c.origin)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.want {
			t.Errorf("%s: got %d, want %d", c.name, w.Code, c.want)
		}
	}
}

func freePort(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	return port
}

// status serves on host and returns the answer to a request from a website.
func status(t *testing.T, host string) int {
	t.Helper()
	port := freePort(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- ListenAndServeHTTP(ctx, mcpsrv.NewMCPServer("t", "0"), nil, HTTPOptions{Addr: net.JoinHostPort(host, port)})
	}()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	for range 100 {
		r, _ := http.NewRequest(http.MethodGet, "http://127.0.0.1:"+port+"/health", nil)
		r.Header.Set("Origin", "https://example.com")
		resp, err := http.DefaultClient.Do(r)
		if err != nil {
			time.Sleep(20 * time.Millisecond)
			continue
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode == http.StatusForbidden && !strings.Contains(string(body), "pinax help serve") {
			t.Errorf("unhelpful message: %s", body)
		}
		return resp.StatusCode
	}
	t.Fatal("the server didn't start")
	return 0
}

func TestListenAndServeHTTP_ChecksOnlyLocalServers(t *testing.T) {
	if got := status(t, "127.0.0.1"); got != http.StatusForbidden {
		t.Errorf("local server answered a website with %d", got)
	}
	if got := status(t, "0.0.0.0"); got != http.StatusOK {
		t.Errorf("a server shared on purpose answered %d", got)
	}
}
