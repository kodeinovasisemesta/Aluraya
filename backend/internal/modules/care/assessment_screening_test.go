package care

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	governanceapi "aluraya/backend/internal/modules/governance/api"
	"gorm.io/gorm"
)

// Instrumen sintetis untuk menguji perhitungan; bukan instrumen klinis RS.
const synthInstrumentBody = `{"purpose":"nursing_screening","domain":"fall_risk","source":"Instrumen sintetis uji","items":[{"code":"Q1","label":"Butir sintetis 1","options":[{"code":"A","label":"Pilihan A","score":0},{"code":"B","label":"Pilihan B","score":3}]},{"code":"Q2","label":"Butir sintetis 2","options":[{"code":"A","label":"Pilihan A","score":0},{"code":"B","label":"Pilihan B","score":2}]}],"bands":[{"code":"LOW","label":"Kategori sintetis rendah","min_score":0,"max_score":2},{"code":"HIGH","label":"Kategori sintetis tinggi","min_score":3,"max_score":5,"follow_up":"Tindak lanjut sintetis"}]}`

const synthInstrumentID = "11111111-2222-4333-8444-555555555555"

var synthHash = strings.Repeat("a", 64)

func screeningService(body string) *Service {
	return &Service{ports: Ports{ResolveTemplate: func(_ context.Context, _ *gorm.DB, _, id string) (json.RawMessage, error) {
		if id != synthInstrumentID {
			return nil, gorm.ErrRecordNotFound
		}
		return json.Marshal(map[string]any{"id": id, "title": "Instrumen sintetis", "content_hash": synthHash, "content_type": "application/json", "body": body})
	}}, now: time.Now}
}

func TestComposeComplaintFromChecklist(t *testing.T) {
	a := &NursingAssessment{Complaint: "teks dari klien diabaikan", ComplaintOptions: []string{"Demam", "Batuk"}, ComplaintNote: "sejak dua hari"}
	if err := composeComplaint(a); err != nil || a.Complaint != "Demam, Batuk. Catatan: sejak dua hari" {
		t.Fatalf("complaint=%q err=%v", a.Complaint, err)
	}
	legacy := &NursingAssessment{Complaint: "Keluhan lama"}
	if err := composeComplaint(legacy); err != nil || legacy.Complaint != "Keluhan lama" {
		t.Fatal("legacy complaint must stay accepted")
	}
	for _, bad := range []*NursingAssessment{
		{ComplaintOptions: []string{"Demam", "Demam"}},
		{ComplaintOptions: []string{" Demam"}},
		{ComplaintOptions: []string{"x"}},
		{Complaint: "Keluhan", ComplaintNote: "catatan tanpa pilihan"},
	} {
		if composeComplaint(bad) == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
}

func TestScreeningScoredByServer(t *testing.T) {
	s := screeningService(synthInstrumentBody)
	a := &NursingAssessment{Screenings: []AssessmentScreening{{InstrumentDocumentID: strings.ToUpper(synthInstrumentID), InstrumentHash: synthHash, Answers: []governanceapi.ScreeningAnswer{{ItemCode: "Q2", OptionCode: "A"}, {ItemCode: "Q1", OptionCode: "B"}}}}}
	if err := s.validateScreenings(context.Background(), nil, "f", "outpatient", a); err != nil {
		t.Fatal(err)
	}
	r := a.Screenings[0].Result
	if r == nil || r.Total != 3 || r.BandCode != "HIGH" || r.FollowUp != "Tindak lanjut sintetis" || len(r.Answers) != 2 || r.Answers[0].ItemCode != "Q1" || a.Screenings[0].InstrumentTitle != "Instrumen sintetis" {
		t.Fatalf("unexpected result %+v", r)
	}
}

func TestScreeningRejected(t *testing.T) {
	answers := []governanceapi.ScreeningAnswer{{ItemCode: "Q1", OptionCode: "A"}, {ItemCode: "Q2", OptionCode: "A"}}
	cases := map[string]AssessmentScreening{
		"hash berubah":     {InstrumentDocumentID: synthInstrumentID, InstrumentHash: strings.Repeat("b", 64), Answers: answers},
		"instrumen lain":   {InstrumentDocumentID: "99999999-2222-4333-8444-555555555555", InstrumentHash: synthHash, Answers: answers},
		"butir kurang":     {InstrumentDocumentID: synthInstrumentID, InstrumentHash: synthHash, Answers: answers[:1]},
		"pilihan asing":    {InstrumentDocumentID: synthInstrumentID, InstrumentHash: synthHash, Answers: []governanceapi.ScreeningAnswer{{ItemCode: "Q1", OptionCode: "Z"}, {ItemCode: "Q2", OptionCode: "A"}}},
		"butir ganda":      {InstrumentDocumentID: synthInstrumentID, InstrumentHash: synthHash, Answers: []governanceapi.ScreeningAnswer{{ItemCode: "Q1", OptionCode: "A"}, {ItemCode: "Q1", OptionCode: "B"}}},
		"hasil dari klien": {InstrumentDocumentID: synthInstrumentID, InstrumentHash: synthHash, Answers: answers, Result: &governanceapi.ScreeningResult{Total: 0}},
		"judul dari klien": {InstrumentDocumentID: synthInstrumentID, InstrumentHash: synthHash, Answers: answers, InstrumentTitle: "palsu"},
	}
	for name, sc := range cases {
		a := &NursingAssessment{Screenings: []AssessmentScreening{sc}}
		if screeningService(synthInstrumentBody).validateScreenings(context.Background(), nil, "f", "outpatient", a) == nil {
			t.Errorf("%s diterima", name)
		}
	}
	twice := &NursingAssessment{Screenings: []AssessmentScreening{{InstrumentDocumentID: synthInstrumentID, InstrumentHash: synthHash, Answers: answers}, {InstrumentDocumentID: synthInstrumentID, InstrumentHash: synthHash, Answers: answers}}}
	if screeningService(synthInstrumentBody).validateScreenings(context.Background(), nil, "f", "outpatient", twice) == nil {
		t.Error("domain yang sama dua kali diterima")
	}
	notInstrument := &NursingAssessment{Screenings: []AssessmentScreening{{InstrumentDocumentID: synthInstrumentID, InstrumentHash: synthHash, Answers: answers}}}
	if screeningService(`{"purpose":"emergency_triage","levels":[]}`).validateScreenings(context.Background(), nil, "f", "outpatient", notInstrument) == nil {
		t.Error("dokumen bukan instrumen diterima")
	}
}

func TestEarlierAssessmentHashUnchanged(t *testing.T) {
	// Asesmen lama tanpa kolom baru harus menghasilkan JSON yang sama agar hash final lama tetap terverifikasi.
	a := NursingAssessment{Complaint: "Keluhan", Vitals: []AssessmentVital{}, Allergy: AssessmentAllergy{Status: "unknown", Source: "Pasien"}}
	b, _ := json.Marshal(a)
	if string(b) != `{"complaint":"Keluhan","vitals":[],"allergy":{"status":"unknown","allergen":"","reaction":"","source":"Pasien"}}` {
		t.Fatalf("serialization changed: %s", b)
	}
}

func TestScreeningSettingRespected(t *testing.T) {
	answers := []governanceapi.ScreeningAnswer{{ItemCode: "Q1", OptionCode: "A"}, {ItemCode: "Q2", OptionCode: "A"}}
	inpatientOnly := strings.Replace(synthInstrumentBody, `"domain":"fall_risk"`, `"domain":"fall_risk","settings":["inpatient"]`, 1)
	run := func(body, kind string) error {
		a := &NursingAssessment{Screenings: []AssessmentScreening{{InstrumentDocumentID: synthInstrumentID, InstrumentHash: synthHash, Answers: answers}}}
		return screeningService(body).validateScreenings(context.Background(), nil, "f", kind, a)
	}
	if run(inpatientOnly, "outpatient") == nil {
		t.Error("instrumen khusus rawat inap diterima di rawat jalan")
	}
	if err := run(inpatientOnly, "inpatient"); err != nil {
		t.Errorf("instrumen rawat inap ditolak di rawat inap: %v", err)
	}
	if run(synthInstrumentBody, "emergency") == nil {
		t.Error("instrumen tanpa settings diterima di IGD")
	}
}

func TestStructuredAssessmentSettings(t *testing.T) {
	for kind, want := range map[string]bool{"outpatient": true, "inpatient": true, "emergency": true, "": false, "home_care": false} {
		if structuredAssessmentAllowed(kind) != want {
			t.Errorf("%q: got %v", kind, !want)
		}
	}
}

func TestNoteWithoutScreeningSerializesAsBefore(t *testing.T) {
	// Catatan lama tanpa skrining ulang tidak boleh berubah bentuk JSON-nya.
	b, _ := json.Marshal(Note{ID: "n"})
	if strings.Contains(string(b), "screening") {
		t.Fatalf("screening key leaked into older notes: %s", b)
	}
	withScreening := Note{ID: "n", Screening: &NoteScreening{}}
	if noteHash(withScreening) == noteHash(Note{ID: "n"}) {
		t.Fatal("re-screening content is not part of the final hash")
	}
}
