package care

import (
	careapi "aluraya/backend/internal/modules/care/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"context"
	"encoding/json"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

type pathwayTask struct {
	Code   string `json:"code"`
	Title  string `json:"title"`
	Target string `json:"target"`
}

func parsePathway(source json.RawMessage, id, hash string) ([]pathwayTask, error) {
	var template struct {
		ID          string `json:"id"`
		ContentHash string `json:"content_hash"`
		ContentType string `json:"content_type"`
		Body        string `json:"body"`
	}
	if json.Unmarshal(source, &template) != nil || template.ID != id || template.ContentHash != hash || template.ContentType != "application/json" {
		return nil, conflict("Versi/hash template pathway tidak sesuai sumber published.")
	}
	var body struct {
		Purpose string        `json:"purpose"`
		Tasks   []pathwayTask `json:"tasks"`
	}
	if json.Unmarshal([]byte(template.Body), &body) != nil || body.Purpose != "clinical_pathway" || len(body.Tasks) < 1 || len(body.Tasks) > 50 {
		return nil, invalid("Template pathway memerlukan purpose clinical_pathway dan1–50 tugas.")
	}
	seen := map[string]bool{}
	for _, task := range body.Tasks {
		if !text(task.Code, 1, 100) || !text(task.Title, 2, 300) || len(task.Target) > 1000 || seen[task.Code] {
			return nil, invalid("Tugas pathway wajib berkode unik, berjudul dan bertarget terbatas.")
		}
		seen[task.Code] = true
	}
	return body.Tasks, nil
}
func (s *Service) ApplyPlan(ctx context.Context, p identityapi.Principal, enc string, in PlanInput) (json.RawMessage, bool, error) {
	return s.operation(ctx, p, "plan.apply:"+enc, enc, in.Action, in, func(tx *gorm.DB, c careapi.Context) (any, error) {
		if !validID(in.TemplateID) || len(in.TemplateHash) != 64 || !text(in.Title, 2, 160) {
			return nil, invalid("Plan memerlukan template UUID/hash dan judul2–160.")
		}
		if c.Encounter.AdministrativeStatus != "registered" {
			return nil, conflict("Plan baru memerlukan episode administratif aktif.")
		}
		if s.ports.ResolveTemplate == nil {
			return nil, conflict("Owner template Care belum dikonfigurasi.")
		}
		source, e := s.ports.ResolveTemplate(ctx, tx, p.FacilityID, in.TemplateID)
		if e != nil {
			return nil, e
		}
		definitions, e := parsePathway(source, in.TemplateID, in.TemplateHash)
		if e != nil {
			return nil, e
		}
		v := Plan{ID: newID(), FacilityID: p.FacilityID, EncounterID: enc, OriginalPatientID: c.Patient.Original.ID, Title: in.Title, TemplateID: in.TemplateID, TemplateHash: in.TemplateHash, TemplateSnapshot: source, Status: "active", Version: 1, CreatedBy: p.ID, CreatedAt: s.now()}
		if e = tx.Create(&v).Error; e != nil {
			return nil, e
		}
		tasks := []Task{}
		for _, def := range definitions {
			task := Task{ID: newID(), FacilityID: p.FacilityID, PlanID: v.ID, EncounterID: enc, Code: def.Code, Title: def.Title, Target: def.Target, Status: "pending", Version: 1, UpdatedAt: s.now()}
			if e = tx.Create(&task).Error; e != nil {
				return nil, e
			}
			tasks = append(tasks, task)
		}
		if e = s.record(ctx, tx, p, "plan", v.ID, "plan_applied", 1, v, in.Action, v.OriginalPatientID); e != nil {
			return nil, e
		}
		return map[string]any{"item": v, "tasks": tasks}, nil
	})
}
func (s *Service) finalEvidence(ctx context.Context, tx *gorm.DB, p identityapi.Principal, enc string, id *string) (Note, error) {
	var v Note
	if id == nil || !validID(*id) {
		return v, invalid("Bukti pelaksanaan/evaluasi memerlukan UUID catatan Care final.")
	}
	e := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "SHARE"}).Where("facility_id=? AND encounter_id=? AND id=? AND status='final'", p.FacilityID, enc, *id).Take(&v).Error
	if e != nil {
		return v, conflict("Bukti catatan final bukan dari encounter ini.")
	}
	if v.SHA256 != noteHash(v) {
		return v, conflict("Hash bukti Care tidak sesuai sumber final.")
	}
	return v, nil
}
func (s *Service) RecordTask(ctx context.Context, p identityapi.Principal, id string, in TaskInput) (json.RawMessage, bool, error) {
	var initial Task
	if !validID(id) {
		return nil, false, invalid("Task wajib UUID.")
	}
	if e := s.db.WithContext(ctx).Where("facility_id=? AND id=?", p.FacilityID, id).Take(&initial).Error; e != nil {
		return nil, false, e
	}
	return s.operation(ctx, p, "task.record:"+id, initial.EncounterID, in.Action, in, func(tx *gorm.DB, c careapi.Context) (any, error) {
		var v Task
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", p.FacilityID, id).Take(&v).Error; e != nil {
			return nil, e
		}
		if v.Version != in.Version || v.Status == "completed" {
			return nil, conflict("Task berubah atau sudah selesai; histori dipertahankan.")
		}
		switch in.Status {
		case "completed", "held", "deviated", "escalated":
		default:
			return nil, invalid("Status task tidak sah.")
		}
		if !text(in.Text, 10, 20000) {
			return nil, invalid("Pelaksanaan/deviasi memerlukan catatan10–20000.")
		}
		if e := s.event(in.EventAt, in.Reason); e != nil {
			return nil, e
		}
		if in.Status == "completed" || in.Status == "deviated" {
			if _, e := s.finalEvidence(ctx, tx, p, v.EncounterID, in.EvidenceNoteID); e != nil {
				return nil, e
			}
		} else if in.EvidenceNoteID != nil {
			if _, e := s.finalEvidence(ctx, tx, p, v.EncounterID, in.EvidenceNoteID); e != nil {
				return nil, e
			}
		}
		var plan Plan
		if e := tx.Where("facility_id=? AND id=?", p.FacilityID, v.PlanID).Take(&plan).Error; e != nil {
			return nil, e
		}
		if plan.Status != "active" {
			return nil, conflict("Plan sudah ditutup.")
		}
		v.Status = in.Status
		v.Version++
		v.UpdatedAt = s.now()
		if e := tx.Save(&v).Error; e != nil {
			return nil, e
		}
		rec := TaskRecord{ID: newID(), FacilityID: p.FacilityID, TaskID: &v.ID, PlanID: v.PlanID, Status: in.Status, Text: in.Text, EvidenceNoteID: in.EvidenceNoteID, EventAt: in.EventAt.UTC(), ActorID: p.ID, CreatedAt: s.now()}
		if e := tx.Create(&rec).Error; e != nil {
			return nil, e
		}
		if e := s.record(ctx, tx, p, "task", v.ID, "task_recorded", v.Version, map[string]any{"task": v, "record": rec}, in.Action, c.Patient.Original.ID); e != nil {
			return nil, e
		}
		return map[string]any{"item": v, "record": rec}, nil
	})
}
func (s *Service) EvaluatePlan(ctx context.Context, p identityapi.Principal, id string, in EvaluationInput) (json.RawMessage, bool, error) {
	var initial Plan
	if !validID(id) {
		return nil, false, invalid("Plan wajib UUID.")
	}
	if e := s.db.WithContext(ctx).Where("facility_id=? AND id=?", p.FacilityID, id).Take(&initial).Error; e != nil {
		return nil, false, e
	}
	return s.operation(ctx, p, "plan.evaluate:"+id, initial.EncounterID, in.Action, in, func(tx *gorm.DB, c careapi.Context) (any, error) {
		var v Plan
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", p.FacilityID, id).Take(&v).Error; e != nil {
			return nil, e
		}
		if v.Version != in.Version || v.Status != "active" {
			return nil, conflict("Plan berubah atau sudah selesai.")
		}
		if !text(in.Text, 10, 20000) {
			return nil, invalid("Evaluasi memerlukan catatan10–20000.")
		}
		if e := s.event(in.EventAt, in.Reason); e != nil {
			return nil, e
		}
		note, e := s.finalEvidence(ctx, tx, p, v.EncounterID, in.EvidenceNoteID)
		if e != nil {
			return nil, e
		}
		if note.Kind != "evaluation" && note.Kind != "discharge_summary" {
			return nil, invalid("Evaluasi memerlukan catatan evaluasi atau ringkasan pulang final.")
		}
		if in.Complete {
			var count int64
			if e := tx.Model(&Task{}).Where("facility_id=? AND plan_id=? AND status NOT IN('completed','deviated')", p.FacilityID, v.ID).Count(&count).Error; e != nil {
				return nil, e
			}
			if count != 0 {
				return nil, conflict("Task pending/held/escalated harus ditelaah sebelum plan ditutup.")
			}
			v.Status = "completed"
			v.Version++
			if e := tx.Save(&v).Error; e != nil {
				return nil, e
			}
		}
		rec := TaskRecord{ID: newID(), FacilityID: p.FacilityID, PlanID: v.ID, Status: "evaluated", Text: in.Text, EvidenceNoteID: in.EvidenceNoteID, EventAt: in.EventAt.UTC(), ActorID: p.ID, CreatedAt: s.now()}
		if e = tx.Create(&rec).Error; e != nil {
			return nil, e
		}
		if e = s.record(ctx, tx, p, "evaluation", rec.ID, "plan_evaluated", 1, rec, in.Action, c.Patient.Original.ID); e != nil {
			return nil, e
		}
		return map[string]any{"item": v, "record": rec}, nil
	})
}
func (s *Service) RecordCritical(ctx context.Context, p identityapi.Principal, enc string, in CriticalInput) (json.RawMessage, bool, error) {
	return s.operation(ctx, p, "critical.record:"+enc, enc, in.Action, in, func(tx *gorm.DB, c careapi.Context) (any, error) {
		if !validID(in.SourceID) || in.SourceVersion < 1 || !text(in.Text, 10, 2000) {
			return nil, invalid("Receipt hasil kritis memerlukan sumber, versi dan catatan10–2000.")
		}
		switch in.ActionCode {
		case "received", "acknowledged", "escalated":
		default:
			return nil, invalid("Aksi receipt hasil kritis Care tidak sah.")
		}
		if e := s.event(in.EventAt, in.Reason); e != nil {
			return nil, e
		}
		if s.ports.LookupCritical == nil {
			return nil, conflict("Owner hasil kritis belum dikonfigurasi.")
		}
		source, e := s.ports.LookupCritical(ctx, tx, p.FacilityID, in.SourceID)
		if e != nil {
			return nil, e
		}
		var proof struct {
			ID          string    `json:"id"`
			EncounterID string    `json:"encounter_id"`
			Version     int64     `json:"version"`
			OccurredAt  time.Time `json:"occurred_at"`
		}
		if json.Unmarshal(source, &proof) != nil || proof.ID != in.SourceID || proof.EncounterID != enc || proof.Version != in.SourceVersion || in.EventAt.Before(proof.OccurredAt) {
			return nil, conflict("Sumber hasil kritis/versi/encounter/waktu tidak sesuai.")
		}
		if in.ActionCode != "received" {
			var n int64
			if e = tx.Model(&CriticalRecord{}).Where("facility_id=? AND source_id=? AND source_version=? AND actor_id=? AND action='received'", p.FacilityID, in.SourceID, in.SourceVersion, p.ID).Count(&n).Error; e != nil {
				return nil, e
			}
			if n == 0 {
				return nil, conflict("Catat penerimaan Care sumber versi ini sebelum acknowledgement/eskalasi.")
			}
		}
		v := CriticalRecord{ID: newID(), FacilityID: p.FacilityID, EncounterID: enc, SourceID: in.SourceID, SourceVersion: in.SourceVersion, Action: in.ActionCode, Text: in.Text, SourceSnapshot: source, EventAt: in.EventAt.UTC(), ActorID: p.ID, CreatedAt: s.now()}
		if e = tx.Create(&v).Error; e != nil {
			return nil, e
		}
		if e = s.record(ctx, tx, p, "critical_receipt", v.ID, "critical_"+in.ActionCode, 1, v, in.Action, c.Patient.Original.ID); e != nil {
			return nil, e
		}
		return map[string]any{"item": v, "acknowledgement_scope": "care_receipt_only", "doctor_acknowledgement_unchanged": true}, nil
	})
}
