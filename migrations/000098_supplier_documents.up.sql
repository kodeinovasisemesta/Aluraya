-- Supplier documents never change the posted cost or quantity of a stock event.
-- A returned proposal remains visible. Resubmission uses a new document.
CREATE TABLE finance.supplier_documents (
 id uuid PRIMARY KEY, facility_id uuid NOT NULL,
 kind text NOT NULL CHECK(kind IN ('price_correction','supplier_invoice','supplier_payment')),
 status text NOT NULL, version bigint NOT NULL, UNIQUE(id,facility_id),
 reference text NOT NULL CHECK(reference ~ '^[A-Za-z0-9][A-Za-z0-9._/-]{0,63}$'
   OR (statement_id IS NOT NULL AND reference ~ '^[A-Za-z0-9_.-]{1,64}$')),
 supplier_code text NOT NULL DEFAULT '', supplier_name text NOT NULL DEFAULT '',
 invoice_date date, due_date date, invoice_id uuid,
 movement_ids uuid[] NOT NULL DEFAULT '{}', receipts jsonb NOT NULL DEFAULT '[]',
 previous_amount numeric(20,4), corrected_amount numeric(20,4),
 amount numeric(20,4) NOT NULL CHECK(amount>0 AND amount<'Infinity'::numeric),
 debit_account_id uuid NOT NULL, credit_account_id uuid NOT NULL,
 debit_dimension text NOT NULL, credit_dimension text NOT NULL,
 cash_account_id uuid, statement_id uuid,
 statement_active_status text GENERATED ALWAYS AS
   (CASE WHEN statement_id IS NOT NULL AND status IN ('submitted','approved') THEN 'approved'::text END) STORED,
 occurred_at timestamptz NOT NULL, created_by uuid NOT NULL REFERENCES iam.users(id),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(), evidence_ref text NOT NULL CHECK(length(btrim(evidence_ref)) BETWEEN 10 AND 200),
 reviewed_by uuid REFERENCES iam.users(id), reviewed_at timestamptz, review_ref text,
 request_key uuid NOT NULL, request_hash text NOT NULL CHECK(request_hash ~ '^[0-9a-f]{64}$'),
 FOREIGN KEY(invoice_id,facility_id) REFERENCES finance.supplier_documents(id,facility_id),
 FOREIGN KEY(debit_account_id,facility_id) REFERENCES finance.accounts(id,facility_id),
 FOREIGN KEY(credit_account_id,facility_id) REFERENCES finance.accounts(id,facility_id),
 FOREIGN KEY(cash_account_id,facility_id) REFERENCES finance.cash_bank_accounts(id,facility_id),
 FOREIGN KEY(statement_id,facility_id, cash_account_id, statement_active_status)
   REFERENCES finance.bank_statement_lines(id,facility_id,account_id,status),
 CHECK(debit_account_id<>credit_account_id AND occurred_at<=created_at AND isfinite(occurred_at)),
 CHECK((status='submitted' AND version=1 AND reviewed_by IS NULL AND reviewed_at IS NULL AND review_ref IS NULL)
    OR (status IN ('approved','returned') AND version=2 AND reviewed_by IS NOT NULL AND reviewed_by<>created_by
       AND reviewed_at IS NOT NULL AND reviewed_at>=created_at AND review_ref IS NOT NULL AND length(btrim(review_ref)) BETWEEN 10 AND 200)),
 CHECK((kind='supplier_payment' AND invoice_id IS NOT NULL AND cash_account_id IS NOT NULL AND cardinality(movement_ids)=0)
    OR (kind<>'supplier_payment' AND invoice_id IS NULL AND cash_account_id IS NULL AND statement_id IS NULL
        AND array_ndims(movement_ids)=1 AND array_lower(movement_ids,1)=1 AND cardinality(movement_ids) BETWEEN 1 AND 50)),
 CHECK((kind='price_correction' AND cardinality(movement_ids)=1 AND previous_amount IS NOT NULL AND corrected_amount IS NOT NULL
         AND previous_amount>0 AND corrected_amount>0 AND supplier_code='' AND supplier_name='' AND invoice_date IS NULL AND due_date IS NULL)
    OR (kind<>'price_correction' AND previous_amount IS NULL AND corrected_amount IS NULL
         AND supplier_code ~ '^[A-Za-z0-9][A-Za-z0-9._/-]{0,63}$' AND length(btrim(supplier_name)) BETWEEN 2 AND 120
         AND invoice_date IS NOT NULL AND due_date IS NOT NULL AND due_date>=invoice_date AND isfinite(due_date)))
);
CREATE UNIQUE INDEX supplier_invoice_reference ON finance.supplier_documents(facility_id,lower(supplier_code),lower(reference))
 WHERE kind='supplier_invoice' AND status<>'returned';
CREATE UNIQUE INDEX supplier_payment_reference ON finance.supplier_documents(facility_id,cash_account_id,lower(reference))
 WHERE kind='supplier_payment' AND status<>'returned';
CREATE UNIQUE INDEX supplier_correction_reference ON finance.supplier_documents(facility_id,lower(reference))
 WHERE kind='price_correction' AND status<>'returned';
CREATE INDEX supplier_receipt_ids ON finance.supplier_documents USING gin(movement_ids);
CREATE INDEX supplier_queue ON finance.supplier_documents(facility_id,created_at DESC,id DESC);
CREATE INDEX supplier_outflows ON finance.supplier_documents(facility_id,invoice_id,status) WHERE invoice_id IS NOT NULL;
CREATE INDEX supplier_bank_line ON finance.supplier_documents(facility_id,statement_id) WHERE statement_id IS NOT NULL;
CREATE INDEX supplier_reprice ON finance.supplier_documents(facility_id,(movement_ids[1])) WHERE kind='price_correction';
CREATE TABLE finance.supplier_requests (
 facility_id uuid NOT NULL,actor_id uuid NOT NULL,request_key uuid NOT NULL,request_hash text NOT NULL,
 document_id uuid NOT NULL, PRIMARY KEY(facility_id,actor_id,request_key),
 FOREIGN KEY(document_id,facility_id) REFERENCES finance.supplier_documents(id,facility_id)
);
CREATE TABLE finance.supplier_receipt_claims (
 facility_id uuid NOT NULL,movement_id uuid NOT NULL,document_id uuid NOT NULL,
 PRIMARY KEY(facility_id,movement_id),
 FOREIGN KEY(facility_id,movement_id) REFERENCES finance.inventory_valuations(facility_id,movement_id),
 FOREIGN KEY(document_id,facility_id) REFERENCES finance.supplier_documents(id,facility_id)
);
REVOKE ALL ON finance.supplier_documents,finance.supplier_requests,finance.supplier_receipt_claims FROM PUBLIC,aluraya_runtime;
GRANT SELECT ON finance.supplier_documents,finance.supplier_requests TO aluraya_runtime;
GRANT INSERT,UPDATE ON finance.supplier_documents TO aluraya_runtime;

CREATE VIEW finance.receipt_price_changes AS
 SELECT facility_id,movement_ids[1] AS movement_id,
        COALESCE(sum(corrected_amount-previous_amount) FILTER (WHERE status='approved'),0.0000) AS delta,
        bool_or(status='submitted') AS pending
 FROM finance.supplier_documents WHERE kind='price_correction' AND status<>'returned'
 GROUP BY facility_id,movement_ids[1];
REVOKE ALL ON finance.receipt_price_changes FROM PUBLIC,aluraya_runtime;

-- Only the last approved receipt in the batch can be repriced. This avoids
-- rewriting an issue or return that has already consumed its old cost.
CREATE VIEW finance.supplier_receipts AS
 SELECT v.facility_id,v.movement_id,v.inventory_account_id,v.offset_account_id,
   ia.code AS inventory_account,ca.code AS clearing_account,i.code AS item_code,i.name AS item_name,
   b.code AS batch_code,l.code AS location_code,m.occurred_at,v.delta,
   v.amount+COALESCE(c.delta,0.0000) AS amount,
   NOT EXISTS (SELECT FROM supply.valuation_order nx JOIN finance.inventory_valuations x
      ON x.facility_id=nx.facility_id AND x.movement_id=nx.movement_id
      WHERE nx.facility_id=o.facility_id AND nx.batch_id=o.batch_id AND nx.position>o.position
        AND x.status IN ('submitted','approved')) AS can_correct
 FROM finance.inventory_valuations v
 JOIN supply.valuation_order o ON o.facility_id=v.facility_id AND o.movement_id=v.movement_id
 JOIN supply.movements m ON m.facility_id=o.facility_id AND m.id=o.movement_id
 JOIN supply.batches b ON b.id=m.batch_id AND b.facility_id=m.facility_id
 JOIN supply.items i ON i.id=m.item_id AND i.facility_id=m.facility_id
 JOIN supply.locations l ON l.id=m.location_id AND l.facility_id=m.facility_id
 JOIN finance.accounts ia ON ia.facility_id=v.facility_id AND ia.id=v.inventory_account_id
 JOIN finance.accounts ca ON ca.facility_id=v.facility_id AND ca.id=v.offset_account_id
 LEFT JOIN finance.receipt_price_changes c ON c.facility_id=v.facility_id AND c.movement_id=v.movement_id
 WHERE v.kind='receipt' AND v.status='approved' AND NOT EXISTS (
   SELECT FROM finance.supplier_receipt_claims r WHERE r.facility_id=v.facility_id AND r.movement_id=v.movement_id
 );
GRANT SELECT ON finance.supplier_receipts TO aluraya_runtime;

CREATE VIEW finance.supplier_funds AS
 SELECT cb.facility_id,cb.id AS cash_account_id,cb.code,cb.name,cb.kind,ca.code AS coa_code,cf.cutoff_at,
        b.id AS statement_id,b.reference,b.booked_date,b.amount
 FROM finance.cash_bank_accounts cb
 JOIN finance.cash_bank_cutoffs cf ON cf.account_id=cb.id AND cf.facility_id=cb.facility_id AND cf.status='approved'
 JOIN finance.accounts ca ON ca.id=cb.coa_account_id AND ca.facility_id=cb.facility_id AND ca.status='active'
 LEFT JOIN finance.bank_statement_lines b ON cb.kind='bank' AND b.facility_id=cb.facility_id AND b.account_id=cb.id
   AND b.status='approved' AND b.direction='out' AND b.binding_kind='none'
   AND b.booked_date::date BETWEEN (cf.cutoff_at AT TIME ZONE 'Asia/Jakarta')::date AND (now() AT TIME ZONE 'Asia/Jakarta')::date
   AND NOT EXISTS (SELECT FROM finance.bank_statement_uses u WHERE u.facility_id=b.facility_id AND u.statement_id=b.id)
 WHERE cb.status='active' AND (cb.kind='cash' OR b.id IS NOT NULL);
GRANT SELECT ON finance.supplier_funds TO aluraya_runtime;

-- Derive journal sides here from authoritative records. Decisions cannot edit
-- the evidence or accounts. Serialize reservations with valuation approvals.
CREATE FUNCTION finance.guard_supplier_document() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
DECLARE
 r record;
 inv finance.supplier_documents%ROWTYPE;
 cb finance.cash_bank_accounts%ROWTYPE;
 used numeric;
 lines integer:=0;
 total numeric:=0;
BEGIN
 IF current_setting('transaction_isolation')<>'read committed' THEN
   RAISE EXCEPTION 'current supplier state required' USING ERRCODE='23514';
 END IF;
 PERFORM pg_advisory_xact_lock(hashtextextended('supply:'||NEW.facility_id::text,0));
 IF TG_OP='UPDATE' THEN
   IF OLD.status<>'submitted' OR NEW.status NOT IN ('approved','returned') OR NEW.version<>2 OR
      (to_jsonb(NEW)-ARRAY['status','version','reviewed_by','reviewed_at','review_ref','request_key','request_hash','statement_active_status'])
      IS DISTINCT FROM
      (to_jsonb(OLD)-ARRAY['status','version','reviewed_by','reviewed_at','review_ref','request_key','request_hash','statement_active_status']) THEN
     RAISE EXCEPTION 'immutable supplier document' USING ERRCODE='23514';
   END IF;
   NEW.reviewed_at:=clock_timestamp();
   IF NEW.status='returned' THEN RETURN NEW; END IF;
 ELSE
   IF NEW.status<>'submitted' THEN RAISE EXCEPTION 'submission required' USING ERRCODE='23514'; END IF;
   NEW.created_at:=clock_timestamp();
   NEW.receipts:='[]';
   IF NEW.kind IN ('supplier_invoice','price_correction') THEN
     FOR r IN SELECT * FROM finance.supplier_receipts
            WHERE facility_id=NEW.facility_id AND movement_id=ANY(NEW.movement_ids) ORDER BY movement_id
     LOOP
       lines:=lines+1;
       total:=total+r.amount;
       NEW.receipts:=NEW.receipts||jsonb_build_array(jsonb_build_object('movement_id',r.movement_id,
         'item_code',r.item_code,'batch_code',r.batch_code,'amount',r.amount::text));
       IF NEW.kind='price_correction' THEN
         IF NOT r.can_correct OR NEW.previous_amount IS DISTINCT FROM r.amount OR NEW.corrected_amount=r.amount THEN
           RAISE EXCEPTION 'correction unavailable' USING ERRCODE='23514',CONSTRAINT='supplier_correction';
         END IF;
         NEW.occurred_at:=NEW.created_at;
         NEW.amount:=abs(NEW.corrected_amount-r.amount);
         IF NEW.corrected_amount>r.amount THEN
           NEW.debit_account_id:=r.inventory_account_id; NEW.debit_dimension:='inventory';
           NEW.credit_account_id:=r.offset_account_id; NEW.credit_dimension:='purchase_clearing';
         ELSE
           NEW.debit_account_id:=r.offset_account_id; NEW.debit_dimension:='purchase_clearing';
           NEW.credit_account_id:=r.inventory_account_id; NEW.credit_dimension:='inventory';
         END IF;
       ELSE
         IF lines>1 AND NEW.debit_account_id<>r.offset_account_id THEN
           RAISE EXCEPTION 'mixed clearing accounts' USING ERRCODE='23514',CONSTRAINT='supplier_receipt';
         END IF;
         NEW.debit_account_id:=r.offset_account_id; NEW.debit_dimension:='purchase_clearing';
         NEW.credit_dimension:='supplier_payable';
         NEW.occurred_at:=NEW.invoice_date::timestamp AT TIME ZONE 'Asia/Jakarta';
       END IF;
     END LOOP;
     IF lines=0 OR lines<>cardinality(NEW.movement_ids) OR (NEW.kind='supplier_invoice' AND NEW.amount IS DISTINCT FROM total) THEN
       RAISE EXCEPTION 'receipt or amount mismatch' USING ERRCODE='23514',CONSTRAINT='supplier_receipt';
     END IF;
   ELSIF NEW.kind='supplier_payment' THEN
     SELECT * INTO inv FROM finance.supplier_documents WHERE id=NEW.invoice_id AND facility_id=NEW.facility_id
       AND kind='supplier_invoice' AND status='approved' FOR UPDATE;
     IF NOT FOUND OR NEW.occurred_at<inv.occurred_at THEN
       RAISE EXCEPTION 'invoice unavailable' USING ERRCODE='23514',CONSTRAINT='supplier_balance';
     END IF;
     SELECT COALESCE(sum(amount),0) INTO used FROM finance.supplier_documents WHERE facility_id=inv.facility_id
        AND invoice_id=inv.id AND status IN ('approved','submitted');
     IF used+NEW.amount>inv.amount THEN
       RAISE EXCEPTION 'payment exceeds available' USING ERRCODE='23514',CONSTRAINT='supplier_balance';
     END IF;
     SELECT * INTO cb FROM finance.cash_bank_accounts WHERE id=NEW.cash_account_id AND facility_id=NEW.facility_id
       AND status='active' FOR SHARE;
     IF NOT FOUND OR NOT EXISTS (SELECT FROM finance.supplier_funds f
       WHERE f.facility_id=cb.facility_id AND f.cash_account_id=cb.id AND f.cutoff_at<=NEW.occurred_at
       AND f.statement_id IS NOT DISTINCT FROM NEW.statement_id
       AND (cb.kind='cash' OR (f.amount=NEW.amount AND f.reference=NEW.reference
         AND f.booked_date::date=(NEW.occurred_at AT TIME ZONE 'Asia/Jakarta')::date))) THEN
       RAISE EXCEPTION 'invalid payment evidence' USING ERRCODE='23514',CONSTRAINT='supplier_funds';
     END IF;
     NEW.supplier_code:=inv.supplier_code; NEW.supplier_name:=inv.supplier_name;
     NEW.invoice_date:=inv.invoice_date; NEW.due_date:=inv.due_date;
     NEW.debit_account_id:=inv.credit_account_id; NEW.debit_dimension:='supplier_payable';
     NEW.credit_account_id:=cb.coa_account_id; NEW.credit_dimension:=cb.kind;
   END IF;
 END IF;
 -- Recheck active accounts on approval, including their normal sides.
 lines:=0;
 FOR r IN SELECT * FROM finance.accounts WHERE facility_id=NEW.facility_id
   AND id IN (NEW.debit_account_id,NEW.credit_account_id) ORDER BY lower(code),id FOR SHARE
 LOOP
   IF r.status<>'active' OR finance.coa_matches_dimension(
        CASE WHEN r.id=NEW.debit_account_id THEN NEW.debit_dimension ELSE NEW.credit_dimension END,
        r.category,r.normal_balance) IS NOT TRUE THEN
     RAISE EXCEPTION 'wrong account' USING ERRCODE='23514',CONSTRAINT='finance_mapping_coa';
   END IF;
   lines:=lines+1;
 END LOOP;
 IF lines<>2 THEN RAISE EXCEPTION 'two accounts required' USING ERRCODE='23514',CONSTRAINT='finance_mapping_coa'; END IF;
 RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION finance.guard_supplier_document() FROM PUBLIC;
CREATE TRIGGER authorize_supplier BEFORE INSERT OR UPDATE ON finance.supplier_documents
 FOR EACH ROW EXECUTE FUNCTION finance.authorize_transfer_write();
CREATE TRIGGER guard_supplier_document BEFORE INSERT OR UPDATE ON finance.supplier_documents
 FOR EACH ROW EXECUTE FUNCTION finance.guard_supplier_document();
CREATE TRIGGER guard_supplier_statement_use AFTER INSERT OR UPDATE ON finance.supplier_documents
 FOR EACH ROW EXECUTE FUNCTION finance.guard_statement_use();

CREATE FUNCTION finance.track_supplier_document() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
BEGIN
 INSERT INTO finance.supplier_requests VALUES
    (NEW.facility_id,COALESCE(NEW.reviewed_by,NEW.created_by),NEW.request_key,NEW.request_hash,NEW.id);
 IF NEW.status='submitted' THEN
   INSERT INTO finance.supplier_receipt_claims SELECT NEW.facility_id,unnest(NEW.movement_ids),NEW.id;
 ELSIF NEW.status='returned' OR NEW.kind='price_correction' THEN
   DELETE FROM finance.supplier_receipt_claims WHERE facility_id=NEW.facility_id AND document_id=NEW.id;
 END IF;
 RETURN NULL;
END $$;
REVOKE ALL ON FUNCTION finance.track_supplier_document() FROM PUBLIC;
CREATE TRIGGER track_supplier_document AFTER INSERT OR UPDATE ON finance.supplier_documents
 FOR EACH ROW EXECUTE FUNCTION finance.track_supplier_document();

-- Include the approved correction exactly once, as the next movement consumes
-- the corrected carrying value. The original receipt remains immutable.
CREATE OR REPLACE VIEW finance.inventory_cost_basis AS
WITH facts AS (
 SELECT m.facility_id,m.id AS movement_id,m.batch_id,m.item_id,m.location_id,m.kind,m.issue_movement_id,
        m.source_domain,m.occurred_at,m.delta,o.position,
        prev.movement_id AS predecessor,prior.inventory_account_id,
        COALESCE(prior.quantity_after,0.0000) AS qty,COALESCE(prior.value_after,0.0000)+COALESCE(pc.delta,0.0000) AS carrying,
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
          WHEN pc.pending THEN 'Selesaikan koreksi harga penerimaan di Utang pemasok.'
          WHEN prev.movement_id IS NOT NULL AND prior.movement_id IS NULL THEN 'Selesaikan valuasi mutasi sebelumnya pada batch ini.'
          WHEN m.kind='issue' AND m.source_domain NOT IN ('pharmacy.dispensing','care.consumption') THEN 'Periksa sumber pengeluaran stok.'
          WHEN m.kind='return' AND (original.movement_id IS NULL OR original_move.source_domain<>m.source_domain
                 OR returned.qty+m.delta > -original.delta) THEN 'Periksa pengeluaran asal dan jumlah retur.'
          WHEN m.delta<0 AND -m.delta>COALESCE(prior.quantity_after,0) THEN 'Jumlah keluar melebihi stok yang telah dinilai.'
        END AS reason,
        CASE WHEN m.kind='return' AND original.movement_id IS NOT NULL THEN
          finance.proportional_cost(original.amount,returned.qty+m.delta,-original.delta)-returned.cost
          WHEN m.delta<0 AND prior.quantity_after>0 THEN
          finance.proportional_cost(prior.value_after+COALESCE(pc.delta,0.0000),-m.delta,prior.quantity_after)
        END AS expected_amount
 FROM supply.valuation_order o
 JOIN supply.movements m ON m.id=o.movement_id AND m.facility_id=o.facility_id
 LEFT JOIN LATERAL (
    SELECT x.movement_id FROM supply.valuation_order x
    WHERE x.facility_id=o.facility_id AND x.batch_id=o.batch_id AND x.position<o.position
    ORDER BY x.position DESC LIMIT 1
 ) prev ON true
 LEFT JOIN finance.inventory_valuations prior ON prior.facility_id=o.facility_id AND prior.movement_id=prev.movement_id AND prior.status='approved'
 LEFT JOIN finance.receipt_price_changes pc ON pc.facility_id=prior.facility_id AND pc.movement_id=prior.movement_id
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

CREATE OR REPLACE VIEW finance.inventory_valuation_worklist AS
 SELECT b.facility_id,b.position,b.movement_id,b.kind,b.issue_movement_id,b.source_domain,b.occurred_at,b.delta,
    i.code AS item_code,i.name AS item_name,i.base_unit,bt.code AS batch_code,l.code AS location_code,
    CASE WHEN b.blocked_reason IS NOT NULL THEN 'blocked' ELSE COALESCE(v.status,'pending') END AS status,
    COALESCE(v.version,0) AS version,b.blocked_reason,b.offset_dimension,
    CASE WHEN b.blocked_reason IS NULL THEN COALESCE(b.expected_amount,v.amount) END AS amount,
    CASE WHEN b.blocked_reason IS NULL THEN COALESCE(v.quantity_after,b.qty+b.delta) END AS quantity_after,
    CASE WHEN b.blocked_reason IS NULL THEN b.carrying + sign(b.delta)*COALESCE(b.expected_amount,v.amount)+COALESCE(pc.delta,0.0000) END AS value_after,
    b.inventory_account_id IS NOT NULL AS inventory_locked,
    ia.code AS inventory_account, oa.code AS offset_account,v.evidence_ref,v.review_ref,v.submitted_by,
    v.submitted_at,v.reviewed_at,
    CASE WHEN v.status='approved' AND v.kind='receipt' THEN v.amount+COALESCE(pc.delta,0.0000) END AS effective_amount
 FROM finance.inventory_cost_basis b
 JOIN supply.items i ON i.id=b.item_id AND i.facility_id=b.facility_id
 JOIN supply.batches bt ON bt.id=b.batch_id AND bt.facility_id=b.facility_id
 JOIN supply.locations l ON l.id=b.location_id AND l.facility_id=b.facility_id
 LEFT JOIN finance.inventory_valuations v ON v.movement_id=b.movement_id AND v.facility_id=b.facility_id
 LEFT JOIN finance.receipt_price_changes pc ON pc.facility_id=b.facility_id AND pc.movement_id=b.movement_id
 LEFT JOIN finance.accounts ia ON ia.id=COALESCE(b.inventory_account_id,v.inventory_account_id) AND ia.facility_id=b.facility_id
 LEFT JOIN finance.accounts oa ON oa.id=COALESCE(b.original_offset_id,v.offset_account_id) AND oa.facility_id=b.facility_id;
GRANT SELECT ON finance.inventory_valuation_worklist TO aluraya_runtime;


ALTER VIEW finance.inventory_valuation_summary RENAME TO inventory_original_summary;
REVOKE ALL ON finance.inventory_original_summary FROM PUBLIC,aluraya_runtime;
CREATE VIEW finance.inventory_valuation_summary AS
 SELECT b.facility_id,b.batch_count,b.unvalued_count,
   b.inventory_value+COALESCE(p.adjustment,0.0000) AS inventory_value,b.net_cogs,b.unit_expense,b.unposted_count,
   b.posted_inventory_value+COALESCE(p.posted,0.0000) AS posted_inventory_value,
   b.inventory_difference+COALESCE(p.adjustment,0.0000)-COALESCE(p.posted,0.0000) AS inventory_difference,
   p.unposted_corrections
 FROM finance.inventory_original_summary b
 LEFT JOIN LATERAL (
   SELECT sum(d.corrected_amount-d.previous_amount) AS adjustment,
          sum(n.net) AS posted,count(*) FILTER (WHERE e.id IS NULL) AS unposted_corrections
   FROM finance.supplier_documents d
   LEFT JOIN finance.settlement_intents s ON s.facility_id=d.facility_id AND s.source_id=d.id AND s.kind=d.kind
   LEFT JOIN finance.native_ledger_entries e ON e.facility_id=s.facility_id AND e.source_kind='settlement' AND e.source_id=s.id
   LEFT JOIN LATERAL (
      SELECT sum((l->>'dr')::numeric-(l->>'cr')::numeric) AS net FROM jsonb_array_elements(e.lines) l
       WHERE l->>'dimension'='inventory' AND l->>'account_id'=(CASE WHEN d.debit_dimension='inventory'
           THEN d.debit_account_id ELSE d.credit_account_id END)::text
   ) n ON true
   WHERE d.facility_id=b.facility_id AND d.kind='price_correction' AND d.status='approved'
 ) p ON true;
GRANT SELECT ON finance.inventory_valuation_summary TO aluraya_runtime;

CREATE VIEW finance.supplier_balances AS
 SELECT d.facility_id,d.id,d.due_date,d.amount-COALESCE(p.paid,0.0000) AS outstanding,
        d.amount-COALESCE(p.reserved,0.0000) AS available
 FROM finance.supplier_documents d
 LEFT JOIN LATERAL (
   SELECT sum(amount) FILTER (WHERE status='approved') AS paid, sum(amount) AS reserved
   FROM finance.supplier_documents x WHERE x.facility_id=d.facility_id AND x.invoice_id=d.id AND x.status<>'returned'
 ) p ON true
 WHERE d.kind='supplier_invoice' AND d.status='approved';
GRANT SELECT ON finance.supplier_balances TO aluraya_runtime;
