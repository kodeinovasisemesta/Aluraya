package governance

import (
	"errors"
	"strings"
	"testing"
)

// Butir dan skor sintetis untuk menguji format, bukan instrumen klinis.
func instrument(bands string) string {
	return `{"purpose":"nursing_screening","domain":"pain","source":"Instrumen sintetis uji","items":[{"code":"Q1","label":"Butir sintetis","options":[{"code":"A","label":"A","score":0},{"code":"B","label":"B","score":4}]},{"code":"Q2","label":"Butir sintetis 2","options":[{"code":"A","label":"A","score":1},{"code":"B","label":"B","score":2}]}],"bands":` + bands + `}`
}

const goodBands = `[{"code":"HIGH","label":"Tinggi sintetis","min_score":3,"max_score":6},{"code":"LOW","label":"Rendah sintetis","min_score":1,"max_score":2}]`

func TestScreeningInstrumentAccepted(t *testing.T) {
	inst, ok, err := ParseScreeningInstrument(instrument(goodBands))
	if !ok || err != nil || inst.Domain != "pain" {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if _, ok, err := ParseScreeningInstrument(`{"purpose":"emergency_triage"}`); ok || err != nil {
		t.Fatal("non-screening body must be ignored")
	}
	r, err := ScoreScreening(inst, []ScreeningAnswer{{"Q1", "B"}, {"Q2", "A"}})
	if err != nil || r.Total != 5 || r.BandCode != "HIGH" {
		t.Fatalf("score %+v err %v", r, err)
	}
	r, err = ScoreScreening(inst, []ScreeningAnswer{{"Q2", "A"}, {"Q1", "A"}})
	if err != nil || r.Total != 1 || r.BandCode != "LOW" {
		t.Fatalf("score %+v err %v", r, err)
	}
}

func TestScreeningInstrumentRejected(t *testing.T) {
	bad := map[string]string{
		"celah kategori":       instrument(`[{"code":"L","label":"Rendah","min_score":1,"max_score":2},{"code":"H","label":"Tinggi","min_score":4,"max_score":6}]`),
		"kategori tumpang":     instrument(`[{"code":"L","label":"Rendah","min_score":1,"max_score":3},{"code":"H","label":"Tinggi","min_score":3,"max_score":6}]`),
		"tidak menutup maks":   instrument(`[{"code":"L","label":"Rendah","min_score":1,"max_score":5}]`),
		"mulai bukan skor min": instrument(`[{"code":"L","label":"Rendah","min_score":0,"max_score":6}]`),
		"kode kategori ganda":  instrument(`[{"code":"L","label":"Rendah","min_score":1,"max_score":2},{"code":"L","label":"Tinggi","min_score":3,"max_score":6}]`),
		"domain asing":         strings.Replace(instrument(goodBands), `"pain"`, `"mood"`, 1),
		"tanpa sumber":         strings.Replace(instrument(goodBands), `"Instrumen sintetis uji"`, `""`, 1),
		"skor pecahan":         strings.Replace(instrument(goodBands), `"score":4`, `"score":4.5`, 1),
		"skor negatif":         strings.Replace(instrument(goodBands), `"score":4`, `"score":-1`, 1),
		"satu pilihan saja":    `{"purpose":"nursing_screening","domain":"pain","source":"Instrumen sintetis","items":[{"code":"Q1","label":"Butir","options":[{"code":"A","label":"A","score":0}]}],"bands":[{"code":"L","label":"Rendah","min_score":0,"max_score":0}]}`,
		"kolom asing":          strings.Replace(instrument(goodBands), `"domain"`, `"auto_order":"x","domain"`, 1),
		"settings kosong":      strings.Replace(instrument(goodBands), `"domain"`, `"settings":[],"domain"`, 1),
		"settings asing":       strings.Replace(instrument(goodBands), `"domain"`, `"settings":["icu"],"domain"`, 1),
		"settings ganda":       strings.Replace(instrument(goodBands), `"domain"`, `"settings":["inpatient","inpatient"],"domain"`, 1),
		"pilihan kode ganda":   strings.Replace(instrument(goodBands), `{"code":"B","label":"B","score":4}`, `{"code":"A","label":"B","score":4}`, 1),
	}
	for name, body := range bad {
		if _, ok, err := ParseScreeningInstrument(body); !ok || !errors.Is(err, ErrScreeningInstrument) {
			t.Errorf("%s diterima (ok=%v err=%v)", name, ok, err)
		}
	}
	inst, _, _ := ParseScreeningInstrument(instrument(goodBands))
	for name, answers := range map[string][]ScreeningAnswer{
		"kurang": {{"Q1", "A"}},
		"ganda":  {{"Q1", "A"}, {"Q1", "B"}},
		"asing":  {{"Q1", "A"}, {"Q2", "Z"}},
		"lebih":  {{"Q1", "A"}, {"Q2", "A"}, {"Q3", "A"}},
	} {
		if _, err := ScoreScreening(inst, answers); err == nil {
			t.Errorf("jawaban %s diterima", name)
		}
	}
}

func TestCheckDocumentReportsScreening(t *testing.T) {
	d := Document{Type: "clinical_template", Code: "SYN-SKRINING", Title: "Instrumen sintetis", ContentType: "application/json", Body: instrument(`[]`)}
	if err := checkDocument(d); !errors.Is(err, ErrScreeningInstrument) {
		t.Fatalf("got %v", err)
	}
	d.Body = instrument(goodBands)
	if err := checkDocument(d); err != nil {
		t.Fatal(err)
	}
}

func TestScreeningSettings(t *testing.T) {
	plain, _, _ := ParseScreeningInstrument(instrument(goodBands))
	if !ScreeningAppliesTo(plain, "outpatient") || ScreeningAppliesTo(plain, "emergency") || ScreeningAppliesTo(plain, "inpatient") {
		t.Fatal("instrumen tanpa settings harus khusus rawat jalan")
	}
	both, ok, err := ParseScreeningInstrument(strings.Replace(instrument(goodBands), `"domain"`, `"settings":["emergency","inpatient"],"domain"`, 1))
	if !ok || err != nil {
		t.Fatalf("settings sah ditolak: %v", err)
	}
	if ScreeningAppliesTo(both, "outpatient") || !ScreeningAppliesTo(both, "emergency") || !ScreeningAppliesTo(both, "inpatient") {
		t.Fatal("settings tidak dihormati")
	}
}
