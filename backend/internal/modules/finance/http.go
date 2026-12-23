package finance

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/httpserver"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"io"
	"mime"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var finUUID = regexp.MustCompile(`^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$`)
var accountCode = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)

func (s *Service) RegisterRoutes(mux *http.ServeMux, a identityapi.Access) {
	add := func(m, path, perm string, h http.HandlerFunc) {
		mux.Handle(m+" /api/v1/finance/"+path, a.Require(perm)(h))
	}
	add("GET", "cash-flow", "finance.read", s.cashFlow)
	add("GET", "financial-statements", "finance.read", s.financialStatements)
	add("GET", "account-ledger", "finance.read", s.accountLedger)
	add("GET", "journal-report", "finance.read", s.journalReport)
	add("POST", "reports/{kind}/{id}/prints", "finance.read", s.printReport)
	add("GET", "payroll", "finance.read", s.listPayroll)
	add("GET", "payroll/{id}/funds", "finance.read", s.listPayroll)
	for action, permission := range map[string]string{"accrue": "finance.write", "pay": "finance.write", "approve": "finance.review", "return": "finance.review"} {
		add("POST", "payroll/{id}/"+action, permission, s.payrollAction(action))
	}
	add("GET", "supplier-aging", "finance.read", s.supplierAging)
	add("GET", "fixed-assets", "finance.read", s.listFixedAssets)
	add("POST", "fixed-assets", "finance.write", s.assetAction("submit"))
	add("POST", "fixed-assets/{id}/approve", "finance.review", s.assetAction("approve"))
	add("POST", "fixed-assets/{id}/return", "finance.review", s.assetAction("return"))
	add("GET", "periods/{id}/book-check", "finance.read", s.bookCheck)
	for _, op := range []string{"close", "reopen"} {
		add("POST", "periods/{id}/"+op+"-request", "finance.write", s.bookDecision(op, "request"))
		add("POST", "periods/{id}/"+op+"-approve", "finance.review", s.bookDecision(op, "approve"))
		add("POST", "periods/{id}/"+op+"-return", "finance.review", s.bookDecision(op, "return"))
	}
	add("GET", "procurement", "finance.read", s.listProcurement)
	add("GET", "supplier-documents", "finance.read", s.listSupplierDocuments("list"))
	add("GET", "supplier-documents/receipts", "finance.read", s.listSupplierDocuments("receipts"))
	add("GET", "supplier-documents/returns", "finance.read", s.listSupplierDocuments("returns"))
	add("GET", "supplier-documents/funds", "finance.read", s.listSupplierDocuments("funds"))
	add("POST", "supplier-documents", "finance.write", s.supplierAction("submit"))
	add("POST", "supplier-documents/{id}/approve", "finance.review", s.supplierAction("approve"))
	add("POST", "supplier-documents/{id}/return", "finance.review", s.supplierAction("return"))
	add("GET", "inventory-valuations", "finance.read", s.listInventoryValuations)
	add("GET", "inventory-valuations/{id}/history", "finance.read", s.inventoryValuationHistory)
	add("POST", "inventory-valuations/{id}/submit", "finance.write", s.inventoryValuationAction("submit"))
	add("POST", "inventory-valuations/{id}/approve", "finance.review", s.inventoryValuationAction("approve"))
	add("POST", "inventory-valuations/{id}/return", "finance.review", s.inventoryValuationAction("return"))
	add("GET", "floor-stock", "finance.read", s.listFloorStock)
	add("POST", "floor-stock/{id}/submit", "finance.write", s.floorStockAction("submit"))
	add("POST", "floor-stock/{id}/approve", "finance.review", s.floorStockAction("approve"))
	add("POST", "floor-stock/{id}/return", "finance.review", s.floorStockAction("return"))
	add("GET", "cash-bank-accounts/{id}/reconciliation-worklist", "finance.read", s.bankReconciliationWorklist)
	add("GET", "cash-bank-accounts/{id}/statement-lines/{line_id}/groups", "finance.read", s.listBankStatementGroups)
	add("GET", "cash-bank-accounts/{id}/statement-lines/{line_id}/groups/{group_id}", "finance.read", s.getBankStatementGroup)
	add("GET", "cash-bank-accounts/{id}/statement-lines/{line_id}/groups/{group_id}/history", "finance.read", s.listBankGroupHistory)
	add("POST", "cash-bank-accounts/{id}/statement-lines/{line_id}/groups", "finance.write", s.createBankStatementGroup)
	add("POST", "cash-bank-accounts/{id}/statement-lines/{line_id}/groups/{group_id}/submit", "finance.write", s.bankStatementGroupAction("submit"))
	add("POST", "cash-bank-accounts/{id}/statement-lines/{line_id}/groups/{group_id}/cancel", "finance.write", s.bankStatementGroupAction("cancel"))
	add("POST", "cash-bank-accounts/{id}/statement-lines/{line_id}/groups/{group_id}/approve", "finance.review", s.bankStatementGroupAction("approve"))
	add("POST", "cash-bank-accounts/{id}/statement-lines/{line_id}/groups/{group_id}/return", "finance.review", s.bankStatementGroupAction("return"))
	add("POST", "cash-bank-accounts/{id}/statement-lines/{line_id}/groups/{group_id}/void", "finance.review", s.bankStatementGroupAction("void"))
	add("GET", "cash-bank-accounts/{id}/statement-lines", "finance.read", s.listBankStatementLines)
	add("GET", "cash-bank-accounts/{id}/statement-lines/{line_id}", "finance.read", s.getBankStatementLine)
	add("GET", "cash-bank-accounts/{id}/statement-lines/{line_id}/history", "finance.read", s.listBankStatementHistory)
	add("POST", "cash-bank-accounts/{id}/statement-lines", "finance.write", s.createBankStatementLine)
	add("PATCH", "cash-bank-accounts/{id}/statement-lines/{line_id}", "finance.write", s.patchBankStatementLine)
	add("POST", "cash-bank-accounts/{id}/statement-lines/{line_id}/submit", "finance.write", s.bankStatementAction("submit"))
	add("POST", "cash-bank-accounts/{id}/statement-lines/{line_id}/cancel", "finance.write", s.bankStatementAction("cancel"))
	add("POST", "cash-bank-accounts/{id}/statement-lines/{line_id}/approve", "finance.review", s.bankStatementAction("approve"))
	add("POST", "cash-bank-accounts/{id}/statement-lines/{line_id}/return", "finance.review", s.bankStatementAction("return"))
	add("POST", "cash-bank-accounts/{id}/statement-lines/{line_id}/void", "finance.review", s.bankStatementAction("void"))
	add("GET", "cash-bank-accounts/{id}/cutoff", "finance.read", s.getCashBankCutoff)
	add("GET", "cash-bank-accounts/{id}/cutoff/history", "finance.read", s.listCashBankCutoffHistory)
	add("POST", "cash-bank-accounts/{id}/cutoff", "finance.write", s.createCashBankCutoff)
	add("PATCH", "cash-bank-accounts/{id}/cutoff", "finance.write", s.patchCashBankCutoff)
	add("POST", "cash-bank-accounts/{id}/cutoff/submit", "finance.write", s.cashBankCutoffAction("submit"))
	add("POST", "cash-bank-accounts/{id}/cutoff/approve", "finance.review", s.cashBankCutoffAction("approve"))
	add("POST", "cash-bank-accounts/{id}/cutoff/return", "finance.review", s.cashBankCutoffAction("return"))
	add("POST", "cash-bank-accounts/{id}/cutoff/cancel", "finance.write", s.cashBankCutoffAction("cancel"))
	add("GET", "cash-bank-accounts/{id}/coverage", "finance.read", s.cashBankCoverage)
	add("GET", "cash-bank-accounts/{id}/activity", "finance.read", s.listCashBankActivity)
	add("GET", "cash-bank-accounts/{id}/refunds", "finance.read", s.listCashBankRefunds)
	add("GET", "cash-bank-accounts/{id}/refund-bindings", "finance.read", s.listCashBankRefundBindings)
	add("POST", "cash-bank-accounts/{id}/refunds/{settlement_id}/bind", "finance.write", s.bindCashBankRefund)
	add("POST", "cash-bank-accounts/{id}/refund-bindings/{binding_id}/cancel", "finance.review", s.cancelCashBankRefundBinding)
	add("GET", "cash-bank-accounts/{id}/receipts", "finance.read", s.listCashBankReceipts)
	add("GET", "cash-bank-accounts/{id}/bindings", "finance.read", s.listCashBankBindings)
	add("POST", "cash-bank-accounts/{id}/receipts/{settlement_id}/bind", "finance.write", s.bindCashBankReceipt)
	add("POST", "cash-bank-accounts/{id}/bindings/{binding_id}/cancel", "finance.review", s.cancelCashBankReceiptBinding)
	add("GET", "cash-bank-accounts", "finance.read", s.listCashBankAccounts)
	add("GET", "cash-bank-accounts/{id}", "finance.read", s.getCashBankAccount)
	add("GET", "cash-bank-accounts/{id}/history", "finance.read", s.listCashBankHistory)
	add("POST", "cash-bank-accounts", "finance.write", s.createCashBankAccount)
	add("PATCH", "cash-bank-accounts/{id}", "finance.write", s.patchCashBankAccount)
	add("POST", "cash-bank-accounts/{id}/submit", "finance.write", s.cashBankAction("submit"))
	add("POST", "cash-bank-accounts/{id}/return", "finance.review", s.cashBankAction("return"))
	add("POST", "cash-bank-accounts/{id}/approve", "finance.review", s.cashBankAction("approve"))
	add("GET", "reversal-proposals", "finance.read", s.listReversalProposals)
	add("GET", "reversal-proposals/{id}", "finance.read", s.getReversalProposal)
	add("GET", "reversal-proposals/{id}/history", "finance.read", s.listReversalProposalHistory)
	add("GET", "reversal-proposals/{id}/execution", "finance.read", s.getReversalProposalExecution)
	add("POST", "reversal-proposals", "finance.write", s.createReversalProposal)
	add("PATCH", "reversal-proposals/{id}", "finance.write", s.patchReversalProposal)
	add("POST", "reversal-proposals/{id}/submit", "finance.write", s.reversalProposalAction("submit"))
	add("POST", "reversal-proposals/{id}/return", "finance.review", s.reversalProposalAction("return"))
	add("POST", "reversal-proposals/{id}/approve", "finance.review", s.reversalProposalAction("approve"))
	add("POST", "reversal-proposals/{id}/reopen", "finance.write", s.reversalProposalAction("reopen"))
	add("POST", "reversal-proposals/{id}/cancel", "finance.write", s.reversalProposalAction("cancel"))
	add("GET", "gl-owner", "finance.read", s.getGLOwner)
	add("GET", "gl-owner/history", "finance.read", s.listGLOwnerHistory)
	add("POST", "gl-owner", "finance.write", s.createGLOwner)
	add("PATCH", "gl-owner", "finance.write", s.patchGLOwner)
	add("POST", "gl-owner/submit", "finance.write", s.glOwnerAction("submit"))
	add("POST", "gl-owner/approve", "finance.review", s.glOwnerAction("approve"))
	add("POST", "gl-owner/return", "finance.review", s.glOwnerAction("return"))
	add("POST", "gl-owner/reopen", "finance.review", s.glOwnerAction("reopen"))
	add("GET", "mappings", "finance.read", s.listMappings)
	add("GET", "mappings/{id}", "finance.read", s.getMapping)
	add("GET", "mappings/{id}/coa-review", "finance.read", s.reviewMappingCOA("ar"))
	add("POST", "mappings", "finance.write", s.createMapping)
	add("PATCH", "mappings/{id}", "finance.write", s.patchMapping)
	add("GET", "intents", "finance.read", s.listIntents)
	add("GET", "intents/{id}", "finance.read", s.getIntent)
	add("GET", "accounts", "finance.read", s.listAccounts)
	add("GET", "accounts/{id}", "finance.read", s.getAccount)
	add("GET", "accounts/{id}/history", "finance.read", s.listAccountHistory)
	add("GET", "periods", "finance.read", s.listPeriods)
	add("GET", "periods/{id}", "finance.read", s.getPeriod)
	add("GET", "periods/{id}/history", "finance.read", s.listPeriodHistory)
	add("POST", "periods", "finance.write", s.createPeriod)
	add("PATCH", "periods/{id}", "finance.write", s.patchPeriod)
	add("POST", "periods/{id}/submit", "finance.write", s.periodAction("submit"))
	add("POST", "periods/{id}/return", "finance.review", s.periodAction("return"))
	add("POST", "periods/{id}/approve", "finance.review", s.periodAction("approve"))
	add("POST", "periods/{id}/cancel", "finance.review", s.periodAction("cancel"))
	add("GET", "native-ledger-movements", "finance.read", s.listNativeLedgerMovements)
	add("GET", "native-ledger-movements/{accountID}", "finance.read", s.getNativeLedgerAccountMovements)
	add("GET", "native-ledger", "finance.read", s.listNativeLedger)
	add("GET", "native-ledger/{id}", "finance.read", s.getNativeLedger)
	add("GET", "native-ledger/{id}/reconciliation", "finance.read", s.reconcileNativeLedger)
	add("GET", "native-ledger/{id}/reversal", "finance.read", s.getNativeReversal)
	add("POST", "journals/{id}/post", "finance.post", s.bookJournal)
	add("POST", "reversal-proposals/{id}/execute", "finance.reverse", s.bookReversal)
	add("GET", "trial-balance", "finance.read", s.trialBalance)
	add("GET", "journals", "finance.read", s.listJournals)
	add("GET", "journals/{id}", "finance.read", s.getJournal)
	add("GET", "journals/{id}/history", "finance.read", s.listJournalHistory)
	add("GET", "journals/{id}/precheck", "finance.read", s.journalPrecheck)
	add("GET", "sources/{kind}/{id}/journal", "finance.read", s.sourceJournal)
	add("GET", "source-journal-queue", "finance.read", s.sourceJournalQueue)
	add("GET", "ledger-reconciliation", "finance.read", s.facilityLedgerReconciliation)
	add("POST", "journals", "finance.write", s.createJournal)
	add("PATCH", "journals/{id}", "finance.write", s.patchJournal)
	add("POST", "journals/{id}/submit", "finance.write", s.journalAction("submit"))
	add("POST", "journals/{id}/return", "finance.review", s.journalAction("return"))
	add("POST", "journals/{id}/approve", "finance.review", s.journalAction("approve"))
	add("POST", "journals/{id}/cancel", "finance.write", s.journalAction("cancel"))
	add("POST", "journals/{id}/withdraw-request", "finance.write", s.journalAction("withdraw-request"))
	add("POST", "journals/{id}/withdraw-approve", "finance.review", s.journalAction("withdraw-approve"))
	add("POST", "journals/{id}/withdraw-reject", "finance.review", s.journalAction("withdraw-reject"))
	add("POST", "accounts", "finance.write", s.createAccount)
	add("PATCH", "accounts/{id}", "finance.write", s.patchAccount)
	add("POST", "accounts/{id}/submit", "finance.write", s.accountAction("submit"))
	add("POST", "accounts/{id}/approve", "finance.review", s.accountAction("approve"))
	add("POST", "accounts/{id}/return", "finance.review", s.accountAction("return"))
	add("POST", "accounts/{id}/retire", "finance.account.retire", s.accountAction("retire"))
	for _, act := range []string{"submit", "approve", "return", "revisions"} {
		perm := "finance.write"
		if act == "approve" || act == "return" {
			perm = "finance.review"
		}
		add("POST", "mappings/{id}/"+act, perm, s.mappingAction(act))
	}
}
func respond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func failure(w http.ResponseWriter, e error) {
	status, msg := 503, "Layanan Finance belum tersedia."
	var p *problem
	if errors.As(e, &p) {
		status, msg = p.Status, p.Message
	} else if errors.Is(e, gorm.ErrRecordNotFound) {
		status, msg = 404, "Data tidak ditemukan pada fasilitas ini."
	} else {
		var state interface{ SQLState() string }
		var pg *pgconn.PgError
		if errors.As(e, &pg) && coaConstraintMessage(pg.ConstraintName) != "" {
			status, msg = 409, coaConstraintMessage(pg.ConstraintName)
		} else if errors.As(e, &state) && state.SQLState() == "23P01" {
			status, msg = 409, "Periode terbuka bertumpang tindih dengan periode lain."
		} else if errors.As(e, &state) && (state.SQLState() == "23505" || state.SQLState() == "23514" || state.SQLState() == "23503") {
			status, msg = 409, "Versi, kode atau referensi Finance berubah."
		}
	}
	respond(w, status, map[string]any{"error": map[string]string{"message": msg}})
}
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	typ, _, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if e != nil || typ != "application/json" {
		failure(w, invalid("Gunakan JSON."))
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 32768)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || !errors.Is(d.Decode(new(any)), io.EOF) {
		failure(w, invalid("Isi JSON tidak valid."))
		return false
	}
	return true
}
func page(r *http.Request) (int, int, error) {
	limit, offset := 50, 0
	for k, p := range map[string]*int{"limit": &limit, "offset": &offset} {
		if v := r.URL.Query().Get(k); v != "" {
			n, e := strconv.Atoi(v)
			if e != nil {
				return 0, 0, invalid("Pagination tidak valid.")
			}
			*p = n
		}
	}
	if limit < 1 || limit > 100 || offset < 0 || offset > 100000 {
		return 0, 0, invalid("Pagination tidak valid.")
	}
	return limit, offset, nil
}
func validMapping(v Mapping) bool {
	return accountCode.MatchString(v.Code) && text(v.Name, 2, 200) && !v.EffectiveAt.IsZero() &&
		distinctAccountCodes(v.PatientARAccount, v.PayerARAccount, v.UnbilledRevenueAccount)
}
func (s *Service) mappingAudit(r *http.Request, tx *gorm.DB, p identityapi.Principal, action, id string) error {
	return audit.Record(r.Context(), tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID, Action: action, ObjectType: "finance_mapping", ObjectID: id, RequestID: httpserver.RequestID(r.Context()), Outcome: "success"})
}
func (s *Service) listMappings(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	limit, offset, e := page(r)
	if e != nil {
		failure(w, e)
		return
	}
	rows := []Mapping{}
	q := s.db.WithContext(r.Context()).Where("facility_id=?", p.FacilityID)
	if v := strings.TrimSpace(r.URL.Query().Get("q")); v != "" {
		if len(v) > 100 {
			failure(w, invalid("Pencarian terlalu panjang."))
			return
		}
		q = q.Where("(code ILIKE ? OR name ILIKE ?)", "%"+v+"%", "%"+v+"%")
	}
	if e = q.Order("created_at DESC,id").Limit(limit).Offset(offset).Find(&rows).Error; e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"items": rows, "limit": limit, "offset": offset})
}
func (s *Service) getMapping(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	if !finUUID.MatchString(r.PathValue("id")) {
		failure(w, gorm.ErrRecordNotFound)
		return
	}
	var v Mapping
	if e := s.db.WithContext(r.Context()).Where("id=? AND facility_id=?", r.PathValue("id"), p.FacilityID).Take(&v).Error; e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"item": v})
}
func (s *Service) createMapping(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	var in struct {
		Code                   string     `json:"code"`
		Name                   string     `json:"name"`
		PatientARAccount       string     `json:"patient_ar_account"`
		PayerARAccount         string     `json:"payer_ar_account"`
		UnbilledRevenueAccount string     `json:"unbilled_revenue_account"`
		EffectiveAt            *time.Time `json:"effective_at"`
	}
	if !decode(w, r, &in) {
		return
	}
	id, e := audit.NewID()
	if e != nil {
		failure(w, e)
		return
	}
	now := s.now()
	v := Mapping{ID: id, LineageID: id, FacilityID: p.FacilityID, Code: strings.TrimSpace(in.Code), Name: strings.TrimSpace(in.Name), PatientARAccount: in.PatientARAccount, PayerARAccount: in.PayerARAccount, UnbilledRevenueAccount: in.UnbilledRevenueAccount, EffectiveAt: now, Revision: 1, Version: 1, Status: "draft", CreatedBy: p.ID, LastEditedBy: p.ID, CreatedAt: now, UpdatedAt: now}
	if in.EffectiveAt != nil {
		v.EffectiveAt = in.EffectiveAt.UTC()
	}
	if !validMapping(v) {
		failure(w, invalid("Kode akun harus valid dan berbeda; nama/tanggal efektif diperlukan."))
		return
	}
	e = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var count int64
		if e := tx.Model(&Mapping{}).Where("facility_id=? AND code=?", p.FacilityID, v.Code).Count(&count).Error; e != nil {
			return e
		}
		if count > 0 {
			return conflict("Kode mapping sudah ada; gunakan revisi.")
		}
		if e := tx.Create(&v).Error; e != nil {
			return e
		}
		return s.mappingAudit(r, tx, p, "finance.mapping.created", v.ID)
	})
	if e != nil {
		failure(w, e)
		return
	}
	respond(w, 201, map[string]any{"item": v})
}
func (s *Service) patchMapping(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	var in struct {
		Version                int64      `json:"version"`
		Name                   *string    `json:"name"`
		PatientARAccount       *string    `json:"patient_ar_account"`
		PayerARAccount         *string    `json:"payer_ar_account"`
		UnbilledRevenueAccount *string    `json:"unbilled_revenue_account"`
		EffectiveAt            *time.Time `json:"effective_at"`
	}
	if !decode(w, r, &in) {
		return
	}
	if !finUUID.MatchString(r.PathValue("id")) {
		failure(w, gorm.ErrRecordNotFound)
		return
	}
	var v Mapping
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND facility_id=?", r.PathValue("id"), p.FacilityID).Take(&v).Error; e != nil {
			return e
		}
		if v.Status != "draft" || v.Version != in.Version {
			return conflict("Mapping bukan draft atau versinya berubah.")
		}
		if in.Name != nil {
			v.Name = strings.TrimSpace(*in.Name)
		}
		if in.PatientARAccount != nil {
			v.PatientARAccount = *in.PatientARAccount
		}
		if in.PayerARAccount != nil {
			v.PayerARAccount = *in.PayerARAccount
		}
		if in.UnbilledRevenueAccount != nil {
			v.UnbilledRevenueAccount = *in.UnbilledRevenueAccount
		}
		if in.EffectiveAt != nil {
			v.EffectiveAt = in.EffectiveAt.UTC()
		}
		if !validMapping(v) {
			return invalid("Mapping akun tidak valid.")
		}
		v.Version++
		v.LastEditedBy = p.ID
		v.UpdatedAt = s.now()
		if e := tx.Save(&v).Error; e != nil {
			return e
		}
		return s.mappingAudit(r, tx, p, "finance.mapping.updated", v.ID)
	})
	if e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"item": v})
}
func (s *Service) mappingAction(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := identityapi.PrincipalFromContext(r.Context())
		var in struct {
			Version int64 `json:"version"`
		}
		if !decode(w, r, &in) {
			return
		}
		if !finUUID.MatchString(r.PathValue("id")) {
			failure(w, gorm.ErrRecordNotFound)
			return
		}
		var v Mapping
		status := 200
		e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			if e := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?,0))", "finance-mapping:"+p.FacilityID).Error; e != nil {
				return e
			}
			if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND facility_id=?", r.PathValue("id"), p.FacilityID).Take(&v).Error; e != nil {
				return e
			}
			if v.Version != in.Version {
				return conflict("Versi mapping berubah.")
			}
			switch action {
			case "submit":
				if v.Status != "draft" {
					return conflict("Mapping harus draft.")
				}
				if err := requireMappingCOA(tx, p.FacilityID, arCOAEntries(v)); err != nil {
					return err
				}
				v.Status = "submitted"
				v.SubmittedBy = &p.ID
			case "approve", "return":
				if v.Status != "submitted" {
					return conflict("Mapping belum diajukan.")
				}
				if v.CreatedBy == p.ID || v.LastEditedBy == p.ID || v.SubmittedBy == nil || *v.SubmittedBy == p.ID {
					return forbidden("Reviewer harus berbeda dari pembuat, editor dan pengaju.")
				}
				if action == "return" {
					v.Status, v.SubmittedBy = "draft", nil
					break
				}
				if v.EffectiveAt.After(s.now()) {
					return invalid("Mapping belum berlaku. Setujui setelah tanggal efektif.")
				}
				if err := requireMappingCOA(tx, p.FacilityID, arCOAEntries(v)); err != nil {
					return err
				}
				if e := tx.Model(&Mapping{}).Where("facility_id=? AND status='active'", p.FacilityID).Updates(map[string]any{"status": "retired", "version": gorm.Expr("version+1"), "updated_at": s.now()}).Error; e != nil {
					return e
				}
				v.Status = "active"
				v.ReviewedBy = &p.ID
				now := s.now()
				v.ReviewedAt = &now
			case "revisions":
				if v.Status != "active" && v.Status != "retired" {
					return conflict("Revisi berasal dari mapping aktif/retired.")
				}
				var count int64
				if e := tx.Model(&Mapping{}).Where("lineage_id=? AND status IN ('draft','submitted')", v.LineageID).Count(&count).Error; e != nil {
					return e
				}
				if count > 0 {
					return conflict("Masih ada revisi menunggu.")
				}
				var max int64
				if e := tx.Model(&Mapping{}).Where("lineage_id=?", v.LineageID).Select("max(revision)").Scan(&max).Error; e != nil {
					return e
				}
				id, e := audit.NewID()
				if e != nil {
					return e
				}
				v.ID = id
				v.Revision = max + 1
				v.Version = 1
				v.Status = "draft"
				v.CreatedBy = p.ID
				v.LastEditedBy = p.ID
				v.SubmittedBy = nil
				v.ReviewedBy = nil
				v.ReviewedAt = nil
				v.EffectiveAt = s.now()
				v.CreatedAt = s.now()
				v.UpdatedAt = s.now()
				if e = tx.Create(&v).Error; e != nil {
					return e
				}
				status = 201
				return s.mappingAudit(r, tx, p, "finance.mapping.revised", v.ID)
			}
			v.Version++
			v.UpdatedAt = s.now()
			if e := tx.Save(&v).Error; e != nil {
				return e
			}
			return s.mappingAudit(r, tx, p, "finance.mapping."+action, v.ID)
		})
		if e != nil {
			failure(w, e)
			return
		}
		respond(w, status, map[string]any{"item": v})
	}
}
func (s *Service) listIntents(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	limit, offset, e := page(r)
	if e != nil {
		failure(w, e)
		return
	}
	rows := []Intent{}
	if e = s.db.WithContext(r.Context()).Where("facility_id=?", p.FacilityID).Order("created_at DESC,id").Limit(limit).Offset(offset).Find(&rows).Error; e != nil {
		failure(w, e)
		return
	}
	if e = event(r.Context(), s.db, p.ID, p.FacilityID, "finance.intents.read", "", httpserver.RequestID(r.Context())); e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"items": rows, "limit": limit, "offset": offset})
}
func (s *Service) getIntent(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	if !finUUID.MatchString(r.PathValue("id")) {
		failure(w, gorm.ErrRecordNotFound)
		return
	}
	var v Intent
	if e := s.db.WithContext(r.Context()).Where("id=? AND facility_id=?", r.PathValue("id"), p.FacilityID).Take(&v).Error; e != nil {
		failure(w, e)
		return
	}
	if e := event(r.Context(), s.db, p.ID, p.FacilityID, "finance.intent.read", v.ID, httpserver.RequestID(r.Context())); e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"item": v})
}
