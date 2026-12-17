package finance

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/httpserver"
	"errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"net/http"
	"strings"
	"time"
)

func (s *Service) RegisterSettlementRoutes(mux *http.ServeMux, a identityapi.Access) {
	add := func(method, path, permission string, h http.HandlerFunc) {
		mux.Handle(method+" /api/v1/finance/"+path, a.Require(permission)(h))
	}
	add("GET", "cash-mappings", "finance.read", s.listCashMappings)
	add("GET", "cash-mappings/{id}", "finance.read", s.getCashMapping)
	add("GET", "cash-mappings/{id}/coa-review", "finance.read", s.reviewMappingCOA("cash"))
	add("POST", "cash-mappings", "finance.write", s.createCashMapping)
	add("PATCH", "cash-mappings/{id}", "finance.write", s.patchCashMapping)
	for _, action := range []string{"submit", "approve", "return", "revisions"} {
		permission := "finance.write"
		if action == "approve" || action == "return" {
			permission = "finance.review"
		}
		add("POST", "cash-mappings/{id}/"+action, permission, s.cashMappingAction(action))
	}
	add("GET", "settlements", "finance.read", s.listSettlements)
	add("GET", "settlements/{id}", "finance.read", s.getSettlement)
}

type cashMappingInput struct {
	Code                    string     `json:"code"`
	Name                    string     `json:"name"`
	CashAccount             string     `json:"cash_account"`
	BankAccount             string     `json:"bank_account"`
	DepositLiabilityAccount string     `json:"deposit_liability_account"`
	DiscountAccount         string     `json:"discount_account"`
	EffectiveAt             *time.Time `json:"effective_at"`
}

func validCashMapping(v CashMapping) bool {
	return accountCode.MatchString(v.Code) && text(v.Name, 2, 200) && !v.EffectiveAt.IsZero() &&
		distinctAccountCodes(v.CashAccount, v.BankAccount, v.DepositLiabilityAccount, v.DiscountAccount)
}
func cashMappingEvent(r *http.Request, tx *gorm.DB, p identityapi.Principal, action, id string) error {
	return audit.Record(r.Context(), tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID, Action: action, ObjectType: "finance_cash_mapping", ObjectID: id, RequestID: httpserver.RequestID(r.Context()), Outcome: "success"})
}
func (s *Service) listCashMappings(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	limit, offset, e := page(r)
	if e != nil {
		failure(w, e)
		return
	}
	rows := []CashMapping{}
	q := s.db.WithContext(r.Context()).Where("facility_id=?", p.FacilityID)
	if status := r.URL.Query().Get("status"); status != "" {
		if status != "draft" && status != "submitted" && status != "active" && status != "retired" {
			failure(w, invalid("Status mapping tidak sah."))
			return
		}
		q = q.Where("status=?", status)
	}
	if e = q.Order("created_at DESC,id").Limit(limit).Offset(offset).Find(&rows).Error; e != nil {
		failure(w, e)
		return
	}
	if e = cashMappingEvent(r, s.db, p, "finance.cash_mapping.read", ""); e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"items": rows, "limit": limit, "offset": offset})
}
func (s *Service) getCashMapping(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	id := r.PathValue("id")
	if !finUUID.MatchString(id) {
		failure(w, gorm.ErrRecordNotFound)
		return
	}
	var v CashMapping
	if e := s.db.WithContext(r.Context()).Where("facility_id=? AND id=?", p.FacilityID, id).Take(&v).Error; e != nil {
		failure(w, e)
		return
	}
	if e := cashMappingEvent(r, s.db, p, "finance.cash_mapping.read", v.ID); e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"item": v})
}
func (s *Service) createCashMapping(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	var in cashMappingInput
	if !decode(w, r, &in) {
		return
	}
	id, e := audit.NewID()
	if e != nil {
		failure(w, e)
		return
	}
	now := s.now()
	v := CashMapping{ID: id, FacilityID: p.FacilityID, LineageID: id, Code: strings.TrimSpace(in.Code), Name: strings.TrimSpace(in.Name), CashAccount: in.CashAccount, BankAccount: in.BankAccount, DepositLiabilityAccount: in.DepositLiabilityAccount, DiscountAccount: in.DiscountAccount, EffectiveAt: now, Revision: 1, Version: 1, Status: "draft", CreatedBy: p.ID, LastEditedBy: p.ID, CreatedAt: now, UpdatedAt: now}
	if in.EffectiveAt != nil {
		v.EffectiveAt = in.EffectiveAt.UTC()
	}
	if !validCashMapping(v) {
		failure(w, invalid("Nama, tanggal efektif dan empat akun yang berbeda wajib sah."))
		return
	}
	e = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if e := identityapi.ValidateUser(r.Context(), tx, p.FacilityID, p.ID); e != nil {
			return e
		}
		if e := tx.Create(&v).Error; e != nil {
			return e
		}
		return cashMappingEvent(r, tx, p, "finance.cash_mapping.created", v.ID)
	})
	if e != nil {
		failure(w, e)
		return
	}
	respond(w, 201, map[string]any{"item": v})
}
func (s *Service) patchCashMapping(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	id := r.PathValue("id")
	if !finUUID.MatchString(id) {
		failure(w, gorm.ErrRecordNotFound)
		return
	}
	var in struct {
		Version                 int64      `json:"version"`
		Name                    *string    `json:"name"`
		CashAccount             *string    `json:"cash_account"`
		BankAccount             *string    `json:"bank_account"`
		DepositLiabilityAccount *string    `json:"deposit_liability_account"`
		DiscountAccount         *string    `json:"discount_account"`
		EffectiveAt             *time.Time `json:"effective_at"`
	}
	if !decode(w, r, &in) {
		return
	}
	var v CashMapping
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if e := identityapi.ValidateUser(r.Context(), tx, p.FacilityID, p.ID); e != nil {
			return e
		}
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", p.FacilityID, id).Take(&v).Error; e != nil {
			return e
		}
		if v.Status != "draft" || v.Version != in.Version {
			return conflict("Mapping bukan draft atau versinya berubah.")
		}
		for _, f := range []struct {
			in  *string
			out *string
		}{{in.Name, &v.Name}, {in.CashAccount, &v.CashAccount}, {in.BankAccount, &v.BankAccount}, {in.DepositLiabilityAccount, &v.DepositLiabilityAccount}, {in.DiscountAccount, &v.DiscountAccount}} {
			if f.in != nil {
				*f.out = strings.TrimSpace(*f.in)
			}
		}
		if in.EffectiveAt != nil {
			v.EffectiveAt = in.EffectiveAt.UTC()
		}
		if !validCashMapping(v) {
			return invalid("Mapping kas tidak sah.")
		}
		v.Version++
		v.LastEditedBy = p.ID
		v.UpdatedAt = s.now()
		if e := tx.Save(&v).Error; e != nil {
			return e
		}
		return cashMappingEvent(r, tx, p, "finance.cash_mapping.updated", v.ID)
	})
	if e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"item": v})
}
func (s *Service) cashMappingAction(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := identityapi.PrincipalFromContext(r.Context())
		id := r.PathValue("id")
		if !finUUID.MatchString(id) {
			failure(w, gorm.ErrRecordNotFound)
			return
		}
		var in struct {
			Version int64 `json:"version"`
		}
		if !decode(w, r, &in) {
			return
		}
		var v CashMapping
		status := 200
		e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			if e := identityapi.ValidateUser(r.Context(), tx, p.FacilityID, p.ID); e != nil {
				return e
			}
			if e := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?,0))", "finance-mapping:"+p.FacilityID).Error; e != nil {
				return e
			}
			if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", p.FacilityID, id).Take(&v).Error; e != nil {
				return e
			}
			if v.Version != in.Version {
				return conflict("Versi mapping kas berubah.")
			}
			switch action {
			case "submit":
				if v.Status != "draft" {
					return conflict("Mapping harus draft.")
				}
				if err := requireMappingCOA(tx, p.FacilityID, cashCOAEntries(v)); err != nil {
					return err
				}
				v.Status = "submitted"
				v.SubmittedBy = &p.ID
			case "approve", "return":
				if v.Status != "submitted" {
					return conflict("Mapping belum diajukan.")
				}
				if v.CreatedBy == p.ID || v.LastEditedBy == p.ID || v.SubmittedBy == nil || *v.SubmittedBy == p.ID {
					return forbidden("Reviewer kas harus berbeda dari pembuat/editor/pengaju.")
				}
				if action == "return" {
					v.Status, v.SubmittedBy = "draft", nil
					break
				}
				if v.EffectiveAt.After(s.now()) {
					return invalid("Mapping kas belum berlaku.")
				}
				if err := requireMappingCOA(tx, p.FacilityID, cashCOAEntries(v)); err != nil {
					return err
				}
				var ar Mapping
				if e := tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("facility_id=? AND status='active'", p.FacilityID).Take(&ar).Error; e != nil {
					if errors.Is(e, gorm.ErrRecordNotFound) {
						return conflict("Setujui mapping piutang T05 terlebih dahulu.")
					}
					return e
				}
				for _, a := range []string{v.CashAccount, v.BankAccount, v.DepositLiabilityAccount, v.DiscountAccount} {
					if a == ar.PatientARAccount || a == ar.PayerARAccount || a == ar.UnbilledRevenueAccount {
						return invalid("Akun kas/deposit/diskon harus berbeda dari akun piutang/pendapatan.")
					}
				}
				if e := tx.Model(&CashMapping{}).Where("facility_id=? AND status='active'", p.FacilityID).Updates(map[string]any{"status": "retired", "version": gorm.Expr("version+1"), "updated_at": s.now()}).Error; e != nil {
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
				if e := tx.Model(&CashMapping{}).Where("facility_id=? AND lineage_id=? AND status IN('draft','submitted')", p.FacilityID, v.LineageID).Count(&count).Error; e != nil {
					return e
				}
				if count > 0 {
					return conflict("Masih ada revisi mapping kas menunggu.")
				}
				var max int64
				if e := tx.Model(&CashMapping{}).Where("facility_id=? AND lineage_id=?", p.FacilityID, v.LineageID).Select("max(revision)").Scan(&max).Error; e != nil {
					return e
				}
				next, e := audit.NewID()
				if e != nil {
					return e
				}
				v.ID = next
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
				return cashMappingEvent(r, tx, p, "finance.cash_mapping.revised", v.ID)
			default:
				return invalid("Transisi mapping kas tidak sah.")
			}
			v.Version++
			v.UpdatedAt = s.now()
			if e := tx.Save(&v).Error; e != nil {
				return e
			}
			return cashMappingEvent(r, tx, p, "finance.cash_mapping."+action, v.ID)
		})
		if e != nil {
			failure(w, e)
			return
		}
		respond(w, status, map[string]any{"item": v})
	}
}
func (s *Service) listSettlements(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	limit, offset, e := page(r)
	if e != nil {
		failure(w, e)
		return
	}
	rows := []SettlementIntent{}
	q := s.db.WithContext(r.Context()).Where("facility_id=?", p.FacilityID)
	for _, field := range []string{"invoice_id", "patient_id", "payment_id"} {
		if id := r.URL.Query().Get(field); id != "" {
			if !finUUID.MatchString(id) {
				failure(w, invalid("Filter settlement harus UUID sah."))
				return
			}
			q = q.Where(field+"=?", id)
		}
	}
	if e = q.Order("created_at DESC,id").Limit(limit).Offset(offset).Find(&rows).Error; e != nil {
		failure(w, e)
		return
	}
	if e = event(r.Context(), s.db, p.ID, p.FacilityID, "finance.settlements.read", "", httpserver.RequestID(r.Context())); e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"items": rows, "limit": limit, "offset": offset})
}
func (s *Service) getSettlement(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	id := r.PathValue("id")
	if !finUUID.MatchString(id) {
		failure(w, gorm.ErrRecordNotFound)
		return
	}
	var v SettlementIntent
	if e := s.db.WithContext(r.Context()).Where("facility_id=? AND id=?", p.FacilityID, id).Take(&v).Error; e != nil {
		failure(w, e)
		return
	}
	if e := event(r.Context(), s.db, p.ID, p.FacilityID, "finance.settlement.read", v.ID, httpserver.RequestID(r.Context())); e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"item": v})
}
