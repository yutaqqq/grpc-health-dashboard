package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/yutaqqq/grpc-health-dashboard/internal/discovery"
	"github.com/yutaqqq/grpc-health-dashboard/internal/health"
	"github.com/yutaqqq/grpc-health-dashboard/internal/server"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP server address")
	kubeconfig := flag.String("kubeconfig", "", "path to kubeconfig (empty = in-cluster)")
	namespace := flag.String("namespace", "", "Kubernetes namespace to watch (empty = all)")
	interval := flag.Duration("interval", 10*time.Second, "health check interval")
	static := flag.String("services", "", "static service list: name:namespace:host:port,...  (skips k8s discovery)")
	flag.Parse()

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	var disc discovery.Discoverer
	if *static != "" {
		svcs, err := parseStaticServices(*static)
		if err != nil {
			log.Fatalf("parse -services: %v", err)
		}
		disc = discovery.NewStatic(svcs)
	} else {
		d, err := discovery.New(*kubeconfig, *namespace)
		if err != nil {
			log.Fatalf("discovery init: %v", err)
		}
		disc = d
	}

	checker := health.NewChecker(*interval)
	srv := server.New(*addr, disc, checker)

	if err := srv.Run(ctx); err != nil {
		log.Fatalf("server: %v", err)
	}
}

// parseStaticServices parses "name:namespace:host:port,..." into a slice of Services.
// SplitN(..., 3) correctly handles host:port as the third field.
func parseStaticServices(s string) ([]discovery.Service, error) {
	var svcs []discovery.Service
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		fields := strings.SplitN(part, ":", 3)
		if len(fields) != 3 {
			return nil, fmt.Errorf("invalid service spec %q: expected name:namespace:host:port", part)
		}
		svcs = append(svcs, discovery.Service{
			Name:      fields[0],
			Namespace: fields[1],
			Address:   fields[2],
		})
	}
	return svcs, nil
}
