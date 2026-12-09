package finance

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/audit"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// This is a trusted internal command, not an HTTP action. Production runtime
// has no write grants. A future caller must also enforce approved execution
// policy, fresh identity middleware and session revocation rules.
type reversalProposalExecutionInput struct {
	ProposalID, RequestKey, RequestID string
	ExpectedVersion                   int64
}
type reversalProposalExecutionResult struct {
	ReversalID string
	Replayed   bool
}
type reversalProposalExecution struct {
	ID, FacilityID, ProposalID                                     string
	ProposalVersion                                                int64
	ReversalID, ActorID, RequestKey, NativeRequestKey, PayloadHash string
	CreatedAt                                                      time.Time
}

func (reversalProposalExecution) TableName() string { return "finance.reversal_proposal_executions" }

// executeReversalProposal writes reversal, idempotency and execution receipt
// in one outer transaction; nested reversal uses the same transaction/savepoint.
// Lock order is actor -> owner -> target period -> proposal -> accounts.
func (s *Service) executeReversalProposal(ctx context.Context, in reversalProposalExecutionInput) (reversalProposalExecutionResult, error) {
	var result reversalProposalExecutionResult
	principal, ok := identityapi.PrincipalFromContext(ctx)
	if !ok || !principal.MFAEnabled || !principal.MFAAuthenticated || !principal.HasPermission("finance.review") {
		return result, forbidden("Sesi Finance berizin dengan MFA diperlukan.")
	}
	facility, actor := strings.ToLower(principal.FacilityID), strings.ToLower(principal.ID)
	in.ProposalID, in.RequestKey, in.RequestID = strings.ToLower(in.ProposalID), strings.ToLower(in.RequestKey), strings.TrimSpace(in.RequestID)
	if !finUUID.MatchString(facility) || !finUUID.MatchString(actor) || !finUUID.MatchString(in.ProposalID) || !finUUID.MatchString(in.RequestKey) || in.ExpectedVersion < 1 || !journalText(in.RequestID, 1, 128) {
		return result, invalid("Perintah pelaksanaan usulan tidak valid.")
	}
	hash, err := digest(struct {
		ProposalID string `json:"proposal_id"`
		Version    int64  `json:"version"`
	}{in.ProposalID, in.ExpectedVersion})
	if err != nil {
		return result, err
	}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var u nativePostingActor
		e := tx.Table("iam.users").Clauses(clause.Locking{Strength: "SHARE"}).Select("id,facility_id,role,active,(coalesce(mfa_secret, '') <> '') AS mfa_enabled").Where("id=? AND facility_id=? AND active=?", actor, facility, true).Take(&u).Error
		if errors.Is(e, gorm.ErrRecordNotFound) {
			return forbidden("Petugas tidak aktif atau bukan anggota fasilitas.")
		}
		if e != nil {
			return e
		}
		if u.Role != principal.Role || !u.MFAEnabled || !(identityapi.Principal{Role: u.Role}).HasPermission("finance.review") {
			return forbidden("Petugas tidak berwenang melakukan pelaksanaan Finance.")
		}
		// Serialize identical keys before checking receipts so concurrent retries
		// observe the committed receipt before checking mutable owner or period.
		if e = tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?, 0))", "reversal-proposal-execution:"+facility+":"+actor+":"+in.RequestKey).Error; e != nil {
			return e
		}
		var prior reversalProposalExecution
		e = tx.Where("facility_id=? AND actor_id=? AND request_key=?", facility, actor, in.RequestKey).Take(&prior).Error
		if e == nil {
			if prior.ProposalID != in.ProposalID || prior.ProposalVersion != in.ExpectedVersion || prior.PayloadHash != hash {
				return conflict("Kunci pelaksanaan telah digunakan untuk isi lain.")
			}
			var rev nativeReversal
			if e = tx.Where("id=? AND facility_id=?", prior.ReversalID, facility).Take(&rev).Error; e != nil {
				return e
			}
			if e = audit.Record(ctx, tx, audit.Event{ActorID: &actor, FacilityID: &facility, Action: "finance.reversal_proposal.execution.replay", ObjectType: "finance_reversal_proposal", ObjectID: prior.ProposalID, RequestID: in.RequestID, Outcome: "success", OccurredAt: s.now()}); e != nil {
				return e
			}
			result = reversalProposalExecutionResult{ReversalID: prior.ReversalID, Replayed: true}
			return nil
		}
		if !errors.Is(e, gorm.ErrRecordNotFound) {
			return e
		}
		owner, e := proposalOwner(tx, facility)
		if e != nil {
			return e
		}
		var ref ReversalProposal
		if e = tx.Select("id,period_id,entry_id").Where("facility_id=? AND id=?", facility, in.ProposalID).Take(&ref).Error; e != nil {
			return e
		}
		period, e := proposalPeriod(tx, facility, ref.PeriodID)
		if e != nil {
			return e
		}
		var proposal ReversalProposal
		if e = tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", facility, in.ProposalID).Take(&proposal).Error; e != nil {
			return e
		}
		if proposal.PeriodID != period.ID || proposal.Status != "approved" || proposal.Version != in.ExpectedVersion || proposal.ReviewedBy == nil || proposal.SubmittedBy == nil || *proposal.ReviewedBy == proposal.CreatedBy || *proposal.ReviewedBy == proposal.LastEditedBy || *proposal.ReviewedBy == *proposal.SubmittedBy {
			return conflict("Usulan belum disetujui independen atau versinya berubah.")
		}
		var already int64
		if e = tx.Table("finance.reversal_proposal_executions").Where("facility_id=? AND proposal_id=?", facility, proposal.ID).Count(&already).Error; e != nil {
			return e
		}
		if already > 0 {
			return conflict("Usulan sudah memiliki pelaksanaan.")
		}
		original, e := proposalEntry(tx, facility, proposal.EntryID, owner)
		if e != nil {
			return e
		}
		if e = proposalCurrent(period, original, proposal.AccountingDate); e != nil {
			return e
		}
		// Revalidate immutable source and the approved period snapshot before execution.
		snapshot, e := proposalEntrySnapshot(original)
		if e != nil {
			return e
		}
		if !ledgerJSONEqual(snapshot, proposal.EntrySnapshot) {
			return conflict("Snapshot entri usulan berubah.")
		}
		var saved struct {
			ID        string `json:"id"`
			Code      string `json:"code"`
			Name      string `json:"name"`
			Status    string `json:"status"`
			StartDate string `json:"start_date"`
			EndDate   string `json:"end_date"`
			Version   int64  `json:"version"`
		}
		if e = json.Unmarshal(proposal.PeriodSnapshot, &saved); e != nil {
			return conflict("Snapshot periode usulan tidak valid.")
		}
		if saved.ID != period.ID || saved.Code != period.Code || saved.Name != period.Name || saved.Status != period.Status || saved.Version != period.Version || saved.StartDate != period.StartDate.Format("2006-01-02") || saved.EndDate != period.EndDate.Format("2006-01-02") {
			return conflict("Periode usulan berubah setelah review.")
		}
		if e = proposalAccounts(tx, facility, original); e != nil {
			return e
		}
		// A distinct internal key avoids collisions with other reversal commands.
		reversalKey, e := audit.NewID()
		if e != nil {
			return e
		}
		rev, e := s.reverseNativeEntryOn(ctx, tx, nativeReversalInput{OriginalEntryID: proposal.EntryID, PeriodID: proposal.PeriodID, AccountingDate: proposal.AccountingDate.Format("2006-01-02"), Reason: proposal.Reason, EvidenceRef: proposal.EvidenceRef, RequestKey: reversalKey, RequestID: in.RequestID})
		if e != nil {
			return e
		}
		if rev.Replayed {
			return conflict("Kunci internal pembalikan sudah digunakan.")
		}
		receiptID, e := audit.NewID()
		if e != nil {
			return e
		}
		receipt := reversalProposalExecution{ID: receiptID, FacilityID: facility, ProposalID: proposal.ID, ProposalVersion: proposal.Version, ReversalID: rev.ReversalID, ActorID: actor, RequestKey: in.RequestKey, NativeRequestKey: reversalKey, PayloadHash: hash, CreatedAt: s.now()}
		if e = tx.Create(&receipt).Error; e != nil {
			return e
		}
		if e = audit.Record(ctx, tx, audit.Event{ActorID: &actor, FacilityID: &facility, Action: "finance.reversal_proposal.execution", ObjectType: "finance_reversal_proposal", ObjectID: proposal.ID, RequestID: in.RequestID, Outcome: "success", OccurredAt: s.now()}); e != nil {
			return e
		}
		result = reversalProposalExecutionResult{ReversalID: rev.ReversalID}
		return nil
	}, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return reversalProposalExecutionResult{}, err
	}
	return result, nil
}

type reversalProposalExecutionView struct {
	ProposalID string    `json:"proposal_id"`
	ReversalID string    `json:"reversal_id"`
	ExecutedBy string    `json:"executed_by"`
	ExecutedAt time.Time `json:"executed_at"`
}

func (s *Service) getReversalProposalExecution(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	id := strings.ToLower(r.PathValue("id"))
	if !finUUID.MatchString(id) {
		failure(w, gorm.ErrRecordNotFound)
		return
	}
	var out *reversalProposalExecutionView
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var proposal ReversalProposal
		if err := tx.Select("id").Where("facility_id=? AND id=?", p.FacilityID, id).Take(&proposal).Error; err != nil {
			return err
		}
		var receipt reversalProposalExecution
		err := tx.Where("facility_id=? AND proposal_id=?", p.FacilityID, id).Take(&receipt).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if err == nil {
			out = &reversalProposalExecutionView{ProposalID: receipt.ProposalID, ReversalID: receipt.ReversalID, ExecutedBy: receipt.ActorID, ExecutedAt: receipt.CreatedAt}
		}
		return proposalAudit(r, tx, p, "execution.read", id)
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"item": out})
}
