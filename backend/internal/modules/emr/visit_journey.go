package emr

import (
	"context"

	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	revenueapi "aluraya/backend/internal/modules/revenue/api"
	"gorm.io/gorm"
)

// VisitOrderProgress is called inside the visit summary transaction. The full
// projection requires a successful DPJP read of the same encounter. Other
// staff see only submitted work in their own modalities, never drafts.
func (s *Service) VisitOrderProgress(ctx context.Context, tx *gorm.DB, p identityapi.Principal, encounter string, doctor bool, modalities []string) ([]frontdeskapi.VisitOrderGroup, error) {
	doctor = doctor && p.HasPermission("emr.read")
	kinds := append([]string{}, modalities...)
	if doctor {
		kinds = []string{"procedure", "lab", "radiology", "prescription"}
	} else if p.HasPermission("pharmacy.dispensing.read") {
		kinds = append(kinds, "prescription")
	}
	if len(kinds) == 0 {
		return nil, nil
	}
	var rows []frontdeskapi.VisitOrderGroup
	err := tx.WithContext(ctx).Raw(`SELECT CASE WHEN o.kind='consultation' THEN 'procedure' ELSE o.kind END AS kind,
		count(*) AS total,
		count(*) FILTER(WHERE o.status='submitted' AND t.status='completed') AS completed,
		count(*) FILTER(WHERE o.status='cancelled' OR (o.status='submitted' AND t.status='cancelled')) AS cancelled,
		count(*) FILTER(WHERE o.status='draft') AS draft
		FROM emr.orders o
		LEFT JOIN emr.order_tasks t ON t.facility_id=o.facility_id AND t.encounter_id=o.encounter_id AND t.order_id=o.id
		WHERE o.facility_id=? AND o.encounter_id=? AND
		(? OR (o.kind IN ? AND o.status<>'draft' AND o.submitted_at IS NOT NULL))
		GROUP BY 1`, p.FacilityID, encounter, doctor, kinds).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	// Include zeroes only for visible kinds, so absence can mean access denied.
	groups := make([]frontdeskapi.VisitOrderGroup, 0, len(kinds))
	for _, kind := range kinds {
		group := frontdeskapi.VisitOrderGroup{Kind: kind}
		for _, row := range rows {
			if row.Kind == kind {
				group = row
				break
			}
		}
		if kind == "prescription" {
			group.Kind = "pharmacy"
		}
		groups = append(groups, group)
	}
	return groups, nil
}

// VisitProcedureCharges covers completed procedures, including deferred pricing.
func (s *Service) VisitProcedureCharges(ctx context.Context, tx *gorm.DB, facility, encounter string) ([]revenueapi.VisitChargeRef, int, error) {
	var rows []revenueapi.VisitChargeRef
	err := tx.WithContext(ctx).Raw(`SELECT 'care.procedure' AS source_domain, p.id::text AS source_key, c.charge_id
	FROM emr.outpatient_procedures p
	LEFT JOIN emr.outpatient_procedure_charges c ON c.facility_id=p.facility_id AND c.procedure_id=p.id
	WHERE p.facility_id=? AND p.encounter_id=?`, facility, encounter).Scan(&rows).Error
	if err != nil {
		return nil, 0, err
	}
	charged := make([]revenueapi.VisitChargeRef, 0, len(rows))
	for _, row := range rows {
		if row.ChargeID != "" {
			charged = append(charged, row)
		}
	}
	return charged, len(rows) - len(charged), nil
}
