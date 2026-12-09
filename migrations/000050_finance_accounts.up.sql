-- COA catalog only. Existing mappings and historical intents are untouched.
CREATE TABLE finance.accounts (
 id uuid PRIMARY KEY,
 facility_id uuid NOT NULL,
 code text NOT NULL CHECK (code ~ '^[A-Za-z0-9_.-]{1,64}$'),
 name text NOT NULL CHECK (length(btrim(name)) BETWEEN 2 AND 200),
 category text NOT NULL CHECK (category IN ('asset','liability','equity','revenue','expense')),
 normal_balance text NOT NULL CHECK (normal_balance IN ('debit','credit')),
 status text NOT NULL CHECK (status IN ('draft','submitted','active','retired')),
 version bigint NOT NULL CHECK (version > 0),
 created_by uuid NOT NULL REFERENCES iam.users(id),
 last_edited_by uuid NOT NULL REFERENCES iam.users(id),
 submitted_by uuid REFERENCES iam.users(id),
 reviewed_by uuid REFERENCES iam.users(id),
 reviewed_at timestamptz,
 retired_by uuid REFERENCES iam.users(id),
 retired_at timestamptz,
 retire_reason text NOT NULL DEFAULT '',
 created_at timestamptz NOT NULL,
 updated_at timestamptz NOT NULL,
 UNIQUE(id, facility_id),
 CHECK (status = 'draft' AND submitted_by IS NULL AND reviewed_by IS NULL AND reviewed_at IS NULL
     OR status = 'submitted' AND submitted_by IS NOT NULL AND reviewed_by IS NULL AND reviewed_at IS NULL
     OR status IN ('active','retired') AND submitted_by IS NOT NULL AND reviewed_by IS NOT NULL AND reviewed_at IS NOT NULL
        AND reviewed_by <> created_by AND reviewed_by <> last_edited_by AND reviewed_by <> submitted_by),
 CHECK (status <> 'retired' AND retired_by IS NULL AND retired_at IS NULL AND retire_reason = ''
     OR status = 'retired' AND retired_by IS NOT NULL AND retired_at IS NOT NULL AND length(btrim(retire_reason)) BETWEEN 10 AND 1000)
);
CREATE UNIQUE INDEX finance_accounts_facility_code ON finance.accounts(facility_id, lower(code));
CREATE INDEX finance_accounts_facility_list ON finance.accounts(facility_id, code, id);
CREATE TABLE finance.account_history (
 id uuid PRIMARY KEY,
 account_id uuid NOT NULL,
 facility_id uuid NOT NULL,
 version bigint NOT NULL CHECK (version > 0),
 action text NOT NULL CHECK (action IN ('created','updated','submit','return','approve','retire')),
 actor_id uuid NOT NULL REFERENCES iam.users(id),
 reason text NOT NULL DEFAULT '',
 snapshot jsonb NOT NULL CHECK (jsonb_typeof(snapshot)='object'),
 created_at timestamptz NOT NULL,
 FOREIGN KEY (account_id, facility_id) REFERENCES finance.accounts(id, facility_id),
 UNIQUE (account_id, version),
 CHECK (action NOT IN ('return','retire') OR length(btrim(reason)) BETWEEN 10 AND 1000)
);
CREATE INDEX finance_account_history_scope ON finance.account_history(facility_id,account_id,version DESC);
CREATE FUNCTION finance.validate_account_insert() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.status <> 'draft' OR NEW.version <> 1 OR NEW.created_by <> NEW.last_edited_by THEN
  RAISE EXCEPTION 'new account must be a draft' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END; $$;
CREATE TRIGGER validate_account_insert BEFORE INSERT ON finance.accounts FOR EACH ROW EXECUTE FUNCTION finance.validate_account_insert();
CREATE FUNCTION finance.protect_account() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF ROW(NEW.id,NEW.facility_id,NEW.code,NEW.created_by,NEW.created_at) IS DISTINCT FROM
    ROW(OLD.id,OLD.facility_id,OLD.code,OLD.created_by,OLD.created_at) THEN
  RAISE EXCEPTION 'account identity is immutable' USING ERRCODE='23514';
 END IF;
 IF NEW.version <> OLD.version + 1 OR NOT (
   OLD.status='draft' AND NEW.status IN ('draft','submitted') OR
   OLD.status='submitted' AND NEW.status IN ('active','draft') OR
   OLD.status='active' AND NEW.status='retired') THEN
  RAISE EXCEPTION 'invalid account transition or version' USING ERRCODE='23514';
 END IF;
 IF OLD.status <> 'draft' AND ROW(NEW.name,NEW.category,NEW.normal_balance,NEW.last_edited_by) IS DISTINCT FROM
   ROW(OLD.name,OLD.category,OLD.normal_balance,OLD.last_edited_by) THEN
  RAISE EXCEPTION 'submitted account content is immutable' USING ERRCODE='23514';
 END IF;
 IF OLD.status IN ('submitted','active') AND NEW.status IN ('active','retired') AND NEW.submitted_by IS DISTINCT FROM OLD.submitted_by THEN
  RAISE EXCEPTION 'submission evidence is immutable' USING ERRCODE='23514';
 END IF;
 IF OLD.status='draft' AND NEW.status='submitted' AND ROW(NEW.name,NEW.category,NEW.normal_balance,NEW.last_edited_by) IS DISTINCT FROM
   ROW(OLD.name,OLD.category,OLD.normal_balance,OLD.last_edited_by) THEN
  RAISE EXCEPTION 'account submit cannot change content' USING ERRCODE='23514';
 END IF;
 IF OLD.status='active' AND ROW(NEW.reviewed_by,NEW.reviewed_at) IS DISTINCT FROM ROW(OLD.reviewed_by,OLD.reviewed_at) THEN
  RAISE EXCEPTION 'account review evidence is immutable' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END; $$;
CREATE TRIGGER protect_account BEFORE UPDATE ON finance.accounts FOR EACH ROW EXECUTE FUNCTION finance.protect_account();
GRANT SELECT,INSERT,UPDATE ON finance.accounts TO aluraya_runtime;
GRANT SELECT,INSERT ON finance.account_history TO aluraya_runtime;
REVOKE DELETE,TRUNCATE ON finance.accounts FROM aluraya_runtime;
REVOKE UPDATE,DELETE,TRUNCATE ON finance.account_history FROM aluraya_runtime;
GRANT EXECUTE ON FUNCTION finance.protect_account() TO aluraya_runtime;
GRANT EXECUTE ON FUNCTION finance.validate_account_insert() TO aluraya_runtime;
