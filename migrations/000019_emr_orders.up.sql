CREATE TABLE emr.orders (
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,encounter_id uuid NOT NULL,original_patient_id uuid NOT NULL,canonical_patient_id uuid NOT NULL,
 patient_snapshot jsonb NOT NULL CHECK(jsonb_typeof(patient_snapshot)='object'),doctor_snapshot jsonb NOT NULL CHECK(jsonb_typeof(doctor_snapshot)='object'),
 kind text NOT NULL CHECK(kind IN ('procedure','consultation','lab','radiology','prescription')),code text NOT NULL,priority text NOT NULL CHECK(priority IN ('routine','urgent')),
 instructions text NOT NULL CHECK(length(instructions) BETWEEN 1 AND 4000),quantity numeric(20,4) NOT NULL CHECK(quantity>0 AND quantity<='9999999999999999.9999'::numeric),requested_at timestamptz NOT NULL,
 consent_id uuid,prescription jsonb,source_snapshot jsonb NOT NULL CHECK(jsonb_typeof(source_snapshot)='object'),allergy_snapshot jsonb NOT NULL DEFAULT '{}'::jsonb CHECK(jsonb_typeof(allergy_snapshot)='object'),
 status text NOT NULL CHECK(status IN ('draft','submitted','cancelled')),version bigint NOT NULL CHECK(version>0),created_by uuid NOT NULL REFERENCES iam.users(id),updated_by uuid NOT NULL REFERENCES iam.users(id),submitted_at timestamptz,cancelled_at timestamptz,cancel_reason text NOT NULL DEFAULT '',created_at timestamptz NOT NULL,updated_at timestamptz NOT NULL,
 UNIQUE(id,facility_id),FOREIGN KEY(encounter_id,facility_id) REFERENCES frontdesk.encounters(id,facility_id),
 CHECK((kind='prescription' AND jsonb_typeof(prescription) IS NOT DISTINCT FROM 'object') OR (kind<>'prescription' AND prescription IS NULL)),
 CHECK(status<>'submitted' OR submitted_at IS NOT NULL),CHECK(status<>'cancelled' OR (cancelled_at IS NOT NULL AND length(cancel_reason) BETWEEN 10 AND 1000))
);
CREATE INDEX emr_order_context ON emr.orders(facility_id,encounter_id,created_at,id);
CREATE TABLE emr.order_history (
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,order_id uuid NOT NULL,version bigint NOT NULL,snapshot jsonb NOT NULL,action text NOT NULL,actor_id uuid NOT NULL REFERENCES iam.users(id),occurred_at timestamptz NOT NULL,
 UNIQUE(order_id,version),FOREIGN KEY(order_id,facility_id) REFERENCES emr.orders(id,facility_id)
);
CREATE TABLE emr.order_tasks (
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,encounter_id uuid NOT NULL,order_id uuid NOT NULL,kind text NOT NULL CHECK(kind IN ('procedure','consultation','lab','radiology','prescription')),
 status text NOT NULL CHECK(status IN ('pending','accepted','started','completed','cancelled')),source_domain text NOT NULL DEFAULT '',source_key text NOT NULL DEFAULT '',source_revision bigint NOT NULL DEFAULT 0 CHECK(source_revision>=0),version bigint NOT NULL CHECK(version>0),created_at timestamptz NOT NULL,updated_at timestamptz NOT NULL,
 UNIQUE(id,facility_id),UNIQUE(order_id),FOREIGN KEY(order_id,facility_id) REFERENCES emr.orders(id,facility_id),FOREIGN KEY(encounter_id,facility_id) REFERENCES frontdesk.encounters(id,facility_id),
 CHECK(status IN ('pending','cancelled') OR (source_domain<>'' AND source_key<>'' AND source_revision>0))
);
CREATE TABLE emr.task_receipts (facility_id uuid NOT NULL,source_domain text NOT NULL,source_key text NOT NULL,source_revision bigint NOT NULL CHECK(source_revision>0),payload_hash text NOT NULL,result jsonb NOT NULL,created_at timestamptz NOT NULL,PRIMARY KEY(facility_id,source_domain,source_key,source_revision));
CREATE TABLE emr.order_corrections (
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,encounter_id uuid NOT NULL,order_id uuid NOT NULL,order_version bigint NOT NULL,reason text NOT NULL CHECK(length(reason) BETWEEN 10 AND 1000),status text NOT NULL CHECK(status='pending'),created_by uuid NOT NULL REFERENCES iam.users(id),created_at timestamptz NOT NULL,
 FOREIGN KEY(order_id,facility_id) REFERENCES emr.orders(id,facility_id),FOREIGN KEY(encounter_id,facility_id) REFERENCES frontdesk.encounters(id,facility_id)
);
CREATE TABLE emr.critical_results (
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,encounter_id uuid NOT NULL,order_id uuid NOT NULL,source_domain text NOT NULL,source_key text NOT NULL,source_revision bigint NOT NULL CHECK(source_revision>0),payload_hash text NOT NULL,summary text NOT NULL CHECK(length(summary) BETWEEN 1 AND 2000),occurred_at timestamptz NOT NULL,received_at timestamptz NOT NULL,
 status text NOT NULL CHECK(status IN ('received','acknowledged','escalated')),acknowledged_at timestamptz,acknowledged_by uuid REFERENCES iam.users(id),escalated_at timestamptz,escalated_by uuid REFERENCES iam.users(id),version bigint NOT NULL CHECK(version>0),created_at timestamptz NOT NULL,
 UNIQUE(id,facility_id),UNIQUE(facility_id,source_domain,source_key,source_revision),FOREIGN KEY(order_id,facility_id) REFERENCES emr.orders(id,facility_id),FOREIGN KEY(encounter_id,facility_id) REFERENCES frontdesk.encounters(id,facility_id),
 CHECK(status<>'acknowledged' OR (acknowledged_at IS NOT NULL AND acknowledged_by IS NOT NULL)),CHECK(status<>'escalated' OR (escalated_at IS NOT NULL AND escalated_by IS NOT NULL))
);
CREATE TABLE emr.critical_history (id uuid PRIMARY KEY,facility_id uuid NOT NULL,critical_id uuid NOT NULL,action text NOT NULL,reason text NOT NULL DEFAULT '',actor_id uuid NOT NULL REFERENCES iam.users(id),occurred_at timestamptz NOT NULL,FOREIGN KEY(critical_id,facility_id) REFERENCES emr.critical_results(id,facility_id));
GRANT SELECT,INSERT,UPDATE ON emr.orders,emr.order_tasks,emr.critical_results TO aluraya_runtime;
REVOKE DELETE,TRUNCATE ON emr.orders,emr.order_tasks,emr.critical_results FROM aluraya_runtime;
GRANT SELECT,INSERT ON emr.order_history,emr.order_corrections,emr.task_receipts,emr.critical_history TO aluraya_runtime;
REVOKE UPDATE,DELETE,TRUNCATE ON emr.order_history,emr.order_corrections,emr.task_receipts,emr.critical_history FROM aluraya_runtime;
CREATE FUNCTION emr.protect_order_source() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF NEW.version<>OLD.version+1 OR (OLD.status='cancelled') OR (OLD.status='submitted' AND NEW.status<>'cancelled') OR (OLD.status='draft' AND NEW.status NOT IN ('draft','submitted','cancelled')) THEN RAISE EXCEPTION 'invalid order lifecycle/version' USING ERRCODE='23514';END IF;
 IF OLD.status<>'draft' AND (to_jsonb(NEW)-ARRAY['status','version','updated_by','updated_at','cancelled_at','cancel_reason']) IS DISTINCT FROM (to_jsonb(OLD)-ARRAY['status','version','updated_by','updated_at','cancelled_at','cancel_reason']) THEN RAISE EXCEPTION 'submitted order content immutable' USING ERRCODE='23514';END IF;
 IF (NEW.id,NEW.facility_id,NEW.encounter_id,NEW.original_patient_id,NEW.created_by,NEW.created_at) IS DISTINCT FROM (OLD.id,OLD.facility_id,OLD.encounter_id,OLD.original_patient_id,OLD.created_by,OLD.created_at) THEN RAISE EXCEPTION 'order source identity immutable' USING ERRCODE='23514';END IF;
 RETURN NEW;END;$$;
CREATE TRIGGER emr_order_source_guard BEFORE UPDATE ON emr.orders FOR EACH ROW EXECUTE FUNCTION emr.protect_order_source();
CREATE FUNCTION emr.protect_critical_source() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF NEW.version<>OLD.version+1 OR OLD.status='acknowledged' OR (OLD.status='escalated' AND NEW.status<>'acknowledged') OR (OLD.status='received' AND NEW.status NOT IN ('acknowledged','escalated')) THEN RAISE EXCEPTION 'invalid critical lifecycle/version' USING ERRCODE='23514';END IF;
 IF (to_jsonb(NEW)-ARRAY['status','version','acknowledged_at','acknowledged_by','escalated_at','escalated_by']) IS DISTINCT FROM (to_jsonb(OLD)-ARRAY['status','version','acknowledged_at','acknowledged_by','escalated_at','escalated_by']) THEN RAISE EXCEPTION 'critical source evidence immutable' USING ERRCODE='23514';END IF;RETURN NEW;END;$$;
CREATE TRIGGER emr_critical_source_guard BEFORE UPDATE ON emr.critical_results FOR EACH ROW EXECUTE FUNCTION emr.protect_critical_source();
CREATE FUNCTION emr.protect_task_source() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF (NEW.id,NEW.facility_id,NEW.encounter_id,NEW.order_id,NEW.kind,NEW.created_at) IS DISTINCT FROM (OLD.id,OLD.facility_id,OLD.encounter_id,OLD.order_id,OLD.kind,OLD.created_at) THEN RAISE EXCEPTION 'task source immutable' USING ERRCODE='23514';END IF;
 IF NEW.version<>OLD.version+1 OR (OLD.status='pending' AND NEW.status NOT IN ('accepted','cancelled')) OR (OLD.status='accepted' AND NEW.status NOT IN ('started','cancelled')) OR (OLD.status='started' AND NEW.status<>'completed') OR OLD.status IN ('completed','cancelled') THEN RAISE EXCEPTION 'invalid task lifecycle/version' USING ERRCODE='23514';END IF;RETURN NEW;END;$$;
CREATE TRIGGER emr_task_source_guard BEFORE UPDATE ON emr.order_tasks FOR EACH ROW EXECUTE FUNCTION emr.protect_task_source();
GRANT EXECUTE ON FUNCTION emr.protect_order_source(),emr.protect_critical_source(),emr.protect_task_source() TO aluraya_runtime;
