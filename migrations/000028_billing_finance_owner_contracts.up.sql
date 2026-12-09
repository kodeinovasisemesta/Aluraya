CREATE TABLE finance.cash_mappings(
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,lineage_id uuid NOT NULL,code text NOT NULL,name text NOT NULL,
 cash_account text NOT NULL,bank_account text NOT NULL,deposit_liability_account text NOT NULL,discount_account text NOT NULL,
 effective_at timestamptz NOT NULL,revision bigint NOT NULL CHECK(revision>0),version bigint NOT NULL CHECK(version>0),
 status text NOT NULL CHECK(status IN('draft','submitted','active','retired')),
 created_by uuid NOT NULL REFERENCES iam.users(id),last_edited_by uuid NOT NULL REFERENCES iam.users(id),submitted_by uuid REFERENCES iam.users(id),reviewed_by uuid REFERENCES iam.users(id),reviewed_at timestamptz,created_at timestamptz NOT NULL,updated_at timestamptz NOT NULL,
 UNIQUE(id,facility_id),UNIQUE(facility_id,code,revision),
 CHECK(cash_account<>bank_account AND cash_account<>deposit_liability_account AND cash_account<>discount_account AND bank_account<>deposit_liability_account AND bank_account<>discount_account AND deposit_liability_account<>discount_account),
 CHECK(status NOT IN('active','retired') OR submitted_by IS NOT NULL AND reviewed_by IS NOT NULL AND reviewed_at IS NOT NULL AND reviewed_by<>created_by AND reviewed_by<>last_edited_by AND reviewed_by<>submitted_by)
);
CREATE UNIQUE INDEX cash_one_active ON finance.cash_mappings(facility_id) WHERE status='active';
CREATE FUNCTION finance.protect_cash_mapping()RETURNS trigger LANGUAGE plpgsql AS $$BEGIN
 IF NEW.id<>OLD.id OR NEW.facility_id<>OLD.facility_id OR NEW.lineage_id<>OLD.lineage_id OR NEW.code<>OLD.code OR NEW.revision<>OLD.revision OR NEW.created_by<>OLD.created_by OR NEW.created_at<>OLD.created_at OR NEW.version<>OLD.version+1 THEN RAISE EXCEPTION 'cash mapping identity/version immutable' USING ERRCODE='23514';END IF;
 IF OLD.status<>'draft' AND (to_jsonb(NEW)-ARRAY['status','version','submitted_by','reviewed_by','reviewed_at','updated_at'])IS DISTINCT FROM(to_jsonb(OLD)-ARRAY['status','version','submitted_by','reviewed_by','reviewed_at','updated_at']) THEN RAISE EXCEPTION 'cash mapping content immutable' USING ERRCODE='23514';END IF;
 IF NOT((OLD.status='draft' AND NEW.status IN('draft','submitted')) OR (OLD.status='submitted' AND NEW.status='active') OR (OLD.status='active' AND NEW.status='retired')) THEN RAISE EXCEPTION 'cash mapping lifecycle invalid' USING ERRCODE='23514';END IF;RETURN NEW;END;$$;
CREATE TRIGGER cash_mapping_guard BEFORE UPDATE ON finance.cash_mappings FOR EACH ROW EXECUTE FUNCTION finance.protect_cash_mapping();
CREATE TABLE finance.settlement_intents(
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,source_key text NOT NULL,source_id uuid NOT NULL,payload_hash text NOT NULL,
 kind text NOT NULL CHECK(kind IN('cash_receipt','digital_receipt','deposit_receipt','deposit_apply','credit','refund','deposit_refund','package_adjustment')),
 method text NOT NULL,party text NOT NULL,patient_id uuid NOT NULL,invoice_id uuid,payment_id uuid,
 verified_provider text NOT NULL DEFAULT '',provider_event_id text NOT NULL DEFAULT '',
 amount numeric(20,4) NOT NULL,patient_amount numeric(20,4) NOT NULL,payer_amount numeric(20,4) NOT NULL,
 currency text NOT NULL CHECK(currency='IDR'),status text NOT NULL CHECK(status='native_pending'),total_dr numeric(20,4) NOT NULL,total_cr numeric(20,4) NOT NULL,
 cash_mapping_id uuid NOT NULL,ar_mapping_id uuid NOT NULL,deposit_mapping_id uuid NOT NULL,mapping_snapshot jsonb NOT NULL,lines jsonb NOT NULL,
 occurred_at timestamptz NOT NULL,created_at timestamptz NOT NULL,
 UNIQUE(facility_id,source_key),FOREIGN KEY(cash_mapping_id,facility_id)REFERENCES finance.cash_mappings(id,facility_id),FOREIGN KEY(ar_mapping_id,facility_id)REFERENCES finance.mappings(id,facility_id),FOREIGN KEY(deposit_mapping_id,facility_id)REFERENCES finance.cash_mappings(id,facility_id),
 CHECK(amount NOT IN('NaN'::numeric,'Infinity'::numeric,'-Infinity'::numeric) AND patient_amount NOT IN('NaN'::numeric,'Infinity'::numeric,'-Infinity'::numeric) AND payer_amount NOT IN('NaN'::numeric,'Infinity'::numeric,'-Infinity'::numeric) AND total_dr NOT IN('NaN'::numeric,'Infinity'::numeric,'-Infinity'::numeric) AND total_cr NOT IN('NaN'::numeric,'Infinity'::numeric,'-Infinity'::numeric)),
 CHECK(patient_amount+payer_amount=amount AND amount=trunc(amount) AND patient_amount=trunc(patient_amount) AND payer_amount=trunc(payer_amount) AND total_dr=total_cr AND total_dr>0),
 CHECK(kind='package_adjustment' OR amount>0 AND patient_amount>=0 AND payer_amount>=0),
 CHECK((verified_provider='' AND provider_event_id='') OR (verified_provider ~ '^[a-z][a-z0-9_-]{1,63}$' AND length(provider_event_id) BETWEEN 8 AND 200 AND method='digital' AND kind IN('digital_receipt','deposit_receipt','refund','deposit_refund')))
);
CREATE FUNCTION finance.validate_settlement_lines()RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE line jsonb;dim text;expected text;dr numeric;cr numeric;sum_dr numeric:=0;sum_cr numeric:=0;
BEGIN
 IF jsonb_typeof(NEW.mapping_snapshot)IS DISTINCT FROM'object' OR jsonb_typeof(NEW.lines)IS DISTINCT FROM'array' OR jsonb_array_length(NEW.lines)<2 OR jsonb_array_length(NEW.lines)>8 THEN RAISE EXCEPTION 'settlement mapping/lines required' USING ERRCODE='23514';END IF;
 IF (NEW.mapping_snapshot->'cash'->>'id')IS DISTINCT FROM NEW.cash_mapping_id::text OR (NEW.mapping_snapshot->'ar'->>'id')IS DISTINCT FROM NEW.ar_mapping_id::text OR (NEW.mapping_snapshot->'deposit'->>'id')IS DISTINCT FROM NEW.deposit_mapping_id::text THEN RAISE EXCEPTION 'settlement mapping identity mismatch' USING ERRCODE='23514';END IF;
 IF NOT EXISTS(SELECT 1 FROM finance.cash_mappings m WHERE m.facility_id=NEW.facility_id AND m.id=NEW.cash_mapping_id AND m.status IN('active','retired') AND m.cash_account=NEW.mapping_snapshot->'cash'->>'cash_account' AND m.bank_account=NEW.mapping_snapshot->'cash'->>'bank_account' AND m.discount_account=NEW.mapping_snapshot->'cash'->>'discount_account') OR NOT EXISTS(SELECT 1 FROM finance.cash_mappings m WHERE m.facility_id=NEW.facility_id AND m.id=NEW.deposit_mapping_id AND m.status IN('active','retired') AND m.deposit_liability_account=NEW.mapping_snapshot->'deposit'->>'deposit_liability_account') OR NOT EXISTS(SELECT 1 FROM finance.mappings m WHERE m.facility_id=NEW.facility_id AND m.id=NEW.ar_mapping_id AND m.status IN('active','retired') AND m.patient_ar_account=NEW.mapping_snapshot->'ar'->>'patient_ar_account' AND m.payer_ar_account=NEW.mapping_snapshot->'ar'->>'payer_ar_account' AND m.unbilled_revenue_account=NEW.mapping_snapshot->'ar'->>'unbilled_revenue_account') THEN RAISE EXCEPTION 'settlement mapping content mismatch' USING ERRCODE='23514';END IF;
 FOR line IN SELECT value FROM jsonb_array_elements(NEW.lines)LOOP
  IF jsonb_typeof(line)IS DISTINCT FROM'object' OR jsonb_typeof(line->'account_code')IS DISTINCT FROM'string' OR jsonb_typeof(line->'dimension')IS DISTINCT FROM'string' OR jsonb_typeof(line->'dr')IS DISTINCT FROM'string' OR jsonb_typeof(line->'cr')IS DISTINCT FROM'string' OR (line->>'dr')!~'^[0-9]+[.][0-9]{4}$' OR (line->>'cr')!~'^[0-9]+[.][0-9]{4}$' THEN RAISE EXCEPTION 'exact finite settlement lines required' USING ERRCODE='23514';END IF;
  dim:=line->>'dimension';expected:=CASE dim WHEN'cash'THEN NEW.mapping_snapshot->'cash'->>'cash_account' WHEN'bank'THEN NEW.mapping_snapshot->'cash'->>'bank_account' WHEN'deposit_liability'THEN NEW.mapping_snapshot->'deposit'->>'deposit_liability_account' WHEN'discount'THEN NEW.mapping_snapshot->'cash'->>'discount_account' WHEN'patient_ar'THEN NEW.mapping_snapshot->'ar'->>'patient_ar_account' WHEN'payer_ar'THEN NEW.mapping_snapshot->'ar'->>'payer_ar_account' WHEN'unbilled_revenue'THEN NEW.mapping_snapshot->'ar'->>'unbilled_revenue_account' ELSE NULL END;
  IF expected IS NULL OR expected<>line->>'account_code' THEN RAISE EXCEPTION 'settlement account disagrees with approved mapping' USING ERRCODE='23514';END IF;
  dr:=(line->>'dr')::numeric;cr:=(line->>'cr')::numeric;
  IF dr<0 OR cr<0 OR dr>9999999999999999.9999 OR cr>9999999999999999.9999 OR dr<>trunc(dr) OR cr<>trunc(cr) OR dr>0 AND cr>0 THEN RAISE EXCEPTION 'invalid settlement DR/CR' USING ERRCODE='23514';END IF;
  sum_dr:=sum_dr+dr;sum_cr:=sum_cr+cr;
 END LOOP;
 IF sum_dr<>NEW.total_dr OR sum_cr<>NEW.total_cr OR sum_dr<>sum_cr THEN RAISE EXCEPTION 'settlement lines do not balance' USING ERRCODE='23514';END IF;RETURN NEW;END;$$;
CREATE TRIGGER settlement_lines_guard BEFORE INSERT ON finance.settlement_intents FOR EACH ROW EXECUTE FUNCTION finance.validate_settlement_lines();
CREATE INDEX settlement_scope ON finance.settlement_intents(facility_id,created_at DESC,id);
CREATE INDEX settlement_invoice ON finance.settlement_intents(facility_id,invoice_id,created_at,id);
ALTER TABLE pharmacy.rx_returns ADD CONSTRAINT rx_returns_id_facility UNIQUE(id,facility_id);
CREATE TABLE pharmacy.return_financial_decisions(
 facility_id uuid NOT NULL,return_id uuid NOT NULL,decision_id uuid NOT NULL,created_by uuid NOT NULL REFERENCES iam.users(id),created_at timestamptz NOT NULL,
 PRIMARY KEY(facility_id,return_id),UNIQUE(facility_id,decision_id),FOREIGN KEY(return_id,facility_id)REFERENCES pharmacy.rx_returns(id,facility_id)
);
GRANT SELECT,INSERT,UPDATE ON finance.cash_mappings TO aluraya_runtime;
REVOKE DELETE,TRUNCATE ON finance.cash_mappings FROM aluraya_runtime;
GRANT SELECT,INSERT ON finance.settlement_intents,pharmacy.return_financial_decisions TO aluraya_runtime;
REVOKE UPDATE,DELETE,TRUNCATE ON finance.settlement_intents,pharmacy.return_financial_decisions FROM aluraya_runtime;
GRANT EXECUTE ON FUNCTION finance.protect_cash_mapping(),finance.validate_settlement_lines()TO aluraya_runtime;
