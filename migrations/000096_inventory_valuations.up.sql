-- One cost pool per facility and batch. Order by recording, not by a possibly
-- backdated supplier document. The existing Supply lock orders all new writes.
-- Transfers inside the facility do not change its quantity or cost.
LOCK TABLE supply.movements IN SHARE ROW EXCLUSIVE MODE;
CREATE TABLE supply.valuation_order (
  facility_id uuid NOT NULL, batch_id uuid NOT NULL, movement_id uuid NOT NULL,
  position bigint GENERATED ALWAYS AS IDENTITY,
  PRIMARY KEY(facility_id,movement_id),
  UNIQUE(facility_id,batch_id,position),
  FOREIGN KEY(movement_id,facility_id) REFERENCES supply.movements(id,facility_id)
);
INSERT INTO supply.valuation_order(facility_id,batch_id,movement_id)
 SELECT facility_id,batch_id,id FROM supply.movements
 WHERE kind NOT IN ('transfer_in','transfer_out') AND delta<>0
 ORDER BY created_at,CASE WHEN kind IN ('opening','receipt') THEN 0 WHEN kind='return' THEN 2 ELSE 1 END,id;

CREATE FUNCTION supply.index_valuation_movement() RETURNS trigger LANGUAGE plpgsql
 SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
BEGIN
  PERFORM pg_advisory_xact_lock(hashtextextended('supply:'||NEW.facility_id::text,0));
  INSERT INTO supply.valuation_order(facility_id,batch_id,movement_id) VALUES(NEW.facility_id,NEW.batch_id,NEW.id);
  RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION supply.index_valuation_movement() FROM PUBLIC;
CREATE TRIGGER index_valuation_movement AFTER INSERT ON supply.movements FOR EACH ROW
 WHEN (NEW.kind NOT IN ('transfer_in','transfer_out') AND NEW.delta<>0)
 EXECUTE FUNCTION supply.index_valuation_movement();
REVOKE ALL ON supply.valuation_order FROM PUBLIC,aluraya_runtime;

CREATE TABLE finance.inventory_valuations (
  facility_id uuid NOT NULL, movement_id uuid NOT NULL, batch_id uuid NOT NULL,
  kind text NOT NULL, issue_movement_id uuid, delta numeric(20,4) NOT NULL,
  amount numeric(20,4) NOT NULL CHECK(amount>=0 AND amount<'Infinity'::numeric),
  quantity_after numeric(32,4) NOT NULL CHECK(quantity_after>=0 AND quantity_after<'Infinity'::numeric),
  value_after numeric(32,4) NOT NULL CHECK(value_after>=0 AND value_after<'Infinity'::numeric),
  inventory_account_id uuid NOT NULL, offset_account_id uuid NOT NULL, offset_dimension text NOT NULL,
  version bigint NOT NULL CHECK(version>0), status text NOT NULL,
  submitted_by uuid NOT NULL REFERENCES iam.users(id), submitted_at timestamptz NOT NULL,
  evidence_ref text NOT NULL CHECK(length(btrim(evidence_ref)) BETWEEN 10 AND 200),
  reviewed_by uuid REFERENCES iam.users(id), reviewed_at timestamptz, review_ref text,
  request_key uuid NOT NULL, request_hash text NOT NULL CHECK(request_hash ~ '^[0-9a-f]{64}$'),
  PRIMARY KEY(facility_id,movement_id),
  FOREIGN KEY(facility_id,movement_id) REFERENCES supply.valuation_order(facility_id,movement_id),
  FOREIGN KEY(inventory_account_id,facility_id) REFERENCES finance.accounts(id,facility_id),
  FOREIGN KEY(offset_account_id,facility_id) REFERENCES finance.accounts(id,facility_id),
  CHECK(inventory_account_id<>offset_account_id),
  CHECK(quantity_after<>0 OR value_after=0),
  CHECK((status='submitted' AND reviewed_by IS NULL AND reviewed_at IS NULL AND review_ref IS NULL)
    OR (status IN ('approved','returned') AND reviewed_by IS NOT NULL AND reviewed_by<>submitted_by
      AND reviewed_at IS NOT NULL AND reviewed_at>=submitted_at AND review_ref IS NOT NULL
      AND length(btrim(review_ref)) BETWEEN 10 AND 200))
);
CREATE INDEX inventory_cost_returns ON finance.inventory_valuations(facility_id,issue_movement_id)
 WHERE status='approved' AND kind='return';
CREATE TABLE finance.inventory_valuation_history (
  LIKE finance.inventory_valuations INCLUDING CONSTRAINTS,
  PRIMARY KEY(facility_id,movement_id,version)
);
CREATE UNIQUE INDEX inventory_request_once ON finance.inventory_valuation_history
 (facility_id,COALESCE(reviewed_by,submitted_by),request_key);
REVOKE ALL ON finance.inventory_valuations,finance.inventory_valuation_history FROM PUBLIC,aluraya_runtime;
GRANT SELECT, INSERT, UPDATE ON finance.inventory_valuations TO aluraya_runtime;
GRANT SELECT ON finance.inventory_valuation_history TO aluraya_runtime;

-- Exact half-up to 1/10000 IDR. div keeps large integer ratios exact without
-- an intermediate rounded unit price. The last unit takes the residual.
CREATE FUNCTION finance.proportional_cost(total numeric,part numeric,whole numeric)
 RETURNS numeric LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE AS $$
 SELECT div(20000 * total * part + whole,2 * whole) * 0.0001
$$;
GRANT EXECUTE ON FUNCTION finance.proportional_cost(numeric,numeric,numeric) TO aluraya_runtime;

-- Both the preview and the write guard use the same predecessor. An approval
-- is final, so at most one pending movement per batch can be valued.
CREATE VIEW finance.inventory_cost_basis AS
WITH facts AS (
 SELECT m.facility_id,m.id AS movement_id,m.batch_id,m.item_id,m.location_id,m.kind,m.issue_movement_id,
        m.source_domain,m.occurred_at,m.delta,o.position,
        prev.movement_id AS predecessor,prior.inventory_account_id,
        COALESCE(prior.quantity_after,0.0000) AS qty,COALESCE(prior.value_after,0.0000) AS carrying,
        original.offset_account_id AS original_offset_id,
        CASE m.kind
          WHEN 'opening' THEN 'inventory_opening'
          WHEN 'receipt' THEN 'purchase_clearing'
          WHEN 'adjustment' THEN 'stock_variance'
          WHEN 'destruction' THEN 'stock_loss'
          WHEN 'return' THEN original.offset_dimension
          WHEN 'issue' THEN CASE m.source_domain WHEN 'pharmacy.dispensing' THEN 'cogs'
                                                WHEN 'care.consumption' THEN 'unit_expense' END
        END AS offset_dimension,
        CASE
          WHEN prev.movement_id IS NOT NULL AND prior.movement_id IS NULL THEN 'Selesaikan valuasi mutasi sebelumnya pada batch ini.'
          WHEN m.kind='issue' AND m.source_domain NOT IN ('pharmacy.dispensing','care.consumption') THEN 'Periksa sumber pengeluaran stok.'
          WHEN m.kind='return' AND (original.movement_id IS NULL OR original_move.source_domain<>m.source_domain
                 OR returned.qty+m.delta > -original.delta) THEN 'Periksa pengeluaran asal dan jumlah retur.'
          WHEN m.delta<0 AND -m.delta>COALESCE(prior.quantity_after,0) THEN 'Jumlah keluar melebihi stok yang telah dinilai.'
        END AS reason,
        CASE WHEN m.kind='return' AND original.movement_id IS NOT NULL THEN
          finance.proportional_cost(original.amount,returned.qty+m.delta,-original.delta)-returned.cost
          WHEN m.delta<0 AND prior.quantity_after>0 THEN
          finance.proportional_cost(prior.value_after,-m.delta,prior.quantity_after)
        END AS expected_amount
 FROM supply.valuation_order o
 JOIN supply.movements m ON m.id=o.movement_id AND m.facility_id=o.facility_id
 LEFT JOIN LATERAL (
    SELECT x.movement_id FROM supply.valuation_order x
    WHERE x.facility_id=o.facility_id AND x.batch_id=o.batch_id AND x.position<o.position
    ORDER BY x.position DESC LIMIT 1
 ) prev ON true
 LEFT JOIN finance.inventory_valuations prior ON prior.facility_id=o.facility_id AND prior.movement_id=prev.movement_id AND prior.status='approved'
 LEFT JOIN finance.inventory_valuations original ON m.kind='return' AND original.facility_id=o.facility_id AND original.movement_id=m.issue_movement_id
    AND original.batch_id=o.batch_id AND original.kind='issue' AND original.status='approved'
 LEFT JOIN supply.movements original_move ON original_move.facility_id=original.facility_id AND original_move.id=original.movement_id
 LEFT JOIN LATERAL (
    SELECT COALESCE(sum(r.delta),0) AS qty,COALESCE(sum(r.amount),0) AS cost
    FROM finance.inventory_valuations r JOIN supply.valuation_order ro
      ON ro.movement_id=r.movement_id AND ro.facility_id=r.facility_id
    WHERE m.kind='return' AND r.facility_id=o.facility_id AND r.issue_movement_id=m.issue_movement_id
      AND r.status='approved' AND r.kind='return' AND ro.position<o.position
 ) returned ON true
)
SELECT *,CASE WHEN reason IS NOT NULL THEN reason
              WHEN expected_amount>9999999999999999.9999 OR expected_amount<0 THEN 'Nilai biaya berada di luar batas pencatatan.'
         END AS blocked_reason FROM facts;
REVOKE ALL ON finance.inventory_cost_basis FROM PUBLIC,aluraya_runtime;

CREATE VIEW finance.inventory_valuation_worklist AS
 SELECT b.facility_id,b.position,b.movement_id,b.kind,b.issue_movement_id,b.source_domain,b.occurred_at,b.delta,
    i.code AS item_code,i.name AS item_name,i.base_unit,bt.code AS batch_code,l.code AS location_code,
    CASE WHEN b.blocked_reason IS NOT NULL THEN 'blocked' ELSE COALESCE(v.status,'pending') END AS status,
    COALESCE(v.version,0) AS version,b.blocked_reason,b.offset_dimension,
    CASE WHEN b.blocked_reason IS NULL THEN COALESCE(v.amount,b.expected_amount) END AS amount,
    CASE WHEN b.blocked_reason IS NULL THEN COALESCE(v.quantity_after,b.qty+b.delta) END AS quantity_after,
    CASE WHEN b.blocked_reason IS NULL THEN COALESCE(v.value_after,b.carrying + sign(b.delta)*b.expected_amount) END AS value_after,
    b.inventory_account_id IS NOT NULL AS inventory_locked,
    ia.code AS inventory_account, oa.code AS offset_account,v.evidence_ref,v.review_ref,v.submitted_by,
    v.submitted_at,v.reviewed_at
 FROM finance.inventory_cost_basis b
 JOIN supply.items i ON i.id=b.item_id AND i.facility_id=b.facility_id
 JOIN supply.batches bt ON bt.id=b.batch_id AND bt.facility_id=b.facility_id
 JOIN supply.locations l ON l.id=b.location_id AND l.facility_id=b.facility_id
 LEFT JOIN finance.inventory_valuations v ON v.movement_id=b.movement_id AND v.facility_id=b.facility_id
 LEFT JOIN finance.accounts ia ON ia.id=COALESCE(b.inventory_account_id,v.inventory_account_id) AND ia.facility_id=b.facility_id
 LEFT JOIN finance.accounts oa ON oa.id=COALESCE(b.original_offset_id,v.offset_account_id) AND oa.facility_id=b.facility_id;
GRANT SELECT ON finance.inventory_valuation_worklist TO aluraya_runtime;

-- Only approved effects enter the subledger totals. Outstanding movements
-- remain visible even when an entire batch is missing its acquisition evidence.
CREATE VIEW finance.inventory_valuation_summary AS
 SELECT o.facility_id,count(DISTINCT o.batch_id) AS batch_count,
   count(*) FILTER (WHERE v.movement_id IS NULL) AS unvalued_count,
   COALESCE(sum(sign(v.delta)*v.amount),0.0000) AS inventory_value,
   COALESCE(sum(-sign(v.delta)*v.amount) FILTER (WHERE v.offset_dimension='cogs'),0.0000) AS net_cogs,
   COALESCE(sum(-sign(v.delta)*v.amount) FILTER (WHERE v.offset_dimension='unit_expense'),0.0000) AS unit_expense,
   count(*) FILTER (WHERE v.amount>0 AND e.id IS NULL) AS unposted_count,
   COALESCE(sum(posted.net),0.0000) AS posted_inventory_value,
   COALESCE(sum(sign(v.delta)*v.amount),0.0000)-COALESCE(sum(posted.net),0.0000) AS inventory_difference
 FROM supply.valuation_order o
 LEFT JOIN finance.inventory_valuations v ON v.facility_id=o.facility_id AND v.movement_id=o.movement_id AND v.status='approved'
 LEFT JOIN finance.settlement_intents s ON s.facility_id=v.facility_id AND s.kind='inventory_cost' AND s.source_id=v.movement_id
 LEFT JOIN finance.native_ledger_entries e ON e.facility_id=s.facility_id AND e.source_kind='settlement' AND e.source_id=s.id
 -- Use the actual inventory lines, not the journal approval status. Independent
 -- reversals are rejected for these sources. Returns are valued separately.
 LEFT JOIN LATERAL (
   SELECT sum((l->>'dr')::numeric - (l->>'cr')::numeric) AS net FROM jsonb_array_elements(e.lines) l
    WHERE l->>'dimension'='inventory' AND l->>'account_id'=v.inventory_account_id::text
 ) posted ON true
 GROUP BY o.facility_id;
GRANT SELECT ON finance.inventory_valuation_summary TO aluraya_runtime;

CREATE FUNCTION finance.guard_inventory_valuation() RETURNS trigger LANGUAGE plpgsql
 SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
DECLARE
 b finance.inventory_cost_basis%ROWTYPE;
 a finance.accounts%ROWTYPE;
 matches int:=0;
BEGIN
 IF current_setting('transaction_isolation')<>'read committed' THEN
   RAISE EXCEPTION 'valuation requires current stock' USING ERRCODE='23514';
 END IF;
 IF TG_OP='INSERT' THEN
   IF NEW.status<>'submitted' OR NEW.version<>1 THEN
     RAISE EXCEPTION 'initial submission required' USING ERRCODE='23514';
   END IF;
 ELSE
   IF (NEW.facility_id,NEW.movement_id) IS DISTINCT FROM (OLD.facility_id,OLD.movement_id)
     OR NEW.version<>OLD.version+1 OR NOT (
        (OLD.status='returned' AND NEW.status='submitted') OR
        (OLD.status='submitted' AND NEW.status IN ('returned','approved'))) THEN
     RAISE EXCEPTION 'valuation version or state changed' USING ERRCODE='23514';
   END IF;
   IF OLD.status='submitted' AND (to_jsonb(OLD)-ARRAY['status','version','reviewed_by','reviewed_at','review_ref','request_key','request_hash'])
      IS DISTINCT FROM (to_jsonb(NEW)-ARRAY['status','version','reviewed_by','reviewed_at','review_ref','request_key','request_hash']) THEN
     RAISE EXCEPTION 'review may not change cost or accounts' USING ERRCODE='23514';
   END IF;
 END IF;
 -- The same transaction-bound MFA session and scoped grants as direct transfers.
 IF NEW.status='submitted' THEN
   PERFORM finance.authorize_transfer(NEW.facility_id,NEW.submitted_by,'finance.write');
   NEW.submitted_at:=clock_timestamp();
 ELSE
   PERFORM finance.authorize_transfer(NEW.facility_id,NEW.reviewed_by,'finance.review');
   NEW.reviewed_at:=clock_timestamp();
   IF NEW.status='returned' THEN RETURN NEW; END IF;
 END IF;
 SELECT * INTO b FROM finance.inventory_cost_basis WHERE facility_id=NEW.facility_id AND movement_id=NEW.movement_id;
 IF NOT FOUND OR b.blocked_reason IS NOT NULL OR b.offset_dimension IS NULL
   OR (b.expected_amount IS NULL AND NEW.amount<=0)
   OR (b.expected_amount IS NOT NULL AND NEW.amount IS DISTINCT FROM b.expected_amount)
   OR (b.inventory_account_id IS NOT NULL AND NEW.inventory_account_id<>b.inventory_account_id)
   OR (b.original_offset_id IS NOT NULL AND NEW.offset_account_id<>b.original_offset_id) THEN
   RAISE EXCEPTION 'invalid cost, predecessor or account' USING ERRCODE='23514', CONSTRAINT='inventory_cost_changed';
 END IF;
 FOR a IN SELECT * FROM finance.accounts WHERE facility_id=NEW.facility_id
           AND id IN (NEW.inventory_account_id,NEW.offset_account_id) ORDER BY lower(code),id FOR SHARE
 LOOP
   IF a.status<>'active' OR finance.coa_matches_dimension(
        CASE WHEN a.id=NEW.inventory_account_id THEN 'inventory' ELSE b.offset_dimension END,
        a.category,a.normal_balance) IS NOT TRUE THEN
     RAISE EXCEPTION 'invalid inventory COA' USING ERRCODE='23514', CONSTRAINT='finance_mapping_coa';
   END IF;
   matches:=matches+1;
 END LOOP;
 IF matches<>2 THEN RAISE EXCEPTION 'missing inventory accounts' USING ERRCODE='23514'; END IF;
 NEW.kind:=b.kind;
 NEW.delta:=b.delta;
 NEW.batch_id:=b.batch_id;
 NEW.issue_movement_id:=b.issue_movement_id;
 NEW.offset_dimension:=b.offset_dimension;
 NEW.quantity_after:=b.qty+b.delta;
 NEW.value_after:=b.carrying+sign(b.delta)*NEW.amount;
 RETURN NEW;
END $$;
CREATE TRIGGER guard_inventory_valuation BEFORE INSERT OR UPDATE ON finance.inventory_valuations
 FOR EACH ROW EXECUTE FUNCTION finance.guard_inventory_valuation();

CREATE FUNCTION finance.record_inventory_history() RETURNS trigger LANGUAGE plpgsql
 SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
BEGIN
 INSERT INTO finance.inventory_valuation_history SELECT NEW.*;
 RETURN NULL;
END $$;
CREATE TRIGGER record_inventory_history AFTER INSERT OR UPDATE ON finance.inventory_valuations
 FOR EACH ROW EXECUTE FUNCTION finance.record_inventory_history();
