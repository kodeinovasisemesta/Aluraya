-- T18. Accepted deliveries are immutable. A cancellation closes only the
-- outstanding quantity. Existing manual receipts retain their original source.
CREATE TABLE supply.suppliers (
 id uuid PRIMARY KEY, facility_id uuid NOT NULL, UNIQUE (id,facility_id),
 code text NOT NULL CHECK (code ~ '^[A-Z0-9][A-Z0-9._/-]{0,63}$'),
 name text NOT NULL CHECK (length(btrim(name)) BETWEEN 2 AND 120),
 evidence_ref text NOT NULL CHECK (length(btrim(evidence_ref)) BETWEEN 10 AND 200),
 created_by uuid NOT NULL REFERENCES iam.users(id), created_at timestamptz NOT NULL,
 UNIQUE (facility_id,code)
);

CREATE TABLE supply.purchase_orders (
 id uuid PRIMARY KEY, facility_id uuid NOT NULL, UNIQUE (id,facility_id),
 supplier_id uuid NOT NULL, FOREIGN KEY (supplier_id,facility_id) REFERENCES supply.suppliers(id,facility_id),
 po_number text NOT NULL CHECK (po_number ~ '^[A-Z0-9][A-Z0-9._/-]{0,63}$'),
 UNIQUE (facility_id,po_number),
 evidence_ref text NOT NULL CHECK (length(btrim(evidence_ref)) BETWEEN 10 AND 200),
 created_by uuid NOT NULL REFERENCES iam.users(id), created_at timestamptz NOT NULL,
 approved_by uuid REFERENCES iam.users(id), approved_at timestamptz, approval_reason text,
 cancelled_by uuid REFERENCES iam.users(id), cancelled_at timestamptz, cancellation_reason text,
 CHECK (num_nonnulls(approved_by,approved_at,approval_reason) IN (0,3)
   AND approved_by<>created_by AND approved_at>=created_at AND length(btrim(approval_reason)) BETWEEN 10 AND 200),
 CHECK (num_nonnulls(cancelled_by,cancelled_at,cancellation_reason) IN (0,3)
   AND cancelled_by<>created_by AND cancelled_at>=coalesce(approved_at,created_at)
   AND length(btrim(cancellation_reason)) BETWEEN 10 AND 200)
);
CREATE INDEX purchase_order_queue ON supply.purchase_orders (facility_id,created_at DESC,id);

CREATE TABLE supply.purchase_order_lines (
 id uuid PRIMARY KEY, facility_id uuid NOT NULL, UNIQUE (id,facility_id),
 po_id uuid NOT NULL, FOREIGN KEY (po_id,facility_id) REFERENCES supply.purchase_orders(id,facility_id),
 line_number integer NOT NULL CHECK (line_number BETWEEN 1 AND 50), UNIQUE (po_id,line_number),
 item_id uuid NOT NULL, FOREIGN KEY (item_id,facility_id) REFERENCES supply.items(id,facility_id),
 UNIQUE (po_id,item_id),
 item_name text NOT NULL, kind text NOT NULL CHECK (kind IN ('inventory','asset')),
 quantity numeric(20,4) NOT NULL CHECK (quantity>0 AND quantity<'Infinity'::numeric),
 unit_price numeric(20,4) NOT NULL CHECK (unit_price>0 AND unit_price<'Infinity'::numeric),
 amount numeric(20,4) GENERATED ALWAYS AS (quantity*unit_price) STORED,
 CHECK (quantity*unit_price=amount AND amount>0)
);

CREATE TABLE supply.purchase_receipts (
 id uuid PRIMARY KEY, facility_id uuid NOT NULL, UNIQUE (id,facility_id),
 line_id uuid NOT NULL, FOREIGN KEY (line_id,facility_id) REFERENCES supply.purchase_order_lines(id,facility_id),
 batch_id uuid NOT NULL, FOREIGN KEY (batch_id,facility_id) REFERENCES supply.batches(id,facility_id),
 location_id uuid NOT NULL, FOREIGN KEY (location_id,facility_id) REFERENCES supply.locations(id,facility_id),
 movement_id uuid, FOREIGN KEY (movement_id,facility_id) REFERENCES supply.movements(id,facility_id),
 CHECK (movement_id IS NULL OR movement_id=id),
 receipt_number text NOT NULL CHECK (receipt_number ~ '^[A-Z0-9][A-Z0-9._/-]{0,63}$'),
 UNIQUE (line_id,batch_id,receipt_number),
 quantity numeric(20,4) NOT NULL CHECK (quantity>0 AND quantity<'Infinity'::numeric),
 evidence_ref text NOT NULL CHECK (length(btrim(evidence_ref)) BETWEEN 10 AND 200),
 occurred_at timestamptz NOT NULL, created_by uuid NOT NULL REFERENCES iam.users(id), created_at timestamptz NOT NULL,
 CHECK (isfinite(occurred_at) AND occurred_at<=created_at)
);
CREATE UNIQUE INDEX purchase_serial_once ON supply.purchase_receipts (facility_id,batch_id) WHERE movement_id IS NULL;

-- One row per accepted PO delivery, including serialized assets. Stock links
-- use the actual movement UUID. Assets never enter stock valuation.
CREATE VIEW supply.procurement_receipts AS
 SELECT r.facility_id,r.id AS receipt_id,r.line_id,r.receipt_number,p.id AS po_id,p.po_number,
   s.code AS supplier_code,s.name AS supplier_name,l.kind,i.code AS item_code,l.item_name,
   b.code AS batch_code,b.serial_number,w.code AS location_code,r.quantity,l.unit_price,
   (l.unit_price*r.quantity)::numeric(20,4) AS amount,r.occurred_at,r.evidence_ref
 FROM supply.purchase_receipts r
 JOIN supply.purchase_order_lines l ON (l.id,l.facility_id)=(r.line_id,r.facility_id)
 JOIN supply.purchase_orders p ON (p.id,p.facility_id)=(l.po_id,l.facility_id)
 JOIN supply.suppliers s ON (s.id,s.facility_id)=(p.supplier_id,p.facility_id)
 JOIN supply.items i ON (i.id,i.facility_id)=(l.item_id,l.facility_id)
 JOIN supply.batches b ON (b.id,b.facility_id)=(r.batch_id,r.facility_id)
 JOIN supply.locations w ON (w.id,w.facility_id)=(r.location_id,r.facility_id);

-- Lock the same facility as the inventory owner, including direct DB writes.
CREATE FUNCTION supply.guard_order_line() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 PERFORM pg_advisory_xact_lock(hashtextextended('supply:'||NEW.facility_id::text,0));
 IF NOT EXISTS (SELECT FROM supply.purchase_orders p JOIN supply.items i ON i.facility_id=p.facility_id
       WHERE p.facility_id=NEW.facility_id AND p.id=NEW.po_id AND p.approved_at IS NULL AND p.cancelled_at IS NULL
         AND i.id=NEW.item_id AND i.active AND i.name=NEW.item_name
         AND (NOT i.serial_tracked OR NEW.quantity=trunc(NEW.quantity))
         AND (NEW.kind='inventory' OR (i.serial_tracked AND i.kind='consumable'))) THEN
    RAISE EXCEPTION 'invalid purchase order line or locked order' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER purchase_line_guard BEFORE INSERT ON supply.purchase_order_lines
 FOR EACH ROW EXECUTE FUNCTION supply.guard_order_line();

CREATE FUNCTION supply.guard_order_decision() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 PERFORM pg_advisory_xact_lock(hashtextextended('supply:'||NEW.facility_id::text,0));
 IF OLD.cancelled_at IS NOT NULL THEN
   RAISE EXCEPTION 'cancelled order' USING ERRCODE='23514';
 END IF;
 IF NEW.cancelled_at IS NULL THEN
   IF OLD.approved_at IS NOT NULL OR NEW.approved_at IS NULL OR NOT EXISTS (
     SELECT FROM supply.purchase_order_lines l JOIN supply.items i ON i.id=l.item_id AND i.facility_id=l.facility_id
     WHERE l.po_id=NEW.id GROUP BY l.po_id HAVING bool_and(i.active) AND sum(l.amount)<10000000000000000
   ) THEN RAISE EXCEPTION 'invalid purchase approval' USING ERRCODE='23514'; END IF;
 ELSIF (NEW.approved_at,NEW.approved_by,NEW.approval_reason) IS DISTINCT FROM
       (OLD.approved_at,OLD.approved_by,OLD.approval_reason) OR NOT EXISTS (
     SELECT FROM supply.purchase_order_lines l
     WHERE l.po_id=NEW.id AND l.quantity>(SELECT coalesce(sum(r.quantity),0) FROM supply.purchase_receipts r WHERE r.line_id=l.id)
 ) THEN RAISE EXCEPTION 'no unreceived quantity' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER purchase_order_guard BEFORE UPDATE ON supply.purchase_orders
 FOR EACH ROW EXECUTE FUNCTION supply.guard_order_decision();

CREATE FUNCTION supply.guard_purchase_receipt() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
 line supply.purchase_order_lines%ROWTYPE;
BEGIN
 PERFORM pg_advisory_xact_lock(hashtextextended('supply:'||NEW.facility_id::text,0));
 SELECT l.* INTO line FROM supply.purchase_order_lines l
 JOIN supply.purchase_orders p ON p.id=l.po_id AND p.facility_id=l.facility_id
 JOIN supply.batches b ON b.item_id=l.item_id AND b.facility_id=l.facility_id
 JOIN supply.items i ON i.id=l.item_id AND i.facility_id=l.facility_id
 JOIN supply.locations w ON w.facility_id=l.facility_id
 WHERE l.id=NEW.line_id AND l.facility_id=NEW.facility_id AND p.approved_at IS NOT NULL AND p.cancelled_at IS NULL
   AND (NEW.occurred_at AT TIME ZONE 'Asia/Jakarta')::date >= (p.approved_at AT TIME ZONE 'Asia/Jakarta')::date
   AND w.id=NEW.location_id AND w.active AND i.active AND b.id=NEW.batch_id AND b.status='released'
   AND (b.expires_on IS NULL OR b.expires_on >= (NEW.created_at AT TIME ZONE 'Asia/Jakarta')::date)
   AND (NOT i.serial_tracked OR (NEW.quantity=1 AND b.serial_number<>''));
 IF NOT FOUND OR NEW.quantity*line.unit_price<>trunc(NEW.quantity*line.unit_price,4)
    OR NEW.quantity+(SELECT coalesce(sum(quantity),0) FROM supply.purchase_receipts WHERE line_id=line.id)>line.quantity THEN
   RAISE EXCEPTION 'invalid PO receipt or quantity' USING ERRCODE='23514';
 END IF;
 IF line.kind='asset' THEN
   IF NEW.movement_id IS NOT NULL OR EXISTS (SELECT FROM supply.movements WHERE facility_id=NEW.facility_id AND batch_id=NEW.batch_id)
     OR EXISTS (SELECT FROM supply.balances WHERE facility_id=NEW.facility_id AND batch_id=NEW.batch_id AND on_hand>0) THEN
     RAISE EXCEPTION 'stock serial cannot be purchased as an asset' USING ERRCODE='23514';
   END IF;
 ELSIF NOT EXISTS (SELECT FROM supply.movements m WHERE m.id=NEW.movement_id AND m.facility_id=NEW.facility_id
     AND m.kind='receipt' AND m.source_domain='supply.purchase' AND m.item_id=line.item_id AND m.batch_id=NEW.batch_id
     AND m.location_id=NEW.location_id AND m.delta=NEW.quantity AND m.created_by=NEW.created_by
     AND m.evidence_ref=NEW.evidence_ref AND m.occurred_at=NEW.occurred_at) THEN
   RAISE EXCEPTION 'missing PO receipt movement' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER purchase_receipt_guard BEFORE INSERT ON supply.purchase_receipts
 FOR EACH ROW EXECUTE FUNCTION supply.guard_purchase_receipt();

-- Also protects manual receipts, opening balances and stock-count adjustments.
CREATE FUNCTION supply.guard_asset_serial() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 PERFORM pg_advisory_xact_lock(hashtextextended('supply:'||NEW.facility_id::text,0));
 IF EXISTS (SELECT FROM supply.purchase_receipts r WHERE r.facility_id=NEW.facility_id AND r.batch_id=NEW.batch_id AND r.movement_id IS NULL) THEN
   RAISE EXCEPTION 'asset serial unavailable for stock' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER movement_asset_guard BEFORE INSERT ON supply.movements
 FOR EACH ROW EXECUTE FUNCTION supply.guard_asset_serial();
CREATE TRIGGER balance_asset_guard BEFORE INSERT OR UPDATE ON supply.balances
 FOR EACH ROW WHEN (NEW.on_hand>0) EXECUTE FUNCTION supply.guard_asset_serial();

REVOKE ALL ON supply.suppliers,supply.purchase_orders,supply.purchase_order_lines,supply.purchase_receipts,
  supply.procurement_receipts FROM PUBLIC,aluraya_runtime;
GRANT SELECT,INSERT ON supply.suppliers,supply.purchase_order_lines,supply.purchase_receipts TO aluraya_runtime;
GRANT SELECT ON supply.procurement_receipts,supply.purchase_orders TO aluraya_runtime;
GRANT INSERT (id,facility_id,supplier_id,po_number,evidence_ref,created_by,created_at),
  UPDATE (approved_by,approved_at,approval_reason,cancelled_by,cancelled_at,cancellation_reason)
 ON supply.purchase_orders TO aluraya_runtime;
