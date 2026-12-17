-- Monthly payroll. The only table exposed to Finance is an aggregate projection.
-- No reassignment of existing accounts and no payroll grants for administrators.
INSERT INTO iam.roles(code,name,description,base_role,system,sort_order) VALUES
 ('hr_maker','SDM — petugas','Mengusulkan shift, presensi, izin dan koreksi.','hr_maker',true,90),
 ('hr_reviewer','SDM — pemeriksa','Meninjau jadwal dan presensi petugas lain.','hr_reviewer',true,91),
 ('payroll_maker','Payroll — petugas','Menyiapkan komponen, perhitungan dan slip.','payroll_maker',true,92),
 ('payroll_reviewer','Payroll — pemeriksa','Memeriksa dan mengesahkan perhitungan payroll.','payroll_reviewer',true,93);

CREATE TABLE people.payroll_runs (
 id uuid PRIMARY KEY, facility_id uuid NOT NULL, UNIQUE(id,facility_id),
 period_start date NOT NULL CHECK(extract(day FROM period_start)=1),
 run_number text NOT NULL, UNIQUE(facility_id,run_number),
 version bigint NOT NULL CHECK(version>0), UNIQUE(facility_id,period_start,version),
 status text NOT NULL DEFAULT 'draft' CHECK(status IN ('draft','approved','returned','superseded')),
 input_hash text NOT NULL CHECK(input_hash ~ '^[0-9a-f]{64}$'),
 formula_version text NOT NULL CHECK(formula_version='IDR-MIN-1'),
 staff_count integer NOT NULL CHECK(staff_count BETWEEN 1 AND 1000),
 gross numeric(16,0) NOT NULL CHECK(gross>0 AND gross<'Infinity'::numeric),
 deductions numeric(16,0) NOT NULL CHECK(deductions>=0 AND deductions<gross),
 net numeric(16,0) GENERATED ALWAYS AS (gross-deductions) STORED,
 evidence_ref text NOT NULL CHECK(length(btrim(evidence_ref)) BETWEEN 10 AND 200),
 created_by uuid NOT NULL REFERENCES iam.users(id), created_at timestamptz NOT NULL DEFAULT statement_timestamp(),
 reviewed_by uuid REFERENCES iam.users(id), reviewed_at timestamptz, review_ref text,
 CHECK(reviewed_by<>created_by),
 CHECK(num_nonnulls(reviewed_by,reviewed_at,review_ref) IN (0,3)),
 CHECK(review_ref IS NULL OR length(btrim(review_ref)) BETWEEN 10 AND 200),
 CHECK(status='superseded' OR (status='draft')=(reviewed_by IS NULL))
);
CREATE UNIQUE INDEX payroll_one_current ON people.payroll_runs(facility_id,period_start)
 WHERE status<>'superseded';

CREATE TABLE people.payroll_lines (
 facility_id uuid NOT NULL, run_id uuid NOT NULL, staff_id uuid NOT NULL,
 PRIMARY KEY(run_id,staff_id),
 FOREIGN KEY(run_id,facility_id) REFERENCES people.payroll_runs(id,facility_id),
 FOREIGN KEY(staff_id,facility_id) REFERENCES people.staff(id,facility_id),
 employee_code text NOT NULL, staff_name text NOT NULL,
 shift_count integer NOT NULL CHECK(shift_count>0),
 shift_versions jsonb NOT NULL CHECK(jsonb_typeof(shift_versions)='array' AND jsonb_array_length(shift_versions)=shift_count),
 paid_minutes integer NOT NULL CHECK(paid_minutes>=0), overtime_minutes integer NOT NULL CHECK(overtime_minutes>=0),
 base_pay numeric(16,0) NOT NULL CHECK(base_pay>=0),
 minute_rate numeric(16,0) NOT NULL CHECK(minute_rate>=0),
 overtime_rate numeric(16,0) NOT NULL CHECK(overtime_rate>=0),
 service_fee numeric(16,0) NOT NULL CHECK(service_fee>=0), service_ref text NOT NULL,
 deductions numeric(16,0) NOT NULL CHECK(deductions>=0),
 gross numeric(16,0) NOT NULL CHECK(gross=base_pay+minute_rate*paid_minutes+overtime_rate*overtime_minutes+service_fee
   AND gross>deductions AND gross<'Infinity'::numeric),
 net numeric(16,0) GENERATED ALWAYS AS (gross-deductions) STORED,
 CHECK((service_fee=0 AND service_ref='') OR (service_fee>0 AND service_ref ~ '^[A-Z0-9][A-Z0-9._/-]{2,63}$'))
);
CREATE UNIQUE INDEX payroll_line_service ON people.payroll_lines(run_id,service_ref) WHERE service_ref<>'';
CREATE INDEX payroll_service_history ON people.payroll_lines(facility_id,service_ref) WHERE service_ref<>'';

CREATE TABLE people.payroll_requests (
 facility_id uuid NOT NULL, actor_id uuid NOT NULL REFERENCES iam.users(id), request_key text NOT NULL CHECK(length(request_key) BETWEEN 8 AND 128),
 payload_hash text NOT NULL, run_id uuid NOT NULL,
 PRIMARY KEY(facility_id,actor_id,request_key),
 FOREIGN KEY(run_id,facility_id) REFERENCES people.payroll_runs(id,facility_id)
);

CREATE VIEW people.payroll_payables AS
 SELECT id,facility_id,run_number,period_start,(period_start+interval '1 month -1 day')::date AS period_end,
   gross::numeric(20,4) AS gross,deductions::numeric(20,4) AS deductions,net::numeric(20,4) AS net,
   created_by,reviewed_by AS approved_by,reviewed_at AS approved_at
 FROM people.payroll_runs WHERE status='approved';

-- A final approval is immutable. A returned period may be edited by HR;
-- only the next separately numbered calculation can then be approved.
CREATE FUNCTION people.guard_payroll() RETURNS trigger LANGUAGE plpgsql
 SET search_path=pg_catalog,pg_temp AS $$
BEGIN
 IF TG_TABLE_NAME='payroll_locks' THEN
   IF EXISTS (SELECT FROM people.payroll_runs r WHERE r.facility_id=OLD.facility_id AND r.period_start=OLD.period_start AND r.status IN ('draft','approved')) THEN
     RAISE EXCEPTION 'payroll remains locked' USING ERRCODE='23514';
   END IF;
   RETURN OLD;
 ELSIF TG_TABLE_NAME='payroll_lines' THEN
   IF NOT EXISTS (SELECT FROM people.payroll_runs r WHERE r.id=NEW.run_id AND r.status='draft') THEN
     RAISE EXCEPTION 'sealed payroll' USING ERRCODE='23514';
   END IF;
   RETURN NEW;
 END IF;
 IF TG_OP='INSERT' THEN
   IF NEW.status<>'draft' OR NEW.version<>(SELECT coalesce(max(version),0)+1 FROM people.payroll_runs
        WHERE facility_id=NEW.facility_id AND period_start=NEW.period_start) THEN
     RAISE EXCEPTION 'invalid initial payroll' USING ERRCODE='23514';
   END IF;
 ELSIF NEW.status='superseded' THEN
   IF OLD.status NOT IN ('draft','returned') OR (NEW.reviewed_by,NEW.reviewed_at,NEW.review_ref)
     IS DISTINCT FROM (OLD.reviewed_by,OLD.reviewed_at,OLD.review_ref) THEN
     RAISE EXCEPTION 'invalid revision' USING ERRCODE='23514';
   END IF;
   RETURN NEW;
 ELSIF OLD.status<>'draft' OR NEW.status NOT IN ('approved','returned') OR EXISTS (
      SELECT FROM people.payroll_runs r WHERE r.facility_id=NEW.facility_id AND r.period_start=NEW.period_start AND r.created_by=NEW.reviewed_by
 ) THEN
   RAISE EXCEPTION 'invalid payroll decision' USING ERRCODE='23514';
 END IF;
 IF NOT EXISTS(SELECT FROM people.payroll_locks WHERE facility_id=NEW.facility_id AND period_start=NEW.period_start) THEN
   RAISE EXCEPTION 'unlocked payroll' USING ERRCODE='23514';
 END IF;
 IF NEW.status='approved' AND NOT EXISTS (
   SELECT FROM people.payroll_lines WHERE run_id=NEW.id
   HAVING count(*)=NEW.staff_count AND sum(gross)=NEW.gross AND sum(deductions)=NEW.deductions
 ) THEN RAISE EXCEPTION 'unbalanced payroll' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER payroll_control BEFORE INSERT OR UPDATE ON people.payroll_runs
 FOR EACH ROW EXECUTE FUNCTION people.guard_payroll();
CREATE TRIGGER payroll_line_control BEFORE INSERT ON people.payroll_lines
 FOR EACH ROW EXECUTE FUNCTION people.guard_payroll();
CREATE TRIGGER payroll_unlock BEFORE DELETE ON people.payroll_locks
 FOR EACH ROW EXECUTE FUNCTION people.guard_payroll();
REVOKE ALL ON FUNCTION people.guard_payroll() FROM PUBLIC;
REVOKE ALL ON people.payroll_runs, people.payroll_lines, people.payroll_requests, people.payroll_payables FROM PUBLIC, aluraya_runtime;
GRANT SELECT,INSERT ON people.payroll_runs, people.payroll_lines, people.payroll_requests TO aluraya_runtime;
GRANT UPDATE(status,reviewed_by,reviewed_at,review_ref) ON people.payroll_runs TO aluraya_runtime;
GRANT SELECT ON people.payroll_payables TO aluraya_runtime;
GRANT DELETE ON people.payroll_locks TO aluraya_runtime;
