// Package metrics exposes an in-process Prometheus text registry. It has no
// external telemetry exporter and never uses patient or user IDs as labels.
package metrics

import (
	"fmt"
	"io"
	"net/http"
	"runtime"
	"sort"
	"strconv"
	"sync"
	"time"
)

var buckets = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30}

type key struct{ Method, Route, Class string }
type latency struct {
	Count   uint64
	Sum     float64
	Buckets [12]uint64
}
type Registry struct {
	mu        sync.Mutex
	started   time.Time
	requests  map[key]uint64
	latencies map[key]latency
}

func New() *Registry {
	return &Registry{started: time.Now(), requests: map[key]uint64{}, latencies: map[key]latency{}}
}

func method(value string) string {
	switch value {
	case "GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS":
		return value
	default:
		return "OTHER"
	}
}

// Observe receives only a trusted ServeMux route pattern or the fixed
// "unmatched" value; raw paths and query strings must never be passed here.
func (r *Registry) Observe(httpMethod, route string, status int, duration time.Duration) {
	class := "other"
	if status >= 100 && status <= 599 {
		class = strconv.Itoa(status/100) + "xx"
	}
	requestKey := key{Method: method(httpMethod), Route: route, Class: class}
	latencyKey := key{Method: requestKey.Method, Route: route}
	seconds := max(duration.Seconds(), 0)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.requests[requestKey]++
	h := r.latencies[latencyKey]
	h.Count++
	h.Sum += seconds
	for i, bound := range buckets {
		if seconds <= bound {
			h.Buckets[i]++
		}
	}
	r.latencies[latencyKey] = h
}

func labels(k key, withClass bool) string {
	s := "method=" + strconv.Quote(k.Method) + ",route=" + strconv.Quote(k.Route)
	if withClass {
		s += ",status_class=" + strconv.Quote(k.Class)
	}
	return s
}

func (r *Registry) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	r.write(w)
}

func (r *Registry) write(w io.Writer) {
	r.mu.Lock()
	requests := make(map[key]uint64, len(r.requests))
	histograms := make(map[key]latency, len(r.latencies))
	for k, v := range r.requests {
		requests[k] = v
	}
	for k, v := range r.latencies {
		histograms[k] = v
	}
	r.mu.Unlock()
	requestKeys := make([]key, 0, len(requests))
	for k := range requests {
		requestKeys = append(requestKeys, k)
	}
	latencyKeys := make([]key, 0, len(histograms))
	for k := range histograms {
		latencyKeys = append(latencyKeys, k)
	}
	sort.Slice(requestKeys, func(i, j int) bool { return labels(requestKeys[i], true) < labels(requestKeys[j], true) })
	sort.Slice(latencyKeys, func(i, j int) bool { return labels(latencyKeys[i], false) < labels(latencyKeys[j], false) })
	fmt.Fprintln(w, "# HELP aluraya_http_requests_total Completed HTTP requests by trusted route pattern.")
	fmt.Fprintln(w, "# TYPE aluraya_http_requests_total counter")
	for _, k := range requestKeys {
		fmt.Fprintf(w, "aluraya_http_requests_total{%s} %d\n", labels(k, true), requests[k])
	}
	fmt.Fprintln(w, "# HELP aluraya_http_errors_total Completed HTTP requests with 4xx or 5xx outcomes.")
	fmt.Fprintln(w, "# TYPE aluraya_http_errors_total counter")
	for _, k := range requestKeys {
		if k.Class == "4xx" || k.Class == "5xx" {
			fmt.Fprintf(w, "aluraya_http_errors_total{%s} %d\n", labels(k, true), requests[k])
		}
	}
	fmt.Fprintln(w, "# HELP aluraya_http_request_duration_seconds HTTP handler duration.")
	fmt.Fprintln(w, "# TYPE aluraya_http_request_duration_seconds histogram")
	for _, k := range latencyKeys {
		h := histograms[k]
		base := labels(k, false)
		for i, bound := range buckets {
			fmt.Fprintf(w, "aluraya_http_request_duration_seconds_bucket{%s,le=%q} %d\n", base, strconv.FormatFloat(bound, 'f', -1, 64), h.Buckets[i])
		}
		fmt.Fprintf(w, "aluraya_http_request_duration_seconds_bucket{%s,le=\"+Inf\"} %d\n", base, h.Count)
		fmt.Fprintf(w, "aluraya_http_request_duration_seconds_sum{%s} %s\n", base, strconv.FormatFloat(h.Sum, 'g', -1, 64))
		fmt.Fprintf(w, "aluraya_http_request_duration_seconds_count{%s} %d\n", base, h.Count)
	}
	var memory runtime.MemStats
	runtime.ReadMemStats(&memory)
	fmt.Fprintf(w, "# HELP aluraya_process_uptime_seconds Time since this API process registry started.\n# TYPE aluraya_process_uptime_seconds gauge\naluraya_process_uptime_seconds %.3f\n", time.Since(r.started).Seconds())
	fmt.Fprintf(w, "# HELP go_goroutines Current goroutines.\n# TYPE go_goroutines gauge\ngo_goroutines %d\n", runtime.NumGoroutine())
	fmt.Fprintf(w, "# HELP go_memstats_heap_alloc_bytes Current allocated heap bytes.\n# TYPE go_memstats_heap_alloc_bytes gauge\ngo_memstats_heap_alloc_bytes %d\n", memory.HeapAlloc)
	fmt.Fprintf(w, "# HELP go_gc_cycles_total Completed garbage collection cycles.\n# TYPE go_gc_cycles_total counter\ngo_gc_cycles_total %d\n", memory.NumGC)
}
