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
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"sevenlink.im/internal/realtime"
)

type Monitor struct {
	registry     *prometheus.Registry
	requests     *prometheus.HistogramVec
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
	m.registry.MustRegister(m.requests, m.dependency, collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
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
	return promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{MaxRequestsInFlight: 2, Timeout: 5 * time.Second})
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
