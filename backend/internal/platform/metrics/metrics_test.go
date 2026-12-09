package metrics

import (
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestConcurrentCountersAndCumulativeHistogram(t *testing.T) {
	r := New()
	var wg sync.WaitGroup
	for i := 0; i < 200; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			code := 200
			if i%4 == 0 {
				code = 503
			}
			r.Observe("GET", "/items/{id}", code, 20*time.Millisecond)
		}(i)
	}
	wg.Wait()
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/metrics", nil))
	body := w.Body.String()
	for _, line := range []string{
		`aluraya_http_requests_total{method="GET",route="/items/{id}",status_class="2xx"} 150`,
		`aluraya_http_errors_total{method="GET",route="/items/{id}",status_class="5xx"} 50`,
		`aluraya_http_request_duration_seconds_bucket{method="GET",route="/items/{id}",le="0.01"} 0`,
		`aluraya_http_request_duration_seconds_bucket{method="GET",route="/items/{id}",le="0.025"} 200`,
		`aluraya_http_request_duration_seconds_bucket{method="GET",route="/items/{id}",le="+Inf"} 200`,
		`aluraya_http_request_duration_seconds_count{method="GET",route="/items/{id}"} 200`,
		`go_goroutines `, `go_memstats_heap_alloc_bytes `, `aluraya_process_uptime_seconds `,
	} {
		if !strings.Contains(body, line) {
			t.Errorf("missing metric: %s", line)
		}
	}
	if !strings.Contains(w.Header().Get("Content-Type"), "version=0.0.4") || w.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal("metrics headers incorrect")
	}
}

func TestUnknownMethodsUseBoundedLabel(t *testing.T) {
	r := New()
	r.Observe("UNEXPECTED_IDENTIFIER", "unmatched", 404, time.Millisecond)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/metrics", nil))
	if strings.Contains(w.Body.String(), "UNEXPECTED_IDENTIFIER") || !strings.Contains(w.Body.String(), `method="OTHER"`) {
		t.Fatal("unbounded HTTP method leaked")
	}
}
