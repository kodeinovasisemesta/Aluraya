// Package api exposes only published, owner-validated clinical template references.
package api

import (
	"aluraya/backend/internal/modules/governance"
	"context"
	"encoding/json"
	"gorm.io/gorm"
)

func LookupClinicalTemplate(ctx context.Context, tx *gorm.DB, facility, id string) (json.RawMessage, error) {
	return governance.LookupClinicalTemplate(ctx, tx, facility, id)
}
func ListClinicalTemplates(ctx context.Context, tx *gorm.DB, facility string, limit, offset int) ([]json.RawMessage, error) {
	return governance.ListClinicalTemplates(ctx, tx, facility, limit, offset)
}

// Instrumen skrining keperawatan terbit: format dan perhitungan skor milik Governance.
type ScreeningInstrument = governance.ScreeningInstrument
type ScreeningAnswer = governance.ScreeningAnswer
type ScreeningResult = governance.ScreeningResult

var ErrScreeningAnswers = governance.ErrScreeningAnswers

func ParseScreeningInstrument(body string) (ScreeningInstrument, bool, error) {
	return governance.ParseScreeningInstrument(body)
}
func ScoreScreening(inst ScreeningInstrument, answers []ScreeningAnswer) (ScreeningResult, error) {
	return governance.ScoreScreening(inst, answers)
}
func ScreeningAppliesTo(inst ScreeningInstrument, encounterKind string) bool {
	return governance.ScreeningAppliesTo(inst, encounterKind)
}
