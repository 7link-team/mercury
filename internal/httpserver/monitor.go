package httpserver

import (
	"context"
	"database/sql"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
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
