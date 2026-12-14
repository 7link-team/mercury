package httpserver

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
)

func TestEmbeddedWebRoutes(t *testing.T) {
	files := fstest.MapFS{
		"index.html":       {Data: []byte("workbench")},
		"console.html":     {Data: []byte("console")},
		"help.html":        {Data: []byte("help")},
		"assets/app.js":    {Data: []byte("javascript")},
		"assets/app.js.gz": {Data: []byte("compressed fixture")},
	}
	var ready atomic.Bool
	ready.Store(true)
	web := handler(&ready, nil, ServerOptions{Web: files})

	for _, tc := range []struct {
		name, method, path, accept, encoding   string
		status                                 int
		body, location, cache, contentEncoding string
	}{
		{"browser home", "GET", "/", "text/html,application/xhtml+xml", "", 200, "workbench", "", "no-cache", ""},
		{"JSON home", "GET", "/", "application/json", "", 200, "/openapi.json", "", "no-cache", ""},
		{"preferred JSON", "GET", "/", "text/html;q=0.3, application/json", "", 200, "/openapi.json", "", "no-cache", ""},
		{"disabled HTML preference", "GET", "/", "text/html;q=0, application/json", "", 200, "/openapi.json", "", "no-cache", ""},
		{"workbench path", "GET", "/inbox", "", "", 200, "workbench", "", "no-cache", ""},
		{"console path", "GET", "/console/settings", "", "", 200, "console", "", "no-cache", ""},
		{"help path", "GET", "/help/ms-MY/server-start", "", "", 200, "help", "", "no-cache", ""},
		{"legacy help", "GET", "/help.html?lang=ms-MY", "", "", 301, "", "/help?lang=ms-MY", "", ""},
		{"head", "HEAD", "/help/en-US/server-start", "", "", 200, "", "", "no-cache", ""},
		{"asset", "GET", "/assets/app.js", "", "gzip;q=0", 200, "javascript", "", "public, max-age=31536000, immutable", ""},
		{"gzip asset", "GET", "/assets/app.js", "", "gzip", 200, "compressed fixture", "", "public, max-age=31536000, immutable", "gzip"},
		{"gzip sidecar", "GET", "/assets/app.js.gz", "", "", 404, "", "", "", ""},
		{"missing asset", "GET", "/assets/missing.js", "", "", 404, "", "", "", ""},
		{"missing file", "GET", "/favicon.ico", "", "", 404, "", "", "", ""},
		{"missing operation", "GET", "/v1/unknown", "", "", 404, "", "", "", ""},
		{"missing websocket", "GET", "/connection/websocket", "", "", 404, "", "", "", ""},
		{"readiness", "GET", "/readyz", "", "", 200, "ready", "", "no-store", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, nil)
			req.Header.Set("Accept", tc.accept)
			req.Header.Set("Accept-Encoding", tc.encoding)
			res := httptest.NewRecorder()
			web.ServeHTTP(res, req)
			if res.Code != tc.status || !strings.Contains(res.Body.String(), tc.body) {
				t.Fatalf("got %d %q, want %d containing %q", res.Code, res.Body, tc.status, tc.body)
			}
			for key, value := range map[string]string{
				"Content-Encoding": tc.contentEncoding, "Location": tc.location, "Cache-Control": tc.cache,
			} {
				if got := res.Header().Get(key); got != value {
					t.Errorf("%s = %q, want %q", key, got, value)
				}
			}
			if tc.method == http.MethodHead && res.Body.Len() != 0 {
				t.Error("HEAD returned a body")
			}
		})
	}
}

func TestWebPlaceholderAndDisable(t *testing.T) {
	var ready atomic.Bool
	for _, tc := range []struct {
		files  fstest.MapFS
		status int
		body   string
	}{
		{nil, http.StatusNotFound, "404"},
		{fstest.MapFS{".keep": {}}, http.StatusOK, "Web pages are not built"},
	} {
		req := httptest.NewRequest(http.MethodGet, "/help", nil)
		res := httptest.NewRecorder()
		opts := ServerOptions{}
		if tc.files != nil {
			opts.Web = tc.files
		}
		handler(&ready, nil, opts).ServeHTTP(res, req)
		if res.Code != tc.status || !strings.Contains(res.Body.String(), tc.body) {
			t.Fatalf("got %d %q, want %d containing %q", res.Code, res.Body, tc.status, tc.body)
		}
	}
}
