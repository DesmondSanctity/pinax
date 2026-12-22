package server

import (
	"net"
	"net/http"
	"net/url"
	"strings"
)

// IsLocal reports whether host is an address that only this computer can reach.
func IsLocal(host string) bool {
	host = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// localOnly refuses requests that a website open in the user's browser makes to
// this computer. The browser names the website in Origin. If the website points
// its own domain at this computer instead, that domain is in Host.
func localOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		if !IsLocal(host) || !localOrigin(r.Header.Get("Origin")) {
			http.Error(w, "pinax only accepts requests from this computer; see `pinax help serve`", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func localOrigin(origin string) bool {
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	return err == nil && IsLocal(u.Hostname())
}
