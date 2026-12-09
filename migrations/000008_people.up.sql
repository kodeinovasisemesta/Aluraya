CREATE SCHEMA people AUTHORIZATION aluraya_migrator;

CREATE TABLE people.staff (
 id uuid PRIMARY KEY,
 facility_id uuid NOT NULL,
 employee_code text NOT NULL,
 name text NOT NULL,
 profession text NOT NULL CHECK (profession IN ('doctor','nurse','midwife','pharmacist','allied_health','administrative')),
 user_id uuid REFERENCES iam.users(id),
 active boolean NOT NULL DEFAULT true,
 version bigint NOT NULL DEFAULT 1 CHECK (version > 0),
 created_by uuid NOT NULL,
 updated_by uuid NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(id,facility_id)
);
CREATE UNIQUE INDEX staff_code_scope ON people.staff(facility_id,lower(employee_code));
CREATE UNIQUE INDEX staff_user_scope ON people.staff(user_id) WHERE user_id IS NOT NULL;

CREATE TABLE people.assignments (
 id uuid PRIMARY KEY,
 facility_id uuid NOT NULL,
 staff_id uuid NOT NULL,
 unit_id uuid NOT NULL,
 effective_from timestamptz NOT NULL,
 effective_until timestamptz,
 active boolean NOT NULL DEFAULT true,
 version bigint NOT NULL DEFAULT 1 CHECK (version > 0),
 created_by uuid NOT NULL,
 updated_by uuid NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(),
 FOREIGN KEY(staff_id,facility_id) REFERENCES people.staff(id,facility_id),
 FOREIGN KEY(facility_id,unit_id) REFERENCES master.organization_nodes(facility_id,id),
 CHECK(effective_until IS NULL OR effective_until > effective_from)
);
CREATE INDEX assignments_staff_unit ON people.assignments(facility_id,staff_id,unit_id);

CREATE TABLE people.credentials (
 id uuid PRIMARY KEY,
 facility_id uuid NOT NULL,
 staff_id uuid NOT NULL,
 document_type text NOT NULL,
 number text NOT NULL,
 issuer text NOT NULL,
 valid_from timestamptz NOT NULL,
 valid_until timestamptz NOT NULL,
 status text NOT NULL DEFAULT 'draft' CHECK(status IN ('draft','submitted','approved','revoked')),
 supersedes_id uuid,
 version bigint NOT NULL DEFAULT 1 CHECK(version > 0),
 created_by uuid NOT NULL,
 prepared_by uuid NOT NULL,
 submitted_by uuid,
 reviewed_by uuid,
 reviewed_at timestamptz,
 revoked_by uuid,
 revoked_at timestamptz,
 review_note text NOT NULL DEFAULT '',
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(id,facility_id),
 UNIQUE(id,facility_id,staff_id),
 FOREIGN KEY(staff_id,facility_id) REFERENCES people.staff(id,facility_id),
 FOREIGN KEY(supersedes_id,facility_id) REFERENCES people.credentials(id,facility_id),
 CHECK(valid_until > valid_from),
 CHECK(reviewed_by IS NULL OR (reviewed_by <> created_by AND reviewed_by <> prepared_by AND reviewed_by <> submitted_by)),
 CHECK(status <> 'submitted' OR submitted_by IS NOT NULL),
 CHECK(status <> 'approved' OR (submitted_by IS NOT NULL AND reviewed_by IS NOT NULL AND reviewed_at IS NOT NULL)),
 CHECK(status <> 'revoked' OR (revoked_by IS NOT NULL AND revoked_at IS NOT NULL AND length(review_note) BETWEEN 10 AND 500))
);
CREATE INDEX credentials_staff_status ON people.credentials(facility_id,staff_id,status,valid_until);

CREATE TABLE people.privileges (
 id uuid PRIMARY KEY,
 facility_id uuid NOT NULL,
 staff_id uuid NOT NULL,
 credential_id uuid NOT NULL,
 unit_id uuid NOT NULL,
 action_code text NOT NULL,
 effective_from timestamptz NOT NULL,
 effective_until timestamptz NOT NULL,
 status text NOT NULL DEFAULT 'draft' CHECK(status IN ('draft','submitted','approved','revoked')),
 supersedes_id uuid,
 version bigint NOT NULL DEFAULT 1 CHECK(version > 0),
 created_by uuid NOT NULL,
 prepared_by uuid NOT NULL,
 submitted_by uuid,
 reviewed_by uuid,
 reviewed_at timestamptz,
 revoked_by uuid,
 revoked_at timestamptz,
 review_note text NOT NULL DEFAULT '',
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(id,facility_id),
 FOREIGN KEY(staff_id,facility_id) REFERENCES people.staff(id,facility_id),
 FOREIGN KEY(credential_id,facility_id,staff_id) REFERENCES people.credentials(id,facility_id,staff_id),
 FOREIGN KEY(facility_id,unit_id) REFERENCES master.organization_nodes(facility_id,id),
 FOREIGN KEY(supersedes_id,facility_id) REFERENCES people.privileges(id,facility_id),
 CHECK(effective_until > effective_from),
 CHECK(reviewed_by IS NULL OR (reviewed_by <> created_by AND reviewed_by <> prepared_by AND reviewed_by <> submitted_by)),
 CHECK(status <> 'submitted' OR submitted_by IS NOT NULL),
 CHECK(status <> 'approved' OR (submitted_by IS NOT NULL AND reviewed_by IS NOT NULL AND reviewed_at IS NOT NULL)),
 CHECK(status <> 'revoked' OR (revoked_by IS NOT NULL AND revoked_at IS NOT NULL AND length(review_note) BETWEEN 10 AND 500))
);
CREATE INDEX privileges_lookup ON people.privileges(facility_id,staff_id,unit_id,action_code,status,effective_until);

GRANT USAGE ON SCHEMA people TO aluraya_runtime;
GRANT SELECT,INSERT,UPDATE ON ALL TABLES IN SCHEMA people TO aluraya_runtime;
REVOKE DELETE,TRUNCATE ON ALL TABLES IN SCHEMA people FROM aluraya_runtime;
