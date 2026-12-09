-- Foundation only: no runtime writer, posting endpoint, or automatic entries.
-- A future trusted writer must atomically create the real posting, owner binding,
-- and audit after validating source, period and accounts under the same locks.
CREATE TABLE finance.native_ledger_entries (
 id uuid PRIMARY KEY,
 facility_id uuid NOT NULL,
 journal_id uuid NOT NULL,
 binding_id uuid NOT NULL REFERENCES finance.gl_owner_bindings(id),
 owner_id uuid NOT NULL,
 owner_version bigint NOT NULL CHECK(owner_version>0),
 source_kind text NOT NULL CHECK(source_kind IN ('intent','settlement')),
 source_id uuid NOT NULL,
 period_id uuid NOT NULL,
 accounting_date date NOT NULL CHECK(isfinite(accounting_date)),
 currency text NOT NULL CHECK(currency='IDR'),
 total_dr numeric(20,4) NOT NULL,
 total_cr numeric(20,4) NOT NULL,
 lines jsonb NOT NULL CHECK(jsonb_typeof(lines)='array' AND jsonb_array_length(lines)>0),
 created_at timestamptz NOT NULL,
 FOREIGN KEY(journal_id,facility_id) REFERENCES finance.journals(id,facility_id),
 FOREIGN KEY(owner_id,facility_id) REFERENCES finance.gl_owner_decisions(id,facility_id),
 FOREIGN KEY(period_id,facility_id) REFERENCES finance.periods(id,facility_id),
 UNIQUE(facility_id,journal_id),
 UNIQUE(facility_id,source_kind,source_id),
 UNIQUE(binding_id),
 CHECK(total_dr NOT IN ('NaN'::numeric,'Infinity'::numeric,'-Infinity'::numeric)
   AND total_cr NOT IN ('NaN'::numeric,'Infinity'::numeric,'-Infinity'::numeric)
   AND total_dr>0 AND total_dr=total_cr)
);
CREATE INDEX native_ledger_entries_scope ON finance.native_ledger_entries(facility_id,created_at DESC,id);

CREATE FUNCTION finance.validate_native_ledger_entry() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE owner_row finance.gl_owner_decisions%ROWTYPE; binding_row finance.gl_owner_bindings%ROWTYPE;
 journal_ref finance.journals%ROWTYPE; journal_row finance.journals%ROWTYPE; period_row finance.periods%ROWTYPE;
 account_row finance.accounts%ROWTYPE; line jsonb; dr numeric; cr numeric; sum_dr numeric:=0; sum_cr numeric:=0;
BEGIN
 IF current_setting('transaction_isolation') <> 'read committed' THEN
  RAISE EXCEPTION 'native ledger entry requires read committed isolation' USING ERRCODE='23514';
 END IF;
 -- Lock order: owner, period, journal, accounts ordered by code and id.
 SELECT * INTO owner_row FROM finance.gl_owner_decisions WHERE id=NEW.owner_id AND facility_id=NEW.facility_id FOR UPDATE;
 IF NOT FOUND OR owner_row.status<>'approved' OR owner_row.mode<>'native' OR owner_row.version<>NEW.owner_version THEN
  RAISE EXCEPTION 'native ledger owner invalid' USING ERRCODE='23514';
 END IF;
 SELECT * INTO binding_row FROM finance.gl_owner_bindings WHERE id=NEW.binding_id;
 IF NOT FOUND OR binding_row.facility_id<>NEW.facility_id OR binding_row.owner_id<>NEW.owner_id OR binding_row.owner_version<>NEW.owner_version OR binding_row.mode<>'native' OR binding_row.binding_kind<>'native_posting' OR binding_row.source_kind<>NEW.source_kind OR binding_row.source_id<>NEW.source_id THEN
  RAISE EXCEPTION 'native ledger binding invalid' USING ERRCODE='23514';
 END IF;
 SELECT * INTO journal_ref FROM finance.journals WHERE id=NEW.journal_id AND facility_id=NEW.facility_id;
 IF NOT FOUND OR journal_ref.period_id<>NEW.period_id THEN RAISE EXCEPTION 'native ledger journal missing' USING ERRCODE='23514'; END IF;
 SELECT * INTO period_row FROM finance.periods WHERE id=NEW.period_id AND facility_id=NEW.facility_id FOR UPDATE;
 IF NOT FOUND OR period_row.status<>'open' OR NEW.accounting_date<period_row.start_date OR NEW.accounting_date>period_row.end_date THEN
  RAISE EXCEPTION 'native ledger period invalid' USING ERRCODE='23514';
 END IF;
 SELECT * INTO journal_row FROM finance.journals WHERE id=NEW.journal_id AND facility_id=NEW.facility_id FOR UPDATE;
 IF NOT FOUND OR journal_row.status<>'approved' OR journal_row.period_id<>NEW.period_id OR journal_row.source_kind<>NEW.source_kind OR journal_row.source_id<>NEW.source_id OR journal_row.accounting_date<>NEW.accounting_date OR journal_row.currency<>NEW.currency OR journal_row.total_dr<>NEW.total_dr OR journal_row.total_cr<>NEW.total_cr OR journal_row.lines IS DISTINCT FROM NEW.lines THEN
  RAISE EXCEPTION 'native ledger journal mismatch' USING ERRCODE='23514';
 END IF;
 PERFORM id FROM finance.accounts WHERE facility_id=NEW.facility_id AND id IN (SELECT (x->>'account_id')::uuid FROM jsonb_array_elements(NEW.lines) AS x) ORDER BY lower(code),id FOR UPDATE;
 FOR line IN SELECT value FROM jsonb_array_elements(NEW.lines) LOOP
  IF coalesce(line->>'dr','')!~'^[0-9]+[.][0-9]{4}$' OR coalesce(line->>'cr','')!~'^[0-9]+[.][0-9]{4}$' THEN RAISE EXCEPTION 'invalid native ledger amounts' USING ERRCODE='23514'; END IF;
  dr:=(line->>'dr')::numeric; cr:=(line->>'cr')::numeric;
  IF dr<0 OR cr<0 OR (dr>0 AND cr>0) OR (dr=0 AND cr=0) THEN RAISE EXCEPTION 'invalid native ledger debit or credit' USING ERRCODE='23514'; END IF;
  SELECT * INTO account_row FROM finance.accounts WHERE id=(line->>'account_id')::uuid AND facility_id=NEW.facility_id;
  IF NOT FOUND OR account_row.status<>'active' OR account_row.code IS DISTINCT FROM line->>'account_code' OR account_row.name IS DISTINCT FROM line->>'account_name' OR account_row.category IS DISTINCT FROM line->>'account_category' OR account_row.normal_balance IS DISTINCT FROM line->>'normal_balance' OR account_row.version::text IS DISTINCT FROM line->>'account_version' THEN
   RAISE EXCEPTION 'native ledger account mismatch' USING ERRCODE='23514';
  END IF;
  sum_dr:=sum_dr+dr; sum_cr:=sum_cr+cr;
 END LOOP;
 IF sum_dr<>NEW.total_dr OR sum_cr<>NEW.total_cr OR sum_dr<>sum_cr THEN RAISE EXCEPTION 'native ledger unbalanced' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END; $$;
CREATE TRIGGER validate_native_ledger_entry BEFORE INSERT ON finance.native_ledger_entries FOR EACH ROW EXECUTE FUNCTION finance.validate_native_ledger_entry();
CREATE FUNCTION finance.protect_native_ledger_entry() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'native ledger entries are append-only' USING ERRCODE='23514'; END; $$;
CREATE TRIGGER protect_native_ledger_entry BEFORE UPDATE OR DELETE ON finance.native_ledger_entries FOR EACH ROW EXECUTE FUNCTION finance.protect_native_ledger_entry();
CREATE FUNCTION finance.guard_posted_journal_withdrawal() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF OLD.status='approved' AND NEW.status='withdraw_pending' THEN
  IF current_setting('transaction_isolation') <> 'read committed' THEN RAISE EXCEPTION 'journal withdrawal requires read committed isolation' USING ERRCODE='23514'; END IF;
  IF EXISTS(SELECT 1 FROM finance.native_ledger_entries WHERE facility_id=OLD.facility_id AND journal_id=OLD.id) THEN
   RAISE EXCEPTION 'journal has native ledger entry' USING ERRCODE='23514';
  END IF;
 END IF;
 RETURN NEW;
END; $$;
CREATE TRIGGER guard_posted_journal_withdrawal BEFORE UPDATE ON finance.journals FOR EACH ROW EXECUTE FUNCTION finance.guard_posted_journal_withdrawal();
GRANT SELECT ON finance.native_ledger_entries TO aluraya_runtime;
REVOKE INSERT,UPDATE,DELETE,TRUNCATE ON finance.native_ledger_entries FROM aluraya_runtime;
