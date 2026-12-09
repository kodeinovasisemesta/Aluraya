ALTER TABLE frontdesk.episodes DROP CONSTRAINT episodes_clinical_outcome_check;
ALTER TABLE frontdesk.episodes ADD CONSTRAINT episodes_clinical_outcome_check CHECK(clinical_outcome IN('pending','discharged','referred','deceased','admitted'));
ALTER TABLE frontdesk.episode_clinical_receipts DROP CONSTRAINT episode_clinical_receipts_kind_check;
ALTER TABLE frontdesk.episode_clinical_receipts ADD CONSTRAINT episode_clinical_receipts_kind_check CHECK(kind IN('triage','discharged','referred','deceased','admitted'));
ALTER TABLE frontdesk.episodes ADD CONSTRAINT emergency_admitted_source CHECK(clinical_outcome<>'admitted' OR kind='emergency' AND destination_ref ~ '^[a-f0-9-]{36}$');
CREATE FUNCTION frontdesk.validate_admitted_disposition() RETURNS trigger LANGUAGE plpgsql AS $$BEGIN
 IF NEW.clinical_outcome='admitted' AND OLD.clinical_outcome='pending' AND NOT EXISTS(SELECT 1 FROM frontdesk.episodes child WHERE child.facility_id=NEW.facility_id AND child.id::text=NEW.destination_ref AND child.kind='inpatient' AND child.status='active' AND child.parent_encounter_id=NEW.id AND child.registered_at<=NEW.outcome_at) THEN RAISE EXCEPTION 'admitted disposition requires active linked inpatient child' USING ERRCODE='23514';END IF;
 RETURN NEW;
END;$$;
CREATE TRIGGER episode_admitted_source_guard BEFORE UPDATE ON frontdesk.episodes FOR EACH ROW EXECUTE FUNCTION frontdesk.validate_admitted_disposition();
GRANT EXECUTE ON FUNCTION frontdesk.validate_admitted_disposition() TO aluraya_runtime;
