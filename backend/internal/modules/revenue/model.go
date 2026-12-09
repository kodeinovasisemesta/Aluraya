package revenue

import (
	revenueapi "aluraya/backend/internal/modules/revenue/api"
	"aluraya/backend/internal/platform/decimal"
	"encoding/json"
	"time"
)

type Guarantor struct {
	ID         string    `json:"id"`
	FacilityID string    `json:"facility_id"`
	Code       string    `json:"code"`
	Name       string    `json:"name"`
	Kind       string    `json:"kind"`
	Active     bool      `json:"active"`
	Version    int64     `json:"version"`
	CreatedBy  string    `json:"created_by"`
	UpdatedBy  string    `json:"updated_by"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

func (Guarantor) TableName() string { return "revenue.guarantors" }

type MasterVersion struct {
	ID             string     `json:"id"`
	FacilityID     string     `json:"facility_id"`
	LineageID      string     `json:"lineage_id"`
	Revision       int        `json:"revision"`
	Version        int64      `json:"version"`
	Code           string     `json:"code"`
	Name           string     `json:"name"`
	Currency       string     `json:"currency"`
	EffectiveFrom  string     `json:"effective_from" gorm:"type:date"`
	EffectiveUntil *string    `json:"effective_until" gorm:"type:date"`
	SupersededFrom *string    `json:"superseded_from" gorm:"type:date"`
	Status         string     `json:"status"`
	CreatedBy      string     `json:"created_by"`
	UpdatedBy      string     `json:"updated_by"`
	SubmittedBy    *string    `json:"submitted_by"`
	ReviewedBy     *string    `json:"reviewed_by"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
	SubmittedAt    *time.Time `json:"submitted_at"`
	ReviewedAt     *time.Time `json:"reviewed_at"`
}

func (v *MasterVersion) dates() {
	if len(v.EffectiveFrom) > 10 {
		v.EffectiveFrom = v.EffectiveFrom[:10]
	}
	for _, p := range []*string{v.EffectiveUntil, v.SupersededFrom} {
		if p != nil && len(*p) > 10 {
			*p = (*p)[:10]
		}
	}
}

type Contract struct {
	MasterVersion
	GuarantorID     string           `json:"guarantor_id"`
	CoveragePercent decimal.Decimal  `json:"coverage_percent"`
	CoverageCap     *decimal.Decimal `json:"coverage_cap"`
	DiscountPercent decimal.Decimal  `json:"discount_percent"`
	DiscountCap     *decimal.Decimal `json:"discount_cap"`
}

func (Contract) TableName() string { return "revenue.contracts" }

type Tariff struct {
	MasterVersion
	ServiceKind     string          `json:"service_kind"`
	ServiceCode     string          `json:"service_code"`
	ServiceClassID  *string         `json:"service_class_id"`
	ContractID      *string         `json:"contract_id"`
	Price           decimal.Decimal `json:"price"`
	ServiceSnapshot json.RawMessage `json:"service_snapshot,omitempty" gorm:"type:jsonb"`
	ClassSnapshot   json.RawMessage `json:"class_snapshot,omitempty" gorm:"type:jsonb"`
}

func (Tariff) TableName() string { return "revenue.tariffs" }

type Component struct {
	ServiceKind string                  `json:"service_kind"`
	ServiceCode string                  `json:"service_code"`
	Quantity    decimal.Decimal         `json:"quantity"`
	Included    bool                    `json:"included"`
	SourceRef   *revenueapi.ResourceRef `json:"source_ref,omitempty"`
}
type Package struct {
	MasterVersion
	Price      decimal.Decimal `json:"price"`
	Components []Component     `json:"components" gorm:"serializer:json;type:jsonb"`
}

func (Package) TableName() string { return "revenue.packages" }

type Quote struct {
	ID         string                   `json:"id"`
	FacilityID string                   `json:"facility_id"`
	Snapshot   revenueapi.PriceSnapshot `json:"price_snapshot" gorm:"column:price_snapshot;serializer:json;type:jsonb"`
	CreatedBy  string                   `json:"created_by"`
	CreatedAt  time.Time                `json:"created_at"`
	ExpiresAt  time.Time                `json:"expires_at"`
}

func (Quote) TableName() string { return "revenue.quotes" }

type MasterInput struct {
	Version         int64            `json:"version"`
	Code            string           `json:"code"`
	Name            string           `json:"name"`
	Currency        string           `json:"currency"`
	EffectiveFrom   string           `json:"effective_from"`
	EffectiveUntil  *string          `json:"effective_until"`
	GuarantorID     string           `json:"guarantor_id"`
	CoveragePercent string           `json:"coverage_percent"`
	CoverageCap     *string          `json:"coverage_cap"`
	DiscountPercent string           `json:"discount_percent"`
	DiscountCap     *string          `json:"discount_cap"`
	ServiceKind     string           `json:"service_kind"`
	ServiceCode     string           `json:"service_code"`
	ServiceClassID  *string          `json:"service_class_id"`
	ContractID      *string          `json:"contract_id"`
	Price           string           `json:"price"`
	Components      []ComponentInput `json:"components"`
}
type ComponentInput struct {
	ServiceKind string `json:"service_kind"`
	ServiceCode string `json:"service_code"`
	Quantity    string `json:"quantity"`
	Included    *bool  `json:"included"`
}
