-- Explicit refund attribution; no balance, posting or bank reconciliation.
CREATE TABLE finance.cash_bank_refund_bindings (
 id uuid PRIMARY KEY, facility_id uuid NOT NULL, account_id uuid NOT NULL, settlement_id uuid NOT NULL REFERENCES finance.settlement_intents(id),
 status text NOT NULL CHECK(status IN ('active','cancelled')), version bigint NOT NULL CHECK(version IN (1,2)),
 evidence_ref text NOT NULL CHECK(length(btrim(evidence_ref)) BETWEEN 10 AND 1000),
 created_by uuid NOT NULL REFERENCES iam.users(id), created_at timestamptz NOT NULL,
 cancelled_by uuid REFERENCES iam.users(id), cancelled_at timestamptz, cancel_reason text NOT NULL DEFAULT '',
 FOREIGN KEY(account_id,facility_id) REFERENCES finance.cash_bank_accounts(id,facility_id), UNIQUE(id,facility_id),
 CHECK((status='active' AND version=1 AND cancelled_by IS NULL AND cancelled_at IS NULL AND cancel_reason='') OR
 (status='cancelled' AND version=2 AND cancelled_by IS NOT NULL AND cancelled_by<>created_by AND cancelled_at IS NOT NULL AND length(btrim(cancel_reason)) BETWEEN 10 AND 1000))
);
CREATE UNIQUE INDEX cash_bank_refund_binding_active_source ON finance.cash_bank_refund_bindings(facility_id,settlement_id) WHERE status='active';
CREATE INDEX cash_bank_refund_bindings_account ON finance.cash_bank_refund_bindings(facility_id,account_id,created_at DESC,id);
CREATE TABLE finance.cash_bank_refund_binding_requests (
 facility_id uuid NOT NULL, actor_id uuid NOT NULL REFERENCES iam.users(id), request_key uuid NOT NULL,
 payload_hash text NOT NULL CHECK(payload_hash ~ '^[a-f0-9]{64}$'), binding_id uuid NOT NULL,
 PRIMARY KEY(facility_id,actor_id,request_key), FOREIGN KEY(binding_id,facility_id) REFERENCES finance.cash_bank_refund_bindings(id,facility_id)
);
CREATE FUNCTION finance.guard_cash_bank_refund_binding() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE cb finance.cash_bank_accounts%ROWTYPE; coa finance.accounts%ROWTYPE; si finance.settlement_intents%ROWTYPE;
BEGIN
 IF TG_OP='UPDATE' THEN
  IF ROW(NEW.id,NEW.facility_id,NEW.account_id,NEW.settlement_id,NEW.created_by,NEW.created_at,NEW.evidence_ref) IS DISTINCT FROM ROW(OLD.id,OLD.facility_id,OLD.account_id,OLD.settlement_id,OLD.created_by,OLD.created_at,OLD.evidence_ref) OR OLD.status<>'active' OR NEW.status<>'cancelled' OR NEW.version<>OLD.version+1 THEN RAISE EXCEPTION 'invalid binding cancellation' USING ERRCODE='23514'; END IF;
  RETURN NEW;
 END IF;
 IF NEW.status<>'active' OR NEW.version<>1 THEN RAISE EXCEPTION 'invalid binding' USING ERRCODE='23514'; END IF;
 SELECT * INTO cb FROM finance.cash_bank_accounts WHERE id=NEW.account_id AND facility_id=NEW.facility_id FOR SHARE;
 IF NOT FOUND OR cb.status<>'active' OR cb.kind<>'cash' THEN RAISE EXCEPTION 'active cash account required' USING ERRCODE='23514'; END IF;
 SELECT * INTO coa FROM finance.accounts WHERE id=cb.coa_account_id AND facility_id=NEW.facility_id FOR SHARE;
 IF NOT FOUND OR coa.status<>'active' OR coa.category<>'asset' OR coa.normal_balance<>'debit' THEN RAISE EXCEPTION 'active cash COA required' USING ERRCODE='23514'; END IF;
 SELECT * INTO si FROM finance.settlement_intents WHERE id=NEW.settlement_id AND facility_id=NEW.facility_id;
 IF NOT FOUND OR si.kind<>'refund' OR si.method<>'cash' OR si.currency<>'IDR' OR si.status<>'native_pending' OR si.payment_id IS NULL OR si.invoice_id IS NULL OR (si.mapping_snapshot->'cash'->>'cash_account') IS DISTINCT FROM coa.code
 OR NOT EXISTS (SELECT 1 FROM jsonb_array_elements(si.lines) line WHERE line->>'dimension'='cash' AND line->>'account_code'=coa.code AND (line->>'cr')::numeric=si.amount AND (line->>'dr')::numeric=0)
 OR NOT EXISTS (SELECT 1 FROM revenue.billing_refunds rf JOIN revenue.billing_payments p ON p.id=rf.payment_id AND p.facility_id=rf.facility_id WHERE rf.id=si.source_id AND rf.facility_id=si.facility_id AND rf.status='confirmed' AND rf.method='cash' AND rf.invoice_id=si.invoice_id AND rf.payment_id=si.payment_id AND rf.amount=si.amount AND rf.party=si.party AND rf.refunded_at=si.occurred_at AND p.status='confirmed' AND p.kind='invoice' AND p.invoice_id=si.invoice_id AND p.party=si.party AND p.currency='IDR')
 THEN RAISE EXCEPTION 'cash refund does not match source' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER guard_cash_bank_refund_binding BEFORE INSERT OR UPDATE ON finance.cash_bank_refund_bindings FOR EACH ROW EXECUTE FUNCTION finance.guard_cash_bank_refund_binding();
GRANT SELECT,INSERT,UPDATE ON finance.cash_bank_refund_bindings TO aluraya_runtime;
GRANT SELECT,INSERT ON finance.cash_bank_refund_binding_requests TO aluraya_runtime;
REVOKE DELETE,TRUNCATE ON finance.cash_bank_refund_bindings FROM aluraya_runtime;
REVOKE UPDATE,DELETE,TRUNCATE ON finance.cash_bank_refund_binding_requests FROM aluraya_runtime;
