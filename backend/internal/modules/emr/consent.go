package emr

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/httpserver"
	"context"
	"encoding/json"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"net/http"
	"strings"
	"time"
)

type ConsentInput struct {
	ContextInput
	IdempotencyKey     string    `json:"idempotency_key"`
	ActionCode         string    `json:"action_code"`
	TemplateID         string    `json:"template_id"`
	Status             string    `json:"status"`
	SignatoryType      string    `json:"signatory_type"`
	SignatoryName      string    `json:"signatory_name"`
	Relationship       string    `json:"relationship"`
	AuthoritySource    string    `json:"authority_source"`
	AuthorityReference string    `json:"authority_reference"`
	EvidenceReference  string    `json:"evidence_reference"`
	DecisionAt         time.Time `json:"decision_at"`
}
type ConsentEvent struct {
	ID         string          `json:"id"`
	FacilityID string          `json:"-"`
	ConsentID  string          `json:"consent_id"`
	Action     string          `json:"action"`
	Snapshot   json.RawMessage `json:"snapshot" gorm:"type:jsonb"`
	ActorID    string          `json:"actor_id"`
	OccurredAt time.Time       `json:"occurred_at"`
}

func (ConsentEvent) TableName() string { return "emr.consent_events" }
func (s *Service) consentEvent(ctx context.Context, tx *gorm.DB, p identityapi.Principal, item Consent, action string) error {
	raw, e := json.Marshal(item)
	if e != nil {
		return e
	}
	return tx.WithContext(ctx).Create(&ConsentEvent{ID: emrID(), FacilityID: p.FacilityID, ConsentID: item.ID, Action: action, Snapshot: raw, ActorID: p.ID, OccurredAt: s.now()}).Error
}
func (s *Service) createConsentHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := emrPrincipal(w, r)
	if !ok {
		return
	}
	var in ConsentInput
	if !emrDecode(w, r, &in) {
		return
	}
	if !strings.EqualFold(in.EncounterID, r.PathValue("id")) {
		emrFailure(w, emrConflict("Konteks kunjungan berbeda."))
		return
	}
	s.mutationHTTP(w, r, p, "consent.create", in.IdempotencyKey, in, 201, func(tx *gorm.DB) (any, error) {
		id := emrID()
		bound, e := s.authorize(r.Context(), tx, p, in.EncounterID, &in.ContextInput, "consent:"+id)
		if e != nil {
			return nil, e
		}
		if !emrCode.MatchString(in.ActionCode) || !emrUUID.MatchString(in.TemplateID) || (in.Status != "granted" && in.Status != "refused") || (in.SignatoryType != "patient" && in.SignatoryType != "representative") || !emrText(in.SignatoryName, 1, 200) || !emrText(in.EvidenceReference, 1, 500) || in.DecisionAt.IsZero() || in.DecisionAt.After(s.now().Add(5*time.Minute)) || len(in.Relationship) > 200 || len(in.AuthoritySource) > 500 || len(in.AuthorityReference) > 500 {
			return nil, emrInvalid("Data keputusan consent, penanda tangan, template dan bukti wajib valid.")
		}
		if in.SignatoryType == "representative" && (!emrText(in.Relationship, 1, 200) || !emrText(in.AuthoritySource, 1, 500) || !emrText(in.AuthorityReference, 1, 500)) {
			return nil, emrInvalid("Wakil memerlukan hubungan serta sumber/referensi kewenangan yang ditelaah petugas.")
		}
		if s.ports.ResolveTemplate == nil || s.ports.ResolveCatalog == nil {
			return nil, emrInvalid("Resolver template/tindakan consent belum tersedia.")
		}
		template, e := s.ports.ResolveTemplate(r.Context(), tx, p.FacilityID, in.TemplateID)
		if e != nil {
			return nil, emrInvalid("Gunakan template klinis terbit yang masih berlaku.")
		}
		if _, e = s.ports.ResolveCatalog(r.Context(), tx, p.FacilityID, "procedure", in.ActionCode, s.now()); e != nil {
			return nil, emrInvalid("Tindakan consent belum aktif pada katalog.")
		}
		raw, e := json.Marshal(bound.Patient)
		if e != nil {
			return nil, e
		}
		item := Consent{ID: id, FacilityID: p.FacilityID, EncounterID: bound.Encounter.ID, OriginalPatientID: bound.Encounter.OriginalPatientID, CanonicalPatientID: bound.Patient.Canonical.ID, ActionCode: in.ActionCode, TemplateID: in.TemplateID, TemplateSnapshot: template, PatientSnapshot: raw, Status: in.Status, SignatoryType: in.SignatoryType, SignatoryName: in.SignatoryName, Relationship: in.Relationship, AuthoritySource: in.AuthoritySource, AuthorityReference: in.AuthorityReference, EvidenceReference: in.EvidenceReference, DecisionAt: in.DecisionAt, RecordedBy: p.ID, Version: 1, CreatedAt: s.now()}
		if e = tx.Create(&item).Error; e != nil {
			return nil, e
		}
		if e = s.consentEvent(r.Context(), tx, p, item, "recorded"); e != nil {
			return nil, e
		}
		if e = s.event(r.Context(), tx, p, "emr.consent.recorded", "emr_consent", id, httpserver.RequestID(r.Context())); e != nil {
			return nil, e
		}
		return item, nil
	})
}
func (s *Service) revokeConsentHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := emrPrincipal(w, r)
	if !ok {
		return
	}
	var in ActionInput
	if !emrDecode(w, r, &in) {
		return
	}
	id := strings.ToLower(r.PathValue("id"))
	s.mutationHTTP(w, r, p, "consent."+id+".revoke", in.IdempotencyKey, in, 200, func(tx *gorm.DB) (any, error) {
		var item Consent
		if !emrUUID.MatchString(id) {
			return nil, emrInvalid("ID consent tidak valid.")
		}
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", p.FacilityID, id).Take(&item).Error; e != nil {
			return nil, e
		}
		if e := emrVersion(item.Version, in.Version); e != nil {
			return nil, e
		}
		if item.EncounterID != in.EncounterID || item.Status == "revoked" || !emrText(in.Reason, 10, 1000) {
			return nil, emrConflict("Consent sudah dicabut, konteks berbeda atau alasan belum lengkap.")
		}
		if _, e := s.authorize(r.Context(), tx, p, item.EncounterID, &in.ContextInput, "consent:"+id+":"+strconvInt(item.Version+1)); e != nil {
			return nil, e
		}
		now := s.now()
		item.Status = "revoked"
		item.RevokedAt = &now
		item.RevokedBy = &p.ID
		item.RevokeReason = in.Reason
		item.Version++
		if e := tx.Save(&item).Error; e != nil {
			return nil, e
		}
		if e := s.consentEvent(r.Context(), tx, p, item, "revoked"); e != nil {
			return nil, e
		}
		if e := s.event(r.Context(), tx, p, "emr.consent.revoked", "emr_consent", id, httpserver.RequestID(r.Context())); e != nil {
			return nil, e
		}
		return item, nil
	})
}
func (s *Service) requireOrderConsent(ctx context.Context, tx *gorm.DB, facility, encID, actionCode, consentID string) error {
	if consentID == "" && !s.procedureNeedsConsent(ctx, tx, facility, actionCode) {
		// Routine procedure: covered by the general consent given at admission.
		return nil
	}
	if !emrUUID.MatchString(consentID) {
		return emrInvalid("Tindakan ini wajib persetujuan khusus: pilih consent tindakan yang sesuai.")
	}
	var item Consent
	if e := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "SHARE"}).Where("facility_id=? AND encounter_id=? AND id=? AND lower(action_code)=lower(?) AND status='granted'", facility, encID, consentID, actionCode).Take(&item).Error; e != nil {
		return emrConflict("Consent tidak tersedia, tidak sesuai tindakan atau telah ditolak/dicabut.")
	}
	return nil
}

// procedureNeedsConsent reads the catalog flag mapping.consent_required (default
// true). Any lookup problem keeps the safe default: a specific consent is required.
func (s *Service) procedureNeedsConsent(ctx context.Context, tx *gorm.DB, facility, actionCode string) bool {
	if s.ports.ResolveCatalog == nil {
		return true
	}
	raw, e := s.ports.ResolveCatalog(ctx, tx, facility, "procedure", actionCode, s.now())
	if e != nil {
		return true
	}
	var v struct {
		ConsentRequired *bool `json:"consent_required"`
	}
	if json.Unmarshal(raw, &v) != nil || v.ConsentRequired == nil {
		return true
	}
	return *v.ConsentRequired
}
