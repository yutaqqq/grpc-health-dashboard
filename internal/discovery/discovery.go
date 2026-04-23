package discovery

import "context"

// Service is a gRPC service to monitor.
type Service struct {
	Name      string
	Namespace string
	Address   string // host:port
}

// Discoverer returns the list of services to monitor.
type Discoverer interface {
	Services(ctx context.Context) ([]Service, error)
}

// StaticDiscoverer returns a fixed list of services (for local use).
type StaticDiscoverer struct {
	services []Service
}

// NewStatic creates a Discoverer with a fixed list of services.
func NewStatic(services []Service) *StaticDiscoverer {
	return &StaticDiscoverer{services: services}
}

func (d *StaticDiscoverer) Services(_ context.Context) ([]Service, error) {
	return d.services, nil
}
