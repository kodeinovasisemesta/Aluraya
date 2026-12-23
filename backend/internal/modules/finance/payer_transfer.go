package finance

import (
	"errors"
	"net/http"
	"strings"
	"time"

	financeapi "aluraya/backend/internal/modules/finance/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/decimal"
	"aluraya/backend/internal/platform/httpserver"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type transferSubmission struct {
	remittanceInput
	RequestKey  string    `json:"request_key"`
	StatementID string    `json:"statement_id"`
	ReceivedAt  time.Time `json:"received_at"`
	EvidenceRef string    `json:"evidence_ref"`
}
type transferReview struct {
	RequestKey string `json:"request_key"`
	Version    int64  `json:"version"`
	ReviewRef  string `json:"review_ref"`
}
type transferLine struct {
	Number        string `json:"invoice_number"`
	Amount        string `json:"amount"`
	ReceiptNumber string `json:"receipt_number,omitempty"`
	SettlementID  string `json:"settlement_id,omitempty"`
	ReceiptID     string `json:"receipt_id,omitempty"`
	InvoiceID     string `json:"invoice_id,omitempty"`
}
type payerRemittance struct {
	ID                 string `json:"id"`
	FacilityID         string `json:"-"`
	AccountID          string `json:"-"`
	StatementID        string `json:"statement_id"`
	StatementVersion   int64  `json:"-"`
	StatementReference string `json:"statement_reference"`
	BookedDate         string `json:"booked_date"`
	GuarantorCode      string `json:"guarantor_code"`
	CashMappingID      string `json:"-"`
	Amount             string `json:"amount"`
	// Overpayment is the part of Amount held as a liability to the guarantor.
	Overpayment             string         `json:"overpayment"`
	OverpaymentAccountID    *string        `json:"-"`
	OverpaymentAccountCode  string         `json:"overpayment_account_code,omitempty"`
	OverpaymentAccountName  string         `json:"overpayment_account_name,omitempty"`
	OverpaymentSettlementID string         `json:"overpayment_settlement_id,omitempty" gorm:"-"`
	ReceivedAt              time.Time      `json:"received_at"`
	EvidenceRef             string         `json:"evidence_ref"`
	Items                   []transferLine `json:"items" gorm:"serializer:json;type:jsonb"`
	Status                  string         `json:"status"`
	Version                 int64          `json:"version"`
	CreatedBy               string         `json:"created_by"`
	CreatedAt               time.Time      `json:"created_at"`
	ReviewedBy              *string        `json:"reviewed_by,omitempty"`
	ReviewedAt              *time.Time     `json:"reviewed_at,omitempty"`
	ReviewRef               string         `json:"review_ref,omitempty"`
}

func (payerRemittance) TableName() string { return "finance.payer_remittances" }

func transferAudit(r *http.Request, tx *gorm.DB, p identityapi.Principal, action, id string) error {
	return audit.Record(r.Context(), tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID, Action: "finance.payer_remittance." + action,
		ObjectType: "finance_payer_remittance", ObjectID: id, RequestID: httpserver.RequestID(r.Context()), Outcome: "success"})
}

// Join on batch and invoice. A receipt from a different transfer on the same
// invoice must never appear here, even after a partial payment.
func transferReceipts(tx *gorm.DB, actor identityapi.Principal, rows []payerRemittance) error {
	ids := make([]string, 0, len(rows))
	byBatch := map[string]map[string]*transferLine{}
	for i := range rows {
		v := &rows[i]
		if v.Status != "confirmed" {
			continue
		}
		ids = append(ids, v.ID)
		byBatch[v.ID] = map[string]*transferLine{}
		for j := range v.Items {
			byBatch[v.ID][v.Items[j].Number] = &v.Items[j]
		}
	}
	if len(ids) == 0 {
		return nil
	}
	var receipts []struct{ BatchID, Number, Receipt, SettlementID, ReceiptID, InvoiceID string }
	if err := tx.Raw(`SELECT p.bank_transfer_id AS batch_id,i.number,r.number AS receipt,s.id AS settlement_id,r.id AS receipt_id,i.id AS invoice_id
 FROM revenue.billing_payments p JOIN revenue.billing_invoices i ON i.id=p.invoice_id AND i.facility_id=p.facility_id
 JOIN revenue.billing_receipts r ON r.payment_id=p.id AND r.facility_id=p.facility_id
 JOIN finance.settlement_intents s ON s.payment_id=p.id AND s.facility_id=p.facility_id AND s.kind='bank_receipt'
 WHERE p.facility_id=? AND p.bank_transfer_id IN ? AND p.method='bank_transfer' AND p.status='confirmed'`, actor.FacilityID, ids).Scan(&receipts).Error; err != nil {
		return err
	}
	for _, v := range receipts {
		line := byBatch[v.BatchID][v.Number]
		if line == nil || v.Receipt == "" {
			return conflict("Rincian kuitansi transfer tidak sesuai.")
		}
		line.ReceiptNumber, line.SettlementID = v.Receipt, v.SettlementID
		if actor.HasPermission("billing.read") {
			line.ReceiptID, line.InvoiceID = v.ReceiptID, v.InvoiceID
		}
		delete(byBatch[v.BatchID], v.Number)
	}
	var held []struct{ BatchID, SettlementID string }
	if err := tx.Raw("SELECT source_id AS batch_id,id AS settlement_id FROM finance.settlement_intents WHERE facility_id=? AND kind='payer_overpayment' AND source_id IN ?", actor.FacilityID, ids).Scan(&held).Error; err != nil {
		return err
	}
	for _, v := range held {
		for i := range rows {
			if rows[i].ID == v.BatchID {
				rows[i].OverpaymentSettlementID = v.SettlementID
			}
		}
	}
	for _, m := range byBatch {
		if len(m) > 0 {
			return conflict("Kuitansi transfer belum lengkap.")
		}
	}
	return nil
}

func (s *Service) listPayerTransfers(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	account := r.PathValue("id")
	if !finUUID.MatchString(account) {
		failure(w, gorm.ErrRecordNotFound)
		return
	}
	limit, offset, err := page(r)
	if err != nil {
		failure(w, err)
		return
	}
	rows := []payerRemittance{}
	more := false
	err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if _, e := statementBank(tx, p.FacilityID, account); e != nil {
			return e
		}
		if e := tx.Where("facility_id=? AND account_id=?", p.FacilityID, account).Order("created_at DESC,id DESC").Limit(limit + 1).Offset(offset).Find(&rows).Error; e != nil {
			return e
		}
		if len(rows) > limit {
			more = true
			rows = rows[:limit]
		}
		if e := transferReceipts(tx, p, rows); e != nil {
			return e
		}
		return transferAudit(r, tx, p, "list", account)
	})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, map[string]any{"items": rows, "has_more": more})
}

func transferMapping(tx *gorm.DB, facility, account string) (string, error) {
	var id string
	q := tx.Raw(`SELECT m.id FROM finance.cash_bank_accounts b
 JOIN finance.accounts a ON a.facility_id=b.facility_id AND a.id=b.coa_account_id
 JOIN finance.cash_mappings m ON m.facility_id=b.facility_id AND m.bank_account=a.code
 WHERE b.facility_id=? AND b.id=? AND b.kind='bank' AND b.status='active' AND a.status='active'
 AND finance.coa_matches_dimension('bank',a.category,a.normal_balance) AND m.status='active' FOR SHARE`, facility, account).Scan(&id)
	if q.Error != nil {
		return "", q.Error
	}
	if q.RowsAffected != 1 {
		return "", conflict("Rekening tidak cocok dengan akun bank pada pemetaan kas aktif.")
	}
	return id, nil
}

func (s *Service) submitTransfer(r *http.Request, tx *gorm.DB, p identityapi.Principal, account string, in transferSubmission, billing financeapi.PayerInvoices, v *payerRemittance) error {
	result, numbers, err := in.validate()
	if err != nil {
		return err
	}
	if !finUUID.MatchString(in.StatementID) || !journalText(in.EvidenceRef, 10, 200) || in.ReceivedAt.IsZero() || in.ReceivedAt.After(s.now()) {
		return invalid("Periksa mutasi, waktu penerimaan dan referensi bukti transfer.")
	}
	var src BankStatementLine
	if err = tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND account_id=? AND id=?", p.FacilityID, account, in.StatementID).Take(&src).Error; err != nil {
		return err
	}
	if src.Version != in.Version || src.Direction != "in" || src.Status != "approved" || src.BindingKind != "none" {
		return conflict("Pilih mutasi masuk yang disetujui dan belum dipakai.")
	}
	if in.ReceivedAt.In(time.FixedZone("WIB", 7*3600)).Format("2006-01-02") != src.BookedDate {
		return invalid("Tanggal penerimaan dalam WIB harus sama dengan tanggal mutasi.")
	}
	var used int64
	if err = tx.Table("finance.bank_statement_uses").Where("facility_id=? AND statement_id=?", p.FacilityID, src.ID).Count(&used).Error; err != nil {
		return err
	}
	if used != 0 {
		return conflict("Mutasi ini sudah dipakai dalam grup rekonsiliasi atau transfer penjamin.")
	}
	mapping, err := transferMapping(tx, p.FacilityID, account)
	if err != nil {
		return err
	}
	if result.StatementAmount, err = decimal.Parse(src.Amount); err != nil || !result.StatementAmount.IsInteger() {
		return conflict("Transfer memerlukan mutasi dalam rupiah bulat.")
	}
	hold := in.OverpaymentAccountID != ""
	rows, err := billing.LookupPayerInvoices(r.Context(), tx, p.FacilityID, in.GuarantorCode, numbers)
	if err != nil {
		return err
	}
	if err = result.compare(numbers, rows, hold); err != nil {
		return err
	}
	if !result.Matches {
		if hold != (result.Difference.Sign() > 0) {
			return conflict("Total alokasi belum sesuai dengan mutasi. Periksa selisih dan akun titipannya.")
		}
		return conflict("Periksa kembali sisa tagihan, reservasi dan status klaim tiap invoice.")
	}
	id, err := audit.NewID()
	if err != nil {
		return err
	}
	*v = payerRemittance{ID: id, FacilityID: p.FacilityID, AccountID: account, StatementID: src.ID, StatementReference: src.Reference, StatementVersion: src.Version,
		BookedDate: src.BookedDate, GuarantorCode: in.GuarantorCode, CashMappingID: mapping, Amount: src.Amount, ReceivedAt: in.ReceivedAt.UTC().Truncate(time.Microsecond),
		EvidenceRef: strings.TrimSpace(in.EvidenceRef), Status: "submitted", Version: 1, CreatedBy: p.ID, CreatedAt: s.now(), Overpayment: result.Overpayment.String()}
	if hold {
		held, err := overpaymentAccount(tx, p.FacilityID, in.OverpaymentAccountID)
		if err != nil {
			return err
		}
		v.OverpaymentAccountID, v.OverpaymentAccountCode, v.OverpaymentAccountName = &held.ID, held.Code, held.Name
	}
	for i, n := range numbers {
		v.Items = append(v.Items, transferLine{Number: n, Amount: result.Items[i].Amount.String()})
	}
	return tx.Create(v).Error
}

func (s *Service) reviewTransfer(r *http.Request, tx *gorm.DB, p identityapi.Principal, action string, in transferReview, receiver financeapi.PayerBankReceiver, v *payerRemittance) error {
	if !journalText(in.ReviewRef, 10, 200) || in.Version < 1 {
		return invalid("Isi referensi pemeriksaan atau alasan penolakan sepanjang 10–200 karakter.")
	}
	if v.CreatedBy == p.ID {
		return forbidden("Pemeriksa harus berbeda dari pengaju transfer.")
	}
	if v.Status != "submitted" || v.Version != in.Version {
		return conflict("Transfer sudah diperiksa atau versinya berubah.")
	}
	status := "rejected"
	if action == "approve" {
		mapping, err := transferMapping(tx, p.FacilityID, v.AccountID)
		if err != nil {
			return err
		}
		if mapping != v.CashMappingID {
			return conflict("Pemetaan kas berubah. Tolak transfer lalu ajukan kembali.")
		}
		input := financeapi.PayerTransfer{TransferID: v.ID, GuarantorCode: v.GuarantorCode, ReceivedAt: v.ReceivedAt, EvidenceRef: v.EvidenceRef, RequestID: httpserver.RequestID(r.Context())}
		for _, item := range v.Items {
			input.Items = append(input.Items, financeapi.TransferAllocation{Number: item.Number, Amount: item.Amount})
		}
		receipts, err := receiver.ReceivePayerTransfer(r.Context(), tx, p, input)
		if errors.Is(err, financeapi.ErrTransferIneligible) {
			return conflict("Alokasi sudah tidak sesuai. Periksa sisa tagihan dan status klaim sebelum mengajukan kembali.")
		}
		if err != nil {
			return err
		}
		if len(receipts) != len(v.Items) {
			return conflict("Kuitansi transfer belum lengkap.")
		}
		status = "confirmed"
	}
	q := tx.Model(&payerRemittance{}).Where("id=? AND facility_id=? AND version=? AND status='submitted'", v.ID, p.FacilityID, in.Version).
		Updates(map[string]any{"status": status, "version": in.Version + 1, "reviewed_by": p.ID, "reviewed_at": s.now(), "review_ref": strings.TrimSpace(in.ReviewRef)})
	if q.Error != nil {
		return q.Error
	}
	if q.RowsAffected != 1 {
		return conflict("Status transfer berubah.")
	}
	return nil
}

func (s *Service) registerPayerTransfers(mux *http.ServeMux, a identityapi.Access, billing remittanceBilling) {
	const base = "/api/v1/finance/cash-bank-accounts/{id}/payer-remittances"
	mux.Handle("GET "+base, a.Require("finance.read")(http.HandlerFunc(s.listPayerTransfers)))
	for _, action := range []string{"submit", "approve", "reject"} {
		path, perm := base, "finance.write"
		if action != "submit" {
			path += "/{batch_id}/" + action
			perm = "finance.review"
		}
		mux.Handle("POST "+path, a.Require(perm)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, _ := identityapi.PrincipalFromContext(r.Context())
			if !p.HasPermission("finance.read") || !p.MFAEnabled || !p.MFAAuthenticated {
				failure(w, forbidden("Verifikasi dua langkah diperlukan untuk transfer penjamin."))
				return
			}
			account, batch := strings.ToLower(r.PathValue("id")), strings.ToLower(r.PathValue("batch_id"))
			if !finUUID.MatchString(account) || (action != "submit" && !finUUID.MatchString(batch)) {
				failure(w, gorm.ErrRecordNotFound)
				return
			}
			var sub transferSubmission
			var review transferReview
			var body any
			var key string
			if action == "submit" {
				if !decode(w, r, &sub) {
					return
				}
				key, body = sub.RequestKey, sub
			} else {
				if !decode(w, r, &review) {
					return
				}
				key, body = review.RequestKey, review
			}
			if !finUUID.MatchString(key) {
				failure(w, invalid("Kunci permintaan transfer tidak valid."))
				return
			}
			key = strings.ToLower(key)
			hash, err := digest([]any{account, batch, action, body})
			if err != nil {
				failure(w, err)
				return
			}
			replayed := false
			var result payerRemittance
			err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
				if e := p.BindVerifiedSession(tx); e != nil {
					return forbidden("Sesi tidak terverifikasi.")
				}
				if e := tx.Exec("SELECT finance.authorize_transfer(?,?,?)", p.FacilityID, p.ID, perm).Error; e != nil {
					return e
				}
				if _, e := statementBank(tx, p.FacilityID, account); e != nil {
					return e
				}
				if e := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?,0))", "payer-transfer:"+p.FacilityID+":"+p.ID+":"+key).Error; e != nil {
					return e
				}
				var prior struct{ BatchID, PayloadHash string }
				q := tx.Table("finance.payer_transfer_requests").Where("facility_id=? AND actor_id=? AND request_key=?", p.FacilityID, p.ID, key).Limit(1).Find(&prior)
				if q.Error != nil {
					return q.Error
				}
				replayed = q.RowsAffected != 0
				if replayed {
					if prior.PayloadHash != hash {
						return conflict("Kunci permintaan sudah dipakai untuk data yang berbeda.")
					}
					batch = prior.BatchID
				} else {
					var v payerRemittance
					if action == "submit" {
						if e := s.submitTransfer(r, tx, p, account, sub, billing, &v); e != nil {
							return e
						}
						batch = v.ID
					} else {
						if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND account_id=? AND id=?", p.FacilityID, account, batch).Take(&v).Error; e != nil {
							return e
						}
						if e := s.reviewTransfer(r, tx, p, action, review, billing, &v); e != nil {
							return e
						}
					}
					if e := tx.Exec("INSERT INTO finance.payer_transfer_requests(facility_id,actor_id,request_key,batch_id,action,payload_hash,created_at) VALUES(?,?,?,?,?,?,?)", p.FacilityID, p.ID, key, batch, action, hash, s.now()).Error; e != nil {
						return e
					}
				}
				if e := tx.Where("facility_id=? AND account_id=? AND id=?", p.FacilityID, account, batch).Take(&result).Error; e != nil {
					return e
				}
				rows := []payerRemittance{result}
				if e := transferReceipts(tx, p, rows); e != nil {
					return e
				}
				result = rows[0]
				event := action
				if replayed {
					event += "_replay"
				}
				return transferAudit(r, tx, p, event, batch)
			})
			if err != nil {
				failure(w, commandError(err))
				return
			}
			code := 200
			if action == "submit" && !replayed {
				code = 201
			}
			respond(w, code, map[string]any{"item": result, "replayed": replayed})
		})))
	}
}
