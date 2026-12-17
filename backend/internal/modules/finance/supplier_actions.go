package finance

import (
	"errors"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	supplyapi "aluraya/backend/internal/modules/supply/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/decimal"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
)

var supplierReference = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,63}$`)

type supplierSubmission struct {
	Kind           string   `json:"kind"`
	RequestKey     string   `json:"request_key"`
	Reference      string   `json:"reference"`
	EvidenceRef    string   `json:"evidence_ref"`
	Amount         string   `json:"amount"`
	MovementIDs    []string `json:"movement_ids"`
	PreviousAmount string   `json:"previous_amount"`
	SupplierCode   string   `json:"supplier_code"`
	SupplierName   string   `json:"supplier_name"`
	InvoiceDate    string   `json:"invoice_date"`
	DueDate        string   `json:"due_date"`
	PayableAccount string   `json:"payable_account"`
	InvoiceID      string   `json:"invoice_id"`
	CashAccountID  string   `json:"cash_account_id"`
	StatementID    string   `json:"statement_id"`
	PaidAt         string   `json:"paid_at"`
	ReturnID       string   `json:"return_id,omitempty"`
	CreditedAt     string   `json:"credited_at,omitempty"`
}
type supplierReview struct {
	Version    int64  `json:"version"`
	RequestKey string `json:"request_key"`
	ReviewRef  string `json:"review_ref"`
}

func supplierText(s string, min, max int) bool {
	return !strings.ContainsAny(s, "\x00\n\r") && journalText(s, min, max)
}

func (in *supplierSubmission) normalize(now time.Time) error {
	in.RequestKey = strings.ToLower(in.RequestKey)
	in.Reference = strings.TrimSpace(in.Reference)
	in.EvidenceRef = strings.TrimSpace(in.EvidenceRef)
	validReference := supplierReference.MatchString(in.Reference)
	if in.Kind == "supplier_payment" && in.StatementID != "" {
		validReference = accountCode.MatchString(in.Reference)
	}
	if !finUUID.MatchString(in.RequestKey) || !validReference || !supplierText(in.EvidenceRef, 10, 200) {
		return invalid("Periksa nomor referensi, kunci permintaan dan bukti 10–200 karakter.")
	}
	amount, err := decimal.Parse(strings.TrimSpace(in.Amount))
	if err != nil || amount.Sign() <= 0 {
		return invalid("Nominal harus positif dengan maksimal empat angka desimal.")
	}
	in.Amount = amount.String()
	if in.Kind != "supplier_invoice" && (in.SupplierCode != "" || in.SupplierName != "" || in.InvoiceDate != "" || in.DueDate != "" || in.PayableAccount != "") {
		return invalid("Data faktur hanya dapat diisi saat pengajuan faktur.")
	}
	if in.Kind != "price_correction" && in.PreviousAmount != "" {
		return invalid("Nilai sebelumnya hanya untuk koreksi.")
	}
	if in.Kind != "supplier_credit" && (in.ReturnID != "" || in.CreditedAt != "") {
		return invalid("Referensi retur hanya untuk nota kredit.")
	}
	if in.Kind != "supplier_payment" && in.Kind != "supplier_credit" {
		if in.InvoiceID != "" || in.PaidAt != "" || in.CashAccountID != "" || in.StatementID != "" || len(in.MovementIDs) < 1 || len(in.MovementIDs) > 50 {
			return invalid("Pilih 1–50 penerimaan tanpa data pembayaran.")
		}
		ids := map[string]bool{}
		for i, id := range in.MovementIDs {
			id = strings.ToLower(id)
			if !finUUID.MatchString(id) || ids[id] {
				return invalid("Penerimaan tidak valid atau terpilih dua kali.")
			}
			ids[id] = true
			in.MovementIDs[i] = id
		}
		sort.Strings(in.MovementIDs)
	}
	switch in.Kind {
	case "supplier_invoice":
		in.SupplierCode = strings.TrimSpace(in.SupplierCode)
		in.SupplierName = strings.TrimSpace(in.SupplierName)
		in.PayableAccount = strings.TrimSpace(in.PayableAccount)
		if !supplierReference.MatchString(in.SupplierCode) || !supplierText(in.SupplierName, 2, 120) || !accountCode.MatchString(in.PayableAccount) {
			return invalid("Periksa kode dan nama pemasok serta akun utang.")
		}
		if _, e := parseCivilDate(in.InvoiceDate); e != nil {
			return e
		}
		if _, e := parseCivilDate(in.DueDate); e != nil {
			return e
		}
		if in.InvoiceDate > now.In(time.FixedZone("WIB", 7*3600)).Format(time.DateOnly) || in.DueDate < in.InvoiceDate {
			return invalid("Tanggal faktur tidak boleh di masa depan dan jatuh tempo harus pada atau setelah tanggal faktur.")
		}
	case "price_correction":
		old, e := decimal.Parse(strings.TrimSpace(in.PreviousAmount))
		if e != nil || len(in.MovementIDs) != 1 || old.Sign() <= 0 || old.Cmp(amount) == 0 {
			return invalid("Koreksi memerlukan satu penerimaan dan nilai baru yang berbeda dari nilai sebelumnya.")
		}
		in.PreviousAmount = old.String()
	case "supplier_credit":
		if len(in.MovementIDs) != 0 || !finUUID.MatchString(in.ReturnID) || in.CashAccountID != "" || in.InvoiceID != "" || in.StatementID != "" || in.PaidAt != "" {
			return invalid("Pilih satu retur pembelian tanpa data pembayaran.")
		}
		when, e := time.Parse(time.RFC3339, in.CreditedAt)
		if e != nil || when.After(now) || when.Year() < 1900 {
			return invalid("Periksa tanggal dan waktu nota kredit.")
		}
		in.ReturnID = strings.ToLower(in.ReturnID)
		in.CreditedAt = when.UTC().Format(time.RFC3339Nano)
	case "supplier_payment":
		if len(in.MovementIDs) != 0 || !finUUID.MatchString(in.CashAccountID) || !finUUID.MatchString(in.InvoiceID) || (in.StatementID != "" && !finUUID.MatchString(in.StatementID)) {
			return invalid("Periksa faktur dan sumber pembayaran.")
		}
		paidAt, e := time.Parse(time.RFC3339, in.PaidAt)
		if e != nil || paidAt.After(now) || paidAt.Year() < 1900 {
			return invalid("Waktu pembayaran harus valid dan tidak di masa depan.")
		}
		in.PaidAt = paidAt.UTC().Format(time.RFC3339Nano)
		in.CashAccountID = strings.ToLower(in.CashAccountID)
		in.InvoiceID = strings.ToLower(in.InvoiceID)
		in.StatementID = strings.ToLower(in.StatementID)
	default:
		return invalid("Jenis dokumen tidak dikenal.")
	}
	return nil
}

func (in supplierSubmission) create(tx *gorm.DB, p identityapi.Principal, id, hash string) error {
	if in.Kind == "supplier_credit" {
		// The database derives the invoice, supplier and both accounts from
		// the approved return. The maker confirms the exact vendor amount.
		return tx.Exec(`INSERT INTO finance.supplier_documents
		 (id,facility_id,kind,status,version,reference,evidence_ref,amount,return_id,occurred_at,created_by,request_key,request_hash)
		 VALUES (?,?,'supplier_credit','submitted',1,?,?,?,?,?,?,?,?)`,
			id, p.FacilityID, in.Reference, in.EvidenceRef, in.Amount, in.ReturnID, in.CreditedAt, p.ID, in.RequestKey, hash).Error
	}
	corrected := ""
	if in.Kind == "price_correction" {
		corrected = in.Amount
	}
	// IDs have been validated individually. Send the array as one value, so
	// GORM cannot expand a slice into a variable number of SQL bind parameters.
	return tx.Exec(`INSERT INTO finance.supplier_documents
 (id,facility_id,kind,status,version,reference,evidence_ref,amount,movement_ids,previous_amount,corrected_amount,
 supplier_code,supplier_name,invoice_date,due_date,credit_account_id,invoice_id,cash_account_id,statement_id,occurred_at,
 created_by,request_key,request_hash)
 VALUES (?,?,?,'submitted',1,?,?,?,?::uuid[],nullif(?,'')::numeric,nullif(?,'')::numeric,
   ?,?,nullif(?,'')::date,nullif(?,'')::date,(SELECT id FROM finance.accounts WHERE facility_id=? AND code=? AND status='active'),
   nullif(?,'')::uuid,nullif(?,'')::uuid,nullif(?,'')::uuid,nullif(?,'')::timestamptz,?,?,?)`,
		id, p.FacilityID, in.Kind, in.Reference, in.EvidenceRef, in.Amount, "{"+strings.Join(in.MovementIDs, ",")+"}", in.PreviousAmount,
		corrected, in.SupplierCode, in.SupplierName, in.InvoiceDate, in.DueDate, p.FacilityID, in.PayableAccount,
		in.InvoiceID, in.CashAccountID, in.StatementID, in.PaidAt, p.ID, in.RequestKey, hash).Error
}

func (review supplierReview) decide(tx *gorm.DB, p identityapi.Principal, id, action, hash string) error {
	var row struct {
		Version           int64
		Status, CreatedBy string
	}
	if e := tx.Table("finance.supplier_documents").Select("status,version,created_by").Where("facility_id=? AND id=?", p.FacilityID, id).Take(&row).Error; e != nil {
		return e
	}
	if row.CreatedBy == p.ID {
		return forbidden("Pemeriksa harus berbeda dari pengaju dokumen.")
	}
	if row.Status != "submitted" || review.Version != row.Version {
		return conflict("Versi dokumen berubah. Muat ulang daftar.")
	}
	status := "returned"
	if action == "approve" {
		status = "approved"
	}
	q := tx.Exec(`UPDATE finance.supplier_documents SET status=?,version=version+1,reviewed_by=?,review_ref=?,request_key=?,request_hash=?
  WHERE facility_id=? AND id=? AND status='submitted' AND version=?`, status, p.ID, review.ReviewRef, review.RequestKey, hash, p.FacilityID, id, row.Version)
	if q.Error != nil {
		return q.Error
	}
	if q.RowsAffected != 1 {
		return conflict("Dokumen telah diperiksa petugas lain.")
	}
	return nil
}

func supplierProblem(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.ConstraintName {
		case "po_supplier_mismatch":
			return conflict("Cocokkan kode dan nama pemasok dengan PO. Pisahkan pemasok berbeda dan penerimaan tanpa PO.")
		case "supplier_receipt", "supplier_receipt_claims_pkey":
			return conflict("Penerimaan sudah digunakan, akun penampung berbeda atau total faktur tidak cocok. Muat ulang penerimaan.")
		case "supplier_correction":
			return conflict("Harga sudah berubah atau sudah dipakai mutasi berikutnya. Periksa kembali penerimaan.")
		case "supplier_credit_return", "supplier_credit_match":
			return conflict("Periksa persetujuan dan valuasi retur, tanggal, nominal serta nota kredit yang sudah diajukan.")
		case "supplier_balance":
			return conflict("Periksa tanggal, status faktur dan sisa yang tersedia setelah pembayaran atau retur.")
		case "supplier_funds", "bank_statement_uses_pkey":
			return conflict("Periksa rekening, batas saldo awal, tanggal, referensi dan nilai mutasi keluar yang belum terpakai.")
		case "supplier_invoice_reference", "supplier_payment_reference", "supplier_correction_reference", "supplier_credit_reference":
			return conflict("Nomor referensi sudah digunakan. Periksa dokumen sebelumnya.")
		}
	}
	return commandError(err)
}

func (s *Service) supplierAction(action string) http.HandlerFunc {
	permission := "finance.review"
	if action == "submit" {
		permission = "finance.write"
	}
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := identityapi.PrincipalFromContext(r.Context())
		if !p.HasPermission("finance.read") || !p.HasPermission(permission) || !p.MFAEnabled || !p.MFAAuthenticated {
			failure(w, forbidden("Dokumen pemasok memerlukan izin Finance dan autentikasi dua langkah."))
			return
		}
		id := strings.ToLower(r.PathValue("id"))
		var in supplierSubmission
		var review supplierReview
		var key string
		if action == "submit" {
			if !decode(w, r, &in) {
				return
			}
			if e := in.normalize(s.now()); e != nil {
				failure(w, e)
				return
			}
			key = in.RequestKey
		} else {
			if !finUUID.MatchString(id) {
				failure(w, gorm.ErrRecordNotFound)
				return
			}
			if !decode(w, r, &review) {
				return
			}
			review.RequestKey = strings.ToLower(review.RequestKey)
			review.ReviewRef = strings.TrimSpace(review.ReviewRef)
			if !finUUID.MatchString(review.RequestKey) || review.Version <= 0 || !supplierText(review.ReviewRef, 10, 200) {
				failure(w, invalid("Periksa versi, kunci permintaan dan referensi pemeriksaan 10–200 karakter."))
				return
			}
			key = review.RequestKey
		}
		hash, err := digest([]any{action, id, in, review})
		if err != nil {
			failure(w, err)
			return
		}
		var result supplierDocument
		replayed := false
		err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			if e := supplyapi.LockInventory(r.Context(), tx, p.FacilityID); e != nil {
				return e
			}
			if e := p.BindVerifiedSession(tx); e != nil {
				return forbidden("Sesi Finance tidak terverifikasi.")
			}
			if e := tx.Exec("SELECT finance.authorize_transfer(?,?,?)", p.FacilityID, p.ID, permission).Error; e != nil {
				return e
			}
			var prior struct{ DocumentID, RequestHash string }
			req := tx.Table("finance.supplier_requests").Select("document_id,request_hash").Where("facility_id=? AND actor_id=? AND request_key=?", p.FacilityID, p.ID, key).Limit(1).Find(&prior)
			if req.Error != nil {
				return req.Error
			}
			event := action
			if req.RowsAffected > 0 {
				if hash != prior.RequestHash {
					return conflict("Kunci permintaan sudah dipakai untuk data berbeda.")
				}
				replayed = true
				event += "_replay"
				id = prior.DocumentID
			} else if action == "submit" {
				newID, e := audit.NewID()
				if e != nil {
					return e
				}
				id = newID
				if e = in.create(tx, p, id, hash); e != nil {
					return e
				}
			} else if e := review.decide(tx, p, id, action, hash); e != nil {
				return e
			}
			if e := supplierRows(tx, p).Where("d.id=?", id).Take(&result).Error; e != nil {
				return e
			}
			return supplierAudit(r, tx, p, event, id)
		})
		if err != nil {
			failure(w, supplierProblem(err))
			return
		}
		respond(w, http.StatusOK, map[string]any{"item": result, "replayed": replayed})
	}
}
