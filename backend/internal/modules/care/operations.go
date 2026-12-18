package care

import (
	careapi "aluraya/backend/internal/modules/care/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"context"
	"encoding/json"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"strings"
	"time"
)

func (s *Service) CreateAssignment(ctx context.Context, p identityapi.Principal, in AssignmentInput) (json.RawMessage, bool, error) {
	return s.operation(ctx, p, "assignment.create", "", in.Action, in, func(tx *gorm.DB, _ careapi.Context) (any, error) {
		if !validID(in.UserID) || !validID(in.StaffID) || !validID(in.UnitID) || !text(in.ActionCode, 1, 100) || in.ShiftStart.IsZero() || !in.ShiftEnd.After(in.ShiftStart) || in.ShiftEnd.Sub(in.ShiftStart) > 36*time.Hour || !in.ShiftEnd.After(s.now()) {
			return nil, invalid("Penugasan memerlukan sumber UUID, action serta shift aktif/terjadwal maksimal36jam.")
		}
		proof, e := s.ports.AuthorizeNurse(ctx, tx, p.FacilityID, in.UserID, in.StaffID, in.UnitID, in.ActionCode, s.now())
		if e != nil {
			return nil, forbidden("Binding akun atau kewenangan perawat/bidan tujuan tidak sah.")
		}
		v := Assignment{ID: newID(), FacilityID: p.FacilityID, UserID: strings.ToLower(in.UserID), StaffID: strings.ToLower(in.StaffID), UnitID: strings.ToLower(in.UnitID), ActionCode: in.ActionCode, ShiftStart: in.ShiftStart.UTC(), ShiftEnd: in.ShiftEnd.UTC(), Status: "active", Version: 1, QualificationSnapshot: proof, CreatedBy: p.ID, CreatedAt: s.now(), UpdatedBy: p.ID, UpdatedAt: s.now()}
		if e := tx.Create(&v).Error; e != nil {
			return nil, e
		}
		if e := s.record(ctx, tx, p, "assignment", v.ID, "assignment_created", v.Version, v, in.Action, ""); e != nil {
			return nil, e
		}
		return map[string]any{"item": v}, nil
	})
}
func (s *Service) RevokeAssignment(ctx context.Context, p identityapi.Principal, id string, in Action) (json.RawMessage, bool, error) {
	return s.operation(ctx, p, "assignment.revoke:"+id, "", in, in, func(tx *gorm.DB, _ careapi.Context) (any, error) {
		var v Assignment
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND facility_id=?", id, p.FacilityID).Take(&v).Error; e != nil {
			return nil, e
		}
		if v.Status != "active" || in.Version != v.Version {
			return nil, conflict("Penugasan berubah atau sudah dicabut.")
		}
		v.Status = "revoked"
		v.Version++
		v.UpdatedBy = p.ID
		v.UpdatedAt = s.now()
		if e := tx.Save(&v).Error; e != nil {
			return nil, e
		}
		if e := s.record(ctx, tx, p, "assignment", v.ID, "assignment_revoked", v.Version, v, in, ""); e != nil {
			return nil, e
		}
		return map[string]any{"item": v}, nil
	})
}
func (s *Service) CreateNote(ctx context.Context, p identityapi.Principal, encounter string, in NoteInput) (json.RawMessage, bool, error) {
	return s.operation(ctx, p, "note.create:"+encounter, encounter, in.Action, in, func(tx *gorm.DB, c careapi.Context) (any, error) {
		if !text(in.Title, 2, 160) || !text(in.Text, 2, 20000) {
			return nil, invalid("Judul2–160 dan catatan2–20000 karakter wajib diisi.")
		}
		switch in.Kind {
		case "assessment", "observation", "care_note", "evaluation", "discharge_summary":
		default:
			return nil, invalid("Jenis catatan Care tidak sah.")
		}
		if in.Assessment != nil && in.Triage != nil {
			return nil, invalid("Triase dan asesmen awal dicatat sebagai catatan terpisah.")
		}
		if in.Assessment != nil {
			if in.Kind != "assessment" || !structuredAssessmentAllowed(c.Encounter.EncounterKind) {
				return nil, invalid("Asesmen awal terstruktur tersedia untuk rawat jalan, IGD dan rawat inap.")
			}
			if c.Profession != "nurse" && c.Profession != "midwife" {
				return nil, forbidden("Asesmen terstruktur memerlukan penugasan perawat atau bidan.")
			}
			if e := validateAssessment(in.Assessment, c.Encounter.RegisteredAt, s.now()); e != nil {
				return nil, e
			}
			if e := s.validateScreenings(ctx, tx, p.FacilityID, c.Encounter.EncounterKind, in.Assessment); e != nil {
				return nil, e
			}
			for _, vital := range in.Assessment.Vitals {
				if e := s.event(vital.OccurredAt, in.LateReason); e != nil {
					return nil, e
				}
			}
			user, e := identityapi.LookupUser(ctx, tx, p.FacilityID, p.ID)
			if e != nil {
				return nil, e
			}
			in.Assessment.RecordedByName = user.Name
		}
		if in.Screening != nil {
			if in.Kind != "observation" || in.Assessment != nil || in.Triage != nil || in.Screening.RecordedByName != "" {
				return nil, invalid("Skrining ulang dicatat sebagai catatan observasi tersendiri.")
			}
			if !structuredAssessmentAllowed(c.Encounter.EncounterKind) {
				return nil, invalid("Skrining ulang tersedia untuk rawat jalan, IGD dan rawat inap.")
			}
			if c.Profession != "nurse" && c.Profession != "midwife" {
				return nil, forbidden("Skrining ulang memerlukan penugasan perawat atau bidan.")
			}
			if _, e := s.validateScreening(ctx, tx, p.FacilityID, c.Encounter.EncounterKind, &in.Screening.AssessmentScreening); e != nil {
				return nil, e
			}
			user, e := identityapi.LookupUser(ctx, tx, p.FacilityID, p.ID)
			if e != nil {
				return nil, e
			}
			in.Screening.RecordedByName = user.Name
		}
		if in.Triage != nil {
			if in.Kind != "assessment" || c.Encounter.EncounterKind != "emergency" {
				return nil, invalid("Triase perawat hanya untuk asesmen pada kunjungan IGD.")
			}
			if c.Profession != "nurse" && c.Profession != "midwife" {
				return nil, forbidden("Triase perawat memerlukan penugasan perawat atau bidan aktif di unit IGD.")
			}
			if e := s.validateTriage(ctx, tx, p.FacilityID, in.Triage); e != nil {
				return nil, e
			}
		}
		if e := s.event(in.EventAt, in.LateReason); e != nil {
			return nil, e
		}
		if in.EventAt.Before(c.Encounter.RegisteredAt) {
			return nil, invalid("Kejadian Care mendahului registrasi encounter.")
		}
		v := Note{Assessment: in.Assessment, Triage: in.Triage, Screening: in.Screening, ID: newID(), FacilityID: p.FacilityID, EncounterID: encounter, OriginalPatientID: c.Patient.Original.ID, UnitID: c.Encounter.UnitID, Kind: in.Kind, Title: in.Title, Text: in.Text, Status: "draft", Version: 1, EventAt: in.EventAt.UTC(), LateReason: in.LateReason, AuthorID: p.ID, AuthorStaffID: c.StaffID, ContextSnapshot: c.Snapshot, CreatedAt: s.now()}
		if e := tx.Create(&v).Error; e != nil {
			return nil, e
		}
		if e := s.record(ctx, tx, p, "note", v.ID, "note_created", v.Version, v, in.Action, v.OriginalPatientID); e != nil {
			return nil, e
		}
		return map[string]any{"item": v}, nil
	})
}
func (s *Service) note(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string) (Note, error) {
	var v Note
	if !validID(id) {
		return v, invalid("Catatan wajib UUID.")
	}
	e := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", p.FacilityID, id).Take(&v).Error
	return v, e
}
func (s *Service) noteEncounter(ctx context.Context, p identityapi.Principal, id string) (string, error) {
	var v Note
	if !validID(id) {
		return "", invalid("Catatan wajib UUID.")
	}
	e := s.db.WithContext(ctx).Where("facility_id=? AND id=?", p.FacilityID, id).Select("encounter_id").Take(&v).Error
	return v.EncounterID, e
}
func noteHash(v Note) string {
	fields := map[string]any{"id": v.ID, "facility_id": v.FacilityID, "encounter_id": v.EncounterID, "original_patient_id": v.OriginalPatientID, "unit_id": v.UnitID, "kind": v.Kind, "title": v.Title, "text": v.Text, "event_at": v.EventAt, "late_reason": v.LateReason, "author_id": v.AuthorID, "author_staff_id": v.AuthorStaffID, "context_snapshot": v.ContextSnapshot, "created_at": v.CreatedAt}
	if v.Assessment != nil {
		fields["assessment"] = v.Assessment
	}
	if v.Triage != nil {
		fields["triage"] = v.Triage
	}
	if v.Screening != nil {
		fields["screening"] = v.Screening
	}
	return digest(fields)
}
func (s *Service) FinalizeNote(ctx context.Context, p identityapi.Principal, id string, in Action) (json.RawMessage, bool, error) {
	enc, e := s.noteEncounter(ctx, p, id)
	if e != nil {
		return nil, false, e
	}
	return s.operation(ctx, p, "note.finalize:"+id, enc, in, in, func(tx *gorm.DB, c careapi.Context) (any, error) {
		v, e := s.note(ctx, tx, p, id)
		if e != nil {
			return nil, e
		}
		if v.Status != "draft" || v.Version != in.Version {
			return nil, conflict("Draft berubah atau sudah final.")
		}
		if v.AuthorID != p.ID {
			return nil, forbidden("Hanya penulis dapat memfinalisasi catatan Care.")
		}
		v.Status = "final"
		v.Version++
		now := s.now()
		v.FinalizedAt = &now
		v.SHA256 = noteHash(v)
		if e = tx.Save(&v).Error; e != nil {
			return nil, e
		}
		if e = s.record(ctx, tx, p, "note", v.ID, "note_finalized", v.Version, v, in, c.Patient.Original.ID); e != nil {
			return nil, e
		}
		return map[string]any{"item": v}, nil
	})
}
func (s *Service) Addendum(ctx context.Context, p identityapi.Principal, id string, in AddendumInput) (json.RawMessage, bool, error) {
	enc, e := s.noteEncounter(ctx, p, id)
	if e != nil {
		return nil, false, e
	}
	return s.operation(ctx, p, "note.addendum:"+id, enc, in.Action, in, func(tx *gorm.DB, c careapi.Context) (any, error) {
		v, e := s.note(ctx, tx, p, id)
		if e != nil {
			return nil, e
		}
		if v.Status != "final" || in.Version != v.Version {
			return nil, conflict("Addendum memerlukan catatan final dan versi yang ditelaah.")
		}
		if v.AuthorID != p.ID {
			return nil, forbidden("Addendum baseline hanya oleh penulis catatan yang masih berwenang.")
		}
		if !text(in.Text, 2, 20000) {
			return nil, invalid("Teks addendum wajib2–20000 karakter.")
		}
		if e = s.event(in.EventAt, in.LateReason); e != nil {
			return nil, e
		}
		a := Addendum{ID: newID(), FacilityID: p.FacilityID, NoteID: v.ID, Text: in.Text, EventAt: in.EventAt.UTC(), LateReason: in.LateReason, ActorID: p.ID, CreatedAt: s.now()}
		a.SHA256 = digest(map[string]any{"note_sha256": v.SHA256, "addendum": a})
		if e = tx.Create(&a).Error; e != nil {
			return nil, e
		}
		if e = s.record(ctx, tx, p, "addendum", a.ID, "note_addendum", 1, a, in.Action, c.Patient.Original.ID); e != nil {
			return nil, e
		}
		return map[string]any{"item": a, "source_sha256": v.SHA256}, nil
	})
}
func (s *Service) SendHandover(ctx context.Context, p identityapi.Principal, enc string, in HandoverInput) (json.RawMessage, bool, error) {
	return s.operation(ctx, p, "handover.send:"+enc, enc, in.Action, in, func(tx *gorm.DB, c careapi.Context) (any, error) {
		if !validID(in.TargetUserID) || !validID(in.TargetStaffID) || !validID(in.TargetUnitID) || in.TargetUserID == p.ID || !text(in.Summary, 10, 20000) || !text(in.ActiveOrdersText, 2, 20000) {
			return nil, invalid("Handover memerlukan penerima berbeda, unit, rangkuman serta telaah order.")
		}
		if e := s.event(in.EventAt, in.Reason); e != nil {
			return nil, e
		}
		if _, e := s.ports.AuthorizeNurse(ctx, tx, p.FacilityID, in.TargetUserID, in.TargetStaffID, in.TargetUnitID, in.TargetActionCode, s.now()); e != nil {
			return nil, forbidden("Penerima handover tidak mempunyai kewenangan unit tujuan.")
		}
		if s.ports.SnapshotOrders == nil {
			return nil, conflict("Owner sumber order handover belum dikonfigurasi.")
		}
		orders, e := s.ports.SnapshotOrders(ctx, tx, p.FacilityID, enc)
		if e != nil {
			return nil, e
		}
		v := Handover{ID: newID(), FacilityID: p.FacilityID, EncounterID: enc, OriginalPatientID: c.Patient.Original.ID, SourceUnitID: c.Encounter.UnitID, TargetUnitID: in.TargetUnitID, TargetUserID: in.TargetUserID, TargetStaffID: in.TargetStaffID, TargetActionCode: in.TargetActionCode, Summary: in.Summary, ActiveOrdersText: in.ActiveOrdersText, SourceSnapshot: raw(map[string]any{"context": c, "orders": orders}), Status: "sent", Version: 1, EventAt: in.EventAt.UTC(), SentBy: p.ID, SentAt: s.now()}
		if e = tx.Create(&v).Error; e != nil {
			return nil, e
		}
		if e = s.record(ctx, tx, p, "handover", v.ID, "handover_sent", 1, v, in.Action, v.OriginalPatientID); e != nil {
			return nil, e
		}
		return map[string]any{"item": v}, nil
	})
}
func (s *Service) AcknowledgeHandover(ctx context.Context, p identityapi.Principal, id string, in EventInput) (json.RawMessage, bool, error) {
	var initial Handover
	if !validID(id) {
		return nil, false, invalid("Handover wajib UUID.")
	}
	if e := s.db.WithContext(ctx).Where("facility_id=? AND id=?", p.FacilityID, id).Take(&initial).Error; e != nil {
		return nil, false, e
	}
	return s.operation(ctx, p, "handover.acknowledge:"+id, initial.EncounterID, in.Action, in, func(tx *gorm.DB, c careapi.Context) (any, error) {
		var v Handover
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", p.FacilityID, id).Take(&v).Error; e != nil {
			return nil, e
		}
		if v.Status != "sent" || v.Version != in.Version {
			return nil, conflict("Handover berubah atau sudah diterima.")
		}
		if v.TargetUserID != p.ID || v.SentBy == p.ID || c.StaffID != v.TargetStaffID || c.Encounter.UnitID != v.TargetUnitID {
			return nil, forbidden("Acknowledgement memerlukan penerima dan lokasi pasien yang benar.")
		}
		if _, e := s.ports.AuthorizeNurse(ctx, tx, p.FacilityID, p.ID, v.TargetStaffID, v.TargetUnitID, v.TargetActionCode, s.now()); e != nil {
			return nil, e
		}
		if in.EventAt.Before(v.EventAt) || in.EventAt.After(s.now().Add(time.Second)) {
			return nil, invalid("Waktu penerimaan wajib setelah handover dan bukan masa depan.")
		}
		v.Status = "acknowledged"
		v.Version++
		v.AcknowledgedBy = &p.ID
		at := in.EventAt.UTC()
		v.AcknowledgedAt = &at
		if e := tx.Save(&v).Error; e != nil {
			return nil, e
		}
		if e := s.record(ctx, tx, p, "handover", v.ID, "handover_acknowledged", v.Version, v, in.Action, c.Patient.Original.ID); e != nil {
			return nil, e
		}
		return map[string]any{"item": v, "acknowledgement_scope": "care_handover_only"}, nil
	})
}
