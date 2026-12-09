package diagnostics

import (
	diagnosticapi "aluraya/backend/internal/modules/diagnostics/api"
	emrapi "aluraya/backend/internal/modules/emr/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"context"
	"encoding/json"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"strings"
	"time"
)

type ResultInput struct {
	ContextInput
	ResultContent
	IdempotencyKey  string  `json:"idempotency_key"`
	Version         int64   `json:"version"`
	AmendmentOfID   *string `json:"amendment_of_id"`
	AmendmentReason string  `json:"amendment_reason"`
}
type ValidationInput struct {
	ContextInput
	IdempotencyKey   string  `json:"idempotency_key"`
	Version          int64   `json:"version"`
	Reason           string  `json:"reason"`
	EvidenceRef      string  `json:"evidence_ref"`
	ValidatorStaffID string  `json:"validator_staff_id"`
	TariffID         string  `json:"tariff_id"`
	ContractID       *string `json:"contract_id"`
	GuarantorID      *string `json:"guarantor_id"`
	ServiceClassID   *string `json:"service_class_id"`
}

func decode(b json.RawMessage, v any) error { return json.Unmarshal(b, v) }
func (s *Service) content(c Case, in ResultContent) error {
	if in.Source != "manual" || !text(in.Method, 1, 200) || in.ObservedAt.IsZero() || in.ObservedAt.After(s.now()) || c.StartedAt != nil && in.ObservedAt.Before(*c.StartedAt) || len(in.Value) > 2000 || len(in.Interpretation) > 4000 || len(in.Report) > 16000 || len(in.Unit) > 100 || len(in.ReferenceRange) > 1000 || len(in.CriticalSummary) > 2000 {
		return invalid("Isi, metode, sumber manual dan waktu hasil wajib valid.")
	}
	if c.Kind == "lab" && (!text(in.Value, 1, 2000) || !text(in.Unit, 1, 100) || !text(in.ReferenceRange, 1, 1000)) {
		return invalid("Hasil lab memerlukan nilai, satuan dan rentang rujukan sumber eksplisit.")
	}
	if c.Kind == "radiology" && !text(in.Report, 1, 16000) {
		return invalid("Laporan radiologi wajib diisi.")
	}
	if in.Critical && !text(in.CriticalSummary, 1, 2000) {
		return invalid("Hasil kritis memerlukan ringkasan komunikasi.")
	}
	if !in.Critical && in.CriticalSummary != "" {
		return invalid("Ringkasan kritis hanya untuk hasil yang dinyatakan kritis.")
	}
	return nil
}
func (s *Service) saveResult(ctx context.Context, tx *gorm.DB, p identityapi.Principal, caseID, resultID string, in ResultInput, req string) (any, error) {
	c, _, e := s.authorizeCase(ctx, tx, p.FacilityID, caseID, &in.ContextInput)
	if e != nil {
		return nil, e
	}
	if c.Status != "performed" && c.Status != "released" || c.Blocked {
		return nil, conflict("Hasil memerlukan pemeriksaan performed yang tidak diblokir.")
	}
	if e = s.content(c, in.ResultContent); e != nil {
		return nil, e
	}
	var v Result
	action := "result_created"
	if resultID != "" {
		if e = tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=? AND case_id=?", p.FacilityID, resultID, c.ID).Take(&v).Error; e != nil {
			return nil, e
		}
		if e = checkVersion(v.Version, in.Version); e != nil {
			return nil, e
		}
		if v.Status != "draft" || v.CreatedBy != p.ID {
			return nil, forbidden("Hanya penulis dapat menyunting draft hasil.")
		}
		if (in.AmendmentOfID == nil) != (v.AmendmentOfID == nil) || in.AmendmentOfID != nil && *in.AmendmentOfID != *v.AmendmentOfID || in.AmendmentReason != v.AmendmentReason {
			return nil, conflict("Identitas/alasan amendment tidak dapat ditukar.")
		}
		v.Content = raw(in.ResultContent)
		v.Version++
		v.UpdatedAt = s.now()
		if e = tx.Save(&v).Error; e != nil {
			return nil, e
		}
		action = "result_updated"
	} else {
		if e = checkVersion(c.Version, in.Version); e != nil {
			return nil, e
		}
		var latest Result
		e = tx.Where("facility_id=? AND case_id=?", p.FacilityID, c.ID).Order("revision DESC").Take(&latest).Error
		revision := int64(1)
		if e == nil {
			if latest.Status != "released" || in.AmendmentOfID == nil || !strings.EqualFold(*in.AmendmentOfID, latest.ID) || !text(in.AmendmentReason, 10, 1000) {
				return nil, conflict("Amendment memerlukan hasil final terakhir dan alasan; selesaikan draft yang masih aktif.")
			}
			revision = latest.Revision + 1
		} else if !notFound(e) {
			return nil, e
		} else if in.AmendmentOfID != nil || in.AmendmentReason != "" {
			return nil, invalid("Hasil pertama tidak memakai parent amendment.")
		}
		v = Result{ID: newID(), FacilityID: p.FacilityID, CaseID: c.ID, Revision: revision, Version: 1, Status: "draft", Content: raw(in.ResultContent), AmendmentOfID: in.AmendmentOfID, AmendmentReason: in.AmendmentReason, ValidatorSnapshot: raw(map[string]any{}), PublicationSnapshot: raw(map[string]any{}), CriticalSnapshot: raw(map[string]any{}), CreatedBy: p.ID, CreatedAt: s.now(), UpdatedAt: s.now()}
		if e = tx.Create(&v).Error; e != nil {
			return nil, e
		}
	}
	if e = s.saveCase(ctx, tx, &c); e != nil {
		return nil, e
	}
	if e = s.reference(ctx, tx, p, c, "result", v.ID, v.Version); e != nil {
		return nil, e
	}
	e = s.history(ctx, tx, p, &c.ID, "result", v.ID, v.Version, action, v, in.AmendmentReason, "", req)
	return map[string]any{"item": v}, e
}
func (s *Service) resultTransition(ctx context.Context, tx *gorm.DB, p identityapi.Principal, resultID, action string, in ValidationInput, req string) (any, error) {
	var v Result
	if !uuidRE.MatchString(resultID) {
		return nil, invalid("ID hasil tidak valid.")
	}
	if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", p.FacilityID, resultID).Take(&v).Error; e != nil {
		return nil, e
	}
	c, o, e := s.authorizeCase(ctx, tx, p.FacilityID, v.CaseID, &in.ContextInput)
	if e != nil {
		return nil, e
	}
	if e = checkVersion(v.Version, in.Version); e != nil {
		return nil, e
	}
	if c.Blocked || c.Status != "performed" && c.Status != "released" {
		return nil, conflict("Hasil diblokir atau pemeriksaan belum performed.")
	}
	if v.CreatedBy == p.ID {
		return nil, forbidden("Validasi/rilis hasil memerlukan actor berbeda dari penulis.")
	}
	if e = verifyEvidence(in.Reason, in.EvidenceRef); e != nil {
		return nil, e
	}
	var content ResultContent
	if e = decode(v.Content, &content); e != nil {
		return nil, e
	}
	if e = s.content(c, content); e != nil {
		return nil, e
	}
	now := s.now()
	if action == "validate" {
		if v.Status != "draft" {
			return nil, conflict("Hasil bukan draft.")
		}
		v.Status = "validated"
		v.TechnicalBy = &p.ID
		v.ValidatedAt = &now
	} else {
		if v.Status != "validated" {
			return nil, conflict("Validasi teknis diperlukan sebelum rilis klinis.")
		}
		var profile Profile
		if e = decode(c.ProfileSnapshot, &profile); e != nil {
			return nil, e
		}
		if s.ports.AuthorizeValidator == nil || !uuidRE.MatchString(in.ValidatorStaffID) {
			return nil, invalid("Dokter validator aktif wajib dipilih.")
		}
		doctor, e := s.ports.AuthorizeValidator(ctx, tx, p.FacilityID, p.ID, in.ValidatorStaffID, profile.UnitID, profile.ValidationActionCode, now)
		if e != nil {
			return nil, forbidden("Binding akun, credential, assignment atau privilege validator tidak aktif.")
		}
		if s.ports.ResultPublisher == nil || s.ports.CaptureCharge == nil {
			return nil, invalid("Publisher hasil dan capture Revenue wajib tersedia.")
		}
		first := c.ReleasedAt == nil
		if first {
			if c.PerformedAt == nil || c.Status != "performed" || !uuidRE.MatchString(in.TariffID) {
				return nil, invalid("Bukti performed dan tarif pemeriksaan wajib tersedia pada rilis pertama.")
			}
			charge, e := s.ports.CaptureCharge(ctx, tx, p.FacilityID, diagnosticapi.ChargeInput{CaseID: c.ID, OrderID: c.OrderID, PatientID: c.OriginalPatientID, Code: o.Code, Quantity: o.Quantity, TariffID: in.TariffID, OccurredAt: *c.PerformedAt, ContractID: in.ContractID, GuarantorID: in.GuarantorID, ServiceClassID: in.ServiceClassID}, p.ID, req)
			if e != nil {
				return nil, e
			}
			c.ChargeSnapshot = charge
		} else if v.AmendmentOfID == nil {
			return nil, conflict("Hasil lanjutan harus amendment dari versi terakhir.")
		}
		v.Status = "released"
		v.ReleasedBy = &p.ID
		v.ReleasedAt = &now
		v.ValidatorSnapshot = doctor
		v.SHA256 = hash(v.Content)
		publication := diagnosticapi.ResultPublication{CaseID: c.ID, OrderID: c.OrderID, EncounterID: c.EncounterID, OriginalPatientID: c.OriginalPatientID, Kind: c.Kind, Accession: c.Accession, ResultID: v.ID, Revision: v.Revision, Content: v.Content, SHA256: v.SHA256, ReleasedAt: now, ValidatorSnapshot: doctor, AmendmentReason: v.AmendmentReason}
		receipt, e := s.ports.ResultPublisher(ctx, tx, p.FacilityID, publication, p.ID, req)
		if e != nil {
			return nil, e
		}
		v.PublicationSnapshot = receipt
		if first {
			if e = s.task(ctx, tx, p, &c, "completed", req); e != nil {
				return nil, e
			}
			c.Status = "released"
			c.ReleasedAt = &now
		}
		if content.Critical {
			if s.ports.Critical == nil {
				return nil, invalid("Recorder hasil kritis wajib tersedia.")
			}
			receipt, e := s.ports.Critical.RecordCritical(ctx, tx, p.FacilityID, emrapi.CriticalInput{EncounterID: c.EncounterID, OrderID: c.OrderID, SourceDomain: "diagnostics." + c.Kind, SourceKey: c.ID, SourceRevision: v.Revision, Summary: content.CriticalSummary, OccurredAt: content.ObservedAt}, p.ID, req)
			if e != nil {
				return nil, e
			}
			v.CriticalSnapshot = raw(receipt)
		}
	}
	v.Version++
	v.UpdatedAt = now
	if e = tx.Save(&v).Error; e != nil {
		return nil, e
	}
	if e = s.saveCase(ctx, tx, &c); e != nil {
		return nil, e
	}
	if e = s.reference(ctx, tx, p, c, "result", v.ID, v.Version); e != nil {
		return nil, e
	}
	e = s.history(ctx, tx, p, &c.ID, "result", v.ID, v.Version, "result_"+action, v, in.Reason, in.EvidenceRef, req)
	return map[string]any{"item": v, "case": c}, e
}

type CommunicationInput struct {
	ContextInput
	IdempotencyKey string    `json:"idempotency_key"`
	Version        int64     `json:"version"`
	ResultID       string    `json:"result_id"`
	ReceiverName   string    `json:"receiver_name"`
	ReceiverRole   string    `json:"receiver_role"`
	Channel        string    `json:"channel"`
	OccurredAt     time.Time `json:"occurred_at"`
	ReadBack       bool      `json:"read_back"`
	Reason         string    `json:"reason"`
	EvidenceRef    string    `json:"evidence_ref"`
}

func (s *Service) communicate(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id, action string, in CommunicationInput, req string) (any, error) {
	c, _, e := s.authorizeCase(ctx, tx, p.FacilityID, id, &in.ContextInput)
	if e != nil {
		return nil, e
	}
	if e = checkVersion(c.Version, in.Version); e != nil {
		return nil, e
	}
	if !uuidRE.MatchString(in.ResultID) {
		return nil, invalid("Hasil final kritis wajib dipilih.")
	}
	var r Result
	if e = tx.Where("facility_id=? AND case_id=? AND id=? AND status='released'", p.FacilityID, c.ID, in.ResultID).Take(&r).Error; e != nil {
		return nil, e
	}
	var content ResultContent
	if e = decode(r.Content, &content); e != nil {
		return nil, e
	}
	if !content.Critical && r.AmendmentOfID == nil {
		return nil, conflict("Komunikasi memerlukan hasil kritis atau amendemen yang sudah dirilis.")
	}
	if e = verifyEvidence(in.Reason, in.EvidenceRef); e != nil {
		return nil, e
	}
	if action == "communicated" {
		if !text(in.ReceiverName, 2, 200) || !text(in.ReceiverRole, 2, 100) || (in.Channel != "phone" && in.Channel != "in_person" && in.Channel != "other") || in.OccurredAt.IsZero() || in.OccurredAt.After(s.now()) || r.ReleasedAt != nil && in.OccurredAt.Before(*r.ReleasedAt) {
			return nil, invalid("Penerima, kanal dan waktu komunikasi aktual wajib valid.")
		}
	} else {
		in.ReceiverName = ""
		in.ReceiverRole = ""
		in.Channel = ""
		in.ReadBack = false
		in.OccurredAt = s.now()
	}
	v := Communication{ID: newID(), FacilityID: p.FacilityID, CaseID: c.ID, ResultID: r.ID, Action: action, ReceiverName: in.ReceiverName, ReceiverRole: in.ReceiverRole, Channel: in.Channel, ReadBack: in.ReadBack, OccurredAt: in.OccurredAt, RecordedAt: s.now(), ActorID: p.ID, Reason: in.Reason, EvidenceRef: in.EvidenceRef}
	if e = tx.Create(&v).Error; e != nil {
		return nil, e
	}
	if e = s.saveCase(ctx, tx, &c); e != nil {
		return nil, e
	}
	if e = s.reference(ctx, tx, p, c, "communication", v.ID, 1); e != nil {
		return nil, e
	}
	e = s.history(ctx, tx, p, &c.ID, "communication", v.ID, 1, action, v, in.Reason, in.EvidenceRef, req)
	return map[string]any{"item": v}, e
}
