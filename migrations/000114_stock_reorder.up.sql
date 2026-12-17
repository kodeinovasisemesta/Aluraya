-- One replenishment policy for an item at a physical destination. Batches,
-- reservations and outstanding orders remain owned by the stock ledger and
-- procurement. A suggestion never reserves budget or creates a PO by itself.
CREATE TABLE supply.reorder_rules (
 id uuid PRIMARY KEY, facility_id uuid NOT NULL, UNIQUE(id,facility_id),
 item_id uuid NOT NULL, location_id uuid NOT NULL, UNIQUE(facility_id,item_id,location_id),
 FOREIGN KEY(item_id,facility_id) REFERENCES supply.items(id,facility_id),
 FOREIGN KEY(location_id,facility_id) REFERENCES supply.locations(id,facility_id),
 minimum numeric(20,4) NOT NULL CHECK(minimum>=0),
 target numeric(20,4) NOT NULL CHECK(target>minimum AND target<'Infinity'::numeric),
 active boolean NOT NULL, version bigint NOT NULL CHECK(version>0),
 evidence_ref text NOT NULL CHECK(length(btrim(evidence_ref)) BETWEEN 10 AND 200),
 updated_by uuid NOT NULL REFERENCES iam.users(id), updated_at timestamptz NOT NULL
);
ALTER TABLE supply.purchase_requisitions ADD COLUMN reorder_rule_id uuid,
 ADD FOREIGN KEY(reorder_rule_id,facility_id) REFERENCES supply.reorder_rules(id,facility_id);
CREATE INDEX requisitions_reorder ON supply.purchase_requisitions(reorder_rule_id)
 WHERE reorder_rule_id IS NOT NULL AND declined_at IS NULL;
GRANT SELECT,INSERT ON supply.reorder_rules TO aluraya_runtime;
GRANT UPDATE(minimum,target,active,version,evidence_ref,updated_by,updated_at)
 ON supply.reorder_rules TO aluraya_runtime;
GRANT INSERT(reorder_rule_id) ON supply.purchase_requisitions TO aluraya_runtime;

-- Stock expiry follows supply.eligible (last usable day inclusive in WIB).
-- An order and its originating requisition are a single commitment. Only
-- outstanding quantities assigned to this destination cover its shortfall.
CREATE VIEW supply.reorder_queue AS
 SELECT x.*,CASE WHEN enabled AND projected<=minimum THEN target-projected ELSE 0.0000 END AS suggested
 FROM (
   SELECT r.*,i.code AS item_code,i.name AS item_name,i.base_unit,i.serial_tracked,
     l.code AS location_code,l.name AS location_name,
     (r.active AND l.active AND w.active AND i.active) AS enabled,
     stock.available,stock.excluded,road.in_transit,orders.outstanding,
     stock.available+road.in_transit+orders.outstanding AS projected
   FROM supply.reorder_rules r
   JOIN supply.items i ON i.id=r.item_id AND i.facility_id=r.facility_id
   JOIN supply.locations l ON l.id=r.location_id AND l.facility_id=r.facility_id
   JOIN master.organization_nodes w ON w.id=l.warehouse_id AND w.facility_id=l.facility_id
   CROSS JOIN LATERAL (
     SELECT v.usable AS available,v.physical-v.usable AS excluded FROM (
       SELECT coalesce(sum(b.on_hand),0.0000) AS physical,
           coalesce(sum(b.on_hand-b.reserved) FILTER (WHERE t.status='released' AND
             (t.expires_on IS NULL OR t.expires_on>=(statement_timestamp() AT TIME ZONE 'Asia/Jakarta')::date)),0.0000) AS usable
       FROM supply.balances b JOIN supply.batches t ON t.id=b.batch_id AND t.facility_id=b.facility_id
       WHERE b.facility_id=r.facility_id AND b.item_id=r.item_id AND b.location_id=r.location_id
     ) v
   ) stock
   CROSS JOIN LATERAL (
     SELECT coalesce(sum(d.base_quantity),0.0000) AS in_transit
     FROM supply.transfer_register d WHERE d.facility_id=r.facility_id AND d.item_id=r.item_id
       AND d.to_location_id=r.location_id AND d.status='in_transit' AND coalesce(d.blocked_reason,'')=''
   ) road
   CROSS JOIN LATERAL (
     SELECT coalesce(sum(pr.quantity-received.qty),0.0000) AS outstanding
     FROM supply.purchase_requisitions pr
     JOIN supply.purchase_budgets pb ON pb.id=pr.budget_id
     LEFT JOIN supply.purchase_orders po ON po.requisition_id=pr.id
     CROSS JOIN LATERAL (
       SELECT coalesce(sum(x.quantity),0.0000) AS qty
       FROM supply.purchase_order_lines pl JOIN supply.purchase_receipts x ON x.line_id=pl.id
       WHERE pl.po_id=po.id
     ) received
     WHERE pr.facility_id=r.facility_id AND pr.reorder_rule_id=r.id
       AND pr.declined_at IS NULL AND po.cancelled_at IS NULL
       -- A prior-year request can no longer become a PO. A previously issued
       -- PO still covers the destination until it is received or cancelled.
       AND (po.id IS NOT NULL OR pb.year=extract(year FROM statement_timestamp() AT TIME ZONE 'Asia/Jakarta'))
   ) orders
 ) x;
GRANT SELECT ON supply.reorder_queue TO aluraya_runtime;

CREATE FUNCTION supply.check_reorder_request() RETURNS trigger LANGUAGE plpgsql
 SET search_path=pg_catalog,pg_temp AS $$
BEGIN
 IF current_setting('transaction_isolation')<>'read committed' THEN
   RAISE EXCEPTION 'current stock required' USING ERRCODE='23514';
 END IF;
 PERFORM pg_advisory_xact_lock(hashtextextended('supply:'||NEW.facility_id::text,0));
 IF NEW.kind<>'inventory' OR NOT EXISTS (
   SELECT FROM supply.reorder_queue q WHERE q.id=NEW.reorder_rule_id AND q.facility_id=NEW.facility_id
    AND q.item_id=NEW.item_id AND q.suggested>0 AND q.suggested=NEW.quantity
 ) THEN RAISE EXCEPTION 'reorder quantity changed' USING ERRCODE='23514',CONSTRAINT='reorder_changed'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER reorder_request_guard BEFORE INSERT ON supply.purchase_requisitions
 FOR EACH ROW WHEN (NEW.reorder_rule_id IS NOT NULL) EXECUTE FUNCTION supply.check_reorder_request();

CREATE FUNCTION supply.check_reorder_destination() RETURNS trigger LANGUAGE plpgsql
 SET search_path=pg_catalog,pg_temp AS $$
BEGIN
 IF EXISTS (SELECT FROM supply.purchase_order_lines l JOIN supply.purchase_orders p ON p.id=l.po_id
   JOIN supply.purchase_requisitions r ON r.id=p.requisition_id JOIN supply.reorder_rules q ON q.id=r.reorder_rule_id
   WHERE l.id=NEW.line_id AND q.location_id<>NEW.location_id) THEN
   RAISE EXCEPTION 'incorrect stock destination' USING ERRCODE='23514',CONSTRAINT='reorder_destination';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER reorder_receipt_guard BEFORE INSERT ON supply.purchase_receipts
 FOR EACH ROW EXECUTE FUNCTION supply.check_reorder_destination();
REVOKE ALL ON FUNCTION supply.check_reorder_request(), supply.check_reorder_destination() FROM PUBLIC;
CREATE INDEX IF NOT EXISTS balances_reorder_lookup ON supply.balances(facility_id,item_id,location_id);
