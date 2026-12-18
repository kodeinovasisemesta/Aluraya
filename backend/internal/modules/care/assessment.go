package care

import (
	"context"
	"encoding/json"
	"math/big"
	"regexp"
	"strings"
	"time"

	governanceapi "aluraya/backend/internal/modules/governance/api"
	"gorm.io/gorm"
)

type AssessmentVital struct {
	Code       string    `json:"code"`
	Value      string    `json:"value"`
	Unit       string    `json:"unit"`
	OccurredAt time.Time `json:"occurred_at"`
}

type AssessmentAllergy struct {
	Status   string `json:"status"`
	Allergen string `json:"allergen"`
	Reaction string `json:"reaction"`
	Source   string `json:"source"`
}

// AssessmentScreening is one screening done with a published Governance
// instrument. Only the instrument reference and chosen options come from the
// client; title and result (score/category) are computed by the server.
type AssessmentScreening struct {
	InstrumentDocumentID string                          `json:"instrument_document_id"`
	InstrumentHash       string                          `json:"instrument_hash"`
	InstrumentTitle      string                          `json:"instrument_title,omitempty"`
	Answers              []governanceapi.ScreeningAnswer `json:"answers"`
	Result               *governanceapi.ScreeningResult  `json:"result,omitempty"`
}

// New fields are omitempty so hashes of earlier final notes stay verifiable.
type NursingAssessment struct {
	Complaint        string                `json:"complaint"`
	ComplaintOptions []string              `json:"complaint_options,omitempty"`
	ComplaintNote    string                `json:"complaint_note,omitempty"`
	Vitals           []AssessmentVital     `json:"vitals"`
	Allergy          AssessmentAllergy     `json:"allergy"`
	Screenings       []AssessmentScreening `json:"screenings,omitempty"`
	RecordedByName   string                `json:"recorded_by_name,omitempty"`
}

// structuredAssessmentAllowed lists encounter kinds that use the structured
// initial nursing assessment. In the emergency department it is recorded as a
// separate note after triage; the triage note itself stays triage-only.
func structuredAssessmentAllowed(encounterKind string) bool {
	return encounterKind == "outpatient" || encounterKind == "inpatient" || encounterKind == "emergency"
}

// composeComplaint builds the complaint text from checklist choices so the
// readable text and the structured choices cannot disagree.
func composeComplaint(a *NursingAssessment) error {
	if len(a.ComplaintOptions) == 0 {
		if a.ComplaintNote != "" {
			return invalid("Catatan keluhan hanya dipakai bersama pilihan keluhan.")
		}
		return nil
	}
	if len(a.ComplaintOptions) > 20 || len(a.ComplaintNote) > 1000 || (a.ComplaintNote != "" && !text(a.ComplaintNote, 2, 1000)) {
		return invalid("Pilihan keluhan maksimal 20 dan catatan keluhan 2–1000 karakter.")
	}
	seen := map[string]bool{}
	for _, o := range a.ComplaintOptions {
		if !text(o, 2, 120) || strings.TrimSpace(o) != o || seen[o] {
			return invalid("Pilihan keluhan tidak sah atau ganda.")
		}
		seen[o] = true
	}
	a.Complaint = strings.Join(a.ComplaintOptions, ", ")
	if a.ComplaintNote != "" {
		a.Complaint += ". Catatan: " + a.ComplaintNote
	}
	return nil
}

// NoteScreening is a re-screening recorded in an observation note during the
// visit. It uses the same instrument rules as the initial assessment.
type NoteScreening struct {
	AssessmentScreening
	RecordedByName string `json:"recorded_by_name,omitempty"`
}

// validateScreenings resolves each published instrument, checks its hash and
// recomputes the score and category on the server.
func (s *Service) validateScreenings(ctx context.Context, tx *gorm.DB, facility, encounterKind string, a *NursingAssessment) error {
	if len(a.Screenings) > 10 {
		return invalid("Jumlah skrining terlalu banyak.")
	}
	domains := map[string]bool{}
	for i := range a.Screenings {
		domain, e := s.validateScreening(ctx, tx, facility, encounterKind, &a.Screenings[i])
		if e != nil {
			return e
		}
		if domains[domain] {
			return invalid("Satu jenis skrining hanya dicatat sekali per asesmen.")
		}
		domains[domain] = true
	}
	return nil
}

// validateScreening checks one screening against its published instrument and
// fills in the title and server-computed result. It returns the domain.
func (s *Service) validateScreening(ctx context.Context, tx *gorm.DB, facility, encounterKind string, sc *AssessmentScreening) (string, error) {
	sc.InstrumentDocumentID = strings.ToLower(sc.InstrumentDocumentID)
	if !validID(sc.InstrumentDocumentID) || len(sc.InstrumentHash) != 64 || sc.InstrumentTitle != "" || sc.Result != nil || s.ports.ResolveTemplate == nil {
		return "", invalid("Skrining memerlukan instrumen terbit; skor dan kategori ditetapkan server.")
	}
	raw, e := s.ports.ResolveTemplate(ctx, tx, facility, sc.InstrumentDocumentID)
	if e != nil {
		return "", conflict("Instrumen skrining tidak aktif atau tidak tersedia.")
	}
	var template struct {
		ID          string `json:"id"`
		Title       string `json:"title"`
		ContentHash string `json:"content_hash"`
		ContentType string `json:"content_type"`
		Body        string `json:"body"`
	}
	if e = json.Unmarshal(raw, &template); e != nil {
		return "", e
	}
	if !strings.EqualFold(template.ID, sc.InstrumentDocumentID) || template.ContentHash != sc.InstrumentHash || template.ContentType != "application/json" {
		return "", conflict("Versi/hash instrumen skrining berubah. Muat ulang formulir.")
	}
	inst, ok, e := governanceapi.ParseScreeningInstrument(template.Body)
	if !ok || e != nil {
		return "", conflict("Dokumen terpilih bukan instrumen skrining yang sah.")
	}
	if !governanceapi.ScreeningAppliesTo(inst, encounterKind) {
		return "", conflict("Instrumen skrining ini tidak disahkan untuk jenis layanan kunjungan pasien.")
	}
	result, e := governanceapi.ScoreScreening(inst, sc.Answers)
	if e != nil {
		return "", invalid("Setiap butir skrining wajib dijawab tepat satu kali dengan pilihan dari instrumen.")
	}
	sc.InstrumentTitle, sc.Result = template.Title, &result
	return inst.Domain, nil
}

var vitalNumber = regexp.MustCompile(`^(?:0|[1-9][0-9]{0,3})(?:\.[0-9]{1,2})?$`)

func validateAssessment(a *NursingAssessment, registered, now time.Time) error {
	if a == nil {
		return nil
	}
	if e := composeComplaint(a); e != nil {
		return e
	}
	if !text(a.Complaint, 2, 4000) || a.RecordedByName != "" {
		return invalid("Keluhan utama wajib diisi dan identitas pencatat ditetapkan server.")
	}
	if a.Vitals == nil {
		return invalid("Daftar TTV wajib berupa array, kosong jika tidak diukur.")
	}
	if len(a.Vitals) > 8 {
		return invalid("Jumlah observasi TTV terlalu banyak.")
	}
	units := map[string]string{"systolic": "mmHg", "diastolic": "mmHg", "pulse": "kali/menit", "respiratory_rate": "kali/menit", "temperature": "°C", "oxygen_saturation": "%", "weight": "kg", "height": "cm"}
	seen := map[string]bool{}
	for _, v := range a.Vitals {
		expected, ok := units[v.Code]
		if !ok || seen[v.Code] || v.Unit != expected || !vitalNumber.MatchString(v.Value) || v.OccurredAt.IsZero() || v.OccurredAt.Before(registered) || v.OccurredAt.After(now.Add(time.Second)) {
			return invalid("Kode, satuan, nilai atau waktu TTV tidak sah.")
		}
		value, valid := new(big.Rat).SetString(v.Value)
		if !valid || value.Sign() <= 0 || (v.Code == "oxygen_saturation" && value.Cmp(big.NewRat(100, 1)) > 0) {
			return invalid("Nilai TTV harus positif dan saturasi oksigen paling tinggi 100%.")
		}
		seen[v.Code] = true
	}
	allergy := a.Allergy
	if !text(allergy.Source, 2, 500) || len(allergy.Allergen) > 500 || len(allergy.Reaction) > 1000 {
		return invalid("Sumber riwayat alergi wajib diisi, serta zat dan reaksi harus sesuai batas panjang.")
	}
	switch allergy.Status {
	case "present":
		if !text(allergy.Allergen, 2, 500) || !text(allergy.Reaction, 2, 1000) {
			return invalid("Riwayat alergi ada memerlukan zat dan reaksi.")
		}
	case "denied", "unknown":
		if strings.TrimSpace(allergy.Allergen) != "" || strings.TrimSpace(allergy.Reaction) != "" {
			return invalid("Zat dan reaksi hanya diisi untuk riwayat alergi yang ada.")
		}
	default:
		return invalid("Pilih status riwayat alergi.")
	}
	return nil
}
