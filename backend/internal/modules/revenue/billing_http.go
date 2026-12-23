package revenue

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	amount "aluraya/backend/internal/platform/decimal"
	"aluraya/backend/internal/platform/httpserver"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"gorm.io/gorm"
	"html"
	"io"
	"net/http"
	"strings"
	"time"
)

func (s *BillingService) RegisterRoutes(mux *http.ServeMux, a identityapi.Access) {
	const prefix = "/api/v1/revenue/billing/"
	mux.Handle("GET /api/v1/finance/receivable-aging", a.Require("finance.read")(http.HandlerFunc(s.receivableAgingHTTP)))
	mux.Handle("GET /api/v1/finance/payer-receivables", a.Require("finance.read")(http.HandlerFunc(s.payerReceivablesHTTP)))
	for _, kind := range []string{"capabilities", "references", "worklist", "invoices", "package-groups", "shifts", "payments", "deposits", "adjustments", "refunds", "reconciliation"} {
		mux.Handle("GET "+prefix+kind, a.Require("billing.read")(s.listHTTP(kind)))
	}
	for _, path := range []string{"invoices/{id}", "invoices/{id}/context", "invoices/{id}/return-valuation", "shifts/{id}", "payments/{id}", "refunds/{id}", "receipts/{id}"} {
		mux.Handle("GET "+prefix+path, a.Require("billing.read")(s.detailHTTP(path)))
	}
	mux.Handle("POST "+prefix+"payment-splits", a.Require("billing.write")(s.mutateHTTP("payment-splits")))
	for _, path := range []string{"invoices", "invoices/{id}/issue", "invoices/{id}/void", "package-groups", "shifts", "shifts/{id}/close", "shifts/{id}/recount", "payments", "payments/{id}/dispatch", "payments/{id}/reconcile", "payments/{id}/cancel", "deposit-applications", "adjustments", "refunds", "refunds/{id}/execute", "refunds/{id}/dispatch", "refunds/{id}/reconcile"} {
		mux.Handle("POST "+prefix+path, a.Require("billing.write")(s.mutateHTTP(path)))
	}
	for _, path := range []string{"package-groups/{id}/approve", "package-groups/{id}/reject", "shifts/{id}/approve-close", "shifts/{id}/return-close", "adjustments/{id}/approve", "adjustments/{id}/reject", "refunds/{id}/approve", "refunds/{id}/reject"} {
		mux.Handle("POST "+prefix+path, a.Require("billing.review")(s.mutateHTTP(path)))
	}
	mux.Handle("POST "+prefix+"return-adjustments", a.Require("billing.return_credit.write")(s.mutateHTTP("return-adjustments")))
	for _, action := range []string{"approve", "reject"} {
		path := "return-adjustments/{id}/" + action
		mux.Handle("POST "+prefix+path, a.Require("billing.return_credit.review")(s.mutateHTTP(path)))
	}
	for _, path := range []string{"cashier/shifts", "cashier/shifts/{id}/close", "cashier/shifts/{id}/recount", "cashier/payments", "cashier/payment-splits"} {
		mux.Handle("POST "+prefix+path, a.Require("billing.cashier.write")(s.mutateHTTP(path)))
	}
	for _, path := range []string{"cashier/shifts/{id}/approve-close", "cashier/shifts/{id}/return-close"} {
		mux.Handle("POST "+prefix+path, a.Require("billing.shift.review")(s.mutateHTTP(path)))
	}
	s.registerPaymentMethodRoutes(mux, a)
	mux.Handle("GET "+prefix+"ready-to-bill", a.Require("billing.read")(http.HandlerFunc(s.readyToBillHTTP)))
	s.registerEpisodeReview(mux, a, prefix)
	mux.Handle("POST "+prefix+"invoices/{id}/prints", a.Require("billing.read")(s.printHTTP("invoice")))
	mux.Handle("POST "+prefix+"receipts/{id}/prints", a.Require("billing.read")(s.printHTTP("receipt")))
	mux.Handle("GET "+prefix+"shifts/{id}/history", a.Require("billing.read")(http.HandlerFunc(s.shiftHistory)))
	mux.Handle("POST "+prefix+"invoice-operations", a.Require("billing.invoice.write")(s.mutateHTTP("invoice-operations")))
	mux.Handle("POST "+prefix+"invoice-operations/{id}/issue", a.Require("billing.invoice.write")(s.mutateHTTP("invoice-operations/{id}/issue")))
	mux.Handle("POST "+prefix+"invoice-operations/{id}/void", a.Require("billing.invoice_void.write")(s.mutateHTTP("invoice-operations/{id}/void")))
	for _, action := range []string{"approve", "reject"} {
		path := "draft-voids/{id}/" + action
		mux.Handle("POST "+prefix+path, a.Require("billing.invoice_void.review")(s.mutateHTTP(path)))
	}
	mux.Handle("GET "+prefix+"draft-voids", a.Require("billing.invoice_void.review")(http.HandlerFunc(s.listDraftVoidQueue)))
	mux.Handle("GET "+prefix+"invoice-sources/{id}/context", a.Require("billing.read")(http.HandlerFunc(s.invoiceSourceContext)))
	mux.Handle("POST "+prefix+"invoice-patient-lookup", a.Require("billing.invoice.write")(http.HandlerFunc(s.billingPatientLookup)))
	mux.Handle("POST "+prefix+"cashier-patient-lookup", a.Require("billing.cashier.write")(http.HandlerFunc(s.billingPatientLookup)))
	mux.Handle("GET "+prefix+"pharmacy-returns", a.Require("billing.read")(http.HandlerFunc(s.listFinancialReturns)))
	mux.Handle("GET "+prefix+"pharmacy-returns/{id}/invoices", a.Require("billing.read")(http.HandlerFunc(s.returnInvoiceCandidates)))
	mux.HandleFunc("POST "+prefix+"provider-events/{provider}", s.providerHTTP)
}
func bFailure(w http.ResponseWriter, e error) {
	var p *billingProblem
	if errors.As(e, &p) {
		revRespond(w, p.Status, map[string]any{"error": map[string]string{"code": p.Code, "message": p.Message}})
		return
	}
	if errors.Is(e, gorm.ErrRecordNotFound) {
		revRespond(w, 404, map[string]any{"error": map[string]string{"code": "BILLING_NOT_FOUND", "message": "Dokumen billing tidak ditemukan pada fasilitas ini."}})
		return
	}
	var owner *revenueProblem
	if errors.As(e, &owner) {
		revRespond(w, owner.Status, map[string]any{"error": map[string]string{"code": owner.Code, "message": owner.Message}})
		return
	}
	var hp interface{ HTTPStatus() int }
	if errors.As(e, &hp) {
		revRespond(w, hp.HTTPStatus(), map[string]any{"error": map[string]string{"code": "BILLING_OWNER_REJECTED", "message": e.Error()}})
		return
	}
	var state interface{ SQLState() string }
	if errors.As(e, &state) && (state.SQLState() == "23505" || state.SQLState() == "23503" || state.SQLState() == "23514") {
		revRespond(w, 409, map[string]any{"error": map[string]string{"code": "BILLING_CONSTRAINT", "message": "Sumber, status atau saldo berubah; periksa dokumen terkini."}})
		return
	}
	revRespond(w, 503, map[string]any{"error": map[string]string{"code": "BILLING_UNAVAILABLE", "message": "Pencatatan billing belum selesai; rekonsiliasi hasil dan gunakan key yang sama sebelum mencoba ulang."}})
}
func bPrincipal(w http.ResponseWriter, r *http.Request) (identityapi.Principal, bool) {
	p, ok := identityapi.PrincipalFromContext(r.Context())
	if !ok {
		bFailure(w, &billingProblem{401, "UNAUTHENTICATED", "Silakan masuk."})
	}
	return p, ok
}
func (s *BillingService) mutateHTTP(path string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := bPrincipal(w, r)
		if !ok {
			return
		}
		ctx := r.Context()
		id := strings.ToLower(r.PathValue("id"))
		request := httpserver.RequestID(ctx)
		var input any
		var key string
		var guard func(*gorm.DB) error
		var fn func(*gorm.DB) (any, error)
		switch path {
		case "invoices", "invoice-operations":
			var in BillingInvoiceInput
			if !revDecode(w, r, &in) {
				return
			}
			if path == "invoice-operations" && (len(in.ChargeIDs) == 0 || len(in.PackageGroupIDs) != 0) {
				bFailure(w, bInvalid("Petugas invoice terbatas pada charge langsung, tanpa grup paket."))
				return
			}
			input = in
			key = in.IdempotencyKey
			guard = func(tx *gorm.DB) error { return s.guardContext(ctx, tx, p, in.BillingContext) }
			fn = func(tx *gorm.DB) (any, error) { return s.createInvoice(ctx, tx, p, in, request) }
		case "package-groups":
			var in BillingPackageInput
			if !revDecode(w, r, &in) {
				return
			}
			input = in
			key = in.IdempotencyKey
			guard = func(tx *gorm.DB) error { return s.guardContext(ctx, tx, p, in.BillingContext) }
			fn = func(tx *gorm.DB) (any, error) { return s.createPackage(ctx, tx, p, in, request) }
		case "shifts", "shifts/{id}/close", "shifts/{id}/recount", "shifts/{id}/approve-close", "shifts/{id}/return-close", "cashier/shifts", "cashier/shifts/{id}/close", "cashier/shifts/{id}/recount", "cashier/shifts/{id}/approve-close", "cashier/shifts/{id}/return-close":
			var in BillingShiftInput
			if !revDecode(w, r, &in) {
				return
			}
			input = in
			key = in.IdempotencyKey
			if path == "shifts" || path == "cashier/shifts" {
				fn = func(tx *gorm.DB) (any, error) { return s.createShift(ctx, tx, p, in, request) }
			} else {
				parts := strings.Split(path, "/")
				action := parts[len(parts)-1]
				guard = func(tx *gorm.DB) error {
					v, e := s.shift(ctx, tx, p.FacilityID, id)
					if e != nil {
						return e
					}
					if (action == "close" || action == "recount") && v.OpenedBy != p.ID {
						return bForbidden("Hanya pemilik shift dapat mengajukan hitungan kas.")
					}
					if (action == "approve-close" || action == "return-close") && v.OpenedBy == p.ID {
						return bForbidden("Review closing memerlukan reviewer berbeda.")
					}
					return nil
				}
				fn = func(tx *gorm.DB) (any, error) {
					return s.shiftAction(ctx, tx, p, id, action, in, request)
				}
			}
		case "payments", "cashier/payments":
			var in BillingPaymentInput
			if !revDecode(w, r, &in) {
				return
			}
			if path == "cashier/payments" && (in.Kind != "invoice" || in.Party != "patient" || !(in.Method == "cash" || in.Method == "digital" && in.Channel != "") || in.InvoiceID == nil || !revUUID.MatchString(*in.InvoiceID) || in.ShiftID == nil || !revUUID.MatchString(*in.ShiftID)) {
				bFailure(w, bInvalid("Kasir hanya menerima pembayaran tunai atau non-tunai manual bagian pasien untuk invoice dan shift yang sah."))
				return
			}
			input = in
			key = in.IdempotencyKey
			guard = func(tx *gorm.DB) error { return s.guardContext(ctx, tx, p, in.BillingContext) }
			fn = func(tx *gorm.DB) (any, error) { return s.createPayment(ctx, tx, p, in, request) }
		case "payment-splits", "cashier/payment-splits":
			var in BillingSplitPaymentInput
			if !revDecode(w, r, &in) {
				return
			}
			if path == "cashier/payment-splits" && (in.ShiftID == nil || !revUUID.MatchString(*in.ShiftID)) {
				bFailure(w, bInvalid("Kasir memerlukan shift yang sah untuk pembayaran gabungan."))
				return
			}
			input = in
			key = in.IdempotencyKey
			guard = func(tx *gorm.DB) error { return s.guardContext(ctx, tx, p, in.BillingContext) }
			fn = func(tx *gorm.DB) (any, error) { return s.createSplitPayment(ctx, tx, p, in, request) }
		case "deposit-applications":
			var in BillingDepositInput
			if !revDecode(w, r, &in) {
				return
			}
			input = in
			key = in.IdempotencyKey
			guard = func(tx *gorm.DB) error { return s.guardContext(ctx, tx, p, in.BillingContext) }
			fn = func(tx *gorm.DB) (any, error) { return s.applyDeposit(ctx, tx, p, in, request) }
		case "adjustments", "return-adjustments":
			var in BillingAdjustmentInput
			if !revDecode(w, r, &in) {
				return
			}
			if path == "return-adjustments" && (in.Kind != "credit" || in.PharmacyReturnID == nil || !revUUID.MatchString(*in.PharmacyReturnID)) {
				bFailure(w, bInvalid("Pengajuan terbatas pada credit note yang memiliki ID retur farmasi sah."))
				return
			}
			input = in
			key = in.IdempotencyKey
			guard = func(tx *gorm.DB) error { return s.guardContext(ctx, tx, p, in.BillingContext) }
			fn = func(tx *gorm.DB) (any, error) { return s.createAdjustment(ctx, tx, p, in, request) }
		case "refunds":
			var in BillingRefundInput
			if !revDecode(w, r, &in) {
				return
			}
			input = in
			key = in.IdempotencyKey
			guard = func(tx *gorm.DB) error { return s.guardContext(ctx, tx, p, in.BillingContext) }
			fn = func(tx *gorm.DB) (any, error) { return s.createRefund(ctx, tx, p, in, request) }
		case "refunds/{id}/execute":
			var in BillingRefundExecuteInput
			if !revDecode(w, r, &in) {
				return
			}
			input = in
			key = in.IdempotencyKey
			guard = func(tx *gorm.DB) error { return s.guardContext(ctx, tx, p, in.BillingContext) }
			fn = func(tx *gorm.DB) (any, error) { return s.executeRefund(ctx, tx, p, id, in, request) }
		default:
			var in BillingAction
			if !revDecode(w, r, &in) {
				return
			}
			input = in
			key = in.IdempotencyKey
			guard = func(tx *gorm.DB) error { return s.guardContext(ctx, tx, p, in.BillingContext) }
			parts := strings.Split(path, "/")
			action := parts[len(parts)-1]
			if (parts[0] == "payments" || parts[0] == "refunds") && (action == "dispatch" || action == "reconcile") {
				kind := "payment"
				if parts[0] == "refunds" {
					kind = "refund"
				}
				data, replay, e := s.dispatch(ctx, p, id, kind, action, in, request)
				if e != nil {
					bFailure(w, e)
					return
				}
				status := 201
				if replay {
					status = 200
				}
				revRespond(w, status, json.RawMessage(data))
				return
			}
			switch parts[0] {
			case "invoice-operations":
				if action == "void" {
					if in.Version < 1 {
						bFailure(w, bInvalid("Versi invoice wajib diisi."))
						return
					}
					guard = func(tx *gorm.DB) error {
						invoice, _, e := s.invoicePatient(ctx, tx, p, id, in.BillingContext)
						if e != nil {
							return e
						}
						// Keep replay available after approval, while denying issued,
						// other-author, and package invoices even on replay.
						if invoice.CreatedBy != p.ID || invoice.IssuedAt != nil || (invoice.Status != "draft" && invoice.Status != "void") {
							return bForbidden("Pembatalan terbatas pada draft invoice sendiri yang belum pernah diterbitkan.")
						}
						var totalLines, nonChargeLines int64
						lines := tx.Model(&BillingInvoiceLine{}).Where("facility_id=? AND invoice_id=?", p.FacilityID, id)
						if e = lines.Count(&totalLines).Error; e != nil {
							return e
						}
						if e = tx.Model(&BillingInvoiceLine{}).Where("facility_id=? AND invoice_id=? AND (kind<>'charge' OR charge_id IS NULL OR package_group_id IS NOT NULL)", p.FacilityID, id).Count(&nonChargeLines).Error; e != nil {
							return e
						}
						if totalLines == 0 || nonChargeLines != 0 {
							return bForbidden("Pembatalan terbatas pada invoice charge langsung.")
						}
						return nil
					}
					fn = func(tx *gorm.DB) (any, error) {
						invoice, e := s.invoice(ctx, tx, p.FacilityID, id)
						if e != nil {
							return nil, e
						}
						if invoice.Status != "draft" {
							return nil, bConflict("Invoice bukan draft yang dapat diajukan pembatalan.")
						}
						return s.createAdjustment(ctx, tx, p, BillingAdjustmentInput{BillingAction: in, InvoiceID: id, Kind: "void"}, request)
					}
					break
				}
				guard = func(tx *gorm.DB) error {
					if e := s.guardContext(ctx, tx, p, in.BillingContext); e != nil {
						return e
					}
					if _, e := s.invoice(ctx, tx, p.FacilityID, id); e != nil {
						return e
					}
					var count int64
					if e := tx.Model(&BillingInvoiceLine{}).Where("facility_id=? AND invoice_id=? AND kind='package'", p.FacilityID, id).Count(&count).Error; e != nil {
						return e
					}
					if count != 0 {
						return bForbidden("Penerbitan terbatas pada invoice tanpa baris paket.")
					}
					return nil
				}
				fn = func(tx *gorm.DB) (any, error) { return s.issueInvoice(ctx, tx, p, id, in, request) }
			case "invoices":
				if action == "issue" {
					fn = func(tx *gorm.DB) (any, error) { return s.issueInvoice(ctx, tx, p, id, in, request) }
				} else {
					fn = func(tx *gorm.DB) (any, error) {
						return s.createAdjustment(ctx, tx, p, BillingAdjustmentInput{BillingAction: in, InvoiceID: id, Kind: "void"}, request)
					}
				}
			case "package-groups":
				fn = func(tx *gorm.DB) (any, error) { return s.decidePackage(ctx, tx, p, id, action, in, request) }
			case "payments":
				fn = func(tx *gorm.DB) (any, error) { return s.cancelPayment(ctx, tx, p, id, in, request) }
			case "adjustments":
				fn = func(tx *gorm.DB) (any, error) { return s.decideAdjustment(ctx, tx, p, id, action, in, request) }
			case "draft-voids":
				// Always recheck the scoped target and both independent actors before
				// returning a cached idempotent result, not only before mutation.
				guard = func(tx *gorm.DB) error {
					_, e := s.draftVoidReviewScope(ctx, tx, p, id, in.BillingContext)
					return e
				}
				fn = func(tx *gorm.DB) (any, error) {
					invoice, e := s.draftVoidReviewScope(ctx, tx, p, id, in.BillingContext)
					if e != nil {
						return nil, e
					}
					if invoice.Status != "draft" {
						return nil, bConflict("Keputusan baru hanya untuk invoice draft.")
					}
					return s.decideAdjustment(ctx, tx, p, id, action, in, request)
				}
			case "return-adjustments":
				guard = func(tx *gorm.DB) error {
					if e := s.guardContext(ctx, tx, p, in.BillingContext); e != nil {
						return e
					}
					v, e := s.adjustment(ctx, tx, p.FacilityID, id)
					if e != nil {
						return e
					}
					if v.Kind != "credit" || v.PharmacyReturnID == nil || !revUUID.MatchString(*v.PharmacyReturnID) {
						return bForbidden("Keputusan terbatas pada credit note retur farmasi.")
					}
					return nil
				}
				fn = func(tx *gorm.DB) (any, error) { return s.decideAdjustment(ctx, tx, p, id, action, in, request) }
			case "refunds":
				fn = func(tx *gorm.DB) (any, error) { return s.decideRefund(ctx, tx, p, id, action, in, request) }
			}
		}
		if fn == nil {
			bFailure(w, bInvalid("Aksi billing tidak tersedia."))
			return
		}
		// Preserve the same idempotency namespace if the same user changes role
		// and retries the original request through the restricted cashier route.
		operationPath := strings.TrimPrefix(path, "cashier/")
		if operationPath == "invoice-operations" {
			operationPath = "invoices"
		}
		if operationPath == "invoice-operations/{id}/issue" {
			operationPath = "invoices/{id}/issue"
		}
		if operationPath == "invoice-operations/{id}/void" {
			operationPath = "invoices/{id}/void"
		}
		if strings.HasPrefix(operationPath, "draft-voids/{id}/") {
			operationPath = "adjustments/{id}/" + strings.TrimPrefix(operationPath, "draft-voids/{id}/")
		}
		data, replay, e := s.operation(ctx, p, operationPath+":"+id, key, input, guard, fn)
		if e != nil {
			bFailure(w, e)
			return
		}
		status := 201
		if replay {
			status = 200
		}
		revRespond(w, status, json.RawMessage(data))
	}
}
func (s *BillingService) listHTTP(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := bPrincipal(w, r)
		if !ok {
			return
		}
		limit, offset, e := chargePage(r)
		if e != nil {
			bFailure(w, e)
			return
		}
		var result any
		e = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			if e := s.lock(r.Context(), tx, p); e != nil {
				return e
			}
			var e error
			result, e = s.list(r.Context(), tx, p, kind, r, limit, offset)
			if e != nil {
				return e
			}
			return s.event(r.Context(), tx, p, kind+"_read", kind, "", 0, nil, httpserver.RequestID(r.Context()))
		})
		if e != nil {
			bFailure(w, e)
			return
		}
		revRespond(w, 200, result)
	}
}
func (s *BillingService) list(ctx context.Context, tx *gorm.DB, p identityapi.Principal, kind string, r *http.Request, limit, offset int) (any, error) {
	if kind == "capabilities" {
		configured := s.ports.Gateway != nil && revCode.MatchString(s.ports.Provider)
		return map[string]any{"provider": s.ports.Provider, "configured": configured, "digital_payment": configured, "digital_refund": configured}, nil
	}
	if kind == "references" {
		k := r.URL.Query().Get("kind")
		at := s.now()
		if raw := r.URL.Query().Get("at"); raw != "" {
			var e error
			at, e = time.Parse(time.RFC3339Nano, raw)
			if e != nil {
				return nil, bInvalid("Waktu referensi paket tidak sah.")
			}
		}
		var rows any
		switch k {
		case "package":
			var v []Package
			if e := applicable(tx.WithContext(ctx), today(at)).Where("facility_id=?", p.FacilityID).Order("code,id").Limit(limit + 1).Offset(offset).Find(&v).Error; e != nil {
				return nil, e
			}
			rows = v
		case "guarantor":
			var v []Guarantor
			if e := tx.Where("facility_id=? AND active", p.FacilityID).Order("code,id").Limit(limit + 1).Offset(offset).Find(&v).Error; e != nil {
				return nil, e
			}
			rows = v
		default:
			return nil, bInvalid("Referensi billing hanya package/guarantor.")
		}
		return bPage(rows, limit, offset), nil
	}
	q := tx.WithContext(ctx).Where("facility_id=?", p.FacilityID)
	if patient := r.URL.Query().Get("patient_id"); patient != "" {
		if !revUUID.MatchString(patient) || s.ports.MPIReferenceGroups == nil {
			return nil, bInvalid("Filter pasien tidak sah.")
		}
		ids, e := s.ports.MPIReferenceGroups.ResolveReferenceIDs(ctx, tx, p.FacilityID, patient)
		if e != nil {
			return nil, e
		}
		if kind == "adjustments" {
			q = q.Where("invoice_id IN(SELECT id FROM revenue.billing_invoices WHERE facility_id=? AND(original_patient_id IN ? OR canonical_patient_id IN ?))", p.FacilityID, ids, ids)
		} else if kind == "shifts" {
			return nil, bInvalid("Daftar shift tidak memakai filter pasien.")
		} else {
			q = q.Where("(original_patient_id IN ? OR canonical_patient_id IN ?)", ids, ids)
		}
	}
	if kind == "worklist" {
		return s.filteredWorklist(ctx, tx, p, q, r, limit, offset)
	}
	if invoice := r.URL.Query().Get("invoice_id"); invoice != "" {
		if !revUUID.MatchString(invoice) {
			return nil, bInvalid("Filter invoice tidak sah.")
		}
		if kind == "invoices" || kind == "reconciliation" {
			q = q.Where("id=?", invoice)
		} else if kind == "payments" || kind == "adjustments" || kind == "refunds" || kind == "deposits" {
			q = q.Where("invoice_id=?", invoice)
		} else {
			return nil, bInvalid("Filter invoice tidak berlaku pada daftar ini.")
		}
	}
	if service := r.URL.Query().Get("service"); service != "" {
		if kind != "invoices" || (service != "outpatient" && service != "emergency" && service != "inpatient" && service != "unknown") {
			return nil, bInvalid("Filter layanan hanya untuk invoice: outpatient, emergency, inpatient atau unknown.")
		}
		q = q.Where("service_kind=?", service)
	}
	status := r.URL.Query().Get("status")
	if status != "" {
		q = q.Where("status=?", status)
	}
	if kind == "shifts" {
		if values, ok := r.URL.Query()["mine"]; ok {
			if len(values) != 1 || (values[0] != "true" && values[0] != "false") {
				return nil, bInvalid("Filter shift milik saya harus true atau false.")
			}
			if values[0] == "true" {
				q = q.Where("opened_by=?", p.ID)
			}
		}
	}
	switch kind {
	case "invoices":
		var rows []BillingInvoice
		if e := q.Order("created_at DESC,id").Limit(limit + 1).Offset(offset).Find(&rows).Error; e != nil {
			return nil, e
		}
		return bPage(rows, limit, offset), nil
	case "package-groups":
		var rows []BillingPackageGroup
		if e := q.Order("created_at DESC,id").Limit(limit + 1).Offset(offset).Find(&rows).Error; e != nil {
			return nil, e
		}
		return bPage(rows, limit, offset), nil
	case "shifts":
		var rows []BillingShift
		if e := q.Order("opened_at DESC,id").Limit(limit + 1).Offset(offset).Find(&rows).Error; e != nil {
			return nil, e
		}
		return bPage(rows, limit, offset), nil
	case "payments":
		var rows []BillingPayment
		if e := q.Order("created_at DESC,id").Limit(limit + 1).Offset(offset).Find(&rows).Error; e != nil {
			return nil, e
		}
		return bPage(rows, limit, offset), nil
	case "adjustments":
		var rows []BillingAdjustment
		if e := q.Order("created_at DESC,id").Limit(limit + 1).Offset(offset).Find(&rows).Error; e != nil {
			return nil, e
		}
		return bPage(rows, limit, offset), nil
	case "refunds":
		var rows []BillingRefund
		if e := q.Order("created_at DESC,id").Limit(limit + 1).Offset(offset).Find(&rows).Error; e != nil {
			return nil, e
		}
		return bPage(rows, limit, offset), nil
	case "deposits":
		var rows []BillingPayment
		if e := q.Where("kind='deposit' AND status='confirmed'").Order("created_at DESC,id").Limit(limit + 1).Offset(offset).Find(&rows).Error; e != nil {
			return nil, e
		}
		more := len(rows) > limit
		if more {
			rows = rows[:limit]
		}
		items := []map[string]any{}
		for _, row := range rows {
			v, e := s.depositBalance(ctx, tx, row)
			if e != nil {
				return nil, e
			}
			items = append(items, v)
		}
		return map[string]any{"items": items, "limit": limit, "offset": offset, "has_more": more}, nil
	case "reconciliation":
		if id := r.URL.Query().Get("invoice_id"); id != "" {
			return s.reconciliation(ctx, tx, p.FacilityID, id)
		}
		var rows []BillingInvoice
		if e := q.Order("created_at DESC,id").Limit(limit + 1).Offset(offset).Find(&rows).Error; e != nil {
			return nil, e
		}
		more := len(rows) > limit
		if more {
			rows = rows[:limit]
		}
		items := []map[string]any{}
		consistent := true
		for _, row := range rows {
			v, e := s.reconciliation(ctx, tx, p.FacilityID, row.ID)
			if e != nil {
				return nil, e
			}
			items = append(items, v)
			if v["consistent"] != true {
				consistent = false
			}
		}
		return map[string]any{"items": items, "limit": limit, "offset": offset, "has_more": more, "consistent": consistent, "scope": "selected_page", "posting_status": "native_pending"}, nil
	}
	return nil, bInvalid("Daftar billing tidak tersedia.")
}
func bPage(rows any, limit, offset int) map[string]any {
	raw := bRaw(rows)
	var items []json.RawMessage
	_ = json.Unmarshal(raw, &items)
	if items == nil {
		items = []json.RawMessage{}
	}
	more := len(items) > limit
	if more {
		items = items[:limit]
	}
	return map[string]any{"items": items, "limit": limit, "offset": offset, "has_more": more}
}
func (s *BillingService) detailHTTP(path string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := bPrincipal(w, r)
		if !ok {
			return
		}
		var result any
		var document string
		e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			ctx := r.Context()
			if e := s.lock(ctx, tx, p); e != nil {
				return e
			}
			id := strings.ToLower(r.PathValue("id"))
			if !revUUID.MatchString(id) {
				return bInvalid("ID dokumen wajib UUID.")
			}
			switch path {
			case "invoices/{id}", "invoices/{id}/context":
				v, e := s.invoiceRead(ctx, tx, p.FacilityID, id)
				if e != nil {
					return e
				}
				result = v
			case "invoices/{id}/return-valuation":
				invoice, e := s.invoice(ctx, tx, p.FacilityID, id)
				if e != nil {
					return e
				}
				raw, e := s.returnValuation(ctx, tx, p, invoice, r.URL.Query().Get("return_id"), "", amount.Decimal{}, amount.Decimal{}, "00000000-0000-0000-0000-000000000000", true)
				if e != nil {
					return e
				}
				var v map[string]any
				_ = json.Unmarshal(raw, &v)
				v["return_snapshot"] = json.RawMessage(raw)
				result = v
			case "payments/{id}":
				v, e := s.paymentRead(ctx, tx, p.FacilityID, id)
				if e != nil {
					return e
				}
				payment := v["item"].(BillingPayment)
				patient, e := s.ports.MPIIdentitySnapshots.SnapshotReference(ctx, tx, p.FacilityID, payment.OriginalPatientID)
				if e != nil {
					return e
				}
				v["patient"] = patient
				result = v
			case "refunds/{id}":
				v, e := s.refund(ctx, tx, p.FacilityID, id)
				if e != nil {
					return e
				}
				patient, e := s.ports.MPIIdentitySnapshots.SnapshotReference(ctx, tx, p.FacilityID, v.OriginalPatientID)
				if e != nil {
					return e
				}
				result = map[string]any{"item": v, "patient": patient}
			case "shifts/{id}":
				v, e := s.shift(ctx, tx, p.FacilityID, id)
				if e != nil {
					return e
				}
				totals, e := s.shiftTotals(ctx, tx, v)
				if e != nil {
					return e
				}
				payments := []BillingPayment{}
				refunds := []BillingRefund{}
				if e = tx.Where("facility_id=? AND shift_id=?", p.FacilityID, id).Order("created_at,id").Find(&payments).Error; e != nil {
					return e
				}
				if e = tx.Where("facility_id=? AND shift_id=?", p.FacilityID, id).Order("created_at,id").Find(&refunds).Error; e != nil {
					return e
				}
				result = map[string]any{"item": v, "totals": totals, "payments": payments, "refunds": refunds}
			case "receipts/{id}":
				var receipt BillingReceipt
				if e := tx.Where("facility_id=? AND id=?", p.FacilityID, id).Take(&receipt).Error; e != nil {
					return e
				}
				var payment BillingPayment
				if e := json.Unmarshal(receipt.Snapshot, &payment); e != nil {
					return e
				}
				esc := html.EscapeString
				document = fmt.Sprintf("<!doctype html><html lang=\"id\"><meta charset=\"utf-8\"><title>Kwitansi %s</title><body><h1>Aluraya · Kwitansi</h1><dl><dt>Nomor</dt><dd>%s</dd><dt>Metode / pihak</dt><dd>%s / %s</dd><dt>Jumlah IDR</dt><dd>%s</dd><dt>Referensi receipt</dt><dd>%s</dd><dt>Waktu konfirmasi</dt><dd>%s</dd></dl><p>Kwitansi pencatatan pembayaran. Bukan bukti GL posted atau tanda tangan tersertifikasi.</p></body></html>", esc(receipt.Number), esc(receipt.Number), esc(receipt.Method), esc(receipt.Party), esc(receipt.Amount.String()), esc(receipt.ID), esc(receipt.CreatedAt.Format("2006-01-02 15:04:05Z07:00")))
			}
			return s.event(ctx, tx, p, "document_read", "billing_document", id, 0, nil, httpserver.RequestID(ctx))
		})
		if e != nil {
			bFailure(w, e)
			return
		}
		if document != "" {
			w.Header().Set("Cache-Control", "private, no-store")
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			_, _ = io.WriteString(w, document)
			return
		}
		revRespond(w, 200, result)
	}
}
func (s *BillingService) reconciliation(ctx context.Context, tx *gorm.DB, fac, id string) (map[string]any, error) {
	invoice, e := s.invoice(ctx, tx, fac, id)
	if e != nil {
		return nil, e
	}
	balance, e := s.balance(ctx, tx, invoice)
	if e != nil {
		return nil, e
	}
	var lines []BillingInvoiceLine
	if e = tx.Where("facility_id=? AND invoice_id=?", fac, id).Find(&lines).Error; e != nil {
		return nil, e
	}
	var patient, payer amount.Decimal
	for _, line := range lines {
		patient, e = patient.Add(line.PatientAmount)
		if e != nil {
			return nil, e
		}
		payer, e = payer.Add(line.PayerAmount)
		if e != nil {
			return nil, e
		}
	}
	issues := []string{}
	if patient.Cmp(invoice.PatientAmount) != 0 || payer.Cmp(invoice.PayerAmount) != 0 {
		issues = append(issues, "invoice_line_total_mismatch")
	}
	if balance.PatientCredit.Cmp(invoice.PatientAmount) > 0 || balance.PayerCredit.Cmp(invoice.PayerAmount) > 0 {
		issues = append(issues, "credit_exceeds_source")
	}
	if balance.PatientPaid.Sign() < 0 || balance.PayerPaid.Sign() < 0 {
		issues = append(issues, "refund_exceeds_allocation")
	}
	var bindingCount int64
	if e = tx.Model(&BillingBinding{}).Where("facility_id=? AND invoice_id=? AND active", fac, id).Count(&bindingCount).Error; e != nil {
		return nil, e
	}
	if invoice.Status != "void" && bindingCount == 0 {
		issues = append(issues, "missing_active_source_binding")
	}
	return map[string]any{"invoice_id": invoice.ID, "number": invoice.Number, "balance": balance, "consistent": len(issues) == 0, "issues": issues, "scope": "selected_invoice", "posting_status": "native_pending", "ar_mapping_id": invoice.ARMappingID}, nil
}
func (s *BillingService) providerHTTP(w http.ResponseWriter, r *http.Request) {
	if s.ports.VerifyProviderEvent == nil {
		bFailure(w, bUnavailable("Callback provider belum dikonfigurasi."))
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 128<<10)
	body, e := io.ReadAll(r.Body)
	if e != nil {
		bFailure(w, bInvalid("Payload callback terlalu besar/tidak terbaca."))
		return
	}
	event, e := s.ports.VerifyProviderEvent(r.Context(), r.PathValue("provider"), r.Header, body)
	if e != nil {
		bFailure(w, &billingProblem{401, "INVALID_PROVIDER_SIGNATURE", "Callback provider tidak dapat diverifikasi."})
		return
	}
	result, replay, e := s.providerEvent(r.Context(), r.PathValue("provider"), event, httpserver.RequestID(r.Context()))
	if e != nil {
		bFailure(w, e)
		return
	}
	status := 201
	if replay {
		status = 200
	}
	revRespond(w, status, json.RawMessage(result))
}
