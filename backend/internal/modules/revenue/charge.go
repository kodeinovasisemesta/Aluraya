package revenue

import (
	financeapi "aluraya/backend/internal/modules/finance/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	revenueapi "aluraya/backend/internal/modules/revenue/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/decimal"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"regexp"
	"strings"
	"time"
)

type Charge struct {
	ID                 string                   `json:"id"`
	FacilityID         string                   `json:"facility_id"`
	Kind               string                   `json:"kind"`
	QuoteID            string                   `json:"quote_id"`
	SourceDomain       string                   `json:"source_domain"`
	SourceKey          string                   `json:"source_key"`
	SourceRevision     int64                    `json:"source_revision"`
	ComponentKey       string                   `json:"component_key"`
	EventKind          string                   `json:"event_kind"`
	Synthetic          bool                     `json:"synthetic"`
	PayloadHash        string                   `json:"-"`
	RequestKey         string                   `json:"-"`
	OriginalPatientID  string                   `json:"original_patient_id"`
	CanonicalPatientID string                   `json:"canonical_patient_id"`
	PatientSnapshot    json.RawMessage          `json:"patient_snapshot" gorm:"type:jsonb"`
	PriceSnapshot      revenueapi.PriceSnapshot `json:"price_snapshot" gorm:"serializer:json;type:jsonb"`
	Currency           string                   `json:"currency"`
	Quantity           string                   `json:"quantity" gorm:"type:numeric(20,4)"`
	NetAmount          string                   `json:"net_amount" gorm:"type:numeric(20,4)"`
	PatientAmount      string                   `json:"patient_amount" gorm:"type:numeric(20,4)"`
	PayerAmount        string                   `json:"payer_amount" gorm:"type:numeric(20,4)"`
	FinanceIntentID    string                   `json:"finance_intent_id"`
	ReversalOfID       *string                  `json:"reversal_of_id"`
	Reason             string                   `json:"reason"`
	CreatedBy          string                   `json:"created_by"`
	CreatedAt          time.Time                `json:"created_at"`
}

func (Charge) TableName() string { return "revenue.charges" }

type chargeSlot struct {
	FacilityID     string
	SourceDomain   string
	SourceKey      string
	EventKind      string
	ComponentKey   string
	LastRevision   int64
	ActiveChargeID *string
	LastChargeID   *string
}

func (chargeSlot) TableName() string { return "revenue.source_claims" }

type chargeProblem struct {
	Status  int
	Message string
}

func (e *chargeProblem) Error() string   { return e.Message }
func (e *chargeProblem) HTTPStatus() int { return e.Status }
func chargeInvalid(msg string) error     { return &chargeProblem{422, msg} }
func chargeConflict(msg string) error    { return &chargeProblem{409, msg} }

var chargeUUID = regexp.MustCompile(`^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$`)
var chargeCode = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,63}$`)
var chargeKinds = map[string]string{"performed_procedure": "procedure", "performed_examination": "examination", "dispensed_drug": "drug", "occupied_room": "room", "completed_support": "support", "completed_package": "package", "used_consumable": "consumable"}

func chargeHash(v any) (string, error) {
	b, e := json.Marshal(v)
	if e != nil {
		return "", e
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:]), nil
}
func requireChargeTx(tx *gorm.DB) error {
	if tx == nil {
		return chargeInvalid("Transaksi domain pemanggil wajib digunakan.")
	}
	if _, ok := tx.Statement.ConnPool.(gorm.TxCommitter); !ok {
		return chargeInvalid("Capture wajib berada di transaksi domain aktif.")
	}
	return nil
}
func slotQuery(tx *gorm.DB, facility string, in revenueapi.CaptureInput) *gorm.DB {
	return tx.Where("facility_id=? AND source_domain=? AND source_key=? AND event_kind=? AND component_key=?", facility, in.SourceDomain, in.SourceKey, in.EventKind, in.ComponentKey)
}
func lockChargeSlot(ctx context.Context, tx *gorm.DB, facility string, in revenueapi.CaptureInput) (chargeSlot, error) {
	h, e := chargeHash([]any{facility, in.SourceDomain, in.SourceKey, in.EventKind, in.ComponentKey})
	if e != nil {
		return chargeSlot{}, e
	}
	if e = tx.WithContext(ctx).Exec("SELECT pg_advisory_xact_lock(hashtextextended(?,0))", "revenue-source:"+h).Error; e != nil {
		return chargeSlot{}, e
	}
	if e = tx.Exec("INSERT INTO revenue.source_claims(facility_id,source_domain,source_key,event_kind,component_key,last_revision) VALUES(?,?,?,?,?,0) ON CONFLICT DO NOTHING", facility, in.SourceDomain, in.SourceKey, in.EventKind, in.ComponentKey).Error; e != nil {
		return chargeSlot{}, e
	}
	var slot chargeSlot
	e = slotQuery(tx.Clauses(clause.Locking{Strength: "UPDATE"}), facility, in).Take(&slot).Error
	return slot, e
}
func chargeResult(v Charge, replayed bool) revenueapi.ChargeResult {
	return revenueapi.ChargeResult{ChargeID: v.ID, Kind: v.Kind, NetAmount: v.NetAmount, PatientAmount: v.PatientAmount, PayerAmount: v.PayerAmount, FinanceIntentID: v.FinanceIntentID, Replayed: replayed}
}
func chargeAudit(ctx context.Context, tx *gorm.DB, actor, facility, action, id, request string) error {
	return audit.Record(ctx, tx, audit.Event{ActorID: &actor, FacilityID: &facility, Action: action, ObjectType: "revenue_charge", ObjectID: id, RequestID: request, Outcome: "success"})
}

func (s *Service) Capture(ctx context.Context, tx *gorm.DB, facility string, in revenueapi.CaptureInput, actor, request string) (revenueapi.ChargeResult, error) {
	facility, actor = strings.ToLower(facility), strings.ToLower(actor)
	if e := requireChargeTx(tx); e != nil {
		return revenueapi.ChargeResult{}, e
	}
	if e := tx.WithContext(ctx).Exec("SELECT pg_advisory_xact_lock(hashtextextended(?,0))", "revenue-billing:"+facility).Error; e != nil {
		return revenueapi.ChargeResult{}, e
	}
	in.PatientID = strings.ToLower(in.PatientID)
	in.QuoteID = strings.ToLower(in.QuoteID)
	in.SourceDomain = strings.TrimSpace(in.SourceDomain)
	in.SourceKey = strings.TrimSpace(in.SourceKey)
	in.ComponentKey = strings.TrimSpace(in.ComponentKey)
	if !chargeUUID.MatchString(facility) || !chargeUUID.MatchString(actor) || !chargeUUID.MatchString(in.PatientID) || !chargeUUID.MatchString(in.QuoteID) || !chargeCode.MatchString(in.SourceDomain) || !chargeCode.MatchString(in.ComponentKey) || len(in.SourceKey) < 8 || len(in.SourceKey) > 128 || strings.ContainsAny(in.SourceKey, "\r\n\x00") || in.SourceRevision < 1 || chargeKinds[in.EventKind] == "" {
		return revenueapi.ChargeResult{}, chargeInvalid("Sumber pelaksanaan, komponen, revisi dan quote/pasien wajib valid.")
	}
	if in.SourceDomain == "development.manual" && (!in.Synthetic || (s.ports.Environment != "development" && s.ports.Environment != "test")) {
		return revenueapi.ChargeResult{}, &chargeProblem{403, "Uji charge hanya tersedia untuk lingkungan development/test dengan synthetic=true."}
	}
	if in.Synthetic && in.SourceDomain != "development.manual" {
		return revenueapi.ChargeResult{}, chargeInvalid("Sumber sintetis harus development.manual.")
	}
	if e := identityapi.ValidateUser(ctx, tx, facility, actor); e != nil {
		return revenueapi.ChargeResult{}, chargeInvalid("Actor aktif pada fasilitas ini diperlukan.")
	}
	hash, e := chargeHash(in)
	if e != nil {
		return revenueapi.ChargeResult{}, e
	}
	var prior Charge
	e = slotQuery(tx, facility, in).Where("kind='charge' AND source_revision=?", in.SourceRevision).Take(&prior).Error
	if e == nil {
		if prior.PayloadHash != hash {
			return revenueapi.ChargeResult{}, chargeConflict("Kunci sumber/revisi telah dipakai untuk isi berbeda.")
		}
		return chargeResult(prior, true), nil
	}
	if !errors.Is(e, gorm.ErrRecordNotFound) {
		return revenueapi.ChargeResult{}, e
	}
	quote, e := s.LoadQuote(ctx, tx, facility, in.QuoteID)
	if e != nil {
		return revenueapi.ChargeResult{}, e
	}
	if !quote.ExpiresAt.After(s.now()) {
		return revenueapi.ChargeResult{}, chargeConflict("Quote kedaluwarsa. Buat preview baru sebelum capture.")
	}
	price := quote.Snapshot
	if chargeKinds[in.EventKind] != price.ServiceKind {
		return revenueapi.ChargeResult{}, chargeInvalid("Event harus sesuai layanan quote: performed, dispensed, occupied atau completed.")
	}
	if s.ports.MPIReferences == nil || s.ports.MPIResolver == nil || s.ports.MPIIdentitySnapshots == nil || s.ports.Finance == nil {
		return revenueapi.ChargeResult{}, errors.New("charge dependencies unavailable")
	}
	referenceKey := "capture:" + hash + ":" + strconvInt(in.SourceRevision)
	if e = s.ports.MPIReferences.RecordReferenceUse(ctx, tx, facility, in.PatientID, "revenue.charge", referenceKey); e != nil {
		return revenueapi.ChargeResult{}, e
	}
	resolved, e := s.ports.MPIResolver.ResolveReference(ctx, tx, facility, in.PatientID)
	if e != nil {
		return revenueapi.ChargeResult{}, e
	}
	snapshot, e := s.ports.MPIIdentitySnapshots.SnapshotReference(ctx, tx, facility, in.PatientID)
	if e != nil {
		return revenueapi.ChargeResult{}, e
	}
	patientJSON, e := json.Marshal(snapshot)
	if e != nil {
		return revenueapi.ChargeResult{}, e
	}
	// Patient locks precede source claims so multiple components for one patient
	// in a caller transaction cannot deadlock with a concurrent source capture.
	slot, e := lockChargeSlot(ctx, tx, facility, in)
	if e != nil {
		return revenueapi.ChargeResult{}, e
	}
	e = slotQuery(tx, facility, in).Where("kind='charge' AND source_revision=?", in.SourceRevision).Take(&prior).Error
	if e == nil {
		if prior.PayloadHash != hash {
			return revenueapi.ChargeResult{}, chargeConflict("Kunci sumber/revisi telah dipakai untuk isi berbeda.")
		}
		return chargeResult(prior, true), nil
	}
	if !errors.Is(e, gorm.ErrRecordNotFound) {
		return revenueapi.ChargeResult{}, e
	}
	if slot.ActiveChargeID != nil {
		return revenueapi.ChargeResult{}, chargeConflict("Masih ada charge aktif untuk sumber dan komponen ini. Reverse penuh terlebih dahulu.")
	}
	if in.SourceRevision <= slot.LastRevision {
		return revenueapi.ChargeResult{}, chargeConflict("Rebill memerlukan revisi sumber lebih tinggi sesudah reversal.")
	}
	if !quote.ExpiresAt.After(s.now()) {
		return revenueapi.ChargeResult{}, chargeConflict("Quote kedaluwarsa. Buat preview baru sebelum capture.")
	}
	priceJSON, e := json.Marshal(price)
	if e != nil {
		return revenueapi.ChargeResult{}, e
	}
	id, e := audit.NewID()
	if e != nil {
		return revenueapi.ChargeResult{}, e
	}
	intent, e := s.ports.Finance.RecordIntent(ctx, tx, financeapi.Input{FacilityID: facility, SourceKey: "charge:" + id, SourceType: "charge", SourceID: id, Currency: price.Currency, PatientAmount: price.PatientAmount, PayerAmount: price.PayerAmount, NetAmount: price.NetAmount, MoneySnapshot: priceJSON, ActorID: actor, RequestID: request})
	if e != nil {
		return revenueapi.ChargeResult{}, e
	}
	v := Charge{ID: id, FacilityID: facility, Kind: "charge", QuoteID: quote.ID, SourceDomain: in.SourceDomain, SourceKey: in.SourceKey, SourceRevision: in.SourceRevision, ComponentKey: in.ComponentKey, EventKind: in.EventKind, Synthetic: in.Synthetic, PayloadHash: hash, OriginalPatientID: in.PatientID, CanonicalPatientID: resolved.CanonicalPatientID, PatientSnapshot: patientJSON, PriceSnapshot: price, Currency: price.Currency, Quantity: price.Quantity, NetAmount: price.NetAmount, PatientAmount: price.PatientAmount, PayerAmount: price.PayerAmount, FinanceIntentID: intent.ID, CreatedBy: actor, CreatedAt: s.now()}
	if e = tx.WithContext(ctx).Create(&v).Error; e != nil {
		return revenueapi.ChargeResult{}, e
	}
	if e = slotQuery(tx.Model(&chargeSlot{}), facility, in).Updates(map[string]any{"active_charge_id": v.ID, "last_charge_id": v.ID, "last_revision": in.SourceRevision}).Error; e != nil {
		return revenueapi.ChargeResult{}, e
	}
	if e = chargeAudit(ctx, tx, actor, facility, "revenue.charge.captured", id, request); e != nil {
		return revenueapi.ChargeResult{}, e
	}
	return chargeResult(v, false), nil
}
func strconvInt(v int64) string { return fmt.Sprintf("%d", v) }

func negativePrice(p revenueapi.PriceSnapshot) (revenueapi.PriceSnapshot, error) {
	for _, v := range []*string{&p.Quantity, &p.GrossAmount, &p.DiscountAmount, &p.UnroundedNetAmount, &p.RoundingAdjustment, &p.NetAmount, &p.UnroundedPayerAmount, &p.PatientAmount, &p.PayerAmount} {
		d, e := decimal.Parse(*v)
		if e != nil {
			return p, e
		}
		n, e := d.Neg()
		if e != nil {
			return p, e
		}
		*v = n.String()
	}
	return p, nil
}
func (s *Service) reverseCharge(ctx context.Context, tx *gorm.DB, facility, id, key, reason, actor, request string) (Charge, bool, error) {
	facility, actor, id = strings.ToLower(facility), strings.ToLower(actor), strings.ToLower(id)
	if e := requireChargeTx(tx); e != nil {
		return Charge{}, false, e
	}
	if e := tx.WithContext(ctx).Exec("SELECT pg_advisory_xact_lock(hashtextextended(?,0))", "revenue-billing:"+facility).Error; e != nil {
		return Charge{}, false, e
	}
	if !chargeUUID.MatchString(id) || len(strings.TrimSpace(key)) < 8 || len(key) > 128 || strings.ContainsAny(key, "\r\n\x00") || len(strings.TrimSpace(reason)) < 10 || len(reason) > 2000 {
		return Charge{}, false, chargeInvalid("ID, kunci reversal dan alasan minimal 10 karakter diperlukan.")
	}
	reason = strings.TrimSpace(reason)
	key = strings.TrimSpace(key)
	hash, e := chargeHash([]string{strings.ToLower(id), key, reason})
	if e != nil {
		return Charge{}, false, e
	}
	var prior Charge
	e = tx.Where("facility_id=? AND kind='reversal' AND request_key=?", facility, key).Take(&prior).Error
	if e == nil {
		if prior.PayloadHash != hash {
			return Charge{}, false, chargeConflict("Kunci reversal telah dipakai untuk isi berbeda.")
		}
		return prior, true, nil
	}
	if !errors.Is(e, gorm.ErrRecordNotFound) {
		return Charge{}, false, e
	}
	var original Charge
	if e = tx.Where("id=? AND facility_id=? AND kind='charge'", id, facility).Take(&original).Error; e != nil {
		return Charge{}, false, e
	}
	if original.SourceDomain == "frontdesk.adt.room" {
		return Charge{}, false, chargeConflict("Biaya okupansi kamar mengikuti koreksi Billing yang ditinjau; reversal terpisah akan memutus bukti stay asal.")
	}
	bound, e := IsChargeBillingBound(ctx, tx, facility, original.ID)
	if e != nil {
		return Charge{}, false, e
	}
	if bound {
		return Charge{}, false, chargeConflict("Charge terikat paket/invoice; gunakan koreksi billing yang ditinjau.")
	}
	in := revenueapi.CaptureInput{SourceDomain: original.SourceDomain, SourceKey: original.SourceKey, EventKind: original.EventKind, ComponentKey: original.ComponentKey}
	if s.ports.MPIReferences == nil || s.ports.MPIResolver == nil || s.ports.Finance == nil {
		return Charge{}, false, errors.New("charge dependencies unavailable")
	}
	if e = s.ports.MPIReferences.RecordReferenceUse(ctx, tx, facility, original.OriginalPatientID, "revenue.charge", "reverse:"+hash); e != nil {
		return Charge{}, false, e
	}
	if _, e = s.ports.MPIResolver.ResolveReference(ctx, tx, facility, original.OriginalPatientID); e != nil {
		return Charge{}, false, e
	}
	if e = tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?,0))", "revenue-reverse:"+facility+":"+key).Error; e != nil {
		return Charge{}, false, e
	}
	e = tx.Where("facility_id=? AND kind='reversal' AND request_key=?", facility, key).Take(&prior).Error
	if e == nil {
		if prior.PayloadHash != hash {
			return Charge{}, false, chargeConflict("Kunci reversal telah dipakai untuk isi berbeda.")
		}
		return prior, true, nil
	}
	if !errors.Is(e, gorm.ErrRecordNotFound) {
		return Charge{}, false, e
	}
	slot, e := lockChargeSlot(ctx, tx, facility, in)
	if e != nil {
		return Charge{}, false, e
	}
	if slot.ActiveChargeID == nil || *slot.ActiveChargeID != original.ID {
		return Charge{}, false, chargeConflict("Charge sudah direverse atau bukan charge aktif sumber ini.")
	}
	price, e := negativePrice(original.PriceSnapshot)
	if e != nil {
		return Charge{}, false, e
	}
	moneyJSON, e := json.Marshal(price)
	if e != nil {
		return Charge{}, false, e
	}
	newID, e := audit.NewID()
	if e != nil {
		return Charge{}, false, e
	}
	intent, e := s.ports.Finance.RecordIntent(ctx, tx, financeapi.Input{FacilityID: facility, SourceKey: "reversal:" + newID, SourceType: "reversal", SourceID: newID, Currency: original.Currency, PatientAmount: price.PatientAmount, PayerAmount: price.PayerAmount, NetAmount: price.NetAmount, MoneySnapshot: moneyJSON, ReversalOfIntentID: &original.FinanceIntentID, ActorID: actor, RequestID: request})
	if e != nil {
		return Charge{}, false, e
	}
	v := original
	v.ID = newID
	v.Kind = "reversal"
	v.RequestKey = key
	v.PayloadHash = hash
	v.ReversalOfID = &original.ID
	v.Reason = reason
	v.PriceSnapshot = price
	v.Quantity = price.Quantity
	v.NetAmount = price.NetAmount
	v.PatientAmount = price.PatientAmount
	v.PayerAmount = price.PayerAmount
	v.FinanceIntentID = intent.ID
	v.CreatedBy = actor
	v.CreatedAt = s.now()
	if e = tx.Create(&v).Error; e != nil {
		return Charge{}, false, e
	}
	if e = slotQuery(tx.Model(&chargeSlot{}), facility, in).Update("active_charge_id", nil).Error; e != nil {
		return Charge{}, false, e
	}
	if e = chargeAudit(ctx, tx, actor, facility, "revenue.charge.reversed", v.ID, request); e != nil {
		return Charge{}, false, e
	}
	return v, false, nil
}
