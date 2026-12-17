-- A cutoff freezes a snapshot, not clinical stock use. Stock or batch changes
-- invalidate the snapshot. Older pending counts have no captured batch version;
-- they remain visible for cancellation/rejection and must be counted afresh.
DROP TRIGGER supply_count_guard ON supply.counts;
ALTER TABLE supply.counts
 DROP CONSTRAINT counts_status_check,
 ALTER COLUMN counted_quantity DROP NOT NULL,
 ALTER COLUMN counted_at DROP NOT NULL,
 ADD COLUMN batch_version bigint CHECK (batch_version>0),
 ADD COLUMN reserved_quantity numeric(20,4) CHECK (reserved_quantity BETWEEN 0 AND expected_quantity),
 ADD COLUMN movement_id uuid,
 ADD COLUMN decided_by uuid REFERENCES iam.users(id),
 ADD COLUMN decided_at timestamptz,
 ADD COLUMN decision_reason text,
 ADD COLUMN decision_evidence_ref text,
 ADD FOREIGN KEY (movement_id,facility_id) REFERENCES supply.movements(id,facility_id),
 ADD CHECK (status IN ('cutoff','pending','approved','cancelled','rejected')),
 ADD CHECK ((counted_at IS NULL)=(counted_quantity IS NULL)),
 ADD CHECK (status NOT IN ('pending','approved') OR counted_quantity IS NOT NULL),
 ADD CHECK (status<>'cutoff' OR counted_quantity IS NULL);

-- Retain the original approval and link any historical adjustment. No
-- inventory or financial events are created by this migration.
UPDATE supply.counts c SET decided_by=c.approved_by,decided_at=c.approved_at,
 movement_id=(SELECT m.id FROM supply.movements m WHERE m.facility_id=c.facility_id
   AND m.source_domain='supply.count' AND m.source_key=c.id::text
   AND m.source_revision=1 AND m.kind='adjustment' AND m.leg='adjust')
 WHERE c.status='approved';
CREATE INDEX count_outstanding ON supply.counts(facility_id,batch_id,location_id)
 WHERE status IN ('pending','cutoff');

CREATE TABLE supply.disposals (
 id uuid PRIMARY KEY, facility_id uuid NOT NULL, batch_id uuid NOT NULL, location_id uuid NOT NULL,
 batch_version bigint NOT NULL CHECK(batch_version>0), balance_version bigint NOT NULL CHECK(balance_version>0),
 expected_quantity numeric(20,4) NOT NULL CHECK(expected_quantity>0 AND expected_quantity<'Infinity'::numeric),
 reserved_quantity numeric(20,4) NOT NULL CHECK(reserved_quantity BETWEEN 0 AND expected_quantity),
 base_quantity numeric(20,4) NOT NULL CHECK(base_quantity>0 AND base_quantity<=expected_quantity-reserved_quantity),
 document_number text NOT NULL CHECK(document_number ~ '^[A-Z0-9][A-Z0-9._/-]{0,63}$'),
 witness_ref text NOT NULL CHECK(length(btrim(witness_ref)) BETWEEN 3 AND 500),
 reason text NOT NULL CHECK(length(btrim(reason)) BETWEEN 10 AND 1000),
 evidence_ref text NOT NULL CHECK(length(btrim(evidence_ref)) BETWEEN 3 AND 500),
 created_at timestamptz NOT NULL, created_by uuid NOT NULL REFERENCES iam.users(id),
 version bigint NOT NULL CHECK(version>0), status text NOT NULL CHECK(status IN ('pending','approved','cancelled','rejected')),
 movement_id uuid, approved_by uuid REFERENCES iam.users(id), approved_at timestamptz,
 decided_by uuid REFERENCES iam.users(id), decided_at timestamptz, decision_reason text, decision_evidence_ref text,
 FOREIGN KEY(batch_id,facility_id) REFERENCES supply.batches(id,facility_id),
 FOREIGN KEY(location_id,facility_id) REFERENCES supply.locations(id,facility_id),
 FOREIGN KEY(movement_id,facility_id) REFERENCES supply.movements(id,facility_id),
 UNIQUE(facility_id,document_number)
);
CREATE UNIQUE INDEX disposal_outstanding ON supply.disposals(facility_id,batch_id,location_id)
 WHERE status='pending';
REVOKE ALL ON supply.disposals FROM PUBLIC,aluraya_runtime;
GRANT SELECT,INSERT,UPDATE ON supply.disposals TO aluraya_runtime;

CREATE FUNCTION supply.check_stock_control() RETURNS trigger LANGUAGE plpgsql
 SET search_path=pg_catalog,pg_temp AS $$
DECLARE
 counting boolean:=TG_TABLE_NAME='counts';
 submitting boolean:=false;
 change numeric;
BEGIN
 IF TG_OP='INSERT' THEN
   IF NEW.version<>1 OR NEW.status<>(CASE WHEN counting THEN 'cutoff' ELSE 'pending' END)
      OR NEW.batch_version IS NULL OR NEW.reserved_quantity IS NULL THEN
     RAISE EXCEPTION 'invalid initial stock document' USING ERRCODE='23514';
   END IF;
   IF EXISTS(SELECT FROM supply.counts c WHERE c.facility_id=NEW.facility_id
     AND c.batch_id=NEW.batch_id AND c.location_id=NEW.location_id AND c.status IN ('cutoff','pending'))
     OR EXISTS(SELECT FROM supply.disposals d WHERE d.facility_id=NEW.facility_id
     AND d.batch_id=NEW.batch_id AND d.location_id=NEW.location_id AND d.status='pending') THEN
     RAISE EXCEPTION 'outstanding stock control' USING ERRCODE='23514',CONSTRAINT='stock_control_busy';
   END IF;
 ELSE
   submitting:=counting AND OLD.status='cutoff' AND NEW.status='pending';
   IF OLD.status NOT IN ('cutoff','pending') OR NEW.version<>OLD.version+1
     OR (NEW.status='approved' AND OLD.status<>'pending')
     OR (NOT submitting AND NEW.status NOT IN ('approved','cancelled','rejected')) THEN
     RAISE EXCEPTION 'invalid stock control lifecycle' USING ERRCODE='23514';
   END IF;
   IF submitting THEN
     IF (to_jsonb(NEW)-ARRAY['version','status','counted_at','counted_quantity','reason','evidence_ref'])
         IS DISTINCT FROM (to_jsonb(OLD)-ARRAY['version','status','counted_at','counted_quantity','reason','evidence_ref'])
         OR NEW.counted_at<OLD.created_at THEN
       RAISE EXCEPTION 'cutoff immutable' USING ERRCODE='23514';
     END IF;
   ELSIF (to_jsonb(NEW)-ARRAY['version','status','decided_by','decided_at','decision_reason','decision_evidence_ref','approved_by','approved_at','movement_id'])
       IS DISTINCT FROM (to_jsonb(OLD)-ARRAY['version','status','decided_by','decided_at','decision_reason','decision_evidence_ref','approved_by','approved_at','movement_id']) THEN
     RAISE EXCEPTION 'stock document immutable' USING ERRCODE='23514';
   END IF;
 END IF;

 IF NEW.status IN ('cutoff','pending') THEN
   IF NEW.decided_by IS NOT NULL OR NEW.decided_at IS NOT NULL OR NEW.decision_reason IS NOT NULL OR NEW.decision_evidence_ref IS NOT NULL
     OR NOT EXISTS(SELECT FROM supply.balances bal JOIN supply.batches b ON b.id=bal.batch_id AND b.facility_id=bal.facility_id
       WHERE bal.facility_id=NEW.facility_id AND bal.location_id=NEW.location_id AND bal.batch_id=NEW.batch_id
       AND b.version=NEW.batch_version AND bal.version=NEW.balance_version
       AND bal.on_hand=NEW.expected_quantity AND bal.reserved=NEW.reserved_quantity) THEN
     RAISE EXCEPTION 'invalid balance snapshot' USING ERRCODE='23514';
   END IF;
 ELSIF NEW.decided_by IS NULL OR NEW.decided_at IS NULL
   OR (NEW.decided_by=NEW.created_by)<>(NEW.status='cancelled')
   OR coalesce(length(btrim(NEW.decision_reason)),0) NOT BETWEEN 10 AND 1000
   OR coalesce(length(btrim(NEW.decision_evidence_ref)),0) NOT BETWEEN 3 AND 500 THEN
   RAISE EXCEPTION 'invalid stock decision' USING ERRCODE='23514';
 END IF;

 IF NEW.status='approved' THEN
   IF NEW.approved_by IS DISTINCT FROM NEW.decided_by OR NEW.approved_at IS DISTINCT FROM NEW.decided_at THEN
     RAISE EXCEPTION 'independent approval required' USING ERRCODE='23514';
   END IF;
   IF counting THEN change:=NEW.counted_quantity-NEW.expected_quantity;
   ELSE change:=-NEW.base_quantity;
   END IF;
   IF NOT EXISTS (SELECT FROM supply.balances bal JOIN supply.batches b ON b.id=bal.batch_id AND b.facility_id=bal.facility_id
     WHERE bal.facility_id=NEW.facility_id AND bal.batch_id=NEW.batch_id AND bal.location_id=NEW.location_id
       AND bal.version=NEW.balance_version+(change<>0)::integer AND b.version=NEW.batch_version
       AND bal.on_hand=NEW.expected_quantity+change AND bal.reserved=NEW.reserved_quantity)
     OR (change=0 AND NEW.movement_id IS NOT NULL)
     OR (change<>0 AND NOT EXISTS (SELECT FROM supply.movements m WHERE m.facility_id=NEW.facility_id
       AND m.id=NEW.movement_id AND m.batch_id=NEW.batch_id AND m.location_id=NEW.location_id AND m.delta=change
       AND m.created_by=NEW.decided_by AND m.source_revision=1 AND m.source_key=NEW.id::text
       AND m.source_domain=CASE WHEN counting THEN 'supply.count' ELSE 'supply.disposal' END
       AND m.kind=CASE WHEN counting THEN 'adjustment' ELSE 'destruction' END)) THEN
     RAISE EXCEPTION 'stock movement mismatch' USING ERRCODE='23514';
   END IF;
 ELSIF NEW.approved_by IS NOT NULL OR NEW.approved_at IS NOT NULL OR NEW.movement_id IS NOT NULL THEN
   RAISE EXCEPTION 'approval data without approval' USING ERRCODE='23514';
 END IF;
 IF NOT counting AND NEW.status IN ('pending','approved') THEN
   IF NOT EXISTS(SELECT FROM supply.batches b JOIN supply.items i ON i.id=b.item_id AND i.facility_id=b.facility_id
      WHERE b.facility_id=NEW.facility_id AND b.id=NEW.batch_id AND i.kind='consumable'
       AND (b.status IN ('quarantine','recalled') OR b.expires_on<(statement_timestamp() AT TIME ZONE 'Asia/Jakarta')::date)) THEN
     RAISE EXCEPTION 'ineligible destruction' USING ERRCODE='23514';
   END IF;
 END IF;
 RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION supply.check_stock_control() FROM PUBLIC;
CREATE TRIGGER supply_count_guard BEFORE INSERT OR UPDATE ON supply.counts
 FOR EACH ROW EXECUTE FUNCTION supply.check_stock_control();
CREATE TRIGGER supply_disposal_guard BEFORE INSERT OR UPDATE ON supply.disposals
 FOR EACH ROW EXECUTE FUNCTION supply.check_stock_control();
