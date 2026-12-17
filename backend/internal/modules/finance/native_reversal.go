package finance

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"

	"gorm.io/gorm"
)

type nativeReversal struct {
	ID, FacilityID, OriginalEntryID, OwnerID string
	OwnerVersion                             int64
	BindingID, PeriodID                      string
	AccountingDate                           time.Time `gorm:"type:date"`
	Currency, TotalDR, TotalCR               string
	Lines                                    json.RawMessage `gorm:"type:jsonb"`
	Reason, EvidenceRef, ActorID             string
	CreatedAt                                time.Time
}

func (nativeReversal) TableName() string { return "finance.native_ledger_reversals" }

// swapNativeLines keeps every original JSON field and ordering, only swapping
// exact decimal strings. The database revalidates the full inverted snapshot.
func swapNativeLines(raw json.RawMessage) (json.RawMessage, error) {
	var lines []map[string]json.RawMessage
	if len(raw) > 65536 || json.Unmarshal(raw, &lines) != nil || len(lines) == 0 || len(lines) > 100 {
		return nil, conflict("Baris sumber ledger tidak valid.")
	}
	for _, line := range lines {
		dr, dok := line["dr"]
		cr, cok := line["cr"]
		if !dok || !cok {
			return nil, conflict("Baris sumber ledger tidak valid.")
		}
		line["dr"], line["cr"] = cr, dr
	}
	out, err := json.Marshal(lines)
	return out, err
}

type nativeReversalView struct {
	ID              string          `json:"id"`
	OriginalEntryID string          `json:"original_entry_id"`
	PeriodID        string          `json:"period_id"`
	AccountingDate  string          `json:"accounting_date"`
	Currency        string          `json:"currency"`
	TotalDR         string          `json:"total_dr"`
	TotalCR         string          `json:"total_cr"`
	Lines           json.RawMessage `json:"lines"`
	Reason          string          `json:"reason"`
	EvidenceRef     string          `json:"evidence_ref"`
	ActorID         string          `json:"actor_id"`
	CreatedAt       time.Time       `json:"created_at"`
}

func (s *Service) getNativeReversal(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	id := strings.ToLower(r.PathValue("id"))
	if !finUUID.MatchString(id) {
		failure(w, gorm.ErrRecordNotFound)
		return
	}
	var out *nativeReversalView
	err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var original nativeLedgerRow
		if e := tx.Select("id").Where("facility_id=? AND id=?", p.FacilityID, id).Take(&original).Error; e != nil {
			return e
		}
		var reversal nativeReversal
		e := tx.Where("facility_id=? AND original_entry_id=?", p.FacilityID, id).Take(&reversal).Error
		if e != nil && !errors.Is(e, gorm.ErrRecordNotFound) {
			return e
		}
		if e == nil {
			out = &nativeReversalView{ID: reversal.ID, OriginalEntryID: reversal.OriginalEntryID, PeriodID: reversal.PeriodID, AccountingDate: reversal.AccountingDate.Format("2006-01-02"), Currency: reversal.Currency, TotalDR: reversal.TotalDR, TotalCR: reversal.TotalCR, Lines: reversal.Lines, Reason: reversal.Reason, EvidenceRef: reversal.EvidenceRef, ActorID: reversal.ActorID, CreatedAt: reversal.CreatedAt}
		}
		return ledgerAudit(r, tx, p, "finance.native_ledger.reversal.read", id)
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, map[string]any{"item": out})
}
