package httpserver

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"aluraya/backend/internal/platform/metrics"
)

type Checker func(context.Context) error

type Options struct {
	Version       string
	HealthTimeout time.Duration
	Ready         Checker
	Logger        *slog.Logger
}

type Router struct {
	Mux     *http.ServeMux
	Handler http.Handler
	Metrics http.Handler
}

func New(opts Options) Router {
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	if opts.HealthTimeout <= 0 {
		opts.HealthTimeout = 2 * time.Second
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health/live", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "aluraya-api"})
	})
	check := func(r *http.Request) bool {
		if opts.Ready == nil {
			return false
		}
		ctx, cancel := context.WithTimeout(r.Context(), opts.HealthTimeout)
		defer cancel()
		return opts.Ready(ctx) == nil
	}
	mux.HandleFunc("GET /health/ready", func(w http.ResponseWriter, r *http.Request) {
		status, code := "ready", http.StatusOK
		if !check(r) {
			status, code = "not_ready", http.StatusServiceUnavailable
		}
		writeJSON(w, code, map[string]string{"status": status, "service": "aluraya-api"})
	})
	mux.HandleFunc("GET /api/v1/system/status", func(w http.ResponseWriter, r *http.Request) {
		ready := check(r)
		status, code, dep := "ready", http.StatusOK, "ready"
		if !ready {
			status, code, dep = "not_ready", http.StatusServiceUnavailable, "unavailable"
		}
		writeJSON(w, code, map[string]any{"service": "aluraya-api", "version": opts.Version, "status": status, "dependencies": map[string]string{"database": dep}})
	})
	registry := metrics.New()
	return Router{Mux: mux, Handler: middleware(mux, opts.Logger, registry), Metrics: registry}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

type requestIDKey struct{}

var validRequestID = regexp.MustCompile(`^[A-Za-z0-9_-]{8,64}$`)

func RequestID(ctx context.Context) string { id, _ := ctx.Value(requestIDKey{}).(string); return id }

type responseRecorder struct {
	http.ResponseWriter
	status int
}

func (r *responseRecorder) WriteHeader(code int) {
	if r.status == 0 {
		r.status = code
		r.ResponseWriter.WriteHeader(code)
	}
}
func (r *responseRecorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.WriteHeader(http.StatusOK)
	}
	return r.ResponseWriter.Write(b)
}
func (r *responseRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

func middleware(next http.Handler, log *slog.Logger, registry *metrics.Registry) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-ID")
		if !validRequestID.MatchString(id) {
			var b [16]byte
			if _, err := rand.Read(b[:]); err != nil {
				writeJSON(w, 503, map[string]string{"error": "request_unavailable"})
				return
			}
			id = hex.EncodeToString(b[:])
		}
		w.Header().Set("X-Request-ID", id)
		r = r.WithContext(context.WithValue(r.Context(), requestIDKey{}, id))
		trace, err := newTrace(r.Header)
		if err != nil {
			writeJSON(w, 503, map[string]string{"error": "request_unavailable"})
			return
		}
		w.Header().Set("Traceparent", trace.ParentHeader())
		r = r.WithContext(context.WithValue(r.Context(), traceKey{}, trace))
		rw := &responseRecorder{ResponseWriter: w}
		started := time.Now()
		defer func() {
			panicked := recover() != nil
			abort := false
			if panicked {
				log.Error("request panic", "request_id", id, "trace_id", trace.TraceID, "span_id", trace.SpanID)
				if rw.status == 0 {
					writeJSON(rw, 500, map[string]string{"error": "internal_error", "request_id": id})
				} else {
					abort = true
				}
			}
			status := rw.status
			if status == 0 {
				status = 200
			}
			if panicked {
				status = 500
			}
			route := r.Pattern
			if _, pattern, ok := strings.Cut(route, " "); ok {
				route = pattern
			}
			if route == "" {
				route = "unmatched"
			}
			registry.Observe(r.Method, route, status, time.Since(started))
			// Never log raw URL, query, body, cookies, authorization, or panic value.
			log.Info("request completed", "request_id", id, "trace_id", trace.TraceID, "span_id", trace.SpanID, "parent_span_id", trace.ParentSpanID, "span_kind", "server", "method", r.Method, "route", route, "status", status, "duration_ms", time.Since(started).Milliseconds(), "response_aborted", abort)
			if abort {
				panic(http.ErrAbortHandler)
			}
		}()
		next.ServeHTTP(rw, r)
	})
}
