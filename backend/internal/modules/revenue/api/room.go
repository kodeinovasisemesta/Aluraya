package api

import (
	"context"
	"encoding/json"
	"gorm.io/gorm"
	"time"
)

// OccupiedRoomInput is sent only by the actual ADT owner inside its transaction.
// Reservation time is not occupancy. Quantity is derived by an approved policy
// from the closed physical stay; a browser cannot call this contract directly.
type OccupiedRoomInput struct {
	StayID, EncounterID, PatientID, ServiceCode, ServiceClassID, PolicyID, Quantity, TariffID string
	ContractID, GuarantorID                                                                   *string
	OccupiedAt, ExitedAt, OccurredAt                                                          time.Time
	SourceSnapshot                                                                            json.RawMessage
}
type OccupiedRoomRecorder interface {
	CaptureOccupiedRoom(context.Context, *gorm.DB, string, OccupiedRoomInput, string, string) (ChargeResult, error)
}
