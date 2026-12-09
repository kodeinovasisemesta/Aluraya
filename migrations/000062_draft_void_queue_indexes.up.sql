-- Read-only queue performance; preserve existing indexes and duplicate data.
CREATE INDEX billing_draft_void_queue_order
    ON revenue.billing_adjustments (facility_id, created_at DESC, id DESC)
    WHERE kind = 'void' AND status = 'pending';
CREATE INDEX billing_invoice_lines_facility_invoice
    ON revenue.billing_invoice_lines (facility_id, invoice_id);
