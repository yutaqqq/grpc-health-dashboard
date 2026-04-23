package server

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/yutaqqq/grpc-health-dashboard/internal/discovery"
	"github.com/yutaqqq/grpc-health-dashboard/internal/health"
)

//go:embed web/index.html
var indexHTML []byte

// Server is the HTTP server for the dashboard.
type Server struct {
	addr    string
	disc    discovery.Discoverer
	checker *health.Checker
}

// New creates a Server.
func New(addr string, disc discovery.Discoverer, checker *health.Checker) *Server {
	return &Server{addr: addr, disc: disc, checker: checker}
}

// Run starts the HTTP server and background health polling. It blocks until ctx is cancelled.
func (s *Server) Run(ctx context.Context) error {
	go s.poll(ctx)

	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleIndex)
	mux.HandleFunc("/api/services", s.handleServices)
	mux.HandleFunc("/api/stream", s.handleSSE)
	mux.Handle("/metrics", promhttp.Handler())

	srv := &http.Server{
		Addr:        s.addr,
		Handler:     mux,
		ReadTimeout: 10 * time.Second,
	}

	go func() {
		<-ctx.Done()
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
	}()

	log.Printf("dashboard listening on %s", s.addr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

func (s *Server) poll(ctx context.Context) {
	s.runChecks(ctx)
	ticker := time.NewTicker(s.checker.Interval())
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.runChecks(ctx)
		}
	}
}

func (s *Server) runChecks(ctx context.Context) {
	services, err := s.disc.Services(ctx)
	if err != nil {
		log.Printf("discovery error: %v", err)
		return
	}
	for _, svc := range services {
		svc := svc
		go s.checker.Check(ctx, svc.Address, svc.Name, svc.Namespace)
	}
}

func (s *Server) handleIndex(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if _, err := w.Write(indexHTML); err != nil {
		log.Printf("write index: %v", err)
	}
}

func (s *Server) handleServices(w http.ResponseWriter, _ *http.Request) {
	results := s.checker.Latest()
	if results == nil {
		results = []health.Result{}
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(results); err != nil {
		log.Printf("encode services: %v", err)
	}
}

func (s *Server) handleSSE(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "SSE not supported", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("Access-Control-Allow-Origin", "*")

	ch := s.checker.Subscribe()
	defer s.checker.Unsubscribe(ch)

	// Send current state immediately on connect.
	for _, result := range s.checker.Latest() {
		data, err := json.Marshal(result)
		if err != nil {
			continue
		}
		if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil {
			return
		}
	}
	flusher.Flush()

	for {
		select {
		case <-r.Context().Done():
			return
		case result := <-ch:
			data, err := json.Marshal(result)
			if err != nil {
				continue
			}
			if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}
