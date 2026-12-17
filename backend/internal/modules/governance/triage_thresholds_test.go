package governance

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// Angka di tes ini sintetis untuk memeriksa format, bukan nilai klinis.
const synthThresholds = `{"source":"SOP sintetis uji format","age_groups":[{"code":"SYN_A","label":"Kelompok sintetis A","vitals":{"heart_rate":{"min":11,"max":22},"temperature":{"min":30.5},"spo2":{"min":50}}}],"gcs_danger_at_or_below":5,"pain_danger_at_or_above":9,"response_target_minutes":7,"danger_signs":["Tanda sintetis"]}`

func triageBody(thresholds string) string {
	return `{"purpose":"emergency_triage","levels":[{"code":"SYN_A","label":"Level sintetis"}],"danger_thresholds":` + thresholds + `}`
}

func TestTriageThresholdsAccepted(t *testing.T) {
	for name, body := range map[string]string{
		"lengkap":           triageBody(synthThresholds),
		"tanpa ambang":      `{"purpose":"emergency_triage","levels":[{"code":"SYN_A","label":"Level"}]}`,
		"ambang null":       triageBody(`null`),
		"hanya tanda":       triageBody(`{"source":"SOP sintetis","danger_signs":["Tanda sintetis"]}`),
		"bukan triase":      `{"purpose":"medication_administration","danger_thresholds":{"x":1}}`,
		"satu desimal suhu": triageBody(`{"source":"SOP sintetis","age_groups":[{"code":"A","label":"Kelompok A","vitals":{"temperature":{"min":35.1,"max":37.3}}}]}`),
	} {
		if err := validateTriageProtocolBody(body); err != nil {
			t.Errorf("%s ditolak: %v", name, err)
		}
	}
}

func TestTriageThresholdsRejected(t *testing.T) {
	bad := map[string]string{
		"tanpa sumber":        `{"age_groups":[{"code":"A","label":"Kelompok A","vitals":{"spo2":{"min":50}}}]}`,
		"tanpa aturan":        `{"source":"SOP sintetis"}`,
		"vital tak dikenal":   `{"source":"SOP sintetis","age_groups":[{"code":"A","label":"Kelompok A","vitals":{"glucose":{"min":1}}}]}`,
		"rentang kosong":      `{"source":"SOP sintetis","age_groups":[{"code":"A","label":"Kelompok A","vitals":{"spo2":{}}}]}`,
		"min tidak < max":     `{"source":"SOP sintetis","age_groups":[{"code":"A","label":"Kelompok A","vitals":{"heart_rate":{"min":50,"max":50}}}]}`,
		"di luar batas wajar": `{"source":"SOP sintetis","age_groups":[{"code":"A","label":"Kelompok A","vitals":{"spo2":{"min":150}}}]}`,
		"dua desimal":         `{"source":"SOP sintetis","age_groups":[{"code":"A","label":"Kelompok A","vitals":{"temperature":{"min":35.15}}}]}`,
		"kode usia ganda":     `{"source":"SOP sintetis","age_groups":[{"code":"A","label":"Kelompok A","vitals":{"spo2":{"min":50}}},{"code":"A","label":"Kelompok B","vitals":{"spo2":{"min":50}}}]}`,
		"GCS pecahan":         `{"source":"SOP sintetis","gcs_danger_at_or_below":7.5}`,
		"GCS di luar 3-15":    `{"source":"SOP sintetis","gcs_danger_at_or_below":2}`,
		"nyeri di luar 0-10":  `{"source":"SOP sintetis","pain_danger_at_or_above":11}`,
		"target waktu nol":    `{"source":"SOP sintetis","danger_signs":["X"],"response_target_minutes":0}`,
		"tanda ganda":         `{"source":"SOP sintetis","danger_signs":["X","X"]}`,
		"kolom asing":         `{"source":"SOP sintetis","danger_signs":["X"],"auto_level":"ATS1"}`,
		"tipe salah":          `{"source":"SOP sintetis","danger_signs":"X"}`,
		"spasi di sumber":     `{"source":" SOP sintetis","danger_signs":["X"]}`,
	}
	for name, thresholds := range bad {
		if err := validateTriageProtocolBody(triageBody(thresholds)); !errors.Is(err, errTriageThresholds) {
			t.Errorf("%s diterima", name)
		}
	}
}

func TestCheckDocumentReportsTriageThresholds(t *testing.T) {
	d := Document{StreamID: "s", Type: "clinical_template", Code: "SYN-TRIASE", Title: "Protokol sintetis", Body: triageBody(`{"source":"SOP sintetis"}`), ContentType: "application/json", Revision: 1, EffectiveAt: time.Unix(1000, 0).UTC()}
	if err := checkDocument(d); !errors.Is(err, errTriageThresholds) {
		t.Fatalf("expected triage threshold error, got %v", err)
	}
	if validDocument(d) {
		t.Fatal("validDocument accepted malformed thresholds")
	}
	d.Body = triageBody(synthThresholds)
	if err := checkDocument(d); err != nil {
		t.Fatalf("valid protocol rejected: %v", err)
	}
	d.Type = "configuration"
	d.Body = triageBody(`{"source":"x"}`)
	if err := checkDocument(d); err != nil || !strings.Contains(d.Body, "emergency_triage") {
		t.Fatalf("configuration documents must not be triage-validated: %v", err)
	}
}
