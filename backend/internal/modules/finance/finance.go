package finance

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	financeapi "aluraya/backend/internal/modules/finance/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Service struct {
	writer ledgerWriter
	db     *gorm.DB
	now    func() time.Time
}

func New(db *gorm.DB) *Service {
	return &Service{writer: approvedLedgerWriter{}, db: db, now: func() time.Time { return time.Now().UTC() }}
}

type Mapping struct {
	ID                     string     `json:"id"`
	FacilityID             string     `json:"facility_id"`
	LineageID              string     `json:"lineage_id"`
	Code                   string     `json:"code"`
	Name                   string     `json:"name"`
	PatientARAccount       string     `json:"patient_ar_account"`
	PayerARAccount         string     `json:"payer_ar_account"`
	UnbilledRevenueAccount string     `json:"unbilled_revenue_account"`
	EffectiveAt            time.Time  `json:"effective_at"`
	Revision               int64      `json:"revision"`
	Version                int64      `json:"version"`
	Status                 string     `json:"status"`
	CreatedBy              string     `json:"created_by"`
	LastEditedBy           string     `json:"last_edited_by"`
	SubmittedBy            *string    `json:"submitted_by"`
	ReviewedBy             *string    `json:"reviewed_by"`
	ReviewedAt             *time.Time `json:"reviewed_at"`
	CreatedAt              time.Time  `json:"created_at"`
	UpdatedAt              time.Time  `json:"updated_at"`
}

func (Mapping) TableName() string { return "finance.mappings" }

type Line struct {
	AccountCode string `json:"account_code"`
	Dimension   string `json:"dimension"`
	DR          string `json:"dr"`
	CR          string `json:"cr"`
}
type Intent struct {
	ID                 string          `json:"id"`
	FacilityID         string          `json:"facility_id"`
	SourceKey          string          `json:"source_key"`
	SourceType         string          `json:"source_type"`
	SourceID           string          `json:"source_id"`
	PayloadHash        string          `json:"-"`
	Currency           string          `json:"currency"`
	Status             string          `json:"status"`
	PatientAmount      string          `json:"patient_amount" gorm:"type:numeric(20,4)"`
	PayerAmount        string          `json:"payer_amount" gorm:"type:numeric(20,4)"`
	NetAmount          string          `json:"net_amount" gorm:"type:numeric(20,4)"`
	TotalDR            string          `json:"total_dr" gorm:"type:numeric(20,4)"`
	TotalCR            string          `json:"total_cr" gorm:"type:numeric(20,4)"`
	MappingID          string          `json:"mapping_id"`
	MappingSnapshot    json.RawMessage `json:"mapping_snapshot" gorm:"type:jsonb"`
	MoneySnapshot      json.RawMessage `json:"money_snapshot" gorm:"type:jsonb"`
	Lines              json.RawMessage `json:"lines" gorm:"type:jsonb"`
	ReversalOfIntentID *string         `json:"reversal_of_intent_id"`
	CreatedAt          time.Time       `json:"created_at"`
}

func (Intent) TableName() string { return "finance.posting_intents" }

type problem struct {
	Status  int
	Message string
}

func (p *problem) Error() string   { return p.Message }
func (p *problem) HTTPStatus() int { return p.Status }
func invalid(msg string) error     { return &problem{422, msg} }
func conflict(msg string) error    { return &problem{409, msg} }
func forbidden(msg string) error   { return &problem{403, msg} }
func digest(v any) (string, error) {
	b, e := json.Marshal(v)
	if e != nil {
		return "", e
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:]), nil
}
func canonicalJSON(raw json.RawMessage) (json.RawMessage, error) {
	var v any
	if len(raw) > 65536 || !json.Valid(raw) {
		return nil, invalid("Snapshot uang harus JSON valid.")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if d.Decode(&v) != nil {
		return nil, invalid("Snapshot uang harus JSON valid.")
	}
	return json.Marshal(v)
}
func event(ctx context.Context, tx *gorm.DB, actor, facility, action, id, request string) error {
	return audit.Record(ctx, tx, audit.Event{ActorID: &actor, FacilityID: &facility, Action: action, ObjectType: "finance_intent", ObjectID: id, RequestID: request, Outcome: "success"})
}

func (s *Service) RecordIntent(ctx context.Context, tx *gorm.DB, in financeapi.Input) (financeapi.Result, error) {
	in.FacilityID, in.SourceID, in.ActorID = strings.ToLower(in.FacilityID), strings.ToLower(in.SourceID), strings.ToLower(in.ActorID)
	if in.ReversalOfIntentID != nil {
		v := strings.ToLower(*in.ReversalOfIntentID)
		in.ReversalOfIntentID = &v
	}
	if tx == nil {
		return financeapi.Result{}, invalid("Transaksi pemanggil wajib digunakan.")
	}
	if _, ok := tx.Statement.ConnPool.(gorm.TxCommitter); !ok {
		return financeapi.Result{}, invalid("Transaksi domain aktif wajib digunakan.")
	}
	if !finUUID.MatchString(in.FacilityID) || !finUUID.MatchString(in.SourceID) || !finUUID.MatchString(in.ActorID) || !text(in.SourceKey, 8, 200) || in.Currency != "IDR" || (in.SourceType != "charge" && in.SourceType != "reversal") {
		return financeapi.Result{}, invalid("Sumber intent atau mata uang tidak valid.")
	}
	patient, e := decimal.Parse(in.PatientAmount)
	if e != nil {
		return financeapi.Result{}, invalid("Nominal pasien tidak valid.")
	}
	payer, e := decimal.Parse(in.PayerAmount)
	if e != nil {
		return financeapi.Result{}, invalid("Nominal penjamin tidak valid.")
	}
	net, e := decimal.Parse(in.NetAmount)
	if e != nil {
		return financeapi.Result{}, invalid("Nominal total tidak valid.")
	}
	if !patient.IsInteger() || !payer.IsInteger() || !net.IsInteger() {
		return financeapi.Result{}, invalid("Nominal alokasi final IDR harus bulat sesuai snapshot harga.")
	}
	sum, e := patient.Add(payer)
	if e != nil || sum.Cmp(net) != 0 {
		return financeapi.Result{}, invalid("Alokasi pasien dan penjamin harus sama dengan total.")
	}
	if (in.SourceType == "charge" && (patient.Sign() < 0 || payer.Sign() < 0 || net.Sign() < 0 || in.ReversalOfIntentID != nil)) || (in.SourceType == "reversal" && (patient.Sign() > 0 || payer.Sign() > 0 || net.Sign() > 0 || in.ReversalOfIntentID == nil)) {
		return financeapi.Result{}, invalid("Tanda nominal tidak sesuai charge/reversal.")
	}
	in.PatientAmount, in.PayerAmount, in.NetAmount = patient.String(), payer.String(), net.String()
	in.MoneySnapshot, e = canonicalJSON(in.MoneySnapshot)
	if e != nil {
		return financeapi.Result{}, e
	}
	hash, e := digest(in)
	if e != nil {
		return financeapi.Result{}, e
	}
	if e = tx.WithContext(ctx).Exec("SELECT pg_advisory_xact_lock(hashtextextended(?,0))", "finance-intent:"+in.FacilityID+":"+in.SourceKey).Error; e != nil {
		return financeapi.Result{}, e
	}
	var prior Intent
	e = tx.Where("facility_id=? AND source_key=?", in.FacilityID, in.SourceKey).Take(&prior).Error
	if e == nil {
		if prior.PayloadHash != hash {
			return financeapi.Result{}, conflict("Kunci intent sudah dipakai untuk isi berbeda.")
		}
		return financeapi.Result{ID: prior.ID, Status: prior.Status, Replayed: true}, nil
	}
	if !errors.Is(e, gorm.ErrRecordNotFound) {
		return financeapi.Result{}, e
	}
	var mapping Mapping
	var mappingJSON json.RawMessage
	if in.SourceType == "reversal" {
		var original Intent
		if e = tx.Where("id=? AND facility_id=? AND source_type='charge'", *in.ReversalOfIntentID, in.FacilityID).Take(&original).Error; e != nil {
			return financeapi.Result{}, e
		}
		for _, pair := range [][2]string{{original.PatientAmount, in.PatientAmount}, {original.PayerAmount, in.PayerAmount}, {original.NetAmount, in.NetAmount}} {
			v, e := decimal.Parse(pair[0])
			if e != nil {
				return financeapi.Result{}, e
			}
			neg, e := v.Neg()
			if e != nil || neg.String() != pair[1] {
				return financeapi.Result{}, invalid("Reversal harus tepat negatif intent asli.")
			}
		}
		if original.Currency != in.Currency {
			return financeapi.Result{}, invalid("Mata uang reversal berubah.")
		}
		mappingJSON = original.MappingSnapshot
		if e = json.Unmarshal(mappingJSON, &mapping); e != nil {
			return financeapi.Result{}, e
		}
	} else {
		if e = tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("facility_id=? AND status='active' AND effective_at<=?", in.FacilityID, s.now()).Take(&mapping).Error; e != nil {
			if errors.Is(e, gorm.ErrRecordNotFound) {
				return financeapi.Result{}, conflict("Mapping akun aktif belum disetujui.")
			}
			return financeapi.Result{}, e
		}
		mappingJSON, e = json.Marshal(mapping)
		if e != nil {
			return financeapi.Result{}, e
		}
	}
	zero := "0.0000"
	lines := []Line{{AccountCode: mapping.PatientARAccount, Dimension: "patient_ar", DR: patient.String(), CR: zero}, {AccountCode: mapping.PayerARAccount, Dimension: "payer_ar", DR: payer.String(), CR: zero}, {AccountCode: mapping.UnbilledRevenueAccount, Dimension: "unbilled_revenue", DR: zero, CR: net.String()}}
	total := net
	if in.SourceType == "reversal" {
		pa, _ := patient.Neg()
		py, _ := payer.Neg()
		n, _ := net.Neg()
		total = n
		lines = []Line{{AccountCode: mapping.PatientARAccount, Dimension: "patient_ar", DR: zero, CR: pa.String()}, {AccountCode: mapping.PayerARAccount, Dimension: "payer_ar", DR: zero, CR: py.String()}, {AccountCode: mapping.UnbilledRevenueAccount, Dimension: "unbilled_revenue", DR: n.String(), CR: zero}}
	}
	linesJSON, e := json.Marshal(lines)
	if e != nil {
		return financeapi.Result{}, e
	}
	id, e := audit.NewID()
	if e != nil {
		return financeapi.Result{}, e
	}
	v := Intent{ID: id, FacilityID: in.FacilityID, SourceKey: in.SourceKey, SourceType: in.SourceType, SourceID: in.SourceID, PayloadHash: hash, Currency: in.Currency, Status: "native_pending", PatientAmount: in.PatientAmount, PayerAmount: in.PayerAmount, NetAmount: in.NetAmount, TotalDR: total.String(), TotalCR: total.String(), MappingID: mapping.ID, MappingSnapshot: mappingJSON, MoneySnapshot: in.MoneySnapshot, Lines: linesJSON, ReversalOfIntentID: in.ReversalOfIntentID, CreatedAt: s.now()}
	if e = tx.WithContext(ctx).Create(&v).Error; e != nil {
		return financeapi.Result{}, e
	}
	if e = event(ctx, tx, in.ActorID, in.FacilityID, "finance.intent.recorded", v.ID, in.RequestID); e != nil {
		return financeapi.Result{}, e
	}
	return financeapi.Result{ID: v.ID, Status: v.Status}, nil
}
func text(v string, min, max int) bool { return len(strings.TrimSpace(v)) >= min && len(v) <= max }
