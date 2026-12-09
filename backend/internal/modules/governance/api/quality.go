package api

import (
	"aluraya/backend/internal/modules/governance"
	"context"
	"gorm.io/gorm"
	"time"
)

type AdverseReportInput struct {
	SourceKey, UnitID, PatientID, EncounterID, Summary, Description, Severity, EvidenceRef string
	OccurredAt                                                                             time.Time
}
type AdverseReportReceipt = governance.AdverseReportReceipt

func RecordAdverseReport(ctx context.Context, tx *gorm.DB, facility, actor string, in AdverseReportInput, request string) (AdverseReportReceipt, error) {
	return governance.RecordAdverseReport(ctx, tx, facility, actor, governance.AdverseReportInput{SourceKey: in.SourceKey, UnitID: in.UnitID, PatientID: in.PatientID, EncounterID: in.EncounterID, Summary: in.Summary, Description: in.Description, Severity: in.Severity, EvidenceRef: in.EvidenceRef, OccurredAt: in.OccurredAt}, request)
}
