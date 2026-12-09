ALTER TABLE frontdesk.encounters ALTER COLUMN booking_id DROP NOT NULL, ALTER COLUMN schedule_id DROP NOT NULL;
ALTER TABLE frontdesk.encounters ADD COLUMN encounter_kind text NOT NULL DEFAULT 'outpatient' CHECK(encounter_kind IN('outpatient','emergency','inpatient'));
ALTER TABLE frontdesk.encounters ADD CONSTRAINT encounter_source_kind CHECK((encounter_kind='outpatient' AND booking_id IS NOT NULL AND schedule_id IS NOT NULL) OR (encounter_kind IN('emergency','inpatient') AND booking_id IS NULL AND schedule_id IS NULL));

CREATE TABLE frontdesk.episodes(
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,kind text NOT NULL CHECK(kind IN('emergency','inpatient')),parent_encounter_id uuid,
 original_patient_id uuid NOT NULL,canonical_patient_id uuid NOT NULL,patient_snapshot jsonb NOT NULL,
 unit_id uuid NOT NULL,service_class_id uuid,doctor_staff_id uuid NOT NULL,doctor_user_id uuid NOT NULL,action_code text NOT NULL,doctor_snapshot jsonb NOT NULL,
 status text NOT NULL CHECK(status IN('waiting','active','exited','cancelled')),clinical_outcome text NOT NULL DEFAULT 'pending' CHECK(clinical_outcome IN('pending','discharged','referred','deceased')),
 outcome_document_id uuid,outcome_at timestamptz,destination_ref text NOT NULL DEFAULT '',physical_exited_at timestamptz,
 administrative_status text NOT NULL CHECK(administrative_status IN('registered','completed','cancelled')),location_effective_at timestamptz NOT NULL,
 version bigint NOT NULL CHECK(version>0),registered_at timestamptz NOT NULL,created_by uuid NOT NULL REFERENCES iam.users(id),updated_by uuid NOT NULL REFERENCES iam.users(id),created_at timestamptz NOT NULL,updated_at timestamptz NOT NULL,
 UNIQUE(id,facility_id),FOREIGN KEY(id,facility_id) REFERENCES frontdesk.encounters(id,facility_id),FOREIGN KEY(parent_encounter_id,facility_id) REFERENCES frontdesk.encounters(id,facility_id),
 FOREIGN KEY(original_patient_id,facility_id) REFERENCES mpi.patients(id,facility_id),FOREIGN KEY(canonical_patient_id,facility_id) REFERENCES mpi.patients(id,facility_id),FOREIGN KEY(outcome_document_id,facility_id) REFERENCES emr.documents(id,facility_id),
 CHECK((clinical_outcome='pending' AND outcome_at IS NULL AND outcome_document_id IS NULL) OR (clinical_outcome<>'pending' AND outcome_at IS NOT NULL AND outcome_document_id IS NOT NULL)),CHECK(clinical_outcome<>'referred' OR length(btrim(destination_ref))>=8),
 CHECK(outcome_at IS NULL OR outcome_at>=registered_at),CHECK(physical_exited_at IS NULL OR outcome_at IS NOT NULL AND physical_exited_at>=outcome_at),
 CHECK((status='exited')=(physical_exited_at IS NOT NULL)),CHECK(status<>'waiting' OR kind='inpatient'),CHECK(location_effective_at>=registered_at),
 CHECK(administrative_status<>'completed' OR status='exited'),CHECK((status='cancelled')=(administrative_status='cancelled'))
);
CREATE UNIQUE INDEX episode_one_current_inpatient ON frontdesk.episodes(facility_id,canonical_patient_id) WHERE kind='inpatient' AND status IN('waiting','active');
CREATE INDEX episode_worklist ON frontdesk.episodes(facility_id,kind,status,registered_at DESC,id);
CREATE INDEX episode_doctor_worklist ON frontdesk.episodes(facility_id,doctor_user_id,registered_at DESC,id);
CREATE TABLE frontdesk.episode_history(
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,episode_id uuid NOT NULL,version bigint NOT NULL,snapshot jsonb NOT NULL,action text NOT NULL,reason text NOT NULL,evidence_ref text NOT NULL,actor_id uuid NOT NULL REFERENCES iam.users(id),occurred_at timestamptz NOT NULL,
 UNIQUE(episode_id,version),FOREIGN KEY(episode_id,facility_id) REFERENCES frontdesk.episodes(id,facility_id)
);
CREATE TABLE frontdesk.episode_clinical_receipts(
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,episode_id uuid NOT NULL,kind text NOT NULL CHECK(kind IN('triage','discharged','referred','deceased')),reference jsonb NOT NULL,actor_id uuid NOT NULL REFERENCES iam.users(id),created_at timestamptz NOT NULL,
 FOREIGN KEY(episode_id,facility_id) REFERENCES frontdesk.episodes(id,facility_id),
 CHECK(jsonb_typeof(reference)='object' AND (reference->>'status') IS NOT DISTINCT FROM 'final' AND COALESCE(reference->>'sha256','') ~ '^[a-f0-9]{64}$' AND COALESCE(reference->>'document_id','') ~ '^[a-f0-9-]{36}$')
);
CREATE UNIQUE INDEX episode_clinical_document_once ON frontdesk.episode_clinical_receipts(episode_id,kind,(reference->>'document_id'));
CREATE TABLE frontdesk.episode_requests(
 facility_id uuid NOT NULL,actor_id uuid NOT NULL REFERENCES iam.users(id),operation text NOT NULL,request_key text NOT NULL,payload_hash text NOT NULL,result jsonb NOT NULL,http_status integer NOT NULL,created_at timestamptz NOT NULL,
 PRIMARY KEY(facility_id,actor_id,operation,request_key)
);
CREATE FUNCTION frontdesk.protect_episode() RETURNS trigger LANGUAGE plpgsql AS $$BEGIN
 IF NEW.id<>OLD.id OR NEW.facility_id<>OLD.facility_id OR NEW.kind<>OLD.kind OR NEW.parent_encounter_id IS DISTINCT FROM OLD.parent_encounter_id OR NEW.original_patient_id<>OLD.original_patient_id OR NEW.canonical_patient_id<>OLD.canonical_patient_id OR NEW.patient_snapshot<>OLD.patient_snapshot OR NEW.registered_at<>OLD.registered_at OR NEW.created_by<>OLD.created_by OR NEW.created_at<>OLD.created_at OR NEW.version<>OLD.version+1 THEN RAISE EXCEPTION 'episode identity/source immutable' USING ERRCODE='23514';END IF;
 IF NOT((OLD.status='waiting' AND NEW.status IN('waiting','active','exited','cancelled')) OR (OLD.status='active' AND NEW.status IN('active','exited')) OR (OLD.status IN('exited','cancelled') AND NEW.status=OLD.status)) THEN RAISE EXCEPTION 'episode lifecycle invalid' USING ERRCODE='23514';END IF;
 IF OLD.status IN('exited','cancelled') AND (to_jsonb(NEW)-ARRAY['version','administrative_status','updated_by','updated_at']) IS DISTINCT FROM (to_jsonb(OLD)-ARRAY['version','administrative_status','updated_by','updated_at']) THEN RAISE EXCEPTION 'terminal episode facts immutable' USING ERRCODE='23514';END IF;
 IF OLD.clinical_outcome<>'pending' AND (NEW.clinical_outcome<>OLD.clinical_outcome OR NEW.outcome_document_id IS DISTINCT FROM OLD.outcome_document_id OR NEW.outcome_at IS DISTINCT FROM OLD.outcome_at OR NEW.destination_ref<>OLD.destination_ref) THEN RAISE EXCEPTION 'clinical outcome source immutable' USING ERRCODE='23514';END IF;
 RETURN NEW;END;$$;
CREATE TRIGGER episode_identity_guard BEFORE UPDATE ON frontdesk.episodes FOR EACH ROW EXECUTE FUNCTION frontdesk.protect_episode();
GRANT SELECT,INSERT,UPDATE ON frontdesk.episodes TO aluraya_runtime;
GRANT SELECT,INSERT ON frontdesk.episode_history,frontdesk.episode_clinical_receipts,frontdesk.episode_requests TO aluraya_runtime;
REVOKE DELETE,TRUNCATE ON frontdesk.episodes FROM aluraya_runtime;
REVOKE UPDATE,DELETE,TRUNCATE ON frontdesk.episode_history,frontdesk.episode_clinical_receipts,frontdesk.episode_requests FROM aluraya_runtime;
GRANT EXECUTE ON FUNCTION frontdesk.protect_episode() TO aluraya_runtime;
