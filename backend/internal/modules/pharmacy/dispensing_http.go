package pharmacy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"mime"
	"net/http"
	"strings"

	identityapi "aluraya/backend/internal/modules/identity/api"
	mpiapi "aluraya/backend/internal/modules/mpi/api"
	"aluraya/backend/internal/platform/httpserver"
	"gorm.io/gorm"
)

func (s *DispensingService) RegisterRoutes(mux *http.ServeMux, access identityapi.Access) {
	const prefix = "/api/v1/pharmacy/dispensing/"
	for _, kind := range []string{"references", "worklist", "policies", "cases", "traces", "disposals"} {
		mux.Handle("GET "+prefix+kind, access.Require("pharmacy.dispensing.read")(s.listHTTP(kind)))
	}
	mux.Handle("GET "+prefix+"case-counts", access.Require("pharmacy.dispensing.read")(s.caseCountsHTTP()))
	for _, suffix := range []string{"", "/context"} {
		mux.Handle("GET "+prefix+"cases/{id}"+suffix, access.Require("scope.read")(s.caseHTTP(suffix)))
	}
	mux.Handle("GET "+prefix+"cases/{id}/stock", access.Require("pharmacy.dispensing.read")(s.caseHTTP("/stock")))
	mux.Handle("GET "+prefix+"clarifications", access.Require("emr.order")(s.listHTTP("clarifications")))
	mux.Handle("GET "+prefix+"preparations/{id}/label", access.Require("pharmacy.dispensing.read")(s.labelHTTP()))
	for _, path := range []string{"policies", "policies/{id}/submit", "cases", "cases/{id}/cancel", "cases/{id}/reviews", "cases/{id}/clarifications", "cases/{id}/preparations", "preparations/{id}/cancel", "cases/{id}/returns", "cases/{id}/reconciliations", "cases/{id}/adverse-reactions", "recalls", "disposals"} {
		mux.Handle("POST "+prefix+path, access.Require("pharmacy.dispensing.write")(s.mutateHTTP(path)))
	}
	for _, path := range []string{"policies/{id}/approve", "preparations/{id}/verify", "preparations/{id}/commit", "disposals/{id}/approve"} {
		mux.Handle("POST "+prefix+path, access.Require("pharmacy.dispensing.review")(s.mutateHTTP(path)))
	}
	for _, path := range []string{"clarifications/{id}/approve", "clarifications/{id}/reject"} {
		mux.Handle("POST "+prefix+path, access.Require("emr.order")(s.mutateHTTP(path)))
	}
}
func dFailure(w http.ResponseWriter, e error) {
	var p *dispensingProblem
	if errors.As(e, &p) {
		respond(w, p.Status, map[string]any{"error": map[string]string{"code": p.Code, "message": p.Message}})
		return
	}
	if errors.Is(e, gorm.ErrRecordNotFound) {
		respond(w, 404, map[string]any{"error": map[string]string{"code": "DISPENSING_NOT_FOUND", "message": "Pelayanan resep tidak ditemukan pada fasilitas ini."}})
		return
	}
	var state interface{ SQLState() string }
	if errors.As(e, &state) && (state.SQLState() == "23505" || state.SQLState() == "23503" || state.SQLState() == "23514") {
		respond(w, 409, map[string]any{"error": map[string]string{"code": "DISPENSING_CONSTRAINT", "message": "Sumber, status atau referensi pelayanan resep berubah."}})
		return
	}
	respond(w, 503, map[string]any{"error": map[string]string{"code": "DISPENSING_UNAVAILABLE", "message": "Pelayanan resep atau owner dependensi belum tersedia; transaksi tidak diselesaikan."}})
}
func dDecode(w http.ResponseWriter, r *http.Request, v any) bool {
	media, _, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if e != nil || media != "application/json" {
		dFailure(w, &dispensingProblem{415, "JSON_REQUIRED", "Gunakan JSON."})
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 128<<10)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || !errors.Is(d.Decode(new(any)), io.EOF) {
		dFailure(w, dInvalid("JSON tidak sah atau memuat field yang tidak didukung."))
		return false
	}
	return true
}
func dPrincipal(w http.ResponseWriter, r *http.Request) (identityapi.Principal, bool) {
	p, ok := identityapi.PrincipalFromContext(r.Context())
	if !ok {
		dFailure(w, &dispensingProblem{401, "UNAUTHENTICATED", "Silakan masuk."})
	}
	return p, ok
}

// Guards execute before durable replay lookup so a previously successful
// operation cannot retain access after identity or professional authority changes.
func (s *DispensingService) guardCase(ctx context.Context, tx *gorm.DB, p identityapi.Principal, kind, id string, in *CaseActionInput, qualified, prescriber bool) error {
	caseID := id
	switch kind {
	case "preparation":
		v, e := s.preparation(ctx, tx, p.FacilityID, id)
		if e != nil {
			return e
		}
		caseID = v.CaseID
	case "clarification":
		var v RxClarification
		if !uuid.MatchString(id) {
			return dInvalid("ID tidak sah.")
		}
		if e := tx.Where("facility_id=? AND id=?", p.FacilityID, id).Take(&v).Error; e != nil {
			return e
		}
		caseID = v.CaseID
	}
	c, _, e := s.authorizeCase(ctx, tx, p, caseID, &in.RxContext)
	if e != nil {
		return e
	}
	if qualified {
		if _, e = s.pharmacist(ctx, tx, p, c, in.PharmacistStaffID); e != nil {
			return e
		}
	}
	if prescriber && (s.ports.AuthorizePrescriber == nil || s.ports.AuthorizePrescriber(ctx, tx, p.FacilityID, p.ID, c.EncounterID) != nil) {
		return dForbidden("Keputusan hanya oleh dokter penanggung jawab yang masih berwenang.")
	}
	return nil
}
func (s *DispensingService) guardPolicyPharmacist(ctx context.Context, tx *gorm.DB, p identityapi.Principal, policyID, staff string) error {
	v, e := s.policy(ctx, tx, p.FacilityID, policyID, true)
	if e != nil {
		return e
	}
	_, e = s.pharmacist(ctx, tx, p, RxCase{PolicySnapshot: dRaw(v)}, staff)
	return e
}
func (s *DispensingService) mutateHTTP(path string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := dPrincipal(w, r)
		if !ok {
			return
		}
		ctx := r.Context()
		id := strings.ToLower(r.PathValue("id"))
		req := httpserver.RequestID(ctx)
		var input any
		var key string
		var guard func(*gorm.DB) error
		var fn func(*gorm.DB) (any, error)
		switch path {
		case "policies":
			var in PolicyInput
			if !dDecode(w, r, &in) {
				return
			}
			input = in
			key = in.IdempotencyKey
			fn = func(tx *gorm.DB) (any, error) { return s.createPolicy(ctx, tx, p, in, req) }
		case "policies/{id}/submit", "policies/{id}/approve":
			var in VersionInput
			if !dDecode(w, r, &in) {
				return
			}
			input = in
			key = in.IdempotencyKey
			fn = func(tx *gorm.DB) (any, error) {
				return s.transitionPolicy(ctx, tx, p, id, strings.Split(path, "/")[2], in, req)
			}
		case "cases":
			var in CaseInput
			if !dDecode(w, r, &in) {
				return
			}
			input = in
			key = in.IdempotencyKey
			guard = func(tx *gorm.DB) error {
				o, _, e := s.order(ctx, tx, p.FacilityID, in.OrderID)
				if e != nil {
					return e
				}
				_, e = s.context(ctx, tx, p.FacilityID, o, &in.RxContext)
				return e
			}
			fn = func(tx *gorm.DB) (any, error) { return s.createCase(ctx, tx, p, in, req) }
		case "cases/{id}/reviews":
			var in ReviewInput
			if !dDecode(w, r, &in) {
				return
			}
			input = in
			key = in.IdempotencyKey
			guard = func(tx *gorm.DB) error { return s.guardCase(ctx, tx, p, "case", id, &in.CaseActionInput, true, false) }
			fn = func(tx *gorm.DB) (any, error) { return s.review(ctx, tx, p, id, in, req) }
		case "cases/{id}/clarifications":
			var in ClarificationInput
			if !dDecode(w, r, &in) {
				return
			}
			input = in
			key = in.IdempotencyKey
			guard = func(tx *gorm.DB) error { return s.guardCase(ctx, tx, p, "case", id, &in.CaseActionInput, false, false) }
			fn = func(tx *gorm.DB) (any, error) { return s.clarification(ctx, tx, p, id, in, req) }
		case "cases/{id}/preparations":
			var in PreparationInput
			if !dDecode(w, r, &in) {
				return
			}
			input = in
			key = in.IdempotencyKey
			guard = func(tx *gorm.DB) error { return s.guardCase(ctx, tx, p, "case", id, &in.CaseActionInput, true, false) }
			fn = func(tx *gorm.DB) (any, error) { return s.prepare(ctx, tx, p, id, in, req) }
		case "preparations/{id}/verify", "preparations/{id}/commit", "preparations/{id}/cancel":
			var in PreparationActionInput
			if !dDecode(w, r, &in) {
				return
			}
			input = in
			key = in.IdempotencyKey
			guard = func(tx *gorm.DB) error {
				return s.guardCase(ctx, tx, p, "preparation", id, &in.CaseActionInput, !strings.HasSuffix(path, "/cancel"), false)
			}
			fn = func(tx *gorm.DB) (any, error) {
				return s.preparationAction(ctx, tx, p, id, strings.Split(path, "/")[2], in, req)
			}
		case "clarifications/{id}/approve", "clarifications/{id}/reject":
			var in CaseActionInput
			if !dDecode(w, r, &in) {
				return
			}
			input = in
			key = in.IdempotencyKey
			guard = func(tx *gorm.DB) error { return s.guardCase(ctx, tx, p, "clarification", id, &in, false, true) }
			fn = func(tx *gorm.DB) (any, error) {
				return s.decideClarification(ctx, tx, p, id, strings.Split(path, "/")[2], in, req)
			}
		case "cases/{id}/returns":
			var in ReturnInput
			if !dDecode(w, r, &in) {
				return
			}
			input = in
			key = in.IdempotencyKey
			guard = func(tx *gorm.DB) error { return s.guardCase(ctx, tx, p, "case", id, &in.CaseActionInput, true, false) }
			fn = func(tx *gorm.DB) (any, error) { return s.returnStock(ctx, tx, p, id, in, req) }
		case "cases/{id}/reconciliations":
			var in ReconciliationInput
			if !dDecode(w, r, &in) {
				return
			}
			input = in
			key = in.IdempotencyKey
			guard = func(tx *gorm.DB) error { return s.guardCase(ctx, tx, p, "case", id, &in.CaseActionInput, true, false) }
			fn = func(tx *gorm.DB) (any, error) { return s.reconcile(ctx, tx, p, id, in, req) }
		case "cases/{id}/adverse-reactions":
			var in AdverseReactionInput
			if !dDecode(w, r, &in) {
				return
			}
			input = in
			key = in.IdempotencyKey
			guard = func(tx *gorm.DB) error { return s.guardCase(ctx, tx, p, "case", id, &in.CaseActionInput, true, false) }
			fn = func(tx *gorm.DB) (any, error) { return s.adverse(ctx, tx, p, id, in, req) }
		case "recalls":
			var in RecallInput
			if !dDecode(w, r, &in) {
				return
			}
			input = in
			key = in.IdempotencyKey
			guard = func(tx *gorm.DB) error { return s.guardPolicyPharmacist(ctx, tx, p, in.PolicyID, in.PharmacistStaffID) }
			fn = func(tx *gorm.DB) (any, error) { return s.recall(ctx, tx, p, in, req) }
		case "disposals":
			var in DisposalInput
			if !dDecode(w, r, &in) {
				return
			}
			input = in
			key = in.IdempotencyKey
			guard = func(tx *gorm.DB) error { return s.guardPolicyPharmacist(ctx, tx, p, in.PolicyID, in.PharmacistStaffID) }
			fn = func(tx *gorm.DB) (any, error) { return s.createDisposal(ctx, tx, p, in, req) }
		case "disposals/{id}/approve":
			var in DisposalApprovalInput
			if !dDecode(w, r, &in) {
				return
			}
			input = in
			key = in.IdempotencyKey
			guard = func(tx *gorm.DB) error {
				var v RxDisposal
				if !uuid.MatchString(id) {
					return dInvalid("ID pemusnahan tidak sah.")
				}
				if e := tx.Where("facility_id=? AND id=?", p.FacilityID, id).Take(&v).Error; e != nil {
					return e
				}
				_, e := s.pharmacist(ctx, tx, p, RxCase{PolicySnapshot: v.PolicySnapshot}, in.PharmacistStaffID)
				return e
			}
			fn = func(tx *gorm.DB) (any, error) { return s.approveDisposal(ctx, tx, p, id, in, req) }
		default:
			var in CaseActionInput
			if !dDecode(w, r, &in) {
				return
			}
			input = in
			key = in.IdempotencyKey
			guard = func(tx *gorm.DB) error { return s.guardCase(ctx, tx, p, "case", id, &in, false, false) }
			fn = func(tx *gorm.DB) (any, error) { return s.cancelCase(ctx, tx, p, id, in, req) }
		}
		value, replay, e := s.operation(ctx, p, path+":"+id, key, map[string]any{"id": id, "input": input}, guard, fn)
		if e != nil {
			dFailure(w, e)
			return
		}
		status := 201
		if replay {
			status = 200
		}
		respond(w, status, value)
	}
}

func (s *DispensingService) listHTTP(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := dPrincipal(w, r)
		if !ok {
			return
		}
		limit, offset, e := pagination(r)
		if e != nil {
			dFailure(w, dInvalid("Pagination tidak sah."))
			return
		}
		var items any
		e = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			ctx := r.Context()
			if e := s.lock(ctx, tx, p); e != nil {
				return e
			}
			switch kind {
			case "references":
				k := r.URL.Query().Get("kind")
				switch k {
				case "drug", "unit", "procedure", "template", "pharmacist", "tariff":
				default:
					return dInvalid("Jenis referensi tidak didukung.")
				}
				if s.ports.ListReferences == nil {
					return dInvalid("Reader referensi belum tersedia.")
				}
				v, e := s.ports.ListReferences(ctx, tx, p.FacilityID, k, s.now(), limit, offset)
				if e != nil {
					return e
				}
				if v == nil {
					v = []json.RawMessage{}
				}
				items = v
			case "worklist":
				if s.ports.ListOrders == nil {
					return dInvalid("Reader resep belum tersedia.")
				}
				rows, e := s.ports.ListOrders(ctx, tx, p.FacilityID, limit, offset)
				if e != nil {
					return e
				}
				v := []json.RawMessage{}
				for _, raw := range rows {
					var o rxOrder
					if json.Unmarshal(raw, &o) != nil {
						return dInvalid("Resep tidak terbaca.")
					}
					var n int64
					if e = tx.Model(&RxCase{}).Where("facility_id=? AND order_id=?", p.FacilityID, o.ID).Count(&n).Error; e != nil {
						return e
					}
					if n == 0 {
						v = append(v, raw)
					}
				}
				if v, e = s.withPayment(ctx, tx, p.FacilityID, v); e != nil {
					return e
				}
				items = v
			case "policies":
				v := []DispensingPolicy{}
				if e := tx.Where("facility_id=?", p.FacilityID).Order("created_at DESC,id").Limit(limit).Offset(offset).Find(&v).Error; e != nil {
					return e
				}
				items = v
			case "cases":
				v := []RxCase{}
				q := tx.Where("facility_id=?", p.FacilityID)
				if status := r.URL.Query().Get("status"); status != "" {
					switch status {
					case "accepted", "reviewed", "preparing", "partial", "completed", "cancelled":
					default:
						return dInvalid("Status kasus tidak sah.")
					}
					q = q.Where("status=?", status)
				}
				if e := q.Order("created_at DESC,id").Limit(limit).Offset(offset).Find(&v).Error; e != nil {
					return e
				}
				for i := range v {
					c, _, e := s.authorizeCase(ctx, tx, p, v[i].ID, nil)
					if e != nil {
						return e
					}
					v[i] = c
				}
				raws := make([]json.RawMessage, len(v))
				for i := range v {
					if raws[i], e = json.Marshal(v[i]); e != nil {
						return e
					}
				}
				if raws, e = s.withPayment(ctx, tx, p.FacilityID, raws); e != nil {
					return e
				}
				items = raws
			case "clarifications":
				encounterID := r.URL.Query().Get("encounter_id")
				if p.Role != "admin" || encounterID != "" {
					if !uuid.MatchString(encounterID) {
						return dInvalid("ID kunjungan wajib sah.")
					}
					if s.ports.AuthorizePrescriber == nil || s.ports.AuthorizePrescriber(ctx, tx, p.FacilityID, p.ID, encounterID) != nil {
						return dForbidden("Daftar hanya untuk dokter penanggung jawab saat ini.")
					}
				}
				v := []RxClarification{}
				q := tx.Model(&RxClarification{}).Where("pharmacy.rx_clarifications.facility_id=?", p.FacilityID)
				if encounterID != "" {
					q = q.Joins("JOIN pharmacy.rx_cases c ON c.id=pharmacy.rx_clarifications.case_id AND c.facility_id=pharmacy.rx_clarifications.facility_id").Where("c.encounter_id=?", encounterID)
				}
				if e := q.Order("pharmacy.rx_clarifications.created_at DESC,pharmacy.rx_clarifications.id").Limit(limit).Offset(offset).Find(&v).Error; e != nil {
					return e
				}
				items = v
			case "disposals":
				v := []RxDisposal{}
				if e := tx.Where("facility_id=?", p.FacilityID).Order("created_at DESC,id").Limit(limit).Offset(offset).Find(&v).Error; e != nil {
					return e
				}
				items = v
			case "traces":
				batchID := r.URL.Query().Get("batch_id")
				if !uuid.MatchString(batchID) {
					return dInvalid("ID batch wajib sah.")
				}
				v := []RxLine{}
				if e := tx.Where("facility_id=? AND batch_id=? AND issue_movement_id IS NOT NULL", p.FacilityID, batchID).Order("created_at DESC,id").Limit(limit).Offset(offset).Find(&v).Error; e != nil {
					return e
				}
				out := []map[string]any{}
				for _, line := range v {
					c, _, e := s.authorizeCase(ctx, tx, p, line.CaseID, nil)
					if e != nil {
						return e
					}
					prep, e := s.preparation(ctx, tx, p.FacilityID, line.PreparationID)
					if e != nil {
						return e
					}
					var returned string
					if e = tx.Model(&RxReturn{}).Select("COALESCE(sum(quantity),0)::text").Where("facility_id=? AND line_id=?", p.FacilityID, line.ID).Scan(&returned).Error; e != nil {
						return e
					}
					out = append(out, map[string]any{"case_id": c.ID, "preparation_id": line.PreparationID, "line_id": line.ID, "original_patient_id": c.OriginalPatientID, "patient_snapshot": c.PatientSnapshot, "quantity": line.Quantity, "returned_quantity": returned, "batch_id": line.BatchID, "location_id": line.LocationID, "committed_at": prep.HandedAt, "issue_movement_id": line.IssueMovementID, "code": line.Code})
				}
				items = out
			}
			return s.audit(ctx, tx, p, "pharmacy.dispensing.list", "dispensing_"+kind, "", httpserver.RequestID(ctx))
		})
		if e != nil {
			dFailure(w, e)
			return
		}
		respond(w, 200, map[string]any{"items": items, "limit": limit, "offset": offset})
	}
}
func (s *DispensingService) caseHTTP(suffix string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := dPrincipal(w, r)
		if !ok {
			return
		}
		// Pharmacy staff (including the apoteker role) need dispensing access,
		// not prescribing privileges. authorizeCase also checks the active
		// prescriber relationship for every non-administrative principal.
		if p.Role == "admin" && !p.HasPermission("pharmacy.dispensing.read") ||
			p.Role != "admin" && !p.HasPermission("emr.order") {
			dFailure(w, dForbidden("Akses pelayanan resep belum diberikan untuk akun ini."))
			return
		}
		var value any
		e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			ctx := r.Context()
			if e := s.lock(ctx, tx, p); e != nil {
				return e
			}
			c, _, e := s.authorizeCase(ctx, tx, p, r.PathValue("id"), nil)
			if e != nil {
				return e
			}
			_, raw, e := s.order(ctx, tx, p.FacilityID, c.OrderID)
			if e != nil {
				return e
			}
			switch suffix {
			case "/context":
				var patient mpiapi.IdentitySnapshot
				if e = json.Unmarshal(c.PatientSnapshot, &patient); e != nil {
					return e
				}
				value = map[string]any{"item": c, "patient": patient, "order": raw}
			case "/stock":
				limit, offset, e := pagination(r)
				if e != nil {
					return dInvalid("Pagination stok tidak sah.")
				}
				plan, e := s.currentPlan(ctx, tx, p.FacilityID, c)
				if e != nil {
					return e
				}
				items, e := s.stock(ctx, tx, p.FacilityID, plan)
				if e != nil {
					return e
				}
				start := min(offset, len(items))
				end := min(start+limit, len(items))
				value = map[string]any{"items": items[start:end], "limit": limit, "offset": offset, "has_more": end < len(items), "total_count": len(items)}
			default:
				reviews := []RxReview{}
				clarifications := []RxClarification{}
				preparations := []RxPreparation{}
				lines := []RxLine{}
				returns := []RxReturn{}
				reconciliations := []RxReconciliation{}
				adverse := []RxAdverseReport{}
				history := []RxHistory{}
				for _, v := range []struct {
					target any
					order  string
				}{{&reviews, "created_at,id"}, {&clarifications, "created_at,id"}, {&preparations, "created_at,id"}, {&lines, "created_at,id"}, {&returns, "created_at,id"}, {&reconciliations, "created_at,id"}, {&adverse, "created_at,id"}, {&history, "occurred_at,id"}} {
					if e = tx.Where("facility_id=? AND case_id=?", p.FacilityID, c.ID).Order(v.order).Limit(200).Find(v.target).Error; e != nil {
						return e
					}
				}
				if len(returns) > 0 {
					ids := []string{}
					for _, r := range returns {
						ids = append(ids, r.ID)
					}
					decisions := []returnFinancialDecision{}
					if e = tx.Where("facility_id=? AND return_id IN ?", p.FacilityID, ids).Find(&decisions).Error; e != nil {
						return e
					}
					byReturn := map[string]string{}
					for _, d := range decisions {
						byReturn[d.ReturnID] = d.DecisionID
					}
					for i := range returns {
						if id := byReturn[returns[i].ID]; id != "" {
							returns[i].FinancialStatus = "reviewed"
							returns[i].FinancialDecisionID = &id
						}
					}
				}
				value = map[string]any{"item": c, "reviews": reviews, "clarifications": clarifications, "preparations": preparations, "lines": lines, "returns": returns, "reconciliations": reconciliations, "adverse_reports": adverse, "history": history}
			}
			return s.audit(ctx, tx, p, "pharmacy.dispensing.case_read", "rx_case", c.ID, httpserver.RequestID(ctx))
		})
		if e != nil {
			dFailure(w, e)
			return
		}
		respond(w, 200, value)
	}
}
func (s *DispensingService) labelHTTP() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := dPrincipal(w, r)
		if !ok {
			return
		}
		var label string
		e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			ctx := r.Context()
			if e := s.lock(ctx, tx, p); e != nil {
				return e
			}
			v, e := s.preparation(ctx, tx, p.FacilityID, r.PathValue("id"))
			if e != nil {
				return e
			}
			c, _, e := s.authorizeCase(ctx, tx, p, v.CaseID, nil)
			if e != nil {
				return e
			}
			var patient mpiapi.IdentitySnapshot
			if e = json.Unmarshal(c.PatientSnapshot, &patient); e != nil {
				return e
			}
			var plan PrescriptionPlan
			if e = json.Unmarshal(v.PlanSnapshot, &plan); e != nil {
				return e
			}
			lines := []RxLine{}
			if e = tx.Where("facility_id=? AND preparation_id=?", p.FacilityID, v.ID).Order("created_at,id").Find(&lines).Error; e != nil {
				return e
			}
			esc := html.EscapeString
			label = "<!doctype html><html lang=\"id\"><meta charset=\"utf-8\"><title>Label farmasi</title><style>body{font:14px system-ui;max-width:700px;margin:24px}h1{font-size:20px}li{margin:8px 0}p{white-space:pre-wrap}</style><h1>Aluraya · Label pelayanan farmasi</h1>"
			for _, text := range []string{"Pasien: " + patient.Canonical.Name, "MRN: " + patient.Canonical.MRN + " | MRN asal: " + patient.Original.MRN, "Resep: " + plan.Code + " · output " + v.Quantity.String() + " " + plan.QuantityUnit, "Status persiapan: " + v.Status, "Identitas label: " + v.LabelToken, "Instruksi: " + v.Instructions, "Dosis/rute: " + plan.Dose + " " + plan.DoseUnit + " / " + plan.Route, "Frekuensi/durasi: " + plan.Frequency + " / " + plan.Duration} {
				label += "<p>" + esc(text) + "</p>"
			}
			if v.BeyondUseAt != nil {
				label += "<p>Batas penggunaan: " + esc(v.BeyondUseAt.Format("2006-01-02T15:04:05Z07:00")) + "</p>"
			}
			label += "<ul>"
			for _, line := range lines {
				var stock stockCandidate
				_ = json.Unmarshal(line.StockSnapshot, &stock)
				label += "<li>" + esc(fmt.Sprintf("%s · %s %s · batch %s · expiry %v", line.Code, line.Quantity.String(), stringField(line.SourceSnapshot, "dispense_unit"), stock.BatchCode, expiryText(stock.ExpiresOn))) + "</li>"
			}
			label += "</ul><p>Cocokkan identitas, resep efektif dan batch fisik sebelum penyerahan. Label bukan bukti pemberian obat.</p></html>"
			return s.audit(ctx, tx, p, "pharmacy.dispensing.label_read", "rx_preparation", v.ID, httpserver.RequestID(ctx))
		})
		if e != nil {
			dFailure(w, e)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'self'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(200)
		_, _ = io.WriteString(w, label)
	}
}
func expiryText(v *string) string {
	if v == nil {
		return "tidak dicatat"
	}
	return *v
}
