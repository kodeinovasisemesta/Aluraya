//go:build aluraya_testfixture

package finance

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/audit"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"strings"
	"time"
)

// The historical T19 fixtures run under a synthetic administrator and a
// disposable migrator database. No direct-write path ships in the API.
type fixtureWriter struct{ *Service }

func fixtureService(db *gorm.DB) *Service {
	s := New(db)
	s.writer = fixtureWriter{s}
	return s
}

type nativePostingActor struct {
	ID, FacilityID, Role string
	Active, MFAEnabled   bool
}

func (s fixtureWriter) authorize(tx *gorm.DB, principal identityapi.Principal, _ string) error {
	if !principal.HasPermission("finance.review") {
		return forbidden("review permission required")
	}
	actorID, facilityID := principal.ID, principal.FacilityID
	var actor nativePostingActor
	err := tx.Table("iam.users").Clauses(clause.Locking{Strength: "SHARE"}).Select("id,facility_id,role,active,(coalesce(mfa_secret, '') <> '') AS mfa_enabled").Where("id=? AND facility_id=? AND active=?", actorID, facilityID, true).Take(&actor).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return forbidden("Petugas tidak aktif atau bukan anggota fasilitas.")
	}
	if err != nil {
		return err
	}
	if actor.Role != principal.Role || !actor.MFAEnabled || !(identityapi.Principal{Role: actor.Role}).HasPermission("finance.review") {
		return forbidden("Petugas tidak berwenang melakukan pencatatan Finance.")
	}
	return nil
}
func (s fixtureWriter) priorPost(tx *gorm.DB, f, a, k string, v *nativePostRequest) error {
	return tx.Where("facility_id=? AND actor_id=? AND request_key=?", f, a, k).Take(v).Error
}
func (s fixtureWriter) post(tx *gorm.DB, p identityapi.Principal, in nativePostingInput, journal Journal, owner GLOwner, hash, entryID, bindingID string) error {
	ctx, facilityID, actorID := tx.Statement.Context, p.FacilityID, p.ID
	var err error
	now := s.now()
	binding := nativePostingBinding{ID: bindingID, FacilityID: facilityID, OwnerID: owner.ID, OwnerVersion: owner.Version, Mode: "native", BindingKind: "native_posting", SourceKind: journal.SourceKind, SourceID: journal.SourceID, CreatedAt: now}
	if err = tx.Create(&binding).Error; err != nil {
		return err
	}
	entry := nativePostingEntry{ID: entryID, FacilityID: facilityID, JournalID: journal.ID, BindingID: bindingID, OwnerID: owner.ID, OwnerVersion: owner.Version, SourceKind: journal.SourceKind, SourceID: journal.SourceID, PeriodID: journal.PeriodID, AccountingDate: journal.AccountingDate, Currency: journal.Currency, TotalDR: journal.TotalDR, TotalCR: journal.TotalCR, Lines: journal.Lines, CreatedAt: now}
	if err = tx.Create(&entry).Error; err != nil {
		return err
	}
	request := nativePostRequest{FacilityID: facilityID, ActorID: actorID, RequestKey: in.RequestKey, PayloadHash: hash, JournalID: journal.ID, EntryID: entryID, CreatedAt: now}
	if err = tx.Create(&request).Error; err != nil {
		return err
	}
	if err = audit.Record(ctx, tx, audit.Event{ActorID: &actorID, FacilityID: &facilityID, Action: "finance.native_ledger.post", ObjectType: "finance_native_ledger", ObjectID: entryID, RequestID: in.RequestID, Outcome: "success", OccurredAt: now}); err != nil {
		return err
	}
	return nil
}
func (s fixtureWriter) reverse(tx *gorm.DB, p identityapi.Principal, in reversalProposalExecutionInput, proposal ReversalProposal, hash string) (string, error) {
	ctx, facility, actor := tx.Statement.Context, p.FacilityID, p.ID
	// A distinct internal key avoids collisions with other reversal commands.
	reversalKey, e := audit.NewID()
	if e != nil {
		return "", e
	}
	rev, e := s.reverseNativeEntryOn(ctx, tx, nativeReversalInput{OriginalEntryID: proposal.EntryID, PeriodID: proposal.PeriodID, AccountingDate: proposal.AccountingDate.Format("2006-01-02"), Reason: proposal.Reason, EvidenceRef: proposal.EvidenceRef, RequestKey: reversalKey, RequestID: in.RequestID})
	if e != nil {
		return "", e
	}
	if rev.Replayed {
		return "", conflict("Kunci internal pembalikan sudah digunakan.")
	}
	receiptID, e := audit.NewID()
	if e != nil {
		return "", e
	}
	receipt := reversalProposalExecution{ID: receiptID, FacilityID: facility, ProposalID: proposal.ID, ProposalVersion: proposal.Version, ReversalID: rev.ReversalID, ActorID: actor, RequestKey: in.RequestKey, NativeRequestKey: reversalKey, PayloadHash: hash, CreatedAt: s.now()}
	if e = tx.Create(&receipt).Error; e != nil {
		return "", e
	}
	if e = audit.Record(ctx, tx, audit.Event{ActorID: &actor, FacilityID: &facility, Action: "finance.reversal_proposal.execution", ObjectType: "finance_reversal_proposal", ObjectID: proposal.ID, RequestID: in.RequestID, Outcome: "success", OccurredAt: s.now()}); e != nil {
		return "", e
	}
	return rev.ReversalID, nil
}
func (s *Service) reverseNativeEntry(ctx context.Context, in nativeReversalInput) (nativeReversalResult, error) {
	return s.reverseNativeEntryOn(ctx, s.db, in)
}

// reverseNativeEntryOn accepts an existing transaction for coordinated work.
// GORM uses a savepoint on an existing transaction; the caller must return any
// error so reversal, request, proposal receipt and audit roll back together.
func (s *Service) reverseNativeEntryOn(ctx context.Context, db *gorm.DB, in nativeReversalInput) (nativeReversalResult, error) {
	var result nativeReversalResult
	principal, ok := identityapi.PrincipalFromContext(ctx)
	if !ok || !principal.MFAEnabled || !principal.MFAAuthenticated || !principal.HasPermission("finance.review") {
		return result, forbidden("Sesi Finance berizin dengan MFA diperlukan.")
	}
	facilityID, actorID := strings.ToLower(principal.FacilityID), strings.ToLower(principal.ID)
	in.OriginalEntryID, in.PeriodID, in.RequestKey = strings.ToLower(in.OriginalEntryID), strings.ToLower(in.PeriodID), strings.ToLower(in.RequestKey)
	in.AccountingDate, in.Reason, in.EvidenceRef, in.RequestID = strings.TrimSpace(in.AccountingDate), strings.TrimSpace(in.Reason), strings.TrimSpace(in.EvidenceRef), strings.TrimSpace(in.RequestID)
	if !finUUID.MatchString(facilityID) || !finUUID.MatchString(actorID) || !finUUID.MatchString(in.OriginalEntryID) || !finUUID.MatchString(in.PeriodID) || !finUUID.MatchString(in.RequestKey) || !journalText(in.Reason, 10, 1000) || !journalText(in.EvidenceRef, 3, 500) || !journalText(in.RequestID, 1, 128) {
		return result, invalid("Perintah pembalikan internal tidak valid.")
	}
	date, err := parseCivilDate(in.AccountingDate)
	if err != nil {
		return result, err
	}
	hash, err := digest(struct {
		OriginalEntryID string `json:"original_entry_id"`
		PeriodID        string `json:"period_id"`
		AccountingDate  string `json:"accounting_date"`
		Reason          string `json:"reason"`
		EvidenceRef     string `json:"evidence_ref"`
	}{in.OriginalEntryID, in.PeriodID, in.AccountingDate, in.Reason, in.EvidenceRef})
	if err != nil {
		return result, err
	}
	err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var actor nativePostingActor
		err := tx.Table("iam.users").Clauses(clause.Locking{Strength: "SHARE"}).Select("id,facility_id,role,active,(coalesce(mfa_secret, '') <> '') AS mfa_enabled").Where("id=? AND facility_id=? AND active=?", actorID, facilityID, true).Take(&actor).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return forbidden("Petugas tidak aktif atau bukan anggota fasilitas.")
		}
		if err != nil {
			return err
		}
		if actor.Role != principal.Role || !actor.MFAEnabled || !(identityapi.Principal{Role: actor.Role}).HasPermission("finance.review") {
			return forbidden("Petugas tidak berwenang melakukan pembalikan Finance.")
		}
		var owner GLOwner
		err = tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=?", facilityID).Take(&owner).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return conflict("Pemilik buku besar belum ditetapkan.")
		}
		if err != nil {
			return err
		}
		var prior nativeReversalRequest
		err = tx.Where("facility_id=? AND actor_id=? AND request_key=?", facilityID, actorID, in.RequestKey).Take(&prior).Error
		if err == nil {
			if prior.PayloadHash != hash || prior.OriginalEntryID != in.OriginalEntryID {
				return conflict("Kunci pembalikan telah digunakan untuk isi lain.")
			}
			var reversal nativeReversal
			if err = tx.Where("facility_id=? AND id=? AND original_entry_id=?", facilityID, prior.ReversalID, in.OriginalEntryID).Take(&reversal).Error; err != nil {
				return err
			}
			if err = audit.Record(ctx, tx, audit.Event{ActorID: &actorID, FacilityID: &facilityID, Action: "finance.native_ledger.reversal.replay", ObjectType: "finance_native_reversal", ObjectID: reversal.ID, RequestID: in.RequestID, Outcome: "success", OccurredAt: s.now()}); err != nil {
				return err
			}
			result = nativeReversalResult{ReversalID: reversal.ID, Replayed: true}
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if owner.Status != "approved" || owner.Mode != "native" {
			return conflict("Pemilik buku besar native belum disetujui.")
		}
		var original nativePostingEntry
		if err = tx.Where("facility_id=? AND id=?", facilityID, in.OriginalEntryID).Take(&original).Error; err != nil {
			return err
		}
		if original.OwnerID != owner.ID || original.OwnerVersion != owner.Version {
			return conflict("Pemilik catatan ledger tidak sesuai.")
		}
		if date.Before(original.AccountingDate) {
			return invalid("Tanggal pembalikan tidak boleh sebelum tanggal catatan asal.")
		}
		var existing int64
		if err = tx.Table("finance.native_ledger_reversals").Where("facility_id=? AND original_entry_id=?", facilityID, original.ID).Count(&existing).Error; err != nil {
			return err
		}
		if existing > 0 {
			return conflict("Catatan ledger sudah memiliki pembalikan.")
		}
		// Lock target period before account rows. The original entry/binding are immutable.
		if _, err = journalPeriod(tx, facilityID, in.PeriodID, date); err != nil {
			return err
		}
		lines, err := swapNativeLines(original.Lines)
		if err != nil {
			return err
		}
		var accounts []Account
		if err = tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id IN (SELECT (x->>'account_id')::uuid FROM jsonb_array_elements(?::jsonb) x)", facilityID, string(original.Lines)).Order("lower(code),id").Find(&accounts).Error; err != nil {
			return err
		}
		var originals []journalLine
		if json.Unmarshal(original.Lines, &originals) != nil {
			return conflict("Baris sumber ledger tidak valid.")
		}
		byID := map[string]Account{}
		for _, a := range accounts {
			byID[a.ID] = a
		}
		for _, line := range originals {
			a, found := byID[line.AccountID]
			if !found || a.Status != "active" {
				return conflict("Akun pembalikan tidak aktif; diperlukan keputusan Finance.")
			}
		}
		id, err := audit.NewID()
		if err != nil {
			return err
		}
		now := s.now()
		reversal := nativeReversal{ID: id, FacilityID: facilityID, OriginalEntryID: original.ID, OwnerID: owner.ID, OwnerVersion: owner.Version, BindingID: original.BindingID, PeriodID: in.PeriodID, AccountingDate: date, Currency: original.Currency, TotalDR: original.TotalCR, TotalCR: original.TotalDR, Lines: lines, Reason: in.Reason, EvidenceRef: in.EvidenceRef, ActorID: actorID, CreatedAt: now}
		if err = tx.Create(&reversal).Error; err != nil {
			return err
		}
		req := nativeReversalRequest{FacilityID: facilityID, ActorID: actorID, RequestKey: in.RequestKey, PayloadHash: hash, OriginalEntryID: original.ID, ReversalID: id, CreatedAt: now}
		if err = tx.Create(&req).Error; err != nil {
			return err
		}
		if err = audit.Record(ctx, tx, audit.Event{ActorID: &actorID, FacilityID: &facilityID, Action: "finance.native_ledger.reversal", ObjectType: "finance_native_reversal", ObjectID: id, RequestID: in.RequestID, Outcome: "success", OccurredAt: now}); err != nil {
			return err
		}
		result = nativeReversalResult{ReversalID: id}
		return nil
	}, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nativeReversalResult{}, err
	}
	return result, nil
}

type nativeReversalInput struct {
	OriginalEntryID, PeriodID, AccountingDate, Reason, EvidenceRef, RequestKey, RequestID string
}
type nativeReversalResult struct {
	ReversalID string
	Replayed   bool
}
type nativeReversalRequest struct {
	FacilityID, ActorID, RequestKey, PayloadHash, OriginalEntryID, ReversalID string
	CreatedAt                                                                 time.Time
}

func (nativeReversalRequest) TableName() string { return "finance.native_reversal_requests" }
