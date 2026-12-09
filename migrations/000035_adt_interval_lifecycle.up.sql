-- Preserve the original hold interval while allowing the explicit ADT lifecycle.
-- The original migration remains immutable; these guards match the owner API.
CREATE FUNCTION frontdesk.validate_adt_interval_lifecycle()RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_TABLE_NAME='adt_beds' THEN
  IF NEW.last_state_at<OLD.last_state_at THEN RAISE EXCEPTION 'bed state chronology invalid' USING ERRCODE='23514';END IF;
  IF NEW.state='ready' THEN
   IF OLD.state='ready' OR NEW.last_state_actor=OLD.last_state_actor OR NEW.ready_at IS DISTINCT FROM NEW.last_state_at THEN RAISE EXCEPTION 'bed ready requires independent current inspection' USING ERRCODE='23514';END IF;
  ELSIF NEW.ready_at IS DISTINCT FROM OLD.ready_at THEN RAISE EXCEPTION 'prior readiness evidence immutable' USING ERRCODE='23514';END IF;
 ELSE
  IF OLD.status='reserved' THEN
   IF NEW.status='reserved' THEN
    IF NEW.claim_end_at IS DISTINCT FROM OLD.claim_end_at THEN RAISE EXCEPTION 'reserved deadline immutable' USING ERRCODE='23514';END IF;
   ELSIF NEW.status='occupied' THEN
    IF NEW.occupied_at IS NULL OR NEW.occupied_at<OLD.claim_start_at OR NEW.occupied_at>=OLD.claim_end_at OR NEW.claim_end_at IS NOT NULL THEN RAISE EXCEPTION 'occupancy must consume valid original hold interval' USING ERRCODE='23514';END IF;
   ELSIF NEW.status='cancelled' THEN
    IF NEW.claim_end_at IS NULL OR NEW.claim_end_at>OLD.claim_end_at OR NEW.claim_end_at<OLD.claim_start_at THEN RAISE EXCEPTION 'cancel cannot extend original reservation' USING ERRCODE='23514';END IF;
   ELSIF NEW.status='expired' THEN
    IF NEW.claim_end_at IS DISTINCT FROM OLD.claim_end_at THEN RAISE EXCEPTION 'expiry preserves original deadline' USING ERRCODE='23514';END IF;
   ELSE RAISE EXCEPTION 'reservation lifecycle invalid' USING ERRCODE='23514';
   END IF;
  ELSIF OLD.status='occupied' AND NEW.status NOT IN('occupied','closed') THEN RAISE EXCEPTION 'occupied stay lifecycle invalid' USING ERRCODE='23514';
  END IF;
 END IF;
 RETURN NEW;
END;$$;
CREATE TRIGGER adt_bed_inspection_guard BEFORE UPDATE ON frontdesk.adt_beds FOR EACH ROW EXECUTE FUNCTION frontdesk.validate_adt_interval_lifecycle();
CREATE TRIGGER adt_allocation_interval_guard BEFORE UPDATE ON frontdesk.adt_allocations FOR EACH ROW EXECUTE FUNCTION frontdesk.validate_adt_interval_lifecycle();
GRANT EXECUTE ON FUNCTION frontdesk.validate_adt_interval_lifecycle()TO aluraya_runtime;
