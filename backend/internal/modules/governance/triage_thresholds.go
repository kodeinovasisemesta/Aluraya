package governance

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"regexp"
	"strings"
)

// Ambang tanda bahaya triase disimpan di protokol triase (clinical_template
// JSON, purpose "emergency_triage") pada objek opsional "danger_thresholds".
// Angka-angkanya ditetapkan RS dan disahkan melalui review Governance; aplikasi
// tidak memiliki angka bawaan. Validasi ini hanya memeriksa bentuk dan batas
// masuk akal, bukan kebenaran klinis nilainya.

var errTriageThresholds = errors.New("invalid triage danger thresholds")

var triageAgeCode = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)

// Rentang masuk akal per tanda vital untuk menolak salah ketik, bukan ambang klinis.
var triageVitalBounds = map[string][2]float64{
	"systolic_bp":      {0, 300},
	"diastolic_bp":     {0, 200},
	"heart_rate":       {0, 300},
	"respiratory_rate": {0, 100},
	"temperature":      {25, 45},
	"spo2":             {0, 100},
}

type triageRange struct {
	Min *float64 `json:"min"`
	Max *float64 `json:"max"`
}

type triageAgeGroup struct {
	Code   string                 `json:"code"`
	Label  string                 `json:"label"`
	Vitals map[string]triageRange `json:"vitals"`
}

type triageDangerThresholds struct {
	Source                string           `json:"source"`
	AgeGroups             []triageAgeGroup `json:"age_groups"`
	GCSDangerAtOrBelow    *float64         `json:"gcs_danger_at_or_below"`
	PainDangerAtOrAbove   *float64         `json:"pain_danger_at_or_above"`
	ResponseTargetMinutes *float64         `json:"response_target_minutes"`
	DangerSigns           []string         `json:"danger_signs"`
}

func wholeIn(v *float64, lo, hi float64) bool {
	return v == nil || (*v == math.Trunc(*v) && *v >= lo && *v <= hi)
}

func textIn(v string, lo, hi int) bool {
	t := strings.TrimSpace(v)
	return t == v && len([]rune(t)) >= lo && len([]rune(t)) <= hi
}

// validateTriageProtocolBody memeriksa protokol triase. Body JSON lain, atau
// protokol tanpa danger_thresholds, tidak terpengaruh.
func validateTriageProtocolBody(body string) error {
	var head struct {
		Purpose         string          `json:"purpose"`
		DangerThreshold json.RawMessage `json:"danger_thresholds"`
	}
	if json.Unmarshal([]byte(body), &head) != nil || head.Purpose != "emergency_triage" || len(head.DangerThreshold) == 0 || string(head.DangerThreshold) == "null" {
		return nil
	}
	var t triageDangerThresholds
	dec := json.NewDecoder(bytes.NewReader(head.DangerThreshold))
	dec.DisallowUnknownFields()
	if dec.Decode(&t) != nil || dec.More() {
		return errTriageThresholds
	}
	if !textIn(t.Source, 5, 300) || len(t.AgeGroups) > 10 || len(t.DangerSigns) > 100 {
		return errTriageThresholds
	}
	if !wholeIn(t.GCSDangerAtOrBelow, 3, 15) || !wholeIn(t.PainDangerAtOrAbove, 0, 10) || !wholeIn(t.ResponseTargetMinutes, 1, 120) {
		return errTriageThresholds
	}
	rules := 0
	codes, labels := map[string]bool{}, map[string]bool{}
	for _, g := range t.AgeGroups {
		if !triageAgeCode.MatchString(g.Code) || !textIn(g.Label, 2, 100) || codes[g.Code] || labels[g.Label] || len(g.Vitals) == 0 {
			return errTriageThresholds
		}
		codes[g.Code], labels[g.Label] = true, true
		for code, r := range g.Vitals {
			b, ok := triageVitalBounds[code]
			if !ok || (r.Min == nil && r.Max == nil) {
				return errTriageThresholds
			}
			for _, v := range []*float64{r.Min, r.Max} {
				if v != nil && (math.IsNaN(*v) || *v < b[0] || *v > b[1] || math.Abs(math.Round(*v*10)-*v*10) > 1e-6) {
					return errTriageThresholds
				}
			}
			if r.Min != nil && r.Max != nil && *r.Min >= *r.Max {
				return errTriageThresholds
			}
			rules++
		}
	}
	signs := map[string]bool{}
	for _, s := range t.DangerSigns {
		if !textIn(s, 1, 120) || signs[s] {
			return errTriageThresholds
		}
		signs[s] = true
		rules++
	}
	if t.GCSDangerAtOrBelow != nil {
		rules++
	}
	if t.PainDangerAtOrAbove != nil {
		rules++
	}
	if rules == 0 {
		return errTriageThresholds
	}
	return nil
}
