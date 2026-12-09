-- Accelerate pending void guards without changing or deduplicating existing data.
CREATE INDEX billing_pending_void_invoice_lookup
    ON revenue.billing_adjustments (facility_id, invoice_id)
    WHERE kind = 'void' AND status = 'pending';
