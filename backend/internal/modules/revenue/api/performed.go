package api

import (
	"context"
	"gorm.io/gorm"
	"time"
)

// PerformedExamination is an internal source contract. The caller proves the
// service was performed and commits its source/evidence and charge together.
type PerformedExaminationInput struct {
	PatientID      string    `json:"patient_id"`
	SourceDomain   string    `json:"source_domain"`
	SourceKey      string    `json:"source_key"`
	ServiceCode    string    `json:"service_code"`
	Quantity       string    `json:"quantity"`
	TariffID       string    `json:"tariff_id"`
	ContractID     *string   `json:"contract_id"`
	GuarantorID    *string   `json:"guarantor_id"`
	ServiceClassID *string   `json:"service_class_id"`
	OccurredAt     time.Time `json:"occurred_at"`
}
type PerformedExaminationRecorder interface {
	CapturePerformedExamination(context.Context, *gorm.DB, string, PerformedExaminationInput, string, string) (ChargeResult, error)
}
