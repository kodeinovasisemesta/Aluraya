package finance

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/audit"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// nativePostingInput is an internal trusted command, not an HTTP request. Any
// future caller must authenticate the principal, enforce the approved posting
// permission and MFA, and must not construct the principal from client input.
// This stage registers no route and grants the runtime no posting privileges.
type nativePostingInput struct {
	JournalID, RequestKey, RequestID string
	ExpectedVersion                  int64
}
type nativePostingResult struct {
	EntryID, BindingID string
	Replayed           bool
}
type nativePostRequest struct {
	FacilityID, ActorID, RequestKey, PayloadHash, JournalID, EntryID string
	CreatedAt                                                        time.Time
}

func (nativePostRequest) TableName() string { return "finance.native_post_requests" }

type nativePostingBinding struct {
	ID, FacilityID, OwnerID                 string
	OwnerVersion                            int64
	Mode, BindingKind, SourceKind, SourceID string
	CreatedAt                               time.Time
}

func (nativePostingBinding) TableName() string { return "finance.gl_owner_bindings" }

type nativePostingEntry struct {
	ID, FacilityID, JournalID, BindingID, OwnerID string
	OwnerVersion                                  int64
	SourceKind, SourceID, PeriodID                string
	AccountingDate                                time.Time `gorm:"type:date"`
	Currency, TotalDR, TotalCR                    string
	Lines                                         json.RawMessage `gorm:"type:jsonb"`
	CreatedAt                                     time.Time
}

func (nativePostingEntry) TableName() string { return "finance.native_ledger_entries" }

type nativePostingActor struct {
	ID, FacilityID, Role string
	Active, MFAEnabled   bool
}

// postNativeJournal owns its READ COMMITTED transaction, so failures cannot be
// committed as a binding without an entry, request key and audit. Domain lock
// order is owner → period → journal → accounts sorted by code; the active actor
// row is share-locked first so revocation cannot race a successful command.
// This is a development foundation, not authorization to activate posting.
func (s *Service) postNativeJournal(ctx context.Context, in nativePostingInput) (nativePostingResult, error) {
	var result nativePostingResult
	principal, ok := identityapi.PrincipalFromContext(ctx)
	if !ok {
		return result, forbidden("Sesi Finance berizin dengan MFA diperlukan.")
	}
	facilityID := strings.ToLower(principal.FacilityID)
	actorID := strings.ToLower(principal.ID)
	in.JournalID = strings.ToLower(in.JournalID)
	in.RequestKey = strings.ToLower(in.RequestKey)
	in.RequestID = strings.TrimSpace(in.RequestID)
	if !finUUID.MatchString(facilityID) || !finUUID.MatchString(actorID) || !finUUID.MatchString(in.JournalID) || !finUUID.MatchString(in.RequestKey) || in.ExpectedVersion < 1 || !journalText(in.RequestID, 1, 128) {
		return result, invalid("Perintah posting internal tidak valid.")
	}
	if !principal.MFAEnabled || !principal.MFAAuthenticated || !principal.HasPermission("finance.review") {
		return result, forbidden("Sesi Finance berizin dengan MFA diperlukan.")
	}
	hash, err := digest(struct {
		JournalID string `json:"journal_id"`
		Version   int64  `json:"version"`
	}{in.JournalID, in.ExpectedVersion})
	if err != nil {
		return result, err
	}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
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
		var owner GLOwner
		err = tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=?", facilityID).Take(&owner).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return conflict("Pemilik buku besar belum ditetapkan.")
		}
		if err != nil {
			return err
		}
		var prior nativePostRequest
		err = tx.Where("facility_id=? AND actor_id=? AND request_key=?", facilityID, actorID, in.RequestKey).Take(&prior).Error
		if err == nil {
			if prior.PayloadHash != hash || prior.JournalID != in.JournalID {
				return conflict("Kunci posting telah digunakan untuk isi lain.")
			}
			var entry nativePostingEntry
			if err = tx.Where("facility_id=? AND id=? AND journal_id=?", facilityID, prior.EntryID, in.JournalID).Take(&entry).Error; err != nil {
				return err
			}
			if err = audit.Record(ctx, tx, audit.Event{ActorID: &actorID, FacilityID: &facilityID, Action: "finance.native_ledger.post.replay", ObjectType: "finance_native_ledger", ObjectID: entry.ID, RequestID: in.RequestID, Outcome: "success", OccurredAt: s.now()}); err != nil {
				return err
			}
			result = nativePostingResult{EntryID: entry.ID, BindingID: entry.BindingID, Replayed: true}
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if owner.Status != "approved" || owner.Mode != "native" {
			return conflict("Pemilik buku besar native belum disetujui.")
		}
		journal, _, err := journalLockForWrite(tx, facilityID, in.JournalID)
		if err != nil {
			return err
		}
		if journal.Status != "approved" || journal.Version != in.ExpectedVersion {
			return conflict("Jurnal belum disetujui atau versinya berubah.")
		}
		var existing int64
		if err = tx.Table("finance.native_ledger_entries").Where("facility_id=? AND (journal_id=? OR (source_kind=? AND source_id=?))", facilityID, journal.ID, journal.SourceKind, journal.SourceID).Count(&existing).Error; err != nil {
			return err
		}
		if existing != 0 {
			return conflict("Jurnal atau sumber telah memiliki catatan buku besar.")
		}
		// Revalidates source snapshot, date/period, balanced source and all current
		// account snapshots under the same transaction and account locks.
		if err = journalValidateCurrent(tx, journal); err != nil {
			return err
		}
		bindingID, err := audit.NewID()
		if err != nil {
			return err
		}
		entryID, err := audit.NewID()
		if err != nil {
			return err
		}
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
		result = nativePostingResult{EntryID: entryID, BindingID: bindingID}
		return nil
	}, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nativePostingResult{}, err
	}
	return result, nil
}
