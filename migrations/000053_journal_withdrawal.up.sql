-- Reviewable withdrawal of an approved preparation, before any GL posting.
ALTER TABLE finance.journals
 ADD COLUMN withdrawal_requested_by uuid REFERENCES iam.users(id),
 ADD COLUMN withdrawal_requested_at timestamptz,
 ADD COLUMN withdrawal_reason text NOT NULL DEFAULT '',
 ADD COLUMN withdrawal_reviewed_by uuid REFERENCES iam.users(id),
 ADD COLUMN withdrawal_reviewed_at timestamptz,
 ADD COLUMN withdrawal_review_reason text NOT NULL DEFAULT '';
ALTER TABLE finance.journals DROP CONSTRAINT journals_status_check;
ALTER TABLE finance.journals ADD CONSTRAINT journals_status_check CHECK(status IN ('draft','submitted','approved','cancelled','withdraw_pending','withdrawn'));
ALTER TABLE finance.journals DROP CONSTRAINT journals_check1;
ALTER TABLE finance.journals ADD CONSTRAINT journals_review_evidence_check CHECK(
 (status IN ('draft','cancelled') AND submitted_by IS NULL AND reviewed_by IS NULL AND reviewed_at IS NULL) OR
 (status='submitted' AND submitted_by IS NOT NULL AND reviewed_by IS NULL AND reviewed_at IS NULL) OR
 (status IN ('approved','withdraw_pending','withdrawn') AND submitted_by IS NOT NULL AND reviewed_by IS NOT NULL AND reviewed_at IS NOT NULL AND reviewed_by<>created_by AND reviewed_by<>last_edited_by AND reviewed_by<>submitted_by)
);
ALTER TABLE finance.journals ADD CONSTRAINT journals_withdrawal_evidence_check CHECK(
 (status NOT IN ('withdraw_pending','withdrawn') AND withdrawal_requested_by IS NULL AND withdrawal_requested_at IS NULL AND withdrawal_reason='' AND withdrawal_reviewed_by IS NULL AND withdrawal_reviewed_at IS NULL AND withdrawal_review_reason='') OR
 (status='withdraw_pending' AND withdrawal_requested_by IS NOT NULL AND withdrawal_requested_at IS NOT NULL AND length(btrim(withdrawal_reason)) BETWEEN 10 AND 1000 AND withdrawal_reviewed_by IS NULL AND withdrawal_reviewed_at IS NULL AND withdrawal_review_reason='') OR
 (status='withdrawn' AND withdrawal_requested_by IS NOT NULL AND withdrawal_requested_at IS NOT NULL AND length(btrim(withdrawal_reason)) BETWEEN 10 AND 1000 AND withdrawal_reviewed_by IS NOT NULL AND withdrawal_reviewed_at IS NOT NULL AND withdrawal_reviewed_by<>withdrawal_requested_by AND length(btrim(withdrawal_review_reason)) BETWEEN 10 AND 1000)
);
DROP INDEX finance.finance_journal_live_source;
CREATE UNIQUE INDEX finance_journal_live_source ON finance.journals(facility_id,source_kind,source_id) WHERE status NOT IN ('cancelled','withdrawn');
ALTER TABLE finance.journal_history DROP CONSTRAINT journal_history_action_check;
ALTER TABLE finance.journal_history ADD CONSTRAINT journal_history_action_check CHECK(action IN ('created','updated','submit','return','approve','cancel','withdraw_request','withdraw_approve','withdraw_reject'));
ALTER TABLE finance.journal_history DROP CONSTRAINT journal_history_check;
ALTER TABLE finance.journal_history ADD CONSTRAINT journal_history_reason_check CHECK(action NOT IN ('return','cancel','withdraw_request','withdraw_approve','withdraw_reject') OR length(btrim(reason)) BETWEEN 10 AND 1000);

CREATE OR REPLACE FUNCTION finance.protect_journal() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE period_row finance.periods%ROWTYPE;
BEGIN
 IF ROW(NEW.id,NEW.facility_id,NEW.source_kind,NEW.source_id,NEW.period_id,NEW.source_recorded_at,NEW.source_occurred_at,NEW.source_snapshot,NEW.period_snapshot,NEW.lines,NEW.currency,NEW.total_dr,NEW.total_cr,NEW.created_by,NEW.created_at)
  IS DISTINCT FROM ROW(OLD.id,OLD.facility_id,OLD.source_kind,OLD.source_id,OLD.period_id,OLD.source_recorded_at,OLD.source_occurred_at,OLD.source_snapshot,OLD.period_snapshot,OLD.lines,OLD.currency,OLD.total_dr,OLD.total_cr,OLD.created_by,OLD.created_at) THEN RAISE EXCEPTION 'journal source immutable' USING ERRCODE='23514'; END IF;
 IF NEW.version<>OLD.version+1 OR NOT (OLD.status='draft' AND NEW.status IN ('draft','submitted','cancelled') OR OLD.status='submitted' AND NEW.status IN ('draft','approved') OR OLD.status='approved' AND NEW.status='withdraw_pending' OR OLD.status='withdraw_pending' AND NEW.status IN ('approved','withdrawn')) THEN RAISE EXCEPTION 'invalid journal transition' USING ERRCODE='23514'; END IF;
 IF NEW.accounting_date IS DISTINCT FROM OLD.accounting_date THEN
  SELECT * INTO period_row FROM finance.periods WHERE facility_id=NEW.facility_id AND id=NEW.period_id FOR UPDATE;
  IF NOT FOUND OR period_row.status<>'open' OR NEW.accounting_date<period_row.start_date OR NEW.accounting_date>period_row.end_date THEN RAISE EXCEPTION 'journal period invalid' USING ERRCODE='23514'; END IF;
 END IF;
 IF OLD.status<>'draft' AND ROW(NEW.accounting_date,NEW.reason,NEW.evidence_ref,NEW.last_edited_by) IS DISTINCT FROM ROW(OLD.accounting_date,OLD.reason,OLD.evidence_ref,OLD.last_edited_by) THEN RAISE EXCEPTION 'submitted journal content immutable' USING ERRCODE='23514'; END IF;
 IF OLD.status='draft' AND NEW.status IN ('submitted','cancelled') AND ROW(NEW.accounting_date,NEW.reason,NEW.evidence_ref,NEW.last_edited_by) IS DISTINCT FROM ROW(OLD.accounting_date,OLD.reason,OLD.evidence_ref,OLD.last_edited_by) THEN RAISE EXCEPTION 'journal action cannot change content' USING ERRCODE='23514'; END IF;
 IF OLD.status='submitted' AND NEW.status='approved' AND NEW.submitted_by IS DISTINCT FROM OLD.submitted_by THEN RAISE EXCEPTION 'submission immutable' USING ERRCODE='23514'; END IF;
 IF OLD.status IN ('approved','withdraw_pending') AND ROW(NEW.submitted_by,NEW.reviewed_by,NEW.reviewed_at) IS DISTINCT FROM ROW(OLD.submitted_by,OLD.reviewed_by,OLD.reviewed_at) THEN RAISE EXCEPTION 'original approval immutable' USING ERRCODE='23514'; END IF;
 IF OLD.status='withdraw_pending' AND NEW.status='withdrawn' AND ROW(NEW.withdrawal_requested_by,NEW.withdrawal_requested_at,NEW.withdrawal_reason) IS DISTINCT FROM ROW(OLD.withdrawal_requested_by,OLD.withdrawal_requested_at,OLD.withdrawal_reason) THEN RAISE EXCEPTION 'withdrawal request immutable' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END; $$;

CREATE OR REPLACE FUNCTION finance.guard_journal_period_cancel() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF OLD.status='open' AND NEW.status='cancelled' AND EXISTS(SELECT 1 FROM finance.journals WHERE facility_id=OLD.facility_id AND period_id=OLD.id AND status NOT IN ('cancelled','withdrawn')) THEN RAISE EXCEPTION 'period has journal' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END; $$;
