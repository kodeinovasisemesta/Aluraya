package httpserver

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMetricsUseRegisteredRoutePatternNotPatientPath(t *testing.T) {
	var logs bytes.Buffer
	router := New(Options{Logger: slog.New(slog.NewJSONHandler(&logs, nil))})
	router.Mux.HandleFunc("GET /api/v1/files/{id}", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
	w := httptest.NewRecorder()
	router.Handler.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/files/private-patient-123?diagnosis=private-diagnosis", nil))
	missing := httptest.NewRecorder()
	router.Handler.ServeHTTP(missing, httptest.NewRequest("GET", "/unregistered-private-id", nil))
	metric := httptest.NewRecorder()
	router.Metrics.ServeHTTP(metric, httptest.NewRequest("GET", "/metrics", nil))
	combined := metric.Body.String() + logs.String()
	for _, secret := range []string{"private-patient-123", "private-diagnosis", "unregistered-private-id"} {
		if strings.Contains(combined, secret) {
			t.Fatalf("sensitive path/query leaked: %s", secret)
		}
	}
	if !strings.Contains(metric.Body.String(), `route="/api/v1/files/{id}"`) || !strings.Contains(metric.Body.String(), `route="unmatched"`) {
		t.Fatal("metrics did not use bounded route labels")
	}
	// New intentionally does not mount the registry. Production composition
	// must install it behind the identity permission middleware.
	denied := httptest.NewRecorder()
	router.Handler.ServeHTTP(denied, httptest.NewRequest("GET", "/api/v1/platform/metrics", nil))
	if denied.Code != 404 {
		t.Fatal("metrics was unexpectedly exposed by core router")
	}
}

func TestTraceParentCreatesChildSpanAndStructuredLog(t *testing.T) {
	var logs bytes.Buffer
	router := New(Options{Logger: slog.New(slog.NewJSONHandler(&logs, nil))})
	var trace TraceContext
	router.Mux.HandleFunc("GET /trace", func(w http.ResponseWriter, r *http.Request) {
		var ok bool
		trace, ok = TraceFromContext(r.Context())
		if !ok {
			t.Fatal("trace context missing")
		}
		w.WriteHeader(200)
	})
	req := httptest.NewRequest("GET", "/trace", nil)
	req.Header.Set("traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-ff")
	req.Header.Set("tracestate", "private-vendor=private-value")
	w := httptest.NewRecorder()
	router.Handler.ServeHTTP(w, req)
	if trace.TraceID != "4bf92f3577b34da6a3ce929d0e0e4736" || trace.ParentSpanID != "00f067aa0ba902b7" || trace.SpanID == trace.ParentSpanID || trace.Flags != "01" {
		t.Fatalf("invalid child context: %+v", trace)
	}
	if w.Header().Get("Traceparent") != trace.ParentHeader() {
		t.Fatal("response trace parent mismatch")
	}
	var entry map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(logs.Bytes()), &entry); err != nil {
		t.Fatal(err)
	}
	if entry["trace_id"] != trace.TraceID || entry["span_id"] != trace.SpanID || entry["parent_span_id"] != trace.ParentSpanID || entry["span_kind"] != "server" {
		t.Fatal("structured span fields missing")
	}
	if strings.Contains(logs.String(), "private-value") {
		t.Fatal("opaque trace state leaked")
	}
}

func TestInvalidTraceHeadersAreRestartedWithoutEcho(t *testing.T) {
	for _, value := range []string{
		"private-sensitive-token",
		"00-00000000000000000000000000000000-00f067aa0ba902b7-01",
		"00-4bf92f3577b34da6a3ce929d0e0e4736-0000000000000000-01",
		"00-4BF92F3577B34DA6A3CE929D0E0E4736-00f067aa0ba902b7-01",
	} {
		headers := http.Header{}
		headers.Set("Traceparent", value)
		trace, err := newTrace(headers)
		if err != nil {
			t.Fatal(err)
		}
		if len(trace.TraceID) != 32 || len(trace.SpanID) != 16 || trace.ParentSpanID != "" || trace.Flags != "00" {
			t.Fatal("invalid header was not restarted")
		}
	}
	headers := http.Header{}
	headers.Add("Traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
	headers.Add("Traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
	trace, err := newTrace(headers)
	if err != nil || trace.ParentSpanID != "" {
		t.Fatal("ambiguous multiple trace headers accepted")
	}
}

func TestPanicCountsAsErrorAndPartialResponseAborts(t *testing.T) {
	router := New(Options{Logger: slog.New(slog.NewJSONHandler(io.Discard, nil))})
	router.Mux.HandleFunc("GET /partial", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("partial"))
		panic("private-panic")
	})
	server := httptest.NewServer(router.Handler)
	defer server.Close()
	response, err := server.Client().Get(server.URL + "/partial")
	if err == nil {
		defer response.Body.Close()
		if _, err := io.ReadAll(response.Body); err == nil {
			t.Fatal("panicked response unexpectedly completed")
		}
	}
	w := httptest.NewRecorder()
	router.Metrics.ServeHTTP(w, httptest.NewRequest("GET", "/metrics", nil))
	if !strings.Contains(w.Body.String(), `aluraya_http_errors_total{method="GET",route="/partial",status_class="5xx"} 1`) {
		t.Fatal("panic was not counted as error")
	}
}
