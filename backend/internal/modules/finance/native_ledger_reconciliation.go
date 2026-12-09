package finance

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/decimal"
	"gorm.io/gorm"
)

type ledgerReconciliationCheck struct {
	Code   string `json:"code"`
	Label  string `json:"label"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}
type ledgerReconciliation struct {
	EntryID        string                      `json:"entry_id"`
	CheckedAt      time.Time                   `json:"checked_at"`
	HasDiscrepancy bool                        `json:"has_discrepancy"`
	Checks         []ledgerReconciliationCheck `json:"checks"`
	Limitations    []string                    `json:"limitations"`
}

func ledgerCheck(code, label string, ok bool, good, bad string) ledgerReconciliationCheck {
	if ok {
		return ledgerReconciliationCheck{code, label, "pass", good}
	}
	return ledgerReconciliationCheck{code, label, "fail", bad}
}
func ledgerNotApplicable(code, label string) ledgerReconciliationCheck {
	return ledgerReconciliationCheck{code, label, "not_applicable", "Tidak ada pembalikan terkait pada saat diperiksa."}
}

// Equal JSON without conversion through floating point; PostgreSQL jsonb may
// normalize formatting, so raw-byte comparisons are not valid snapshots.
func ledgerJSONEqual(a, b json.RawMessage) bool {
	parse := func(raw json.RawMessage) (any, error) {
		var v any
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		if err := dec.Decode(&v); err != nil {
			return nil, err
		}
		return v, nil
	}
	x, ex := parse(a)
	y, ey := parse(b)
	return ex == nil && ey == nil && reflect.DeepEqual(x, y)
}
func ledgerMoneyEqual(a, b string) bool {
	x, ex := decimal.Parse(a)
	y, ey := decimal.Parse(b)
	return ex == nil && ey == nil && x.Cmp(y) == 0
}
func ledgerLinesBalanced(lines json.RawMessage, currency, totalDR, totalCR string) bool {
	if currency != "IDR" || len(lines) > 65536 {
		return false
	}
	var values []journalLine
	if json.Unmarshal(lines, &values) != nil || len(values) == 0 || len(values) > 100 {
		return false
	}
	drTotal, crTotal := decimal.MustParse("0"), decimal.MustParse("0")
	for _, line := range values {
		if !finUUID.MatchString(line.AccountID) || !accountCode.MatchString(line.AccountCode) {
			return false
		}
		dr, e1 := decimal.Parse(line.DR)
		cr, e2 := decimal.Parse(line.CR)
		if e1 != nil || e2 != nil || dr.Sign() < 0 || cr.Sign() < 0 || (dr.Sign() > 0 && cr.Sign() > 0) || (dr.IsZero() && cr.IsZero()) {
			return false
		}
		var e error
		drTotal, e = drTotal.Add(dr)
		if e != nil {
			return false
		}
		crTotal, e = crTotal.Add(cr)
		if e != nil {
			return false
		}
	}
	expectedDR, e1 := decimal.Parse(totalDR)
	expectedCR, e2 := decimal.Parse(totalCR)
	return e1 == nil && e2 == nil && drTotal.Sign() > 0 && drTotal.Cmp(crTotal) == 0 && drTotal.Cmp(expectedDR) == 0 && crTotal.Cmp(expectedCR) == 0
}
func ledgerSameTime(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.Equal(*b)
}

// Read immutable source facts without assuming its current workflow status
// means a posting exists or does not exist. Unknown kinds are discrepancies.
func ledgerSourceFacts(tx *gorm.DB, facility, kind, id string) (journalSource, error) {
	out := journalSource{Kind: kind, ID: id}
	switch kind {
	case "intent":
		var v Intent
		if err := tx.Where("facility_id=? AND id=?", facility, id).Take(&v).Error; err != nil {
			return out, err
		}
		out.SourceKey = v.SourceKey
		out.SourceType = v.SourceType
		out.SourceID = v.SourceID
		out.PayloadHash = v.PayloadHash
		out.Currency = v.Currency
		out.TotalDR = v.TotalDR
		out.TotalCR = v.TotalCR
		out.Lines = v.Lines
		out.RecordedAt = v.CreatedAt
	case "settlement":
		var v SettlementIntent
		if err := tx.Where("facility_id=? AND id=?", facility, id).Take(&v).Error; err != nil {
			return out, err
		}
		out.SourceKey = v.SourceKey
		out.SourceType = v.Kind
		out.SourceID = v.SourceID
		out.PayloadHash = v.PayloadHash
		out.Currency = v.Currency
		out.TotalDR = v.TotalDR
		out.TotalCR = v.TotalCR
		out.Lines = v.Lines
		out.RecordedAt = v.CreatedAt
		out.OccurredAt = &v.OccurredAt
	default:
		return out, gorm.ErrRecordNotFound
	}
	return out, nil
}
func ledgerSourceMatches(j Journal, src journalSource) bool {
	var saved journalSource
	if len(j.SourceSnapshot) > 65536 || json.Unmarshal(j.SourceSnapshot, &saved) != nil {
		return false
	}
	return saved.Kind == j.SourceKind && saved.ID == j.SourceID && saved.Kind == src.Kind && saved.ID == src.ID &&
		saved.SourceKey == src.SourceKey && saved.SourceType == src.SourceType && saved.SourceID == src.SourceID && saved.PayloadHash == src.PayloadHash &&
		saved.Currency == src.Currency && saved.RecordedAt.Equal(src.RecordedAt) && ledgerSameTime(saved.OccurredAt, src.OccurredAt) &&
		ledgerMoneyEqual(saved.TotalDR, src.TotalDR) && ledgerMoneyEqual(saved.TotalCR, src.TotalCR) && ledgerJSONEqual(saved.Lines, src.Lines) &&
		journalBalanceMatchesSource(j, src)
}
func ledgerDateInPeriod(date time.Time, period Period) bool {
	return !date.IsZero() && !period.StartDate.IsZero() && !period.EndDate.IsZero() && !date.Before(period.StartDate) && !date.After(period.EndDate)
}
func optionalRecord(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	return err
}

func (s *Service) reconcileNativeLedger(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	id := strings.ToLower(r.PathValue("id"))
	if !finUUID.MatchString(id) {
		failure(w, gorm.ErrRecordNotFound)
		return
	}
	result := ledgerReconciliation{EntryID: id, Checks: make([]ledgerReconciliationCheck, 0, 8), Limitations: []string{
		"Pemeriksaan hanya untuk satu entri dan kondisi data pada saat diperiksa; ulangi bila data berubah.",
		"Hasil bukan saldo, laporan resmi, izin posting atau bukti kelengkapan seluruh transaksi.",
		"Pemeriksaan tidak mencocokkan kas, bank, ERP, bukti eksternal atau kebijakan akuntansi rumah sakit.",
		"Status intent saat ini tidak digunakan untuk menyimpulkan apakah posting terjadi; status akun dan periode saat ini tidak menentukan validitas historis.",
	}}
	err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		// Record the transaction start, which cannot be later than the snapshot.
		// End-of-check wall time could otherwise imply newer data was included.
		var clock struct{ StartedAt time.Time }
		if e := tx.Raw("SELECT transaction_timestamp() AS started_at").Scan(&clock).Error; e != nil {
			return e
		}
		result.CheckedAt = clock.StartedAt.UTC()
		var entry nativePostingEntry
		if e := tx.Where("facility_id=? AND id=?", p.FacilityID, id).Take(&entry).Error; e != nil {
			return e
		}
		var journal Journal
		journalErr := tx.Where("facility_id=? AND id=?", p.FacilityID, entry.JournalID).Take(&journal).Error
		if e := optionalRecord(journalErr); e != nil {
			return e
		}
		journalOK := journalErr == nil && journal.Status == "approved" && journal.SourceKind == entry.SourceKind && journal.SourceID == entry.SourceID &&
			journal.PeriodID == entry.PeriodID && journal.AccountingDate.Equal(entry.AccountingDate) && journal.Currency == entry.Currency &&
			ledgerMoneyEqual(journal.TotalDR, entry.TotalDR) && ledgerMoneyEqual(journal.TotalCR, entry.TotalCR) && ledgerJSONEqual(journal.Lines, entry.Lines)
		result.Checks = append(result.Checks, ledgerCheck("journal", "Jurnal dan snapshot", journalOK, "Jurnal dan snapshot entri cocok.", "Jurnal tidak tersedia atau fakta dan snapshot entri berbeda."))
		sourceOK := false
		if journalErr == nil {
			source, sourceErr := ledgerSourceFacts(tx, p.FacilityID, journal.SourceKind, journal.SourceID)
			if e := optionalRecord(sourceErr); e != nil {
				return e
			}
			sourceOK = sourceErr == nil && ledgerSourceMatches(journal, source)
		}
		result.Checks = append(result.Checks, ledgerCheck("source", "Sumber Finance", sourceOK, "Fakta sumber dan snapshot jurnal cocok.", "Sumber tidak tersedia atau fakta sumber dan snapshot jurnal berbeda."))
		var binding nativePostingBinding
		bindingErr := tx.Where("facility_id=? AND id=?", p.FacilityID, entry.BindingID).Take(&binding).Error
		if e := optionalRecord(bindingErr); e != nil {
			return e
		}
		var owner GLOwner
		ownerErr := tx.Where("facility_id=? AND id=?", p.FacilityID, entry.OwnerID).Take(&owner).Error
		if e := optionalRecord(ownerErr); e != nil {
			return e
		}
		ownerOK := bindingErr == nil && ownerErr == nil && binding.OwnerID == entry.OwnerID && binding.OwnerVersion == entry.OwnerVersion &&
			binding.Mode == "native" && binding.BindingKind == "native_posting" && binding.SourceKind == entry.SourceKind && binding.SourceID == entry.SourceID &&
			owner.ID == entry.OwnerID && owner.Version == entry.OwnerVersion && owner.Mode == "native" && owner.Status == "approved"
		result.Checks = append(result.Checks, ledgerCheck("owner_binding", "Pemilik dan ikatan", ownerOK, "Ikatan sumber dan keputusan pemilik cocok.", "Ikatan atau keputusan pemilik tidak ditemukan atau tidak cocok."))
		var period Period
		periodErr := tx.Where("facility_id=? AND id=?", p.FacilityID, entry.PeriodID).Take(&period).Error
		if e := optionalRecord(periodErr); e != nil {
			return e
		}
		result.Checks = append(result.Checks, ledgerCheck("entry_period", "Periode entri", periodErr == nil && ledgerDateInPeriod(entry.AccountingDate, period), "Tanggal entri berada dalam periode terkait.", "Periode tidak ditemukan atau tidak mencakup tanggal entri."))
		result.Checks = append(result.Checks, ledgerCheck("entry_balance", "Debit dan kredit entri", ledgerLinesBalanced(entry.Lines, entry.Currency, entry.TotalDR, entry.TotalCR), "Baris dan total entri berimbang.", "Baris atau total entri tidak valid atau tidak berimbang."))
		// Historical account identity is checked, but its current active state,
		// version and descriptive fields may legitimately change after posting.
		var accountLines []journalLine
		accountsOK := len(entry.Lines) <= 65536 && json.Unmarshal(entry.Lines, &accountLines) == nil && len(accountLines) > 0 && len(accountLines) <= 100
		var ids []string
		if accountsOK {
			for _, line := range accountLines {
				if !finUUID.MatchString(line.AccountID) || !accountCode.MatchString(line.AccountCode) {
					accountsOK = false
					break
				}
				ids = append(ids, line.AccountID)
			}
		}
		if accountsOK {
			var accounts []Account
			if e := tx.Select("id", "code").Where("facility_id=? AND id IN ?", p.FacilityID, ids).Find(&accounts).Error; e != nil {
				return e
			}
			byID := make(map[string]string, len(accounts))
			for _, account := range accounts {
				byID[account.ID] = account.Code
			}
			for _, line := range accountLines {
				if code, ok := byID[line.AccountID]; !ok || code != line.AccountCode {
					accountsOK = false
					break
				}
			}
		}
		result.Checks = append(result.Checks, ledgerCheck("accounts", "Akun historis", accountsOK, "Identitas akun dan kode terkait cocok; status akun saat ini tidak diperiksa.", "Akun historis tidak ditemukan pada fasilitas atau kode tidak cocok."))
		var reversal nativeReversal
		reversalErr := tx.Where("facility_id=? AND original_entry_id=?", p.FacilityID, entry.ID).Take(&reversal).Error
		if e := optionalRecord(reversalErr); e != nil {
			return e
		}
		if errors.Is(reversalErr, gorm.ErrRecordNotFound) {
			result.Checks = append(result.Checks, ledgerNotApplicable("reversal", "Pembalikan"), ledgerNotApplicable("reversal_period", "Periode pembalikan"))
		} else {
			inverted, swapErr := swapNativeLines(entry.Lines)
			reversalOK := swapErr == nil && reversal.OriginalEntryID == entry.ID && reversal.OwnerID == entry.OwnerID && reversal.OwnerVersion == entry.OwnerVersion &&
				reversal.BindingID == entry.BindingID && reversal.Currency == entry.Currency && !reversal.AccountingDate.Before(entry.AccountingDate) &&
				ledgerMoneyEqual(reversal.TotalDR, entry.TotalCR) && ledgerMoneyEqual(reversal.TotalCR, entry.TotalDR) && ledgerJSONEqual(reversal.Lines, inverted) &&
				ledgerLinesBalanced(reversal.Lines, reversal.Currency, reversal.TotalDR, reversal.TotalCR)
			result.Checks = append(result.Checks, ledgerCheck("reversal", "Pembalikan", reversalOK, "Pembalikan cocok dan membalik setiap baris entri.", "Pembalikan atau barisnya tidak cocok dengan entri asal."))
			var reversalPeriod Period
			e := tx.Where("facility_id=? AND id=?", p.FacilityID, reversal.PeriodID).Take(&reversalPeriod).Error
			if x := optionalRecord(e); x != nil {
				return x
			}
			result.Checks = append(result.Checks, ledgerCheck("reversal_period", "Periode pembalikan", e == nil && ledgerDateInPeriod(reversal.AccountingDate, reversalPeriod), "Tanggal pembalikan berada dalam periodenya sendiri.", "Periode pembalikan tidak ditemukan atau tidak mencakup tanggalnya."))
		}
		for _, c := range result.Checks {
			if c.Status == "fail" {
				result.HasDiscrepancy = true
			}
		}
		return ledgerAudit(r, tx, p, "finance.native_ledger.reconciliation.read", entry.ID)
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, map[string]any{"item": result})
}
