-- eMAR is a source ledger, separate from prescribing, pharmacy and stock.
CREATE TABLE care.mar_schedules (
 id uuid PRIMARY KEY, facility_id uuid NOT NULL, encounter_id uuid NOT NULL, original_patient_id uuid NOT NULL,
 order_id uuid NOT NULL, preparation_id uuid NOT NULL, drug_code text NOT NULL CHECK(length(drug_code) BETWEEN 1 AND 100),
 dose numeric(20,4) NOT NULL CHECK(dose>0 AND dose<>'NaN'::numeric),dose_unit text NOT NULL CHECK(length(dose_unit) BETWEEN 1 AND 60),route text NOT NULL CHECK(length(route) BETWEEN 1 AND 100),
 quantity numeric(20,4) NOT NULL CHECK(quantity>0 AND quantity<>'NaN'::numeric),quantity_unit text NOT NULL CHECK(length(quantity_unit) BETWEEN 1 AND 60),
 scheduled_at timestamptz NOT NULL,status text NOT NULL CHECK(status IN('pending','held','administered','refused','not_given','unavailable','stopped')),version bigint NOT NULL CHECK(version>0),
 policy_document_id uuid NOT NULL,policy_hash text NOT NULL CHECK(policy_hash~'^[a-f0-9]{64}$'),double_check_required boolean NOT NULL,
 prescription_snapshot jsonb NOT NULL CHECK(jsonb_typeof(prescription_snapshot)='object'),dispense_snapshot jsonb NOT NULL CHECK(jsonb_typeof(dispense_snapshot)='object'),policy_snapshot jsonb NOT NULL CHECK(jsonb_typeof(policy_snapshot)='object'),context_snapshot jsonb NOT NULL CHECK(jsonb_typeof(context_snapshot)='object'),
 created_by uuid NOT NULL REFERENCES iam.users(id),created_at timestamptz NOT NULL,updated_at timestamptz NOT NULL,
 UNIQUE(id,facility_id),FOREIGN KEY(encounter_id,facility_id) REFERENCES frontdesk.encounters(id,facility_id),FOREIGN KEY(original_patient_id,facility_id) REFERENCES mpi.patients(id,facility_id)
);
CREATE INDEX mar_schedule_worklist ON care.mar_schedules(facility_id,encounter_id,scheduled_at,id);
CREATE TABLE care.mar_verifications(
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,schedule_id uuid NOT NULL,schedule_version bigint NOT NULL CHECK(schedule_version>0),source_hash text NOT NULL CHECK(source_hash~'^[a-f0-9]{64}$'),
 verified_by uuid NOT NULL REFERENCES iam.users(id),staff_id uuid NOT NULL,evidence_ref text NOT NULL CHECK(length(evidence_ref) BETWEEN 8 AND 500),created_at timestamptz NOT NULL,snapshot jsonb NOT NULL CHECK(jsonb_typeof(snapshot)='object'),
 UNIQUE(id,facility_id),UNIQUE(facility_id,schedule_id,schedule_version,verified_by),FOREIGN KEY(schedule_id,facility_id) REFERENCES care.mar_schedules(id,facility_id)
);
CREATE TABLE care.mar_events(
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,encounter_id uuid NOT NULL,original_patient_id uuid NOT NULL,schedule_id uuid,
 source_key text NOT NULL CHECK(length(source_key) BETWEEN 8 AND 200),kind text NOT NULL CHECK(kind IN('routine','emergency')),status text NOT NULL CHECK(status IN('administered','held','refused','not_given','unavailable','emergency_recorded')),
 drug_code text NOT NULL CHECK(length(drug_code) BETWEEN 1 AND 100),dose numeric(20,4) NOT NULL CHECK(dose>0 AND dose<>'NaN'::numeric),dose_unit text NOT NULL CHECK(length(dose_unit) BETWEEN 1 AND 60),route text NOT NULL CHECK(length(route) BETWEEN 1 AND 100),quantity numeric(20,4) NOT NULL CHECK(quantity>0 AND quantity<>'NaN'::numeric),quantity_unit text NOT NULL CHECK(length(quantity_unit) BETWEEN 1 AND 60),
 actual_at timestamptz NOT NULL,recorded_at timestamptz NOT NULL,late_reason text NOT NULL DEFAULT '',notes text NOT NULL DEFAULT '' CHECK(length(notes)<=8000),reason text NOT NULL CHECK(length(reason) BETWEEN 10 AND 1000),evidence_ref text NOT NULL CHECK(length(evidence_ref) BETWEEN 8 AND 500),
 performed_by uuid NOT NULL REFERENCES iam.users(id),staff_id uuid NOT NULL,verification_id uuid,
 stock_kind text NOT NULL CHECK(stock_kind IN('patient_dispensed','floor_stock','unreconciled')),movement_id uuid,available_instruction_ref text NOT NULL DEFAULT '',
 source_snapshot jsonb NOT NULL CHECK(jsonb_typeof(source_snapshot)='object'),context_snapshot jsonb NOT NULL CHECK(jsonb_typeof(context_snapshot)='object'),sha256 text NOT NULL CHECK(sha256~'^[a-f0-9]{64}$'),
 UNIQUE(id,facility_id),UNIQUE(facility_id,encounter_id,source_key),FOREIGN KEY(encounter_id,facility_id) REFERENCES frontdesk.encounters(id,facility_id),FOREIGN KEY(original_patient_id,facility_id) REFERENCES mpi.patients(id,facility_id),FOREIGN KEY(schedule_id,facility_id) REFERENCES care.mar_schedules(id,facility_id),FOREIGN KEY(verification_id,facility_id) REFERENCES care.mar_verifications(id,facility_id),
 CHECK(actual_at<=recorded_at+interval '1 minute'),CHECK(actual_at>=recorded_at-interval '15 minutes' OR length(late_reason) BETWEEN 10 AND 1000),
 CHECK((kind='routine' AND schedule_id IS NOT NULL AND status<>'emergency_recorded' AND stock_kind='patient_dispensed' AND movement_id IS NULL) OR (kind='emergency' AND schedule_id IS NULL AND status='emergency_recorded' AND stock_kind IN('floor_stock','unreconciled') AND length(available_instruction_ref) BETWEEN 8 AND 1000)),
 CHECK(stock_kind<>'floor_stock' OR movement_id IS NOT NULL),CHECK(stock_kind<>'unreconciled' OR movement_id IS NULL)
);
CREATE UNIQUE INDEX mar_one_terminal_event ON care.mar_events(facility_id,schedule_id) WHERE status IN('administered','refused','not_given','unavailable');
CREATE INDEX mar_event_worklist ON care.mar_events(facility_id,encounter_id,actual_at,id);
CREATE TABLE care.mar_reviews(
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,event_id uuid NOT NULL,role text NOT NULL CHECK(role IN('prescriber','pharmacist')),decision text NOT NULL CHECK(decision IN('confirmed','rejected')),order_id uuid NOT NULL,
 reason text NOT NULL CHECK(length(reason) BETWEEN 10 AND 1000),evidence_ref text NOT NULL CHECK(length(evidence_ref) BETWEEN 8 AND 500),reviewed_by uuid NOT NULL REFERENCES iam.users(id),created_at timestamptz NOT NULL,source_snapshot jsonb NOT NULL CHECK(jsonb_typeof(source_snapshot)='object'),
 UNIQUE(facility_id,event_id,role),UNIQUE(facility_id,event_id,reviewed_by),FOREIGN KEY(event_id,facility_id) REFERENCES care.mar_events(id,facility_id)
);
CREATE TABLE care.mar_addenda(
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,event_id uuid NOT NULL,text text NOT NULL CHECK(length(text) BETWEEN 10 AND 8000),reason text NOT NULL CHECK(length(reason) BETWEEN 10 AND 1000),evidence_ref text NOT NULL CHECK(length(evidence_ref) BETWEEN 8 AND 500),
 created_by uuid NOT NULL REFERENCES iam.users(id),created_at timestamptz NOT NULL,original_hash text NOT NULL CHECK(original_hash~'^[a-f0-9]{64}$'),sha256 text NOT NULL CHECK(sha256~'^[a-f0-9]{64}$'),FOREIGN KEY(event_id,facility_id) REFERENCES care.mar_events(id,facility_id)
);
CREATE TABLE care.mar_stock_reconciliations(
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,event_id uuid NOT NULL,movement_id uuid NOT NULL,batch_id uuid NOT NULL,location_id uuid NOT NULL,base_quantity numeric(20,4) NOT NULL CHECK(base_quantity>0 AND base_quantity<>'NaN'::numeric),source_snapshot jsonb NOT NULL CHECK(jsonb_typeof(source_snapshot)='object'),created_by uuid NOT NULL REFERENCES iam.users(id),created_at timestamptz NOT NULL,
 UNIQUE(facility_id,event_id),FOREIGN KEY(event_id,facility_id) REFERENCES care.mar_events(id,facility_id)
);
CREATE TABLE care.mar_requests(facility_id uuid NOT NULL,actor_id uuid NOT NULL REFERENCES iam.users(id),operation text NOT NULL,request_key uuid NOT NULL,payload_hash text NOT NULL CHECK(payload_hash~'^[a-f0-9]{64}$'),result jsonb NOT NULL CHECK(jsonb_typeof(result)='object'),created_at timestamptz NOT NULL,PRIMARY KEY(facility_id,actor_id,operation,request_key));
CREATE FUNCTION care.mar_schedule_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='INSERT' THEN
  IF NEW.status<>'pending' OR NEW.version<>1 OR NEW.updated_at<>NEW.created_at THEN RAISE EXCEPTION 'invalid initial eMAR schedule' USING ERRCODE='23514'; END IF;
  RETURN NEW;
 END IF;
 IF to_jsonb(NEW)-ARRAY['status','version','updated_at']<>to_jsonb(OLD)-ARRAY['status','version','updated_at'] OR NEW.version<>OLD.version+1 OR NEW.updated_at<OLD.updated_at OR OLD.status NOT IN('pending','held') OR NEW.status NOT IN('held','administered','refused','not_given','unavailable','stopped') THEN RAISE EXCEPTION 'immutable eMAR schedule source or invalid transition' USING ERRCODE='23514'; END IF;
 IF NEW.status<>'stopped' AND NOT EXISTS(SELECT 1 FROM care.mar_events e WHERE e.schedule_id=NEW.id AND e.facility_id=NEW.facility_id AND e.status=NEW.status) THEN RAISE EXCEPTION 'schedule outcome needs actual event' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER mar_schedule_guard BEFORE INSERT OR UPDATE ON care.mar_schedules FOR EACH ROW EXECUTE FUNCTION care.mar_schedule_guard();
CREATE FUNCTION care.mar_event_source_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE s care.mar_schedules;v care.mar_verifications;
BEGIN
 IF NEW.kind='routine' THEN
  SELECT * INTO STRICT s FROM care.mar_schedules WHERE id=NEW.schedule_id AND facility_id=NEW.facility_id;
  IF s.encounter_id<>NEW.encounter_id OR s.original_patient_id<>NEW.original_patient_id OR s.status NOT IN('pending','held') OR s.drug_code<>NEW.drug_code OR s.dose<>NEW.dose OR s.dose_unit<>NEW.dose_unit OR s.route<>NEW.route OR s.quantity<>NEW.quantity OR s.quantity_unit<>NEW.quantity_unit THEN RAISE EXCEPTION 'eMAR actual event differs from source schedule' USING ERRCODE='23514'; END IF;
  IF NEW.status='administered' AND s.double_check_required THEN
   IF NEW.verification_id IS NULL THEN RAISE EXCEPTION 'independent check required' USING ERRCODE='23514'; END IF;
   SELECT * INTO STRICT v FROM care.mar_verifications WHERE id=NEW.verification_id AND facility_id=NEW.facility_id;
   IF v.schedule_id<>s.id OR v.schedule_version<>s.version OR v.verified_by=NEW.performed_by OR v.created_at>NEW.actual_at THEN RAISE EXCEPTION 'invalid independent check source' USING ERRCODE='23514'; END IF;
  END IF;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER mar_event_source_guard BEFORE INSERT ON care.mar_events FOR EACH ROW EXECUTE FUNCTION care.mar_event_source_guard();
CREATE FUNCTION care.mar_review_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE e care.mar_events;
BEGIN
 SELECT * INTO STRICT e FROM care.mar_events WHERE id=NEW.event_id AND facility_id=NEW.facility_id;
 IF e.kind<>'emergency' OR e.performed_by=NEW.reviewed_by OR NEW.created_at<e.recorded_at OR EXISTS(SELECT 1 FROM care.mar_reviews r WHERE r.event_id=NEW.event_id AND r.facility_id=NEW.facility_id AND r.order_id<>NEW.order_id) THEN RAISE EXCEPTION 'invalid retrospective review source' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER mar_review_guard BEFORE INSERT ON care.mar_reviews FOR EACH ROW EXECUTE FUNCTION care.mar_review_guard();
CREATE FUNCTION care.mar_evidence_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE e care.mar_events;s care.mar_schedules;
BEGIN
 IF TG_TABLE_NAME='mar_verifications' THEN
  SELECT * INTO STRICT s FROM care.mar_schedules WHERE id=NEW.schedule_id AND facility_id=NEW.facility_id;
  IF s.status NOT IN('pending','held') OR NEW.schedule_version<>s.version THEN RAISE EXCEPTION 'verification source is stale or terminal' USING ERRCODE='23514'; END IF;
 ELSE
  SELECT * INTO STRICT e FROM care.mar_events WHERE id=NEW.event_id AND facility_id=NEW.facility_id;
  IF TG_TABLE_NAME='mar_addenda' AND NEW.original_hash<>e.sha256 THEN RAISE EXCEPTION 'addendum hash differs from original' USING ERRCODE='23514'; END IF;
  IF TG_TABLE_NAME='mar_stock_reconciliations' AND (e.kind<>'emergency' OR e.stock_kind<>'unreconciled' OR e.movement_id IS NOT NULL) THEN RAISE EXCEPTION 'stock reconciliation source differs' USING ERRCODE='23514'; END IF;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER mar_verification_guard BEFORE INSERT ON care.mar_verifications FOR EACH ROW EXECUTE FUNCTION care.mar_evidence_guard();
CREATE TRIGGER mar_addendum_guard BEFORE INSERT ON care.mar_addenda FOR EACH ROW EXECUTE FUNCTION care.mar_evidence_guard();
CREATE TRIGGER mar_stock_reconciliation_guard BEFORE INSERT ON care.mar_stock_reconciliations FOR EACH ROW EXECUTE FUNCTION care.mar_evidence_guard();
GRANT SELECT,INSERT,UPDATE ON care.mar_schedules TO aluraya_runtime;
REVOKE DELETE,TRUNCATE ON care.mar_schedules FROM aluraya_runtime;
GRANT SELECT,INSERT ON care.mar_events,care.mar_verifications,care.mar_reviews,care.mar_addenda,care.mar_stock_reconciliations,care.mar_requests TO aluraya_runtime;
REVOKE UPDATE,DELETE,TRUNCATE ON care.mar_events,care.mar_verifications,care.mar_reviews,care.mar_addenda,care.mar_stock_reconciliations,care.mar_requests FROM aluraya_runtime;
