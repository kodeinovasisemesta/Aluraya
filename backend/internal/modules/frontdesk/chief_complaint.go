package frontdesk

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	identityapi "aluraya/backend/internal/modules/identity/api"
	masterapi "aluraya/backend/internal/modules/master/api"
	"gorm.io/gorm"
)

// Keluhan utama (A4). Dicatat petugas saat check-in atau sesudahnya; setiap
// perubahan menjadi revisi baru, revisi lama tidak berubah. Pilihan keluhan
// berasal dari master katalog jenis "complaint" yang aktif; nama, kode dan
// pemetaan SNOMED disalin saat dicatat agar tetap sama walau master berubah.

const complaintLimit = 10

type ComplaintInput struct {
	Codes []string `json:"codes"`
	Note  string   `json:"note"`
}

type ComplaintItem struct {
	ID            string `json:"id"`
	Code          string `json:"code"`
	Name          string `json:"name"`
	CodeSystem    string `json:"code_system"`
	CodeVersion   string `json:"code_version"`
	SNOMEDCode    string `json:"snomed_code,omitempty"`
	SNOMEDDisplay string `json:"snomed_display,omitempty"`
}

type ChiefComplaint struct {
	ID          string          `json:"id"`
	FacilityID  string          `json:"-"`
	EncounterID string          `json:"encounter_id"`
	Revision    int             `json:"revision"`
	Items       []ComplaintItem `json:"items" gorm:"serializer:json;type:jsonb"`
	Note        string          `json:"note"`
	RecordedBy  string          `json:"recorded_by"`
	RecordedAt  time.Time       `json:"recorded_at"`
}

func (ChiefComplaint) TableName() string { return "frontdesk.chief_complaints" }

// empty reports whether the input carries no complaint at all.
func (in *ComplaintInput) empty() bool {
	return in == nil || (len(in.Codes) == 0 && strings.TrimSpace(in.Note) == "")
}

func (in *ComplaintInput) normalize() error {
	in.Note = strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(in.Note) > 500 {
		return fdInvalid("Catatan keluhan paling banyak 500 karakter.")
	}
	seen := map[string]bool{}
	codes := []string{}
	for _, c := range in.Codes {
		c = strings.TrimSpace(c)
		if c == "" || seen[strings.ToLower(c)] {
			continue
		}
		if len(c) > 64 {
			return fdInvalid("Kode keluhan tidak valid.")
		}
		seen[strings.ToLower(c)] = true
		codes = append(codes, c)
	}
	if len(codes) > complaintLimit {
		return fdInvalid("Pilih paling banyak 10 keluhan.")
	}
	in.Codes = codes
	if len(codes) == 0 && in.Note == "" {
		return fdInvalid("Pilih keluhan atau tulis catatan keluhan.")
	}
	return nil
}

// recordComplaint appends a new revision for the encounter inside tx.
func (s *Service) recordComplaint(ctx context.Context, tx *gorm.DB, p identityapi.Principal, encounterID string, in ComplaintInput, request string) (ChiefComplaint, error) {
	var out ChiefComplaint
	if e := in.normalize(); e != nil {
		return out, e
	}
	items := []ComplaintItem{}
	for _, code := range in.Codes {
		raw, e := masterapi.LookupClinicalReference(ctx, tx, p.FacilityID, "complaint", code, s.now())
		if errors.Is(e, gorm.ErrRecordNotFound) {
			return out, fdInvalid("Keluhan " + code + " tidak ada atau tidak aktif di master.")
		}
		if e != nil {
			return out, e
		}
		var item ComplaintItem
		if e = json.Unmarshal(raw, &item); e != nil {
			return out, e
		}
		items = append(items, item)
	}
	var last struct{ Revision int }
	if e := tx.WithContext(ctx).Raw("SELECT COALESCE(max(revision),0) AS revision FROM frontdesk.chief_complaints WHERE facility_id=? AND encounter_id=?", p.FacilityID, encounterID).Scan(&last).Error; e != nil {
		return out, e
	}
	out = ChiefComplaint{ID: wfID(), FacilityID: p.FacilityID, EncounterID: encounterID, Revision: last.Revision + 1, Items: items, Note: in.Note, RecordedBy: p.ID, RecordedAt: s.now()}
	if out.ID == "" {
		return ChiefComplaint{}, fdInvalid("Identifier keluhan belum tersedia.")
	}
	if e := tx.WithContext(ctx).Create(&out).Error; e != nil {
		return ChiefComplaint{}, e
	}
	return out, s.event(ctx, tx, p, "frontdesk.chief_complaint.recorded", "frontdesk_encounter", encounterID, request)
}

// LatestComplaints returns the latest complaint revision per encounter.
func LatestComplaints(ctx context.Context, tx *gorm.DB, facility string, encounters []string) (map[string]ChiefComplaint, error) {
	out := map[string]ChiefComplaint{}
	if len(encounters) == 0 {
		return out, nil
	}
	var rows []ChiefComplaint
	e := tx.WithContext(ctx).Raw(`SELECT DISTINCT ON (encounter_id) * FROM frontdesk.chief_complaints
		WHERE facility_id=? AND encounter_id IN ? ORDER BY encounter_id, revision DESC`, facility, encounters).Scan(&rows).Error
	for _, r := range rows {
		out[r.EncounterID] = r
	}
	return out, e
}

// complaintReader may read complaints: front desk, nursing or medical staff.
func complaintReader(p identityapi.Principal) bool {
	return p.HasPermission("frontdesk.read") || p.HasPermission("care.read") || p.HasPermission("emr.read")
}

func (s *Service) complaintEncounter(ctx context.Context, tx *gorm.DB, facility, id string) (Encounter, error) {
	var enc Encounter
	if !fdUUID.MatchString(id) {
		return enc, fdInvalid("ID kunjungan tidak valid.")
	}
	return enc, tx.WithContext(ctx).Where("facility_id=? AND id=?", facility, strings.ToLower(id)).Take(&enc).Error
}

func (s *Service) getComplaintHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	if !complaintReader(p) {
		fdFailure(w, &frontdeskProblem{403, "FORBIDDEN", "Akses keluhan utama belum diberikan."})
		return
	}
	var result map[string]any
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		enc, e := s.complaintEncounter(r.Context(), tx, p.FacilityID, r.PathValue("id"))
		if e != nil {
			return e
		}
		var history []ChiefComplaint
		if e = tx.Where("facility_id=? AND encounter_id=?", p.FacilityID, enc.ID).Order("revision DESC").Limit(20).Find(&history).Error; e != nil {
			return e
		}
		result = map[string]any{"encounter_id": enc.ID, "latest": nil, "history": history}
		if len(history) > 0 {
			result["latest"] = history[0]
		}
		return nil
	})
	if e != nil {
		fdFailure(w, e)
		return
	}
	fdRespond(w, 200, result)
}

type complaintRequest struct {
	ComplaintInput
	IdempotencyKey string `json:"idempotency_key"`
}

func (s *Service) recordComplaintHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	var in complaintRequest
	if !fdDecode(w, r, &in) {
		return
	}
	id := strings.ToLower(r.PathValue("id"))
	s.wfHTTP(w, r, p, "encounter."+id+".chief-complaint", in.IdempotencyKey, in, 201, func(tx *gorm.DB) (any, error) {
		enc, e := s.complaintEncounter(r.Context(), tx, p.FacilityID, id)
		if e != nil {
			return nil, e
		}
		if enc.AdministrativeStatus != "registered" {
			return nil, fdConflict("Keluhan hanya bisa dicatat selama kunjungan masih berjalan.")
		}
		return s.recordComplaint(r.Context(), tx, p, enc.ID, in.ComplaintInput, requestID(r))
	})
}

// complaintOptionsHTTP lists active complaint entries for the registration checklist.
func (s *Service) complaintOptionsHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	var items []json.RawMessage
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var e error
		items, e = masterapi.ListClinicalReferences(r.Context(), tx, p.FacilityID, "complaint", s.now(), 100, 0)
		return e
	})
	if e != nil {
		fdFailure(w, e)
		return
	}
	fdRespond(w, 200, map[string]any{"items": items})
}
