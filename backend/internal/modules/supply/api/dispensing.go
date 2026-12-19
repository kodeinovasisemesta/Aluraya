package api

import (
	"aluraya/backend/internal/platform/decimal"
	"encoding/json"
)

type DispensingStock struct {
	ItemID           string          `json:"item_id"`
	BatchID          string          `json:"batch_id"`
	LocationID       string          `json:"location_id"`
	ItemCode         string          `json:"item_code"`
	ItemName         string          `json:"item_name,omitempty"`
	BatchCode        string          `json:"batch_code"`
	LocationCode     string          `json:"location_code"`
	BaseUnit         string          `json:"base_unit"`
	DispenseUnit     string          `json:"dispense_unit"`
	ConversionFactor string          `json:"conversion_factor"`
	SourceSnapshot   json.RawMessage `json:"source_snapshot"`
	Available        decimal.Decimal `json:"available"`
	OnHand           decimal.Decimal `json:"on_hand"`
	Reserved         decimal.Decimal `json:"reserved"`
	ExpiresOn        *string         `json:"expires_on"`
	Status           string          `json:"status"`
	Blocked          bool            `json:"blocked"`
	BalanceVersion   int64           `json:"balance_version"`
	BatchVersion     int64           `json:"batch_version"`
}
type BatchReceipt struct {
	BatchID string `json:"batch_id"`
	Status  string `json:"status"`
	Version int64  `json:"version"`
}
type DestroyInput struct {
	SourceKey, BatchID, LocationID, BaseQuantity, Reason, EvidenceRef string
	ExpectedVersion                                                   int64
}
