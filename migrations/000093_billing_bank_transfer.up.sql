-- A bank transfer is a reviewed statement receipt. Never route it through a
-- cash shift, payment gateway, deposit or the ordinary cashier refund path.
ALTER TABLE revenue.billing_payments
    ADD COLUMN bank_transfer_id uuid,
    ADD CONSTRAINT billing_bank_transfer_batch_fk
        FOREIGN KEY (bank_transfer_id, facility_id) REFERENCES finance.payer_remittances(id, facility_id),
    DROP CONSTRAINT billing_payments_method_check,
    ADD CONSTRAINT billing_payments_method_check CHECK (
        (method IN ('cash', 'digital') AND bank_transfer_id IS NULL) OR
        (method = 'bank_transfer' AND bank_transfer_id IS NOT NULL
            AND kind = 'invoice' AND party = 'payer' AND shift_id IS NULL
            AND provider = '' AND external_id = '' AND external_reference = ''
            AND checkout_url = '' AND provider_evidence = ''
            AND received_at <= created_at
            AND ((status = 'pending' AND confirmed_at IS NULL AND version = 1)
                OR (status = 'confirmed' AND confirmed_at >= created_at AND version = 2)))
    );
CREATE UNIQUE INDEX billing_bank_transfer_invoice_once
    ON revenue.billing_payments(facility_id, bank_transfer_id, invoice_id)
    WHERE bank_transfer_id IS NOT NULL;

ALTER TABLE revenue.billing_receipts
    DROP CONSTRAINT billing_receipts_method_check,
    ADD CONSTRAINT billing_receipts_method_check CHECK (
        method IN ('cash', 'digital') OR (method = 'bank_transfer' AND party = 'payer')
    );

CREATE FUNCTION revenue.guard_bank_payment_detail() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
    payment record;
BEGIN
    SELECT method, status, party, amount, created_by, invoice_id INTO payment
        FROM revenue.billing_payments
        WHERE facility_id = NEW.facility_id AND id = NEW.payment_id;
    IF TG_TABLE_NAME = 'billing_receipts' THEN
        IF NEW.method = 'bank_transfer' AND payment.method IS DISTINCT FROM 'bank_transfer' THEN
            RAISE EXCEPTION 'bank receipt requires bank payment' USING ERRCODE = '23514';
        END IF;
    END IF;
    IF payment.method IS DISTINCT FROM 'bank_transfer' THEN
        RETURN NEW;
    END IF;
    IF TG_TABLE_NAME = 'billing_refunds' THEN
        RAISE EXCEPTION 'bank transfer is not a cashier refund source' USING ERRCODE = '23514';
    END IF;
    IF payment.status <> 'confirmed' OR NEW.party <> payment.party
       OR NEW.amount <> payment.amount OR NEW.created_by <> payment.created_by THEN
        RAISE EXCEPTION 'bank payment detail mismatch' USING ERRCODE = '23514';
    END IF;
    IF TG_TABLE_NAME = 'billing_receipts' THEN
        IF NEW.method <> payment.method THEN
            RAISE EXCEPTION 'bank receipt method mismatch' USING ERRCODE = '23514';
        END IF;
    ELSIF NEW.kind <> 'payment' OR NEW.invoice_id <> payment.invoice_id
       OR EXISTS (SELECT 1 FROM revenue.billing_allocations
          WHERE facility_id = NEW.facility_id AND payment_id = NEW.payment_id) THEN
        RAISE EXCEPTION 'bank payment requires one allocation to its own invoice' USING ERRCODE = '23514';
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER billing_receipt_bank_guard BEFORE INSERT ON revenue.billing_receipts
    FOR EACH ROW EXECUTE FUNCTION revenue.guard_bank_payment_detail();
CREATE TRIGGER billing_allocation_bank_guard BEFORE INSERT ON revenue.billing_allocations
    FOR EACH ROW EXECUTE FUNCTION revenue.guard_bank_payment_detail();
CREATE TRIGGER billing_refund_bank_guard BEFORE INSERT ON revenue.billing_refunds
    FOR EACH ROW EXECUTE FUNCTION revenue.guard_bank_payment_detail();
