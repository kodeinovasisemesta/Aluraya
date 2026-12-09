-- Shared trigger records have different layouts. Resolve a table-specific field
-- only inside its own PL/pgSQL branch, not in a combined boolean expression.
CREATE OR REPLACE FUNCTION care.mar_evidence_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE e care.mar_events;s care.mar_schedules;
BEGIN
 IF TG_TABLE_NAME='mar_verifications' THEN
  SELECT * INTO STRICT s FROM care.mar_schedules WHERE id=NEW.schedule_id AND facility_id=NEW.facility_id;
  IF s.status NOT IN('pending','held') OR NEW.schedule_version<>s.version THEN RAISE EXCEPTION 'verification source is stale or terminal' USING ERRCODE='23514'; END IF;
 ELSIF TG_TABLE_NAME='mar_addenda' THEN
  SELECT * INTO STRICT e FROM care.mar_events WHERE id=NEW.event_id AND facility_id=NEW.facility_id;
  IF NEW.original_hash<>e.sha256 THEN RAISE EXCEPTION 'addendum hash differs from original' USING ERRCODE='23514'; END IF;
 ELSIF TG_TABLE_NAME='mar_stock_reconciliations' THEN
  SELECT * INTO STRICT e FROM care.mar_events WHERE id=NEW.event_id AND facility_id=NEW.facility_id;
  IF e.kind<>'emergency' OR e.stock_kind<>'unreconciled' OR e.movement_id IS NOT NULL THEN RAISE EXCEPTION 'stock reconciliation source differs' USING ERRCODE='23514'; END IF;
 ELSE
  RAISE EXCEPTION 'unsupported eMAR evidence table' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
