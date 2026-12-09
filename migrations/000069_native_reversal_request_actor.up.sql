-- Preserve the actor provenance of every reversal request. No data mutation.
CREATE OR REPLACE FUNCTION finance.validate_native_reversal_request() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NOT EXISTS (SELECT 1 FROM finance.native_ledger_reversals x
   WHERE x.id=NEW.reversal_id AND x.facility_id=NEW.facility_id
     AND x.original_entry_id=NEW.original_entry_id AND x.actor_id=NEW.actor_id) THEN
  RAISE EXCEPTION 'native reversal request must match reversal and actor' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END; $$;
