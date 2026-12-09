package httpserver

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestLivenessIndependentFromDatabase(t *testing.T) {
	called := false
	router := New(Options{Ready: func(context.Context) error { called = true; return errors.New("credential-secret") }})
	w := httptest.NewRecorder()
	router.Handler.ServeHTTP(w, httptest.NewRequest("GET", "/health/live", nil))
	if w.Code != 200 || called {
		t.Fatalf("liveness code=%d checker called=%v", w.Code, called)
	}
}
func TestReadinessAndStatusHideInternalFailure(t *testing.T) {
	for _, path := range []string{"/health/ready", "/api/v1/system/status"} {
		router := New(Options{Version: "test", Ready: func(context.Context) error { return errors.New("postgres://user:secret@db") }})
		w := httptest.NewRecorder()
		router.Handler.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 503 || strings.Contains(w.Body.String(), "secret") {
			t.Fatalf("unsafe readiness response: %s", w.Body.String())
		}
		if w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("health cache must be disabled")
		}
	}
}
func TestReadinessHasDeadline(t *testing.T) {
	observed := false
	router := New(Options{HealthTimeout: time.Second, Ready: func(ctx context.Context) error { _, observed = ctx.Deadline(); return nil }})
	w := httptest.NewRecorder()
	router.Handler.ServeHTTP(w, httptest.NewRequest("GET", "/health/ready", nil))
	if w.Code != 200 || !observed {
		t.Fatal("checker must have deadline")
	}
}
func TestRequestIDAndLogsDoNotRecordQuery(t *testing.T) {
	var logs bytes.Buffer
	router := New(Options{Logger: slog.New(slog.NewJSONHandler(&logs, nil))})
	req := httptest.NewRequest("GET", "/health/live?patient=secret-data", nil)
	req.Header.Set("X-Request-ID", "safe-id-123")
	w := httptest.NewRecorder()
	router.Handler.ServeHTTP(w, req)
	if w.Header().Get("X-Request-ID") != "safe-id-123" {
		t.Fatal("request ID missing")
	}
	if strings.Contains(logs.String(), "secret-data") {
		t.Fatal("query leaked into log")
	}
}
func TestPanicRecoveryDoesNotExposePanicValue(t *testing.T) {
	router := New(Options{})
	router.Mux.HandleFunc("GET /panic", func(http.ResponseWriter, *http.Request) { panic("patient-secret") })
	w := httptest.NewRecorder()
	router.Handler.ServeHTTP(w, httptest.NewRequest("GET", "/panic", nil))
	if w.Code != 500 || strings.Contains(w.Body.String(), "patient-secret") {
		t.Fatal("unsafe panic handling")
	}
}
