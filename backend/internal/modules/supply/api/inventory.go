// Package api exposes transactional inventory operations to trusted source modules.
// Callers must authorize their own source action, use the same real SQL transaction,
// and propagate every error. Quantities are already in item base units; no rounding
// or implicit clinical/unit conversion is performed.
package api

import (
	"context"
	"gorm.io/gorm"
)

type Command struct {
	SourceDomain    string `json:"source_domain"`
	SourceKey       string `json:"source_key"`
	SourceRevision  int64  `json:"source_revision"`
	BatchID         string `json:"batch_id"`
	LocationID      string `json:"location_id"`
	ReservationID   string `json:"reservation_id"`
	IssueMovementID string `json:"issue_movement_id"`
	BaseQuantity    string `json:"base_quantity"`
	Reason          string `json:"reason"`
	EvidenceRef     string `json:"evidence_ref"`
	ExpectedVersion int64  `json:"expected_version"`
}
type Result struct {
	ReservationID string `json:"reservation_id,omitempty"`
	MovementID    string `json:"movement_id,omitempty"`
	BatchID       string `json:"batch_id"`
	LocationID    string `json:"location_id"`
	Version       int64  `json:"version"`
	Replayed      bool   `json:"replayed"`
}
type Recorder interface {
	Reserve(context.Context, *gorm.DB, string, string, Command, string) (Result, error)
	Release(context.Context, *gorm.DB, string, string, Command, string) (Result, error)
	Issue(context.Context, *gorm.DB, string, string, Command, string) (Result, error)
	Return(context.Context, *gorm.DB, string, string, Command, string) (Result, error)
}
