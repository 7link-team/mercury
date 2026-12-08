package httpserver

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestMonitoringReadinessAndMetrics(t *testing.T) {
	var ready, dbUp atomic.Bool
	ready.Store(true)
	dbUp.Store(true)
	probe := func(context.Context) error {
		if !dbUp.Load() {
			return errors.New("database unavailable")
		}
		return nil
	}
	monitor := NewMonitor(nil, func() int { return 2 })
	api := handler(&ready, nil, ServerOptions{Monitor: monitor, Ready: probe})
	for _, want := range []int{200, 503} {
		dbUp.Store(want == 200)
		result := httptest.NewRecorder()
		api.ServeHTTP(result, httptest.NewRequest(http.MethodGet, "/readyz", nil))
		if result.Code != want {
			t.Fatalf("readiness status = %d, want %d", result.Code, want)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	monitor.Sample(ctx, map[string]func(context.Context) error{"mysql": probe}, nil)
	result := httptest.NewRecorder()
	monitor.Handler().ServeHTTP(result, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	for _, metric := range []string{
		`im_http_request_duration_seconds_count{operation="getReadiness",status="200"} 1`,
		`im_http_request_duration_seconds_count{operation="getReadiness",status="503"} 1`,
		`im_dependency_up{dependency="mysql"} 0`,
		"im_websocket_connections 2",
	} {
		if !strings.Contains(result.Body.String(), metric) {
			t.Errorf("missing metric %s", metric)
		}
	}
}

func TestMonitoringOutboxSamples(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	monitor := NewMonitor(db, func() int { return 0 })
	mock.ExpectQuery("FROM realtime_outbox$").WillReturnRows(
		sqlmock.NewRows([]string{"pending", "oldest_microseconds"}).AddRow(3, 2500000))
	mock.ExpectQuery("FROM realtime_outbox$").WillReturnError(errors.New("database unavailable"))

	for _, healthy := range []string{"1", "0"} {
		monitor.sampleOutbox(context.Background(), db)
		result := httptest.NewRecorder()
		monitor.Handler().ServeHTTP(result, httptest.NewRequest(http.MethodGet, "/metrics", nil))
		for _, metric := range []string{
			"im_realtime_outbox_pending 3",
			"im_realtime_outbox_oldest_seconds 2.5",
			"im_realtime_outbox_sample_up " + healthy,
		} {
			if !strings.Contains(result.Body.String(), metric+"\n") {
				t.Errorf("missing metric %s", metric)
			}
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
