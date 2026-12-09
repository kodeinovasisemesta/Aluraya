// Package api defines contracts for verified future clinical source modules.
// Implementations require an actual caller SQL transaction. Callers authorize
// their source operation and propagate every error; a source label is not proof
// that a clinical action occurred and no HTTP endpoint exposes these recorders.
package api

import (
	"context"
	"gorm.io/gorm"
	"time"
)

type TaskTransition struct {
	TaskID          string `json:"task_id"`
	ExpectedVersion int64  `json:"expected_version"`
	Status          string `json:"status"`
	SourceDomain    string `json:"source_domain"`
	SourceKey       string `json:"source_key"`
	SourceRevision  int64  `json:"source_revision"`
}
type TaskResult struct {
	TaskID   string `json:"task_id"`
	Version  int64  `json:"version"`
	Status   string `json:"status"`
	Replayed bool   `json:"replayed"`
}
type TaskRecorder interface {
	RecordTaskTransition(context.Context, *gorm.DB, string, TaskTransition, string, string) (TaskResult, error)
}
type CriticalInput struct {
	EncounterID    string    `json:"encounter_id"`
	OrderID        string    `json:"order_id"`
	SourceDomain   string    `json:"source_domain"`
	SourceKey      string    `json:"source_key"`
	SourceRevision int64     `json:"source_revision"`
	Summary        string    `json:"summary"`
	OccurredAt     time.Time `json:"occurred_at"`
}
type CriticalReceipt struct {
	CriticalID string    `json:"critical_id"`
	ReceivedAt time.Time `json:"received_at"`
	Replayed   bool      `json:"replayed"`
}
type CriticalRecorder interface {
	RecordCritical(context.Context, *gorm.DB, string, CriticalInput, string, string) (CriticalReceipt, error)
}
