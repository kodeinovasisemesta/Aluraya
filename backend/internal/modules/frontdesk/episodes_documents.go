package frontdesk

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/files"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// G7: supporting documents of an IGD/inpatient episode (referral letter,
// outside results, coverage papers, consent, identity). The private file store
// uploads and virus-scans the file; this links one clean file to one episode.
// Whoever may read the episode may list and download its documents. Links are
// never deleted, only withdrawn with a reason.

var episodeDocumentKinds = map[string]bool{"referral": true, "external_result": true, "coverage": true, "consent": true, "identity": true, "other": true}

type EpisodeDocument struct {
	ID             string     `json:"id"`
	FacilityID     string     `json:"facility_id"`
	EpisodeID      string     `json:"episode_id"`
	FileID         string     `json:"file_id"`
	Kind           string     `json:"kind"`
	Title          string     `json:"title"`
	Note           string     `json:"note"`
	Status         string     `json:"status"`
	AttachedBy     string     `json:"attached_by"`
	AttachedAt     time.Time  `json:"attached_at"`
	WithdrawnBy    *string    `json:"withdrawn_by"`
	WithdrawnAt    *time.Time `json:"withdrawn_at"`
	WithdrawReason string     `json:"withdraw_reason"`
}

func (EpisodeDocument) TableName() string { return "frontdesk.episode_documents" }

// EpisodeDocumentView adds file facts and display names for the episode page.
type EpisodeDocumentView struct {
	EpisodeDocument
	FileName        string `json:"file_name"`
	MIMEType        string `json:"mime_type"`
	ByteSize        int64  `json:"byte_size"`
	AttachedByName  string `json:"attached_by_name"`
	WithdrawnByName string `json:"withdrawn_by_name"`
	CanWithdraw     bool   `json:"can_withdraw"`
}

type episodeDocumentInput struct {
	FileID string `json:"file_id"`
	Kind   string `json:"kind"`
	Title  string `json:"title"`
	Note   string `json:"note"`
}

func (s *EpisodeService) registerDocumentRoutes(add func(method, path, permission string, h http.HandlerFunc)) {
	add("GET", "/{id}/documents", "episodes.read", s.documentsHTTP)
	add("POST", "/{id}/documents", "files.write", s.attachDocumentHTTP)
	add("GET", "/{id}/documents/{document}/download", "episodes.read", s.downloadDocumentHTTP)
	add("POST", "/{id}/documents/{document}/withdraw", "episodes.read", s.withdrawDocumentHTTP)
}

// documentsOpen: documents may be added or withdrawn until the episode is
// cancelled or administratively completed.
func documentsOpen(v Episode) error {
	if v.Status == "cancelled" || v.AdministrativeStatus != "registered" {
		return fdConflict("Episode sudah dibatalkan atau selesai administrasi; dokumen tidak dapat diubah.")
	}
	return nil
}

func canWithdrawDocument(p identityapi.Principal, d EpisodeDocument) bool {
	return d.Status == "active" && (d.AttachedBy == p.ID || p.HasPermission("episodes.review"))
}

func (s *EpisodeService) documents(ctx context.Context, p identityapi.Principal, id string) ([]EpisodeDocumentView, error) {
	items := []EpisodeDocumentView{}
	e := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := s.configured(); e != nil {
			return e
		}
		v, e := s.readableCtx(ctx, tx, p, id)
		if e != nil {
			return e
		}
		e = tx.Table("frontdesk.episode_documents AS d").
			Select("d.*, f.original_name AS file_name, f.mime_type, f.byte_size, a.name AS attached_by_name, COALESCE(w.name,'') AS withdrawn_by_name").
			Joins("JOIN private_files.files f ON f.id=d.file_id").
			Joins("JOIN iam.users a ON a.id=d.attached_by").
			Joins("LEFT JOIN iam.users w ON w.id=d.withdrawn_by").
			Where("d.facility_id=? AND d.episode_id=?", p.FacilityID, v.ID).
			Order("d.attached_at DESC, d.id").Limit(200).Scan(&items).Error
		if e != nil {
			return e
		}
		open := documentsOpen(v) == nil
		for i := range items {
			items[i].CanWithdraw = open && canWithdrawDocument(p, items[i].EpisodeDocument)
		}
		return audit.Record(ctx, tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID, Action: "frontdesk.episode.documents_read", ObjectType: "frontdesk_episode", ObjectID: v.ID, Outcome: "allowed"})
	})
	return items, e
}

func (s *EpisodeService) attachDocument(ctx context.Context, p identityapi.Principal, id string, in episodeDocumentInput, request string) (EpisodeDocument, error) {
	var d EpisodeDocument
	in.Kind, in.Title, in.Note = strings.TrimSpace(in.Kind), strings.TrimSpace(in.Title), strings.TrimSpace(in.Note)
	in.FileID = strings.ToLower(strings.TrimSpace(in.FileID))
	if !fdUUID.MatchString(in.FileID) || !episodeDocumentKinds[in.Kind] || !fdText(in.Title, 3, 120) || len(in.Note) > 500 {
		return d, fdInvalid("Berkas, jenis dokumen dan judul (3–120 karakter) wajib diisi; catatan maksimal 500 karakter.")
	}
	e := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := s.configured(); e != nil {
			return e
		}
		if e := EpisodeLockFacility(ctx, tx, p.FacilityID); e != nil {
			return e
		}
		v, e := s.readableCtx(ctx, tx, p, id)
		if e != nil {
			return e
		}
		if e := documentsOpen(v); e != nil {
			return e
		}
		file, e := files.Lookup(ctx, tx, p.FacilityID, in.FileID)
		if errors.Is(e, gorm.ErrRecordNotFound) || (e == nil && file.OwnerID != p.ID) {
			return fdInvalid("Berkas tidak ditemukan atau bukan unggahan Anda.")
		}
		if e != nil {
			return e
		}
		if file.Status != "clean" {
			return fdConflict("Berkas belum lolos pemindaian virus; unggah ulang.")
		}
		var existing EpisodeDocument
		e = tx.Where("file_id=?", file.ID).Take(&existing).Error
		if e == nil {
			// Re-sending the same link returns it; a file belongs to one episode only.
			if existing.EpisodeID == v.ID && existing.Kind == in.Kind && existing.Title == in.Title && existing.Note == in.Note {
				d = existing
				return nil
			}
			return fdConflict("Berkas ini sudah ditautkan ke dokumen lain.")
		}
		if !errors.Is(e, gorm.ErrRecordNotFound) {
			return e
		}
		d = EpisodeDocument{ID: wfID(), FacilityID: p.FacilityID, EpisodeID: v.ID, FileID: file.ID, Kind: in.Kind, Title: in.Title, Note: in.Note, Status: "active", AttachedBy: p.ID, AttachedAt: s.now()}
		if e := tx.Create(&d).Error; e != nil {
			return e
		}
		return audit.Record(ctx, tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID, Action: "frontdesk.episode.document_attached", ObjectType: "frontdesk_episode_document", ObjectID: d.ID, Outcome: "success", RequestID: request})
	})
	return d, e
}

func (s *EpisodeService) withdrawDocument(ctx context.Context, p identityapi.Principal, id, document, reason, request string) (EpisodeDocument, error) {
	var d EpisodeDocument
	reason = strings.TrimSpace(reason)
	if !fdUUID.MatchString(document) || !fdText(reason, 10, 500) {
		return d, fdInvalid("Alasan penarikan dokumen wajib 10–500 karakter.")
	}
	e := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := s.configured(); e != nil {
			return e
		}
		if e := EpisodeLockFacility(ctx, tx, p.FacilityID); e != nil {
			return e
		}
		v, e := s.readableCtx(ctx, tx, p, id)
		if e != nil {
			return e
		}
		if e := documentsOpen(v); e != nil {
			return e
		}
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND episode_id=? AND id=?", p.FacilityID, v.ID, strings.ToLower(document)).Take(&d).Error; e != nil {
			return e
		}
		if d.Status != "active" {
			return fdConflict("Dokumen sudah ditarik.")
		}
		if !canWithdrawDocument(p, d) {
			return fdForbidden("Hanya pengunggah atau peninjau episode yang dapat menarik dokumen.")
		}
		now := s.now()
		d.Status, d.WithdrawnBy, d.WithdrawnAt, d.WithdrawReason = "withdrawn", &p.ID, &now, reason
		if e := tx.Model(&EpisodeDocument{}).Where("id=? AND status='active'", d.ID).Updates(map[string]any{"status": d.Status, "withdrawn_by": p.ID, "withdrawn_at": now, "withdraw_reason": reason}).Error; e != nil {
			return e
		}
		return audit.Record(ctx, tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID, Action: "frontdesk.episode.document_withdrawn", ObjectType: "frontdesk_episode_document", ObjectID: d.ID, Outcome: "success", RequestID: request})
	})
	return d, e
}

// documentFile authorizes a download: the caller reads the episode and the
// link is active. It returns the private file to stream.
func (s *EpisodeService) documentFile(ctx context.Context, p identityapi.Principal, id, document string) (string, error) {
	var d EpisodeDocument
	e := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := s.configured(); e != nil {
			return e
		}
		if s.ports.ServeFile == nil {
			return fdConflict("Penyimpanan berkas belum tersedia.")
		}
		v, e := s.readableCtx(ctx, tx, p, id)
		if e != nil {
			return e
		}
		if !fdUUID.MatchString(document) {
			return gorm.ErrRecordNotFound
		}
		return tx.Where("facility_id=? AND episode_id=? AND id=? AND status='active'", p.FacilityID, v.ID, strings.ToLower(document)).Take(&d).Error
	})
	return d.FileID, e
}

func (s *EpisodeService) documentsHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	items, e := s.documents(r.Context(), p, r.PathValue("id"))
	if e != nil {
		fdFailure(w, e)
		return
	}
	fdRespond(w, 200, map[string]any{"items": items})
}

func (s *EpisodeService) attachDocumentHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	var in episodeDocumentInput
	if !fdDecode(w, r, &in) {
		return
	}
	d, e := s.attachDocument(r.Context(), p, r.PathValue("id"), in, requestID(r))
	if e != nil {
		fdFailure(w, e)
		return
	}
	fdRespond(w, 201, d)
}

func (s *EpisodeService) withdrawDocumentHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if !fdDecode(w, r, &in) {
		return
	}
	d, e := s.withdrawDocument(r.Context(), p, r.PathValue("id"), r.PathValue("document"), in.Reason, requestID(r))
	if e != nil {
		fdFailure(w, e)
		return
	}
	fdRespond(w, 200, d)
}

func (s *EpisodeService) downloadDocumentHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	file, e := s.documentFile(r.Context(), p, r.PathValue("id"), r.PathValue("document"))
	if e != nil {
		fdFailure(w, e)
		return
	}
	s.ports.ServeFile(w, r, p.ID, p.FacilityID, file)
}
