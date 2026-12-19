package mpi

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/httpserver"
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
)

func (s *Service) RegisterRoutes(mux *http.ServeMux, access identityapi.Access) {
	add := func(method, path, permission string, h http.HandlerFunc) {
		mux.Handle(method+" /api/v1/mpi/"+path, access.Require(permission)(h))
	}
	add("POST", "patients", "mpi.write", s.createHTTP)
	add("POST", "patients/search", "mpi.read", s.searchHTTP)
	add("POST", "patients/matches", "mpi.read", s.matchesHTTP)
	add("POST", "patients/resolve", "mpi.read", s.resolveHTTP)
	add("GET", "patients/recent", "mpi.read", s.recentHTTP)
	add("GET", "patients/{id}", "mpi.read", s.getHTTP)
	add("POST", "patients/{id}/prints", "mpi.read", s.printLabelHTTP)
	add("GET", "patients/{id}/ihs", "mpi.read", s.ihsStatusHTTP)
	add("POST", "patients/{id}/ihs", "mpi.write", s.ihsLookupHTTP)
	add("POST", "patients/{id}/corrections", "mpi.write", s.proposeHTTP)
	add("GET", "patients/{id}/corrections", "mpi.read", s.correctionsHTTP)
	add("GET", "corrections", "mpi.read", s.correctionsHTTP)
	add("GET", "corrections/{id}", "mpi.read", s.correctionHTTP)
	add("POST", "corrections/{id}/approve", "mpi.review", func(w http.ResponseWriter, r *http.Request) { s.reviewHTTP(w, r, true) })
	add("POST", "corrections/{id}/reject", "mpi.review", func(w http.ResponseWriter, r *http.Request) { s.reviewHTTP(w, r, false) })
	add("GET", "patients/{id}/snapshots", "mpi.read", s.snapshotsHTTP)
	s.RegisterMergeRoutes(mux, access)
}
func mpiRespond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func mpiFailure(w http.ResponseWriter, err error) {
	var p *mpiProblem
	if errors.As(err, &p) {
		body := map[string]string{"code": p.Code, "message": p.Message}
		if p.Field != "" {
			body["field"] = p.Field
		}
		mpiRespond(w, p.Status, map[string]any{"error": body})
		return
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		mpiRespond(w, 404, map[string]any{"error": map[string]string{"code": "MPI_NOT_FOUND", "message": "Identitas tidak ditemukan pada fasilitas ini."}})
		return
	}
	var state interface{ SQLState() string }
	if errors.As(err, &state) && (state.SQLState() == "23505" || state.SQLState() == "23503" || state.SQLState() == "23514") {
		mpiRespond(w, 409, map[string]any{"error": map[string]string{"code": "MPI_CONSTRAINT", "message": "Identifier telah diklaim atau referensi identitas tidak sesuai. Tinjau kandidat dan data terbaru."}})
		return
	}
	mpiRespond(w, 503, map[string]any{"error": map[string]string{"code": "MPI_UNAVAILABLE", "message": "Layanan identitas belum tersedia."}})
}
func mpiDecode(w http.ResponseWriter, r *http.Request, v any) bool {
	media, _, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if e != nil || media != "application/json" {
		mpiFailure(w, &mpiProblem{Status: 415, Code: "JSON_REQUIRED", Message: "Gunakan JSON."})
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || !errors.Is(d.Decode(new(any)), io.EOF) {
		mpiFailure(w, mpiInvalid("Isi permintaan tidak valid."))
		return false
	}
	return true
}
func mpiPrincipal(w http.ResponseWriter, r *http.Request) (identityapi.Principal, bool) {
	p, ok := identityapi.PrincipalFromContext(r.Context())
	if !ok {
		mpiFailure(w, &mpiProblem{Status: 401, Code: "UNAUTHENTICATED", Message: "Silakan masuk."})
	}
	return p, ok
}
func mpiPagination(r *http.Request) (int, int, error) {
	limit, offset := 50, 0
	for key, out := range map[string]*int{"limit": &limit, "offset": &offset} {
		if v := r.URL.Query().Get(key); v != "" {
			n, e := strconv.Atoi(v)
			if e != nil {
				return 0, 0, mpiInvalid("Pagination tidak valid.")
			}
			*out = n
		}
	}
	if limit < 1 || limit > 100 || offset < 0 || offset > 100000 {
		return 0, 0, mpiInvalid("Limit 1–100 dan offset 0–100000.")
	}
	return limit, offset, nil
}
func (s *Service) readAudit(r *http.Request, p identityapi.Principal, action, id string) error {
	return s.writeAudit(r.Context(), s.db, p, action, "patient_identity", id, httpserver.RequestID(r.Context()))
}
func (s *Service) createHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := mpiPrincipal(w, r)
	if !ok {
		return
	}
	var in PatientInput
	if !mpiDecode(w, r, &in) {
		return
	}
	patient, replay, e := s.create(r.Context(), p, in, r.Header.Get("Idempotency-Key"), httpserver.RequestID(r.Context()))
	if e != nil {
		mpiFailure(w, e)
		return
	}
	status := 201
	if replay {
		status = 200
		w.Header().Set("Idempotency-Replayed", "true")
	}
	mpiRespond(w, status, map[string]any{"patient": patient})
}
func (s *Service) getResolved(w http.ResponseWriter, r *http.Request, p identityapi.Principal, id string) {
	var original, canonical Patient
	var chain []string
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var e error
		original, e = s.loadPatient(r.Context(), tx, p.FacilityID, id, false)
		if e != nil {
			return e
		}
		canonical, chain, e = s.resolveCanonical(r.Context(), tx, p.FacilityID, id)
		if e != nil {
			return e
		}
		return s.writeAudit(r.Context(), tx, p, "mpi.patient.read", "patient", id, httpserver.RequestID(r.Context()))
	})
	if e != nil {
		mpiFailure(w, e)
		return
	}
	mpiRespond(w, 200, map[string]any{"patient": original, "canonical_patient": canonical, "redirected": original.ID != canonical.ID, "alias_chain": chain})
}
func (s *Service) getHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := mpiPrincipal(w, r)
	if ok {
		s.getResolved(w, r, p, r.PathValue("id"))
	}
}
func (s *Service) resolveHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := mpiPrincipal(w, r)
	if !ok {
		return
	}
	var in struct {
		MRN       string `json:"mrn"`
		PatientID string `json:"patient_id"`
	}
	if !mpiDecode(w, r, &in) {
		return
	}
	in.MRN = strings.TrimSpace(in.MRN)
	if (in.MRN == "") == (in.PatientID == "") {
		mpiFailure(w, mpiInvalid("Isi salah satu MRN atau patient_id."))
		return
	}
	id := in.PatientID
	if in.MRN != "" {
		if !bounded(in.MRN, 2, 80) {
			mpiFailure(w, mpiInvalid("MRN tidak valid."))
			return
		}
		var row Patient
		if e := s.db.WithContext(r.Context()).Select("id").Where("facility_id=? AND lower(mrn)=lower(?)", p.FacilityID, in.MRN).Take(&row).Error; e != nil {
			mpiFailure(w, e)
			return
		}
		id = row.ID
	}
	s.getResolved(w, r, p, id)
}
func (s *Service) snapshotsHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := mpiPrincipal(w, r)
	if !ok {
		return
	}
	limit, offset, e := mpiPagination(r)
	if e != nil {
		mpiFailure(w, e)
		return
	}
	id := r.PathValue("id")
	if _, e = s.loadPatient(r.Context(), s.db, p.FacilityID, id, false); e != nil {
		mpiFailure(w, e)
		return
	}
	items := []Snapshot{}
	if e = s.db.WithContext(r.Context()).Where("patient_id=? AND facility_id=?", id, p.FacilityID).Order("version DESC").Limit(limit).Offset(offset).Find(&items).Error; e != nil {
		mpiFailure(w, e)
		return
	}
	if e = s.readAudit(r, p, "mpi.snapshots.read", id); e != nil {
		mpiFailure(w, e)
		return
	}
	mpiRespond(w, 200, map[string]any{"items": items, "limit": limit, "offset": offset})
}
