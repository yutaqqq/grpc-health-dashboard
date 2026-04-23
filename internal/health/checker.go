package health

import (
	"context"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"

	"github.com/yutaqqq/grpc-health-dashboard/internal/metrics"
)

// ProbeType identifies which Kubernetes probe a health check maps to.
type ProbeType string

const (
	ProbeLiveness  ProbeType = "liveness"
	ProbeReadiness ProbeType = "readiness"
)

// Status mirrors grpc.health.v1.HealthCheckResponse_ServingStatus.
type Status string

const (
	StatusServing    Status = "SERVING"
	StatusNotServing Status = "NOT_SERVING"
	StatusUnknown    Status = "UNKNOWN"
	StatusError      Status = "ERROR"
)

// Result is the outcome of a single health probe.
type Result struct {
	ServiceName string    `json:"service_name"`
	Namespace   string    `json:"namespace"`
	Address     string    `json:"address"`
	Probe       ProbeType `json:"probe"`
	Status      Status    `json:"status"`
	LatencyMs   float64   `json:"latency_ms"`
	Error       string    `json:"error,omitempty"`
	CheckedAt   time.Time `json:"checked_at"`
}

type dialFn func(target string, opts ...grpc.DialOption) (*grpc.ClientConn, error)

// Checker periodically polls gRPC health endpoints and fans out results to subscribers.
type Checker struct {
	interval time.Duration
	dial     dialFn
	mu       sync.RWMutex
	results  map[string][]Result // key: "namespace/name"
	subs     []chan Result
}

// Option configures a Checker.
type Option func(*Checker)

// WithDialer replaces the default gRPC dialer (used in tests).
func WithDialer(fn func(target string, opts ...grpc.DialOption) (*grpc.ClientConn, error)) Option {
	return func(c *Checker) { c.dial = fn }
}

// NewChecker creates a Checker with the given poll interval.
func NewChecker(interval time.Duration, opts ...Option) *Checker {
	c := &Checker{
		interval: interval,
		dial:     grpc.NewClient,
		results:  make(map[string][]Result),
	}
	for _, o := range opts {
		o(c)
	}
	return c
}

// Interval returns the poll interval.
func (c *Checker) Interval() time.Duration { return c.interval }

// Subscribe returns a buffered channel that receives results as they arrive.
// The caller must call Unsubscribe when done.
func (c *Checker) Subscribe() chan Result {
	ch := make(chan Result, 32)
	c.mu.Lock()
	c.subs = append(c.subs, ch)
	c.mu.Unlock()
	return ch
}

// Unsubscribe removes ch from the subscriber list.
func (c *Checker) Unsubscribe(ch chan Result) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i, s := range c.subs {
		if s == ch {
			c.subs = append(c.subs[:i], c.subs[i+1:]...)
			return
		}
	}
}

// Latest returns the most recent result for each (service, probe) pair.
func (c *Checker) Latest() []Result {
	c.mu.RLock()
	defer c.mu.RUnlock()
	var all []Result
	for _, rs := range c.results {
		all = append(all, rs...)
	}
	return all
}

// Check runs liveness and readiness probes for the given service address.
func (c *Checker) Check(ctx context.Context, addr, svcName, namespace string) {
	for _, probe := range []ProbeType{ProbeLiveness, ProbeReadiness} {
		r := c.checkProbe(ctx, addr, svcName, namespace, probe)
		c.storeAndPublish(namespace, svcName, probe, r)
	}
}

func (c *Checker) storeAndPublish(namespace, svcName string, probe ProbeType, r Result) {
	key := namespace + "/" + svcName
	c.mu.Lock()
	updated := []Result{r}
	for _, existing := range c.results[key] {
		if existing.Probe != probe {
			updated = append(updated, existing)
		}
	}
	c.results[key] = updated
	subs := append([]chan Result(nil), c.subs...)
	c.mu.Unlock()

	for _, ch := range subs {
		select {
		case ch <- r:
		default:
		}
	}
}

func (c *Checker) checkProbe(ctx context.Context, addr, svcName, namespace string, probe ProbeType) Result {
	r := Result{
		ServiceName: svcName,
		Namespace:   namespace,
		Address:     addr,
		Probe:       probe,
		CheckedAt:   time.Now(),
	}

	conn, err := c.dial(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		r.Status = StatusError
		r.Error = err.Error()
		metrics.RecordCheck(svcName, namespace, string(probe), "error", 0)
		return r
	}
	defer conn.Close()

	checkCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	start := time.Now()
	client := healthpb.NewHealthClient(conn)
	resp, err := client.Check(checkCtx, &healthpb.HealthCheckRequest{
		Service: serviceNameForProbe(probe),
	})
	r.LatencyMs = float64(time.Since(start).Milliseconds())

	if err != nil {
		r.Status = StatusError
		r.Error = err.Error()
		metrics.RecordCheck(svcName, namespace, string(probe), "error", r.LatencyMs)
		return r
	}

	switch resp.Status {
	case healthpb.HealthCheckResponse_SERVING:
		r.Status = StatusServing
	case healthpb.HealthCheckResponse_NOT_SERVING:
		r.Status = StatusNotServing
	default:
		r.Status = StatusUnknown
	}
	metrics.RecordCheck(svcName, namespace, string(probe), string(r.Status), r.LatencyMs)
	return r
}

func serviceNameForProbe(p ProbeType) string {
	if p == ProbeReadiness {
		return "readiness"
	}
	return ""
}
