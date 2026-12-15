package httpserver

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"
)

const publishedOpenAPI = "../../docs/openapi.json"

// TestPublishedOpenAPI keeps docs/openapi.json equal to the served contract.
func TestPublishedOpenAPI(t *testing.T) {
	first, err := PublishedOpenAPI("json")
	if err != nil {
		t.Fatal(err)
	}
	second, err := PublishedOpenAPI("json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Fatal("the OpenAPI document differs between two builds")
	}
	committed, err := os.ReadFile(publishedOpenAPI)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytes.ReplaceAll(committed, []byte("\r\n"), []byte("\n")), first) {
		t.Fatal("docs/openapi.json is out of date: run `go run ./cmd/7link-im openapi --out docs/openapi.json` and commit the result")
	}
	if _, err := PublishedOpenAPI("yaml"); err != nil {
		t.Fatal(err)
	}
	if _, err := PublishedOpenAPI("xml"); err == nil {
		t.Fatal("unknown formats must fail")
	}
}

type lintOperation struct {
	OperationID string                     `json:"operationId"`
	Summary     string                     `json:"summary"`
	Tags        []string                   `json:"tags"`
	Parameters  []map[string]any           `json:"parameters"`
	Samples     []map[string]any           `json:"x-codeSamples"`
	Deprecated  bool                       `json:"deprecated"`
	Security    []map[string]any           `json:"security"`
	Responses   map[string]json.RawMessage `json:"responses"`
}

// TestOpenAPIConventions checks the rules the API reference relies on.
func TestOpenAPIConventions(t *testing.T) {
	body, err := PublishedOpenAPI("json")
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		Info       struct{ Description string }
		Tags       []struct{ Name, Description string }
		Paths      map[string]map[string]json.RawMessage
		Components struct {
			Schemas map[string]struct {
				Required []string `json:"required"`
			} `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(body, &document); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(document.Info.Description, "/help/en-US/integration-principle") {
		t.Error("the overview must link to the integration guide in the help center")
	}
	described := map[string]bool{}
	for _, tag := range document.Tags {
		if tag.Description == "" {
			t.Errorf("tag %q has no description", tag.Name)
		}
		described[tag.Name] = true
	}
	if len(described) != len(Tags) {
		t.Errorf("document has %d tags, want %d", len(described), len(Tags))
	}
	camel := regexp.MustCompile(`^[a-z][A-Za-z0-9]*$`)
	parameter := regexp.MustCompile(`\{([a-z_]+)\}`)
	seen := map[string]string{}
	for path, item := range document.Paths {
		for method, raw := range item {
			var operation lintOperation
			if json.Unmarshal(raw, &operation) != nil || operation.OperationID == "" {
				continue
			}
			where := method + " " + path
			if !camel.MatchString(operation.OperationID) {
				t.Errorf("%s: operationId %q is not lowerCamelCase", where, operation.OperationID)
			}
			if other, found := seen[operation.OperationID]; found {
				t.Errorf("operationId %q used by %s and %s", operation.OperationID, other, where)
			}
			seen[operation.OperationID] = where
			if (operation.OperationID == "reportAliyunSMS" || operation.OperationID == "reportOneWaySMS") && !operation.Deprecated {
				t.Errorf("%s: legacy SMS callback must be marked deprecated", where)
			}
			if len(operation.Tags) != 1 || !described[operation.Tags[0]] {
				t.Errorf("%s: tags %v, want exactly one listed tag", where, operation.Tags)
			}
			inPath := map[string]bool{}
			for _, match := range parameter.FindAllStringSubmatch(path, -1) {
				inPath[match[1]] = true
			}
			for _, p := range operation.Parameters {
				if p["in"] == "path" && !inPath[p["name"].(string)] {
					t.Errorf("%s: path parameter %v is not in the template", where, p["name"])
				}
			}
			if operation.Tags[0] == "Integration" && (operation.Summary == "" || len(operation.Samples) == 0) {
				t.Errorf("%s: integration operations need a summary and code samples", where)
			}
			if method == "post" && strings.HasPrefix(path, "/v1/platform/") {
				for _, required := range []string{"Signed claims and HTTP request", "Claims:", "signed-jwt"} {
					if !strings.Contains(string(raw), required) {
						t.Errorf("%s: signed assertion example missing %q", where, required)
					}
				}
			}
			// Guest sessions are held to quotas on every bearer operation.
			for _, scheme := range operation.Security {
				if _, bearer := scheme["bearer"]; bearer && operation.Responses["429"] == nil {
					t.Errorf("%s: bearer operation does not document 429", where)
				}
			}
		}
	}
	// The server refuses setup without the code, so the schema requires it.
	if !slices.Contains(document.Components.Schemas["SetupRequest"].Required, "code") {
		t.Errorf("SetupRequest.code is not required: %v", document.Components.Schemas["SetupRequest"].Required)
	}
	for _, id := range []string{"openPlatformSession", "revokePlatformIdentity", "openGuestSession", "reportAliyunSMS", "reportOneWaySMS"} {
		if seen[id] == "" {
			t.Errorf("operation %s is missing", id)
		}
	}
}

func TestDocsRoutes(t *testing.T) {
	var ready atomic.Bool
	get := func(h http.Handler, path, accept string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodGet, path, nil)
		if accept != "" {
			request.Header.Set("Accept", accept)
		}
		recorder := httptest.NewRecorder()
		h.ServeHTTP(recorder, request)
		return recorder
	}
	on := handler(&ready, nil)
	home := get(on, "/docs", "").Body.String()
	if !strings.Contains(home, `href="/openapi.json"`) || strings.Contains(home, "renderer-tabs") {
		t.Error("docs navigation must point to the canonical OpenAPI document")
	}
	for _, path := range []string{"/docs", "/docs/config.js", "/openapi.json", "/openapi.yaml"} {
		if code := get(on, path, "").Code; code != http.StatusOK {
			t.Errorf("GET %s = %d, want 200", path, code)
		}
	}
	landing := get(on, "/", "application/json")
	if landing.Code != http.StatusOK || !strings.Contains(landing.Body.String(), "\"/help\"") || !strings.Contains(landing.Body.String(), "/docs") {
		t.Errorf("landing = %d %s", landing.Code, landing.Body)
	}
	off := handler(&ready, nil, ServerOptions{DisableDocs: true})
	for _, path := range []string{"/", "/docs", "/docs/config.js", "/openapi.json"} {
		if code := get(off, path, "").Code; code != http.StatusNotFound {
			t.Errorf("with docs off GET %s = %d, want 404", path, code)
		}
	}
	if code := get(off, "/livez", "").Code; code != http.StatusOK {
		t.Errorf("probes stay with docs off: %d", code)
	}
}

func TestHTTPMetrics(t *testing.T) {
	var ready atomic.Bool
	ready.Store(true)
	monitor := NewMonitor(nil, nil)
	h := handler(&ready, nil, ServerOptions{Monitor: monitor})
	for _, path := range []string{"/livez", "/livez", "/missing/123", "/docs/scalar/"} {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, path, nil))
	}
	request := httptest.NewRequest("BREW", "/livez", nil)
	h.ServeHTTP(httptest.NewRecorder(), request)
	for labels, want := range map[[3]string]float64{
		{"GET", "/livez", "200"}:      2,
		{"GET", "unmatched", "404"}:   1,
		{"GET", "/docs/*", "200"}:     1,
		{"OTHER", "unmatched", "405"}: 1,
	} {
		if got := testutil.ToFloat64(monitor.httpTotal.WithLabelValues(labels[:]...)); got != want {
			t.Errorf("http_server_requests_total%v = %v, want %v", labels, got, want)
		}
	}
	if n := testutil.CollectAndCount(monitor.httpSize); n == 0 {
		t.Error("response sizes are not recorded")
	}
	scrape := httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodGet, "/metrics", nil)
	request.Header.Set("Accept", "application/openmetrics-text; version=1.0.0")
	monitor.Handler().ServeHTTP(scrape, request)
	if !strings.HasPrefix(scrape.Header().Get("Content-Type"), "application/openmetrics-text") ||
		!strings.Contains(scrape.Body.String(), "http_server_request_duration_seconds") {
		t.Errorf("scrape = %s %q", scrape.Header().Get("Content-Type"), scrape.Body.String()[:min(200, scrape.Body.Len())])
	}
}
