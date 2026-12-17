-- Each version contains the full time record for that decision. Rejection of a
-- correction restores the previously approved times, preserving both versions.
CREATE TABLE people.payroll_locks (
 facility_id uuid NOT NULL, period_start date NOT NULL CHECK (extract(day FROM period_start)=1),
 PRIMARY KEY(facility_id,period_start)
);
CREATE TABLE people.shift_events (
 shift_id uuid NOT NULL, facility_id uuid NOT NULL, version bigint NOT NULL CHECK (version>0),
 assignment_id uuid NOT NULL REFERENCES people.assignments(id),
 staff_id uuid NOT NULL, unit_id uuid NOT NULL,
 starts_at timestamptz NOT NULL, ends_at timestamptz NOT NULL,
 work_date date GENERATED ALWAYS AS ((starts_at AT TIME ZONE 'Asia/Jakarta')::date) STORED,
 action text NOT NULL CHECK(action IN ('request','approve','reject','record')),
 status text NOT NULL CHECK(status IN ('requested','published','pending','approved','rejected')),
 attendance_status text NOT NULL CHECK(attendance_status IN ('pending','present','leave','absent')),
 clock_in timestamptz, clock_out timestamptz,
 paid_minutes integer NOT NULL CHECK(paid_minutes BETWEEN 0 AND 1440),
 overtime_minutes integer NOT NULL CHECK(overtime_minutes BETWEEN 0 AND 1440),
 created_by uuid NOT NULL REFERENCES iam.users(id), actor_id uuid NOT NULL REFERENCES iam.users(id),
 created_at timestamptz NOT NULL DEFAULT statement_timestamp(),
 reason text NOT NULL CHECK(length(btrim(reason)) BETWEEN 10 AND 200),
 evidence_ref text NOT NULL CHECK(length(btrim(evidence_ref)) BETWEEN 10 AND 200),
 idempotency_key text NOT NULL CHECK(length(btrim(idempotency_key)) BETWEEN 8 AND 128),
 payload_hash bytea NOT NULL CHECK(octet_length(payload_hash)=32),
 PRIMARY KEY(shift_id,version), UNIQUE(facility_id,actor_id,idempotency_key),
 FOREIGN KEY(staff_id,facility_id) REFERENCES people.staff(id,facility_id),
 FOREIGN KEY(unit_id,facility_id) REFERENCES master.organization_nodes(id,facility_id),
 CHECK(starts_at < ends_at AND ends_at-starts_at<=interval '24 hours'
       AND date_trunc('minute',starts_at)=starts_at AND date_trunc('minute',ends_at)=ends_at),
 CHECK((status IN ('pending','approved'))=(attendance_status<>'pending')),
 CHECK((attendance_status='present' AND clock_in IS NOT NULL AND clock_out IS NOT NULL
        AND date_trunc('minute',clock_in)=clock_in AND date_trunc('minute',clock_out)=clock_out
        AND clock_out>clock_in AND clock_out-clock_in<=interval '24 hours' AND clock_out<=created_at
        AND paid_minutes>0 AND paid_minutes=extract(epoch FROM least(ends_at,clock_out)-greatest(starts_at,clock_in))/60
        AND paid_minutes+overtime_minutes=extract(epoch FROM clock_out-clock_in)/60)
    OR (attendance_status<>'present' AND clock_in IS NULL AND clock_out IS NULL AND paid_minutes=0 AND overtime_minutes=0))
);
CREATE INDEX shift_events_facility ON people.shift_events(facility_id,work_date,staff_id,shift_id,version DESC);
CREATE INDEX shift_events_staff ON people.shift_events(facility_id,staff_id,shift_id,version DESC);
CREATE VIEW people.current_shifts AS
 SELECT e.* FROM people.shift_events e WHERE NOT EXISTS (
 SELECT FROM people.shift_events newer WHERE newer.shift_id=e.shift_id AND newer.version>e.version);

CREATE VIEW people.payroll_attendance AS
 SELECT facility_id,staff_id,work_date,status='approved' AS ready,
   CASE WHEN status='approved' THEN paid_minutes ELSE 0 END AS paid_minutes,
   CASE WHEN status='approved' THEN overtime_minutes ELSE 0 END AS overtime_minutes,
   CASE WHEN status='approved' THEN attendance_status ELSE 'pending' END AS status,shift_id,version
 FROM people.current_shifts WHERE status<>'rejected';

-- Serialize with payroll capture. A pending correction keeps both the proposed
-- hours and the prior approved hours unavailable to any other shift.
CREATE FUNCTION people.guard_shift_event() RETURNS trigger LANGUAGE plpgsql
 SET search_path=pg_catalog,pg_temp AS $$
DECLARE
 prior people.shift_events%ROWTYPE;
 approved people.shift_events%ROWTYPE;
 first_at timestamptz;
 last_at timestamptz;
BEGIN
 IF current_setting('transaction_isolation')<>'read committed' THEN
   RAISE EXCEPTION 'current roster required' USING ERRCODE='23514';
 END IF;
 PERFORM pg_advisory_xact_lock(hashtextextended('people-payroll:'||NEW.facility_id::text,0));
 IF EXISTS (SELECT FROM people.payroll_locks WHERE facility_id=NEW.facility_id
            AND period_start=date_trunc('month',NEW.starts_at AT TIME ZONE 'Asia/Jakarta')::date) THEN
   RAISE EXCEPTION 'payroll period locked' USING ERRCODE='23514',CONSTRAINT='attendance_locked';
 END IF;
 SELECT * INTO prior FROM people.shift_events WHERE shift_id=NEW.shift_id ORDER BY version DESC LIMIT 1;
 IF NEW.action='request' THEN
   IF FOUND OR NEW.version<>1 OR NEW.actor_id<>NEW.created_by THEN
     RAISE EXCEPTION 'invalid shift request' USING ERRCODE='23514';
   END IF;
   NEW.status:='requested';
   NEW.attendance_status:='pending';
   NEW.clock_in:=NULL;
   NEW.clock_out:=NULL;
 ELSE
   IF NOT FOUND OR prior.version+1<>NEW.version OR
     (prior.facility_id,prior.staff_id,prior.unit_id,prior.assignment_id,prior.starts_at,prior.ends_at,prior.created_by)
     IS DISTINCT FROM
     (NEW.facility_id,NEW.staff_id,NEW.unit_id,NEW.assignment_id,NEW.starts_at,NEW.ends_at,NEW.created_by) THEN
     RAISE EXCEPTION 'shift changed' USING ERRCODE='23514';
   END IF;
   IF NEW.action='record' THEN
     IF prior.status NOT IN ('published','approved') THEN
       RAISE EXCEPTION 'publish before record' USING ERRCODE='23514';
     END IF;
     NEW.status:='pending';
   ELSE
     IF prior.status NOT IN ('requested','pending') OR prior.actor_id=NEW.actor_id THEN
       RAISE EXCEPTION 'invalid review' USING ERRCODE='23514';
     END IF;
     IF NEW.action='approve' THEN
       NEW.status:=CASE WHEN prior.status='requested' THEN 'published' ELSE 'approved' END;
       NEW.attendance_status:=prior.attendance_status;
       NEW.clock_in:=prior.clock_in;
       NEW.clock_out:=prior.clock_out;
     ELSE
       SELECT * INTO approved FROM people.shift_events WHERE shift_id=NEW.shift_id AND status='approved'
         ORDER BY version DESC LIMIT 1;
       NEW.status:=CASE WHEN prior.status='requested' THEN 'rejected' WHEN FOUND THEN 'approved' ELSE 'published' END;
       NEW.attendance_status:=coalesce(approved.attendance_status,'pending');
       NEW.clock_in:=approved.clock_in;
       NEW.clock_out:=approved.clock_out;
     END IF;
   END IF;
 END IF;
 first_at:=least(NEW.starts_at,NEW.clock_in);
 last_at:=greatest(NEW.ends_at,NEW.clock_out);
 NEW.paid_minutes:=0;
 NEW.overtime_minutes:=0;
 IF NEW.attendance_status='present' THEN
   NEW.paid_minutes:=extract(epoch FROM least(NEW.ends_at,NEW.clock_out)-greatest(NEW.starts_at,NEW.clock_in))/60;
   NEW.overtime_minutes:=extract(epoch FROM NEW.clock_out-NEW.clock_in)/60-NEW.paid_minutes;
 END IF;
 IF NEW.action<>'reject' THEN
   IF NOT EXISTS (SELECT FROM people.assignments a JOIN people.staff s ON s.id=a.staff_id
     JOIN master.organization_nodes n ON n.id=a.unit_id
     WHERE a.id=NEW.assignment_id AND a.facility_id=NEW.facility_id AND a.staff_id=NEW.staff_id
       AND a.unit_id=NEW.unit_id AND a.active AND s.active AND n.kind='unit' AND n.active
       AND a.effective_from<=first_at AND (a.effective_until IS NULL OR a.effective_until>=last_at)
     FOR SHARE OF s,a,n) THEN
     RAISE EXCEPTION 'invalid assignment' USING ERRCODE='23514',CONSTRAINT='attendance_assignment';
   END IF;
   IF EXISTS (SELECT FROM people.current_shifts x
     LEFT JOIN LATERAL (SELECT z.clock_in,z.clock_out FROM people.shift_events z
       WHERE z.shift_id=x.shift_id AND z.status='approved' ORDER BY z.version DESC LIMIT 1
     ) baseline ON x.status='pending'
     WHERE x.facility_id=NEW.facility_id AND x.staff_id=NEW.staff_id AND x.shift_id<>NEW.shift_id
       AND x.status<>'rejected' AND least(x.starts_at,x.clock_in,baseline.clock_in)<last_at
       AND greatest(x.ends_at,x.clock_out,baseline.clock_out)>first_at) THEN
     RAISE EXCEPTION 'overlapping shift' USING ERRCODE='23514',CONSTRAINT='attendance_overlap';
   END IF;
 END IF;
 RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION people.guard_shift_event() FROM PUBLIC;
CREATE TRIGGER guard_shift_event BEFORE INSERT ON people.shift_events FOR EACH ROW
 EXECUTE FUNCTION people.guard_shift_event();
REVOKE ALL ON people.shift_events,people.current_shifts,people.payroll_locks,people.payroll_attendance
 FROM PUBLIC,aluraya_runtime;
GRANT SELECT,INSERT ON people.payroll_locks TO aluraya_runtime;
GRANT SELECT,INSERT ON people.shift_events TO aluraya_runtime;
GRANT SELECT ON people.current_shifts,people.payroll_attendance TO aluraya_runtime;
