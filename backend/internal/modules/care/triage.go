package care

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"

	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"gorm.io/gorm"
)

// NurseTriage is a nurse's manual triage decision against a published local
// protocol (same protocol source as the doctor's EMR triage). It calculates nothing.
type NurseTriage struct {
	ProtocolDocumentID string          `json:"protocol_document_id"`
	ProtocolHash       string          `json:"protocol_hash"`
	LevelCode          string          `json:"level_code"`
	ProtocolSnapshot   json.RawMessage `json:"protocol_snapshot,omitempty"`
}

var triageLevelCode = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)

func (s *Service) validateTriage(ctx context.Context, tx *gorm.DB, facility string, v *NurseTriage) error {
	v.ProtocolDocumentID = strings.ToLower(v.ProtocolDocumentID)
	if !validID(v.ProtocolDocumentID) || len(v.ProtocolHash) != 64 || !triageLevelCode.MatchString(v.LevelCode) || s.ports.ResolveTemplate == nil {
		return invalid("Triase memerlukan protokol terbit dan level yang sah.")
	}
	raw, e := s.ports.ResolveTemplate(ctx, tx, facility, v.ProtocolDocumentID)
	if e != nil {
		return conflict("Protokol triase tidak aktif atau tidak tersedia.")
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
			Code string `json:"code"`
		} `json:"levels"`
	}
	if !strings.EqualFold(template.ID, v.ProtocolDocumentID) || template.ContentHash != v.ProtocolHash || template.ContentType != "application/json" || json.Unmarshal([]byte(template.Body), &protocol) != nil || protocol.Purpose != "emergency_triage" {
		return conflict("Versi/hash atau isi protokol triase tidak sesuai.")
	}
	for _, level := range protocol.Levels {
		if level.Code == v.LevelCode {
			v.ProtocolSnapshot = raw
			return nil
		}
	}
	return invalid("Level triase harus berasal dari protokol yang dipilih.")
}

// LookupNurseTriageProof lets the IGD episode attach a final nurse triage note.
// It reauthorizes the nurse's current care assignment for the encounter.
func (s *Service) LookupNurseTriageProof(ctx context.Context, tx *gorm.DB, facility, actor, encounter, noteID string) (frontdeskapi.EpisodeClinicalReference, error) {
	var result frontdeskapi.EpisodeClinicalReference
	u, e := identityapi.LookupUser(ctx, tx, facility, actor)
	if e != nil || !u.Active {
		return result, forbidden("Akun perawat tidak aktif.")
	}
	c, e := s.ResolveContext(ctx, tx, identityapi.Principal{ID: actor, FacilityID: facility, Role: u.Role}, encounter)
	if e != nil {
		return result, e
	}
	if c.Profession != "nurse" && c.Profession != "midwife" {
		return result, forbidden("Triase perawat memerlukan penugasan perawat atau bidan aktif.")
	}
	var v Note
	if e = tx.WithContext(ctx).Where("facility_id=? AND id=? AND encounter_id=? AND status='final' AND author_id=?", facility, strings.ToLower(noteID), encounter, actor).Take(&v).Error; e != nil {
		return result, e
	}
	if v.Triage == nil || len(v.SHA256) != 64 {
		return result, conflict("Catatan final belum memuat triase terstruktur.")
	}
	result = frontdeskapi.EpisodeClinicalReference{DocumentID: v.ID, SHA256: v.SHA256, Kind: "nursing_triage", Status: "final", OccurredAt: v.EventAt, ProtocolDocumentID: v.Triage.ProtocolDocumentID, ProtocolHash: v.Triage.ProtocolHash, LevelCode: v.Triage.LevelCode}
	return result, nil
}
