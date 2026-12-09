package httpserver

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"sevenlink.im/internal/realtime"
	"sevenlink.im/internal/support"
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

type fakeRealtime struct{ groups map[string]int }

func (f fakeRealtime) ConnectionsBy() map[string]int { return f.groups }
func (f fakeRealtime) Stats() realtime.Stats {
	return realtime.Stats{Limited: 3, Disconnects: map[uint32]uint64{3501: 2}}
}

func TestRealtimeAndArchiveMetrics(t *testing.T) {
	groups := map[string]int{}
	for i := range maxTenantSeries + 2 {
		groups[fmt.Sprintf("t%03d", i)] = i + 1
	}
	var labels atomic.Bool
	monitor := NewMonitor(nil, func() int { return 0 })
	monitor.WatchRealtime(fakeRealtime{groups: groups}, labels.Load)
	backlog := int64(-1)
	monitor.WatchArchive(func() support.ArchiveStats {
		return support.ArchiveStats{Archived: 7, Failed: 1, ReadHits: 4, ReadMisses: 2, ReadErrors: 1,
			PurgedConversations: 5, PurgedObjects: 9, Backlog: backlog}
	})
	scrape := func() string {
		result := httptest.NewRecorder()
		monitor.Handler().ServeHTTP(result, httptest.NewRequest(http.MethodGet, "/metrics", nil))
		return result.Body.String()
	}
	body := scrape()
	for _, want := range []string{
		"im_websocket_limited_total 3", `im_websocket_disconnects_total{code="3501"} 2`,
		`im_archive_conversations_total{result="archived"} 7`, `im_archive_conversations_total{result="failed"} 1`,
		`im_archive_reads_total{result="hit"} 4`, `im_archive_reads_total{result="error"} 1`,
		`im_retention_deleted_total{kind="conversation"} 5`, `im_retention_deleted_total{kind="object"} 9`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("metrics lack %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "im_archive_backlog ") || strings.Contains(body, "im_websocket_tenant_connections") {
		t.Fatal("unsampled backlog or disabled tenant labels were exported")
	}
	labels.Store(true)
	backlog = 42
	body = scrape()
	if !strings.Contains(body, "im_archive_backlog 42") || !strings.Contains(body, `im_websocket_tenant_connections{tenant="t101"} 102`) ||
		!strings.Contains(body, `im_websocket_tenant_connections{tenant="other"} 3`) || strings.Contains(body, `tenant="t000"`) {
		t.Fatalf("unexpected tenant or backlog series:\n%s", body)
	}
}
