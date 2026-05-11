package metrics

import (
	"context"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

const (
	httpRequestsName        = "atlas_http_requests_total"
	httpRequestDurationName = "atlas_http_request_duration_seconds"
	jobEventsName           = "atlas_job_events_total"
	jobDurationName         = "atlas_job_processing_duration_seconds"
	queueDepthName          = "atlas_queue_depth"
	redisUpName             = "atlas_redis_up"
)

type Metrics struct {
	httpRequests       *prometheus.CounterVec
	httpRequestLatency *prometheus.HistogramVec
	jobEvents          *prometheus.CounterVec
	jobProcessing      *prometheus.HistogramVec
	queueDepth         *prometheus.GaugeVec
	redisUp            prometheus.Gauge
}

var (
	defaultMetrics *Metrics
	defaultOnce    sync.Once
)

// Default returns the process-wide Prometheus collector set.
func Default() *Metrics {
	defaultOnce.Do(func() {
		defaultMetrics = New(prometheus.DefaultRegisterer)
	})
	return defaultMetrics
}

// New builds and registers the Atlas collectors.
func New(reg prometheus.Registerer) *Metrics {
	m := &Metrics{
		httpRequests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: httpRequestsName,
			Help: "Total HTTP requests handled by Atlas.",
		}, []string{"method", "route", "status"}),
		httpRequestLatency: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    httpRequestDurationName,
			Help:    "HTTP request duration in seconds.",
			Buckets: prometheus.DefBuckets,
		}, []string{"method", "route", "status"}),
		jobEvents: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: jobEventsName,
			Help: "Total job lifecycle events handled by Atlas.",
		}, []string{"event", "type"}),
		jobProcessing: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    jobDurationName,
			Help:    "Duration of job processing in seconds.",
			Buckets: []float64{0.01, 0.05, 0.1, 0.25, 0.5, 1, 2, 5, 10},
		}, []string{"result", "type"}),
		queueDepth: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: queueDepthName,
			Help: "Current Redis-backed queue depths.",
		}, []string{"queue", "kind"}),
		redisUp: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: redisUpName,
			Help: "Whether Redis is reachable during the last health sample.",
		}),
	}

	if reg != nil {
		reg.MustRegister(
			m.httpRequests,
			m.httpRequestLatency,
			m.jobEvents,
			m.jobProcessing,
			m.queueDepth,
			m.redisUp,
		)
	}

	return m
}

func (m *Metrics) ObserveHTTPRequest(method, route string, status int, duration time.Duration) {
	statusLabel := strconv.Itoa(status)
	m.httpRequests.WithLabelValues(method, route, statusLabel).Inc()
	m.httpRequestLatency.WithLabelValues(method, route, statusLabel).Observe(duration.Seconds())
}

func (m *Metrics) ObserveJobEvent(event, jobType string) {
	m.jobEvents.WithLabelValues(event, jobType).Inc()
}

func (m *Metrics) ObserveJobProcessing(result, jobType string, duration time.Duration) {
	m.jobProcessing.WithLabelValues(result, jobType).Observe(duration.Seconds())
}

func (m *Metrics) SetQueueDepth(queue, kind string, depth int64) {
	m.queueDepth.WithLabelValues(queue, kind).Set(float64(depth))
}

func (m *Metrics) SetRedisUp(up bool) {
	if up {
		m.redisUp.Set(1)
		return
	}
	m.redisUp.Set(0)
}

func StartQueueSampler(ctx context.Context, log *slog.Logger, queue QueueDepthProvider, metrics *Metrics, queueName string, interval time.Duration) {
	if metrics == nil || queue == nil || interval <= 0 {
		return
	}
	sample := func() {
		stats := []struct {
			kind  string
			depth func(context.Context) (int64, error)
		}{
			{kind: "queued", depth: queue.QueueDepth},
			{kind: "processing", depth: queue.ProcessingDepth},
			{kind: "delayed", depth: queue.DelayedDepth},
			{kind: "dlq", depth: queue.DLQDepth},
		}

		for _, stat := range stats {
			depth, err := stat.depth(ctx)
			if err != nil {
				metrics.SetRedisUp(false)
				if log != nil {
					log.Warn("queue metrics sample failed", "queue", queueName, "kind", stat.kind, "err", err)
				}
				return
			}
			metrics.SetQueueDepth(queueName, stat.kind, depth)
		}

		metrics.SetRedisUp(true)
	}

	sample()

	ticker := time.NewTicker(interval)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				sample()
			}
		}
	}()
}

type QueueDepthProvider interface {
	QueueDepth(context.Context) (int64, error)
	ProcessingDepth(context.Context) (int64, error)
	DelayedDepth(context.Context) (int64, error)
	DLQDepth(context.Context) (int64, error)
}
