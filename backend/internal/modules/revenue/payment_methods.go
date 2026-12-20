package revenue

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/httpserver"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// PaymentMethod is a cashier payment option from master data (C1). Cash uses
// the cashier's cash shift; non-cash is recorded manually with a reference and
// posted to the bank account for reconciliation. No bank is connected yet.
type PaymentMethod struct {
	ID                string    `json:"id"`
	FacilityID        string    `json:"facility_id"`
	Code              string    `json:"code"`
	Name              string    `json:"name"`
	Settlement        string    `json:"settlement"`
	RequiresReference bool      `json:"requires_reference"`
	Active            bool      `json:"active"`
	SortOrder         int       `json:"sort_order"`
	Version           int       `json:"version"`
	CreatedBy         string    `json:"created_by"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

func (PaymentMethod) TableName() string { return "revenue.payment_methods" }

var paymentMethodCode = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,31}$`)

// defaultPaymentMethods apply to a facility without its own list yet.
var defaultPaymentMethods = []PaymentMethod{
	{Code: "TUNAI", Name: "Tunai", Settlement: "cash", Active: true, SortOrder: 10},
	{Code: "TRANSFER", Name: "Transfer bank", Settlement: "noncash", RequiresReference: true, Active: true, SortOrder: 20},
	{Code: "DEBIT", Name: "Kartu debit", Settlement: "noncash", RequiresReference: true, Active: true, SortOrder: 30},
	{Code: "KREDIT", Name: "Kartu kredit", Settlement: "noncash", RequiresReference: true, Active: true, SortOrder: 40},
	{Code: "QRIS", Name: "QRIS", Settlement: "noncash", RequiresReference: true, Active: true, SortOrder: 50},
}

func (s *BillingService) paymentMethods(ctx context.Context, tx *gorm.DB, facility string) ([]PaymentMethod, error) {
	rows := []PaymentMethod{}
	if e := tx.WithContext(ctx).Where("facility_id=?", facility).Order("sort_order,code").Find(&rows).Error; e != nil {
		return nil, e
	}
	if len(rows) == 0 {
		for _, d := range defaultPaymentMethods {
			d.FacilityID = facility
			rows = append(rows, d)
		}
	}
	return rows, nil
}

// noncashChannel returns the active non-cash method for a payment channel.
func (s *BillingService) noncashChannel(ctx context.Context, tx *gorm.DB, facility, code string) (PaymentMethod, error) {
	rows, e := s.paymentMethods(ctx, tx, facility)
	if e != nil {
		return PaymentMethod{}, e
	}
	for _, m := range rows {
		if m.Code == code {
			if !m.Active || m.Settlement != "noncash" {
				return m, bInvalid("Cara bayar tidak aktif atau bukan non-tunai.")
			}
			return m, nil
		}
	}
	return PaymentMethod{}, bInvalid("Cara bayar tidak dikenal di master.")
}

func (s *BillingService) registerPaymentMethodRoutes(mux *http.ServeMux, a identityapi.Access) {
	const prefix = "/api/v1/revenue/billing/payment-methods"
	mux.Handle("GET "+prefix, a.Require("billing.read")(http.HandlerFunc(s.listPaymentMethodsHTTP)))
	mux.Handle("POST "+prefix, a.Require("master.write")(http.HandlerFunc(s.createPaymentMethodHTTP)))
	mux.Handle("PATCH "+prefix+"/{id}", a.Require("master.write")(http.HandlerFunc(s.patchPaymentMethodHTTP)))
}

func (s *BillingService) listPaymentMethodsHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := bPrincipal(w, r)
	if !ok {
		return
	}
	rows, e := s.paymentMethods(r.Context(), s.db, p.FacilityID)
	if e != nil {
		bFailure(w, e)
		return
	}
	revRespond(w, http.StatusOK, map[string]any{"items": rows})
}

func paymentMethodTextOK(name string) bool {
	n := len([]rune(strings.TrimSpace(name)))
	return n >= 2 && n <= 80
}

func (s *BillingService) createPaymentMethodHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := bPrincipal(w, r)
	if !ok {
		return
	}
	var in struct {
		Code              string `json:"code"`
		Name              string `json:"name"`
		Settlement        string `json:"settlement"`
		RequiresReference bool   `json:"requires_reference"`
		SortOrder         *int   `json:"sort_order"`
	}
	if !revDecode(w, r, &in) {
		return
	}
	in.Code = strings.ToUpper(strings.TrimSpace(in.Code))
	order := 100
	if in.SortOrder != nil {
		order = *in.SortOrder
	}
	if !paymentMethodCode.MatchString(in.Code) || !paymentMethodTextOK(in.Name) || (in.Settlement != "cash" && in.Settlement != "noncash") || (in.Settlement == "cash" && in.RequiresReference) || order < 0 || order > 999 {
		bFailure(w, bInvalid("Kode (huruf besar), nama, jenis tunai/non-tunai dan urutan cara bayar wajib sah."))
		return
	}
	var row PaymentMethod
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		// The first own row replaces the default list, so the defaults are stored first.
		var count int64
		if e := tx.Model(&PaymentMethod{}).Where("facility_id=?", p.FacilityID).Count(&count).Error; e != nil {
			return e
		}
		now := s.now()
		if count == 0 {
			for _, d := range defaultPaymentMethods {
				d.ID, d.FacilityID, d.Version, d.CreatedBy, d.CreatedAt, d.UpdatedAt = bID(), p.FacilityID, 1, p.ID, now, now
				if e := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&d).Error; e != nil {
					return e
				}
			}
		}
		row = PaymentMethod{ID: bID(), FacilityID: p.FacilityID, Code: in.Code, Name: strings.TrimSpace(in.Name), Settlement: in.Settlement, RequiresReference: in.RequiresReference, Active: true, SortOrder: order, Version: 1, CreatedBy: p.ID, CreatedAt: now, UpdatedAt: now}
		if e := tx.Create(&row).Error; e != nil {
			return e
		}
		return paymentMethodAudit(r, tx, p, "billing.payment_method.created", row.ID)
	})
	if e != nil {
		bFailure(w, e)
		return
	}
	revRespond(w, http.StatusCreated, map[string]any{"item": row})
}

func (s *BillingService) patchPaymentMethodHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := bPrincipal(w, r)
	if !ok {
		return
	}
	var in struct {
		Version           int     `json:"version"`
		Name              *string `json:"name"`
		Active            *bool   `json:"active"`
		RequiresReference *bool   `json:"requires_reference"`
		SortOrder         *int    `json:"sort_order"`
	}
	if !revDecode(w, r, &in) {
		return
	}
	id := strings.ToLower(r.PathValue("id"))
	if !revUUID.MatchString(id) || in.Version < 1 || (in.Name != nil && !paymentMethodTextOK(*in.Name)) || (in.SortOrder != nil && (*in.SortOrder < 0 || *in.SortOrder > 999)) {
		bFailure(w, bInvalid("Versi, nama dan urutan cara bayar wajib sah."))
		return
	}
	var row PaymentMethod
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", p.FacilityID, id).Take(&row).Error; e != nil {
			return e
		}
		if row.Version != in.Version {
			return bConflict("Cara bayar sudah berubah; muat ulang sebelum menyimpan.")
		}
		if in.Name != nil {
			row.Name = strings.TrimSpace(*in.Name)
		}
		if in.Active != nil {
			row.Active = *in.Active
		}
		if in.RequiresReference != nil {
			if row.Settlement == "cash" && *in.RequiresReference {
				return bInvalid("Tunai tidak memakai nomor referensi.")
			}
			row.RequiresReference = *in.RequiresReference
		}
		if in.SortOrder != nil {
			row.SortOrder = *in.SortOrder
		}
		if row.Settlement == "cash" && !row.Active {
			return bConflict("Tunai tidak dapat dinonaktifkan; kas tetap memakai shift kasir.")
		}
		row.Version++
		row.UpdatedAt = s.now()
		if e := tx.Save(&row).Error; e != nil {
			return e
		}
		return paymentMethodAudit(r, tx, p, "billing.payment_method.updated", row.ID)
	})
	if e != nil {
		bFailure(w, e)
		return
	}
	revRespond(w, http.StatusOK, map[string]any{"item": row})
}

func paymentMethodAudit(r *http.Request, tx *gorm.DB, p identityapi.Principal, action, id string) error {
	return audit.Record(r.Context(), tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID, Action: action, ObjectType: "billing_payment_method", ObjectID: id, RequestID: httpserver.RequestID(r.Context()), Outcome: "success"})
}
