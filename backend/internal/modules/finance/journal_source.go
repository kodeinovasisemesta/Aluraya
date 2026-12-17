package finance

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/httpserver"
	"gorm.io/gorm"
)

// sourceJournalSummary deliberately excludes clinical and financial snapshots.
// It is a point-in-time navigation hint, not proof of a GL posting.
type sourceJournalSummary struct {
	ID             string `json:"id"`
	Status         string `json:"status"`
	Version        int64  `json:"version"`
	AccountingDate string `json:"accounting_date"`
	PeriodID       string `json:"period_id"`
}

type sourceJournalResult struct {
	SourceKind    string                `json:"source_kind"`
	SourceID      string                `json:"source_id"`
	CheckedAt     time.Time             `json:"checked_at"`
	ActiveJournal *sourceJournalSummary `json:"active_journal"`
}

func (s *Service) sourceJournal(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	kind, id := r.PathValue("kind"), strings.ToLower(r.PathValue("id"))
	if !finUUID.MatchString(id) || (kind != "intent" && kind != "settlement") {
		failure(w, gorm.ErrRecordNotFound)
		return
	}
	result := sourceJournalResult{SourceKind: kind, SourceID: id}
	err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		// Verify the source under the same facility and snapshot even when no
		// journal exists. A missing source must never be represented as null.
		var source struct{ ID string }
		model := any(&Intent{})
		if kind == "settlement" {
			model = &SettlementIntent{}
		}
		if err := tx.Model(model).Select("id").Where("facility_id = ? AND id = ?", p.FacilityID, id).Take(&source).Error; err != nil {
			return err
		}
		var rows []Journal
		if err := journalWithPosting(tx).Where("facility_id = ? AND source_kind = ? AND source_id = ? AND status NOT IN ('cancelled','withdrawn')", p.FacilityID, kind, id).Limit(2).Find(&rows).Error; err != nil {
			return err
		}
		if len(rows) > 1 {
			return conflict("Lebih dari satu jurnal aktif terkait sumber; perlu rekonsiliasi.")
		}
		if len(rows) == 1 {
			j := rows[0]
			if j.ReversalID != nil {
				j.Status = "reversed"
			} else if j.LedgerEntryID != nil {
				j.Status = "posted"
			}
			result.ActiveJournal = &sourceJournalSummary{ID: j.ID, Status: j.Status, Version: j.Version, AccountingDate: j.AccountingDate.Format("2006-01-02"), PeriodID: j.PeriodID}
		}
		result.CheckedAt = s.now()
		return audit.Record(r.Context(), tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID, Action: "finance.source.journal.read", ObjectType: "finance_journal_source", ObjectID: id, RequestID: httpserver.RequestID(r.Context()), Outcome: "success"})
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			failure(w, gorm.ErrRecordNotFound)
		} else {
			failure(w, err)
		}
		return
	}
	respond(w, http.StatusOK, map[string]any{"item": result})
}
