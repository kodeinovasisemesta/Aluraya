package governance

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"sort"
)

// Instrumen skrining keperawatan (nyeri, risiko jatuh, gizi, dll.) disimpan
// sebagai clinical_template JSON dengan purpose "nursing_screening". Butir,
// pilihan, skor dan kategori risiko ditetapkan RS lalu disahkan melalui review
// Governance. Aplikasi tidak memiliki instrumen atau skor bawaan; validasi di
// sini hanya memeriksa bentuk serta konsistensi kategori skor.

var ErrScreeningInstrument = errors.New("invalid nursing screening instrument")
var ErrScreeningAnswers = errors.New("invalid nursing screening answers")

// ScreeningSettings are the care settings an instrument may be used in.
// An instrument without "settings" stays limited to outpatient care, the only
// setting that existed before the field was introduced.
var ScreeningSettings = map[string]string{
	"outpatient": "Rawat jalan",
	"emergency":  "IGD",
	"inpatient":  "Rawat inap",
}

// ScreeningAppliesTo reports whether a published instrument may be used for an
// encounter of the given kind.
func ScreeningAppliesTo(inst ScreeningInstrument, encounterKind string) bool {
	if len(inst.Settings) == 0 {
		return encounterKind == "outpatient"
	}
	for _, v := range inst.Settings {
		if v == encounterKind {
			return true
		}
	}
	return false
}

var ScreeningDomains = map[string]string{
	"pain":       "Skrining nyeri",
	"fall_risk":  "Risiko jatuh",
	"nutrition":  "Skrining gizi",
	"functional": "Status fungsional",
	"other":      "Skrining lain",
}

type ScreeningOption struct {
	Code  string  `json:"code"`
	Label string  `json:"label"`
	Score float64 `json:"score"`
}

type ScreeningItem struct {
	Code    string            `json:"code"`
	Label   string            `json:"label"`
	Options []ScreeningOption `json:"options"`
}

type ScreeningBand struct {
	Code     string  `json:"code"`
	Label    string  `json:"label"`
	MinScore float64 `json:"min_score"`
	MaxScore float64 `json:"max_score"`
	FollowUp string  `json:"follow_up,omitempty"`
}

type ScreeningInstrument struct {
	Purpose   string          `json:"purpose"`
	Domain    string          `json:"domain"`
	Source    string          `json:"source"`
	AppliesTo string          `json:"applies_to,omitempty"`
	Settings  []string        `json:"settings,omitempty"`
	Items     []ScreeningItem `json:"items"`
	Bands     []ScreeningBand `json:"bands"`
}

// ScreeningAnswer is one chosen option; ScreeningResult is computed by the
// server from the published instrument, never trusted from the client.
type ScreeningAnswer struct {
	ItemCode   string `json:"item_code"`
	OptionCode string `json:"option_code"`
}

type ScreeningAnswerSnapshot struct {
	ItemCode    string `json:"item_code"`
	ItemLabel   string `json:"item_label"`
	OptionCode  string `json:"option_code"`
	OptionLabel string `json:"option_label"`
	Score       int    `json:"score"`
}

type ScreeningResult struct {
	Domain    string                    `json:"domain"`
	Answers   []ScreeningAnswerSnapshot `json:"answers"`
	Total     int                       `json:"total"`
	BandCode  string                    `json:"band_code"`
	BandLabel string                    `json:"band_label"`
	FollowUp  string                    `json:"follow_up,omitempty"`
	Source    string                    `json:"source"`
}

func isWhole(v, lo, hi float64) bool { return v == math.Trunc(v) && v >= lo && v <= hi }

// ParseScreeningInstrument returns ok=false when the body is not a screening
// instrument, and ErrScreeningInstrument when it is one but malformed.
func ParseScreeningInstrument(body string) (ScreeningInstrument, bool, error) {
	var inst ScreeningInstrument
	var head struct {
		Purpose string `json:"purpose"`
	}
	if json.Unmarshal([]byte(body), &head) != nil || head.Purpose != "nursing_screening" {
		return inst, false, nil
	}
	dec := json.NewDecoder(bytes.NewReader([]byte(body)))
	dec.DisallowUnknownFields()
	if dec.Decode(&inst) != nil || dec.More() {
		return inst, true, ErrScreeningInstrument
	}
	if _, ok := ScreeningDomains[inst.Domain]; !ok || !textIn(inst.Source, 5, 300) || (inst.AppliesTo != "" && !textIn(inst.AppliesTo, 2, 200)) {
		return inst, true, ErrScreeningInstrument
	}
	if inst.Settings != nil && len(inst.Settings) == 0 || len(inst.Settings) > len(ScreeningSettings) {
		return inst, true, ErrScreeningInstrument
	}
	settings := map[string]bool{}
	for _, v := range inst.Settings {
		if _, ok := ScreeningSettings[v]; !ok || settings[v] {
			return inst, true, ErrScreeningInstrument
		}
		settings[v] = true
	}
	if len(inst.Items) < 1 || len(inst.Items) > 30 || len(inst.Bands) < 1 || len(inst.Bands) > 10 {
		return inst, true, ErrScreeningInstrument
	}
	minTotal, maxTotal := 0.0, 0.0
	items := map[string]bool{}
	for _, it := range inst.Items {
		if !triageAgeCode.MatchString(it.Code) || !textIn(it.Label, 2, 300) || items[it.Code] || len(it.Options) < 2 || len(it.Options) > 20 {
			return inst, true, ErrScreeningInstrument
		}
		items[it.Code] = true
		opts := map[string]bool{}
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, o := range it.Options {
			if !triageAgeCode.MatchString(o.Code) || !textIn(o.Label, 1, 200) || opts[o.Code] || !isWhole(o.Score, 0, 100) {
				return inst, true, ErrScreeningInstrument
			}
			opts[o.Code] = true
			lo, hi = math.Min(lo, o.Score), math.Max(hi, o.Score)
		}
		minTotal += lo
		maxTotal += hi
	}
	bands := append([]ScreeningBand(nil), inst.Bands...)
	sort.Slice(bands, func(i, j int) bool { return bands[i].MinScore < bands[j].MinScore })
	codes, labels := map[string]bool{}, map[string]bool{}
	next := minTotal
	for _, b := range bands {
		if !triageAgeCode.MatchString(b.Code) || !textIn(b.Label, 2, 100) || codes[b.Code] || labels[b.Label] || !isWhole(b.MinScore, 0, 3000) || !isWhole(b.MaxScore, 0, 3000) || b.MinScore > b.MaxScore || (b.FollowUp != "" && !textIn(b.FollowUp, 2, 300)) {
			return inst, true, ErrScreeningInstrument
		}
		// Kategori harus berurutan tanpa celah atau tumpang tindih dan menutup
		// seluruh rentang skor yang mungkin.
		if b.MinScore != next {
			return inst, true, ErrScreeningInstrument
		}
		codes[b.Code], labels[b.Label] = true, true
		next = b.MaxScore + 1
	}
	if next-1 != maxTotal {
		return inst, true, ErrScreeningInstrument
	}
	return inst, true, nil
}

// ScoreScreening requires exactly one answer per item and returns the
// server-computed total and category.
func ScoreScreening(inst ScreeningInstrument, answers []ScreeningAnswer) (ScreeningResult, error) {
	r := ScreeningResult{Domain: inst.Domain, Source: inst.Source}
	if len(answers) != len(inst.Items) {
		return r, ErrScreeningAnswers
	}
	byItem := map[string]string{}
	for _, a := range answers {
		if _, dup := byItem[a.ItemCode]; dup {
			return r, ErrScreeningAnswers
		}
		byItem[a.ItemCode] = a.OptionCode
	}
	for _, it := range inst.Items {
		code, ok := byItem[it.Code]
		if !ok {
			return r, ErrScreeningAnswers
		}
		found := false
		for _, o := range it.Options {
			if o.Code == code {
				r.Answers = append(r.Answers, ScreeningAnswerSnapshot{ItemCode: it.Code, ItemLabel: it.Label, OptionCode: o.Code, OptionLabel: o.Label, Score: int(o.Score)})
				r.Total += int(o.Score)
				found = true
			}
		}
		if !found {
			return r, ErrScreeningAnswers
		}
	}
	for _, b := range inst.Bands {
		if float64(r.Total) >= b.MinScore && float64(r.Total) <= b.MaxScore {
			r.BandCode, r.BandLabel, r.FollowUp = b.Code, b.Label, b.FollowUp
			return r, nil
		}
	}
	return r, ErrScreeningInstrument
}
