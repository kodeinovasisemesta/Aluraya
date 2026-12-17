package finance

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// A facility's closing order determines the opening balances of later periods.
// Take this lock before the period row, including when approving new calendars.
func lockCalendar(tx *gorm.DB, facility string) error {
	return tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended('finance.calendar:'||?::uuid::text,0))", facility).Error
}

type bookSummary struct {
	PendingPayroll          int64           `json:"pending_payroll"`
	Native                  bool            `json:"native"`
	Ended                   bool            `json:"ended"`
	OtherPeriods            int64           `json:"other_periods"`
	MissingJournals         int64           `json:"missing_journals"`
	PendingReversals        int64           `json:"pending_reversals"`
	PendingSuppliers        int64           `json:"pending_suppliers"`
	PendingPurchaseReceipts int64           `json:"pending_purchase_receipts"`
	PendingAssets           int64           `json:"pending_assets"`
	DepreciationDue         int64           `json:"depreciation_due"`
	Unposted                int64           `json:"unposted"`
	DocumentCount           int64           `json:"document_count"`
	Totals                  json.RawMessage `json:"totals" gorm:"type:jsonb"`
}

type bookReview struct {
	Period    Period      `json:"period"`
	Summary   bookSummary `json:"summary"`
	CheckHash string      `json:"check_hash"`
	Blockers  []string    `json:"blockers"`
}

// A journal's own accounting date takes precedence once it has been assigned.
// For unassigned settlements use the transaction date, including a backdated
// supplier payment. For an intent the recognition timestamp is its creation.
const bookChecksSQL = sourceJournalQueueCTE + `,
 scope AS (SELECT ?::uuid AS facility, ?::date AS first_day, ?::date AS last_day,
                    ((?::date+1)::timestamp AT TIME ZONE 'Asia/Jakarta') AS cutoff)
 SELECT
 EXISTS(SELECT 1 FROM finance.gl_owner_decisions WHERE facility_id=s.facility AND status='approved' AND mode='native') AS native,
 (SELECT count(*) FROM finance.periods WHERE facility_id=s.facility AND
    (CASE WHEN ?='open' THEN status='open' AND end_date<s.first_day
          ELSE status='closed' AND start_date>s.last_day END)) AS other_periods,
 (SELECT count(*) FROM linked l LEFT JOIN finance.settlement_intents i ON
    i.id=l.source_id AND i.facility_id=s.facility AND l.source_kind='settlement'
    WHERE l.journal_id IS NULL AND coalesce(i.occurred_at,l.source_created_at)<s.cutoff) AS missing_journals,
 (SELECT count(*) FROM finance.reversal_proposals p WHERE p.facility_id=s.facility AND p.accounting_date<=s.last_day
    AND p.status<>'cancelled' AND NOT EXISTS (SELECT 1 FROM finance.reversal_proposal_executions x
      WHERE x.facility_id=p.facility_id AND x.proposal_id=p.id)) AS pending_reversals,
 (SELECT count(*) FROM finance.payroll_pending d WHERE d.facility_id=s.facility AND d.accounting_date<=s.last_day) AS pending_payroll,
 (SELECT count(*) FROM finance.supplier_documents d WHERE d.facility_id=s.facility AND d.status='submitted'
     AND d.occurred_at<s.cutoff) AS pending_suppliers,
 (SELECT count(*) FROM finance.pending_purchase_receipts r WHERE r.facility_id=s.facility
     AND r.occurred_at<s.cutoff) AS pending_purchase_receipts,
 (SELECT count(*) FROM finance.fixed_asset_documents a WHERE a.facility_id=s.facility AND a.status='submitted'
     AND a.accounting_date<=s.last_day) AS pending_assets,
 (SELECT count(*) FROM finance.fixed_asset_schedule a WHERE a.facility_id=s.facility AND a.next_due<=s.last_day) AS depreciation_due
 FROM scope s`

func (c bookSummary) blockers(reopen bool) []string {
	out := []string{}
	if !c.Native {
		out = append(out, "Tetapkan Aluraya sebagai pemilik buku besar terlebih dahulu.")
	}
	if reopen {
		if c.OtherPeriods > 0 {
			out = append(out, "Buka kembali periode yang lebih baru terlebih dahulu.")
		}
		return out
	}
	if !c.Ended {
		out = append(out, "Penutupan tersedia setelah hari terakhir periode berakhir dalam waktu WIB.")
	}
	if c.OtherPeriods > 0 {
		out = append(out, "Selesaikan periode terdahulu yang masih terbuka.")
	}
	if c.MissingJournals > 0 {
		out = append(out, "Lengkapi sumber tanpa jurnal di Rekonsiliasi jurnal.")
	}
	if c.Unposted > 0 {
		out = append(out, "Selesaikan jurnal yang belum dibukukan hingga akhir periode.")
	}
	if c.PendingReversals > 0 {
		out = append(out, "Selesaikan usulan pembalikan yang masih aktif.")
	}
	if c.PendingPayroll > 0 {
		out = append(out, "Selesaikan akrual dan jurnal penggajian atau pembayaran yang masih diajukan.")
	}
	if c.PendingSuppliers > 0 {
		out = append(out, "Tinjau dokumen pemasok yang masih diajukan.")
	}
	if c.PendingPurchaseReceipts > 0 {
		out = append(out, "Selesaikan penerimaan PO, retur pembelian dan nota kredit yang tertunda.")
	}
	if c.PendingAssets > 0 {
		out = append(out, "Tinjau dokumen aset tetap yang masih diajukan.")
	}
	if c.DepreciationDue > 0 {
		out = append(out, "Lengkapi penyusutan aset yang jatuh tempo.")
	}
	return out
}

func (s *Service) inspectBooks(tx *gorm.DB, v Period) (bookReview, error) {
	out := bookReview{Period: v}
	if v.Status != "open" && v.Status != "closed" {
		return out, conflict("Pilih periode terbuka atau tertutup.")
	}
	end := v.EndDate.Format(time.DateOnly)
	c := &out.Summary
	if err := tx.Raw(bookChecksSQL, v.FacilityID, v.FacilityID, v.FacilityID, v.StartDate.Format(time.DateOnly), end, end, v.Status).Scan(c).Error; err != nil {
		return out, err
	}
	trial, err := readTrialBalance(tx, v.FacilityID, v.ID, 0, 0)
	if err != nil {
		return out, err
	}
	c.Ended = end < s.now().In(time.FixedZone("WIB", 7*3600)).Format(time.DateOnly)
	c.Unposted, c.DocumentCount, c.Totals = trial.UnpostedJournals, trial.DocumentCount, trial.Totals
	out.Blockers = c.blockers(v.Status == "closed")
	// A later transaction outside a closed period must not prevent reopening it.
	out.CheckHash, err = digest([]any{v.FacilityID, v.ID, v.Status, c.Native, c.DocumentCount, c.Totals})
	if v.BookRequestedBy != nil && out.CheckHash != v.BookHash {
		out.Blockers = append(out.Blockers, "Isi buku berubah sejak diajukan. Kembalikan permintaan untuk ditinjau ulang.")
	}
	return out, err
}

func (s *Service) bookCheck(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	id := r.PathValue("id")
	if !finUUID.MatchString(id) {
		failure(w, gorm.ErrRecordNotFound)
		return
	}
	var result bookReview
	err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var v Period
		if err := tx.Where("facility_id=? AND id=?", p.FacilityID, id).Take(&v).Error; err != nil {
			return err
		}
		var err error
		result, err = s.inspectBooks(tx, v)
		if err != nil {
			return err
		}
		return periodAudit(r, tx, p, "finance.period.book_check", v.ID)
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, map[string]any{"item": result})
}

func (s *Service) bookDecision(op, decision string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := identityapi.PrincipalFromContext(r.Context())
		if !p.HasPermission("finance.read") || !p.MFAEnabled || !p.MFAAuthenticated {
			failure(w, forbidden("Perubahan status buku memerlukan izin baca Finance dan verifikasi dua langkah."))
			return
		}
		id := r.PathValue("id")
		if !finUUID.MatchString(id) {
			failure(w, gorm.ErrRecordNotFound)
			return
		}
		var in struct {
			Version   int64  `json:"version"`
			Reason    string `json:"reason"`
			CheckHash string `json:"check_hash"`
		}
		if !decode(w, r, &in) {
			return
		}
		in.Reason = strings.TrimSpace(in.Reason)
		if in.Version < 1 || utf8.RuneCountInString(in.Reason) < 10 || utf8.RuneCountInString(in.Reason) > 1000 {
			failure(w, invalid("Isi versi yang berlaku dan alasan 10–1000 karakter."))
			return
		}
		var v Period
		err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			if err := lockCalendar(tx, p.FacilityID); err != nil {
				return err
			}
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", p.FacilityID, id).Take(&v).Error; err != nil {
				return err
			}
			if v.Version != in.Version || op == "close" && v.Status != "open" || op == "reopen" && v.Status != "closed" {
				return conflict("Versi atau status buku berubah. Periksa ulang periode.")
			}
			if (decision == "request") != (v.BookRequestedBy == nil) {
				return conflict("Status permintaan sudah berubah.")
			}
			if v.BookRequestedBy != nil && *v.BookRequestedBy == p.ID {
				return forbidden("Pemeriksa harus berbeda dari pengaju.")
			}
			if decision != "return" {
				review, err := s.inspectBooks(tx, v)
				if err != nil {
					return err
				}
				if len(review.Blockers) > 0 {
					return conflict(review.Blockers[0])
				}
				if review.CheckHash != in.CheckHash {
					return conflict("Periksa ulang ringkasan buku sebelum melanjutkan.")
				}
			}
			now := s.now()
			if decision == "request" {
				v.BookRequestedBy, v.BookRequestedAt, v.BookReason, v.BookHash = &p.ID, &now, in.Reason, in.CheckHash
				v.BookDecidedBy = nil
			} else {
				v.BookRequestedBy, v.BookRequestedAt, v.BookReason, v.BookHash = nil, nil, "", ""
				v.BookDecidedBy = &p.ID
				if decision == "approve" {
					if op == "close" {
						v.Status = "closed"
					} else {
						v.Status = "open"
					}
				}
			}
			v.Version++
			v.UpdatedAt = now
			if err := tx.Save(&v).Error; err != nil {
				return err
			}
			return s.recordPeriodMutation(r, tx, p, v, op+"-"+decision, in.Reason)
		})
		if err != nil {
			failure(w, err)
			return
		}
		respond(w, 200, map[string]any{"item": v})
	}
}
