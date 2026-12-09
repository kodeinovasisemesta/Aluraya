CREATE SCHEMA frontdesk AUTHORIZATION aluraya_migrator;
CREATE TABLE frontdesk.schedules (
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,code text NOT NULL,name text NOT NULL,
 unit_id uuid NOT NULL,doctor_staff_id uuid NOT NULL,action_code text NOT NULL,
 starts_at timestamptz NOT NULL,ends_at timestamptz NOT NULL,
 quota integer NOT NULL CHECK(quota BETWEEN 1 AND 500),
 status text NOT NULL DEFAULT 'draft' CHECK(status IN ('draft','published','suspended','cancelled')),
 version bigint NOT NULL DEFAULT 1 CHECK(version>0),
 unit_snapshot jsonb NOT NULL CHECK(jsonb_typeof(unit_snapshot)='object'),
 doctor_snapshot jsonb NOT NULL CHECK(jsonb_typeof(doctor_snapshot)='object'),
 change_reason text NOT NULL DEFAULT '',published_at timestamptz,
 created_by uuid NOT NULL REFERENCES iam.users(id),updated_by uuid NOT NULL REFERENCES iam.users(id),
 created_at timestamptz NOT NULL DEFAULT now(),updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(id,facility_id),CHECK(ends_at>starts_at AND ends_at<=starts_at+interval '24 hours'),
 CHECK(status<>'published' OR published_at IS NOT NULL),
 FOREIGN KEY(unit_id,facility_id) REFERENCES master.organization_nodes(id,facility_id),
 FOREIGN KEY(doctor_staff_id,facility_id) REFERENCES people.staff(id,facility_id)
);
CREATE UNIQUE INDEX schedule_code ON frontdesk.schedules(facility_id,lower(code));
CREATE INDEX schedule_day ON frontdesk.schedules(facility_id,starts_at,unit_id,status);
CREATE INDEX schedule_doctor ON frontdesk.schedules(facility_id,doctor_staff_id,starts_at,ends_at) WHERE status='published';
CREATE TABLE frontdesk.schedule_revisions (
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,schedule_id uuid NOT NULL,
 version bigint NOT NULL CHECK(version>0),snapshot jsonb NOT NULL CHECK(jsonb_typeof(snapshot)='object'),
 actor_id uuid NOT NULL REFERENCES iam.users(id),reason text NOT NULL DEFAULT '',created_at timestamptz NOT NULL DEFAULT now(),
 FOREIGN KEY(schedule_id,facility_id) REFERENCES frontdesk.schedules(id,facility_id),UNIQUE(schedule_id,version)
);
CREATE TABLE frontdesk.leaves (
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,doctor_staff_id uuid NOT NULL,
 starts_at timestamptz NOT NULL,ends_at timestamptz NOT NULL,reason text NOT NULL CHECK(length(trim(reason)) BETWEEN 10 AND 1000),
 status text NOT NULL DEFAULT 'active' CHECK(status IN ('active','revoked')),version bigint NOT NULL DEFAULT 1 CHECK(version>0),
 created_by uuid NOT NULL REFERENCES iam.users(id),revoked_by uuid REFERENCES iam.users(id),revoked_at timestamptz,revoke_reason text,
 created_at timestamptz NOT NULL DEFAULT now(),updated_at timestamptz NOT NULL DEFAULT now(),UNIQUE(id,facility_id),
 FOREIGN KEY(doctor_staff_id,facility_id) REFERENCES people.staff(id,facility_id),
 CHECK(ends_at>starts_at AND ends_at<=starts_at+interval '366 days'),
 CHECK(status<>'revoked' OR (revoked_by IS NOT NULL AND revoked_at IS NOT NULL AND length(trim(revoke_reason))>=10))
);
CREATE INDEX active_leave ON frontdesk.leaves(facility_id,doctor_staff_id,starts_at,ends_at) WHERE status='active';
GRANT USAGE ON SCHEMA frontdesk TO aluraya_runtime;
GRANT SELECT,INSERT,UPDATE ON frontdesk.schedules,frontdesk.leaves TO aluraya_runtime;
GRANT SELECT,INSERT ON frontdesk.schedule_revisions TO aluraya_runtime;
REVOKE UPDATE,DELETE,TRUNCATE ON frontdesk.schedule_revisions FROM aluraya_runtime;
REVOKE DELETE,TRUNCATE ON frontdesk.schedules,frontdesk.leaves FROM aluraya_runtime;
