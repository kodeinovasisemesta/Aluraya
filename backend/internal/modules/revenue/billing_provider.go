package revenue

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"gorm.io/gorm"
	"net/url"
	"strings"
	"time"
)

func (s *BillingService) gatewayCall(ctx context.Context, request BillingGatewayRequest, external string, lookup bool) (result BillingGatewayResult, err error) {
	defer func() {
		if recover() != nil {
			result = BillingGatewayResult{Status: "unknown"}
			err = fmt.Errorf("provider interrupted; outcome unknown")
		}
	}()
	if lookup {
		return s.ports.Gateway.Lookup(ctx, request, external)
	}
	if request.Operation == "refund" {
		return s.ports.Gateway.Refund(ctx, request, external)
	}
	return s.ports.Gateway.Create(ctx, request)
}
func gatewayRequest(p BillingPayment, r *BillingRefund) BillingGatewayRequest {
	v := BillingGatewayRequest{Operation: "payment", FacilityID: p.FacilityID, PaymentID: p.ID, RequestKey: "aluraya:payment:" + p.ID, Amount: p.Amount.String(), Currency: p.Currency, OccurredAt: p.CreatedAt}
	if r != nil {
		v.Operation = "refund"
		v.RefundID = r.ID
		v.RequestKey = "aluraya:refund:" + r.ID
		v.Amount = r.Amount.String()
		if r.ReviewedAt != nil {
			v.OccurredAt = *r.ReviewedAt
		}
	}
	return v
}
func (s *BillingService) gatewayPaymentResult(ctx context.Context, tx *gorm.DB, p identityapi.Principal, v *BillingPayment, r BillingGatewayResult, request string) error {
	if r.Status != "pending" && r.Status != "unknown" && r.Status != "confirmed" && r.Status != "failed" {
		return bConflict("Status provider tidak didukung; rekonsiliasi diperlukan.")
	}
	if len(r.ExternalID) > 200 || len(r.CheckoutURL) > 2000 || len(r.EvidenceRef) > 500 {
		return bInvalid("Referensi provider di luar batas.")
	}
	if v.ExternalID != "" && r.ExternalID != "" && v.ExternalID != r.ExternalID {
		return bConflict("External ID provider berbeda dari binding awal.")
	}
	if v.Status == "confirmed" || v.Status == "failed" {
		if (r.Status == "confirmed" || r.Status == "failed") && r.Status != v.Status {
			return bConflict("Event provider bertentangan dengan hasil terminal yang sudah dibukukan.")
		}
		return nil
	}
	if r.Status == "confirmed" {
		return s.confirmPayment(ctx, tx, p, v, r.ExternalID, r.EvidenceRef, r.OccurredAt, request)
	}
	if r.Status == "failed" && (!textOK(r.EvidenceRef, 3, 500) || r.OccurredAt.IsZero() || r.OccurredAt.Before(v.CreatedAt.Add(-5*time.Minute)) || r.OccurredAt.After(s.now().Add(5*time.Minute))) {
		return bConflict("Kegagalan pembayaran memerlukan bukti provider yang sah.")
	}
	if r.CheckoutURL != "" {
		u, e := url.Parse(r.CheckoutURL)
		if e != nil || u.Host == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") {
			return bConflict("Alamat checkout provider tidak sah.")
		}
		v.CheckoutURL = r.CheckoutURL
	}
	v.Status = r.Status
	if r.ExternalID != "" {
		v.ExternalID = r.ExternalID
	}
	if r.EvidenceRef != "" {
		v.ProviderEvidence = r.EvidenceRef
	}
	v.Version++
	v.UpdatedAt = s.now()
	if e := tx.Save(v).Error; e != nil {
		return e
	}
	if v.InvoiceID != nil {
		iv, e := s.invoice(ctx, tx, p.FacilityID, *v.InvoiceID)
		if e != nil {
			return e
		}
		if e = s.touchInvoice(ctx, tx, &iv); e != nil {
			return e
		}
	}
	return s.event(ctx, tx, p, "payment_"+r.Status, "payment", v.ID, v.Version, v, request)
}
func (s *BillingService) gatewayRefundResult(ctx context.Context, tx *gorm.DB, p identityapi.Principal, v *BillingRefund, r BillingGatewayResult, request string) error {
	if r.Status != "pending" && r.Status != "unknown" && r.Status != "confirmed" && r.Status != "failed" {
		return bConflict("Status refund provider tidak didukung.")
	}
	if len(r.ExternalID) > 200 || len(r.EvidenceRef) > 500 {
		return bInvalid("Referensi provider refund di luar batas.")
	}
	if v.ExternalID != "" && r.ExternalID != "" && v.ExternalID != r.ExternalID {
		return bConflict("External ID refund berbeda dari binding awal.")
	}
	if v.Status == "confirmed" || v.Status == "failed" {
		if (r.Status == "confirmed" || r.Status == "failed") && r.Status != v.Status {
			return bConflict("Event refund bertentangan dengan hasil terminal.")
		}
		return nil
	}
	if r.Status == "confirmed" {
		return s.confirmRefund(ctx, tx, p, v, r.ExternalID, r.EvidenceRef, "", nil, r.OccurredAt, request)
	}
	if r.Status == "failed" && (!textOK(r.EvidenceRef, 3, 500) || r.OccurredAt.IsZero() || v.ReviewedAt == nil || r.OccurredAt.Before(*v.ReviewedAt) || r.OccurredAt.After(s.now().Add(5*time.Minute))) {
		return bConflict("Kegagalan refund membutuhkan bukti provider.")
	}
	v.Status = r.Status
	if v.Status == "pending" {
		v.Status = "unknown"
	}
	if r.ExternalID != "" {
		v.ExternalID = r.ExternalID
	}
	if r.EvidenceRef != "" {
		v.ProviderEvidence = r.EvidenceRef
	}
	v.Version++
	v.UpdatedAt = s.now()
	if e := tx.Save(v).Error; e != nil {
		return e
	}
	return s.event(ctx, tx, p, "refund_"+v.Status, "refund", v.ID, v.Version, v, request)
}
func (s *BillingService) dispatch(ctx context.Context, p identityapi.Principal, id, kind, action string, in BillingAction, request string) (json.RawMessage, bool, error) {
	if s.ports.Gateway == nil || !revCode.MatchString(s.ports.Provider) {
		return nil, false, bUnavailable("Adapter provider belum dikonfigurasi; intent tidak dikirim.")
	}
	var source BillingPayment
	var refund *BillingRefund
	lookup := action == "reconcile"
	guard := func(tx *gorm.DB) error {
		snap, e := s.patient(ctx, tx, p, in.BillingContext, "")
		if e != nil {
			return e
		}
		patient := ""
		if kind == "payment" {
			v, e := s.payment(ctx, tx, p.FacilityID, id)
			if e != nil {
				return e
			}
			patient = v.OriginalPatientID
		} else {
			v, e := s.refund(ctx, tx, p.FacilityID, id)
			if e != nil {
				return e
			}
			patient = v.OriginalPatientID
		}
		return s.samePatient(ctx, tx, p.FacilityID, patient, snap.Canonical.ID)
	}
	_, replay, e := s.operation(ctx, p, kind+"."+id+"."+action, in.IdempotencyKey, in, guard, func(tx *gorm.DB) (any, error) {
		if e := bEvidence(in.Reason, in.EvidenceRef); e != nil {
			return nil, e
		}
		if kind == "payment" {
			v, e := s.payment(ctx, tx, p.FacilityID, id)
			if e != nil {
				return nil, e
			}
			if e = bVersion(v.Version, in.Version); e != nil {
				return nil, e
			}
			if v.Method != "digital" || v.Provider != s.ports.Provider {
				return nil, bConflict("Sumber bukan pembayaran digital provider ini.")
			}
			if v.Status == "confirmed" || v.Status == "failed" {
				return map[string]any{"terminal": true}, nil
			}
			if !lookup {
				if v.Status != "pending" || v.ExternalID != "" {
					return nil, bConflict("Request sudah dikirim; gunakan rekonsiliasi.")
				}
				var n int64
				if e = tx.Model(&BillingHistory{}).Where("facility_id=? AND object_type='payment' AND object_id=? AND action='payment_dispatching'", p.FacilityID, id).Count(&n).Error; e != nil {
					return nil, e
				}
				if n > 0 {
					return nil, bConflict("Request pernah dikirim; gunakan rekonsiliasi.")
				}
				v.Status = "dispatching"
				v.Version++
				v.UpdatedAt = s.now()
				if e = tx.Save(&v).Error; e != nil {
					return nil, e
				}
				if e = s.event(ctx, tx, p, "payment_dispatching", "payment", v.ID, v.Version, v, request); e != nil {
					return nil, e
				}
			}
			source = v
			return map[string]any{"claimed": true}, nil
		}
		v, e := s.refund(ctx, tx, p.FacilityID, id)
		if e != nil {
			return nil, e
		}
		if e = bVersion(v.Version, in.Version); e != nil {
			return nil, e
		}
		if v.Method != "digital" || v.Provider != s.ports.Provider {
			return nil, bConflict("Sumber bukan refund digital provider ini.")
		}
		if v.Status == "confirmed" || v.Status == "failed" {
			return map[string]any{"terminal": true}, nil
		}
		if !lookup {
			if v.Status != "approved" {
				return nil, bConflict("Refund harus approved dan belum dikirim.")
			}
			v.Status = "dispatching"
			v.Version++
			v.UpdatedAt = s.now()
			if e = tx.Save(&v).Error; e != nil {
				return nil, e
			}
			if e = s.event(ctx, tx, p, "refund_dispatching", "refund", v.ID, v.Version, v, request); e != nil {
				return nil, e
			}
		} else if v.Status != "dispatching" && v.Status != "unknown" {
			return nil, bConflict("Refund belum dikirim atau sudah terminal.")
		}
		payment, e := s.payment(ctx, tx, p.FacilityID, v.PaymentID)
		if e != nil {
			return nil, e
		}
		source = payment
		refund = &v
		return map[string]any{"claimed": true}, nil
	})
	if e != nil {
		return nil, false, e
	}
	if !replay && source.ID != "" {
		external := source.ExternalID
		if refund != nil && lookup {
			external = refund.ExternalID
		}
		result, providerErr := s.gatewayCall(ctx, gatewayRequest(source, refund), external, lookup)
		if providerErr != nil {
			result = BillingGatewayResult{Status: "unknown"}
		}
		e = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if e := s.lock(ctx, tx, p); e != nil {
				return e
			}
			if e := guard(tx); e != nil {
				return e
			}
			if kind == "payment" {
				v, e := s.payment(ctx, tx, p.FacilityID, id)
				if e != nil {
					return e
				}
				return s.gatewayPaymentResult(ctx, tx, p, &v, result, request)
			}
			v, e := s.refund(ctx, tx, p.FacilityID, id)
			if e != nil {
				return e
			}
			return s.gatewayRefundResult(ctx, tx, p, &v, result, request)
		})
		if e != nil {
			return nil, false, e
		}
	}
	var result any
	e = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := s.lock(ctx, tx, p); e != nil {
			return e
		}
		if e := guard(tx); e != nil {
			return e
		}
		if kind == "payment" {
			v, e := s.paymentRead(ctx, tx, p.FacilityID, id)
			result = v
			return e
		}
		v, e := s.refund(ctx, tx, p.FacilityID, id)
		result = map[string]any{"item": v}
		return e
	})
	return bRaw(result), replay, e
}
func (s *BillingService) providerEvent(ctx context.Context, provider string, event BillingProviderEvent, request string) (json.RawMessage, bool, error) {
	if provider != s.ports.Provider || !revCode.MatchString(provider) || !revUUID.MatchString(event.FacilityID) || !revUUID.MatchString(event.PaymentID) || !textOK(event.EventID, 8, 200) || strings.ContainsAny(event.EventID, "\r\n\x00") || event.Currency != "IDR" || !textOK(event.ExternalID, 3, 200) || !textOK(event.EvidenceRef, 3, 500) || (event.Kind != "payment" && event.Kind != "refund") {
		return nil, false, bInvalid("Binding callback provider tidak lengkap.")
	}
	value, e := bMoney(event.Amount, false)
	if e != nil {
		return nil, false, e
	}
	hash := bHash(event)
	ctx = context.WithValue(ctx, billingProviderContextKey{}, billingProviderProof{Provider: provider, EventID: event.EventID})
	var result json.RawMessage
	replay := false
	e = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var source BillingPayment
		if e := tx.Where("facility_id=? AND id=?", event.FacilityID, event.PaymentID).Take(&source).Error; e != nil {
			return e
		}
		p := identityapi.Principal{ID: source.CreatedBy, FacilityID: source.FacilityID}
		if e := s.lock(ctx, tx, p); e != nil {
			return e
		}
		if source.Method != "digital" || source.Provider != provider {
			return bConflict("Callback bukan untuk pembayaran digital provider ini.")
		}
		var old billingProviderInbox
		e := tx.Where("facility_id=? AND provider=? AND event_id=?", p.FacilityID, provider, event.EventID).Take(&old).Error
		if e == nil {
			if old.PayloadHash != hash {
				return bConflict("Event ID provider sudah dipakai dengan payload berbeda.")
			}
			result = old.Result
			replay = true
			return nil
		}
		if !errors.Is(e, gorm.ErrRecordNotFound) {
			return e
		}
		r := BillingGatewayResult{ExternalID: event.ExternalID, Status: event.Status, EvidenceRef: event.EvidenceRef, OccurredAt: event.OccurredAt}
		if event.Kind == "payment" {
			if event.RefundID != "" || value.Cmp(source.Amount) != 0 {
				return bConflict("Nominal atau objek callback pembayaran berbeda.")
			}
			current, e := s.payment(ctx, tx, p.FacilityID, source.ID)
			if e != nil {
				return e
			}
			if e = s.gatewayPaymentResult(ctx, tx, p, &current, r, request); e != nil {
				return e
			}
			v, e := s.paymentRead(ctx, tx, p.FacilityID, source.ID)
			if e != nil {
				return e
			}
			result = bRaw(v)
		} else {
			if !revUUID.MatchString(event.RefundID) {
				return bInvalid("Refund ID callback wajib UUID.")
			}
			current, e := s.refund(ctx, tx, p.FacilityID, event.RefundID)
			if e != nil {
				return e
			}
			if current.PaymentID != source.ID || current.Method != "digital" || current.Provider != provider || value.Cmp(current.Amount) != 0 {
				return bConflict("Nominal atau binding callback refund berbeda.")
			}
			if e = s.gatewayRefundResult(ctx, tx, p, &current, r, request); e != nil {
				return e
			}
			result = bRaw(map[string]any{"item": current})
		}
		return tx.Create(&billingProviderInbox{FacilityID: p.FacilityID, Provider: provider, EventID: event.EventID, PayloadHash: hash, Result: result, CreatedAt: s.now()}).Error
	})
	return result, replay, e
}
