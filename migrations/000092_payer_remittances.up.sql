-- One approved, unbound incoming statement funds one reviewed transfer.
ALTER TABLE finance.settlement_intents
 DROP CONSTRAINT settlement_intents_kind_check,
 ADD CONSTRAINT settlement_intents_kind_check CHECK(kind IN('cash_receipt','digital_receipt','deposit_receipt','deposit_apply','credit','refund','deposit_refund','package_adjustment','bank_receipt')),
 ADD CONSTRAINT settlement_bank_receipt_shape CHECK(
   (kind<>'bank_receipt' AND method<>'bank_transfer') OR
   (kind='bank_receipt' AND method='bank_transfer' AND party='payer' AND invoice_id IS NOT NULL AND payment_id IS NOT NULL
     AND payment_id=source_id AND patient_amount=0 AND payer_amount=amount AND verified_provider='' AND provider_event_id=''));
CREATE UNIQUE INDEX settlement_one_transfer_payment ON finance.settlement_intents(facility_id,payment_id) WHERE kind='bank_receipt';

CREATE TABLE finance.payer_remittances (
 id uuid PRIMARY KEY, facility_id uuid NOT NULL, account_id uuid NOT NULL, statement_id uuid NOT NULL,
 statement_version bigint NOT NULL, statement_reference text NOT NULL, booked_date text NOT NULL,
 guarantor_code text NOT NULL CHECK(guarantor_code ~ '^[A-Za-z0-9][A-Za-z0-9._/-]{0,63}$'),
 cash_mapping_id uuid NOT NULL, amount numeric(20,4) NOT NULL CHECK(amount>0 AND amount=trunc(amount)),
 received_at timestamptz NOT NULL, evidence_ref text NOT NULL CHECK(length(btrim(evidence_ref)) BETWEEN 10 AND 200),
 items jsonb NOT NULL CHECK(jsonb_typeof(items)='array' AND jsonb_array_length(items) BETWEEN 2 AND 50),
 status text NOT NULL, version bigint NOT NULL,
 created_by uuid NOT NULL REFERENCES iam.users(id), created_at timestamptz NOT NULL,
 reviewed_by uuid REFERENCES iam.users(id), reviewed_at timestamptz, review_ref text NOT NULL DEFAULT '',
 statement_active_status text GENERATED ALWAYS AS (CASE WHEN status IN ('submitted','confirmed') THEN 'approved'::text END) STORED,
 UNIQUE(id,facility_id),
 FOREIGN KEY(statement_id,facility_id) REFERENCES finance.bank_statement_lines(id,facility_id),
 FOREIGN KEY(statement_id,facility_id,account_id,statement_active_status) REFERENCES finance.bank_statement_lines(id,facility_id,account_id,status),
 FOREIGN KEY(cash_mapping_id,facility_id) REFERENCES finance.cash_mappings(id,facility_id),
 CHECK(received_at<=created_at AND (received_at AT TIME ZONE 'Asia/Jakarta')::date=booked_date::date),
 CHECK((status='submitted' AND version=1 AND reviewed_by IS NULL AND reviewed_at IS NULL AND review_ref='') OR
       (status IN ('confirmed','rejected') AND version=2 AND reviewed_by IS NOT NULL AND reviewed_by<>created_by
        AND reviewed_at IS NOT NULL AND reviewed_at>=created_at AND length(btrim(review_ref)) BETWEEN 10 AND 200))
);
CREATE UNIQUE INDEX one_live_remittance ON finance.payer_remittances(facility_id,statement_id) WHERE status<>'rejected';
CREATE INDEX payer_remittance_list ON finance.payer_remittances(facility_id,account_id,created_at DESC,id DESC);
CREATE TABLE finance.payer_transfer_requests (
 facility_id uuid NOT NULL, actor_id uuid NOT NULL REFERENCES iam.users(id), request_key uuid NOT NULL,
 batch_id uuid NOT NULL, action text NOT NULL CHECK(action IN ('submit','approve','reject')),
 payload_hash text NOT NULL, created_at timestamptz NOT NULL, PRIMARY KEY(facility_id,actor_id,request_key),
 FOREIGN KEY(batch_id,facility_id) REFERENCES finance.payer_remittances(id,facility_id)
);
REVOKE ALL ON finance.payer_remittances,finance.payer_transfer_requests FROM PUBLIC,aluraya_runtime;
GRANT SELECT,INSERT ON finance.payer_remittances,finance.payer_transfer_requests TO aluraya_runtime;
GRANT UPDATE(status,version,reviewed_by,reviewed_at,review_ref) ON finance.payer_remittances TO aluraya_runtime;

CREATE FUNCTION finance.guard_remittance() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='INSERT' THEN
   IF NEW.status<>'submitted' OR NEW.received_at>clock_timestamp() OR
      (SELECT count(DISTINCT item->>'invoice_number')<>count(*) OR
              bool_and(item=jsonb_build_object('invoice_number',item->>'invoice_number','amount',item->>'amount')
                       AND (item->>'invoice_number') ~ '^[A-Z0-9][A-Z0-9._/-]{0,63}$' AND
                       (item->>'amount') ~ '^[1-9][0-9]{0,15}[.]0000$') IS NOT TRUE OR
              count(item->>'amount')<>count(*) OR sum((item->>'amount')::numeric)<>NEW.amount
         FROM jsonb_array_elements(NEW.items) item) THEN
     RAISE EXCEPTION 'invalid transfer allocations' USING ERRCODE='23514';
   END IF;
 ELSE
   IF OLD.status<>'submitted' OR NEW.status NOT IN ('confirmed','rejected') OR
      (to_jsonb(OLD)-ARRAY['status','version','reviewed_by','reviewed_at','review_ref','statement_active_status'])
      IS DISTINCT FROM (to_jsonb(NEW)-ARRAY['status','version','reviewed_by','reviewed_at','review_ref','statement_active_status']) THEN
     RAISE EXCEPTION 'immutable transfer' USING ERRCODE='23514';
   END IF;
 END IF;
 IF NEW.status<>'rejected' THEN
   PERFORM 1 FROM finance.bank_statement_lines l
    JOIN finance.cash_bank_accounts b ON b.id=l.account_id AND b.facility_id=l.facility_id
    JOIN finance.accounts a ON a.id=b.coa_account_id AND a.facility_id=b.facility_id
    JOIN finance.cash_mappings m ON m.facility_id=a.facility_id AND m.bank_account=a.code
    WHERE l.facility_id=NEW.facility_id AND l.id=NEW.statement_id AND l.account_id=NEW.account_id AND l.status='approved'
      AND l.binding_kind='none' AND l.direction='in' AND l.amount=NEW.amount AND l.version=NEW.statement_version
      AND l.reference=NEW.statement_reference AND l.booked_date=NEW.booked_date
      AND b.kind='bank' AND b.status='active' AND a.status='active' AND finance.coa_matches_dimension('bank',a.category,a.normal_balance)
      AND m.id=NEW.cash_mapping_id AND m.status='active' FOR SHARE;
   IF NOT FOUND THEN RAISE EXCEPTION 'invalid transfer source' USING ERRCODE='23514'; END IF;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER guard_remittance BEFORE INSERT OR UPDATE ON finance.payer_remittances FOR EACH ROW EXECUTE FUNCTION finance.guard_remittance();

-- A unique claim serializes competing group and transfer submissions, also
-- when concurrent transactions cannot see one another's rows yet.
CREATE TABLE finance.bank_statement_uses (
 facility_id uuid NOT NULL, statement_id uuid NOT NULL, owner_kind text NOT NULL, owner_id uuid NOT NULL,
 PRIMARY KEY(facility_id,statement_id)
);
INSERT INTO finance.bank_statement_uses SELECT facility_id,statement_id,'bank_statement_groups',id
 FROM finance.bank_statement_groups WHERE status IN ('draft','submitted','approved');
REVOKE ALL ON finance.bank_statement_uses FROM PUBLIC,aluraya_runtime;
GRANT SELECT ON finance.bank_statement_uses TO aluraya_runtime;
CREATE FUNCTION finance.guard_statement_use() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
BEGIN
 IF TG_OP='UPDATE' AND OLD.statement_active_status IS NOT NULL AND
    (NEW.statement_active_status IS NULL OR (OLD.statement_id,OLD.facility_id) IS DISTINCT FROM (NEW.statement_id,NEW.facility_id)) THEN
   DELETE FROM finance.bank_statement_uses WHERE facility_id=OLD.facility_id AND statement_id=OLD.statement_id AND owner_kind=TG_TABLE_NAME AND owner_id=OLD.id;
 END IF;
 IF NEW.statement_active_status IS NOT NULL AND (TG_OP='INSERT' OR OLD.statement_active_status IS NULL OR
    (OLD.statement_id,OLD.facility_id) IS DISTINCT FROM (NEW.statement_id,NEW.facility_id)) THEN
   INSERT INTO finance.bank_statement_uses VALUES(NEW.facility_id,NEW.statement_id,TG_TABLE_NAME,NEW.id);
 END IF;
 RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION finance.guard_statement_use() FROM PUBLIC;
CREATE TRIGGER guard_group_statement_use AFTER INSERT OR UPDATE ON finance.bank_statement_groups FOR EACH ROW EXECUTE FUNCTION finance.guard_statement_use();
CREATE TRIGGER guard_transfer_statement_use AFTER INSERT OR UPDATE ON finance.payer_remittances FOR EACH ROW EXECUTE FUNCTION finance.guard_statement_use();
