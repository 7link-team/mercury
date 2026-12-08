package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestHealth(t *testing.T) {
	for _, tc := range []struct {
		name, method, path, body string
		ready                    bool
		code                     int
	}{
		{"live", "GET", "/livez", "{\"status\":\"alive\"}\n", false, 200},
		{"ready", "GET", "/readyz", "{\"status\":\"ready\"}\n", true, 200},
		{"draining", "GET", "/readyz", "{\"status\":\"draining\"}\n", false, 503},
		{"wrong method", "POST", "/readyz", "", true, 405},
		{"unknown route", "GET", "/unknown", "", true, 404},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var ready atomic.Bool
			ready.Store(tc.ready)
			recorder := httptest.NewRecorder()
			handler(&ready, nil).ServeHTTP(recorder, httptest.NewRequest(tc.method, tc.path, nil))
			if recorder.Code != tc.code {
				t.Fatalf("got status %d, want %d", recorder.Code, tc.code)
			}
			if tc.body != "" && (recorder.Body.String() != tc.body ||
				recorder.Header().Get("Content-Type") != "application/json" ||
				recorder.Header().Get("Cache-Control") != "no-store") {
				t.Fatalf("unexpected health response: %v %q", recorder.Header(), recorder.Body.String())
			}
		})
	}
}

func TestServeOverTCP(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- Serve(ctx, listener, nil, nil) }()

	client := &http.Client{Timeout: 2 * time.Second}
	response, err := client.Get("http://" + listener.Addr().String() + "/readyz")
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("got HTTP %d", response.StatusCode)
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("server did not shut down")
	}
}

func TestServeReturnsListenerError(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	if err := Serve(context.Background(), listener, nil, nil); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("got %v, want a closed listener error", err)
	}
}

func TestOpenAPI(t *testing.T) {
	var ready atomic.Bool
	recorder := httptest.NewRecorder()
	handler(&ready, nil).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/openapi.json", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("OpenAPI status = %d", recorder.Code)
	}
	var document struct {
		Paths map[string]map[string]struct {
			Responses map[string]json.RawMessage
		}
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &document); err != nil {
		t.Fatal(err)
	}
	for path, statuses := range map[string][]string{"/livez": {"200"}, "/readyz": {"200", "503"}} {
		for _, status := range statuses {
			if document.Paths[path]["get"].Responses[status] == nil {
				t.Errorf("OpenAPI missing GET %s response %s", path, status)
			}
		}
	}
}
