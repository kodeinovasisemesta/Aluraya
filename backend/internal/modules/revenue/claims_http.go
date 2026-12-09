package revenue

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"gorm.io/gorm"
)

func (s *ClaimsService) RegisterRoutes(mux *http.ServeMux, access identityapi.Access) {
	const prefix = "/api/v1/revenue/claims/"
	for _, path := range []string{"profiles", "cases", "worklist"} {
		mux.Handle("GET "+prefix+path, access.Require("claims.read")(s.listHTTP(path)))
	}
	for _, suffix := range []string{"", "/context", "/deficiencies"} {
		mux.Handle("GET "+prefix+"cases/{id}"+suffix, access.Require("claims.read")(s.caseHTTP(suffix)))
	}
	mux.Handle("GET "+prefix+"packets/{id}/export", access.Require("claims.read")(http.HandlerFunc(s.exportHTTP)))
	mux.Handle("PATCH "+prefix+"profiles/{id}", access.Require("claims.write")(s.mutateHTTP("profiles/{id}/edit")))
	for _, path := range []string{"profiles", "profiles/{id}/submit", "profiles/{id}/revise", "cases", "cases/{id}/codings", "cases/{id}/documents", "cases/{id}/grouper", "cases/{id}/packets", "cases/{id}/corrections", "cases/{id}/reconcile", "packets/{id}/submit", "packets/{id}/handoffs", "handoffs/{id}/outcomes"} {
		mux.Handle("POST "+prefix+path, access.Require("claims.write")(s.mutateHTTP(path)))
	}
	for _, path := range []string{"profiles/{id}/approve", "packets/{id}/approve", "outcomes/{id}/approve"} {
		mux.Handle("POST "+prefix+path, access.Require("claims.review")(s.mutateHTTP(path)))
	}
}
func clFailure(w http.ResponseWriter, e error) {
	var p *claimProblem
	if errors.As(e, &p) {
		revRespond(w, p.Status, map[string]any{"error": map[string]string{"code": p.Code, "message": p.Message}})
		return
	}
	var billing *billingProblem
	if errors.As(e, &billing) {
		revRespond(w, billing.Status, map[string]any{"error": map[string]string{"code": billing.Code, "message": billing.Message}})
		return
	}
	if errors.Is(e, gorm.ErrRecordNotFound) {
		revRespond(w, 404, map[string]any{"error": map[string]string{"code": "CLAIM_NOT_FOUND", "message": "Berkas klaim tidak ditemukan pada fasilitas ini."}})
		return
	}
	var state interface{ SQLState() string }
	if errors.As(e, &state) && (state.SQLState() == "23505" || state.SQLState() == "23514" || state.SQLState() == "23503") {
		revRespond(w, 409, map[string]any{"error": map[string]string{"code": "CLAIM_CONSTRAINT", "message": "Sumber, identitas atau versi berkas klaim tidak sesuai."}})
		return
	}
	revRespond(w, 503, map[string]any{"error": map[string]string{"code": "CLAIM_UNAVAILABLE", "message": "Owner klaim atau dependensi belum tersedia; transaksi tidak diselesaikan."}})
}
func (s *ClaimsService) guardObject(ctx context.Context, tx *gorm.DB, p identityapi.Principal, kind, id string, in ClaimContextInput) error {
	caseID := id
	switch kind {
	case "packet":
		v, e := s.packet(ctx, tx, p.FacilityID, id)
		if e != nil {
			return e
		}
		caseID = v.CaseID
	case "handoff":
		v, e := s.handoffRow(ctx, tx, p.FacilityID, id)
		if e != nil {
			return e
		}
		caseID = v.CaseID
	case "outcome":
		var v ClaimOutcome
		if !revUUID.MatchString(id) {
			return clInvalid("ID hasil tidak sah.")
		}
		if e := tx.Where("facility_id=? AND id=?", p.FacilityID, id).Take(&v).Error; e != nil {
			return e
		}
		caseID = v.CaseID
	}
	_, _, e := s.boundCase(ctx, tx, p, caseID, &in)
	return e
}
func (s *ClaimsService) mutateHTTP(path string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := revPrincipal(w, r)
		if !ok {
			return
		}
		ctx := r.Context()
		id := strings.ToLower(r.PathValue("id"))
		var input any
		var key string
		var guard func(*gorm.DB) error
		var fn func(*gorm.DB) (any, error)
		switch path {
		case "profiles/{id}/edit":
			var in ClaimProfileInput
			if !revDecode(w, r, &in) {
				return
			}
			input = in
			key = in.IdempotencyKey
			fn = func(tx *gorm.DB) (any, error) { return s.editProfile(ctx, tx, p, id, in) }
		case "profiles":
			var in ClaimProfileInput
			if !revDecode(w, r, &in) {
				return
			}
			input = in
			key = in.IdempotencyKey
			fn = func(tx *gorm.DB) (any, error) { return s.createProfile(ctx, tx, p, in) }
		case "profiles/{id}/submit", "profiles/{id}/approve", "profiles/{id}/revise":
			var in ClaimVersionInput
			if !revDecode(w, r, &in) {
				return
			}
			input = in
			key = in.IdempotencyKey
			fn = func(tx *gorm.DB) (any, error) {
				return s.profileAction(ctx, tx, p, id, strings.Split(path, "/")[2], in)
			}
		case "cases":
			var in ClaimCreateInput
			if !revDecode(w, r, &in) {
				return
			}
			input = in
			key = in.IdempotencyKey
			guard = func(tx *gorm.DB) error { _, e := s.bind(ctx, tx, p, in.InvoiceID, &in.ClaimContextInput); return e }
			fn = func(tx *gorm.DB) (any, error) { return s.createCase(ctx, tx, p, in) }
		case "cases/{id}/codings":
			var in ClaimCodingInput
			if !revDecode(w, r, &in) {
				return
			}
			input = in
			key = in.IdempotencyKey
			guard = func(tx *gorm.DB) error { return s.guardObject(ctx, tx, p, "case", id, in.ClaimContextInput) }
			fn = func(tx *gorm.DB) (any, error) { return s.addCoding(ctx, tx, p, id, in) }
		case "cases/{id}/documents":
			var in ClaimDocumentInput
			if !revDecode(w, r, &in) {
				return
			}
			input = in
			key = in.IdempotencyKey
			guard = func(tx *gorm.DB) error { return s.guardObject(ctx, tx, p, "case", id, in.ClaimContextInput) }
			fn = func(tx *gorm.DB) (any, error) { return s.addDocument(ctx, tx, p, id, in) }
		case "cases/{id}/grouper":
			var in ClaimGrouperInput
			if !revDecode(w, r, &in) {
				return
			}
			input = in
			key = in.IdempotencyKey
			guard = func(tx *gorm.DB) error { return s.guardObject(ctx, tx, p, "case", id, in.ClaimContextInput) }
			fn = func(tx *gorm.DB) (any, error) { return s.addGrouper(ctx, tx, p, id, in) }
		case "cases/{id}/packets":
			var in ClaimPacketInput
			if !revDecode(w, r, &in) {
				return
			}
			input = in
			key = in.IdempotencyKey
			guard = func(tx *gorm.DB) error { return s.guardObject(ctx, tx, p, "case", id, in.ClaimContextInput) }
			fn = func(tx *gorm.DB) (any, error) { return s.createPacket(ctx, tx, p, id, in) }
		case "cases/{id}/corrections", "cases/{id}/reconcile":
			var in ClaimActionInput
			if !revDecode(w, r, &in) {
				return
			}
			input = in
			key = in.IdempotencyKey
			guard = func(tx *gorm.DB) error {
				if strings.HasSuffix(path, "/reconcile") {
					return s.guardReconciliation(ctx, tx, p, id, in.ClaimContextInput)
				}
				return s.guardObject(ctx, tx, p, "case", id, in.ClaimContextInput)
			}
			fn = func(tx *gorm.DB) (any, error) {
				if strings.HasSuffix(path, "/corrections") {
					return s.correction(ctx, tx, p, id, in)
				}
				return s.reconcile(ctx, tx, p, id, in)
			}
		case "packets/{id}/submit", "packets/{id}/approve":
			var in ClaimPacketActionInput
			if !revDecode(w, r, &in) {
				return
			}
			input = in
			key = in.IdempotencyKey
			guard = func(tx *gorm.DB) error { return s.guardObject(ctx, tx, p, "packet", id, in.ClaimContextInput) }
			fn = func(tx *gorm.DB) (any, error) { return s.packetAction(ctx, tx, p, id, strings.Split(path, "/")[2], in) }
		case "packets/{id}/handoffs":
			var in ClaimHandoffInput
			if !revDecode(w, r, &in) {
				return
			}
			input = in
			key = in.IdempotencyKey
			guard = func(tx *gorm.DB) error { return s.guardObject(ctx, tx, p, "packet", id, in.ClaimContextInput) }
			fn = func(tx *gorm.DB) (any, error) { return s.handoff(ctx, tx, p, id, in) }
		case "handoffs/{id}/outcomes":
			var in ClaimOutcomeInput
			if !revDecode(w, r, &in) {
				return
			}
			input = in
			key = in.IdempotencyKey
			guard = func(tx *gorm.DB) error { return s.guardObject(ctx, tx, p, "handoff", id, in.ClaimContextInput) }
			fn = func(tx *gorm.DB) (any, error) { return s.proposeOutcome(ctx, tx, p, id, in) }
		case "outcomes/{id}/approve":
			var in ClaimActionInput
			if !revDecode(w, r, &in) {
				return
			}
			input = in
			key = in.IdempotencyKey
			guard = func(tx *gorm.DB) error { return s.guardObject(ctx, tx, p, "outcome", id, in.ClaimContextInput) }
			fn = func(tx *gorm.DB) (any, error) { return s.approveOutcome(ctx, tx, p, id, in) }
		default:
			clFailure(w, clInvalid("Aksi klaim tidak dikenal."))
			return
		}
		result, replay, e := s.operation(ctx, p, r.Method+":"+path+":"+id, key, input, guard, fn)
		if e != nil {
			clFailure(w, e)
			return
		}
		status := 201
		if replay {
			status = 200
		}
		revRespond(w, status, json.RawMessage(result))
	}
}
func (s *ClaimsService) listHTTP(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := revPrincipal(w, r)
		if !ok {
			return
		}
		limit, offset, e := revPagination(r)
		if e != nil {
			clFailure(w, e)
			return
		}
		var value any
		e = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			if e := s.lock(r.Context(), tx, p); e != nil {
				return e
			}
			if kind == "profiles" {
				rows := []ClaimProfile{}
				q := tx.Where("facility_id=?", p.FacilityID)
				if status := r.URL.Query().Get("status"); status != "" {
					q = q.Where("status=?", status)
				}
				if invoiceID := r.URL.Query().Get("invoice_id"); invoiceID != "" {
					if !revUUID.MatchString(invoiceID) {
						return clInvalid("Invoice filter harus UUID.")
					}
					bound, err := s.bind(r.Context(), tx, p, invoiceID, nil)
					if err != nil {
						return err
					}
					if err := clClaimableInvoice(bound.Invoice); err != nil {
						return err
					}
					q = q.Where("payer_kind=?", bound.Invoice.PayerKind)
				}
				if e = q.Order("created_at DESC,id").Limit(limit).Offset(offset).Find(&rows).Error; e != nil {
					return e
				}
				value = map[string]any{"items": rows, "limit": limit, "offset": offset}
				return s.audit(r.Context(), tx, p, "revenue.claims.profiles_read", "claim_profile", "")
			}
			rows := []ClaimCase{}
			q := tx.Where("facility_id=?", p.FacilityID)
			if status := r.URL.Query().Get("status"); status != "" {
				if status != "draft" && status != "ready" && status != "reviewed" && status != "pending" && status != "unknown" && status != "rejected" && status != "accepted" && status != "paid" {
					return clInvalid("Status klaim tidak sah.")
				}
				q = q.Where("status=?", status)
			}
			if id := r.URL.Query().Get("invoice_id"); id != "" {
				if !revUUID.MatchString(id) {
					return clInvalid("Invoice filter harus UUID.")
				}
				q = q.Where("invoice_id=?", id)
			}
			if e = q.Order("created_at DESC,id").Limit(limit).Offset(offset).Find(&rows).Error; e != nil {
				return e
			}
			items := []any{}
			for _, c := range rows {
				b, err := s.bind(r.Context(), tx, p, c.InvoiceID, nil)
				if err != nil {
					c.StoredStatus = c.Status
					c.SettlementStatus = "unknown"
					if c.Status == "paid" {
						c.Status = "accepted"
					}
					items = append(items, clCaseMap(c, []ClaimDeficiency{{"OWNER_SOURCE_UNAVAILABLE", "Sumber invoice/klinis berubah atau belum tersedia; buka rekonsiliasi sumber."}}))
					continue
				}
				c, err = s.decorateCase(r.Context(), tx, c, b)
				if err != nil {
					return err
				}
				if kind == "worklist" {
					_, missing, err := s.source(r.Context(), tx, c, b)
					if err != nil {
						return err
					}
					items = append(items, clCaseMap(c, missing))
				} else {
					items = append(items, c)
				}
			}
			value = map[string]any{"items": items, "limit": limit, "offset": offset}
			return s.audit(r.Context(), tx, p, "revenue.claims.cases_read", "claim_case", "")
		})
		if e != nil {
			clFailure(w, e)
			return
		}
		revRespond(w, 200, value)
	}
}
func (s *ClaimsService) caseHTTP(suffix string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := revPrincipal(w, r)
		if !ok {
			return
		}
		var value any
		e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			if e := s.lock(r.Context(), tx, p); e != nil {
				return e
			}
			c, b, e := s.boundCase(r.Context(), tx, p, r.PathValue("id"), nil)
			if e != nil {
				return e
			}
			c, e = s.decorateCase(r.Context(), tx, c, b)
			if e != nil {
				return e
			}
			if suffix == "/context" {
				value = map[string]any{"item": c, "patient": b.Patient, "invoice": b.Invoice, "clinical": b.ClinicalRaw}
				return s.audit(r.Context(), tx, p, "revenue.claims.context_read", "claim_case", c.ID)
			}
			_, missing, e := s.source(r.Context(), tx, c, b)
			if e != nil {
				return e
			}
			if suffix == "/deficiencies" {
				value = map[string]any{"items": missing, "ready": len(missing) == 0}
				return s.audit(r.Context(), tx, p, "revenue.claims.deficiencies_read", "claim_case", c.ID)
			}
			codings := []ClaimCoding{}
			docs := []ClaimDocument{}
			groupers := []ClaimGrouper{}
			packets := []ClaimPacket{}
			handoffs := []ClaimHandoff{}
			outcomes := []ClaimOutcome{}
			history := []ClaimHistory{}
			for _, v := range []struct {
				target any
				order  string
			}{{&codings, "created_at,id"}, {&docs, "created_at,id"}, {&groupers, "created_at,id"}, {&packets, "revision,id"}, {&handoffs, "attempt,id"}, {&outcomes, "created_at,id"}, {&history, "occurred_at,id"}} {
				if e = tx.Where("facility_id=? AND case_id=?", p.FacilityID, c.ID).Order(v.order).Limit(501).Find(v.target).Error; e != nil {
					return e
				}
			}
			value = map[string]any{"item": c, "codings": codings, "documents": docs, "groupers": groupers, "packets": packets, "handoffs": handoffs, "outcomes": outcomes, "history": history, "deficiencies": missing, "ready": len(missing) == 0, "detail_limit": 500}
			return s.audit(r.Context(), tx, p, "revenue.claims.case_read", "claim_case", c.ID)
		})
		if e != nil {
			clFailure(w, e)
			return
		}
		revRespond(w, 200, value)
	}
}
func (s *ClaimsService) exportHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := revPrincipal(w, r)
	if !ok {
		return
	}
	var value any
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if e := s.lock(r.Context(), tx, p); e != nil {
			return e
		}
		v, e := s.packet(r.Context(), tx, p.FacilityID, r.PathValue("id"))
		if e != nil {
			return e
		}
		if _, _, e = s.boundCase(r.Context(), tx, p, v.CaseID, nil); e != nil {
			return e
		}
		if v.Status != "reviewed" {
			return clConflict("Hanya paket reviewed dapat diekspor untuk handoff.")
		}
		if clHash(v.Content) != v.SHA256 {
			return clConflict("Hash konten paket tidak cocok; ekspor dihentikan.")
		}
		value = map[string]any{"packet": v, "sha256": v.SHA256, "delivery": map[string]any{"mode": "manual_handoff", "external_delivery_verified": false}}
		return s.audit(r.Context(), tx, p, "revenue.claims.packet_exported", "claim_packet", v.ID)
	})
	if e != nil {
		clFailure(w, e)
		return
	}
	w.Header().Set("Content-Disposition", "attachment; filename=aluraya-claim-packet.json")
	revRespond(w, 200, value)
}
