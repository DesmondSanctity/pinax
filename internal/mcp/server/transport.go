package server

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	mcpsrv "github.com/mark3labs/mcp-go/server"

	"pinax/internal/logger"
)

// HTTPOptions configures the HTTP transport. Addr is a host and port, by default
// "127.0.0.1:8080", which only this computer can reach. LogPath is where the log
// viewer is, by default "/".
type HTTPOptions struct {
	Addr    string
	LogPath string
}

// ListenAndServeHTTP runs the streamable-HTTP MCP endpoint at POST /mcp,
// the SSE transport at /sse + /message, a /health endpoint, and the log
// viewer + API. Blocks until ctx is cancelled or the server errors. There is no
// login, so a server on a local address also refuses requests from websites.
func ListenAndServeHTTP(ctx context.Context, s *mcpsrv.MCPServer, store *logger.Store, opts HTTPOptions) error {
	if opts.Addr == "" {
		opts.Addr = "127.0.0.1:8080"
	}
	if opts.LogPath == "" {
		opts.LogPath = "/"
	}

	mux := http.NewServeMux()
	mux.Handle("/mcp", NewStreamableHTTP(s))
	sse := NewSSE(s)
	mux.Handle("/sse", sse.SSEHandler())
	mux.Handle("/message", sse.MessageHandler())

	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintln(w, "ok")
	})

	if store != nil {
		mux.Handle("/api/", store.API())
		mux.Handle(opts.LogPath, logger.UI())
	}

	var handler http.Handler = mux
	if host, _, err := net.SplitHostPort(opts.Addr); err == nil && IsLocal(host) {
		handler = localOnly(mux)
	}

	srv := &http.Server{
		Addr:              opts.Addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() { errCh <- srv.ListenAndServe() }()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
		return nil
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}
