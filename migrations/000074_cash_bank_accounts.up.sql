-- Financial master data and approved opening evidence only; no posting or bank balance.
CREATE TABLE finance.cash_bank_accounts (
 id uuid PRIMARY KEY, facility_id uuid NOT NULL,
 code text NOT NULL CHECK (code ~ '^[A-Za-z0-9_.-]{1,64}$'),
 name text NOT NULL CHECK (length(btrim(name)) BETWEEN 2 AND 200),
 kind text NOT NULL CHECK (kind IN ('cash','bank')),
 coa_account_id uuid NOT NULL, bank_name text NOT NULL DEFAULT '', account_last4 text NOT NULL DEFAULT '',
 opening_amount numeric(18,4) NOT NULL CHECK (opening_amount >= 0),
 opening_date text NOT NULL CHECK (opening_date ~ '^\d{4}-\d{2}-\d{2}$' AND opening_date::date::text=opening_date),
 opening_evidence text NOT NULL CHECK (length(btrim(opening_evidence)) BETWEEN 10 AND 1000),
 status text NOT NULL CHECK (status IN ('draft','submitted','active')),
 version bigint NOT NULL CHECK (version > 0),
 created_by uuid NOT NULL REFERENCES iam.users(id), last_edited_by uuid NOT NULL REFERENCES iam.users(id),
 submitted_by uuid REFERENCES iam.users(id), reviewed_by uuid REFERENCES iam.users(id), reviewed_at timestamptz,
 created_at timestamptz NOT NULL, updated_at timestamptz NOT NULL,
 UNIQUE(id,facility_id), FOREIGN KEY (coa_account_id, facility_id) REFERENCES finance.accounts(id,facility_id),
 CHECK ((kind='cash' AND bank_name='' AND account_last4='') OR (kind='bank' AND length(btrim(bank_name)) BETWEEN 2 AND 100 AND account_last4 ~ '^[0-9]{4}$')),
 CHECK ((status='draft' AND submitted_by IS NULL AND reviewed_by IS NULL AND reviewed_at IS NULL) OR
 (status='submitted' AND submitted_by IS NOT NULL AND reviewed_by IS NULL AND reviewed_at IS NULL) OR
 (status='active' AND submitted_by IS NOT NULL AND reviewed_by IS NOT NULL AND reviewed_at IS NOT NULL AND reviewed_by<>created_by AND reviewed_by<>last_edited_by AND reviewed_by<>submitted_by))
);
CREATE UNIQUE INDEX cash_bank_accounts_code ON finance.cash_bank_accounts(facility_id,lower(code));
CREATE INDEX cash_bank_accounts_list ON finance.cash_bank_accounts(facility_id,code,id);
CREATE TABLE finance.cash_bank_account_history (
 id uuid PRIMARY KEY, account_id uuid NOT NULL, facility_id uuid NOT NULL, version bigint NOT NULL,
 action text NOT NULL CHECK(action IN ('created','updated','submit','return','approve')),
 actor_id uuid NOT NULL REFERENCES iam.users(id), reason text NOT NULL DEFAULT '', snapshot jsonb NOT NULL CHECK(jsonb_typeof(snapshot)='object'),
 created_at timestamptz NOT NULL, UNIQUE(account_id,version), FOREIGN KEY(account_id,facility_id) REFERENCES finance.cash_bank_accounts(id,facility_id),
 CHECK(action <> 'return' OR length(btrim(reason)) BETWEEN 10 AND 1000)
);
CREATE TABLE finance.cash_bank_create_requests (
 facility_id uuid NOT NULL, actor_id uuid NOT NULL REFERENCES iam.users(id), request_key uuid NOT NULL,
 payload_hash text NOT NULL CHECK(payload_hash ~ '^[0-9a-f]{64}$'), account_id uuid NOT NULL,
 PRIMARY KEY(facility_id,actor_id,request_key), FOREIGN KEY(account_id,facility_id) REFERENCES finance.cash_bank_accounts(id,facility_id)
);
CREATE FUNCTION finance.cash_bank_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE linked finance.accounts%ROWTYPE;
BEGIN
 IF TG_OP='INSERT' OR (TG_OP='UPDATE' AND (OLD.status='draft' OR NEW.status='active')) THEN
  SELECT * INTO linked FROM finance.accounts WHERE id=NEW.coa_account_id AND facility_id=NEW.facility_id FOR SHARE;
  IF NOT FOUND OR linked.status<>'active' OR linked.category<>'asset' OR linked.normal_balance<>'debit' THEN
   RAISE EXCEPTION 'COA must be active debit asset in facility' USING ERRCODE='23514';
  END IF;
 END IF;
 IF TG_OP='INSERT' THEN
  IF NEW.status<>'draft' OR NEW.version<>1 OR NEW.created_by<>NEW.last_edited_by THEN RAISE EXCEPTION 'expected draft' USING ERRCODE='23514'; END IF;
  RETURN NEW;
 END IF;
 IF ROW(NEW.id,NEW.facility_id,NEW.code,NEW.kind,NEW.created_by,NEW.created_at) IS DISTINCT FROM ROW(OLD.id,OLD.facility_id,OLD.code,OLD.kind,OLD.created_by,OLD.created_at) THEN RAISE EXCEPTION 'immutable identity' USING ERRCODE='23514'; END IF;
 IF NEW.version<>OLD.version+1 OR NOT (OLD.status='draft' AND NEW.status IN ('draft','submitted') OR OLD.status='submitted' AND NEW.status IN ('draft','active')) THEN RAISE EXCEPTION 'invalid transition' USING ERRCODE='23514'; END IF;
 IF (OLD.status<>'draft' OR NEW.status<>'draft') AND ROW(NEW.name,NEW.coa_account_id,NEW.bank_name,NEW.account_last4,NEW.opening_amount,NEW.opening_date,NEW.opening_evidence,NEW.last_edited_by) IS DISTINCT FROM ROW(OLD.name,OLD.coa_account_id,OLD.bank_name,OLD.account_last4,OLD.opening_amount,OLD.opening_date,OLD.opening_evidence,OLD.last_edited_by) THEN RAISE EXCEPTION 'submitted content immutable' USING ERRCODE='23514'; END IF;
 IF OLD.status='submitted' AND NEW.status='active' AND NEW.submitted_by IS DISTINCT FROM OLD.submitted_by THEN RAISE EXCEPTION 'submission immutable' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END; $$;
CREATE TRIGGER cash_bank_guard BEFORE INSERT OR UPDATE ON finance.cash_bank_accounts FOR EACH ROW EXECUTE FUNCTION finance.cash_bank_guard();
GRANT SELECT,INSERT,UPDATE ON finance.cash_bank_accounts TO aluraya_runtime;
GRANT SELECT,INSERT ON finance.cash_bank_account_history, finance.cash_bank_create_requests TO aluraya_runtime;
REVOKE DELETE,TRUNCATE ON finance.cash_bank_accounts FROM aluraya_runtime;
REVOKE UPDATE,DELETE,TRUNCATE ON finance.cash_bank_account_history, finance.cash_bank_create_requests FROM aluraya_runtime;
