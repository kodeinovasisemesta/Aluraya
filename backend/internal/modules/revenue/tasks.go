package revenue

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/worklist"
	"gorm.io/gorm"
)

func BillingTasks(tx *gorm.DB, p identityapi.Principal, list *worklist.List) error {
	if !p.HasPermission("billing.read") {
		return nil
	}
	full := p.HasPermission("billing.write")
	if full || p.HasPermission("billing.invoice.write") {
		err := list.Collect(tx, `SELECT 'unbilled' AS key,c.created_at AS updated_at,'' AS target_id
            FROM revenue.charges c WHERE c.facility_id=? AND c.kind='charge' AND NOT c.synthetic
            AND c.source_domain<>'development.manual'
            AND EXISTS(SELECT 1 FROM revenue.source_claims s WHERE s.facility_id=c.facility_id AND s.active_charge_id=c.id)
            AND NOT EXISTS(SELECT 1 FROM revenue.billing_charge_bindings b WHERE b.facility_id=c.facility_id AND b.charge_id=c.id AND b.active)
            UNION ALL
            SELECT 'invoice_draft',i.updated_at,i.id::text FROM revenue.billing_invoices i
            WHERE i.facility_id=? AND i.status='draft'
            AND (? OR (i.created_by=? AND NOT EXISTS(SELECT 1 FROM revenue.billing_invoice_lines l
                WHERE l.facility_id=i.facility_id AND l.invoice_id=i.id AND l.kind='package')))
            AND NOT EXISTS(SELECT 1 FROM revenue.billing_adjustments a WHERE a.facility_id=i.facility_id
                AND a.invoice_id=i.id AND a.kind='void' AND a.status='pending')`,
			p.FacilityID, p.FacilityID, full, p.ID)
		if err != nil {
			return err
		}
	}
	if !full && !p.HasPermission("billing.cashier.write") {
		return nil
	}
	// Only the patient's collectible portion. A pending provider attempt is
	// reserved, not a request to collect that money a second time.
	return list.Collect(tx, `WITH movements AS (
        SELECT invoice_id,sum(patient_credit+patient_paid) AS applied FROM (`+billingBalanceMovements+`) m
        WHERE facility_id=? GROUP BY invoice_id
    ), reserved AS (
        SELECT invoice_id,sum(amount) AS amount FROM revenue.billing_payments
        WHERE facility_id=? AND party='patient' AND status IN ('pending','dispatching','unknown') GROUP BY invoice_id
    )
    SELECT 'payment_due' AS key,i.updated_at,i.id::text AS target_id FROM revenue.billing_invoices i
    LEFT JOIN movements m ON m.invoice_id=i.id LEFT JOIN reserved r ON r.invoice_id=i.id
    WHERE i.facility_id=? AND i.status='issued' AND i.patient_amount>coalesce(m.applied,0)+coalesce(r.amount,0)`,
		p.FacilityID, p.FacilityID, p.FacilityID)
}
