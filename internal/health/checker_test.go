package health

import (
	"context"
	"net"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	grpchealth "google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/test/bufconn"
)

func newBufconnDialer(t *testing.T, serving bool) (dialFn, func()) {
	t.Helper()
	lis := bufconn.Listen(1 << 20)
	srv := grpc.NewServer()
	hsvc := grpchealth.NewServer()
	status := healthpb.HealthCheckResponse_SERVING
	if !serving {
		status = healthpb.HealthCheckResponse_NOT_SERVING
	}
	hsvc.SetServingStatus("", status)
	hsvc.SetServingStatus("readiness", status)
	healthpb.RegisterHealthServer(srv, hsvc)
	go func() { _ = srv.Serve(lis) }()

	fn := func(target string, opts ...grpc.DialOption) (*grpc.ClientConn, error) {
		opts = append(opts, grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return lis.DialContext(ctx)
		}))
		return grpc.NewClient(target, opts...)
	}
	return fn, func() { srv.Stop(); _ = lis.Close() }
}

func TestChecker_Serving(t *testing.T) {
	dial, cleanup := newBufconnDialer(t, true)
	defer cleanup()

	c := NewChecker(time.Second, WithDialer(dial))
	c.Check(context.Background(), "passthrough:///bufnet", "my-service", "default")

	results := c.Latest()
	if len(results) != 2 {
		t.Fatalf("expected 2 results (liveness+readiness), got %d", len(results))
	}
	for _, r := range results {
		if r.Status != StatusServing {
			t.Errorf("probe %s: want SERVING, got %s (error: %s)", r.Probe, r.Status, r.Error)
		}
	}
}

func TestChecker_NotServing(t *testing.T) {
	dial, cleanup := newBufconnDialer(t, false)
	defer cleanup()

	c := NewChecker(time.Second, WithDialer(dial))
	c.Check(context.Background(), "passthrough:///bufnet", "my-service", "default")

	results := c.Latest()
	if len(results) != 2 {
		t.Fatalf("expected 2 results, got %d", len(results))
	}
	for _, r := range results {
		if r.Status != StatusNotServing {
			t.Errorf("probe %s: want NOT_SERVING, got %s", r.Probe, r.Status)
		}
	}
}

func TestChecker_Subscribe(t *testing.T) {
	dial, cleanup := newBufconnDialer(t, true)
	defer cleanup()

	c := NewChecker(time.Second, WithDialer(dial))
	ch := c.Subscribe()
	defer c.Unsubscribe(ch)

	c.Check(context.Background(), "passthrough:///bufnet", "svc", "ns")

	received := 0
	timeout := time.After(2 * time.Second)
	for received < 2 {
		select {
		case <-ch:
			received++
		case <-timeout:
			t.Fatalf("timeout waiting for results, got %d/2", received)
		}
	}
}

func TestChecker_LatestOverwrites(t *testing.T) {
	dial, cleanup := newBufconnDialer(t, true)
	defer cleanup()

	c := NewChecker(time.Second, WithDialer(dial))
	c.Check(context.Background(), "passthrough:///bufnet", "svc", "ns")
	c.Check(context.Background(), "passthrough:///bufnet", "svc", "ns")

	results := c.Latest()
	if len(results) != 2 {
		t.Errorf("expected 2 results after double check, got %d", len(results))
	}
}

func TestChecker_MultipleServices(t *testing.T) {
	dial, cleanup := newBufconnDialer(t, true)
	defer cleanup()

	c := NewChecker(time.Second, WithDialer(dial))
	c.Check(context.Background(), "passthrough:///bufnet", "svc-a", "ns")
	c.Check(context.Background(), "passthrough:///bufnet", "svc-b", "ns")

	results := c.Latest()
	if len(results) != 4 {
		t.Errorf("expected 4 results (2 per service), got %d", len(results))
	}
}

func TestChecker_Unreachable(t *testing.T) {
	badDial := func(target string, opts ...grpc.DialOption) (*grpc.ClientConn, error) {
		opts = append(opts, grpc.WithTransportCredentials(insecure.NewCredentials()))
		return grpc.NewClient(target, opts...)
	}

	c := NewChecker(time.Second, WithDialer(badDial))
	c.Check(context.Background(), "passthrough:///127.0.0.1:1", "dead-svc", "default")

	results := c.Latest()
	if len(results) != 2 {
		t.Fatalf("expected 2 results, got %d", len(results))
	}
	for _, r := range results {
		if r.Status != StatusError {
			t.Errorf("probe %s: want ERROR, got %s", r.Probe, r.Status)
		}
	}
}
