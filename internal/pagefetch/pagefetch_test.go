package pagefetch

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"pinax/internal/crawler"
)

func TestGet_AsksForHTMLWhenMarkdownIsNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/page" || strings.Contains(r.Header.Get("Accept"), "markdown") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<main><h1>Compare</h1><p>readable text</p></main>"))
	}))
	defer srv.Close()

	got, err := Get(context.Background(), srv.Client(), nil, crawler.Page{URL: srv.URL + "/page"})
	if err != nil || !strings.Contains(got, "readable text") {
		t.Errorf("got %q, %v", got, err)
	}
	_, err = Get(context.Background(), srv.Client(), nil, crawler.Page{URL: srv.URL + "/gone"})
	var fe *Error
	if !errors.As(err, &fe) || fe.Code != "HTTP_404" {
		t.Errorf("err = %v, want HTTP_404", err)
	}
}
