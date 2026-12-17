-- A close locks an approved calendar range. Reopening does not erase entries,
-- reverse journals, or change the evidence used to approve the calendar.
ALTER TABLE finance.periods
 DROP CONSTRAINT periods_status_check, DROP CONSTRAINT periods_check1,
 DROP CONSTRAINT periods_facility_id_daterange_excl,
 ADD COLUMN book_requested_by uuid REFERENCES iam.users(id),
 ADD COLUMN book_requested_at timestamptz,
 ADD COLUMN book_reason text NOT NULL DEFAULT '',
 ADD COLUMN book_hash text NOT NULL DEFAULT '',
 ADD COLUMN book_decided_by uuid REFERENCES iam.users(id),
 ADD CONSTRAINT periods_status_check CHECK (status IN ('draft','submitted','open','closed','cancelled')),
 ADD CONSTRAINT periods_approval_check CHECK (
   (status='draft' AND submitted_by IS NULL AND reviewed_by IS NULL AND reviewed_at IS NULL) OR
   (status='submitted' AND submitted_by IS NOT NULL AND reviewed_by IS NULL AND reviewed_at IS NULL) OR
   (status IN ('open','closed','cancelled') AND submitted_by IS NOT NULL AND reviewed_by IS NOT NULL AND reviewed_at IS NOT NULL
      AND reviewed_by<>created_by AND reviewed_by<>last_edited_by AND reviewed_by<>submitted_by)),
 ADD CONSTRAINT period_book_request CHECK (
   (book_requested_by IS NULL AND book_requested_at IS NULL AND book_reason='' AND book_hash='') OR
   (status IN ('open','closed') AND book_requested_by IS NOT NULL AND book_requested_at IS NOT NULL
      AND length(btrim(book_reason)) BETWEEN 10 AND 1000 AND book_hash ~ '^[0-9a-f]{64}$' AND book_decided_by IS NULL)),
 ADD CONSTRAINT period_book_decision CHECK (book_decided_by IS NULL OR status IN ('open','closed','cancelled')),
 ADD CONSTRAINT periods_facility_id_daterange_excl EXCLUDE USING gist
 (facility_id WITH =, daterange(start_date,end_date,'[]') WITH &&) WHERE (status IN ('open','closed'));

ALTER TABLE finance.period_history DROP CONSTRAINT period_history_action_check,
 ADD CONSTRAINT period_history_action_check CHECK (action IN (
 'created','updated','submit','return','approve','cancel',
 'close-request','close-approve','close-return','reopen-request','reopen-approve','reopen-return')),
 ADD CONSTRAINT period_book_reason CHECK (action NOT LIKE '%-%' OR length(btrim(reason)) BETWEEN 10 AND 1000);

CREATE OR REPLACE FUNCTION finance.protect_period() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF ROW(NEW.id,NEW.facility_id,NEW.code,NEW.created_by,NEW.created_at) IS DISTINCT FROM
    ROW(OLD.id,OLD.facility_id,OLD.code,OLD.created_by,OLD.created_at) OR NEW.version<>OLD.version+1 THEN
  RAISE EXCEPTION 'invalid period identity or version' USING ERRCODE='23514';
 END IF;
 IF (OLD.status<>'draft' OR NEW.status='submitted') AND
    ROW(NEW.name,NEW.start_date,NEW.end_date,NEW.last_edited_by) IS DISTINCT FROM
    ROW(OLD.name,OLD.start_date,OLD.end_date,OLD.last_edited_by) THEN
  RAISE EXCEPTION 'submitted period content is immutable' USING ERRCODE='23514';
 END IF;
 IF OLD.status IN ('submitted','open','closed') AND NEW.status<>'draft' AND
    NEW.submitted_by IS DISTINCT FROM OLD.submitted_by THEN
  RAISE EXCEPTION 'submission evidence is immutable' USING ERRCODE='23514';
 END IF;
 IF OLD.status IN ('open','closed') AND
    ROW(NEW.reviewed_by,NEW.reviewed_at) IS DISTINCT FROM ROW(OLD.reviewed_by,OLD.reviewed_at) THEN
  RAISE EXCEPTION 'review evidence is immutable' USING ERRCODE='23514';
 END IF;

 IF OLD.status IN ('open','closed') AND NEW.status IN ('open','closed') THEN
  IF OLD.book_requested_by IS NULL THEN
   IF NEW.book_requested_by IS NULL OR NEW.status<>OLD.status THEN
    RAISE EXCEPTION 'book decision requires request' USING ERRCODE='23514';
   END IF;
  ELSIF NEW.book_requested_by IS NOT NULL OR NEW.book_decided_by IS NULL OR NEW.book_decided_by=OLD.book_requested_by THEN
   RAISE EXCEPTION 'independent book review required' USING ERRCODE='23514';
  END IF;
 ELSIF NOT (OLD.status='draft' AND NEW.status IN ('draft','submitted') OR
            OLD.status='submitted' AND NEW.status IN ('draft','open') OR
            OLD.status='open' AND OLD.book_requested_by IS NULL AND NEW.status='cancelled')
       OR NEW.book_requested_by IS NOT NULL OR NEW.book_decided_by IS DISTINCT FROM OLD.book_decided_by THEN
   RAISE EXCEPTION 'invalid period transition' USING ERRCODE='23514';
 END IF;

 -- Approval and book transitions share one calendar lock per facility.
 IF NEW.status<>OLD.status AND NEW.status IN ('open','closed') THEN
  PERFORM pg_advisory_xact_lock(hashtextextended('finance.calendar:'||NEW.facility_id::text,0));
  IF NEW.status='open' AND EXISTS(SELECT 1 FROM finance.periods WHERE facility_id=NEW.facility_id
       AND status='closed' AND id<>NEW.id AND end_date>=NEW.start_date) THEN
   RAISE EXCEPTION 'a subsequent closed period depends on this opening' USING ERRCODE='23514';
  END IF;
  IF NEW.status='closed' AND (
    NEW.end_date >= (clock_timestamp() AT TIME ZONE 'Asia/Jakarta')::date OR
    EXISTS(SELECT 1 FROM finance.periods WHERE facility_id=NEW.facility_id AND status='open' AND end_date<NEW.start_date) OR
    EXISTS(SELECT 1 FROM finance.journals j WHERE j.facility_id=NEW.facility_id AND j.period_id=NEW.id
      AND j.status NOT IN ('cancelled','withdrawn') AND NOT EXISTS
      (SELECT 1 FROM finance.native_ledger_entries e WHERE e.facility_id=j.facility_id AND e.journal_id=j.id)) OR
    EXISTS(SELECT 1 FROM finance.reversal_proposals p WHERE p.facility_id=NEW.facility_id AND p.period_id=NEW.id
      AND p.status<>'cancelled' AND NOT EXISTS
      (SELECT 1 FROM finance.reversal_proposal_executions x WHERE x.facility_id=p.facility_id AND x.proposal_id=p.id))
   ) THEN RAISE EXCEPTION 'period has pending work' USING ERRCODE='23514'; END IF;
 END IF;
 RETURN NEW;
END; $$;
