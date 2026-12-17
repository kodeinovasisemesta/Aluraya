package finance

import (
	financeapi "aluraya/backend/internal/modules/finance/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/decimal"
	"aluraya/backend/internal/platform/outbox"
	"context"
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"regexp"
	"strings"
	"time"
)

type CashMapping struct {
	ID                      string     `json:"id"`
	FacilityID              string     `json:"facility_id"`
	LineageID               string     `json:"lineage_id"`
	Code                    string     `json:"code"`
	Name                    string     `json:"name"`
	CashAccount             string     `json:"cash_account"`
	BankAccount             string     `json:"bank_account"`
	DepositLiabilityAccount string     `json:"deposit_liability_account"`
	DiscountAccount         string     `json:"discount_account"`
	EffectiveAt             time.Time  `json:"effective_at"`
	Revision                int64      `json:"revision"`
	Version                 int64      `json:"version"`
	Status                  string     `json:"status"`
	CreatedBy               string     `json:"created_by"`
	LastEditedBy            string     `json:"last_edited_by"`
	SubmittedBy             *string    `json:"submitted_by"`
	ReviewedBy              *string    `json:"reviewed_by"`
	ReviewedAt              *time.Time `json:"reviewed_at"`
	CreatedAt               time.Time  `json:"created_at"`
	UpdatedAt               time.Time  `json:"updated_at"`
}

func (CashMapping) TableName() string { return "finance.cash_mappings" }

type SettlementIntent struct {
	VerifiedProvider   string          `json:"verified_provider"`
	ProviderEventID    string          `json:"provider_event_id"`
	ReversalOfIntentID *string         `json:"reversal_of_intent_id"`
	ID                 string          `json:"id"`
	FacilityID         string          `json:"facility_id"`
	SourceKey          string          `json:"source_key"`
	SourceID           string          `json:"source_id"`
	PayloadHash        string          `json:"-"`
	Kind               string          `json:"kind"`
	Method             string          `json:"method"`
	Party              string          `json:"party"`
	PatientID          string          `json:"patient_id"`
	InvoiceID          *string         `json:"invoice_id"`
	PaymentID          *string         `json:"payment_id"`
	Amount             string          `json:"amount" gorm:"type:numeric(20,4)"`
	PatientAmount      string          `json:"patient_amount" gorm:"type:numeric(20,4)"`
	PayerAmount        string          `json:"payer_amount" gorm:"type:numeric(20,4)"`
	Currency           string          `json:"currency"`
	Status             string          `json:"status"`
	TotalDR            string          `json:"total_dr" gorm:"type:numeric(20,4)"`
	TotalCR            string          `json:"total_cr" gorm:"type:numeric(20,4)"`
	CashMappingID      string          `json:"cash_mapping_id"`
	ARMappingID        string          `json:"ar_mapping_id"`
	DepositMappingID   string          `json:"deposit_mapping_id"`
	MappingSnapshot    json.RawMessage `json:"mapping_snapshot" gorm:"type:jsonb"`
	Lines              json.RawMessage `json:"lines" gorm:"type:jsonb"`
	OccurredAt         time.Time       `json:"occurred_at"`
	CreatedAt          time.Time       `json:"created_at"`
}

func (SettlementIntent) TableName() string { return "finance.settlement_intents" }

func settlementTx(tx *gorm.DB) bool {
	if tx == nil || tx.Statement == nil {
		return false
	}
	_, ok := tx.Statement.ConnPool.(gorm.TxCommitter)
	return ok
}
func settlementMoney(v string) (decimal.Decimal, error) {
	n, e := decimal.Parse(v)
	if e != nil || !n.IsInteger() {
		return n, invalid("Nominal settlement harus string IDR bulat dengan maksimum empat pecahan.")
	}
	return n, nil
}

func settlementLines(in financeapi.SettlementInput, cash CashMapping, ar Mapping, deposit CashMapping) ([]Line, decimal.Decimal, error) {
	zero := decimal.MustParse("0")
	total := zero
	lines := []Line{}
	accounts := map[string]string{"cash": cash.CashAccount, "bank": cash.BankAccount, "deposit_liability": deposit.DepositLiabilityAccount, "discount": cash.DiscountAccount, "patient_ar": ar.PatientARAccount, "payer_ar": ar.PayerARAccount, "unbilled_revenue": ar.UnbilledRevenueAccount}
	add := func(dim string, n decimal.Decimal, dr bool) error {
		if n.IsZero() {
			return nil
		}
		if n.Sign() < 0 {
			return invalid("Baris settlement tidak boleh negatif.")
		}
		line := Line{AccountCode: accounts[dim], Dimension: dim, DR: zero.String(), CR: zero.String()}
		if line.AccountCode == "" {
			return invalid("Mapping settlement tidak lengkap.")
		}
		if dr {
			line.DR = n.String()
			var e error
			total, e = total.Add(n)
			if e != nil {
				return e
			}
		} else {
			line.CR = n.String()
		}
		lines = append(lines, line)
		return nil
	}
	p, e := settlementMoney(in.PatientAmount)
	if e != nil {
		return nil, total, e
	}
	y, e := settlementMoney(in.PayerAmount)
	if e != nil {
		return nil, total, e
	}
	amount, e := settlementMoney(in.Amount)
	if e != nil {
		return nil, total, e
	}
	sum, e := p.Add(y)
	if e != nil || sum.Cmp(amount) != 0 {
		return nil, total, invalid("Alokasi settlement tidak sama dengan total sumber.")
	}
	if in.Kind != "package_adjustment" && (amount.Sign() <= 0 || p.Sign() < 0 || y.Sign() < 0) {
		return nil, total, invalid("Nominal settlement harus positif.")
	}
	moneyDim := ""
	if in.Method == "cash" {
		moneyDim = "cash"
	} else if in.Method == "digital" {
		moneyDim = "bank"
	}
	partyValid := func() bool { return in.Party == "patient" && y.IsZero() || in.Party == "payer" && p.IsZero() }
	pair := func(debit, credit string, n decimal.Decimal) error {
		if e := add(debit, n, true); e != nil {
			return e
		}
		return add(credit, n, false)
	}
	switch in.Kind {
	case "bank_receipt":
		if in.Method != "bank_transfer" || in.Party != "payer" || !p.IsZero() || in.InvoiceID == "" || in.PaymentID == "" || in.SourceID != in.PaymentID || in.ARMappingID == "" {
			return nil, total, invalid("Transfer penjamin wajib berasal dari pembayaran invoice yang disetujui.")
		}
		e = pair("bank", "payer_ar", amount)
	case "cash_receipt", "digital_receipt":
		if moneyDim == "" || !partyValid() || in.InvoiceID == "" || in.PaymentID == "" || in.Kind == "cash_receipt" && in.Method != "cash" || in.Kind == "digital_receipt" && in.Method != "digital" {
			return nil, total, invalid("Sumber penerimaan, pihak, metode dan invoice wajib cocok.")
		}
		if e = add(moneyDim, amount, true); e == nil {
			e = add("patient_ar", p, false)
		}
		if e == nil {
			e = add("payer_ar", y, false)
		}
	case "deposit_receipt":
		if moneyDim == "" || in.Party != "patient" || !y.IsZero() || in.InvoiceID != "" || in.PaymentID == "" {
			return nil, total, invalid("Deposit harus penerimaan pasien tanpa invoice.")
		}
		e = pair(moneyDim, "deposit_liability", amount)
	case "deposit_apply":
		if in.Party != "patient" || !y.IsZero() || in.InvoiceID == "" || in.PaymentID == "" || in.Method != "deposit" {
			return nil, total, invalid("Aplikasi deposit hanya ke piutang pasien dari sumber deposit.")
		}
		e = pair("deposit_liability", "patient_ar", amount)
	case "credit":
		if in.InvoiceID == "" || in.Method != "internal" {
			return nil, total, invalid("Koreksi kredit wajib bersumber invoice yang disetujui.")
		}
		if e = add("discount", amount, true); e == nil {
			e = add("patient_ar", p, false)
		}
		if e == nil {
			e = add("payer_ar", y, false)
		}
	case "refund":
		if moneyDim == "" || !partyValid() || in.InvoiceID == "" || in.PaymentID == "" {
			return nil, total, invalid("Refund wajib merujuk penerimaan dan invoice asli.")
		}
		if e = add("patient_ar", p, true); e == nil {
			e = add("payer_ar", y, true)
		}
		if e == nil {
			e = add(moneyDim, amount, false)
		}
	case "deposit_refund":
		if moneyDim == "" || in.Party != "patient" || !y.IsZero() || in.InvoiceID != "" || in.PaymentID == "" {
			return nil, total, invalid("Refund deposit wajib merujuk penerimaan deposit asli.")
		}
		e = pair("deposit_liability", moneyDim, amount)
	case "package_adjustment":
		if in.InvoiceID == "" || in.Method != "internal" || p.IsZero() && y.IsZero() {
			return nil, total, invalid("Selisih paket wajib mempunyai perubahan alokasi invoice.")
		}
		// A change in cost share transfers AR between parties first. Only the
		// remaining net price difference changes revenue or discount.
		if p.Sign() > 0 && y.Sign() < 0 {
			n, _ := y.Neg()
			if p.Cmp(n) < 0 {
				n = p
			}
			if e = pair("patient_ar", "payer_ar", n); e != nil {
				return nil, total, e
			}
			p, _ = p.Sub(n)
			y, _ = y.Add(n)
		} else if p.Sign() < 0 && y.Sign() > 0 {
			n, _ := p.Neg()
			if y.Cmp(n) < 0 {
				n = y
			}
			if e = pair("payer_ar", "patient_ar", n); e != nil {
				return nil, total, e
			}
			p, _ = p.Add(n)
			y, _ = y.Sub(n)
		}
		for _, v := range []struct {
			dim string
			n   decimal.Decimal
		}{{"patient_ar", p}, {"payer_ar", y}} {
			if v.n.Sign() > 0 {
				e = pair(v.dim, "unbilled_revenue", v.n)
			} else if v.n.Sign() < 0 {
				n, _ := v.n.Neg()
				e = pair("discount", v.dim, n)
			}
			if e != nil {
				break
			}
		}
	default:
		return nil, total, invalid("Jenis kejadian settlement belum didukung.")
	}
	if e != nil {
		return nil, total, e
	}
	if len(lines) < 2 || total.Sign() <= 0 {
		return nil, total, invalid("Settlement tidak menghasilkan baris berimbang.")
	}
	var cr decimal.Decimal
	for _, l := range lines {
		v, _ := decimal.Parse(l.CR)
		cr, e = cr.Add(v)
		if e != nil {
			return nil, total, e
		}
	}
	if cr.Cmp(total) != 0 {
		return nil, total, invalid("Baris settlement tidak berimbang.")
	}
	return lines, total, nil
}

// RecordSettlement never opens its own transaction and cannot mark a GL or ERP
// posting as complete. Billing proves the money/source event and propagates any
// failure so receipts, allocations, refunds, MPI, audit and intents roll back.
func (s *Service) RecordSettlement(ctx context.Context, tx *gorm.DB, in financeapi.SettlementInput) (json.RawMessage, error) {
	if !settlementTx(tx) {
		return nil, invalid("Settlement memerlukan transaksi aktif owner pemanggil.")
	}
	verified := in.VerifiedProvider != "" || in.ProviderEventID != ""
	if verified && (!regexp.MustCompile(`^[a-z][a-z0-9_-]{1,63}$`).MatchString(in.VerifiedProvider) || !text(in.ProviderEventID, 8, 200) || strings.ContainsAny(in.ProviderEventID, "\r\n\x00") || in.Method != "digital" || (in.Kind != "digital_receipt" && in.Kind != "deposit_receipt" && in.Kind != "refund" && in.Kind != "deposit_refund")) {
		return nil, invalid("Bukti sumber provider otomatis tidak sah.")
	}
	for _, v := range []*string{&in.FacilityID, &in.SourceID, &in.PatientID} {
		*v = strings.ToLower(*v)
		if !finUUID.MatchString(*v) {
			return nil, invalid("Identitas sumber settlement wajib sah.")
		}
	}
	in.ActorID = strings.ToLower(in.ActorID)
	if (!verified || in.ActorID != "") && !finUUID.MatchString(in.ActorID) {
		return nil, invalid("Actor settlement tidak sah.")
	}
	for _, v := range []*string{&in.InvoiceID, &in.PaymentID, &in.ARMappingID, &in.ReversePackageLineID} {
		*v = strings.ToLower(*v)
		if *v != "" && !finUUID.MatchString(*v) {
			return nil, invalid("Referensi invoice/penerimaan tidak sah.")
		}
	}
	if in.InvoiceID != "" && in.ARMappingID == "" {
		return nil, invalid("Invoice harus memakai mapping piutang sumber charge yang dibekukan.")
	}
	if in.ReversePackageLineID != "" && (in.Kind != "package_adjustment" || in.Method != "internal" || in.InvoiceID == "" || in.PaymentID != "" || verified) {
		return nil, invalid("Pembalikan paket harus berasal dari pembatalan invoice internal.")
	}
	if !text(in.SourceKey, 8, 200) || strings.ContainsAny(in.SourceKey, "\r\n\x00") || in.OccurredAt.IsZero() || in.OccurredAt.After(s.now().Add(5*time.Minute)) {
		return nil, invalid("Kunci sumber dan waktu aktual settlement wajib sah.")
	}
	in.OccurredAt = in.OccurredAt.UTC()
	for _, v := range []*string{&in.Amount, &in.PatientAmount, &in.PayerAmount} {
		n, e := settlementMoney(*v)
		if e != nil {
			return nil, e
		}
		*v = n.String()
	}
	if !verified {
		if e := identityapi.ValidateUser(ctx, tx, in.FacilityID, in.ActorID); e != nil {
			return nil, e
		}
	}
	if e := tx.WithContext(ctx).Exec("SELECT pg_advisory_xact_lock(hashtextextended(?,0))", "finance-settlement:"+in.FacilityID+":"+in.SourceKey).Error; e != nil {
		return nil, e
	}
	hash, e := digest(in)
	if e != nil {
		return nil, e
	}
	var prior SettlementIntent
	e = tx.Where("facility_id=? AND source_key=?", in.FacilityID, in.SourceKey).Take(&prior).Error
	if e == nil {
		if prior.PayloadHash != hash {
			return nil, conflict("Kunci settlement sudah digunakan untuk sumber berbeda.")
		}
		return json.Marshal(prior)
	}
	if !errors.Is(e, gorm.ErrRecordNotFound) {
		return nil, e
	}
	if in.ReversePackageLineID != "" {
		return s.reversePackageSettlement(ctx, tx, in, hash)
	}
	var cash CashMapping
	var ar Mapping
	if e = tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("facility_id=? AND status='active' AND effective_at<=?", in.FacilityID, s.now()).Take(&cash).Error; e != nil {
		if errors.Is(e, gorm.ErrRecordNotFound) {
			return nil, conflict("Mapping kas/deposit aktif belum disetujui.")
		}
		return nil, e
	}
	arQuery := tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("facility_id=?", in.FacilityID)
	if in.ARMappingID != "" {
		arQuery = arQuery.Where("id=? AND status IN('active','retired')", in.ARMappingID)
	} else {
		arQuery = arQuery.Where("status='active' AND effective_at<=?", s.now())
	}
	if e = arQuery.Take(&ar).Error; e != nil {
		if errors.Is(e, gorm.ErrRecordNotFound) {
			return nil, conflict("Mapping piutang aktif belum disetujui.")
		}
		return nil, e
	}
	seen := map[string]bool{}
	for _, code := range []string{cash.CashAccount, cash.BankAccount, cash.DepositLiabilityAccount, cash.DiscountAccount, ar.PatientARAccount, ar.PayerARAccount, ar.UnbilledRevenueAccount} {
		if !accountCode.MatchString(code) || seen[code] {
			return nil, conflict("Akun settlement dan piutang harus sah dan berbeda; tinjau mapping Finance.")
		}
		seen[code] = true
	}
	deposit := cash
	if in.Kind == "deposit_apply" || in.Kind == "deposit_refund" {
		var original SettlementIntent
		if e = tx.Where("facility_id=? AND payment_id=? AND kind='deposit_receipt'", in.FacilityID, in.PaymentID).Take(&original).Error; e != nil {
			return nil, conflict("Intent penerimaan deposit asli tidak tersedia.")
		}
		// Billing has already proved membership in the current MPI reference
		// group. Historical deposits may retain a different pre-merge UUID.
		deposit = CashMapping{}
		if e = tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("facility_id=? AND id=? AND status IN('active','retired')", in.FacilityID, original.DepositMappingID).Take(&deposit).Error; e != nil {
			return nil, e
		}
		for _, a := range []string{cash.CashAccount, cash.BankAccount, cash.DiscountAccount, ar.PatientARAccount, ar.PayerARAccount, ar.UnbilledRevenueAccount} {
			if a == deposit.DepositLiabilityAccount {
				return nil, conflict("Akun deposit historis berbenturan dengan mapping saat ini; rekonsiliasi Finance diperlukan.")
			}
		}
	}
	lines, total, e := settlementLines(in, cash, ar, deposit)
	if e != nil {
		return nil, e
	}
	id, e := audit.NewID()
	if e != nil {
		return nil, e
	}
	snapshot, _ := json.Marshal(map[string]any{"cash": cash, "ar": ar, "deposit": deposit, "policy": "ALURAYA_NATIVE_SETTLEMENT_PENDING_V1"})
	lineData, _ := json.Marshal(lines)
	optional := func(v string) *string {
		if v == "" {
			return nil
		}
		return &v
	}
	v := SettlementIntent{ID: id, FacilityID: in.FacilityID, SourceKey: in.SourceKey, SourceID: in.SourceID, PayloadHash: hash, Kind: in.Kind, Method: in.Method, Party: in.Party, PatientID: in.PatientID, InvoiceID: optional(in.InvoiceID), PaymentID: optional(in.PaymentID), Amount: in.Amount, PatientAmount: in.PatientAmount, PayerAmount: in.PayerAmount, Currency: "IDR", Status: "native_pending", TotalDR: total.String(), TotalCR: total.String(), CashMappingID: cash.ID, ARMappingID: ar.ID, DepositMappingID: deposit.ID, MappingSnapshot: snapshot, Lines: lineData, OccurredAt: in.OccurredAt, CreatedAt: s.now()}
	v.VerifiedProvider = in.VerifiedProvider
	v.ProviderEventID = in.ProviderEventID
	return s.saveSettlement(ctx, tx, in, v)
}

func (s *Service) saveSettlement(ctx context.Context, tx *gorm.DB, in financeapi.SettlementInput, v SettlementIntent) (json.RawMessage, error) {
	if e := tx.Create(&v).Error; e != nil {
		return nil, e
	}
	verified := in.VerifiedProvider != ""
	var actorID *string
	if !verified {
		actorID = &in.ActorID
	}
	actorKind := "user"
	if verified {
		actorKind = "provider"
	}
	details, _ := json.Marshal(map[string]string{"actor_kind": actorKind, "provider": in.VerifiedProvider})
	if e := audit.Record(ctx, tx, audit.Event{ActorID: actorID, FacilityID: &in.FacilityID, Action: "finance.settlement.recorded", ObjectType: "finance_intent", ObjectID: v.ID, RequestID: in.RequestID, Outcome: "success", Details: details}); e != nil {
		return nil, e
	}
	payload, _ := json.Marshal(map[string]string{"intent_id": v.ID, "kind": v.Kind, "status": v.Status})
	if _, e := outbox.Enqueue(ctx, tx, outbox.Input{FacilityID: in.FacilityID, Kind: "finance.settlement.recorded.v1", SourceKey: v.ID, Payload: payload}); e != nil {
		return nil, e
	}
	if e := tx.Where("facility_id=? AND id=?", in.FacilityID, v.ID).Take(&v).Error; e != nil {
		return nil, e
	}
	return json.Marshal(v)
}

func (s *Service) reversePackageSettlement(ctx context.Context, tx *gorm.DB, in financeapi.SettlementInput, hash string) (json.RawMessage, error) {
	// Immutable source rows need no row lock. Serializing by original source
	// prevents competing reversal keys; the unique database index is the final guard.
	key := "billing:package_adjustment:" + in.ReversePackageLineID
	if e := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?,0))", "finance-package-reversal:"+in.FacilityID+":"+key).Error; e != nil {
		return nil, e
	}
	var original SettlementIntent
	if e := tx.Where("facility_id=? AND source_key=? AND kind='package_adjustment' AND reversal_of_intent_id IS NULL", in.FacilityID, key).Take(&original).Error; e != nil {
		return nil, conflict("Intent selisih paket asli tidak tersedia.")
	}
	if original.InvoiceID == nil || *original.InvoiceID != in.InvoiceID || original.PatientID != in.PatientID || original.ARMappingID != in.ARMappingID || original.SourceID != in.ReversePackageLineID {
		return nil, conflict("Pembalikan paket tidak cocok dengan sumber invoice asli.")
	}
	for _, amounts := range [][2]string{{original.Amount, in.Amount}, {original.PatientAmount, in.PatientAmount}, {original.PayerAmount, in.PayerAmount}} {
		n, e := settlementMoney(amounts[0])
		if e != nil {
			return nil, e
		}
		opposite, e := n.Neg()
		if e != nil || opposite.String() != amounts[1] {
			return nil, conflict("Pembalikan harus tepat meniadakan alokasi paket asli.")
		}
	}
	var n int64
	if e := tx.Model(&SettlementIntent{}).Where("facility_id=? AND reversal_of_intent_id=?", in.FacilityID, original.ID).Count(&n).Error; e != nil {
		return nil, e
	}
	if n != 0 {
		return nil, conflict("Selisih paket sudah dibalik.")
	}
	var lines []Line
	if e := json.Unmarshal(original.Lines, &lines); e != nil {
		return nil, e
	}
	for i := range lines {
		lines[i].DR, lines[i].CR = lines[i].CR, lines[i].DR
	}
	lineData, e := json.Marshal(lines)
	if e != nil {
		return nil, e
	}
	var snapshot map[string]json.RawMessage
	if e = json.Unmarshal(original.MappingSnapshot, &snapshot); e != nil {
		return nil, e
	}
	snapshot["reversal_of_intent_id"], _ = json.Marshal(original.ID)
	snapshot["reversal_of_source_id"], _ = json.Marshal(original.SourceID)
	snapshotData, e := json.Marshal(snapshot)
	if e != nil {
		return nil, e
	}
	id, e := audit.NewID()
	if e != nil {
		return nil, e
	}
	v := original
	v.ID, v.SourceKey, v.SourceID, v.PayloadHash = id, in.SourceKey, in.SourceID, hash
	v.Amount, v.PatientAmount, v.PayerAmount = in.Amount, in.PatientAmount, in.PayerAmount
	v.Lines, v.MappingSnapshot = lineData, snapshotData
	v.ReversalOfIntentID = &original.ID
	v.OccurredAt, v.CreatedAt = in.OccurredAt, s.now()
	return s.saveSettlement(ctx, tx, in, v)
}

// LookupChargeFinance freezes the receivable mapping of the original service
// intent. Later mapping revisions must not move an old invoice's AR silently.
func (s *Service) LookupChargeFinance(ctx context.Context, tx *gorm.DB, facility, id string) (json.RawMessage, error) {
	if !settlementTx(tx) || !finUUID.MatchString(id) {
		return nil, invalid("Referensi Finance charge memerlukan transaksi owner dan ID sah.")
	}
	var intent Intent
	if e := tx.WithContext(ctx).Where("facility_id=? AND id=? AND source_type='charge'", facility, id).Take(&intent).Error; e != nil {
		return nil, e
	}
	var mapping Mapping
	if e := tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("facility_id=? AND id=? AND status IN('active','retired')", facility, intent.MappingID).Take(&mapping).Error; e != nil {
		return nil, e
	}
	return json.Marshal(map[string]any{"id": intent.ID, "mapping_id": intent.MappingID, "status": intent.Status, "mapping_snapshot": intent.MappingSnapshot})
}
