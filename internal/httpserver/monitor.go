package httpserver

import (
	"context"
	"database/sql"
	"net/http"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/felixge/httpsnoop"
	"github.com/go-chi/chi/v5"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"sevenlink.im/internal/realtime"
	"sevenlink.im/internal/support"
)

type Monitor struct {
	registry     *prometheus.Registry
	requests     *prometheus.HistogramVec
	httpTotal    *prometheus.CounterVec
	httpDuration *prometheus.HistogramVec
	httpSize     *prometheus.HistogramVec
	dependency   *prometheus.GaugeVec
	pending      prometheus.Gauge
	oldest       prometheus.Gauge
	outboxSample prometheus.Gauge
}

func NewMonitor(db *sql.DB, connections func() int) *Monitor {
	m := &Monitor{registry: prometheus.NewRegistry(),
		requests: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name: "im_http_request_duration_seconds", Help: "API request duration by OpenAPI operation and status.",
			Buckets: prometheus.DefBuckets,
		}, []string{"operation", "status"}),
		httpTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "http_server_requests_total", Help: "HTTP requests by method, route pattern and status.",
		}, httpLabels),
		httpDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name: "http_server_request_duration_seconds", Help: "HTTP request duration by method, route pattern and status.",
			Buckets: prometheus.DefBuckets,
		}, httpLabels),
		httpSize: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name: "http_server_response_size_bytes", Help: "HTTP response body size by method, route pattern and status.",
			Buckets: prometheus.ExponentialBuckets(128, 2, 16),
		}, httpLabels),
		dependency: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "im_dependency_up", Help: "Whether the most recent configured dependency probe succeeded.",
		}, []string{"dependency"}),
		pending: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "im_realtime_outbox_pending", Help: "Shared MySQL outbox depth. Use max across replicas.",
		}),
		oldest: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "im_realtime_outbox_oldest_seconds", Help: "Age of the oldest shared outbox entry in seconds.",
		}),
		outboxSample: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "im_realtime_outbox_sample_up", Help: "Whether the most recent outbox sample succeeded.",
		}),
	}
	m.registry.MustRegister(m.requests, m.httpTotal, m.httpDuration, m.httpSize, m.dependency, collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	if db != nil {
		m.registry.MustRegister(collectors.NewDBStatsCollector(db, "mysql"))
	}
	if connections != nil {
		m.registry.MustRegister(m.pending, m.oldest, m.outboxSample, prometheus.NewGaugeFunc(prometheus.GaugeOpts{
			Name: "im_websocket_connections", Help: "Authenticated realtime connections on this replica.",
		}, func() float64 { return float64(connections()) }))
	}
	return m
}

func (m *Monitor) Handler() http.Handler {
	return promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{MaxRequestsInFlight: 2, Timeout: 5 * time.Second, EnableOpenMetrics: true})
}

// httpLabels follow 7link-platform: the route is the router pattern, never the
// raw path, so IDs in URLs do not create new series.
var httpLabels = []string{"method", "route", "status"}

// knownMethods keeps arbitrary request methods out of the method label.
var knownMethods = map[string]bool{http.MethodGet: true, http.MethodHead: true, http.MethodPost: true, http.MethodPut: true,
	http.MethodPatch: true, http.MethodDelete: true, http.MethodOptions: true}

// Middleware records every request that reaches the API router, including
// 404s and requests rejected before an operation runs.
func (m *Monitor) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		captured := httpsnoop.CaptureMetrics(next, response, request)
		route := "unmatched"
		if routing := chi.RouteContext(request.Context()); routing != nil && routing.RoutePattern() != "" {
			route = routing.RoutePattern()
		}
		method := request.Method
		if !knownMethods[method] {
			method = "OTHER"
		}
		labels := []string{method, route, strconv.Itoa(captured.Code)}
		m.httpTotal.WithLabelValues(labels...).Inc()
		m.httpDuration.WithLabelValues(labels...).Observe(captured.Duration.Seconds())
		m.httpSize.WithLabelValues(labels...).Observe(float64(captured.Written))
	})
}

func (m *Monitor) observe(ctx huma.Context, next func(huma.Context)) {
	started := time.Now()
	next(ctx)
	status := ctx.Status()
	if status == 0 {
		status = http.StatusOK
	}
	m.requests.WithLabelValues(ctx.Operation().OperationID, strconv.Itoa(status)).Observe(time.Since(started).Seconds())
}

func (m *Monitor) Sample(ctx context.Context, dependencies map[string]func(context.Context) error, outbox *sql.DB) {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		var group sync.WaitGroup
		for name, probe := range dependencies {
			group.Go(func() {
				sampleCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
				defer cancel()
				value := 1.0
				if probe(sampleCtx) != nil {
					value = 0
				}
				m.dependency.WithLabelValues(name).Set(value)
			})
		}
		if outbox != nil {
			group.Go(func() { m.sampleOutbox(ctx, outbox) })
		}
		group.Wait()
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (m *Monitor) sampleOutbox(ctx context.Context, db *sql.DB) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	var pending int64
	var oldestMicroseconds float64
	err := db.QueryRowContext(ctx, `SELECT COUNT(*),
        COALESCE(GREATEST(0, TIMESTAMPDIFF(MICROSECOND, MIN(enqueued_at), UTC_TIMESTAMP(6))), 0)
        FROM realtime_outbox`).Scan(&pending, &oldestMicroseconds)
	if err != nil {
		m.outboxSample.Set(0)
		return
	}
	m.pending.Set(float64(pending))
	m.oldest.Set(oldestMicroseconds / 1e6)
	m.outboxSample.Set(1)
}

// RealtimeSource exposes broker counters for metrics.
type RealtimeSource interface {
	ConnectionsBy() map[string]int
	Stats() realtime.Stats
}

// maxTenantSeries bounds per-tenant series; smaller tenants share "other".
const maxTenantSeries = 100

// WatchRealtime registers rate-limit and disconnect counters and, while
// tenantLabels reports true, connections per tenant on this replica.
func (m *Monitor) WatchRealtime(source RealtimeSource, tenantLabels func() bool) {
	m.registry.MustRegister(realtimeCollector{source: source, tenantLabels: tenantLabels})
}

type realtimeCollector struct {
	source       RealtimeSource
	tenantLabels func() bool
}

var (
	limitedDesc = prometheus.NewDesc("im_websocket_limited_total",
		"Realtime handshakes, connections, and commands refused by limits on this replica.", nil, nil)
	disconnectDesc = prometheus.NewDesc("im_websocket_disconnects_total",
		"Realtime disconnects on this replica by protocol code.", []string{"code"}, nil)
	tenantDesc = prometheus.NewDesc("im_websocket_tenant_connections",
		"Realtime connections on this replica by tenant ID; tenants beyond the largest 100 are summed as other.", []string{"tenant"}, nil)
)

func (c realtimeCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- limitedDesc
	ch <- disconnectDesc
	ch <- tenantDesc
}

func (c realtimeCollector) Collect(ch chan<- prometheus.Metric) {
	stats := c.source.Stats()
	ch <- prometheus.MustNewConstMetric(limitedDesc, prometheus.CounterValue, float64(stats.Limited))
	for code, count := range stats.Disconnects {
		ch <- prometheus.MustNewConstMetric(disconnectDesc, prometheus.CounterValue, float64(count), strconv.FormatUint(uint64(code), 10))
	}
	if c.tenantLabels == nil || !c.tenantLabels() {
		return
	}
	groups := c.source.ConnectionsBy()
	tenants := make([]string, 0, len(groups))
	for tenant := range groups {
		tenants = append(tenants, tenant)
	}
	sort.Slice(tenants, func(i, j int) bool {
		return groups[tenants[i]] > groups[tenants[j]] || groups[tenants[i]] == groups[tenants[j]] && tenants[i] < tenants[j]
	})
	other := 0
	for i, tenant := range tenants {
		if i >= maxTenantSeries {
			other += groups[tenant]
			continue
		}
		ch <- prometheus.MustNewConstMetric(tenantDesc, prometheus.GaugeValue, float64(groups[tenant]), tenant)
	}
	if other > 0 {
		ch <- prometheus.MustNewConstMetric(tenantDesc, prometheus.GaugeValue, float64(other), "other")
	}
}

// WatchArchive registers the archive and retention counters of this replica.
func (m *Monitor) WatchArchive(stats func() support.ArchiveStats) {
	m.registry.MustRegister(archiveCollector{stats: stats})
}

type archiveCollector struct{ stats func() support.ArchiveStats }

var (
	archiveDesc = prometheus.NewDesc("im_archive_conversations_total",
		"Conversations this replica moved to the archive, by result.", []string{"result"}, nil)
	archiveBacklogDesc = prometheus.NewDesc("im_archive_backlog",
		"Closed conversations past the hot window that are not archived yet, capped at 100000; sampled by the replica holding the archive lock.", nil, nil)
	archiveReadDesc = prometheus.NewDesc("im_archive_reads_total",
		"Reads of archived conversations on this replica, by cache result.", []string{"result"}, nil)
	retentionDesc = prometheus.NewDesc("im_retention_deleted_total",
		"Conversations and stored objects this replica deleted after the retention period.", []string{"kind"}, nil)
)

func (c archiveCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- archiveDesc
	ch <- archiveBacklogDesc
	ch <- archiveReadDesc
	ch <- retentionDesc
}

func (c archiveCollector) Collect(ch chan<- prometheus.Metric) {
	stats := c.stats()
	counter := func(desc *prometheus.Desc, value int64, label string) {
		ch <- prometheus.MustNewConstMetric(desc, prometheus.CounterValue, float64(value), label)
	}
	counter(archiveDesc, stats.Archived, "archived")
	counter(archiveDesc, stats.Failed, "failed")
	counter(archiveReadDesc, stats.ReadHits, "hit")
	counter(archiveReadDesc, stats.ReadMisses, "miss")
	counter(archiveReadDesc, stats.ReadErrors, "error")
	counter(retentionDesc, stats.PurgedConversations, "conversation")
	counter(retentionDesc, stats.PurgedObjects, "object")
	if stats.Backlog >= 0 {
		ch <- prometheus.MustNewConstMetric(archiveBacklogDesc, prometheus.GaugeValue, float64(stats.Backlog))
	}
}
