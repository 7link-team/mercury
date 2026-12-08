package storage

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func TestObjectStorageRoundTrip(t *testing.T) {
	const payload = "private attachment"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Amz-Security-Token") != "test-session" {
			t.Error("missing S3 session token")
			w.WriteHeader(http.StatusForbidden)
			return
		}
		switch r.Method + " " + r.URL.Path {
		case "HEAD /test-bucket/":
			w.WriteHeader(http.StatusOK)
		case "HEAD /missing-bucket/", "HEAD /test-bucket/attachments/missing":
			w.WriteHeader(http.StatusNotFound)
		case "PUT /test-bucket/attachments/sample":
			body, err := io.ReadAll(r.Body)
			if err != nil || !strings.Contains(string(body), payload) {
				t.Errorf("invalid upload: %v", err)
			}
			w.Header().Set("ETag", `"example"`)
		case "HEAD /test-bucket/attachments/sample", "GET /test-bucket/attachments/sample":
			w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
			w.Header().Set("Last-Modified", "Mon, 02 Jan 2006 15:04:05 GMT")
			w.Header().Set("ETag", `"example"`)
			if r.Method == http.MethodGet {
				_, _ = io.WriteString(w, payload)
			}
		case "DELETE /test-bucket/attachments/sample":
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected object storage request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer server.Close()
	objects, err := OpenObjects(server.URL, "test-bucket", "us-east-1", "test-access", "test-secret", "test-session")
	if err != nil {
		t.Fatal(err)
	}
	if err := objects.Probe(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := objects.Put(t.Context(), "sample", []byte(payload)); err != nil {
		t.Fatal(err)
	}
	for _, entry := range []struct {
		id   string
		size int
	}{{"missing", len(payload)}, {"sample", len(payload) + 1}} {
		if opened, err := objects.Open(t.Context(), entry.id, entry.size); err == nil {
			opened.Close()
			t.Fatalf("opened object %s with invalid metadata", entry.id)
		}
	}
	opened, err := objects.Open(t.Context(), "sample", len(payload))
	if err != nil {
		t.Fatal(err)
	}
	defer opened.Close()
	content, err := io.ReadAll(opened)
	if err != nil || string(content) != payload {
		t.Fatalf("attachment round trip = %q, %v", content, err)
	}
	if err := objects.Delete(t.Context(), "sample"); err != nil {
		t.Fatal(err)
	}
	objects.bucket = "missing-bucket"
	if err := objects.Probe(t.Context()); err == nil {
		t.Fatal("missing bucket reported ready")
	}
}

func TestOpenObjectsRejectsInvalidConfiguration(t *testing.T) {
	for _, endpoint := range []string{"file:///tmp", "https://user:pass@example.test", "https://example.test/path", "https://example.test/?query=1"} {
		if _, err := OpenObjects(endpoint, "bucket", "", "access", "secret", ""); err == nil {
			t.Errorf("accepted invalid endpoint %s", endpoint)
		}
	}
	if _, err := OpenObjects("https://example.test", "", "", "", "", ""); err == nil {
		t.Error("accepted missing bucket and credentials")
	}
}
