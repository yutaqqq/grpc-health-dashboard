package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	checksTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "grpc_health_checks_total",
		Help: "Total number of gRPC health checks performed.",
	}, []string{"service", "namespace", "probe", "status"})

	latencyHistogram = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "grpc_health_check_latency_ms",
		Help:    "gRPC health check latency in milliseconds.",
		Buckets: []float64{5, 10, 25, 50, 100, 250, 500, 1000, 2500, 5000},
	}, []string{"service", "namespace", "probe"})
)

func RecordCheck(service, namespace, probe, status string, latencyMs float64) {
	checksTotal.WithLabelValues(service, namespace, probe, status).Inc()
	if latencyMs > 0 {
		latencyHistogram.WithLabelValues(service, namespace, probe).Observe(latencyMs)
	}
}
