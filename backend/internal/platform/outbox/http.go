package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"

	"aluraya/backend/internal/platform/httpserver"
)

type Authorize func(string) func(http.Handler) http.Handler
type Caller struct{ FacilityID, ActorID string }
type Scope func(context.Context) (Caller, bool)

var idempotencyPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{8,128}$`)

func (s *Service) RegisterRoutes(mux *http.ServeMux, require Authorize, scope Scope) {
	mux.Handle("GET /api/v1/platform/outbox", require("integrations.read")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		caller, ok := scope(r.Context())
		if !ok {
			respond(w, 403, map[string]string{"error": "forbidden"})
			return
		}
		events, err := s.List(r.Context(), caller.FacilityID)
		if err != nil {
			respond(w, 503, map[string]string{"error": "outbox_unavailable", "request_id": httpserver.RequestID(r.Context())})
			return
		}
		respond(w, 200, map[string]any{"events": events, "enabled_handler": NoopKind, "external_delivery_enabled": false})
	})))
	mux.Handle("POST /api/v1/platform/outbox/test", require("integrations.manage")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		caller, ok := scope(r.Context())
		if !ok {
			respond(w, 403, map[string]string{"error": "forbidden"})
			return
		}
		key := r.Header.Get("Idempotency-Key")
		if !idempotencyPattern.MatchString(key) {
			respond(w, 400, map[string]string{"error": "idempotency_key_required"})
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1024)
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(new(struct{})); err != nil {
			respond(w, 400, map[string]string{"error": "empty_json_object_required"})
			return
		}
		if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
			respond(w, 400, map[string]string{"error": "invalid_json"})
			return
		}
		id, err := s.CreateTest(r.Context(), caller.FacilityID, "bootstrap-test:"+key, caller.ActorID)
		if err != nil {
			respond(w, 503, map[string]string{"error": "outbox_unavailable", "request_id": httpserver.RequestID(r.Context())})
			return
		}
		respond(w, 202, map[string]any{"id": id, "kind": NoopKind, "external_delivery_enabled": false})
	})))
}

func respond(w http.ResponseWriter, code int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(value)
}
