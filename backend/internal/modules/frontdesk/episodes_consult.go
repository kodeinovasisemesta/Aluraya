package frontdesk

import (
	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/outbox"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"gorm.io/gorm"
)

// F3. Konsultasi, rawat bersama dan alih DPJP.
//
// consult  : DPJP bertanya, dokter tujuan menjawab sekali. Selama belum dijawab
//            dokter tujuan boleh membaca RME episode (tanpa menulis).
// co_care  : dokter tujuan menerima rawat bersama; sampai diakhiri ia boleh
//            membaca RME dan menulis catatan dokter (SOAP/visite) sendiri.
// transfer : alih DPJP rawat inap. Saat dokter tujuan menerima, episode
//            berpindah DPJP lewat riwayat episode yang sama dengan G5.

type EpisodeConsultation struct {
	ID           string          `json:"id"`
	FacilityID   string          `json:"-"`
	EpisodeID    string          `json:"episode_id"`
	Kind         string          `json:"kind"`
	RequestedBy  string          `json:"requested_by"`
	FromStaffID  string          `json:"from_staff_id"`
	FromSnapshot json.RawMessage `json:"from_snapshot" gorm:"type:jsonb"`
	ToStaffID    string          `json:"to_staff_id"`
	ToUserID     string          `json:"to_user_id"`
	ToSnapshot   json.RawMessage `json:"to_snapshot" gorm:"type:jsonb"`
	Question     string          `json:"question"`
	Status       string          `json:"status"`
	Answer       string          `json:"answer"`
	RespondedBy  *string         `json:"responded_by"`
	RespondedAt  *time.Time      `json:"responded_at"`
	ClosedBy     *string         `json:"closed_by"`
	ClosedAt     *time.Time      `json:"closed_at"`
	CloseReason  string          `json:"close_reason"`
	Version      int64           `json:"version"`
	RequestedAt  time.Time       `json:"requested_at"`
}

func (EpisodeConsultation) TableName() string { return "frontdesk.episode_consultations" }

var consultKinds = map[string]string{"consult": "Konsultasi", "co_care": "Rawat bersama", "transfer": "Alih DPJP"}

// DPJPPeriod is one span of responsible-doctor time, from the episode history.
type DPJPPeriod struct {
	StaffID  string          `json:"staff_id"`
	UserID   string          `json:"user_id"`
	Snapshot json.RawMessage `json:"snapshot"`
	From     time.Time       `json:"from"`
	To       *time.Time      `json:"to"`
	Action   string          `json:"action"`
}

func (s *EpisodeService) registerConsultRoutes(add func(method, path, permission string, h http.HandlerFunc)) {
	add("GET", "/{id}/consultations", "episodes.clinical", s.consultationsHTTP)
	add("GET", "/{id}/consultation-candidates", "episodes.clinical", s.consultCandidatesHTTP)
	add("POST", "/{id}/consultations", "episodes.clinical", s.requestConsultHTTP)
	add("GET", "/consultation-inbox", "episodes.clinical", s.consultInboxHTTP)
	add("POST", "/consultations/{cid}/respond", "episodes.clinical", s.respondConsultHTTP)
	add("POST", "/consultations/{cid}/close", "episodes.clinical", s.closeConsultHTTP)
}

func consultOpen(v Episode) error {
	if v.Status != "active" && v.Status != "waiting" || v.ClinicalOutcome != "pending" {
		return fdConflict("Konsultasi hanya dapat diajukan atau dijawab pada episode yang masih berjalan dan belum memiliki hasil akhir.")
	}
	return nil
}

// careTeamRole reports the access a doctor other than the DPJP has through an
// open consultation: "consultant" (read while unanswered) or "co_care".
func (s *EpisodeService) careTeamRole(ctx context.Context, tx *gorm.DB, facility, episode, user string) (EpisodeConsultation, string) {
	var c EpisodeConsultation
	e := tx.WithContext(ctx).Where("facility_id=? AND episode_id=? AND to_user_id=? AND ((kind IN('consult','transfer') AND status='requested') OR (kind='co_care' AND status IN('requested','accepted')))", facility, episode, user).
		Order("CASE WHEN status='accepted' THEN 0 ELSE 1 END, requested_at DESC").Take(&c).Error
	if e != nil {
		return c, ""
	}
	if c.Kind == "co_care" && c.Status == "accepted" {
		return c, "co_care"
	}
	return c, "consultant"
}

// CareTeamMember is the EMR port (F3): it re-checks the episode, the open
// consultation and that the account still belongs to that active doctor.
func (s *EpisodeService) CareTeamMember(ctx context.Context, tx *gorm.DB, facility, encounter, user string) (frontdeskapi.CareTeamMember, error) {
	var empty frontdeskapi.CareTeamMember
	v, e := s.episode(ctx, tx, facility, encounter, false)
	if e != nil {
		return empty, e
	}
	c, role := s.careTeamRole(ctx, tx, facility, v.ID, user)
	if role == "" || consultOpen(v) != nil && role != "co_care" {
		return empty, fdForbidden("Tidak ada konsultasi atau rawat bersama aktif untuk dokter ini.")
	}
	if s.ports.DoctorStaffForUser == nil {
		return empty, fdConflict("Kontrak data dokter belum dikonfigurasi.")
	}
	if staff, e := s.ports.DoctorStaffForUser(ctx, tx, facility, user); e != nil || !strings.EqualFold(staff, c.ToStaffID) {
		return empty, fdForbidden("Akun ini tidak lagi tertaut ke dokter tujuan konsultasi.")
	}
	return frontdeskapi.CareTeamMember{ConsultationID: c.ID, StaffID: c.ToStaffID, Role: role, Snapshot: c.ToSnapshot}, nil
}

func (s *EpisodeService) consultation(ctx context.Context, tx *gorm.DB, facility, id string) (EpisodeConsultation, error) {
	var c EpisodeConsultation
	if !fdUUID.MatchString(id) {
		return c, fdInvalid("ID konsultasi wajib UUID.")
	}
	e := tx.WithContext(ctx).Where("facility_id=? AND id=?", facility, strings.ToLower(id)).Take(&c).Error
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return c, gorm.ErrRecordNotFound
	}
	return c, e
}

func (s *EpisodeService) consultEvent(ctx context.Context, tx *gorm.DB, p identityapi.Principal, c EpisodeConsultation, action, request string) error {
	if e := audit.Record(ctx, tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID, Action: "frontdesk.consultation." + action, ObjectType: "frontdesk_episode_consultation", ObjectID: c.ID, Outcome: "success", RequestID: request}); e != nil {
		return e
	}
	payload := map[string]any{"consultation_id": c.ID, "episode_id": c.EpisodeID, "kind": c.Kind, "status": c.Status, "to_user_id": c.ToUserID, "version": c.Version}
	_, e := outbox.Enqueue(ctx, tx, outbox.Input{FacilityID: c.FacilityID, Kind: "frontdesk.consultation." + action + ".v1", SourceKey: c.ID + ":" + action + ":" + stringVersion(c.Version), Payload: epJSON(payload)})
	return e
}

type consultRequest struct {
	EpisodeAction
	Kind          string `json:"kind"`
	DoctorStaffID string `json:"doctor_staff_id"`
	Question      string `json:"question"`
}

func (s *EpisodeService) requestConsultHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	var in consultRequest
	if !fdDecode(w, r, &in) {
		return
	}
	epNormalize(&in.EpisodeAction)
	in.DoctorStaffID, in.Question = strings.ToLower(strings.TrimSpace(in.DoctorStaffID)), strings.TrimSpace(in.Question)
	data, replay, e := s.RequestConsultation(r.Context(), p, strings.ToLower(r.PathValue("id")), in, requestID(r))
	s.answer(w, data, replay, e)
}

// RequestConsultation: only the current DPJP asks. Version is the episode version.
func (s *EpisodeService) RequestConsultation(ctx context.Context, p identityapi.Principal, id string, in consultRequest, request string) (json.RawMessage, bool, error) {
	if _, ok := consultKinds[in.Kind]; !ok || !fdUUID.MatchString(in.DoctorStaffID) || !fdText(in.Question, 10, 2000) {
		return nil, false, fdInvalid("Pilih jenis permintaan dan dokter tujuan, lalu tulis pertanyaan atau alasan 10–2000 karakter.")
	}
	validate := func(tx *gorm.DB) error {
		v, e := s.episode(ctx, tx, p.FacilityID, id, false)
		if e != nil {
			return e
		}
		if e = s.doctor(ctx, tx, p, v); e != nil {
			return e
		}
		_, e = s.patient(ctx, tx, p.FacilityID, v.OriginalPatientID, in.EpisodePatientContext)
		return e
	}
	return s.operation(ctx, p, "episode."+id+".consultation", in.EpisodeAction, in, true, validate, func(tx *gorm.DB) (any, error) {
		v, e := s.episode(ctx, tx, p.FacilityID, id, true)
		if e != nil {
			return nil, e
		}
		if e = fdVersion(v.Version, in.Version); e != nil {
			return nil, e
		}
		if e = consultOpen(v); e != nil {
			return nil, e
		}
		if in.Kind == "transfer" && v.Kind != "inpatient" {
			return nil, fdConflict("Alih DPJP di sini hanya untuk rawat inap. Pada IGD gunakan ambil alih atau serahkan pasien.")
		}
		if strings.EqualFold(in.DoctorStaffID, v.DoctorStaffID) {
			return nil, fdConflict("Dokter tujuan adalah DPJP episode ini.")
		}
		var target DoctorRef
		if in.Kind == "transfer" {
			target, e = s.eligibleDoctor(ctx, tx, p.FacilityID, in.DoctorStaffID, v)
		} else {
			target, e = s.doctorAccount(ctx, tx, p.FacilityID, in.DoctorStaffID)
		}
		if e != nil {
			return nil, e
		}
		var open int64
		if e = tx.Model(&EpisodeConsultation{}).Where("facility_id=? AND episode_id=? AND kind=? AND to_staff_id=? AND status IN('requested','accepted')", p.FacilityID, v.ID, in.Kind, target.ID).Count(&open).Error; e != nil {
			return nil, e
		}
		if open > 0 {
			return nil, fdConflict("Masih ada permintaan " + strings.ToLower(consultKinds[in.Kind]) + " yang terbuka ke dokter ini.")
		}
		if in.Kind == "transfer" {
			if e = tx.Model(&EpisodeConsultation{}).Where("facility_id=? AND episode_id=? AND kind='transfer' AND status='requested'", p.FacilityID, v.ID).Count(&open).Error; e != nil {
				return nil, e
			}
			if open > 0 {
				return nil, fdConflict("Masih ada permintaan alih DPJP lain yang belum dijawab. Batalkan dulu sebelum mengajukan yang baru.")
			}
		}
		c := EpisodeConsultation{ID: wfID(), FacilityID: p.FacilityID, EpisodeID: v.ID, Kind: in.Kind, RequestedBy: p.ID, FromStaffID: v.DoctorStaffID, FromSnapshot: snapshotObject(v.DoctorSnapshot),
			ToStaffID: target.ID, ToUserID: target.UserID, ToSnapshot: snapshotObject(target.Snapshot), Question: in.Question, Status: "requested", Version: 1, RequestedAt: s.now()}
		if e = tx.Create(&c).Error; e != nil {
			return nil, e
		}
		if e = s.consultEvent(ctx, tx, p, c, "requested", request); e != nil {
			return nil, e
		}
		return map[string]any{"item": c}, nil
	})
}

func snapshotObject(v json.RawMessage) json.RawMessage {
	if len(v) == 0 || v[0] != '{' {
		return json.RawMessage(`{}`)
	}
	return v
}

func (s *EpisodeService) doctorAccount(ctx context.Context, tx *gorm.DB, facility, staffID string) (DoctorRef, error) {
	if s.ports.LookupDoctorAccount == nil {
		return DoctorRef{}, fdConflict("Kontrak data dokter belum dikonfigurasi.")
	}
	d, e := s.ports.LookupDoctorAccount(ctx, tx, facility, staffID)
	if e != nil || !fdUUID.MatchString(d.UserID) {
		return d, fdConflict("Dokter tujuan tidak aktif atau belum memiliki akun.")
	}
	return d, nil
}

type consultResponse struct {
	EpisodeAction
	Decision string `json:"decision"`
	Answer   string `json:"answer"`
}

func (s *EpisodeService) respondConsultHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	var in consultResponse
	if !fdDecode(w, r, &in) {
		return
	}
	epNormalize(&in.EpisodeAction)
	in.Answer = strings.TrimSpace(in.Answer)
	data, replay, e := s.RespondConsultation(r.Context(), p, strings.ToLower(r.PathValue("cid")), in, requestID(r))
	s.answer(w, data, replay, e)
}

// RespondConsultation: only the target doctor answers, accepts or declines.
// Version is the consultation version. Accepting a transfer moves the DPJP.
func (s *EpisodeService) RespondConsultation(ctx context.Context, p identityapi.Principal, id string, in consultResponse, request string) (json.RawMessage, bool, error) {
	validate := func(tx *gorm.DB) error {
		c, e := s.consultation(ctx, tx, p.FacilityID, id)
		if e != nil {
			return e
		}
		if c.ToUserID != p.ID {
			return fdForbidden("Hanya dokter tujuan yang dapat menjawab permintaan ini.")
		}
		v, e := s.episode(ctx, tx, p.FacilityID, c.EpisodeID, false)
		if e != nil {
			return e
		}
		_, e = s.patient(ctx, tx, p.FacilityID, v.OriginalPatientID, in.EpisodePatientContext)
		return e
	}
	return s.operation(ctx, p, "consultation."+id+".respond", in.EpisodeAction, in, true, validate, func(tx *gorm.DB) (any, error) {
		c, e := s.consultation(ctx, tx, p.FacilityID, id)
		if e != nil {
			return nil, e
		}
		if e = fdVersion(c.Version, in.Version); e != nil {
			return nil, e
		}
		if c.Status != "requested" {
			return nil, fdConflict("Permintaan ini sudah dijawab atau ditutup.")
		}
		v, e := s.episode(ctx, tx, p.FacilityID, c.EpisodeID, true)
		if e != nil {
			return nil, e
		}
		if e = consultOpen(v); e != nil {
			return nil, e
		}
		if staff, e := s.ports.DoctorStaffForUser(ctx, tx, p.FacilityID, p.ID); s.ports.DoctorStaffForUser == nil || e != nil || !strings.EqualFold(staff, c.ToStaffID) {
			return nil, fdForbidden("Akun ini tidak lagi tertaut ke dokter tujuan.")
		}
		status := ""
		switch {
		case in.Decision == "answer" && c.Kind == "consult":
			if !fdText(in.Answer, 10, 4000) {
				return nil, fdInvalid("Jawaban konsultasi wajib 10–4000 karakter.")
			}
			status = "answered"
		case in.Decision == "accept" && c.Kind != "consult":
			status = "accepted"
		case in.Decision == "decline":
			if !fdText(in.Answer, 10, 4000) {
				return nil, fdInvalid("Tulis alasan menolak 10–4000 karakter.")
			}
			status = "declined"
		default:
			return nil, fdInvalid("Pilihan jawaban tidak sesuai jenis permintaan.")
		}
		var episode *Episode
		if status == "accepted" && c.Kind == "transfer" {
			if v.Kind != "inpatient" || !strings.EqualFold(v.DoctorStaffID, c.FromStaffID) {
				return nil, fdConflict("DPJP episode sudah berubah sejak permintaan dibuat. Minta DPJP saat ini mengajukan ulang.")
			}
			doctor, e := s.eligibleDoctor(ctx, tx, p.FacilityID, c.ToStaffID, v)
			if e != nil {
				return nil, e
			}
			if doctor.UserID != p.ID {
				return nil, fdForbidden("Data dokter tidak tertaut ke akun ini.")
			}
			e = s.save(ctx, tx, p, &v, map[string]any{"doctor_staff_id": doctor.ID, "doctor_user_id": doctor.UserID, "doctor_snapshot": epJSON(doctor)}, "doctor_transferred", c.Question, "consultation:"+c.ID, request)
			if e != nil {
				return nil, e
			}
			episode = &v
		}
		now := s.now()
		r := tx.Model(&EpisodeConsultation{}).Where("facility_id=? AND id=? AND version=?", p.FacilityID, c.ID, c.Version).
			Updates(map[string]any{"status": status, "answer": in.Answer, "responded_by": p.ID, "responded_at": now, "version": c.Version + 1})
		if r.Error != nil {
			return nil, r.Error
		}
		if r.RowsAffected != 1 {
			return nil, fdConflict("Versi konsultasi telah berubah.")
		}
		if e = tx.Where("facility_id=? AND id=?", p.FacilityID, c.ID).Take(&c).Error; e != nil {
			return nil, e
		}
		if e = s.consultEvent(ctx, tx, p, c, status, request); e != nil {
			return nil, e
		}
		return map[string]any{"item": c, "episode": episode}, nil
	})
}

type consultClose struct {
	EpisodeAction
}

func (s *EpisodeService) closeConsultHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	var in consultClose
	if !fdDecode(w, r, &in) {
		return
	}
	epNormalize(&in.EpisodeAction)
	data, replay, e := s.CloseConsultation(r.Context(), p, strings.ToLower(r.PathValue("cid")), in.EpisodeAction, requestID(r))
	s.answer(w, data, replay, e)
}

// CloseConsultation cancels an unanswered request (DPJP or requester) or ends
// an accepted co-care (DPJP or the co-care doctor). Reason is the close reason.
func (s *EpisodeService) CloseConsultation(ctx context.Context, p identityapi.Principal, id string, in EpisodeAction, request string) (json.RawMessage, bool, error) {
	allowed := func(tx *gorm.DB, c EpisodeConsultation, v Episode) error {
		if p.Role == "admin" || c.RequestedBy == p.ID && c.Status == "requested" || c.Status == "accepted" && c.ToUserID == p.ID {
			return nil
		}
		return s.doctor(ctx, tx, p, v)
	}
	validate := func(tx *gorm.DB) error {
		c, e := s.consultation(ctx, tx, p.FacilityID, id)
		if e != nil {
			return e
		}
		v, e := s.episode(ctx, tx, p.FacilityID, c.EpisodeID, false)
		if e != nil {
			return e
		}
		if e = allowed(tx, c, v); e != nil {
			return e
		}
		_, e = s.patient(ctx, tx, p.FacilityID, v.OriginalPatientID, in.EpisodePatientContext)
		return e
	}
	return s.operation(ctx, p, "consultation."+id+".close", in, in, true, validate, func(tx *gorm.DB) (any, error) {
		c, e := s.consultation(ctx, tx, p.FacilityID, id)
		if e != nil {
			return nil, e
		}
		if e = fdVersion(c.Version, in.Version); e != nil {
			return nil, e
		}
		status := ""
		switch {
		case c.Status == "requested":
			status = "cancelled"
		case c.Status == "accepted" && c.Kind == "co_care":
			status = "ended"
		default:
			return nil, fdConflict("Permintaan ini sudah selesai dan tidak dapat ditutup lagi.")
		}
		now := s.now()
		r := tx.Model(&EpisodeConsultation{}).Where("facility_id=? AND id=? AND version=?", p.FacilityID, c.ID, c.Version).
			Updates(map[string]any{"status": status, "closed_by": p.ID, "closed_at": now, "close_reason": in.Reason, "version": c.Version + 1})
		if r.Error != nil {
			return nil, r.Error
		}
		if r.RowsAffected != 1 {
			return nil, fdConflict("Versi konsultasi telah berubah.")
		}
		if e = tx.Where("facility_id=? AND id=?", p.FacilityID, c.ID).Take(&c).Error; e != nil {
			return nil, e
		}
		if e = s.consultEvent(ctx, tx, p, c, status, request); e != nil {
			return nil, e
		}
		return map[string]any{"item": c}, nil
	})
}

// consultationsHTTP: the DPJP, an administrator or a care-team doctor sees the
// requests of the episode and the DPJP periods (for claims and audit).
func (s *EpisodeService) consultationsHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	var result map[string]any
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if e := s.configured(); e != nil {
			return e
		}
		v, e := s.episode(r.Context(), tx, p.FacilityID, strings.ToLower(r.PathValue("id")), false)
		if e != nil {
			return e
		}
		role := "dpjp"
		if p.Role == "admin" {
			role = "admin"
		} else if e = s.actor(r.Context(), tx, p, true); e != nil {
			return e
		} else if s.doctor(r.Context(), tx, p, v) != nil {
			if _, e = s.CareTeamMember(r.Context(), tx, p.FacilityID, v.ID, p.ID); e != nil {
				return fdForbidden("Hanya DPJP atau dokter yang diminta konsultasi dapat melihat daftar ini.")
			}
			role = "team"
		}
		items := []EpisodeConsultation{}
		if e = tx.Where("facility_id=? AND episode_id=?", p.FacilityID, v.ID).Order("requested_at DESC").Limit(100).Find(&items).Error; e != nil {
			return e
		}
		periods, e := s.DPJPPeriods(r.Context(), tx, p.FacilityID, v.ID)
		if e != nil {
			return e
		}
		result = map[string]any{"items": items, "dpjp": periods, "role": role, "episode": map[string]any{"id": v.ID, "kind": v.Kind, "version": v.Version, "doctor_staff_id": v.DoctorStaffID, "open": consultOpen(v) == nil}}
		return nil
	})
	if e != nil {
		fdFailure(w, e)
		return
	}
	fdRespond(w, 200, result)
}

// DPJPPeriods derives the responsible-doctor spans from the append-only
// episode history: a new span starts whenever the doctor changes.
func (s *EpisodeService) DPJPPeriods(ctx context.Context, tx *gorm.DB, facility, episode string) ([]DPJPPeriod, error) {
	var rows []EpisodeHistory
	if e := tx.WithContext(ctx).Where("facility_id=? AND episode_id=?", facility, episode).Order("version").Find(&rows).Error; e != nil {
		return nil, e
	}
	periods := []DPJPPeriod{}
	for _, row := range rows {
		var snap struct {
			DoctorStaffID  string          `json:"doctor_staff_id"`
			DoctorUserID   string          `json:"doctor_user_id"`
			DoctorSnapshot json.RawMessage `json:"doctor_snapshot"`
			PhysicalExited *time.Time      `json:"physical_exited_at"`
		}
		if json.Unmarshal(row.Snapshot, &snap) != nil || snap.DoctorStaffID == "" {
			continue
		}
		if n := len(periods); n == 0 || !strings.EqualFold(periods[n-1].StaffID, snap.DoctorStaffID) {
			if n > 0 {
				at := row.OccurredAt
				periods[n-1].To = &at
			}
			periods = append(periods, DPJPPeriod{StaffID: snap.DoctorStaffID, UserID: snap.DoctorUserID, Snapshot: snapshotObject(snap.DoctorSnapshot), From: row.OccurredAt, Action: row.Action})
		}
		if snap.PhysicalExited != nil && len(periods) > 0 {
			at := *snap.PhysicalExited
			periods[len(periods)-1].To = &at
		}
	}
	return periods, nil
}

// consultInboxHTTP lists requests waiting for the signed-in doctor and the
// co-care episodes they currently share.
func (s *EpisodeService) consultInboxHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	type row struct {
		EpisodeConsultation
		PatientSnapshot json.RawMessage `json:"patient_snapshot" gorm:"type:jsonb"`
		EpisodeKind     string          `json:"episode_kind"`
		EpisodeVersion  int64           `json:"episode_version"`
		PatientID       string          `json:"patient_id"`
	}
	items := []row{}
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if e := s.actor(r.Context(), tx, p, true); e != nil {
			return e
		}
		return tx.Table("frontdesk.episode_consultations c").Select("c.*, e.patient_snapshot, e.kind AS episode_kind, e.version AS episode_version, e.original_patient_id AS patient_id").
			Joins("JOIN frontdesk.episodes e ON e.id=c.episode_id AND e.facility_id=c.facility_id").
			Where("c.facility_id=? AND c.to_user_id=? AND (c.status='requested' OR c.kind='co_care' AND c.status='accepted') AND e.status IN('waiting','active')", p.FacilityID, p.ID).
			Order("c.requested_at").Limit(100).Scan(&items).Error
	})
	if e != nil {
		fdFailure(w, e)
		return
	}
	fdRespond(w, 200, map[string]any{"items": items})
}

// consultCandidatesHTTP lists active doctors with an account (consult and
// co-care) or those eligible for the unit and action (transfer).
func (s *EpisodeService) consultCandidatesHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	kind := r.URL.Query().Get("kind")
	items := []doctorCandidate{}
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if e := s.configured(); e != nil {
			return e
		}
		if _, ok := consultKinds[kind]; !ok {
			return fdInvalid("Jenis permintaan tidak dikenal.")
		}
		v, e := s.episode(r.Context(), tx, p.FacilityID, strings.ToLower(r.PathValue("id")), false)
		if e != nil {
			return e
		}
		if e = s.doctor(r.Context(), tx, p, v); e != nil {
			return e
		}
		rows, e := s.ports.ListReferences(r.Context(), tx, p.FacilityID, "doctor", 100, 0)
		if e != nil {
			return e
		}
		for _, raw := range rows {
			var c doctorCandidate
			if json.Unmarshal(raw, &c) != nil || strings.EqualFold(c.ID, v.DoctorStaffID) {
				continue
			}
			if kind == "transfer" {
				if _, e := s.eligibleDoctor(r.Context(), tx, p.FacilityID, c.ID, v); e != nil {
					continue
				}
			}
			items = append(items, c)
		}
		return nil
	})
	if e != nil {
		fdFailure(w, e)
		return
	}
	fdRespond(w, 200, map[string]any{"items": items})
}
