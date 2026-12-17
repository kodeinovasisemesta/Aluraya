package finance

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/decimal"
	"gorm.io/gorm"
)

type journalPrecheckEntry struct {
	Code   string `json:"code"`
	Label  string `json:"label"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}
type journalPrecheck struct {
	JournalID              string                 `json:"journal_id"`
	JournalVersion         int64                  `json:"journal_version"`
	CheckedAt              time.Time              `json:"checked_at"`
	EligibleForPreparation bool                   `json:"eligible_for_preparation"`
	Checks                 []journalPrecheckEntry `json:"checks"`
	Limitations            []string               `json:"limitations"`
}

func precheckEntry(code, label string, pass bool, yes, no string) journalPrecheckEntry {
	if pass {
		return journalPrecheckEntry{code, label, "pass", yes}
	}
	return journalPrecheckEntry{code, label, "fail", no}
}

// journalBalanceMatchesSource checks the complete positive lines against the
// canonical source in original order, using exact decimal arithmetic.
func journalBalanceMatchesSource(j Journal, src journalSource) bool {
	raw, err := journalSourceLines(src)
	if err != nil {
		return false
	}
	var lines []journalLine
	if len(j.Lines) > 65536 || json.Unmarshal(j.Lines, &lines) != nil || len(lines) != len(raw) || len(lines) == 0 {
		return false
	}
	drSum, crSum := decimal.MustParse("0"), decimal.MustParse("0")
	for i, l := range lines {
		dr, e := decimal.Parse(l.DR)
		if e != nil {
			return false
		}
		cr, e := decimal.Parse(l.CR)
		if e != nil {
			return false
		}
		sdr, e := decimal.Parse(raw[i].DR)
		if e != nil {
			return false
		}
		scr, e := decimal.Parse(raw[i].CR)
		if e != nil {
			return false
		}
		if dr.Sign() < 0 || cr.Sign() < 0 || (dr.Sign() > 0 && cr.Sign() > 0) || (dr.IsZero() && cr.IsZero()) || dr.Cmp(sdr) != 0 || cr.Cmp(scr) != 0 || !strings.EqualFold(l.AccountCode, raw[i].AccountCode) || l.Dimension != raw[i].Dimension {
			return false
		}
		drSum, e = drSum.Add(dr)
		if e != nil {
			return false
		}
		crSum, e = crSum.Add(cr)
		if e != nil {
			return false
		}
	}
	totalDR, e := decimal.Parse(j.TotalDR)
	if e != nil {
		return false
	}
	totalCR, e := decimal.Parse(j.TotalCR)
	if e != nil {
		return false
	}
	sourceDR, e := decimal.Parse(src.TotalDR)
	if e != nil {
		return false
	}
	sourceCR, e := decimal.Parse(src.TotalCR)
	if e != nil {
		return false
	}
	return j.Currency == "IDR" && src.Currency == j.Currency && drSum.Sign() > 0 && drSum.Cmp(crSum) == 0 && drSum.Cmp(totalDR) == 0 && crSum.Cmp(totalCR) == 0 && drSum.Cmp(sourceDR) == 0 && crSum.Cmp(sourceCR) == 0
}

func journalAccountsMatch(lines []journalLine, accounts []Account) bool {
	if len(lines) == 0 || len(lines) > 100 {
		return false
	}
	byID := make(map[string]Account, len(accounts))
	for _, a := range accounts {
		byID[a.ID] = a
	}
	for _, l := range lines {
		a, ok := byID[l.AccountID]
		if !ok || a.Status != "active" || accountDimensionIssue(l.Dimension, a.Category, a.NormalBalance) != "" || a.ID != l.AccountID || a.Code != l.AccountCode || a.Name != l.AccountName || a.Category != l.AccountCategory || a.NormalBalance != l.NormalBalance || a.Version != l.AccountVersion {
			return false
		}
	}
	return true
}

func (s *Service) journalPrecheck(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	id := r.PathValue("id")
	if !finUUID.MatchString(id) {
		failure(w, gorm.ErrRecordNotFound)
		return
	}
	var out journalPrecheck
	err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var j Journal
		if e := journalWithPosting(tx).Where("facility_id=? AND id=?", p.FacilityID, id).Take(&j).Error; e != nil {
			return e
		}
		out = journalPrecheck{JournalID: j.ID, JournalVersion: j.Version, CheckedAt: s.now(), EligibleForPreparation: true, Checks: make([]journalPrecheckEntry, 0, 5), Limitations: []string{
			"Pemeriksaan ini hanya snapshot awal; bukan izin posting atau bukti jurnal terposting ke GL/ERP.",
			"Tidak memverifikasi kebijakan akuntansi, pemilik buku besar, sumber klinis atau bukti transaksi di luar intent Finance.",
			"Nilai dan kelayakan diperiksa ulang saat petugas membukukan jurnal.",
		}}
		var correctionConflict bool
		if e := tx.Raw("SELECT finance.ledger_correction_conflict(?,?,?,false)", p.FacilityID, j.SourceKind, j.SourceID).Scan(&correctionConflict).Error; e != nil {
			return e
		}
		out.Checks = append(out.Checks, precheckEntry("journal_status", "Status jurnal", j.Status == "approved" && j.LedgerEntryID == nil && !correctionConflict, "Jurnal telah ditelaah dan disetujui.", "Jurnal harus disetujui dan belum dibukukan. Untuk koreksi, pastikan jurnal asal belum dibalik."))
		src, sourceErr := journalLoadSource(tx, p.FacilityID, j.SourceKind, j.SourceID)
		if sourceErr != nil && !errors.Is(sourceErr, gorm.ErrRecordNotFound) {
			var problem *problem
			if !errors.As(sourceErr, &problem) {
				return sourceErr
			}
		}
		sourceOK := false
		if sourceErr == nil {
			var old journalSource
			if json.Unmarshal(j.SourceSnapshot, &old) == nil {
				oldDigest, e := digest(old)
				if e != nil {
					return e
				}
				currentDigest, e := digest(src)
				if e != nil {
					return e
				}
				sourceOK = oldDigest == currentDigest
			}
		}
		out.Checks = append(out.Checks, precheckEntry("source", "Sumber Finance", sourceOK, "Intent masih native_pending dan sesuai snapshot jurnal.", "Intent tidak tersedia, tidak native_pending, atau tidak sesuai snapshot jurnal."))
		var period Period
		e := tx.Where("facility_id=? AND id=?", p.FacilityID, j.PeriodID).Take(&period).Error
		if e != nil && !errors.Is(e, gorm.ErrRecordNotFound) {
			return e
		}
		periodOK := e == nil && period.Status == "open" && !j.AccountingDate.Before(period.StartDate) && !j.AccountingDate.After(period.EndDate)
		out.Checks = append(out.Checks, precheckEntry("period", "Periode akuntansi", periodOK, "Periode masih terbuka dan mencakup tanggal jurnal.", "Periode tidak ditemukan, tidak terbuka, atau tidak mencakup tanggal jurnal."))
		var lines []journalLine
		linesOK := len(j.Lines) <= 65536 && json.Unmarshal(j.Lines, &lines) == nil && len(lines) > 0 && len(lines) <= 100
		var accounts []Account
		if linesOK {
			ids := make([]string, 0, len(lines))
			for _, l := range lines {
				if !finUUID.MatchString(l.AccountID) {
					linesOK = false
					break
				}
				ids = append(ids, l.AccountID)
			}
			if linesOK {
				if e = tx.Where("facility_id=? AND id IN ?", p.FacilityID, ids).Find(&accounts).Error; e != nil {
					return e
				}
			}
		}
		accountsOK := linesOK && journalAccountsMatch(lines, accounts)
		out.Checks = append(out.Checks, precheckEntry("accounts", "Akun COA", accountsOK, "Akun masih aktif dan cocok dengan versi serta snapshot jurnal.", "Satu atau lebih akun tidak tersedia, tidak aktif, atau berubah dari snapshot."))
		balanceOK := sourceOK && journalBalanceMatchesSource(j, src)
		out.Checks = append(out.Checks, precheckEntry("balance", "Debit dan kredit", balanceOK, "Baris dan total seimbang serta cocok dengan sumber.", "Baris, dimensi, akun, total atau sumber tidak dapat diverifikasi seimbang."))
		for _, c := range out.Checks {
			if c.Status != "pass" {
				out.EligibleForPreparation = false
			}
		}
		return journalAudit(r, tx, p, "finance.journal.precheck.read", j.ID)
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, http.StatusOK, map[string]any{"item": out})
}
