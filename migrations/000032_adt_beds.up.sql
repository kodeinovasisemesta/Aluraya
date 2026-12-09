CREATE EXTENSION IF NOT EXISTS btree_gist;
CREATE TABLE frontdesk.adt_beds(
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,bed_id uuid NOT NULL,room_id uuid NOT NULL,unit_id uuid NOT NULL,service_class_id uuid NOT NULL,
 bed_snapshot jsonb NOT NULL CHECK(jsonb_typeof(bed_snapshot)='object'),class_snapshot jsonb NOT NULL CHECK(jsonb_typeof(class_snapshot)='object'),
 state text NOT NULL CHECK(state IN('blocked','cleaning','ready')),ready_at timestamptz,version bigint NOT NULL CHECK(version>0),last_state_actor uuid NOT NULL REFERENCES iam.users(id),last_state_at timestamptz NOT NULL,created_by uuid NOT NULL REFERENCES iam.users(id),created_at timestamptz NOT NULL,updated_at timestamptz NOT NULL,
 UNIQUE(id,facility_id),UNIQUE(facility_id,bed_id),FOREIGN KEY(bed_id,facility_id)REFERENCES master.organization_nodes(id,facility_id),FOREIGN KEY(room_id,facility_id)REFERENCES master.organization_nodes(id,facility_id),FOREIGN KEY(unit_id,facility_id)REFERENCES master.organization_nodes(id,facility_id),FOREIGN KEY(service_class_id,facility_id)REFERENCES master.organization_nodes(id,facility_id),CHECK(state<>'ready' OR ready_at IS NOT NULL)
);
CREATE TABLE frontdesk.adt_admissions(
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,episode_id uuid NOT NULL,original_patient_id uuid NOT NULL,canonical_patient_id uuid NOT NULL,unit_id uuid NOT NULL,service_class_id uuid NOT NULL,status text NOT NULL CHECK(status IN('waiting','reserved','admitted','cancelled')),version bigint NOT NULL CHECK(version>0),created_by uuid NOT NULL REFERENCES iam.users(id),created_at timestamptz NOT NULL,updated_at timestamptz NOT NULL,
 UNIQUE(id,facility_id),FOREIGN KEY(episode_id,facility_id)REFERENCES frontdesk.encounters(id,facility_id),FOREIGN KEY(original_patient_id,facility_id)REFERENCES mpi.patients(id,facility_id),FOREIGN KEY(canonical_patient_id,facility_id)REFERENCES mpi.patients(id,facility_id),FOREIGN KEY(unit_id,facility_id)REFERENCES master.organization_nodes(id,facility_id),FOREIGN KEY(service_class_id,facility_id)REFERENCES master.organization_nodes(id,facility_id)
);
CREATE UNIQUE INDEX adt_admission_one_episode ON frontdesk.adt_admissions(facility_id,episode_id)WHERE status<>'cancelled';
CREATE TABLE frontdesk.adt_allocations(
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,bed_id uuid NOT NULL,admission_id uuid NOT NULL,episode_id uuid NOT NULL,original_patient_id uuid NOT NULL,canonical_patient_id uuid NOT NULL,unit_id uuid NOT NULL,room_id uuid NOT NULL,service_class_id uuid NOT NULL,room_code text NOT NULL,
 bed_snapshot jsonb NOT NULL CHECK(jsonb_typeof(bed_snapshot)='object'),class_snapshot jsonb NOT NULL CHECK(jsonb_typeof(class_snapshot)='object'),status text NOT NULL CHECK(status IN('reserved','occupied','closed','expired','cancelled')),
 claim_start_at timestamptz NOT NULL,claim_end_at timestamptz,occupied_at timestamptz,exited_at timestamptz,
 version bigint NOT NULL CHECK(version>0),created_by uuid NOT NULL REFERENCES iam.users(id),created_at timestamptz NOT NULL,updated_at timestamptz NOT NULL,charge_id uuid,charge_quantity text,charge_snapshot jsonb NOT NULL DEFAULT '{}'::jsonb CHECK(jsonb_typeof(charge_snapshot)='object'),
 UNIQUE(id,facility_id),FOREIGN KEY(bed_id,facility_id)REFERENCES frontdesk.adt_beds(id,facility_id),FOREIGN KEY(admission_id,facility_id)REFERENCES frontdesk.adt_admissions(id,facility_id),FOREIGN KEY(episode_id,facility_id)REFERENCES frontdesk.encounters(id,facility_id),FOREIGN KEY(original_patient_id,facility_id)REFERENCES mpi.patients(id,facility_id),FOREIGN KEY(canonical_patient_id,facility_id)REFERENCES mpi.patients(id,facility_id),
 CHECK(claim_end_at IS NULL OR claim_end_at>=claim_start_at),CHECK(occupied_at IS NULL OR occupied_at>=claim_start_at),CHECK(exited_at IS NULL OR occupied_at IS NOT NULL AND exited_at>occupied_at AND exited_at=claim_end_at),
 CHECK((status='reserved' AND occupied_at IS NULL AND claim_end_at IS NOT NULL)OR(status='occupied' AND occupied_at IS NOT NULL AND exited_at IS NULL AND claim_end_at IS NULL)OR(status='closed' AND occupied_at IS NOT NULL AND exited_at IS NOT NULL)OR(status IN('expired','cancelled')AND occupied_at IS NULL AND claim_end_at IS NOT NULL)),
 CHECK((charge_id IS NULL AND charge_quantity IS NULL AND charge_snapshot='{}'::jsonb)OR(charge_id IS NOT NULL AND status='closed' AND charge_quantity ~ '^[1-9][0-9]*[.]0000$' AND charge_snapshot<>'{}'::jsonb)),
 EXCLUDE USING gist(facility_id WITH =,bed_id WITH =,tstzrange(claim_start_at,claim_end_at,'[)') WITH &&),
 EXCLUDE USING gist(facility_id WITH =,canonical_patient_id WITH =,tstzrange(occupied_at,exited_at,'[)') WITH &&)WHERE(occupied_at IS NOT NULL),
 EXCLUDE USING gist(facility_id WITH =,episode_id WITH =,tstzrange(occupied_at,exited_at,'[)') WITH &&)WHERE(occupied_at IS NOT NULL)
);
CREATE INDEX adt_allocation_scope ON frontdesk.adt_allocations(facility_id,episode_id,created_at,id);
CREATE TABLE frontdesk.adt_transfers(
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,episode_id uuid NOT NULL,source_allocation_id uuid NOT NULL,target_allocation_id uuid NOT NULL,target_doctor_staff_id uuid NOT NULL,target_action_code text NOT NULL,status text NOT NULL CHECK(status IN('pending','received','cancelled','expired')),version bigint NOT NULL CHECK(version>0),sent_by uuid NOT NULL REFERENCES iam.users(id),received_by uuid REFERENCES iam.users(id),effective_at timestamptz,created_at timestamptz NOT NULL,updated_at timestamptz NOT NULL,
 UNIQUE(id,facility_id),FOREIGN KEY(episode_id,facility_id)REFERENCES frontdesk.encounters(id,facility_id),FOREIGN KEY(source_allocation_id,facility_id)REFERENCES frontdesk.adt_allocations(id,facility_id),FOREIGN KEY(target_allocation_id,facility_id)REFERENCES frontdesk.adt_allocations(id,facility_id),CHECK(source_allocation_id<>target_allocation_id),CHECK(status<>'received' OR received_by IS NOT NULL AND received_by<>sent_by AND effective_at IS NOT NULL)
);
CREATE UNIQUE INDEX adt_transfer_one_pending ON frontdesk.adt_transfers(facility_id,episode_id)WHERE status='pending';
CREATE TABLE frontdesk.adt_room_policies(
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,code text NOT NULL,name text NOT NULL,mode text NOT NULL CHECK(mode IN('per_hour_ceiling','elapsed_24h_ceiling')),status text NOT NULL CHECK(status IN('draft','submitted','active')),version bigint NOT NULL CHECK(version>0),created_by uuid NOT NULL REFERENCES iam.users(id),submitted_by uuid REFERENCES iam.users(id),reviewed_by uuid REFERENCES iam.users(id),created_at timestamptz NOT NULL,updated_at timestamptz NOT NULL,
 UNIQUE(id,facility_id),UNIQUE(facility_id,code),CHECK(status<>'active' OR submitted_by IS NOT NULL AND reviewed_by IS NOT NULL AND reviewed_by<>created_by AND reviewed_by<>submitted_by)
);
CREATE TABLE frontdesk.adt_history(id uuid PRIMARY KEY,facility_id uuid NOT NULL,object_type text NOT NULL,object_id uuid NOT NULL,version bigint NOT NULL,action text NOT NULL,snapshot jsonb NOT NULL CHECK(jsonb_typeof(snapshot)='object'),actor_id uuid NOT NULL REFERENCES iam.users(id),occurred_at timestamptz NOT NULL,UNIQUE(facility_id,object_type,object_id,version));
CREATE TABLE frontdesk.adt_requests(facility_id uuid NOT NULL,actor_id uuid NOT NULL REFERENCES iam.users(id),operation text NOT NULL,request_key text NOT NULL,payload_hash text NOT NULL,result jsonb NOT NULL,created_at timestamptz NOT NULL,PRIMARY KEY(facility_id,actor_id,operation,request_key));
CREATE FUNCTION frontdesk.protect_adt_row()RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE allowed text[];
BEGIN
 IF TG_TABLE_NAME='adt_beds' THEN allowed:=ARRAY['state','ready_at','version','last_state_actor','last_state_at','updated_at'];
 ELSIF TG_TABLE_NAME='adt_admissions' THEN allowed:=ARRAY['status','version','updated_at'];
 ELSIF TG_TABLE_NAME='adt_allocations' THEN
  allowed:=ARRAY['status','claim_end_at','occupied_at','exited_at','version','updated_at','charge_id','charge_quantity','charge_snapshot'];
  IF OLD.status IN('closed','expired','cancelled')AND(to_jsonb(NEW)-ARRAY['version','updated_at','charge_id','charge_quantity','charge_snapshot'])IS DISTINCT FROM(to_jsonb(OLD)-ARRAY['version','updated_at','charge_id','charge_quantity','charge_snapshot'])THEN RAISE EXCEPTION 'terminal allocation immutable' USING ERRCODE='23514';END IF;
  IF OLD.charge_id IS NOT NULL AND(NEW.charge_id IS DISTINCT FROM OLD.charge_id OR NEW.charge_quantity IS DISTINCT FROM OLD.charge_quantity OR NEW.charge_snapshot IS DISTINCT FROM OLD.charge_snapshot)THEN RAISE EXCEPTION 'room charge immutable' USING ERRCODE='23514';END IF;
  IF OLD.occupied_at IS NOT NULL AND NEW.occupied_at IS DISTINCT FROM OLD.occupied_at THEN RAISE EXCEPTION 'occupied source immutable' USING ERRCODE='23514';END IF;
 ELSIF TG_TABLE_NAME='adt_transfers' THEN allowed:=ARRAY['status','version','received_by','effective_at','updated_at'];IF OLD.status<>'pending' THEN RAISE EXCEPTION 'terminal transfer immutable' USING ERRCODE='23514';END IF;
 ELSIF TG_TABLE_NAME='adt_room_policies' THEN allowed:=ARRAY['status','version','submitted_by','reviewed_by','updated_at'];IF NOT((OLD.status='draft'AND NEW.status='submitted')OR(OLD.status='submitted'AND NEW.status='active'))THEN RAISE EXCEPTION 'room policy lifecycle invalid' USING ERRCODE='23514';END IF;
 END IF;
 IF NEW.version<>OLD.version+1 OR(to_jsonb(NEW)-allowed)IS DISTINCT FROM(to_jsonb(OLD)-allowed)THEN RAISE EXCEPTION 'ADT source/version immutable' USING ERRCODE='23514';END IF;RETURN NEW;
END;$$;
CREATE TRIGGER adt_bed_guard BEFORE UPDATE ON frontdesk.adt_beds FOR EACH ROW EXECUTE FUNCTION frontdesk.protect_adt_row();
CREATE TRIGGER adt_admission_guard BEFORE UPDATE ON frontdesk.adt_admissions FOR EACH ROW EXECUTE FUNCTION frontdesk.protect_adt_row();
CREATE TRIGGER adt_allocation_guard BEFORE UPDATE ON frontdesk.adt_allocations FOR EACH ROW EXECUTE FUNCTION frontdesk.protect_adt_row();
CREATE TRIGGER adt_transfer_guard BEFORE UPDATE ON frontdesk.adt_transfers FOR EACH ROW EXECUTE FUNCTION frontdesk.protect_adt_row();
CREATE TRIGGER adt_policy_guard BEFORE UPDATE ON frontdesk.adt_room_policies FOR EACH ROW EXECUTE FUNCTION frontdesk.protect_adt_row();
GRANT SELECT,INSERT,UPDATE ON frontdesk.adt_beds,frontdesk.adt_admissions,frontdesk.adt_allocations,frontdesk.adt_transfers,frontdesk.adt_room_policies TO aluraya_runtime;
REVOKE DELETE,TRUNCATE ON frontdesk.adt_beds,frontdesk.adt_admissions,frontdesk.adt_allocations,frontdesk.adt_transfers,frontdesk.adt_room_policies FROM aluraya_runtime;
GRANT SELECT,INSERT ON frontdesk.adt_history,frontdesk.adt_requests TO aluraya_runtime;
REVOKE UPDATE,DELETE,TRUNCATE ON frontdesk.adt_history,frontdesk.adt_requests FROM aluraya_runtime;
GRANT EXECUTE ON FUNCTION frontdesk.protect_adt_row()TO aluraya_runtime;
