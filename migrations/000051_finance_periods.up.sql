-- Period definition only; no posting, book close, or automatic periods.
CREATE TABLE finance.periods (
 id uuid PRIMARY KEY,
 facility_id uuid NOT NULL,
 code text NOT NULL CHECK (code ~ '^[A-Za-z0-9_.-]{1,64}$'),
 name text NOT NULL CHECK (length(btrim(name)) BETWEEN 2 AND 200),
 start_date date NOT NULL CHECK (isfinite(start_date)),
 end_date date NOT NULL CHECK (isfinite(end_date)),
 status text NOT NULL CHECK (status IN ('draft','submitted','open','cancelled')),
 version bigint NOT NULL CHECK (version > 0),
 created_by uuid NOT NULL REFERENCES iam.users(id),
 last_edited_by uuid NOT NULL REFERENCES iam.users(id),
 submitted_by uuid REFERENCES iam.users(id),
 reviewed_by uuid REFERENCES iam.users(id),
 reviewed_at timestamptz,
 cancelled_by uuid REFERENCES iam.users(id),
 cancelled_at timestamptz,
 cancel_reason text NOT NULL DEFAULT '',
 created_at timestamptz NOT NULL,
 updated_at timestamptz NOT NULL,
 UNIQUE (id, facility_id),
 CHECK (start_date <= end_date AND start_date >= DATE '1900-01-01' AND end_date <= DATE '9998-12-31'),
 CHECK ((status='draft' AND submitted_by IS NULL AND reviewed_by IS NULL AND reviewed_at IS NULL) OR
        (status='submitted' AND submitted_by IS NOT NULL AND reviewed_by IS NULL AND reviewed_at IS NULL) OR
        (status IN ('open','cancelled') AND submitted_by IS NOT NULL AND reviewed_by IS NOT NULL AND reviewed_at IS NOT NULL
          AND reviewed_by<>created_by AND reviewed_by<>last_edited_by AND reviewed_by<>submitted_by)),
 CHECK ((status<>'cancelled' AND cancelled_by IS NULL AND cancelled_at IS NULL AND cancel_reason='') OR
        (status='cancelled' AND cancelled_by IS NOT NULL AND cancelled_at IS NOT NULL
         AND cancelled_by<>created_by AND cancelled_by<>last_edited_by AND cancelled_by<>submitted_by
         AND length(btrim(cancel_reason)) BETWEEN 10 AND 1000)),
 EXCLUDE USING gist (facility_id WITH =, daterange(start_date,end_date,'[]') WITH &&) WHERE (status='open')
);
CREATE UNIQUE INDEX finance_periods_facility_code ON finance.periods(facility_id,lower(code));
CREATE INDEX finance_periods_facility_list ON finance.periods(facility_id,start_date,id);
CREATE TABLE finance.period_history (
 id uuid PRIMARY KEY,
 period_id uuid NOT NULL,
 facility_id uuid NOT NULL,
 version bigint NOT NULL CHECK (version > 0),
 action text NOT NULL CHECK (action IN ('created','updated','submit','return','approve','cancel')),
 actor_id uuid NOT NULL REFERENCES iam.users(id),
 reason text NOT NULL DEFAULT '',
 snapshot jsonb NOT NULL CHECK (jsonb_typeof(snapshot)='object'),
 created_at timestamptz NOT NULL,
 FOREIGN KEY(period_id,facility_id) REFERENCES finance.periods(id,facility_id),
 UNIQUE(period_id,version),
 CHECK (action NOT IN ('return','cancel') OR length(btrim(reason)) BETWEEN 10 AND 1000)
);
CREATE INDEX finance_period_history_scope ON finance.period_history(facility_id,period_id,version DESC);
CREATE FUNCTION finance.validate_period_insert() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.status <> 'draft' OR NEW.version <> 1 OR NEW.created_by <> NEW.last_edited_by THEN
  RAISE EXCEPTION 'new period must be a draft' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END; $$;
CREATE TRIGGER validate_period_insert BEFORE INSERT ON finance.periods FOR EACH ROW EXECUTE FUNCTION finance.validate_period_insert();
CREATE FUNCTION finance.protect_period() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF ROW(NEW.id,NEW.facility_id,NEW.code,NEW.created_by,NEW.created_at) IS DISTINCT FROM
    ROW(OLD.id,OLD.facility_id,OLD.code,OLD.created_by,OLD.created_at) THEN
  RAISE EXCEPTION 'period identity is immutable' USING ERRCODE='23514';
 END IF;
 IF NEW.version <> OLD.version + 1 OR NOT (
    OLD.status='draft' AND NEW.status IN ('draft','submitted') OR
    OLD.status='submitted' AND NEW.status IN ('draft','open') OR
    OLD.status='open' AND NEW.status='cancelled') THEN
  RAISE EXCEPTION 'invalid period transition or version' USING ERRCODE='23514';
 END IF;
 IF OLD.status<>'draft' AND ROW(NEW.name,NEW.start_date,NEW.end_date,NEW.last_edited_by) IS DISTINCT FROM
   ROW(OLD.name,OLD.start_date,OLD.end_date,OLD.last_edited_by) THEN
  RAISE EXCEPTION 'submitted period content is immutable' USING ERRCODE='23514';
 END IF;
 IF OLD.status IN ('submitted','open') AND NEW.status IN ('open','cancelled') AND NEW.submitted_by IS DISTINCT FROM OLD.submitted_by THEN
  RAISE EXCEPTION 'submission evidence is immutable' USING ERRCODE='23514';
 END IF;
 IF OLD.status='draft' AND NEW.status='submitted' AND ROW(NEW.name,NEW.start_date,NEW.end_date,NEW.last_edited_by) IS DISTINCT FROM
   ROW(OLD.name,OLD.start_date,OLD.end_date,OLD.last_edited_by) THEN
  RAISE EXCEPTION 'period submit cannot change content' USING ERRCODE='23514';
 END IF;
 IF OLD.status='open' AND ROW(NEW.reviewed_by,NEW.reviewed_at) IS DISTINCT FROM ROW(OLD.reviewed_by,OLD.reviewed_at) THEN
  RAISE EXCEPTION 'review evidence is immutable' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END; $$;
CREATE TRIGGER protect_period BEFORE UPDATE ON finance.periods FOR EACH ROW EXECUTE FUNCTION finance.protect_period();
GRANT SELECT,INSERT,UPDATE ON finance.periods TO aluraya_runtime;
GRANT SELECT,INSERT ON finance.period_history TO aluraya_runtime;
REVOKE DELETE,TRUNCATE ON finance.periods FROM aluraya_runtime;
REVOKE UPDATE,DELETE,TRUNCATE ON finance.period_history FROM aluraya_runtime;
GRANT EXECUTE ON FUNCTION finance.protect_period() TO aluraya_runtime;
GRANT EXECUTE ON FUNCTION finance.validate_period_insert() TO aluraya_runtime;
