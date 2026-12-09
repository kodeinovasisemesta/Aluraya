-- Extend the existing cutoff guard to active bank accounts without changing stored data.
CREATE OR REPLACE FUNCTION finance.guard_cash_bank_cutoff() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE cb finance.cash_bank_accounts%ROWTYPE;
BEGIN
 SELECT * INTO cb FROM finance.cash_bank_accounts WHERE id=NEW.account_id AND facility_id=NEW.facility_id FOR SHARE;
 IF NOT FOUND OR cb.kind NOT IN ('cash','bank') OR cb.status<>'active' OR to_char(NEW.cutoff_at AT TIME ZONE INTERVAL '07:00','YYYY-MM-DD') <> cb.opening_date THEN
  RAISE EXCEPTION 'active cash or bank and matching opening date in WIB required' USING ERRCODE='23514';
 END IF;
 IF TG_OP='INSERT' THEN
  IF NEW.status<>'draft' OR NEW.version<>1 OR NEW.created_by<>NEW.last_edited_by THEN RAISE EXCEPTION 'expected cutoff draft' USING ERRCODE='23514'; END IF;
  RETURN NEW;
 END IF;
 IF ROW(NEW.id,NEW.facility_id,NEW.account_id,NEW.created_by,NEW.created_at) IS DISTINCT FROM ROW(OLD.id,OLD.facility_id,OLD.account_id,OLD.created_by,OLD.created_at) OR NEW.version<>OLD.version+1 OR NOT (OLD.status='draft' AND NEW.status IN ('draft','submitted','cancelled') OR OLD.status='submitted' AND NEW.status IN ('draft','approved')) THEN RAISE EXCEPTION 'invalid cutoff transition' USING ERRCODE='23514'; END IF;
 IF (OLD.status<>'draft' OR NEW.status<>'draft') AND ROW(NEW.cutoff_at,NEW.evidence_ref,NEW.last_edited_by) IS DISTINCT FROM ROW(OLD.cutoff_at,OLD.evidence_ref,OLD.last_edited_by) THEN RAISE EXCEPTION 'cutoff content immutable after submission' USING ERRCODE='23514'; END IF;
 IF OLD.status='submitted' AND NEW.status='approved' AND NEW.submitted_by IS DISTINCT FROM OLD.submitted_by THEN RAISE EXCEPTION 'submission immutable' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
