package main

import "testing"

func TestServeFlags_HTTPIsLocalByDefault(t *testing.T) {
	_, o := newServeFlags()
	if *o.host != "127.0.0.1" {
		t.Errorf("HTTP mode listens on %q by default", *o.host)
	}
}

func TestServeNotice(t *testing.T) {
	for host, want := range map[string]struct {
		url    string
		shared bool
	}{
		"127.0.0.1":   {"http://localhost:8080", false},
		"::1":         {"http://localhost:8080", false},
		"0.0.0.0":     {"http://localhost:8080", true},
		"":            {"http://localhost:8080", true},
		"192.168.1.5": {"http://192.168.1.5:8080", true},
	} {
		url, warning := serveNotice(host, 8080)
		if url != want.url || (warning != "") != want.shared {
			t.Errorf("%q: got %q and warning %q", host, url, warning)
		}
	}
}
