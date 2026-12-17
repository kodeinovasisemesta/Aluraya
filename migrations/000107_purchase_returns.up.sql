-- A return leaves the original receipt and invoice intact. The debit note is
-- a separate finance decision, never a payment or an edit of a posted receipt.
CREATE TABLE supply.purchase_returns (
 id uuid PRIMARY KEY, facility_id uuid NOT NULL, UNIQUE(id,facility_id),
 receipt_id uuid NOT NULL, invoice_id uuid NOT NULL, movement_id uuid UNIQUE,
 FOREIGN KEY(receipt_id,facility_id) REFERENCES supply.purchase_receipts(id,facility_id),
 FOREIGN KEY(invoice_id,facility_id) REFERENCES finance.supplier_documents(id,facility_id),
 FOREIGN KEY(movement_id,facility_id) REFERENCES supply.movements(id,facility_id),
 reference text NOT NULL CHECK(reference ~ '^[A-Z0-9][A-Z0-9._/-]{0,63}$'),
 quantity numeric(20,4) NOT NULL CHECK(quantity>0 AND quantity<'Infinity'::numeric),
 amount numeric(20,4) NOT NULL CHECK(amount>0 AND amount<'Infinity'::numeric),
 occurred_at timestamptz NOT NULL CHECK(isfinite(occurred_at) AND occurred_at<=created_at),
 reason text NOT NULL CHECK(length(btrim(reason)) BETWEEN 10 AND 200),
 evidence_ref text NOT NULL CHECK(length(btrim(evidence_ref)) BETWEEN 10 AND 200),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(), created_by uuid NOT NULL REFERENCES iam.users(id),
 status text NOT NULL DEFAULT 'submitted', version bigint NOT NULL DEFAULT 1,
 reviewed_by uuid REFERENCES iam.users(id), reviewed_at timestamptz, review_reason text,
 CHECK((status='submitted' AND version=1 AND num_nonnulls(reviewed_by,reviewed_at,review_reason,movement_id)=0)
    OR (status IN ('approved','returned') AND version=2 AND reviewed_by IS NOT NULL AND reviewed_by<>created_by
       AND reviewed_at IS NOT NULL AND reviewed_at>=created_at AND review_reason IS NOT NULL
       AND length(btrim(review_reason)) BETWEEN 10 AND 200 AND (status='approved')=(movement_id IS NOT NULL)))
);
CREATE UNIQUE INDEX purchase_return_reference ON supply.purchase_returns(facility_id,reference) WHERE status<>'returned';
CREATE INDEX purchase_return_receipts ON supply.purchase_returns(facility_id,receipt_id,created_at DESC);
CREATE INDEX purchase_return_invoices ON supply.purchase_returns(facility_id,invoice_id) WHERE status<>'returned';

CREATE FUNCTION supply.guard_purchase_return() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
DECLARE
 src record;
 latest record;
BEGIN
 IF current_setting('transaction_isolation')<>'read committed' THEN
   RAISE EXCEPTION 'current supply state required' USING ERRCODE='23514';
 END IF;
 PERFORM pg_advisory_xact_lock(hashtextextended('supply:'||NEW.facility_id::text,0));
 IF TG_OP='UPDATE' THEN
   IF OLD.status<>'submitted' OR NEW.status NOT IN ('approved','returned') THEN
     RAISE EXCEPTION 'final return' USING ERRCODE='23514';
   END IF;
   NEW.version:=2;
   NEW.reviewed_at:=clock_timestamp();
   IF NEW.status='returned' THEN RETURN NEW; END IF;
 ELSE
   IF NEW.status<>'submitted' THEN RAISE EXCEPTION 'submission required' USING ERRCODE='23514'; END IF;
   NEW.created_at:=clock_timestamp();
 END IF;
 PERFORM pg_advisory_xact_lock(hashtextextended('finance.calendar:'||NEW.facility_id::text,0));
 IF EXISTS (SELECT FROM finance.periods p WHERE p.facility_id=NEW.facility_id AND p.status='closed'
        AND p.end_date>=(NEW.occurred_at AT TIME ZONE 'Asia/Jakarta')::date) THEN
   RAISE EXCEPTION 'closed purchase period' USING ERRCODE='23514',CONSTRAINT='purchase_receipt_period';
 END IF;
 SELECT r.batch_id,r.location_id,r.quantity,r.occurred_at,l.unit_price,l.item_id,i.serial_tracked,
        d.id AS invoice,d.occurred_at AS invoiced_at,b.available
 INTO src FROM supply.purchase_receipts r
 JOIN supply.purchase_order_lines l ON (l.id,l.facility_id)=(r.line_id,r.facility_id) AND l.kind='inventory'
 JOIN supply.items i ON (i.id,i.facility_id)=(l.item_id,l.facility_id)
 JOIN finance.supplier_receipt_claims c ON (c.facility_id,c.stock_movement_id)=(r.facility_id,r.id)
 JOIN finance.supplier_documents d ON (d.facility_id,d.id)=(c.facility_id,c.document_id)
 JOIN finance.supplier_balances b ON (b.facility_id,b.id)=(d.facility_id,d.id)
 WHERE r.facility_id=NEW.facility_id AND r.id=NEW.receipt_id AND r.movement_id=r.id
   AND d.kind='supplier_invoice' AND d.status='approved';
 IF NOT FOUND OR NEW.occurred_at<greatest(src.occurred_at,src.invoiced_at) THEN
   RAISE EXCEPTION 'invoice not ready' USING ERRCODE='23514',CONSTRAINT='purchase_return_invoice';
 END IF;
 IF NEW.quantity*src.unit_price<>trunc(NEW.quantity*src.unit_price,4) OR (src.serial_tracked AND NEW.quantity<>1)
    OR NEW.quantity+(SELECT coalesce(sum(q.quantity),0) FROM supply.purchase_returns q
      WHERE q.facility_id=NEW.facility_id AND q.receipt_id=NEW.receipt_id AND q.id<>NEW.id
        AND q.status<>'returned')>src.quantity THEN
   RAISE EXCEPTION 'invalid return quantity' USING ERRCODE='23514',CONSTRAINT='purchase_return_quantity';
 END IF;
 IF TG_OP='INSERT' THEN
   NEW.invoice_id:=src.invoice;
   NEW.amount:=NEW.quantity*src.unit_price;
   IF NEW.amount>src.available THEN
     RAISE EXCEPTION 'insufficient payable' USING ERRCODE='23514',CONSTRAINT='purchase_return_balance';
   END IF;
   IF NOT EXISTS (SELECT FROM supply.balances b WHERE b.facility_id=NEW.facility_id
     AND b.batch_id=src.batch_id AND b.location_id=src.location_id AND b.on_hand-b.reserved>=NEW.quantity+(
       SELECT coalesce(sum(q.quantity),0) FROM supply.purchase_returns q
       JOIN supply.purchase_receipts p ON (p.facility_id,p.id)=(q.facility_id,q.receipt_id)
       WHERE q.facility_id=NEW.facility_id AND q.status='submitted'
         AND p.batch_id=src.batch_id AND p.location_id=src.location_id)) THEN
     RAISE EXCEPTION 'insufficient stock' USING ERRCODE='23514',CONSTRAINT='purchase_return_stock';
   END IF;
   -- A mixed-cost batch may not return at PO price when that price differs
   -- from the carrying cost. Do not silently absorb a valuation variance.
   SELECT v.quantity_after,v.value_after+coalesce(c.delta,0) AS carrying,c.pending
   INTO latest FROM supply.valuation_order o
   LEFT JOIN finance.inventory_valuations v ON (v.facility_id,v.movement_id)=(o.facility_id,o.movement_id)
     AND v.status='approved'
   LEFT JOIN finance.receipt_price_changes c ON (c.facility_id,c.movement_id)=(v.facility_id,v.movement_id)
   WHERE o.facility_id=NEW.facility_id AND o.batch_id=src.batch_id ORDER BY o.position DESC LIMIT 1;
   IF NOT FOUND OR latest.pending OR coalesce(latest.quantity_after,0)<NEW.quantity
     OR finance.proportional_cost(latest.carrying,NEW.quantity,nullif(latest.quantity_after,0)) IS DISTINCT FROM NEW.amount THEN
     RAISE EXCEPTION 'unavailable carrying cost' USING ERRCODE='23514',CONSTRAINT='purchase_return_cost';
   END IF;
 ELSE
   -- Approval writes one movement and its stock balance in this transaction.
   -- Validate again because the batch may have changed since submission.
   IF src.invoice<>NEW.invoice_id OR src.available<0 OR NOT EXISTS (
     SELECT FROM supply.movements m
     JOIN finance.inventory_cost_basis b ON (b.facility_id,b.movement_id)=(m.facility_id,m.id)
     WHERE m.facility_id=NEW.facility_id AND m.id=NEW.movement_id AND m.kind='adjustment'
       AND m.source_domain='supply.purchase_return' AND m.source_key=NEW.id::text AND m.source_revision=1
       AND m.delta=-NEW.quantity AND m.created_by=NEW.reviewed_by AND m.occurred_at=NEW.occurred_at
       AND m.evidence_ref=NEW.evidence_ref AND m.batch_id=src.batch_id AND m.location_id=src.location_id
       AND m.item_id=src.item_id AND b.blocked_reason IS NULL AND b.expected_amount=NEW.amount
   ) THEN RAISE EXCEPTION 'return movement mismatch' USING ERRCODE='23514',CONSTRAINT='purchase_return_cost'; END IF;
 END IF;
 RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION supply.guard_purchase_return() FROM PUBLIC;
CREATE TRIGGER purchase_return_guard BEFORE INSERT OR UPDATE ON supply.purchase_returns
 FOR EACH ROW EXECUTE FUNCTION supply.guard_purchase_return();

CREATE FUNCTION supply.check_return_movement() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
BEGIN
 IF NOT EXISTS (SELECT FROM supply.purchase_returns r WHERE r.facility_id=NEW.facility_id
   AND r.movement_id=NEW.id AND r.status='approved') THEN
   RAISE EXCEPTION 'return requires approval' USING ERRCODE='23514';
 END IF;
 RETURN NULL;
END $$;
REVOKE ALL ON FUNCTION supply.check_return_movement() FROM PUBLIC;
CREATE CONSTRAINT TRIGGER purchase_return_movement_guard AFTER INSERT ON supply.movements
 DEFERRABLE INITIALLY DEFERRED FOR EACH ROW WHEN (NEW.source_domain='supply.purchase_return')
 EXECUTE FUNCTION supply.check_return_movement();
REVOKE ALL ON supply.purchase_returns FROM PUBLIC,aluraya_runtime;
GRANT SELECT,INSERT ON supply.purchase_returns TO aluraya_runtime;
GRANT UPDATE(status,reviewed_by,review_reason,movement_id) ON supply.purchase_returns TO aluraya_runtime;
