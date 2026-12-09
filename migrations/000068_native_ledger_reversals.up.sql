-- Reversal foundation only. No runtime writer, endpoint or seed.
CREATE TABLE finance.native_ledger_reversals (
 id uuid PRIMARY KEY,
 facility_id uuid NOT NULL,
 original_entry_id uuid NOT NULL REFERENCES finance.native_ledger_entries(id),
 owner_id uuid NOT NULL,
 owner_version bigint NOT NULL CHECK(owner_version > 0),
 binding_id uuid NOT NULL REFERENCES finance.gl_owner_bindings(id),
 period_id uuid NOT NULL,
 accounting_date date NOT NULL CHECK(isfinite(accounting_date)),
 currency text NOT NULL CHECK(currency='IDR'),
 total_dr numeric(20,4) NOT NULL,
 total_cr numeric(20,4) NOT NULL,
 lines jsonb NOT NULL CHECK(jsonb_typeof(lines)='array' AND jsonb_array_length(lines)>0),
 reason text NOT NULL CHECK(length(btrim(reason)) BETWEEN 10 AND 1000),
 evidence_ref text NOT NULL CHECK(length(btrim(evidence_ref)) BETWEEN 3 AND 500),
 actor_id uuid NOT NULL REFERENCES iam.users(id),
 created_at timestamptz NOT NULL,
 FOREIGN KEY(owner_id, facility_id) REFERENCES finance.gl_owner_decisions(id, facility_id),
 FOREIGN KEY(period_id, facility_id) REFERENCES finance.periods(id, facility_id),
 UNIQUE(original_entry_id), UNIQUE(id, facility_id),
 CHECK(total_dr NOT IN ('NaN'::numeric,'Infinity'::numeric,'-Infinity'::numeric)
   AND total_cr NOT IN ('NaN'::numeric,'Infinity'::numeric,'-Infinity'::numeric)
   AND total_dr>0 AND total_dr=total_cr)
);
CREATE INDEX native_reversals_period ON finance.native_ledger_reversals(facility_id,period_id);

CREATE FUNCTION finance.validate_native_reversal() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE owner_row finance.gl_owner_decisions%ROWTYPE; original finance.native_ledger_entries%ROWTYPE;
 period_row finance.periods%ROWTYPE; line jsonb; reversed jsonb; dr numeric; cr numeric; sum_dr numeric:=0; sum_cr numeric:=0;
BEGIN
 IF current_setting('transaction_isolation') <> 'read committed' THEN
  RAISE EXCEPTION 'native reversal requires read committed isolation' USING ERRCODE='23514';
 END IF;
 PERFORM id FROM iam.users WHERE id=NEW.actor_id AND facility_id=NEW.facility_id AND active FOR SHARE;
 IF NOT FOUND THEN RAISE EXCEPTION 'native reversal actor invalid' USING ERRCODE='23514'; END IF;
 -- Global order after actor: owner, target period, then original account IDs sorted by code.
 SELECT * INTO owner_row FROM finance.gl_owner_decisions WHERE id=NEW.owner_id AND facility_id=NEW.facility_id FOR UPDATE;
 IF NOT FOUND OR owner_row.status<>'approved' OR owner_row.mode<>'native' OR owner_row.version<>NEW.owner_version THEN
  RAISE EXCEPTION 'native reversal owner invalid' USING ERRCODE='23514';
 END IF;
 SELECT * INTO original FROM finance.native_ledger_entries WHERE id=NEW.original_entry_id AND facility_id=NEW.facility_id;
 IF NOT FOUND OR original.owner_id<>NEW.owner_id OR original.owner_version<>NEW.owner_version OR original.binding_id<>NEW.binding_id OR original.currency<>NEW.currency OR NEW.accounting_date<original.accounting_date THEN
  RAISE EXCEPTION 'native reversal original invalid' USING ERRCODE='23514';
 END IF;
 SELECT * INTO period_row FROM finance.periods WHERE id=NEW.period_id AND facility_id=NEW.facility_id FOR UPDATE;
 IF NOT FOUND OR period_row.status<>'open' OR NEW.accounting_date<period_row.start_date OR NEW.accounting_date>period_row.end_date THEN
  RAISE EXCEPTION 'native reversal period invalid' USING ERRCODE='23514';
 END IF;
 SELECT jsonb_agg((x.value - 'dr' - 'cr') || jsonb_build_object('dr',x.value->'cr','cr',x.value->'dr') ORDER BY x.ordinality)
 INTO reversed FROM jsonb_array_elements(original.lines) WITH ORDINALITY AS x(value,ordinality);
 IF NEW.lines IS DISTINCT FROM reversed OR NEW.total_dr<>original.total_cr OR NEW.total_cr<>original.total_dr THEN
  RAISE EXCEPTION 'native reversal must exactly invert original' USING ERRCODE='23514';
 END IF;
 PERFORM id FROM finance.accounts WHERE facility_id=NEW.facility_id AND id IN (SELECT (x->>'account_id')::uuid FROM jsonb_array_elements(original.lines) AS x) ORDER BY lower(code),id FOR UPDATE;
 FOR line IN SELECT value FROM jsonb_array_elements(NEW.lines) LOOP
  IF coalesce(line->>'dr','')!~'^[0-9]+[.][0-9]{4}$' OR coalesce(line->>'cr','')!~'^[0-9]+[.][0-9]{4}$' THEN RAISE EXCEPTION 'invalid reversal amount' USING ERRCODE='23514'; END IF;
  dr:=(line->>'dr')::numeric; cr:=(line->>'cr')::numeric;
  IF dr<0 OR cr<0 OR (dr>0 AND cr>0) OR (dr=0 AND cr=0) THEN RAISE EXCEPTION 'invalid reversal debit or credit' USING ERRCODE='23514'; END IF;
  IF NOT EXISTS (SELECT 1 FROM finance.accounts WHERE id=(line->>'account_id')::uuid AND facility_id=NEW.facility_id AND status='active') THEN
   RAISE EXCEPTION 'reversal requires active accounts' USING ERRCODE='23514';
  END IF;
  sum_dr:=sum_dr+dr; sum_cr:=sum_cr+cr;
 END LOOP;
 IF sum_dr<>NEW.total_dr OR sum_cr<>NEW.total_cr OR sum_dr<>sum_cr THEN RAISE EXCEPTION 'native reversal unbalanced' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END; $$;
CREATE TRIGGER validate_native_reversal BEFORE INSERT ON finance.native_ledger_reversals FOR EACH ROW EXECUTE FUNCTION finance.validate_native_reversal();
CREATE FUNCTION finance.protect_native_reversal() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'native reversal is append-only' USING ERRCODE='23514'; END; $$;
CREATE TRIGGER protect_native_reversal BEFORE UPDATE OR DELETE ON finance.native_ledger_reversals FOR EACH ROW EXECUTE FUNCTION finance.protect_native_reversal();

CREATE FUNCTION finance.guard_reversal_period_cancel() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF OLD.status='open' AND NEW.status='cancelled' THEN
  IF current_setting('transaction_isolation') <> 'read committed' THEN RAISE EXCEPTION 'period cancellation requires read committed isolation' USING ERRCODE='23514'; END IF;
  IF EXISTS(SELECT 1 FROM finance.native_ledger_reversals WHERE facility_id=OLD.facility_id AND period_id=OLD.id) THEN
   RAISE EXCEPTION 'period has native reversal' USING ERRCODE='23514';
  END IF;
 END IF;
 RETURN NEW;
END; $$;
CREATE TRIGGER guard_reversal_period_cancel BEFORE UPDATE ON finance.periods FOR EACH ROW EXECUTE FUNCTION finance.guard_reversal_period_cancel();

CREATE TABLE finance.native_reversal_requests (
 facility_id uuid NOT NULL,
 actor_id uuid NOT NULL REFERENCES iam.users(id),
 request_key uuid NOT NULL,
 payload_hash text NOT NULL CHECK(payload_hash ~ '^[a-f0-9]{64}$'),
 original_entry_id uuid NOT NULL REFERENCES finance.native_ledger_entries(id),
 reversal_id uuid NOT NULL,
 created_at timestamptz NOT NULL,
 PRIMARY KEY(facility_id,actor_id,request_key),
 FOREIGN KEY(reversal_id,facility_id) REFERENCES finance.native_ledger_reversals(id,facility_id)
);
CREATE FUNCTION finance.validate_native_reversal_request() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NOT EXISTS (SELECT 1 FROM finance.native_ledger_reversals x WHERE x.id=NEW.reversal_id AND x.facility_id=NEW.facility_id AND x.original_entry_id=NEW.original_entry_id) THEN
  RAISE EXCEPTION 'native reversal request must match reversal' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END; $$;
CREATE TRIGGER validate_native_reversal_request BEFORE INSERT ON finance.native_reversal_requests FOR EACH ROW EXECUTE FUNCTION finance.validate_native_reversal_request();
CREATE FUNCTION finance.protect_native_reversal_request() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'native reversal requests are append-only' USING ERRCODE='23514'; END; $$;
CREATE TRIGGER protect_native_reversal_request BEFORE UPDATE OR DELETE ON finance.native_reversal_requests FOR EACH ROW EXECUTE FUNCTION finance.protect_native_reversal_request();
GRANT SELECT ON finance.native_ledger_reversals TO aluraya_runtime;
REVOKE INSERT,UPDATE,DELETE,TRUNCATE ON finance.native_ledger_reversals FROM aluraya_runtime;
REVOKE ALL ON finance.native_reversal_requests FROM PUBLIC,aluraya_runtime;
