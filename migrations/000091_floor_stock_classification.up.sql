-- Narrow read contract from Supply. Immediate and reconciled emergency issues
-- use the same care.consumption source. No clinical identity, reason or notes.
CREATE INDEX floor_stock_issue_idx ON supply.movements(facility_id,occurred_at,id)
 WHERE kind='issue' AND source_domain='care.consumption';
CREATE INDEX floor_stock_returns ON supply.movements(facility_id,issue_movement_id)
 WHERE kind='return';
CREATE VIEW supply.floor_stock_issues AS
 SELECT m.facility_id,m.id AS movement_id,m.occurred_at,
        i.code AS item_code,i.base_unit,b.code AS batch_code,l.code AS location_code,
        (-m.delta-COALESCE((SELECT sum(r.delta) FROM supply.movements r
           WHERE r.facility_id=m.facility_id AND r.issue_movement_id=m.id AND r.kind='return'),0))::numeric(20,4) AS quantity
 FROM supply.movements m
 JOIN supply.items i ON (i.id,i.facility_id)=(m.item_id,m.facility_id)
 JOIN supply.batches b ON (b.id,b.facility_id)=(m.batch_id,m.facility_id)
 JOIN supply.locations l ON (l.id,l.facility_id)=(m.location_id,m.facility_id)
 WHERE m.kind='issue' AND m.source_domain='care.consumption' AND i.kind='drug';

CREATE TABLE finance.floor_stock_classifications (
 facility_id uuid NOT NULL, movement_id uuid NOT NULL,
 PRIMARY KEY(facility_id,movement_id),
 FOREIGN KEY(movement_id,facility_id) REFERENCES supply.movements(id,facility_id),
 version bigint NOT NULL CHECK(version>0),
 quantity numeric(20,4) NOT NULL CHECK(quantity>0 AND quantity<'Infinity'::numeric),
 decision text NOT NULL CHECK(decision IN('billable','bundled','unit_expense')),
 status text NOT NULL CHECK(status IN('submitted','approved','returned')),
 evidence_ref text NOT NULL CHECK(evidence_ref ~ '^[A-Za-z][A-Za-z0-9_./-]{2,79}$'),
 submitted_by uuid NOT NULL REFERENCES iam.users(id), submitted_at timestamptz NOT NULL,
 reviewed_by uuid REFERENCES iam.users(id), reviewed_at timestamptz,
 review_ref text CHECK(review_ref ~ '^[A-Za-z][A-Za-z0-9_./-]{2,79}$'),
 correction text CHECK(correction IN('evidence','decision','both')),
 CHECK((status='submitted' AND reviewed_by IS NULL AND reviewed_at IS NULL AND review_ref IS NULL)
    OR (status<>'submitted' AND reviewed_by IS NOT NULL AND reviewed_by<>submitted_by
        AND reviewed_at IS NOT NULL AND reviewed_at>=submitted_at AND review_ref IS NOT NULL)),
 CHECK((status='returned')=(correction IS NOT NULL))
);
-- Immutable version snapshots retain returned and superseded decisions.
CREATE TABLE finance.floor_stock_history (
 LIKE finance.floor_stock_classifications INCLUDING CONSTRAINTS,
 PRIMARY KEY(facility_id,movement_id,version)
);

CREATE FUNCTION finance.guard_floor_stock() RETURNS trigger LANGUAGE plpgsql
 SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE current_qty numeric;
BEGIN
 SELECT quantity INTO current_qty FROM supply.floor_stock_issues
  WHERE facility_id=NEW.facility_id AND movement_id=NEW.movement_id;
 IF current_qty IS DISTINCT FROM NEW.quantity THEN
  RAISE EXCEPTION 'floor stock quantity changed' USING ERRCODE='23514';
 END IF;
 IF TG_OP='INSERT' THEN
  IF NEW.version<>1 OR NEW.status<>'submitted' THEN
   RAISE EXCEPTION 'submission required' USING ERRCODE='23514';
  END IF;
 ELSE
  IF (NEW.facility_id,NEW.movement_id)<>(OLD.facility_id,OLD.movement_id)
     OR NEW.version<>OLD.version+1 THEN
   RAISE EXCEPTION 'invalid stock version' USING ERRCODE='23514';
  END IF;
  IF NEW.status='submitted' THEN
   IF OLD.status<>'returned' AND OLD.quantity=current_qty THEN
    RAISE EXCEPTION 'decision already exists' USING ERRCODE='23514';
   END IF;
  ELSIF OLD.status<>'submitted' OR
     (NEW.submitted_by,NEW.submitted_at,NEW.evidence_ref,NEW.decision,NEW.quantity) IS DISTINCT FROM
     (OLD.submitted_by,OLD.submitted_at,OLD.evidence_ref,OLD.decision,OLD.quantity) THEN
    RAISE EXCEPTION 'invalid review' USING ERRCODE='23514';
  END IF;
 END IF;
 INSERT INTO finance.floor_stock_history SELECT NEW.*;
 RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION finance.guard_floor_stock() FROM PUBLIC,aluraya_runtime;
CREATE TRIGGER guard_floor_stock AFTER INSERT OR UPDATE ON finance.floor_stock_classifications
 FOR EACH ROW EXECUTE FUNCTION finance.guard_floor_stock();

-- A partial return invalidates the prior decision until a new review. Fully
-- returned quantities need no billing, but the decision history is preserved.
CREATE VIEW finance.floor_stock_worklist AS
 SELECT i.*,COALESCE(c.version,0) AS version,
        CASE WHEN c.version IS NULL THEN 'pending'
             WHEN c.quantity<>i.quantity THEN 'adjusted' ELSE c.status END AS status,
        c.decision,c.evidence_ref,c.submitted_by,c.submitted_at,c.review_ref,c.reviewed_at,c.correction
 FROM supply.floor_stock_issues i LEFT JOIN finance.floor_stock_classifications c
   USING(facility_id,movement_id)
 WHERE i.quantity>0;
REVOKE ALL ON supply.floor_stock_issues,finance.floor_stock_worklist,finance.floor_stock_history,
 finance.floor_stock_classifications FROM PUBLIC,aluraya_runtime;
GRANT SELECT ON finance.floor_stock_worklist,finance.floor_stock_history TO aluraya_runtime;
GRANT SELECT,INSERT,UPDATE ON finance.floor_stock_classifications TO aluraya_runtime;
