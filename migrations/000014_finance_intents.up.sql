CREATE SCHEMA finance AUTHORIZATION aluraya_migrator;
CREATE TABLE finance.mappings (
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,lineage_id uuid NOT NULL,code text NOT NULL,name text NOT NULL,
 patient_ar_account text NOT NULL,payer_ar_account text NOT NULL,unbilled_revenue_account text NOT NULL,
 effective_at timestamptz NOT NULL,revision bigint NOT NULL CHECK(revision>0),version bigint NOT NULL CHECK(version>0),
 status text NOT NULL CHECK(status IN ('draft','submitted','active','retired')),
 created_by uuid NOT NULL REFERENCES iam.users(id),last_edited_by uuid NOT NULL REFERENCES iam.users(id),submitted_by uuid REFERENCES iam.users(id),reviewed_by uuid REFERENCES iam.users(id),reviewed_at timestamptz,
 created_at timestamptz NOT NULL,updated_at timestamptz NOT NULL,
 UNIQUE(facility_id,code,revision),UNIQUE(id,facility_id),
 CHECK(patient_ar_account<>payer_ar_account AND patient_ar_account<>unbilled_revenue_account AND payer_ar_account<>unbilled_revenue_account),
 CHECK(status NOT IN ('active','retired') OR (reviewed_by IS NOT NULL AND reviewed_at IS NOT NULL AND reviewed_by<>created_by AND reviewed_by<>last_edited_by AND reviewed_by<>submitted_by))
);
CREATE UNIQUE INDEX finance_one_active_mapping ON finance.mappings(facility_id) WHERE status='active';
CREATE TABLE finance.posting_intents (
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,source_key text NOT NULL,source_type text NOT NULL CHECK(source_type IN ('charge','reversal')),source_id uuid NOT NULL,payload_hash text NOT NULL,
 currency text NOT NULL CHECK(currency='IDR'),status text NOT NULL CHECK(status='native_pending'),
 patient_amount numeric(20,4) NOT NULL,payer_amount numeric(20,4) NOT NULL,net_amount numeric(20,4) NOT NULL,total_dr numeric(20,4) NOT NULL,total_cr numeric(20,4) NOT NULL,
 mapping_id uuid NOT NULL,mapping_snapshot jsonb NOT NULL,money_snapshot jsonb NOT NULL,lines jsonb NOT NULL,reversal_of_intent_id uuid REFERENCES finance.posting_intents(id),created_at timestamptz NOT NULL,
 FOREIGN KEY(mapping_id,facility_id) REFERENCES finance.mappings(id,facility_id),UNIQUE(facility_id,source_key),
 CHECK(patient_amount NOT IN ('NaN'::numeric,'Infinity'::numeric,'-Infinity'::numeric) AND payer_amount NOT IN ('NaN'::numeric,'Infinity'::numeric,'-Infinity'::numeric) AND net_amount NOT IN ('NaN'::numeric,'Infinity'::numeric,'-Infinity'::numeric) AND total_dr NOT IN ('NaN'::numeric,'Infinity'::numeric,'-Infinity'::numeric) AND total_cr NOT IN ('NaN'::numeric,'Infinity'::numeric,'-Infinity'::numeric)),
 CHECK(patient_amount+payer_amount=net_amount AND total_dr=total_cr AND total_dr>=0),
 CHECK((source_type='charge' AND reversal_of_intent_id IS NULL AND patient_amount>=0 AND payer_amount>=0 AND net_amount>=0 AND total_dr=net_amount) OR (source_type='reversal' AND reversal_of_intent_id IS NOT NULL AND patient_amount<=0 AND payer_amount<=0 AND net_amount<=0 AND total_dr=-net_amount))
);
CREATE UNIQUE INDEX finance_single_reversal ON finance.posting_intents(reversal_of_intent_id) WHERE reversal_of_intent_id IS NOT NULL;
CREATE INDEX finance_intents_scope ON finance.posting_intents(facility_id,created_at DESC,id);
CREATE FUNCTION finance.validate_intent_lines() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE line jsonb; dr numeric; cr numeric; sum_dr numeric:=0; sum_cr numeric:=0;
BEGIN
 IF jsonb_typeof(NEW.lines)<>'array' OR jsonb_array_length(NEW.lines)<>3 THEN RAISE EXCEPTION 'three native intent lines required' USING ERRCODE='23514';END IF;
 FOR line IN SELECT value FROM jsonb_array_elements(NEW.lines) LOOP
  IF jsonb_typeof(line->'dr')<>'string' OR jsonb_typeof(line->'cr')<>'string' OR (line->>'dr')!~'^[0-9]+[.][0-9]{4}$' OR (line->>'cr')!~'^[0-9]+[.][0-9]{4}$' OR coalesce(line->>'account_code','')='' THEN RAISE EXCEPTION 'finite exact DR/CR strings required' USING ERRCODE='23514';END IF;
  dr:=(line->>'dr')::numeric;cr:=(line->>'cr')::numeric;
  IF dr<0 OR cr<0 OR (dr>0 AND cr>0) THEN RAISE EXCEPTION 'invalid debit credit line' USING ERRCODE='23514';END IF;
  sum_dr:=sum_dr+dr;sum_cr:=sum_cr+cr;
 END LOOP;
 IF sum_dr<>NEW.total_dr OR sum_cr<>NEW.total_cr OR sum_dr<>sum_cr THEN RAISE EXCEPTION 'intent lines do not balance' USING ERRCODE='23514';END IF;
 RETURN NEW;
END;$$;
CREATE TRIGGER validate_intent_lines BEFORE INSERT ON finance.posting_intents FOR EACH ROW EXECUTE FUNCTION finance.validate_intent_lines();
CREATE FUNCTION finance.protect_mapping() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF OLD.status<>'draft' AND ROW(NEW.lineage_id,NEW.code,NEW.name,NEW.patient_ar_account,NEW.payer_ar_account,NEW.unbilled_revenue_account,NEW.effective_at,NEW.revision,NEW.created_by,NEW.last_edited_by)
 IS DISTINCT FROM ROW(OLD.lineage_id,OLD.code,OLD.name,OLD.patient_ar_account,OLD.payer_ar_account,OLD.unbilled_revenue_account,OLD.effective_at,OLD.revision,OLD.created_by,OLD.last_edited_by) THEN RAISE EXCEPTION 'reviewed mapping is immutable' USING ERRCODE='23514';END IF;
 IF OLD.status IN ('active','retired') AND ROW(NEW.reviewed_by,NEW.reviewed_at,NEW.submitted_by) IS DISTINCT FROM ROW(OLD.reviewed_by,OLD.reviewed_at,OLD.submitted_by) THEN RAISE EXCEPTION 'mapping review evidence immutable' USING ERRCODE='23514';END IF;
 RETURN NEW;
END;$$;
CREATE TRIGGER protect_mapping BEFORE UPDATE ON finance.mappings FOR EACH ROW EXECUTE FUNCTION finance.protect_mapping();
GRANT USAGE ON SCHEMA finance TO aluraya_runtime;
GRANT SELECT,INSERT,UPDATE ON finance.mappings TO aluraya_runtime;
GRANT SELECT,INSERT ON finance.posting_intents TO aluraya_runtime;
REVOKE UPDATE,DELETE,TRUNCATE ON finance.posting_intents FROM aluraya_runtime;
REVOKE DELETE,TRUNCATE ON finance.mappings FROM aluraya_runtime;
GRANT EXECUTE ON FUNCTION finance.protect_mapping() TO aluraya_runtime;
GRANT EXECUTE ON FUNCTION finance.validate_intent_lines() TO aluraya_runtime;
