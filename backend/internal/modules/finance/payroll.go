package finance

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"
	"unicode/utf8"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/httpserver"
	"gorm.io/gorm"
)

// Finance sees only totals from approved payroll. Never serialize People staff,
// payslips or the internal actor IDs from payroll_queue in these responses.
type payrollItem struct {
	ID          string          `json:"id"`
	RunNumber   string          `json:"run_number"`
	PeriodStart string          `json:"period_start"`
	PeriodEnd   string          `json:"period_end"`
	Gross       string          `json:"gross"`
	Deductions  string          `json:"deductions"`
	Net         string          `json:"net"`
	Status      string          `json:"status"`
	Version     int64           `json:"version"`
	CanSubmit   bool            `json:"can_submit"`
	CanReview   bool            `json:"can_review"`
	Accrual     json.RawMessage `json:"accrual,omitempty" gorm:"type:jsonb"`
	Payment     json.RawMessage `json:"payment,omitempty" gorm:"type:jsonb"`
	Independent bool            `json:"-"`
}

func payrollRows(tx *gorm.DB, p identityapi.Principal) *gorm.DB {
	doc := func(alias string) string {
		return strings.ReplaceAll(`CASE WHEN d.id IS NOT NULL THEN jsonb_strip_nulls(jsonb_build_object(
     'id',d.id,'status',d.status,'evidence_ref',d.evidence_ref,'review_ref',d.review_ref,
     'expense_account',d.expense_account,'payable_account',d.payable_account,'deduction_account',d.deduction_account,
     'statement_id',d.statement_id,'cash_account_id',d.cash_account_id,'cash_account_code',d.cash_account_code,'bank_account',d.bank_account,
     'reference',d.reference,'booked_date',d.booked_date,'accounting_date',d.accounting_date,
     'settlement_id',d.settlement_id,'journal_status',d.journal_status)) END`, "d.", alias+".")
	}
	verified := p.MFAEnabled && p.MFAAuthenticated
	return tx.Table("finance.payroll_queue q").
		Select(`q.id,q.run_number,q.period_start::text,q.period_end::text,q.gross,q.deductions,q.net,
     q.status,q.version,?::uuid NOT IN (q.created_by,q.approved_by) AS independent,
     ? AND q.status IN ('accrual_due','payment_due') AND ?::uuid NOT IN (q.created_by,q.approved_by) AS can_submit,
     ? AND q.status IN ('accrual_submitted','payment_submitted') AND ?::uuid NOT IN (q.created_by,q.approved_by,q.submitted_by) AS can_review,
     `+doc("a")+` AS accrual,`+doc("b")+` AS payment`, p.ID, verified && p.HasPermission("finance.write"), p.ID, verified && p.HasPermission("finance.review"), p.ID).
		Joins("LEFT JOIN finance.payroll_register a ON a.facility_id=q.facility_id AND a.id=q.accrual_id").
		Joins("LEFT JOIN finance.payroll_register b ON b.facility_id=q.facility_id AND b.id=q.payment_id").
		Where("q.facility_id=?", p.FacilityID)
}

func payrollAudit(r *http.Request, tx *gorm.DB, p identityapi.Principal, event, id string) error {
	return audit.Record(r.Context(), tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID,
		Action: "finance.payroll." + event, ObjectType: "finance_payroll", ObjectID: id,
		RequestID: httpserver.RequestID(r.Context()), Outcome: "success"})
}

func (s *Service) listPayroll(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	if !p.MFAEnabled || !p.MFAAuthenticated {
		failure(w, forbidden("Verifikasi dua langkah diperlukan untuk melihat rekap penggajian."))
		return
	}
	limit, offset, err := page(r)
	if err != nil {
		failure(w, err)
		return
	}
	params := r.URL.Query()
	term, status, run, statement := strings.TrimSpace(params.Get("q")), params.Get("status"), params.Get("run_id"), params.Get("statement_id")
	funds := r.PathValue("id") != ""
	if funds {
		run = r.PathValue("id")
	}
	if utf8.RuneCountInString(term) > 120 || strings.ContainsRune(term, 0) || run != "" && !finUUID.MatchString(run) || statement != "" && !finUUID.MatchString(statement) {
		failure(w, invalid("Periksa ID penggajian, mutasi atau kata pencarian."))
		return
	}
	result := map[string]any{"limit": limit, "offset": offset}
	err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if funds {
			q := tx.Table("finance.payroll_funds f").Select("f.*").
				Joins("JOIN finance.payroll_queue q ON q.facility_id=f.facility_id AND q.id=f.run_id AND q.status='payment_due'").
				Where("f.facility_id=? AND f.run_id=?", p.FacilityID, run)
			if term != "" {
				q = q.Where("(strpos(lower(f.code),lower(?))>0 OR strpos(lower(f.reference),lower(?))>0)", term, term)
			}
			if e := supplierPage[supplierFund](q.Order("f.booked_date DESC,f.code,f.statement_id"), result, limit, offset); e != nil {
				return e
			}
			return payrollAudit(r, tx, p, "funds", run)
		}
		q := payrollRows(tx, p)
		switch status {
		case "", "all":
		case "accrual_due", "accrual_submitted", "accrual_approved", "payment_due", "payment_submitted", "payment_approved", "paid":
			q = q.Where("q.status=?", status)
		default:
			return invalid("Status pembukuan gaji tidak dikenal.")
		}
		if term != "" {
			q = q.Where("strpos(lower(q.run_number),lower(?))>0", term)
		}
		if run != "" {
			q = q.Where("q.id=?", run)
		}
		if statement != "" {
			q = q.Where("q.statement_id=? AND b.status<>'returned'", statement)
		}
		if e := supplierPage[payrollItem](q.Order("q.period_start DESC,q.id"), result, limit, offset); e != nil {
			return e
		}
		return payrollAudit(r, tx, p, "list", run)
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, result)
}

type payrollCommand struct {
	RequestKey       string `json:"request_key"`
	Version          *int64 `json:"version"`
	EvidenceRef      string `json:"evidence_ref"`
	ExpenseAccount   string `json:"expense_account"`
	PayableAccount   string `json:"payable_account"`
	DeductionAccount string `json:"deduction_account"`
	StatementID      string `json:"statement_id"`
	ReviewRef        string `json:"review_ref"`
}

func (in *payrollCommand) validate(action string) error {
	in.RequestKey = strings.ToLower(in.RequestKey)
	in.StatementID = strings.ToLower(in.StatementID)
	in.EvidenceRef = strings.TrimSpace(in.EvidenceRef)
	in.ReviewRef = strings.TrimSpace(in.ReviewRef)
	if in.Version == nil || *in.Version < 0 || !finUUID.MatchString(in.RequestKey) {
		return invalid("Versi dan kunci permintaan wajib diisi.")
	}
	if action != "accrue" && (in.ExpenseAccount != "" || in.PayableAccount != "" || in.DeductionAccount != "") {
		return invalid("Akun hanya dapat dipilih pada pengajuan beban gaji.")
	}
	if action != "pay" && in.StatementID != "" {
		return invalid("Mutasi hanya untuk pembayaran gaji.")
	}
	if action == "approve" || action == "return" {
		if !supplierText(in.ReviewRef, 10, 200) || in.EvidenceRef != "" {
			return invalid("Isi referensi pemeriksaan 10–200 karakter.")
		}
		return nil
	}
	if !supplierText(in.EvidenceRef, 10, 200) || in.ReviewRef != "" {
		return invalid("Isi bukti 10–200 karakter.")
	}
	if action == "pay" {
		if !finUUID.MatchString(in.StatementID) {
			return invalid("Pilih satu mutasi keluar yang disetujui.")
		}
	} else {
		codes := []string{in.ExpenseAccount, in.PayableAccount}
		if in.DeductionAccount != "" {
			codes = append(codes, in.DeductionAccount)
		}
		if !distinctAccountCodes(codes...) {
			return invalid("Pilih kode akun yang sah dan berbeda.")
		}
	}
	return nil
}

func (in payrollCommand) apply(tx *gorm.DB, p identityapi.Principal, row payrollItem, action, hash string) error {
	if !row.Independent {
		return forbidden("Petugas Finance harus berbeda dari pembuat dan pemeriksa penggajian.")
	}
	if row.Version != *in.Version {
		return conflict("Dokumen gaji telah berubah. Muat ulang sebelum melanjutkan.")
	}
	if action == "approve" || action == "return" {
		if row.Status != "accrual_submitted" && row.Status != "payment_submitted" {
			return conflict("Tidak ada pengajuan gaji yang menunggu keputusan.")
		}
		if !row.CanReview {
			return forbidden("Pemeriksaan memerlukan petugas lain.")
		}
		status := "approved"
		if action == "return" {
			status = "returned"
		}
		res := tx.Exec(`UPDATE finance.payroll_documents SET status=?,version=version+1,reviewed_by=?,review_ref=?,request_key=?,request_hash=?
     WHERE facility_id=? AND run_id=? AND status='submitted' AND version=?`, status, p.ID, in.ReviewRef, in.RequestKey, hash, p.FacilityID, row.ID, row.Version)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return conflict("Dokumen telah diproses.")
		}
		return nil
	}
	if !row.CanSubmit || action == "pay" && row.Status != "payment_due" || action == "accrue" && row.Status != "accrual_due" {
		return conflict("Periksa tahapan pengajuan dan status pembukuan gaji.")
	}
	id, err := audit.NewID()
	if err != nil {
		return err
	}
	if action == "pay" {
		return tx.Exec(`INSERT INTO finance.payroll_documents(id,facility_id,run_id,kind,status,version,
     statement_id,created_by,evidence_ref,request_key,request_hash)
     VALUES (?,?,?,'payroll_payment','submitted',?,?,?,?,?,?)`,
			id, p.FacilityID, row.ID, row.Version+1, in.StatementID, p.ID, in.EvidenceRef, in.RequestKey, hash).Error
	}
	if (in.DeductionAccount != "") != strings.ContainsAny(row.Deductions, "123456789") {
		return invalid("Akun kewajiban potongan diperlukan hanya jika nilai potongan lebih dari nol.")
	}
	res := tx.Exec(`INSERT INTO finance.payroll_documents(id,facility_id,run_id,kind,status,version,
    expense_account_id,payable_account_id,deduction_account_id,created_by,evidence_ref,request_key,request_hash)
 SELECT ?,e.facility_id,?,'payroll_accrual','submitted',?,e.id,a.id,d.id,?,?,?,?
 FROM finance.accounts e JOIN finance.accounts a ON a.facility_id=e.facility_id AND a.code=?
 LEFT JOIN finance.accounts d ON d.facility_id=e.facility_id AND d.code=?
 WHERE e.facility_id=? AND e.code=?`,
		id, row.ID, row.Version+1, p.ID, in.EvidenceRef, in.RequestKey, hash, in.PayableAccount, in.DeductionAccount, p.FacilityID, in.ExpenseAccount)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		return conflict("Periksa kode dan status akun gaji.")
	}
	return nil
}

func (s *Service) payrollAction(action string) http.HandlerFunc {
	permission := "finance.write"
	if action == "approve" || action == "return" {
		permission = "finance.review"
	}
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := identityapi.PrincipalFromContext(r.Context())
		if !p.HasPermission("finance.read") || !p.HasPermission(permission) || !p.MFAEnabled || !p.MFAAuthenticated {
			failure(w, forbidden("Penggajian memerlukan otorisasi Finance dan verifikasi dua langkah."))
			return
		}
		run := strings.ToLower(r.PathValue("id"))
		if !finUUID.MatchString(run) {
			failure(w, gorm.ErrRecordNotFound)
			return
		}
		var in payrollCommand
		if !decode(w, r, &in) {
			return
		}
		if e := in.validate(action); e != nil {
			failure(w, e)
			return
		}
		hash, e := digest([]any{action, run, in})
		if e != nil {
			failure(w, e)
			return
		}
		var result payrollItem
		replayed := false
		e = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			if e := lockCalendar(tx, p.FacilityID); e != nil {
				return e
			}
			if e := p.BindVerifiedSession(tx); e != nil {
				return forbidden("Sesi Finance tidak terverifikasi.")
			}
			if e := tx.Exec("SELECT finance.authorize_transfer(?,?,?)", p.FacilityID, p.ID, permission).Error; e != nil {
				return e
			}
			var prior struct{ RequestHash string }
			req := tx.Table("finance.payroll_requests").Select("request_hash").Where("facility_id=? AND actor_id=? AND request_key=?", p.FacilityID, p.ID, in.RequestKey).Limit(1).Find(&prior)
			if req.Error != nil {
				return req.Error
			}
			event := action
			if req.RowsAffected > 0 {
				if hash != prior.RequestHash {
					return conflict("Kunci sudah digunakan untuk pengajuan berbeda.")
				}
				replayed = true
				event += "_replay"
			} else {
				var row payrollItem
				if e := payrollRows(tx, p).Where("q.id=?", run).Take(&row).Error; e != nil {
					return e
				}
				if e := in.apply(tx, p, row, action, hash); e != nil {
					return e
				}
			}
			if e := payrollRows(tx, p).Where("q.id=?", run).Take(&result).Error; e != nil {
				return e
			}
			return payrollAudit(r, tx, p, event, run)
		})
		if e != nil {
			failure(w, e)
			return
		}
		respond(w, 200, map[string]any{"item": result, "replayed": replayed})
	}
}
