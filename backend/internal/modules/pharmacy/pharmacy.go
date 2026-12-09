// Package pharmacy owns the clinical formulary, not the physical stock ledger.
package pharmacy

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/audit"
	"gorm.io/gorm"
)

type Service struct{ db *gorm.DB }

func New(db *gorm.DB) *Service { return &Service{db: db} }
func (s *Service) RegisterRoutes(mux *http.ServeMux, auth identityapi.Access) {
	s.formularyRoutes(mux, auth)
}

var uuid = regexp.MustCompile(`^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$`)
var code = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/-]{0,63}$`)
var decimal = regexp.MustCompile(`^[0-9]{1,14}(\.[0-9]{1,6})?$`)
var conflict = errors.New("version or lifecycle conflict")
var invalid = errors.New("invalid reference or input")
var selfReview = errors.New("separate reviewer required")

func positiveDecimal(v string) bool {
	if !decimal.MatchString(v) {
		return false
	}
	n, ok := new(big.Rat).SetString(v)
	return ok && n.Sign() > 0
}
func textOK(v string, min, max int) bool {
	return utf8.RuneCountInString(strings.TrimSpace(v)) >= min && utf8.RuneCountInString(v) <= max
}
func pagination(r *http.Request) (int, int, error) {
	limit, offset := 50, 0
	var err error
	if v := r.URL.Query().Get("limit"); v != "" {
		limit, err = strconv.Atoi(v)
		if err != nil {
			return 0, 0, invalid
		}
	}
	if v := r.URL.Query().Get("offset"); v != "" {
		offset, err = strconv.Atoi(v)
		if err != nil {
			return 0, 0, invalid
		}
	}
	if limit < 1 || limit > 100 || offset < 0 || offset > 100000 {
		return 0, 0, invalid
	}
	return limit, offset, nil
}
func object(v json.RawMessage) bool {
	var data map[string]any
	return len(v) <= 8192 && json.Unmarshal(v, &data) == nil && data != nil
}
func respond(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func fail(w http.ResponseWriter, err error) {
	status, msg := 503, "Formularium belum dapat diproses."
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		status, msg = 404, "Data obat tidak ditemukan."
	case errors.Is(err, invalid):
		status, msg = 422, "Data, satuan atau konversi obat tidak valid."
	case errors.Is(err, selfReview):
		status, msg = 403, "Reviewer harus berbeda dari pembuat/editor draft."
	case errors.Is(err, conflict):
		status, msg = 409, "Versi atau status formularium berubah."
	default:
		var state interface{ SQLState() string }
		if errors.As(err, &state) && state.SQLState() == "23505" {
			status, msg = 409, "Kode atau revisi obat sudah digunakan."
		}
	}
	respond(w, status, map[string]any{"error": map[string]string{"message": msg}})
}
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		fail(w, invalid)
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16384)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || d.Decode(new(any)) != io.EOF {
		fail(w, invalid)
		return false
	}
	return true
}
func event(ctx context.Context, tx *gorm.DB, p identityapi.Principal, action, typ, id, request string) error {
	return audit.Record(ctx, tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID, Action: action, ObjectType: typ, ObjectID: id, RequestID: request, Outcome: "success"})
}
