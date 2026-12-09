package api

import (
	"encoding/json"
	"time"
)

type ADTBedReference struct {
	BedID       string          `json:"bed_id"`
	RoomID      string          `json:"room_id"`
	UnitID      string          `json:"unit_id"`
	BedCode     string          `json:"bed_code"`
	RoomCode    string          `json:"room_code"`
	UnitCode    string          `json:"unit_code"`
	BedVersion  int64           `json:"bed_version"`
	RoomVersion int64           `json:"room_version"`
	UnitVersion int64           `json:"unit_version"`
	Snapshot    json.RawMessage `json:"snapshot"`
}
type ADTClassReference struct {
	ID       string          `json:"id"`
	Code     string          `json:"code"`
	Name     string          `json:"name"`
	Version  int64           `json:"version"`
	Snapshot json.RawMessage `json:"snapshot"`
}
type ADTRoomChargeInput struct {
	StayID, EpisodeID, PatientID, RoomCode, ServiceClassID, PolicyID, Quantity, TariffID string
	Reason, EvidenceRef                                                                  string
	ContractID, GuarantorID                                                              *string
	OccupiedAt, ExitedAt, OccurredAt                                                     time.Time
	SourceSnapshot                                                                       json.RawMessage
}
