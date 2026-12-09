package care

import (
	"math/big"
	"regexp"
	"strings"
	"time"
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

type NursingAssessment struct {
	Complaint      string            `json:"complaint"`
	Vitals         []AssessmentVital `json:"vitals"`
	Allergy        AssessmentAllergy `json:"allergy"`
	RecordedByName string            `json:"recorded_by_name,omitempty"`
}

var vitalNumber = regexp.MustCompile(`^(?:0|[1-9][0-9]{0,3})(?:\.[0-9]{1,2})?$`)

func validateAssessment(a *NursingAssessment, registered, now time.Time) error {
	if a == nil {
		return nil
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
