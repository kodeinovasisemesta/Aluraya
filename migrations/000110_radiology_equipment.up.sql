-- Keep the original accession and history when a device has to be replaced.
ALTER TABLE diagnostics.studies ADD COLUMN equipment_id uuid,
 ADD FOREIGN KEY(equipment_id,facility_id) REFERENCES supply.equipment(id,facility_id);
CREATE INDEX radiology_device_slots ON diagnostics.studies(facility_id,equipment_id,starts_at,ends_at)
 WHERE equipment_id IS NOT NULL;

CREATE VIEW diagnostics.equipment_bookings AS
 SELECT s.equipment_id,s.facility_id,s.case_id,s.starts_at,s.ends_at
 FROM diagnostics.studies s JOIN diagnostics.cases c ON c.id=s.case_id AND c.facility_id=s.facility_id
 WHERE s.equipment_id IS NOT NULL AND c.status<>'cancelled';
GRANT SELECT ON diagnostics.equipment_bookings TO aluraya_runtime;

-- The next migration binds this hook to the front desk reservation calendar.
CREATE FUNCTION diagnostics.frontdesk_equipment_conflict(
 fac uuid,equipment uuid,at_start timestamptz,at_end timestamptz)
 RETURNS boolean LANGUAGE sql STABLE AS $$ SELECT false $$;
REVOKE ALL ON FUNCTION diagnostics.frontdesk_equipment_conflict(uuid,uuid,timestamptz,timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION diagnostics.frontdesk_equipment_conflict(uuid,uuid,timestamptz,timestamptz) TO aluraya_runtime;

-- Empty string means available. The same decision is used by the option
-- list, case detail, schedule write and accession scan. A site with any
-- radiology equipment must select a real device even when all are offline.
CREATE FUNCTION diagnostics.equipment_issue(
 fac uuid,equip uuid,method text,at_start timestamptz,at_end timestamptz,study_case uuid)
 RETURNS text LANGUAGE plpgsql STABLE SET search_path=pg_catalog,pg_temp AS $$
BEGIN
 IF at_start>=at_end OR at_end-at_start>interval '24 hours' OR NOT isfinite(at_start) OR NOT isfinite(at_end) THEN
   RETURN 'interval';
 END IF;
 IF equip IS NULL THEN
   IF EXISTS (SELECT FROM supply.equipment_register r WHERE r.facility_id=fac AND r.modality<>'') THEN
     RETURN 'required';
   END IF;
   IF EXISTS (SELECT FROM diagnostics.studies s JOIN diagnostics.cases c ON c.facility_id=s.facility_id AND c.id=s.case_id
      WHERE s.facility_id=fac AND s.case_id IS DISTINCT FROM study_case AND c.status<>'cancelled'
        AND lower(btrim(s.modality))=lower(btrim(method)) AND s.starts_at<at_end AND s.ends_at>at_start) THEN
     RETURN 'booked';
   END IF;
   RETURN '';
 END IF;
 IF NOT EXISTS (SELECT FROM supply.equipment_register r
      WHERE r.facility_id=fac AND r.id=equip AND r.modality<>'' AND r.modality=method)
    OR supply.equipment_available(fac,equip,at_start,at_end) IS NOT TRUE THEN
   RETURN 'unavailable';
 END IF;
 IF EXISTS (SELECT FROM diagnostics.equipment_bookings s WHERE s.facility_id=fac AND s.equipment_id=equip
     AND s.case_id IS DISTINCT FROM study_case AND s.starts_at<at_end AND s.ends_at>at_start)
   OR diagnostics.frontdesk_equipment_conflict(fac,equip,at_start,at_end) THEN
   RETURN 'booked';
 END IF;
 RETURN '';
END $$;
REVOKE ALL ON FUNCTION diagnostics.equipment_issue(uuid,uuid,text,timestamptz,timestamptz,uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION diagnostics.equipment_issue(uuid,uuid,text,timestamptz,timestamptz,uuid) TO aluraya_runtime;

CREATE OR REPLACE FUNCTION diagnostics.protect_study() RETURNS trigger LANGUAGE plpgsql
 SET search_path=pg_catalog,pg_temp AS $$
BEGIN
 IF TG_OP='UPDATE' THEN
   IF NEW.version<>OLD.version+1 OR (NEW.id,NEW.facility_id,NEW.case_id,NEW.created_by) IS DISTINCT FROM
      (OLD.id,OLD.facility_id,OLD.case_id,OLD.created_by) THEN
     RAISE EXCEPTION 'study source immutable' USING ERRCODE='23514';
   END IF;
   IF (NEW.equipment_id,NEW.modality,NEW.starts_at,NEW.ends_at) IS NOT DISTINCT FROM
      (OLD.equipment_id,OLD.modality,OLD.starts_at,OLD.ends_at) THEN
     RETURN NEW;
   END IF;
   IF OLD.status<>'scheduled' OR OLD.study_instance_uid<>'' OR OLD.archive_code<>'' THEN
     RAISE EXCEPTION 'referenced study immutable' USING ERRCODE='23514';
   END IF;
 END IF;
 IF current_setting('transaction_isolation')<>'read committed' THEN
   RAISE EXCEPTION 'current equipment status required' USING ERRCODE='23514';
 END IF;
 PERFORM pg_advisory_xact_lock(hashtextextended('supply:'||NEW.facility_id::text,0));
 IF NEW.status<>'scheduled' OR NEW.study_instance_uid<>'' OR NEW.archive_code<>'' OR btrim(NEW.modality)=''
    OR NOT EXISTS (SELECT FROM diagnostics.cases c WHERE c.id=NEW.case_id AND c.facility_id=NEW.facility_id
       AND c.kind='radiology' AND c.status='accepted' AND NOT c.blocked)
    OR diagnostics.equipment_issue(NEW.facility_id,NEW.equipment_id,NEW.modality,NEW.starts_at,NEW.ends_at,NEW.case_id)<>'' THEN
   RAISE EXCEPTION 'unavailable radiology slot' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER diagnostics_study_insert_guard BEFORE INSERT ON diagnostics.studies
 FOR EACH ROW EXECUTE FUNCTION diagnostics.protect_study();

CREATE FUNCTION diagnostics.check_study_start() RETURNS trigger LANGUAGE plpgsql
 SET search_path=pg_catalog,pg_temp AS $$
DECLARE s diagnostics.studies%ROWTYPE;
BEGIN
 IF current_setting('transaction_isolation')<>'read committed' THEN
   RAISE EXCEPTION 'current equipment status required' USING ERRCODE='23514';
 END IF;
 PERFORM pg_advisory_xact_lock(hashtextextended('supply:'||NEW.facility_id::text,0));
 SELECT * INTO s FROM diagnostics.studies WHERE case_id=NEW.id AND facility_id=NEW.facility_id;
 IF NOT FOUND OR (s.equipment_id IS NOT NULL AND (NEW.started_at IS NULL
   OR NEW.started_at<s.starts_at OR NEW.started_at>=s.ends_at))
   OR diagnostics.equipment_issue(s.facility_id,s.equipment_id,s.modality,s.starts_at,s.ends_at,s.case_id)<>'' THEN
   RAISE EXCEPTION 'unavailable device at accession scan' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION diagnostics.check_study_start() FROM PUBLIC;
CREATE TRIGGER diagnostics_study_start_guard BEFORE UPDATE ON diagnostics.cases
 FOR EACH ROW WHEN (OLD.status='accepted' AND NEW.status='started' AND NEW.kind='radiology')
 EXECUTE FUNCTION diagnostics.check_study_start();
