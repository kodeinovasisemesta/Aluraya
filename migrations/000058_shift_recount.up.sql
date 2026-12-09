-- Allow independent return for recount while the cash shift remains frozen.
ALTER TABLE revenue.billing_shifts DROP CONSTRAINT billing_shifts_status_check;
ALTER TABLE revenue.billing_shifts ADD CONSTRAINT billing_shifts_status_check
    CHECK (status IN ('open', 'closing', 'recount_pending', 'closed'));
DROP INDEX revenue.billing_one_live_shift;
CREATE UNIQUE INDEX billing_one_live_shift ON revenue.billing_shifts(facility_id, opened_by)
    WHERE status IN ('open', 'closing', 'recount_pending');

-- Isolate the shift lifecycle guard; other billing tables retain their guard.
CREATE FUNCTION revenue.protect_cash_shift_recount() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF NEW.id <> OLD.id OR NEW.facility_id <> OLD.facility_id OR NEW.version <> OLD.version + 1 OR
     (to_jsonb(NEW)-ARRAY['status','version','expected_cash','counted_cash','difference','submitted_at','closed_by','closed_at','reason','evidence_ref']) IS DISTINCT FROM
     (to_jsonb(OLD)-ARRAY['status','version','expected_cash','counted_cash','difference','submitted_at','closed_by','closed_at','reason','evidence_ref']) THEN
    RAISE EXCEPTION 'cash shift identity, version or source immutable' USING ERRCODE='23514';
  END IF;
  IF NOT ((OLD.status='open' AND NEW.status='closing') OR
          (OLD.status='closing' AND NEW.status IN ('recount_pending','closed')) OR
          (OLD.status='recount_pending' AND NEW.status='closing')) THEN
    RAISE EXCEPTION 'cash shift invalid lifecycle' USING ERRCODE='23514';
  END IF;
  IF OLD.status='closing' AND
     (NEW.expected_cash IS DISTINCT FROM OLD.expected_cash OR NEW.counted_cash IS DISTINCT FROM OLD.counted_cash OR
      NEW.difference IS DISTINCT FROM OLD.difference OR NEW.submitted_at IS DISTINCT FROM OLD.submitted_at) THEN
    RAISE EXCEPTION 'submitted closing snapshot immutable' USING ERRCODE='23514';
  END IF;
  IF OLD.status='recount_pending' AND NEW.expected_cash IS DISTINCT FROM OLD.expected_cash THEN
    RAISE EXCEPTION 'expected cash frozen during recount' USING ERRCODE='23514';
  END IF;
  IF NEW.status <> 'closed' AND (NEW.closed_by IS DISTINCT FROM OLD.closed_by OR NEW.closed_at IS DISTINCT FROM OLD.closed_at) THEN
    RAISE EXCEPTION 'cash shift closing evidence immutable' USING ERRCODE='23514';
  END IF;
  RETURN NEW;
END $$;
DROP TRIGGER billing_shift_guard ON revenue.billing_shifts;
CREATE TRIGGER billing_shift_guard BEFORE UPDATE ON revenue.billing_shifts
    FOR EACH ROW EXECUTE FUNCTION revenue.protect_cash_shift_recount();
