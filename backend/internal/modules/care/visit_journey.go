package care

import (
	"context"
	"time"

	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	revenueapi "aluraya/backend/internal/modules/revenue/api"
	"gorm.io/gorm"
)

// visitCareItemLimit bounds the item list in the patient journey. Counts
// always cover every row of the encounter.
const visitCareItemLimit = 50

// VisitCareItems summarizes nurse-recorded procedures and consumables (G6a, G6b)
// for one encounter, plus the charge references of rows that received a charge.
// A cancelled row keeps its charge reference so billing can show the reversal.
// The caller has already checked access to this encounter.
func VisitCareItems(ctx context.Context, tx *gorm.DB, facility, encounter string) (*frontdeskapi.VisitCareItems, []revenueapi.VisitChargeRef, error) {
	var rows []struct {
		ID, Kind, Name, Unit, Status, ChargeID string
		Quantity                               string
		OccurredAt                             time.Time
	}
	err := tx.WithContext(ctx).Raw(`SELECT id::text, 'procedure' AS kind, name, '' AS unit, status,
		COALESCE(charge_id::text,'') AS charge_id, quantity::text AS quantity, occurred_at
		FROM care.nursing_procedures WHERE facility_id=? AND encounter_id=?
		UNION ALL
		SELECT id::text, 'consumable', item_name, base_unit, status,
		COALESCE(charge_id::text,''), quantity::text, occurred_at
		FROM care.consumable_uses WHERE facility_id=? AND encounter_id=?
		ORDER BY occurred_at DESC, id`, facility, encounter, facility, encounter).Scan(&rows).Error
	if err != nil {
		return nil, nil, err
	}
	result := &frontdeskapi.VisitCareItems{Items: []frontdeskapi.VisitCareItem{}}
	refs := make([]revenueapi.VisitChargeRef, 0, len(rows))
	for _, row := range rows {
		if row.ChargeID != "" {
			domain := nursingProcedureDomain
			if row.Kind == "consumable" {
				domain = consumableDomain
			}
			refs = append(refs, revenueapi.VisitChargeRef{SourceDomain: domain, SourceKey: row.ID, ChargeID: row.ChargeID})
		}
		if row.Status == "cancelled" {
			result.Cancelled++
			continue
		}
		if row.Kind == "consumable" {
			result.Consumables++
		} else {
			result.Procedures++
		}
		if row.ChargeID == "" {
			result.Unpriced++
		}
		if len(result.Items) < visitCareItemLimit {
			result.Items = append(result.Items, frontdeskapi.VisitCareItem{Kind: row.Kind, Name: row.Name,
				Quantity: trimQuantity(row.Quantity), Unit: row.Unit, OccurredAt: row.OccurredAt, Priced: row.ChargeID != ""})
		}
	}
	if len(rows) == 0 {
		return nil, refs, nil
	}
	return result, refs, nil
}

// trimQuantity turns numeric(12,4) text such as "2.0000" into "2" and "1.5000" into "1.5".
func trimQuantity(v string) string {
	for i := 0; i < len(v); i++ {
		if v[i] != '.' {
			continue
		}
		end := len(v)
		for end > i+1 && v[end-1] == '0' {
			end--
		}
		if end == i+1 {
			end = i
		}
		return v[:end]
	}
	return v
}
