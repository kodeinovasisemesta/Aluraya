CREATE TABLE frontdesk.bookings (
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,schedule_id uuid NOT NULL,
 original_patient_id uuid NOT NULL,canonical_patient_id uuid NOT NULL,unit_id uuid NOT NULL,doctor_staff_id uuid NOT NULL,service_date text NOT NULL CHECK(service_date~'^[0-9]{4}-[0-9]{2}-[0-9]{2}$'),
 patient_snapshot jsonb NOT NULL,schedule_snapshot jsonb NOT NULL,coverage_snapshot jsonb NOT NULL,
 guarantor_id text NOT NULL DEFAULT '',contract_id text NOT NULL DEFAULT '',service_class_id text NOT NULL DEFAULT '',referral jsonb NOT NULL,verification jsonb NOT NULL,
 priority text NOT NULL CHECK(priority IN ('normal','priority')),priority_reason text NOT NULL DEFAULT '',
 status text NOT NULL CHECK(status IN ('booked','confirmed','needs_reschedule','cancelled','no_show','checked_in')),impact_reason text NOT NULL DEFAULT '',version bigint NOT NULL CHECK(version>0),encounter_id uuid,
 created_by uuid NOT NULL REFERENCES iam.users(id),updated_by uuid NOT NULL REFERENCES iam.users(id),created_at timestamptz NOT NULL,updated_at timestamptz NOT NULL,
 UNIQUE(id,facility_id),FOREIGN KEY(schedule_id,facility_id) REFERENCES frontdesk.schedules(id,facility_id),
 FOREIGN KEY(original_patient_id,facility_id) REFERENCES mpi.patients(id,facility_id),FOREIGN KEY(canonical_patient_id,facility_id) REFERENCES mpi.patients(id,facility_id),
 CHECK(priority='normal' OR length(btrim(priority_reason))>=10),CHECK((status='checked_in')=(encounter_id IS NOT NULL))
);
CREATE INDEX booking_scope ON frontdesk.bookings(facility_id,service_date,schedule_id,status,id);
CREATE UNIQUE INDEX booking_active_patient_slot ON frontdesk.bookings(facility_id,canonical_patient_id,doctor_staff_id,unit_id,service_date) WHERE status IN ('booked','confirmed','needs_reschedule','checked_in');
CREATE TABLE frontdesk.booking_revisions (
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,booking_id uuid NOT NULL,version bigint NOT NULL CHECK(version>0),snapshot jsonb NOT NULL CHECK(jsonb_typeof(snapshot)='object'),action text NOT NULL,actor_id uuid NOT NULL REFERENCES iam.users(id),occurred_at timestamptz NOT NULL,
 UNIQUE(booking_id,version),FOREIGN KEY(booking_id,facility_id) REFERENCES frontdesk.bookings(id,facility_id)
);
CREATE TABLE frontdesk.encounters (
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,booking_id uuid NOT NULL,schedule_id uuid NOT NULL,
 original_patient_id uuid NOT NULL,canonical_patient_id uuid NOT NULL,unit_id uuid NOT NULL,doctor_staff_id uuid NOT NULL,service_date text NOT NULL,
 patient_snapshot jsonb NOT NULL,schedule_snapshot jsonb NOT NULL,coverage_snapshot jsonb NOT NULL,referral jsonb NOT NULL,verification jsonb NOT NULL,
 administrative_status text NOT NULL CHECK(administrative_status IN ('registered','completed','cancelled')),clinical_status text NOT NULL CHECK(clinical_status='not_documented'),financial_status text NOT NULL CHECK(financial_status='not_invoiced'),administrative_reason text NOT NULL DEFAULT '',
 version bigint NOT NULL CHECK(version>0),registered_by uuid NOT NULL REFERENCES iam.users(id),updated_by uuid NOT NULL REFERENCES iam.users(id),registered_at timestamptz NOT NULL,updated_at timestamptz NOT NULL,
 UNIQUE(id,facility_id),UNIQUE(booking_id,facility_id),FOREIGN KEY(booking_id,facility_id) REFERENCES frontdesk.bookings(id,facility_id),FOREIGN KEY(schedule_id,facility_id) REFERENCES frontdesk.schedules(id,facility_id),
 FOREIGN KEY(original_patient_id,facility_id) REFERENCES mpi.patients(id,facility_id),FOREIGN KEY(canonical_patient_id,facility_id) REFERENCES mpi.patients(id,facility_id)
);
ALTER TABLE frontdesk.bookings ADD CONSTRAINT booking_encounter_same_facility FOREIGN KEY(encounter_id,facility_id) REFERENCES frontdesk.encounters(id,facility_id);
CREATE INDEX encounter_worklist ON frontdesk.encounters(facility_id,service_date,unit_id,administrative_status,id);
CREATE TABLE frontdesk.queue_counters (
 facility_id uuid NOT NULL,service_date text NOT NULL,unit_id uuid NOT NULL,stage text NOT NULL CHECK(stage IN ('registration','clinic','doctor')),next_value bigint NOT NULL CHECK(next_value>0),PRIMARY KEY(facility_id,service_date,unit_id,stage)
);
CREATE TABLE frontdesk.queue_tickets (
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,encounter_id uuid NOT NULL,unit_id uuid NOT NULL,schedule_id uuid NOT NULL,service_date text NOT NULL,
 stage text NOT NULL CHECK(stage IN ('registration','clinic','doctor')),number text NOT NULL,sequence bigint NOT NULL CHECK(sequence>0),priority text NOT NULL CHECK(priority IN ('normal','priority')),
 status text NOT NULL CHECK(status IN ('waiting','called','serving','skipped','finished','cancelled')),version bigint NOT NULL CHECK(version>0),created_at timestamptz NOT NULL,
 called_at timestamptz,started_at timestamptz,skipped_at timestamptz,finished_at timestamptz,cancelled_at timestamptz,
 UNIQUE(id,facility_id),UNIQUE(encounter_id,stage),UNIQUE(facility_id,service_date,unit_id,stage,number),
 FOREIGN KEY(encounter_id,facility_id) REFERENCES frontdesk.encounters(id,facility_id),FOREIGN KEY(schedule_id,facility_id) REFERENCES frontdesk.schedules(id,facility_id),
 CHECK(status<>'called' OR called_at IS NOT NULL),CHECK(status<>'serving' OR started_at IS NOT NULL),CHECK(status<>'finished' OR finished_at IS NOT NULL),CHECK(status<>'cancelled' OR cancelled_at IS NOT NULL)
);
CREATE INDEX queue_worklist ON frontdesk.queue_tickets(facility_id,service_date,unit_id,stage,status,sequence);
CREATE TABLE frontdesk.queue_history (
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,ticket_id uuid NOT NULL,from_status text NOT NULL,to_status text NOT NULL,action text NOT NULL,reason text NOT NULL DEFAULT '',actor_id uuid NOT NULL REFERENCES iam.users(id),occurred_at timestamptz NOT NULL,
 FOREIGN KEY(ticket_id,facility_id) REFERENCES frontdesk.queue_tickets(id,facility_id)
);
CREATE TABLE frontdesk.verification_history (
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,encounter_id uuid NOT NULL,verification jsonb NOT NULL,actor_id uuid NOT NULL REFERENCES iam.users(id),occurred_at timestamptz NOT NULL,
 FOREIGN KEY(encounter_id,facility_id) REFERENCES frontdesk.encounters(id,facility_id)
);
CREATE TABLE frontdesk.requests (
 facility_id uuid NOT NULL,actor_id uuid NOT NULL REFERENCES iam.users(id),operation text NOT NULL,request_key text NOT NULL,payload_hash text NOT NULL,result jsonb NOT NULL,http_status integer NOT NULL CHECK(http_status IN (200,201)),created_at timestamptz NOT NULL,
 PRIMARY KEY(facility_id,actor_id,operation,request_key)
);
GRANT SELECT,INSERT,UPDATE ON frontdesk.bookings,frontdesk.encounters,frontdesk.queue_counters,frontdesk.queue_tickets TO aluraya_runtime;
GRANT SELECT,INSERT ON frontdesk.queue_history,frontdesk.verification_history,frontdesk.requests,frontdesk.booking_revisions TO aluraya_runtime;
REVOKE DELETE,TRUNCATE ON frontdesk.bookings,frontdesk.encounters,frontdesk.queue_counters,frontdesk.queue_tickets FROM aluraya_runtime;
REVOKE UPDATE,DELETE,TRUNCATE ON frontdesk.queue_history,frontdesk.verification_history,frontdesk.requests,frontdesk.booking_revisions FROM aluraya_runtime;
CREATE FUNCTION frontdesk.protect_booking_identity() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF (to_jsonb(NEW)-ARRAY['schedule_id','unit_id','doctor_staff_id','service_date','patient_snapshot','schedule_snapshot','coverage_snapshot','canonical_patient_id','status','impact_reason','version','encounter_id','updated_by','updated_at']) IS DISTINCT FROM (to_jsonb(OLD)-ARRAY['schedule_id','unit_id','doctor_staff_id','service_date','patient_snapshot','schedule_snapshot','coverage_snapshot','canonical_patient_id','status','impact_reason','version','encounter_id','updated_by','updated_at']) THEN RAISE EXCEPTION 'booking identity and source evidence immutable' USING ERRCODE='23514';END IF;
 RETURN NEW; END;$$;
CREATE TRIGGER booking_identity_guard BEFORE UPDATE ON frontdesk.bookings FOR EACH ROW EXECUTE FUNCTION frontdesk.protect_booking_identity();
CREATE FUNCTION frontdesk.protect_encounter_source() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF (to_jsonb(NEW)-ARRAY['administrative_status','administrative_reason','verification','version','updated_by','updated_at']) IS DISTINCT FROM (to_jsonb(OLD)-ARRAY['administrative_status','administrative_reason','verification','version','updated_by','updated_at']) THEN RAISE EXCEPTION 'encounter source snapshots immutable' USING ERRCODE='23514';END IF;
 RETURN NEW; END;$$;
CREATE TRIGGER encounter_source_guard BEFORE UPDATE ON frontdesk.encounters FOR EACH ROW EXECUTE FUNCTION frontdesk.protect_encounter_source();
