-- Annual cost-center envelopes. A requisition has one comparable lot and can
-- produce exactly one PO. Direct orders keep their legacy scope outside a plan.
CREATE TABLE supply.cost_centers (
 id uuid PRIMARY KEY, facility_id uuid NOT NULL, UNIQUE (id,facility_id),
 code text NOT NULL CHECK (code ~ '^[A-Z0-9][A-Z0-9._/-]{0,63}$'),
 name text NOT NULL CHECK (length(btrim(name)) BETWEEN 2 AND 120),
 created_by uuid NOT NULL REFERENCES iam.users(id), created_at timestamptz NOT NULL,
 UNIQUE (facility_id,code)
);

CREATE TABLE supply.purchase_budgets (
 id uuid PRIMARY KEY, facility_id uuid NOT NULL, UNIQUE (id,facility_id),
 center_id uuid NOT NULL, FOREIGN KEY (center_id,facility_id) REFERENCES supply.cost_centers(id,facility_id),
 year integer NOT NULL, UNIQUE (center_id,year),
 ceiling numeric(20,4) NOT NULL CHECK (ceiling>0 AND ceiling<'Infinity'::numeric),
 evidence_ref text NOT NULL CHECK (length(btrim(evidence_ref)) BETWEEN 10 AND 200),
 created_by uuid NOT NULL REFERENCES iam.users(id), created_at timestamptz NOT NULL,
 CHECK (year - extract(year FROM created_at AT TIME ZONE 'Asia/Jakarta') IN (0,1))
);

CREATE TABLE supply.purchase_requisitions (
 id uuid PRIMARY KEY, facility_id uuid NOT NULL, UNIQUE (id,facility_id),
 budget_id uuid NOT NULL, FOREIGN KEY (budget_id,facility_id) REFERENCES supply.purchase_budgets(id,facility_id),
 request_number text NOT NULL CHECK (request_number ~ '^[A-Z0-9][A-Z0-9._/-]{0,63}$'),
 UNIQUE (facility_id,request_number),
 item_id uuid NOT NULL, FOREIGN KEY (item_id,facility_id) REFERENCES supply.items(id,facility_id),
 kind text NOT NULL CHECK (kind IN ('inventory','asset')),
 quantity numeric(20,4) NOT NULL CHECK (quantity>0 AND quantity<'Infinity'::numeric),
 estimated_price numeric(20,4) NOT NULL CHECK (estimated_price>0 AND estimated_price<'Infinity'::numeric),
 estimated_amount numeric(20,4) GENERATED ALWAYS AS (quantity*estimated_price) STORED,
 CHECK (quantity*estimated_price=estimated_amount AND estimated_amount>0),
 reason text NOT NULL CHECK (length(btrim(reason)) BETWEEN 10 AND 200),
 created_by uuid NOT NULL REFERENCES iam.users(id), created_at timestamptz NOT NULL,
 awarded_quote_id uuid, awarded_by uuid REFERENCES iam.users(id), awarded_at timestamptz, award_reason text,
 declined_by uuid REFERENCES iam.users(id), declined_at timestamptz, decline_reason text,
 CHECK (num_nonnulls(awarded_quote_id,awarded_by,awarded_at,award_reason) IN (0,4)
   AND awarded_by<>created_by AND awarded_at>=created_at AND length(btrim(award_reason)) BETWEEN 10 AND 200),
 CHECK (num_nonnulls(declined_by,declined_at,decline_reason) IN (0,3)
   AND declined_by<>created_by AND declined_at>=coalesce(awarded_at,created_at)
   AND length(btrim(decline_reason)) BETWEEN 10 AND 200)
);
CREATE INDEX purchase_requisitions_queue ON supply.purchase_requisitions(facility_id,created_at DESC,id);
CREATE INDEX purchase_requisitions_budget ON supply.purchase_requisitions(budget_id);

CREATE TABLE supply.purchase_quotes (
 id uuid PRIMARY KEY, facility_id uuid NOT NULL, UNIQUE (id,requisition_id),
 requisition_id uuid NOT NULL, FOREIGN KEY (requisition_id,facility_id) REFERENCES supply.purchase_requisitions(id,facility_id),
 supplier_id uuid NOT NULL, FOREIGN KEY (supplier_id,facility_id) REFERENCES supply.suppliers(id,facility_id),
 UNIQUE (requisition_id,supplier_id),
 unit_price numeric(20,4) NOT NULL CHECK (unit_price>0 AND unit_price<'Infinity'::numeric),
 evidence_ref text NOT NULL CHECK (length(btrim(evidence_ref)) BETWEEN 10 AND 200),
 created_by uuid NOT NULL REFERENCES iam.users(id), created_at timestamptz NOT NULL
);
ALTER TABLE supply.purchase_requisitions ADD FOREIGN KEY (awarded_quote_id,id) REFERENCES supply.purchase_quotes(id,requisition_id);
ALTER TABLE supply.purchase_orders ADD COLUMN requisition_id uuid UNIQUE,
 ADD FOREIGN KEY (requisition_id,facility_id) REFERENCES supply.purchase_requisitions(id,facility_id);

-- Mutually exclusive buckets per rupiah, derived from the immutable receipts.
-- An award releases any saving immediately. Cancellation leaves accepted spend
-- intact; a subsequent vendor credit is a correction, not a new authorization.
CREATE VIEW supply.purchase_budget_summary AS
 SELECT b.id,b.facility_id,b.year,b.ceiling,b.evidence_ref,b.created_at,c.code AS center_code,c.name AS center_name,
        a.reserved,a.committed,a.received,b.ceiling-a.reserved-a.committed-a.received AS available
 FROM supply.purchase_budgets b JOIN supply.cost_centers c ON (c.id,c.facility_id)=(b.center_id,b.facility_id)
 CROSS JOIN LATERAL (
    SELECT coalesce(sum(coalesce((q.unit_price*r.quantity)::numeric(20,4),r.estimated_amount))
                      FILTER (WHERE po.id IS NULL),0.0000) AS reserved,
           coalesce(sum((q.unit_price*r.quantity)::numeric(20,4)-d.received)
                      FILTER (WHERE po.id IS NOT NULL AND po.cancelled_at IS NULL),0.0000) AS committed,
           coalesce(sum(d.received),0.0000) AS received
    FROM supply.purchase_requisitions r
    LEFT JOIN supply.purchase_quotes q ON q.id=r.awarded_quote_id
    LEFT JOIN supply.purchase_orders po ON po.requisition_id=r.id
    CROSS JOIN LATERAL (
      SELECT coalesce(sum((l.unit_price*x.quantity)::numeric(20,4)),0.0000) AS received
      FROM supply.purchase_order_lines l JOIN supply.purchase_receipts x ON x.line_id=l.id WHERE l.po_id=po.id
    ) d
    WHERE r.facility_id=b.facility_id AND r.budget_id=b.id AND r.declined_at IS NULL
 ) a;

CREATE FUNCTION supply.guard_requisition() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 PERFORM pg_advisory_xact_lock(hashtextextended('supply:'||NEW.facility_id::text,0));
 IF TG_OP='INSERT' THEN
   IF NEW.awarded_quote_id IS NOT NULL OR NEW.declined_by IS NOT NULL OR NOT EXISTS (
     SELECT FROM supply.purchase_budget_summary b JOIN supply.items i ON i.facility_id=b.facility_id
      WHERE b.id=NEW.budget_id AND b.facility_id=NEW.facility_id AND i.id=NEW.item_id AND i.active
      AND b.year=extract(year FROM NEW.created_at AT TIME ZONE 'Asia/Jakarta')
      AND b.available>=NEW.quantity*NEW.estimated_price
      AND (NOT i.serial_tracked OR NEW.quantity=trunc(NEW.quantity))
      AND (NEW.kind='inventory' OR (i.serial_tracked AND i.kind='consumable'))
   ) THEN RAISE EXCEPTION 'invalid budget or lot' USING ERRCODE='23514'; END IF;
   RETURN NEW;
 END IF;
 IF OLD.declined_at IS NOT NULL OR EXISTS (SELECT FROM supply.purchase_orders WHERE requisition_id=NEW.id)
   OR EXISTS (SELECT FROM supply.purchase_quotes WHERE requisition_id=NEW.id AND created_by=coalesce(NEW.declined_by,NEW.awarded_by))
 THEN RAISE EXCEPTION 'closed requisition or conflicted reviewer' USING ERRCODE='23514'; END IF;
 IF NEW.declined_at IS NULL THEN
   IF OLD.awarded_at IS NOT NULL OR (SELECT count(*) FROM supply.purchase_quotes WHERE requisition_id=NEW.id)<2 OR NOT EXISTS (
     SELECT FROM supply.purchase_quotes q JOIN supply.purchase_budgets b ON b.id=NEW.budget_id
      WHERE q.requisition_id=NEW.id AND q.id=NEW.awarded_quote_id AND q.unit_price<=NEW.estimated_price
      AND b.year=extract(year FROM NEW.awarded_at AT TIME ZONE 'Asia/Jakarta')
   ) THEN RAISE EXCEPTION 'invalid award' USING ERRCODE='23514'; END IF;
 ELSIF (NEW.awarded_quote_id,NEW.awarded_by,NEW.awarded_at,NEW.award_reason) IS DISTINCT FROM
       (OLD.awarded_quote_id,OLD.awarded_by,OLD.awarded_at,OLD.award_reason)
 THEN RAISE EXCEPTION 'locked award' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER requisition_guard BEFORE INSERT OR UPDATE ON supply.purchase_requisitions
 FOR EACH ROW EXECUTE FUNCTION supply.guard_requisition();

CREATE FUNCTION supply.guard_quote() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 PERFORM pg_advisory_xact_lock(hashtextextended('supply:'||NEW.facility_id::text,0));
 IF (SELECT count(*) FROM supply.purchase_quotes WHERE requisition_id=NEW.requisition_id)>=10 OR NOT EXISTS (
   SELECT FROM supply.purchase_requisitions r JOIN supply.purchase_budgets b ON b.id=r.budget_id
   WHERE r.facility_id=NEW.facility_id AND r.id=NEW.requisition_id AND r.awarded_at IS NULL AND r.declined_at IS NULL
    AND b.year=extract(year FROM NEW.created_at AT TIME ZONE 'Asia/Jakarta')
    AND r.quantity*NEW.unit_price=trunc(r.quantity*NEW.unit_price,4) AND r.quantity*NEW.unit_price<10000000000000000
 ) THEN RAISE EXCEPTION 'closed requisition or invalid quote' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER purchase_quote_guard BEFORE INSERT ON supply.purchase_quotes
 FOR EACH ROW EXECUTE FUNCTION supply.guard_quote();

CREATE FUNCTION supply.guard_planned_order() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 PERFORM pg_advisory_xact_lock(hashtextextended('supply:'||NEW.facility_id::text,0));
 IF NOT EXISTS (
   SELECT FROM supply.purchase_requisitions r JOIN supply.purchase_quotes q ON q.id=r.awarded_quote_id
   JOIN supply.purchase_budgets b ON b.id=r.budget_id
   WHERE r.id=NEW.requisition_id AND r.facility_id=NEW.facility_id AND r.declined_at IS NULL
     AND b.year=extract(year FROM NEW.created_at AT TIME ZONE 'Asia/Jakarta') AND q.supplier_id=NEW.supplier_id
 ) THEN RAISE EXCEPTION 'PO must use the awarded supplier' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER planned_order_guard BEFORE INSERT ON supply.purchase_orders
 FOR EACH ROW WHEN (NEW.requisition_id IS NOT NULL) EXECUTE FUNCTION supply.guard_planned_order();

CREATE FUNCTION supply.guard_planned_line() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF EXISTS (
   SELECT FROM supply.purchase_orders po JOIN supply.purchase_requisitions r ON r.id=po.requisition_id
   JOIN supply.purchase_quotes q ON q.id=r.awarded_quote_id WHERE po.id=NEW.po_id AND
    (NEW.line_number,NEW.item_id,NEW.kind,NEW.quantity,NEW.unit_price) IS DISTINCT FROM
    (1,r.item_id,r.kind,r.quantity,q.unit_price)
 ) THEN RAISE EXCEPTION 'PO must match the awarded lot' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER planned_line_guard BEFORE INSERT ON supply.purchase_order_lines
 FOR EACH ROW EXECUTE FUNCTION supply.guard_planned_line();

REVOKE ALL ON supply.cost_centers,supply.purchase_budgets,supply.purchase_budget_summary,
 supply.purchase_requisitions,supply.purchase_quotes FROM PUBLIC,aluraya_runtime;
GRANT SELECT,INSERT ON supply.cost_centers,supply.purchase_budgets,supply.purchase_quotes TO aluraya_runtime;
GRANT SELECT ON supply.purchase_budget_summary,supply.purchase_requisitions TO aluraya_runtime;
GRANT INSERT (id,facility_id,budget_id,request_number,item_id,kind,quantity,estimated_price,reason,created_by,created_at),
 UPDATE (awarded_quote_id,awarded_by,awarded_at,award_reason,declined_by,declined_at,decline_reason)
 ON supply.purchase_requisitions TO aluraya_runtime;
GRANT INSERT (requisition_id) ON supply.purchase_orders TO aluraya_runtime;
