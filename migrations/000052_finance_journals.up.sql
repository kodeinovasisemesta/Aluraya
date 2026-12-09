-- Draft/review only. This is not a general ledger and creates no posting.
CREATE TABLE finance.journals (
 id uuid PRIMARY KEY, facility_id uuid NOT NULL,
 source_kind text NOT NULL CHECK(source_kind IN ('intent','settlement')), source_id uuid NOT NULL,
 period_id uuid NOT NULL, accounting_date date NOT NULL CHECK(isfinite(accounting_date)),
 source_recorded_at timestamptz NOT NULL, source_occurred_at timestamptz,
 source_snapshot jsonb NOT NULL CHECK(jsonb_typeof(source_snapshot)='object'),
 period_snapshot jsonb NOT NULL CHECK(jsonb_typeof(period_snapshot)='object'),
 lines jsonb NOT NULL CHECK(jsonb_typeof(lines)='array' AND jsonb_array_length(lines)>0),
 currency text NOT NULL CHECK(currency='IDR'), total_dr numeric(20,4) NOT NULL, total_cr numeric(20,4) NOT NULL,
 status text NOT NULL CHECK(status IN ('draft','submitted','approved','cancelled')),
 version bigint NOT NULL CHECK(version>0), reason text NOT NULL CHECK(length(btrim(reason)) BETWEEN 10 AND 1000),
 evidence_ref text NOT NULL CHECK(length(btrim(evidence_ref)) BETWEEN 3 AND 500),
 created_by uuid NOT NULL REFERENCES iam.users(id), last_edited_by uuid NOT NULL REFERENCES iam.users(id),
 submitted_by uuid REFERENCES iam.users(id), reviewed_by uuid REFERENCES iam.users(id), reviewed_at timestamptz,
 cancelled_by uuid REFERENCES iam.users(id), cancelled_at timestamptz, cancel_reason text NOT NULL DEFAULT '',
 created_at timestamptz NOT NULL, updated_at timestamptz NOT NULL,
 FOREIGN KEY(period_id,facility_id) REFERENCES finance.periods(id,facility_id), UNIQUE(id,facility_id),
 CHECK(total_dr NOT IN ('NaN'::numeric,'Infinity'::numeric,'-Infinity'::numeric) AND total_cr NOT IN ('NaN'::numeric,'Infinity'::numeric,'-Infinity'::numeric) AND total_dr>0 AND total_dr=total_cr),
 CHECK((status IN ('draft','cancelled') AND submitted_by IS NULL AND reviewed_by IS NULL AND reviewed_at IS NULL) OR (status='submitted' AND submitted_by IS NOT NULL AND reviewed_by IS NULL AND reviewed_at IS NULL) OR (status='approved' AND submitted_by IS NOT NULL AND reviewed_by IS NOT NULL AND reviewed_at IS NOT NULL AND reviewed_by<>created_by AND reviewed_by<>last_edited_by AND reviewed_by<>submitted_by)),
 CHECK((status='cancelled' AND cancelled_by IS NOT NULL AND cancelled_at IS NOT NULL AND length(btrim(cancel_reason)) BETWEEN 10 AND 1000) OR (status<>'cancelled' AND cancelled_by IS NULL AND cancelled_at IS NULL AND cancel_reason=''))
);
CREATE UNIQUE INDEX finance_journal_live_source ON finance.journals(facility_id,source_kind,source_id) WHERE status<>'cancelled';
CREATE INDEX finance_journals_scope ON finance.journals(facility_id,created_at DESC,id);
CREATE TABLE finance.journal_history (
 id uuid PRIMARY KEY, journal_id uuid NOT NULL, facility_id uuid NOT NULL, version bigint NOT NULL CHECK(version>0),
 action text NOT NULL CHECK(action IN ('created','updated','submit','return','approve','cancel')),
 actor_id uuid NOT NULL REFERENCES iam.users(id), reason text NOT NULL DEFAULT '',
 snapshot jsonb NOT NULL CHECK(jsonb_typeof(snapshot)='object'), created_at timestamptz NOT NULL,
 FOREIGN KEY(journal_id,facility_id) REFERENCES finance.journals(id,facility_id), UNIQUE(journal_id,version),
 CHECK(action NOT IN ('return','cancel') OR length(btrim(reason)) BETWEEN 10 AND 1000)
);
CREATE INDEX finance_journal_history_scope ON finance.journal_history(facility_id,journal_id,version DESC);
CREATE TABLE finance.journal_create_requests (
 facility_id uuid NOT NULL, actor_id uuid NOT NULL REFERENCES iam.users(id), request_key uuid NOT NULL,
 payload_hash text NOT NULL, journal_id uuid NOT NULL, created_at timestamptz NOT NULL,
 PRIMARY KEY(facility_id,actor_id,request_key), FOREIGN KEY(journal_id,facility_id) REFERENCES finance.journals(id,facility_id)
);
CREATE FUNCTION finance.validate_journal_insert() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE line jsonb; source_line jsonb; account_row finance.accounts%ROWTYPE; dr numeric; cr numeric; sum_dr numeric:=0; sum_cr numeric:=0; period_row finance.periods%ROWTYPE;
 source_status text; source_type text; source_key text; source_record_id uuid; source_hash text; source_currency text; source_total_dr numeric; source_total_cr numeric; source_lines jsonb; source_recorded timestamptz; source_occurred timestamptz; line_index integer:=0;
BEGIN
 IF NEW.status<>'draft' OR NEW.version<>1 OR NEW.created_by<>NEW.last_edited_by THEN RAISE EXCEPTION 'new journal must be draft' USING ERRCODE='23514'; END IF;
 SELECT * INTO period_row FROM finance.periods WHERE facility_id=NEW.facility_id AND id=NEW.period_id FOR UPDATE;
 IF NOT FOUND OR period_row.status<>'open' OR NEW.accounting_date<period_row.start_date OR NEW.accounting_date>period_row.end_date THEN RAISE EXCEPTION 'journal period invalid' USING ERRCODE='23514'; END IF;
 IF NEW.period_snapshot->>'id' IS DISTINCT FROM period_row.id::text OR NEW.period_snapshot->>'code' IS DISTINCT FROM period_row.code OR NEW.period_snapshot->>'name' IS DISTINCT FROM period_row.name OR NEW.period_snapshot->>'status' IS DISTINCT FROM period_row.status OR NEW.period_snapshot->>'version' IS DISTINCT FROM period_row.version::text OR NEW.period_snapshot->>'start_date' IS DISTINCT FROM period_row.start_date::text OR NEW.period_snapshot->>'end_date' IS DISTINCT FROM period_row.end_date::text THEN RAISE EXCEPTION 'journal period snapshot invalid' USING ERRCODE='23514'; END IF;
 IF NEW.source_kind='intent' THEN
  SELECT i.status,i.source_type,i.source_key,i.source_id,i.payload_hash,i.currency,i.total_dr,i.total_cr,i.lines,i.created_at,NULL::timestamptz INTO source_status,source_type,source_key,source_record_id,source_hash,source_currency,source_total_dr,source_total_cr,source_lines,source_recorded,source_occurred FROM finance.posting_intents AS i WHERE i.facility_id=NEW.facility_id AND i.id=NEW.source_id;
 ELSE
  SELECT i.status,i.kind,i.source_key,i.source_id,i.payload_hash,i.currency,i.total_dr,i.total_cr,i.lines,i.created_at,i.occurred_at INTO source_status,source_type,source_key,source_record_id,source_hash,source_currency,source_total_dr,source_total_cr,source_lines,source_recorded,source_occurred FROM finance.settlement_intents AS i WHERE i.facility_id=NEW.facility_id AND i.id=NEW.source_id;
 END IF;
 IF NOT FOUND OR source_status<>'native_pending' OR NEW.currency<>source_currency OR NEW.total_dr<>source_total_dr OR NEW.total_cr<>source_total_cr OR NEW.source_recorded_at IS DISTINCT FROM source_recorded OR NEW.source_occurred_at IS DISTINCT FROM source_occurred THEN RAISE EXCEPTION 'journal source invalid' USING ERRCODE='23514'; END IF;
 IF NEW.source_snapshot->>'kind' IS DISTINCT FROM NEW.source_kind OR NEW.source_snapshot->>'id' IS DISTINCT FROM NEW.source_id::text OR NEW.source_snapshot->>'source_type' IS DISTINCT FROM source_type OR NEW.source_snapshot->>'source_key' IS DISTINCT FROM source_key OR NEW.source_snapshot->>'source_id' IS DISTINCT FROM source_record_id::text OR NEW.source_snapshot->>'payload_hash' IS DISTINCT FROM source_hash OR NEW.source_snapshot->>'status' IS DISTINCT FROM source_status OR NEW.source_snapshot->>'currency' IS DISTINCT FROM source_currency OR (NEW.source_snapshot->>'total_dr')::numeric IS DISTINCT FROM source_total_dr OR (NEW.source_snapshot->>'total_cr')::numeric IS DISTINCT FROM source_total_cr OR (NEW.source_snapshot->>'recorded_at')::timestamptz IS DISTINCT FROM source_recorded OR (NEW.source_snapshot->>'occurred_at')::timestamptz IS DISTINCT FROM source_occurred OR NEW.source_snapshot->'lines' IS DISTINCT FROM source_lines THEN RAISE EXCEPTION 'journal source snapshot invalid' USING ERRCODE='23514'; END IF;
 -- Stable account lock order matches the service, preventing retirement races.
 PERFORM id FROM finance.accounts WHERE facility_id=NEW.facility_id AND id IN (SELECT (x->>'account_id')::uuid FROM jsonb_array_elements(NEW.lines) AS x) ORDER BY lower(code),id FOR UPDATE;
 FOR source_line IN SELECT value FROM jsonb_array_elements(source_lines) LOOP
  IF (source_line->>'dr')::numeric=0 AND (source_line->>'cr')::numeric=0 THEN CONTINUE; END IF;
  line:=NEW.lines->line_index;
  IF line IS NULL OR lower(line->>'account_code') IS DISTINCT FROM lower(source_line->>'account_code') OR line->>'dimension' IS DISTINCT FROM source_line->>'dimension' OR line->>'dr' IS DISTINCT FROM source_line->>'dr' OR line->>'cr' IS DISTINCT FROM source_line->>'cr' THEN RAISE EXCEPTION 'journal lines differ from source' USING ERRCODE='23514'; END IF;
  SELECT * INTO account_row FROM finance.accounts WHERE facility_id=NEW.facility_id AND id=(line->>'account_id')::uuid;
  IF NOT FOUND OR account_row.status<>'active' OR account_row.code IS DISTINCT FROM line->>'account_code' OR account_row.name IS DISTINCT FROM line->>'account_name' OR account_row.category IS DISTINCT FROM line->>'account_category' OR account_row.normal_balance IS DISTINCT FROM line->>'normal_balance' OR account_row.version::text IS DISTINCT FROM line->>'account_version' THEN RAISE EXCEPTION 'journal account invalid' USING ERRCODE='23514'; END IF;
  line_index:=line_index+1;
 END LOOP;
 IF line_index<>jsonb_array_length(NEW.lines) THEN RAISE EXCEPTION 'journal line count differs from source' USING ERRCODE='23514'; END IF;
 FOR line IN SELECT value FROM jsonb_array_elements(NEW.lines) LOOP
  IF coalesce(jsonb_typeof(line->'dr'),'')<>'string' OR coalesce(jsonb_typeof(line->'cr'),'')<>'string' OR coalesce(line->>'dr','')!~'^[0-9]+[.][0-9]{4}$' OR coalesce(line->>'cr','')!~'^[0-9]+[.][0-9]{4}$' OR coalesce(line->>'account_id','')!~'^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$' OR coalesce(line->>'account_code','')='' THEN RAISE EXCEPTION 'invalid journal line' USING ERRCODE='23514'; END IF;
  dr:=(line->>'dr')::numeric; cr:=(line->>'cr')::numeric;
  IF dr<0 OR cr<0 OR (dr>0 AND cr>0) OR (dr=0 AND cr=0) THEN RAISE EXCEPTION 'invalid debit credit' USING ERRCODE='23514'; END IF;
  sum_dr:=sum_dr+dr; sum_cr:=sum_cr+cr;
 END LOOP;
 IF sum_dr<>NEW.total_dr OR sum_cr<>NEW.total_cr OR sum_dr<>sum_cr THEN RAISE EXCEPTION 'journal not balanced' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END; $$;
CREATE TRIGGER validate_journal_insert BEFORE INSERT ON finance.journals FOR EACH ROW EXECUTE FUNCTION finance.validate_journal_insert();
CREATE FUNCTION finance.protect_journal() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE period_row finance.periods%ROWTYPE;
BEGIN
 IF ROW(NEW.id,NEW.facility_id,NEW.source_kind,NEW.source_id,NEW.period_id,NEW.source_recorded_at,NEW.source_occurred_at,NEW.source_snapshot,NEW.period_snapshot,NEW.lines,NEW.currency,NEW.total_dr,NEW.total_cr,NEW.created_by,NEW.created_at)
  IS DISTINCT FROM ROW(OLD.id,OLD.facility_id,OLD.source_kind,OLD.source_id,OLD.period_id,OLD.source_recorded_at,OLD.source_occurred_at,OLD.source_snapshot,OLD.period_snapshot,OLD.lines,OLD.currency,OLD.total_dr,OLD.total_cr,OLD.created_by,OLD.created_at) THEN RAISE EXCEPTION 'journal source immutable' USING ERRCODE='23514'; END IF;
 IF NEW.version<>OLD.version+1 OR NOT (OLD.status='draft' AND NEW.status IN ('draft','submitted','cancelled') OR OLD.status='submitted' AND NEW.status IN ('draft','approved')) THEN RAISE EXCEPTION 'invalid journal transition' USING ERRCODE='23514'; END IF;
 IF NEW.accounting_date IS DISTINCT FROM OLD.accounting_date THEN
  SELECT * INTO period_row FROM finance.periods WHERE facility_id=NEW.facility_id AND id=NEW.period_id FOR UPDATE;
  IF NOT FOUND OR period_row.status<>'open' OR NEW.accounting_date<period_row.start_date OR NEW.accounting_date>period_row.end_date THEN RAISE EXCEPTION 'journal period invalid' USING ERRCODE='23514'; END IF;
 END IF;
 IF OLD.status<>'draft' AND ROW(NEW.accounting_date,NEW.reason,NEW.evidence_ref,NEW.last_edited_by) IS DISTINCT FROM ROW(OLD.accounting_date,OLD.reason,OLD.evidence_ref,OLD.last_edited_by) THEN RAISE EXCEPTION 'submitted journal content immutable' USING ERRCODE='23514'; END IF;
 IF OLD.status='draft' AND NEW.status IN ('submitted','cancelled') AND ROW(NEW.accounting_date,NEW.reason,NEW.evidence_ref,NEW.last_edited_by) IS DISTINCT FROM ROW(OLD.accounting_date,OLD.reason,OLD.evidence_ref,OLD.last_edited_by) THEN RAISE EXCEPTION 'journal action cannot change content' USING ERRCODE='23514'; END IF;
 IF OLD.status='submitted' AND NEW.status='approved' AND NEW.submitted_by IS DISTINCT FROM OLD.submitted_by THEN RAISE EXCEPTION 'submission immutable' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END; $$;
CREATE TRIGGER protect_journal BEFORE UPDATE ON finance.journals FOR EACH ROW EXECUTE FUNCTION finance.protect_journal();
CREATE FUNCTION finance.guard_journal_period_cancel() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF OLD.status='open' AND NEW.status='cancelled' AND EXISTS(SELECT 1 FROM finance.journals WHERE facility_id=OLD.facility_id AND period_id=OLD.id AND status<>'cancelled') THEN RAISE EXCEPTION 'period has journal' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END; $$;
CREATE TRIGGER guard_journal_period_cancel BEFORE UPDATE ON finance.periods FOR EACH ROW EXECUTE FUNCTION finance.guard_journal_period_cancel();
GRANT SELECT,INSERT,UPDATE ON finance.journals TO aluraya_runtime;
GRANT SELECT,INSERT ON finance.journal_history,finance.journal_create_requests TO aluraya_runtime;
REVOKE DELETE,TRUNCATE ON finance.journals FROM aluraya_runtime;
REVOKE UPDATE,DELETE,TRUNCATE ON finance.journal_history,finance.journal_create_requests FROM aluraya_runtime;
GRANT EXECUTE ON FUNCTION finance.validate_journal_insert(),finance.protect_journal(),finance.guard_journal_period_cancel() TO aluraya_runtime;
