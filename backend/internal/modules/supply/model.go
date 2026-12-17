package supply

import (
	"aluraya/backend/internal/platform/decimal"
	"encoding/json"
	"gorm.io/gorm"
	"time"
)

type Item struct {
	ID               string          `json:"id"`
	FacilityID       string          `json:"facility_id"`
	Code             string          `json:"code"`
	Name             string          `json:"name"`
	Kind             string          `json:"kind"`
	BaseUnit         string          `json:"base_unit"`
	DispenseUnit     string          `json:"dispense_unit"`
	ConversionFactor string          `json:"conversion_factor"`
	SerialTracked    bool            `json:"serial_tracked"`
	ExpiryRequired   bool            `json:"expiry_required"`
	SourceSnapshot   json.RawMessage `json:"source_snapshot" gorm:"type:jsonb"`
	Active           bool            `json:"active"`
	Version          int64           `json:"version"`
	CreatedBy        string          `json:"created_by"`
	CreatedAt        time.Time       `json:"created_at"`
	UpdatedAt        time.Time       `json:"updated_at"`
}

func (Item) TableName() string { return "supply.items" }

type Location struct {
	ID                string          `json:"id"`
	FacilityID        string          `json:"facility_id"`
	WarehouseID       string          `json:"warehouse_id"`
	Code              string          `json:"code"`
	Name              string          `json:"name"`
	WarehouseSnapshot json.RawMessage `json:"warehouse_snapshot" gorm:"type:jsonb"`
	Active            bool            `json:"active"`
	Version           int64           `json:"version"`
	CreatedBy         string          `json:"created_by"`
	CreatedAt         time.Time       `json:"created_at"`
	UpdatedAt         time.Time       `json:"updated_at"`
}

func (Location) TableName() string { return "supply.locations" }

type Batch struct {
	ID           string    `json:"id"`
	FacilityID   string    `json:"facility_id"`
	ItemID       string    `json:"item_id"`
	Code         string    `json:"code"`
	SerialNumber string    `json:"serial_number"`
	ExpiresOn    *string   `json:"expires_on" gorm:"type:date"`
	Status       string    `json:"status"`
	Version      int64     `json:"version"`
	CreatedBy    string    `json:"created_by"`
	StatusBy     string    `json:"status_by"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func (Batch) TableName() string { return "supply.batches" }
func (b *Batch) AfterFind(_ *gorm.DB) error {
	if b.ExpiresOn != nil && len(*b.ExpiresOn) > 10 {
		value := (*b.ExpiresOn)[:10]
		b.ExpiresOn = &value
	}
	return nil
}

type Balance struct {
	ID         string          `json:"id"`
	FacilityID string          `json:"facility_id"`
	ItemID     string          `json:"item_id"`
	BatchID    string          `json:"batch_id"`
	LocationID string          `json:"location_id"`
	OnHand     decimal.Decimal `json:"on_hand"`
	Reserved   decimal.Decimal `json:"reserved"`
	Version    int64           `json:"version"`
	UpdatedAt  time.Time       `json:"updated_at"`
}

func (Balance) TableName() string { return "supply.balances" }

type BalanceView struct {
	ItemKind      string `json:"item_kind"`
	BatchVersion  int64  `json:"batch_version"`
	AssetPurchase bool   `json:"asset_purchase"`
	SerialNumber  string `json:"serial_number"`
	Balance
	Available    decimal.Decimal `json:"available"`
	Blocked      bool            `json:"blocked"`
	BatchCode    string          `json:"batch_code"`
	ItemCode     string          `json:"item_code"`
	ItemName     string          `json:"item_name"`
	LocationCode string          `json:"location_code"`
	BaseUnit     string          `json:"base_unit"`
	BatchStatus  string          `json:"batch_status"`
	ExpiresOn    *string         `json:"expires_on"`
}
type Movement struct {
	ID              string          `json:"id"`
	FacilityID      string          `json:"facility_id"`
	ItemID          string          `json:"item_id"`
	BatchID         string          `json:"batch_id"`
	LocationID      string          `json:"location_id"`
	Kind            string          `json:"kind"`
	Delta           decimal.Decimal `json:"delta"`
	GroupID         string          `json:"group_id"`
	SourceDomain    string          `json:"source_domain"`
	SourceKey       string          `json:"source_key"`
	SourceRevision  int64           `json:"source_revision"`
	Leg             string          `json:"leg"`
	IssueMovementID *string         `json:"issue_movement_id"`
	EvidenceRef     string          `json:"evidence_ref"`
	Reason          string          `json:"reason"`
	CutoffAt        *time.Time      `json:"cutoff_at"`
	OccurredAt      time.Time       `json:"occurred_at"`
	CreatedBy       string          `json:"created_by"`
	CreatedAt       time.Time       `json:"created_at"`
}

func (Movement) TableName() string { return "supply.movements" }

type Reservation struct {
	ID             string          `json:"id"`
	FacilityID     string          `json:"facility_id"`
	BatchID        string          `json:"batch_id"`
	LocationID     string          `json:"location_id"`
	BaseQuantity   decimal.Decimal `json:"base_quantity"`
	Status         string          `json:"status"`
	SourceDomain   string          `json:"source_domain"`
	SourceKey      string          `json:"source_key"`
	SourceRevision int64           `json:"source_revision"`
	Version        int64           `json:"version"`
	CreatedBy      string          `json:"created_by"`
	CreatedAt      time.Time       `json:"created_at"`
	UpdatedAt      time.Time       `json:"updated_at"`
}

func (Reservation) TableName() string { return "supply.reservations" }

type StockDocument struct {
	ID                  string           `json:"id"`
	FacilityID          string           `json:"facility_id"`
	BatchID             string           `json:"batch_id"`
	LocationID          string           `json:"location_id"`
	BalanceVersion      int64            `json:"balance_version"`
	BatchVersion        int64            `json:"batch_version"`
	ExpectedQuantity    decimal.Decimal  `json:"expected_quantity"`
	ReservedQuantity    *decimal.Decimal `json:"reserved_quantity"`
	Status              string           `json:"status"`
	Version             int64            `json:"version"`
	CreatedBy           string           `json:"created_by"`
	CreatedAt           time.Time        `json:"created_at"`
	Reason              string           `json:"reason"`
	EvidenceRef         string           `json:"evidence_ref"`
	ApprovedBy          *string          `json:"approved_by,omitempty"`
	ApprovedAt          *time.Time       `json:"approved_at,omitempty"`
	DecidedBy           *string          `json:"decided_by,omitempty"`
	DecidedAt           *time.Time       `json:"decided_at,omitempty"`
	DecisionReason      *string          `json:"decision_reason,omitempty"`
	DecisionEvidenceRef *string          `json:"decision_evidence_ref,omitempty"`
	MovementID          *string          `json:"movement_id,omitempty"`
}

type Count struct {
	StockDocument
	CountedQuantity *decimal.Decimal `json:"counted_quantity"`
	CountedAt       *time.Time       `json:"counted_at"`
}

func (Count) TableName() string { return "supply.counts" }

type Disposal struct {
	StockDocument
	DocumentNumber string          `json:"document_number"`
	WitnessRef     string          `json:"witness_ref"`
	BaseQuantity   decimal.Decimal `json:"base_quantity"`
}

func (Disposal) TableName() string { return "supply.disposals" }

type History struct {
	ID          string          `json:"id"`
	FacilityID  string          `json:"facility_id"`
	ObjectType  string          `json:"object_type"`
	ObjectID    string          `json:"object_id"`
	Version     int64           `json:"version"`
	Action      string          `json:"action"`
	Snapshot    json.RawMessage `json:"snapshot" gorm:"type:jsonb"`
	ActorID     string          `json:"actor_id"`
	Reason      string          `json:"reason"`
	EvidenceRef string          `json:"evidence_ref"`
	OccurredAt  time.Time       `json:"occurred_at"`
}

func (History) TableName() string { return "supply.history" }
