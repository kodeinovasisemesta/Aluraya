package diagnostics

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	mpiapi "aluraya/backend/internal/modules/mpi/api"
	"aluraya/backend/internal/platform/httpserver"
	"context"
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
	for _, kind := range []string{"profiles", "worklist", "cases", "references"} {
		mux.Handle("GET /api/v1/diagnostics/"+kind, access.Require("scope.read")(diagGate("read", s.listHTTP(kind))))
	}
	mux.Handle("GET /api/v1/diagnostics/case-counts", access.Require("scope.read")(diagGate("read", s.caseCountsHTTP())))
	for _, suffix := range []string{"", "/context", "/label", "/viewer", "/equipment"} {
		mux.Handle("GET /api/v1/diagnostics/cases/{id}"+suffix, access.Require("scope.read")(diagGate("read", s.caseHTTP(suffix))))
	}
	mux.Handle("GET /api/v1/diagnostics/specimens/{id}/label", access.Require("scope.read")(diagGate("read", s.specimenLabelHTTP())))
	for _, path := range []string{"profiles", "profiles/{id}/submit", "cases", "cases/{id}/cancel", "cases/{id}/specimens", "specimens/{id}/receive", "specimens/{id}/reject", "specimens/{id}/recollect", "cases/{id}/schedule", "cases/{id}/start", "cases/{id}/perform", "cases/{id}/study", "cases/{id}/results", "cases/{id}/communications", "cases/{id}/escalate"} {
		mux.Handle("POST /api/v1/diagnostics/"+path, access.Require("scope.read")(diagGate("write", s.mutateHTTP(path))))
	}
	for _, path := range []string{"profiles/{id}/approve", "cases/{id}/resolve-mismatch", "results/{id}/validate", "results/{id}/release"} {
		mux.Handle("POST /api/v1/diagnostics/"+path, access.Require("scope.read")(diagGate("review", s.mutateHTTP(path))))
	}
	mux.Handle("POST /api/v1/diagnostics/results/{id}/prints", access.Require("scope.read")(diagGate("read", s.printResultHTTP())))
	mux.Handle("PATCH /api/v1/diagnostics/results/{id}", access.Require("scope.read")(diagGate("write", s.mutateHTTP("results/{id}/patch"))))
}
func respond(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func failure(w http.ResponseWriter, e error) {
	var p *problem
	if errors.As(e, &p) {
		respond(w, p.Status, map[string]any{"error": map[string]string{"code": p.Code, "message": p.Message}})
		return
	}
	if errors.Is(e, gorm.ErrRecordNotFound) {
		respond(w, 404, map[string]any{"error": map[string]string{"code": "DIAGNOSTICS_NOT_FOUND", "message": "Objek penunjang tidak ditemukan pada fasilitas ini."}})
		return
	}
	var state interface{ SQLState() string }
	if errors.As(e, &state) && (state.SQLState() == "23505" || state.SQLState() == "23503" || state.SQLState() == "23514") {
		respond(w, 409, map[string]any{"error": map[string]string{"code": "DIAGNOSTICS_CONSTRAINT", "message": "Sumber, versi atau referensi penunjang tidak sesuai."}})
		return
	}
	respond(w, 503, map[string]any{"error": map[string]string{"code": "DIAGNOSTICS_UNAVAILABLE", "message": "Layanan penunjang atau dependensi belum tersedia; transaksi tidak diselesaikan."}})
}
func decodeBody(w http.ResponseWriter, r *http.Request, v any) bool {
	media, _, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if e != nil || media != "application/json" {
		failure(w, &problem{415, "JSON_REQUIRED", "Gunakan JSON."})
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 128<<10)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || !errors.Is(d.Decode(new(any)), io.EOF) {
		failure(w, invalid("Isi JSON tidak valid atau memiliki field yang tidak didukung."))
		return false
	}
	return true
}
func principal(w http.ResponseWriter, r *http.Request) (identityapi.Principal, bool) {
	p, ok := identityapi.PrincipalFromContext(r.Context())
	if !ok {
		failure(w, &problem{401, "UNAUTHENTICATED", "Silakan masuk."})
	}
	return p, ok
}
func pagination(r *http.Request) (int, int, error) {
	limit, offset := 50, 0
	for k, ptr := range map[string]*int{"limit": &limit, "offset": &offset} {
		if v := r.URL.Query().Get(k); v != "" {
			n, e := strconv.Atoi(v)
			if e != nil {
				return 0, 0, invalid("Pagination tidak valid.")
			}
			*ptr = n
		}
	}
	if limit < 1 || limit > 100 || offset < 0 || offset > 100000 {
		return 0, 0, invalid("Limit1–100 dan offset0–100000.")
	}
	return limit, offset, nil
}
func (s *Service) guardObject(ctx context.Context, tx *gorm.DB, p identityapi.Principal, kind, id string, in *ContextInput) error {
	caseID := id
	if kind == "specimen" {
		var v Specimen
		if e := tx.Where("facility_id=? AND id=?", p.FacilityID, id).Take(&v).Error; e != nil {
			return e
		}
		caseID = v.CaseID
	} else if kind == "result" {
		var v Result
		if e := tx.Where("facility_id=? AND id=?", p.FacilityID, id).Take(&v).Error; e != nil {
			return e
		}
		caseID = v.CaseID
	}
	_, _, e := s.authorizeCase(ctx, tx, p.FacilityID, caseID, in)
	return e
}
func (s *Service) mutateHTTP(path string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		id := strings.ToLower(r.PathValue("id"))
		ctx := r.Context()
		req := httpserver.RequestID(ctx)
		var input any
		var key string
		var fn func(*gorm.DB) (any, error)
		var guard func(*gorm.DB) error
		switch path {
		case "profiles":
			var in ProfileInput
			if !decodeBody(w, r, &in) {
				return
			}
			input = in
			key = in.IdempotencyKey
			fn = func(tx *gorm.DB) (any, error) { return s.createProfile(ctx, tx, p, in, req) }
		case "profiles/{id}/submit", "profiles/{id}/approve":
			var in VersionInput
			if !decodeBody(w, r, &in) {
				return
			}
			input = in
			key = in.IdempotencyKey
			fn = func(tx *gorm.DB) (any, error) {
				return s.transitionProfile(ctx, tx, p, id, strings.Split(path, "/")[2], in, req)
			}
		case "cases":
			var in AcceptInput
			if !decodeBody(w, r, &in) {
				return
			}
			input = in
			key = in.IdempotencyKey
			guard = func(tx *gorm.DB) error {
				o, _, e := s.order(ctx, tx, p.FacilityID, in.OrderID)
				if e != nil {
					return e
				}
				_, e = s.context(ctx, tx, p.FacilityID, o, &in.ContextInput)
				return e
			}
			fn = func(tx *gorm.DB) (any, error) { return s.acceptCase(ctx, tx, p, in, req) }
		case "cases/{id}/specimens":
			var in SpecimenInput
			if !decodeBody(w, r, &in) {
				return
			}
			input = in
			key = in.IdempotencyKey
			guard = func(tx *gorm.DB) error { return s.guardObject(ctx, tx, p, "case", id, &in.ContextInput) }
			fn = func(tx *gorm.DB) (any, error) { return s.collect(ctx, tx, p, id, in, req) }
		case "specimens/{id}/receive", "specimens/{id}/reject", "specimens/{id}/recollect":
			var in SpecimenAction
			if !decodeBody(w, r, &in) {
				return
			}
			input = in
			key = in.IdempotencyKey
			guard = func(tx *gorm.DB) error { return s.guardObject(ctx, tx, p, "specimen", id, &in.ContextInput) }
			fn = func(tx *gorm.DB) (any, error) {
				return s.specimenAction(ctx, tx, p, id, strings.Split(path, "/")[2], in, req)
			}
		case "cases/{id}/schedule":
			var in ScheduleInput
			if !decodeBody(w, r, &in) {
				return
			}
			input = in
			key = in.IdempotencyKey
			guard = func(tx *gorm.DB) error { return s.guardObject(ctx, tx, p, "case", id, &in.ContextInput) }
			fn = func(tx *gorm.DB) (any, error) { return s.schedule(ctx, tx, p, id, in, req) }
		case "cases/{id}/study":
			var in StudyInput
			if !decodeBody(w, r, &in) {
				return
			}
			input = in
			key = in.IdempotencyKey
			guard = func(tx *gorm.DB) error { return s.guardObject(ctx, tx, p, "case", id, &in.ContextInput) }
			fn = func(tx *gorm.DB) (any, error) { return s.recordStudy(ctx, tx, p, id, in, req) }
		case "cases/{id}/results", "results/{id}/patch":
			var in ResultInput
			if !decodeBody(w, r, &in) {
				return
			}
			input = in
			key = in.IdempotencyKey
			kind := "case"
			if path == "results/{id}/patch" {
				kind = "result"
			}
			guard = func(tx *gorm.DB) error { return s.guardObject(ctx, tx, p, kind, id, &in.ContextInput) }
			fn = func(tx *gorm.DB) (any, error) {
				if kind == "result" {
					var v Result
					if e := tx.Where("facility_id=? AND id=?", p.FacilityID, id).Take(&v).Error; e != nil {
						return nil, e
					}
					return s.saveResult(ctx, tx, p, v.CaseID, id, in, req)
				}
				return s.saveResult(ctx, tx, p, id, "", in, req)
			}
		case "results/{id}/validate", "results/{id}/release":
			var in ValidationInput
			if !decodeBody(w, r, &in) {
				return
			}
			input = in
			key = in.IdempotencyKey
			guard = func(tx *gorm.DB) error {
				if e := s.guardObject(ctx, tx, p, "result", id, &in.ContextInput); e != nil {
					return e
				}
				if path == "results/{id}/release" {
					var result Result
					if e := tx.Where("facility_id=? AND id=?", p.FacilityID, id).Take(&result).Error; e != nil {
						return e
					}
					c, e := s.caseByID(ctx, tx, p.FacilityID, result.CaseID)
					if e != nil {
						return e
					}
					var profile Profile
					if e = decode(c.ProfileSnapshot, &profile); e != nil {
						return e
					}
					if s.ports.AuthorizeValidator == nil || !uuidRE.MatchString(in.ValidatorStaffID) {
						return invalid("Dokter validator aktif wajib dipilih.")
					}
					if _, e = s.ports.AuthorizeValidator(ctx, tx, p.FacilityID, p.ID, in.ValidatorStaffID, profile.UnitID, profile.ValidationActionCode, s.now()); e != nil {
						return forbidden("Kewenangan validator saat ini tidak lagi sah, termasuk untuk replay.")
					}
				}
				return nil
			}
			fn = func(tx *gorm.DB) (any, error) {
				return s.resultTransition(ctx, tx, p, id, strings.Split(path, "/")[2], in, req)
			}
		case "cases/{id}/communications", "cases/{id}/escalate":
			var in CommunicationInput
			if !decodeBody(w, r, &in) {
				return
			}
			input = in
			key = in.IdempotencyKey
			guard = func(tx *gorm.DB) error { return s.guardObject(ctx, tx, p, "case", id, &in.ContextInput) }
			action := "communicated"
			if path == "cases/{id}/escalate" {
				action = "escalation_requested"
			}
			fn = func(tx *gorm.DB) (any, error) { return s.communicate(ctx, tx, p, id, action, in, req) }
		default:
			var in CaseInput
			if !decodeBody(w, r, &in) {
				return
			}
			input = in
			key = in.IdempotencyKey
			guard = func(tx *gorm.DB) error { return s.guardObject(ctx, tx, p, "case", id, &in.ContextInput) }
			fn = func(tx *gorm.DB) (any, error) {
				return s.caseAction(ctx, tx, p, id, strings.Split(path, "/")[2], in, req)
			}
		}
		action := "write"
		switch path {
		case "profiles/{id}/approve", "cases/{id}/resolve-mismatch", "results/{id}/validate", "results/{id}/release":
			action = "review"
		}
		if inner := fn; inner != nil {
			fn = func(tx *gorm.DB) (any, error) {
				if e := s.kindGate(ctx, tx, p, action, path, id, input); e != nil {
					return nil, e
				}
				return inner(tx)
			}
		}
		value, replay, e := s.operation(ctx, p, path+":"+id, key, map[string]any{"id": id, "input": input}, guard, fn)
		if e != nil {
			failure(w, e)
			return
		}
		status := 201
		if replay {
			status = 200
		}
		respond(w, status, value)
	}
}
func (s *Service) listHTTP(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		limit, offset, e := pagination(r)
		if e != nil {
			failure(w, e)
			return
		}
		var items any
		e = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			if e := s.lock(r.Context(), tx, p); e != nil {
				return e
			}
			switch kind {
			case "references":
				if s.ports.ListReferences == nil {
					return invalid("Referensi belum tersedia.")
				}
				k := r.URL.Query().Get("kind")
				switch k {
				case "examination", "procedure", "unit", "doctor", "tariff", "contract", "guarantor", "class":
				default:
					return invalid("Jenis referensi tidak didukung.")
				}
				v, e := s.ports.ListReferences(r.Context(), tx, p.FacilityID, k, s.now(), limit, offset)
				if v == nil {
					v = []json.RawMessage{}
				}
				items = v
				return e
			case "worklist":
				if s.ports.ListOrders == nil {
					return invalid("Sumber order belum tersedia.")
				}
				k := r.URL.Query().Get("kind")
				if k != "" && k != "lab" && k != "radiology" {
					return invalid("Jenis worklist tidak valid.")
				}
				k, fe := kindFilter(p, k)
				if fe != nil {
					return fe
				}
				v, e := s.ports.ListOrders(r.Context(), tx, p.FacilityID, k, limit, offset)
				if e != nil {
					return e
				}
				out := []json.RawMessage{}
				for _, o := range v {
					var ref orderRef
					if e = decode(o, &ref); e != nil {
						return e
					}
					var n int64
					if e = tx.Model(&Case{}).Where("facility_id=? AND order_id=?", p.FacilityID, ref.ID).Count(&n).Error; e != nil {
						return e
					}
					if n == 0 {
						out = append(out, o)
					}
				}
				items = out
			case "profiles":
				v := []Profile{}
				q := tx.Where("facility_id=?", p.FacilityID)
				k := r.URL.Query().Get("kind")
				if k != "" && k != "lab" && k != "radiology" {
					return invalid("Jenis profil tidak valid.")
				}
				k, fe := kindFilter(p, k)
				if fe != nil {
					return fe
				}
				if k != "" {
					q = q.Where("kind=?", k)
				}
				if e = q.Order("created_at DESC,id").Limit(limit).Offset(offset).Find(&v).Error; e != nil {
					return e
				}
				items = v
			case "cases":
				v := []Case{}
				q := tx.Where("facility_id=?", p.FacilityID)
				k := r.URL.Query().Get("kind")
				if k != "" && k != "lab" && k != "radiology" {
					return invalid("Jenis kasus tidak valid.")
				}
				k, fe := kindFilter(p, k)
				if fe != nil {
					return fe
				}
				if k != "" {
					q = q.Where("kind=?", k)
				}
				if status := r.URL.Query().Get("status"); status != "" {
					if status != "accepted" && status != "started" && status != "performed" && status != "released" && status != "cancelled" {
						return invalid("Status kasus tidak valid.")
					}
					q = q.Where("status=?", status)
				}
				if e = q.Order("created_at DESC,id").Limit(limit).Offset(offset).Find(&v).Error; e != nil {
					return e
				}
				items = v
			}
			return s.audit(r.Context(), tx, p, "diagnostics.list", "diagnostics_"+kind, "", httpserver.RequestID(r.Context()))
		})
		if e != nil {
			failure(w, e)
			return
		}
		respond(w, 200, map[string]any{"items": items, "limit": limit, "offset": offset})
	}
}
func (s *Service) caseHTTP(suffix string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		var value any
		var label string
		e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			if e := s.lock(r.Context(), tx, p); e != nil {
				return e
			}
			c, o, e := s.authorizeCase(r.Context(), tx, p.FacilityID, r.PathValue("id"), nil)
			if e != nil {
				return e
			}
			if !canKind(p, "read", c.Kind) {
				return forbidden("Akun ini tidak berwenang membuka kasus penunjang tersebut.")
			}
			if suffix == "/label" {
				label, e = barcodeSVG(c.Barcode)
				if e != nil {
					return e
				}
				var patient mpiapi.IdentitySnapshot
				if e = decode(c.PatientSnapshot, &patient); e != nil {
					return e
				}
				label = humanLabel(label, "Pasien: "+patient.Canonical.Name, "MRN: "+patient.Canonical.MRN+" | MRN asal: "+patient.Original.MRN, "Pemeriksaan: "+o.Kind+" / "+o.Code, "Identitas label: snapshot penerimaan order; cocokkan dengan konteks terkini sebelum tindakan.")
			} else if suffix == "/equipment" {
				if c.Kind != "radiology" || !canKind(p, "write", "radiology") {
					return forbidden("Pilihan alat hanya tersedia untuk penjadwalan radiologi.")
				}
				value, e = s.equipmentOptions(tx, c, r)
				if e != nil {
					return e
				}
			} else if suffix == "/viewer" {
				if s.ports.AuthorizeViewer == nil {
					return forbidden("Otorisasi viewer belum tersedia.")
				}
				if e = s.ports.AuthorizeViewer(r.Context(), tx, p.FacilityID, p.ID, c.EncounterID); e != nil {
					return forbidden("Viewer memerlukan relasi pelayanan/otoritas klinis saat ini.")
				}
				value = map[string]any{"error": map[string]string{"code": "PACS_UNCONFIGURED", "message": "Konektor PACS/viewer belum dikonfigurasi; tidak ada citra atau koneksi eksternal yang dinyatakan tersedia."}}
			} else if suffix == "/context" {
				snap, e := s.context(r.Context(), tx, p.FacilityID, o, nil)
				if e != nil {
					return e
				}
				value = map[string]any{"item": c, "patient": snap, "order": o}
			} else {
				specimens := []Specimen{}
				results := []Result{}
				history := []History{}
				communications := []Communication{}
				var study Study
				for _, q := range []struct {
					table any
					order string
				}{{&specimens, "created_at,id"}, {&results, "revision DESC"}, {&history, "occurred_at,id"}, {&communications, "recorded_at,id"}} {
					if e = tx.Where("facility_id=? AND case_id=?", p.FacilityID, c.ID).Order(q.order).Limit(200).Find(q.table).Error; e != nil {
						return e
					}
				}
				studyErr := tx.Where("facility_id=? AND case_id=?", p.FacilityID, c.ID).Take(&study).Error
				if studyErr != nil && !notFound(studyErr) {
					return studyErr
				}
				var studyValue any
				if studyErr == nil {
					if c.Status == "accepted" {
						if e = study.readiness(tx); e != nil {
							return e
						}
					} else if study.EquipmentID != nil {
						if e = study.describeEquipment(tx); e != nil {
							return e
						}
					}
					studyValue = study
				}
				value = map[string]any{"item": c, "specimens": specimens, "results": results, "history": history, "communications": communications, "study": studyValue}
			}
			return s.audit(r.Context(), tx, p, "diagnostics.read", "diagnostics_case", c.ID, httpserver.RequestID(r.Context()))
		})
		if e != nil {
			failure(w, e)
			return
		}
		if suffix == "/label" {
			svgResponse(w, label)
			return
		}
		status := 200
		if suffix == "/viewer" {
			status = 503
		}
		respond(w, status, value)
	}
}
func (s *Service) specimenLabelHTTP() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		var svg string
		e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			if e := s.lock(r.Context(), tx, p); e != nil {
				return e
			}
			if !uuidRE.MatchString(r.PathValue("id")) {
				return invalid("ID spesimen tidak valid.")
			}
			var v Specimen
			if e := tx.Where("facility_id=? AND id=?", p.FacilityID, r.PathValue("id")).Take(&v).Error; e != nil {
				return e
			}
			c, o, e := s.authorizeCase(r.Context(), tx, p.FacilityID, v.CaseID, nil)
			if e != nil {
				return e
			}
			if !canKind(p, "read", c.Kind) {
				return forbidden("Akun ini tidak berwenang membuka kasus penunjang tersebut.")
			}
			svg, e = barcodeSVG(v.Barcode)
			if e != nil {
				return e
			}
			var patient mpiapi.IdentitySnapshot
			if e = decode(c.PatientSnapshot, &patient); e != nil {
				return e
			}
			svg = humanLabel(svg, "Pasien: "+patient.Canonical.Name, "MRN: "+patient.Canonical.MRN+" | MRN asal: "+patient.Original.MRN, "Pemeriksaan: "+o.Code+" | Spesimen: "+v.SpecimenType, "Identitas label: snapshot penerimaan order; label asli dipertahankan untuk rekonsiliasi.")
			return s.audit(r.Context(), tx, p, "diagnostics.label.read", "diagnostics_specimen", v.ID, httpserver.RequestID(r.Context()))
		})
		if e != nil {
			failure(w, e)
			return
		}
		svgResponse(w, svg)
	}
}
func svgResponse(w http.ResponseWriter, svg string) {
	w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
	_, _ = io.WriteString(w, svg)
}
