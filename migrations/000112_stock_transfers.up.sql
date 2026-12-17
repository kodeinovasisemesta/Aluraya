-- A request does not reserve or move stock. The two custody changes are
-- independent commits. Their shared group_id is the immutable request ID.
CREATE TABLE supply.transfer_requests (
 id uuid PRIMARY KEY, facility_id uuid NOT NULL, UNIQUE(id,facility_id),
 batch_id uuid NOT NULL, FOREIGN KEY(batch_id,facility_id) REFERENCES supply.batches(id,facility_id),
 from_location_id uuid NOT NULL, FOREIGN KEY(from_location_id,facility_id) REFERENCES supply.locations(id,facility_id),
 to_location_id uuid NOT NULL, FOREIGN KEY(to_location_id,facility_id) REFERENCES supply.locations(id,facility_id),
 CHECK(from_location_id<>to_location_id),
 base_quantity numeric(20,4) NOT NULL CHECK(base_quantity>0 AND base_quantity<'Infinity'::numeric),
 source_key text NOT NULL CHECK(length(btrim(source_key)) BETWEEN 3 AND 128),
 reason text NOT NULL CHECK(length(btrim(reason)) BETWEEN 10 AND 1000),
 evidence_ref text NOT NULL CHECK(length(btrim(evidence_ref)) BETWEEN 3 AND 500),
 requested_by uuid NOT NULL REFERENCES iam.users(id), created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE UNIQUE INDEX transfer_source ON supply.transfer_requests(facility_id,lower(btrim(source_key)));
CREATE INDEX transfer_by_batch ON supply.transfer_requests(facility_id,batch_id);
CREATE INDEX transfer_by_destination ON supply.transfer_requests(facility_id,to_location_id);
CREATE TABLE supply.transfer_actions (
 transfer_id uuid NOT NULL,facility_id uuid NOT NULL,version bigint NOT NULL,
 PRIMARY KEY(transfer_id,version),
 FOREIGN KEY(transfer_id,facility_id) REFERENCES supply.transfer_requests(id,facility_id),
 action text NOT NULL CHECK((version=2 AND action IN ('reject','dispatch')) OR
                            (version=3 AND action IN ('receive','return'))),
 actor_id uuid NOT NULL REFERENCES iam.users(id),created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 reason text NOT NULL CHECK(length(btrim(reason)) BETWEEN 10 AND 1000),
 evidence_ref text NOT NULL CHECK(length(btrim(evidence_ref)) BETWEEN 3 AND 500),
 movement_id uuid UNIQUE,FOREIGN KEY(movement_id,facility_id) REFERENCES supply.movements(id,facility_id),
 CHECK((action='reject')=(movement_id IS NULL))
);

CREATE VIEW supply.transfer_register AS
 SELECT r.*,b.item_id,b.code AS batch_code,b.serial_number,i.code AS item_code,i.name AS item_name,i.base_unit,
   src.code AS from_code,dst.code AS to_code,
   CASE WHEN c.action='reject' THEN 'rejected' WHEN c.action='receive' THEN 'received'
        WHEN c.action='return' THEN 'returned' WHEN d.actor_id IS NOT NULL THEN 'in_transit'
        ELSE 'requested' END AS status,
   coalesce(c.version,d.version,1) AS version, coalesce(c.created_at,d.created_at,r.created_at) AS updated_at,
   d.actor_id AS dispatched_by,d.created_at AS dispatched_at,d.reason AS dispatch_reason,
   d.evidence_ref AS dispatch_evidence_ref,d.movement_id AS out_movement_id,
   c.actor_id AS closed_by,c.created_at AS closed_at,c.reason AS close_reason,
   c.evidence_ref AS close_evidence_ref,c.movement_id AS in_movement_id,
   CASE WHEN c.actor_id IS NOT NULL THEN ''
        WHEN b.status<>'released' OR NOT i.active OR b.expires_on<(statement_timestamp() AT TIME ZONE 'Asia/Jakarta')::date
          THEN 'Batch tidak layak atau item nonaktif.'
        WHEN NOT dst.active OR dst_wh.active IS DISTINCT FROM true THEN 'Lokasi atau gudang tujuan nonaktif.'
        WHEN d.actor_id IS NULL AND (NOT src.active OR src_wh.active IS DISTINCT FROM true)
          THEN 'Lokasi atau gudang asal nonaktif.'
        WHEN d.actor_id IS NULL AND coalesce(free.on_hand-free.reserved,0)<r.base_quantity
          THEN 'Stok bebas di lokasi asal tidak mencukupi.'
        ELSE '' END AS blocked_reason
 FROM supply.transfer_requests r
 JOIN supply.batches b ON b.facility_id=r.facility_id AND b.id=r.batch_id
 JOIN supply.items i ON i.facility_id=b.facility_id AND i.id=b.item_id
 JOIN supply.locations src ON src.facility_id=r.facility_id AND src.id=r.from_location_id
 JOIN supply.locations dst ON dst.facility_id=r.facility_id AND dst.id=r.to_location_id
 LEFT JOIN master.organization_nodes src_wh ON src_wh.facility_id=src.facility_id AND src_wh.id=src.warehouse_id
 LEFT JOIN master.organization_nodes dst_wh ON dst_wh.facility_id=dst.facility_id AND dst_wh.id=dst.warehouse_id
 LEFT JOIN supply.balances free ON free.facility_id=r.facility_id AND free.batch_id=r.batch_id AND free.location_id=r.from_location_id
 LEFT JOIN supply.transfer_actions d ON d.transfer_id=r.id AND d.action='dispatch'
 LEFT JOIN supply.transfer_actions c ON c.transfer_id=r.id AND c.action<>'dispatch';

-- Validate the irreversible hand-off against the actual ledger entry. Neither
-- a second close nor a receipt against a rejected request is possible.
CREATE FUNCTION supply.validate_transfer_action() RETURNS trigger
 LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $$
DECLARE
 r supply.transfer_register%ROWTYPE;
 target_location uuid;
BEGIN
 PERFORM pg_advisory_xact_lock(hashtextextended('supply:'||NEW.facility_id::text,0));
 SELECT * INTO r FROM supply.transfer_register WHERE facility_id=NEW.facility_id AND id=NEW.transfer_id;
 IF NOT FOUND OR r.version+1<>NEW.version
    OR (NEW.version=2 AND (r.status<>'requested' OR NEW.actor_id=r.requested_by))
    OR (NEW.version=3 AND (r.status<>'in_transit' OR NEW.actor_id=r.dispatched_by))
    OR NOT EXISTS (SELECT FROM iam.users u WHERE u.id=NEW.actor_id AND u.facility_id=NEW.facility_id AND u.active) THEN
   RAISE EXCEPTION 'invalid transfer hand-off' USING ERRCODE='23514';
 END IF;
 IF NEW.action='reject' THEN RETURN NEW; END IF;
 target_location:=CASE WHEN NEW.action='receive' THEN r.to_location_id ELSE r.from_location_id END;
 -- A return can always be documented even if the batch was recalled in
 -- transit. Its batch and location restrictions continue to apply.
 IF NEW.action<>'return' AND NOT EXISTS (
   SELECT FROM supply.batches b JOIN supply.items i ON i.facility_id=b.facility_id AND i.id=b.item_id
   WHERE b.facility_id=r.facility_id AND b.id=r.batch_id AND i.active AND b.status='released'
     AND (b.expires_on IS NULL OR b.expires_on>=(clock_timestamp() AT TIME ZONE 'Asia/Jakarta')::date)
 ) THEN RAISE EXCEPTION 'batch not transferable' USING ERRCODE='23514'; END IF;
 IF NEW.action<>'return' AND (
   SELECT count(*) FROM supply.locations l JOIN master.organization_nodes w ON w.id=l.warehouse_id AND w.facility_id=l.facility_id
   WHERE l.facility_id=r.facility_id AND l.active AND w.active
     AND (l.id=r.to_location_id OR (NEW.action='dispatch' AND l.id=r.from_location_id))
 )<>(CASE WHEN NEW.action='dispatch' THEN 2 ELSE 1 END) THEN
   RAISE EXCEPTION 'inactive transfer location' USING ERRCODE='23514';
 END IF;
 IF NOT EXISTS (
   SELECT FROM supply.movements m
   WHERE m.id=NEW.movement_id AND m.facility_id=r.facility_id AND m.group_id=r.id
     AND m.source_domain='supply.transfer' AND m.source_key=r.source_key AND m.source_revision=NEW.version
     AND m.item_id=r.item_id AND m.batch_id=r.batch_id AND m.created_by=NEW.actor_id
     AND m.location_id=target_location AND m.reason=NEW.reason AND m.evidence_ref=NEW.evidence_ref
     AND m.kind=CASE WHEN NEW.action='dispatch' THEN 'transfer_out' ELSE 'transfer_in' END
     AND m.delta=CASE WHEN NEW.action='dispatch' THEN -r.base_quantity ELSE r.base_quantity END
 ) OR NOT EXISTS (
   SELECT FROM supply.balances b WHERE b.facility_id=r.facility_id AND b.batch_id=r.batch_id
     AND b.location_id=target_location AND b.item_id=r.item_id AND b.on_hand=(
       SELECT sum(m.delta) FROM supply.movements m WHERE m.facility_id=r.facility_id
         AND m.batch_id=r.batch_id AND m.location_id=target_location)
 ) THEN RAISE EXCEPTION 'movement or stock does not match hand-off' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER supply_transfer_action_guard BEFORE INSERT ON supply.transfer_actions
 FOR EACH ROW EXECUTE FUNCTION supply.validate_transfer_action();

-- Existing completed legacy pairs remain immutable. A new transfer leg
-- cannot bypass the hand-off by posting an unbound movement.
CREATE FUNCTION supply.require_transfer_action() RETURNS trigger
 LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $$
BEGIN
 IF NOT EXISTS (SELECT FROM supply.transfer_actions a WHERE a.movement_id=NEW.id AND a.facility_id=NEW.facility_id) THEN
   RAISE EXCEPTION 'unbound transfer movement' USING ERRCODE='23514';
 END IF;
 RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER supply_transfer_movement_guard AFTER INSERT ON supply.movements
 DEFERRABLE INITIALLY DEFERRED FOR EACH ROW WHEN (NEW.kind IN ('transfer_in','transfer_out'))
 EXECUTE FUNCTION supply.require_transfer_action();

-- A serial in transit is still owned. A physical count, adjustment or
-- return cannot recreate it while both location balances are zero.
CREATE FUNCTION supply.guard_transit_serial() RETURNS trigger
 LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $$
BEGIN
 IF EXISTS (SELECT FROM supply.items WHERE facility_id=NEW.facility_id AND id=NEW.item_id AND serial_tracked)
    AND (SELECT coalesce(sum(on_hand),0) FROM supply.balances WHERE facility_id=NEW.facility_id AND batch_id=NEW.batch_id)
        + (SELECT coalesce(sum(base_quantity),0) FROM supply.transfer_register
             WHERE facility_id=NEW.facility_id AND batch_id=NEW.batch_id AND status='in_transit')>1 THEN
   RAISE EXCEPTION 'serial already in custody' USING ERRCODE='23514',CONSTRAINT='serial_in_transit';
 END IF;
 RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER supply_transit_serial_guard AFTER INSERT OR UPDATE ON supply.balances
 DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION supply.guard_transit_serial();

REVOKE ALL ON FUNCTION supply.guard_transit_serial(),supply.require_transfer_action(),supply.validate_transfer_action() FROM PUBLIC;
REVOKE ALL ON supply.transfer_requests,supply.transfer_actions,supply.transfer_register FROM PUBLIC,aluraya_runtime;
GRANT SELECT ON supply.transfer_requests,supply.transfer_actions,supply.transfer_register TO aluraya_runtime;
GRANT INSERT(id,facility_id,batch_id,from_location_id,to_location_id,base_quantity,source_key,reason,evidence_ref,requested_by)
 ON supply.transfer_requests TO aluraya_runtime;
GRANT INSERT(transfer_id,facility_id,version,action,actor_id,reason,evidence_ref,movement_id)
 ON supply.transfer_actions TO aluraya_runtime;
