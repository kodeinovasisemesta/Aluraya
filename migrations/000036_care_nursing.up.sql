CREATE SCHEMA care AUTHORIZATION aluraya_migrator;
GRANT USAGE ON SCHEMA care TO aluraya_runtime;
CREATE TABLE care.assignments(
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,user_id uuid NOT NULL REFERENCES iam.users(id),staff_id uuid NOT NULL,unit_id uuid NOT NULL,action_code text NOT NULL,
 shift_start timestamptz NOT NULL,shift_end timestamptz NOT NULL,status text NOT NULL CHECK(status IN('active','revoked')),version bigint NOT NULL CHECK(version>0),qualification_snapshot jsonb NOT NULL CHECK(jsonb_typeof(qualification_snapshot)='object'),
 created_by uuid NOT NULL REFERENCES iam.users(id),created_at timestamptz NOT NULL,updated_by uuid NOT NULL REFERENCES iam.users(id),updated_at timestamptz NOT NULL,
 CHECK(shift_end>shift_start AND shift_end<=shift_start+interval '36 hours'),
 EXCLUDE USING gist(facility_id WITH =,user_id WITH =,unit_id WITH =,tstzrange(shift_start,shift_end,'[)') WITH &&) WHERE(status='active'),UNIQUE(id,facility_id)
);
CREATE TABLE care.notes(
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,encounter_id uuid NOT NULL,original_patient_id uuid NOT NULL,unit_id uuid NOT NULL,kind text NOT NULL CHECK(kind IN('assessment','observation','care_note','evaluation','discharge_summary')),
 title text NOT NULL CHECK(length(title) BETWEEN 2 AND 160),text text NOT NULL CHECK(length(text) BETWEEN 2 AND 20000),status text NOT NULL CHECK(status IN('draft','final')),version bigint NOT NULL CHECK(version>0),event_at timestamptz NOT NULL,late_reason text NOT NULL,
 author_id uuid NOT NULL REFERENCES iam.users(id),author_staff_id uuid NOT NULL,context_snapshot jsonb NOT NULL CHECK(jsonb_typeof(context_snapshot)='object'),sha256 text NOT NULL,finalized_at timestamptz,created_at timestamptz NOT NULL,
 FOREIGN KEY(encounter_id,facility_id) REFERENCES frontdesk.encounters(id,facility_id),FOREIGN KEY(original_patient_id,facility_id) REFERENCES mpi.patients(id,facility_id),UNIQUE(id,facility_id),
 CHECK(event_at<=created_at+interval '1 second'),CHECK(status='draft' AND finalized_at IS NULL AND sha256='' OR status='final' AND finalized_at IS NOT NULL AND finalized_at>=created_at AND sha256~'^[a-f0-9]{64}$')
);
CREATE TABLE care.note_addenda(
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,note_id uuid NOT NULL,text text NOT NULL CHECK(length(text) BETWEEN 2 AND 20000),event_at timestamptz NOT NULL,late_reason text NOT NULL,sha256 text NOT NULL CHECK(sha256~'^[a-f0-9]{64}$'),actor_id uuid NOT NULL REFERENCES iam.users(id),created_at timestamptz NOT NULL,
 FOREIGN KEY(note_id,facility_id) REFERENCES care.notes(id,facility_id),CHECK(event_at<=created_at+interval '1 second')
);
CREATE TABLE care.handovers(
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,encounter_id uuid NOT NULL,original_patient_id uuid NOT NULL,source_unit_id uuid NOT NULL,target_unit_id uuid NOT NULL,target_user_id uuid NOT NULL REFERENCES iam.users(id),target_staff_id uuid NOT NULL,target_action_code text NOT NULL,
 summary text NOT NULL CHECK(length(summary) BETWEEN 10 AND 20000),active_orders_text text NOT NULL CHECK(length(active_orders_text) BETWEEN 2 AND 20000),source_snapshot jsonb NOT NULL CHECK(jsonb_typeof(source_snapshot)='object'),status text NOT NULL CHECK(status IN('sent','acknowledged')),version bigint NOT NULL CHECK(version>0),event_at timestamptz NOT NULL,sent_by uuid NOT NULL REFERENCES iam.users(id),sent_at timestamptz NOT NULL,acknowledged_by uuid REFERENCES iam.users(id),acknowledged_at timestamptz,
 FOREIGN KEY(encounter_id,facility_id) REFERENCES frontdesk.encounters(id,facility_id),UNIQUE(id,facility_id),CHECK(target_user_id<>sent_by),CHECK(event_at<=sent_at+interval '1 second'),CHECK(status='sent' AND acknowledged_by IS NULL AND acknowledged_at IS NULL OR status='acknowledged' AND acknowledged_by=target_user_id AND acknowledged_by<>sent_by AND acknowledged_at>=event_at)
);
CREATE TABLE care.plans(
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,encounter_id uuid NOT NULL,original_patient_id uuid NOT NULL,title text NOT NULL CHECK(length(title) BETWEEN 2 AND 160),template_id uuid NOT NULL,template_hash text NOT NULL CHECK(template_hash~'^[a-f0-9]{64}$'),template_snapshot jsonb NOT NULL CHECK(jsonb_typeof(template_snapshot)='object'),status text NOT NULL CHECK(status IN('active','completed')),version bigint NOT NULL CHECK(version>0),created_by uuid NOT NULL REFERENCES iam.users(id),created_at timestamptz NOT NULL,
 FOREIGN KEY(encounter_id,facility_id) REFERENCES frontdesk.encounters(id,facility_id),UNIQUE(id,facility_id)
);
CREATE TABLE care.tasks(
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,plan_id uuid NOT NULL,encounter_id uuid NOT NULL,code text NOT NULL,title text NOT NULL,target text NOT NULL,status text NOT NULL CHECK(status IN('pending','completed','held','deviated','escalated')),version bigint NOT NULL CHECK(version>0),updated_at timestamptz NOT NULL,
 FOREIGN KEY(plan_id,facility_id) REFERENCES care.plans(id,facility_id),FOREIGN KEY(encounter_id,facility_id) REFERENCES frontdesk.encounters(id,facility_id),UNIQUE(facility_id,plan_id,code),UNIQUE(id,facility_id)
);
CREATE TABLE care.task_records(
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,task_id uuid,plan_id uuid NOT NULL,status text NOT NULL CHECK(status IN('completed','held','deviated','escalated','evaluated')),text text NOT NULL CHECK(length(text) BETWEEN 10 AND 20000),evidence_note_id uuid,event_at timestamptz NOT NULL,actor_id uuid NOT NULL REFERENCES iam.users(id),created_at timestamptz NOT NULL,
 FOREIGN KEY(task_id,facility_id) REFERENCES care.tasks(id,facility_id),FOREIGN KEY(plan_id,facility_id) REFERENCES care.plans(id,facility_id),FOREIGN KEY(evidence_note_id,facility_id) REFERENCES care.notes(id,facility_id),CHECK(status<>'completed' OR evidence_note_id IS NOT NULL),CHECK(event_at<=created_at+interval '1 second')
);
CREATE TABLE care.critical_records(
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,encounter_id uuid NOT NULL,source_id uuid NOT NULL,source_version bigint NOT NULL CHECK(source_version>0),action text NOT NULL CHECK(action IN('received','acknowledged','escalated')),text text NOT NULL CHECK(length(text) BETWEEN 10 AND 2000),source_snapshot jsonb NOT NULL CHECK(jsonb_typeof(source_snapshot)='object'),event_at timestamptz NOT NULL,actor_id uuid NOT NULL REFERENCES iam.users(id),created_at timestamptz NOT NULL,
 FOREIGN KEY(encounter_id,facility_id) REFERENCES frontdesk.encounters(id,facility_id),UNIQUE(facility_id,source_id,source_version,actor_id,action),CHECK(event_at<=created_at+interval '1 second')
);
CREATE TABLE care.history(id uuid PRIMARY KEY,facility_id uuid NOT NULL,object_type text NOT NULL,object_id uuid NOT NULL,action text NOT NULL,version bigint NOT NULL,snapshot jsonb NOT NULL CHECK(jsonb_typeof(snapshot)='object'),reason text NOT NULL,evidence_ref text NOT NULL,actor_id uuid NOT NULL REFERENCES iam.users(id),created_at timestamptz NOT NULL,UNIQUE(facility_id,object_type,object_id,version));
CREATE TABLE care.requests(facility_id uuid NOT NULL,actor_id uuid NOT NULL REFERENCES iam.users(id),operation text NOT NULL,request_key uuid NOT NULL,payload_hash text NOT NULL CHECK(payload_hash~'^[a-f0-9]{64}$'),result jsonb NOT NULL,created_at timestamptz NOT NULL,PRIMARY KEY(facility_id,actor_id,operation,request_key));
CREATE INDEX care_assignment_scope ON care.assignments(facility_id,user_id,unit_id,shift_start,shift_end);
CREATE INDEX care_notes_encounter ON care.notes(facility_id,encounter_id,event_at,id);
CREATE INDEX care_handover_scope ON care.handovers(facility_id,encounter_id,status,id);
CREATE INDEX care_plan_scope ON care.plans(facility_id,encounter_id,id);
CREATE INDEX care_task_scope ON care.tasks(facility_id,encounter_id,status,id);
CREATE FUNCTION care.protect_row()RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.id<>OLD.id OR NEW.facility_id<>OLD.facility_id OR NEW.version<>OLD.version+1 THEN RAISE EXCEPTION 'Care identity and version protected' USING ERRCODE='23514';END IF;
 IF TG_TABLE_NAME='assignments' THEN
  IF OLD.status<>'active' OR NEW.status<>'revoked' OR (to_jsonb(NEW)-ARRAY['status','version','updated_by','updated_at'])<>(to_jsonb(OLD)-ARRAY['status','version','updated_by','updated_at']) THEN RAISE EXCEPTION 'Care assignment immutable except revoke' USING ERRCODE='23514';END IF;
 ELSIF TG_TABLE_NAME='notes' THEN
  IF OLD.status<>'draft' OR NEW.status<>'final' OR (to_jsonb(NEW)-ARRAY['status','version','sha256','finalized_at'])<>(to_jsonb(OLD)-ARRAY['status','version','sha256','finalized_at']) THEN RAISE EXCEPTION 'Care note finalization only' USING ERRCODE='23514';END IF;
 ELSIF TG_TABLE_NAME='handovers' THEN
  IF OLD.status<>'sent' OR NEW.status<>'acknowledged' OR (to_jsonb(NEW)-ARRAY['status','version','acknowledged_by','acknowledged_at'])<>(to_jsonb(OLD)-ARRAY['status','version','acknowledged_by','acknowledged_at']) THEN RAISE EXCEPTION 'Care handover acknowledgement only' USING ERRCODE='23514';END IF;
 ELSIF TG_TABLE_NAME='plans' THEN
  IF OLD.status<>'active' OR NEW.status<>'completed' OR (to_jsonb(NEW)-ARRAY['status','version'])<>(to_jsonb(OLD)-ARRAY['status','version']) THEN RAISE EXCEPTION 'Care plan completion only' USING ERRCODE='23514';END IF;
 ELSIF TG_TABLE_NAME='tasks' THEN
  IF OLD.status='completed' OR (to_jsonb(NEW)-ARRAY['status','version','updated_at'])<>(to_jsonb(OLD)-ARRAY['status','version','updated_at']) THEN RAISE EXCEPTION 'Care task source immutable' USING ERRCODE='23514';END IF;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER care_assignment_guard BEFORE UPDATE ON care.assignments FOR EACH ROW EXECUTE FUNCTION care.protect_row();
CREATE TRIGGER care_note_guard BEFORE UPDATE ON care.notes FOR EACH ROW EXECUTE FUNCTION care.protect_row();
CREATE TRIGGER care_handover_guard BEFORE UPDATE ON care.handovers FOR EACH ROW EXECUTE FUNCTION care.protect_row();
CREATE TRIGGER care_plan_guard BEFORE UPDATE ON care.plans FOR EACH ROW EXECUTE FUNCTION care.protect_row();
CREATE TRIGGER care_task_guard BEFORE UPDATE ON care.tasks FOR EACH ROW EXECUTE FUNCTION care.protect_row();
GRANT SELECT,INSERT,UPDATE ON care.assignments,care.notes,care.handovers,care.plans,care.tasks TO aluraya_runtime;
GRANT SELECT,INSERT ON care.note_addenda,care.task_records,care.critical_records,care.history,care.requests TO aluraya_runtime;
REVOKE DELETE,TRUNCATE ON ALL TABLES IN SCHEMA care FROM aluraya_runtime;
REVOKE UPDATE ON care.note_addenda,care.task_records,care.critical_records,care.history,care.requests FROM aluraya_runtime;
