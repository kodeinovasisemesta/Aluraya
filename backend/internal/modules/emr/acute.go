package emr

import (
	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"context"
	"encoding/json"
	"gorm.io/gorm"
	"strings"
	"time"
)

// Triage records a clinician's decision against a published local protocol.
// It calculates no severity, score, diagnosis or treatment recommendation.
type TriageAssessment struct {
	ProtocolDocumentID string          `json:"protocol_document_id"`
	ProtocolHash       string          `json:"protocol_hash"`
	LevelCode          string          `json:"level_code"`
	Source             string          `json:"source"`
	ProtocolSnapshot   json.RawMessage `json:"protocol_snapshot,omitempty"`
}
type EpisodeOutcome struct {
	Code           string    `json:"code"`
	EventAt        time.Time `json:"event_at"`
	DestinationRef string    `json:"destination_ref,omitempty"`
}

func (s *Service) validateAcuteContent(ctx context.Context, tx *gorm.DB, facility, kind string, c *Content) error {
	if v := c.Triage; v != nil {
		if kind != "assessment" || !emrUUID.MatchString(v.ProtocolDocumentID) || len(v.ProtocolHash) != 64 || !emrCode.MatchString(v.LevelCode) || v.Source != "manual_clinician" || s.ports.ResolveTemplate == nil {
			return emrInvalid("Triase manual memerlukan asesmen, protokol terbit dan level dari sumber yang sesuai.")
		}
		raw, e := s.ports.ResolveTemplate(ctx, tx, facility, v.ProtocolDocumentID)
		if e != nil {
			return emrConflict("Protokol triase tidak aktif atau tidak tersedia.")
		}
		var template struct {
			ID          string `json:"id"`
			ContentHash string `json:"content_hash"`
			ContentType string `json:"content_type"`
			Body        string `json:"body"`
		}
		if e = json.Unmarshal(raw, &template); e != nil {
			return e
		}
		var protocol struct {
			Purpose string `json:"purpose"`
			Levels  []struct {
				Code  string `json:"code"`
				Label string `json:"label"`
			} `json:"levels"`
		}
		if template.ID != v.ProtocolDocumentID || template.ContentHash != v.ProtocolHash || template.ContentType != "application/json" || json.Unmarshal([]byte(template.Body), &protocol) != nil || protocol.Purpose != "emergency_triage" || len(protocol.Levels) < 1 || len(protocol.Levels) > 20 {
			return emrConflict("Versi/hash atau isi protokol triase tidak sesuai.")
		}
		seen := map[string]bool{}
		found := false
		for _, level := range protocol.Levels {
			if !emrCode.MatchString(level.Code) || !emrText(level.Label, 1, 200) || seen[level.Code] {
				return emrInvalid("Definisi level protokol triase wajib sah dan unik.")
			}
			seen[level.Code] = true
			found = found || level.Code == v.LevelCode
		}
		if !found {
			return emrInvalid("Level triase harus berasal dari protokol yang dipilih.")
		}
		v.ProtocolSnapshot = raw
	}
	if v := c.Outcome; v != nil {
		valid := v.Code == "discharged" && kind == "discharge_summary" || (v.Code == "referred" || v.Code == "deceased" || v.Code == "admitted") && (kind == "medical_letter" || kind == "discharge_summary")
		if !valid || v.EventAt.IsZero() || v.EventAt.After(s.now().Add(5*time.Minute)) || len(v.DestinationRef) > 500 || v.Code == "referred" && !emrText(v.DestinationRef, 8, 500) || v.Code == "admitted" && !emrUUID.MatchString(v.DestinationRef) {
			return emrInvalid("Hasil klinis memerlukan dokumen, waktu kejadian dan tujuan rujukan yang sesuai.")
		}
	}
	return nil
}

// LookupEpisodeClinicalProof returns only final source metadata to the
// administrative episode owner. It reauthorizes the current assigned doctor,
// and never substitutes an administrative user for clinical authority.
func (s *Service) LookupEpisodeClinicalProof(ctx context.Context, tx *gorm.DB, facility, actor string, in frontdeskapi.EpisodeClinicalProofInput) (frontdeskapi.EpisodeClinicalReference, error) {
	var result frontdeskapi.EpisodeClinicalReference
	if !emrTx(tx) || !emrUUID.MatchString(in.DocumentID) || !emrUUID.MatchString(actor) {
		return result, emrInvalid("Sumber klinis episode memerlukan transaksi dan identitas sah.")
	}
	u, e := identityapi.LookupUser(ctx, tx, facility, actor)
	if e != nil {
		return result, e
	}
	if !u.Active {
		return result, emrForbidden("Akun klinis tidak aktif.")
	}
	p := identityapi.Principal{ID: actor, FacilityID: facility, Role: u.Role}
	input := ContextInput{EncounterID: in.EncounterID, PatientID: in.PatientID, PatientVersion: in.PatientVersion, EncounterVersion: in.EncounterVersion, IdentityConfirmed: in.IdentityConfirmed}
	if _, e = s.authorize(ctx, tx, p, in.EncounterID, &input, ""); e != nil {
		return result, e
	}
	var doc Document
	if e = tx.WithContext(ctx).Where("facility_id=? AND id=? AND encounter_id=? AND status='final'", facility, strings.ToLower(in.DocumentID), in.EncounterID).Take(&doc).Error; e != nil {
		return result, e
	}
	if len(doc.SHA256) != 64 || doc.FinalizedAt == nil {
		return result, emrConflict("Dokumen klinis final belum mempunyai bukti sah.")
	}
	result = frontdeskapi.EpisodeClinicalReference{DocumentID: doc.ID, SHA256: doc.SHA256, Kind: doc.Kind, Status: doc.Status, OccurredAt: doc.OccurredAt}
	if in.Purpose == "triage" {
		if doc.Kind != "assessment" || doc.Content.Triage == nil {
			return result, emrConflict("Sumber triase harus asesmen final dengan protokol dan keputusan manual.")
		}
		v := doc.Content.Triage
		result.ProtocolDocumentID = v.ProtocolDocumentID
		result.ProtocolHash = v.ProtocolHash
		result.LevelCode = v.LevelCode
		return result, nil
	}
	v := doc.Content.Outcome
	if v == nil || v.Code != in.Purpose || !v.EventAt.Equal(in.OccurredAt) {
		return result, emrConflict("Jenis atau waktu hasil episode harus sama dengan bukti klinis final.")
	}
	if v.Code != "discharged" && v.Code != "referred" && v.Code != "deceased" && v.Code != "admitted" {
		return result, emrInvalid("Jenis hasil klinis tidak sah.")
	}
	result.DestinationRef = v.DestinationRef
	return result, nil
}
