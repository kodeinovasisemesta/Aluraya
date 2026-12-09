package governance

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	masterapi "aluraya/backend/internal/modules/master/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/outbox"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"strings"
	"time"
)

type AdverseReportInput struct {
	SourceKey, UnitID, PatientID, EncounterID, Summary, Description, Severity, EvidenceRef string
	OccurredAt                                                                             time.Time
}
type AdverseReportReceipt struct {
	CaseID   string `json:"case_id"`
	Status   string `json:"status"`
	Priority string `json:"priority"`
	Severity string `json:"severity"`
	Replayed bool   `json:"replayed"`
}
type adverseSource struct {
	FacilityID, SourceKey, PayloadHash, PatientID, EncounterID string
	Result                                                     json.RawMessage `gorm:"type:jsonb"`
	CreatedAt                                                  time.Time
}

func (adverseSource) TableName() string { return "quality.adverse_sources" }
func RecordAdverseReport(ctx context.Context, tx *gorm.DB, facility, actor string, in AdverseReportInput, request string) (AdverseReportReceipt, error) {
	var result AdverseReportReceipt
	if tx == nil || tx.Statement == nil {
		return result, errInvalid
	}
	if _, ok := tx.Statement.ConnPool.(gorm.TxCommitter); !ok {
		return result, errInvalid
	}
	if !uuid.MatchString(in.SourceKey) || !uuid.MatchString(in.PatientID) || !uuid.MatchString(in.EncounterID) || !uuid.MatchString(in.UnitID) || len(strings.TrimSpace(in.Summary)) < 3 || len(in.Summary) > 200 || len(strings.TrimSpace(in.Description)) < 5 || len(in.Description) > 10000 || len(in.EvidenceRef) < 3 || len(in.EvidenceRef) > 500 || in.OccurredAt.IsZero() || in.OccurredAt.After(time.Now().Add(5*time.Minute)) {
		return result, errInvalid
	}
	priority := "normal"
	switch in.Severity {
	case "low":
		priority = "low"
	case "moderate":
	case "high", "critical":
		priority = "high"
	default:
		return result, errInvalid
	}
	if err := identityapi.ValidateUser(ctx, tx, facility, actor); err != nil {
		return result, err
	}
	if _, err := masterapi.LookupSchedulingUnit(ctx, tx, facility, in.UnitID); err != nil {
		return result, err
	}
	in.OccurredAt = in.OccurredAt.UTC()
	raw, err := json.Marshal(in)
	if err != nil {
		return result, err
	}
	sum := sha256.Sum256(raw)
	hash := hex.EncodeToString(sum[:])
	if err = tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?,0))", "quality-adverse:"+strings.ToLower(facility)+":"+in.SourceKey).Error; err != nil {
		return result, err
	}
	var prior adverseSource
	err = tx.Where("facility_id=? AND source_key=?", facility, in.SourceKey).Take(&prior).Error
	if err == nil {
		if prior.PayloadHash != hash {
			return result, errConflict
		}
		if err = json.Unmarshal(prior.Result, &result); err != nil {
			return result, err
		}
		result.Replayed = true
		return result, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return result, err
	}
	id, err := audit.NewID()
	if err != nil {
		return result, err
	}
	now := time.Now().UTC()
	c := Case{ID: id, FacilityID: facility, UnitID: in.UnitID, Type: "incident", Title: strings.TrimSpace(in.Summary), Description: in.Description, Priority: priority, OccurredAt: in.OccurredAt, ReportedBy: actor, Status: "open", Version: 1, CreatedAt: now, UpdatedAt: now}
	if err = tx.Create(&c).Error; err != nil {
		return result, err
	}
	result = AdverseReportReceipt{CaseID: c.ID, Status: c.Status, Priority: c.Priority, Severity: in.Severity}
	data, err := json.Marshal(result)
	if err != nil {
		return result, err
	}
	if err = tx.Create(&adverseSource{FacilityID: facility, SourceKey: in.SourceKey, PayloadHash: hash, PatientID: in.PatientID, EncounterID: in.EncounterID, Result: data, CreatedAt: now}).Error; err != nil {
		return result, err
	}
	if err = audit.Record(ctx, tx, audit.Event{ActorID: &actor, FacilityID: &facility, Action: "quality.adverse.reported", ObjectType: "quality_case", ObjectID: c.ID, RequestID: request, Outcome: "success"}); err != nil {
		return result, err
	}
	_, err = outbox.Enqueue(ctx, tx, outbox.Input{FacilityID: facility, Kind: "quality.adverse.reported.v1", SourceKey: c.ID, Payload: json.RawMessage(`{"case_id":"` + c.ID + `","status":"open"}`)})
	return result, err
}
