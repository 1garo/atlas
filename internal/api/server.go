package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/1garo/atlas/internal/job"
	"github.com/1garo/atlas/internal/metrics"
	"github.com/1garo/atlas/internal/store"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

type Server struct {
	store           *store.Store
	log             *slog.Logger
	addr            string
	metrics         *metrics.Metrics
	metricsInterval time.Duration
}

func New(st *store.Store, addr string, log *slog.Logger, metricsInterval time.Duration) *Server {
	if log == nil {
		log = slog.Default()
	}
	return &Server{
		store:           st,
		log:             log,
		addr:            addr,
		metrics:         metrics.Default(),
		metricsInterval: metricsInterval,
	}
}

func (s *Server) Run(ctx context.Context) error {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /jobs", s.handleCreateJob)
	mux.HandleFunc("GET /jobs/{id}", s.handleGetJob)
	mux.HandleFunc("GET /healthz", s.handleHealthz)
	mux.HandleFunc("GET /readyz", s.handleReadyz)
	mux.Handle("GET /metrics", promhttp.Handler())

	metrics.StartQueueSampler(ctx, s.log, s.store, s.metrics, s.store.QueueKey(), s.metricsInterval)

	srv := &http.Server{
		Addr:              s.addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		s.log.Info("api listening", "addr", s.addr)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}

func (s *Server) handleCreateJob(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	status := http.StatusCreated
	defer func() {
		s.metrics.ObserveHTTPRequest(r.Method, "/jobs", status, time.Since(start))
	}()

	var req job.CreateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		status = http.StatusBadRequest
		writeJSONError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if err := job.ValidateCreateRequest(req); err != nil {
		status = http.StatusBadRequest
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	created, err := s.store.CreateJob(r.Context(), job.New(req.Type, req.Payload, time.Now()))
	if err != nil {
		status = http.StatusInternalServerError
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleGetJob(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	status := http.StatusOK
	defer func() {
		s.metrics.ObserveHTTPRequest(r.Method, "/jobs/{id}", status, time.Since(start))
	}()

	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		status = http.StatusBadRequest
		writeJSONError(w, http.StatusBadRequest, "id is required")
		return
	}
	found, ok, err := s.store.GetJob(r.Context(), id)
	if err != nil {
		status = http.StatusInternalServerError
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !ok {
		status = http.StatusNotFound
		writeJSONError(w, http.StatusNotFound, "job not found")
		return
	}
	writeJSON(w, http.StatusOK, found)
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	status := http.StatusOK
	defer func() {
		s.metrics.ObserveHTTPRequest(r.Method, "/healthz", status, time.Since(start))
	}()

	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleReadyz(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	status := http.StatusOK
	defer func() {
		s.metrics.ObserveHTTPRequest(r.Method, "/readyz", status, time.Since(start))
	}()

	if err := s.store.Client().Ping(r.Context()).Err(); err != nil {
		status = http.StatusServiceUnavailable
		writeJSONError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("content-type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeJSONError(w http.ResponseWriter, code int, message string) {
	writeJSON(w, code, map[string]string{"error": message})
}
