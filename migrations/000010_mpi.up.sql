CREATE SCHEMA mpi AUTHORIZATION aluraya_migrator;

CREATE TABLE mpi.mrn_counters (
 facility_id uuid PRIMARY KEY,
 next_value bigint NOT NULL CHECK(next_value > 0)
);
CREATE TABLE mpi.patients (
 id uuid PRIMARY KEY,
 facility_id uuid NOT NULL,
 mrn text NOT NULL,
 name text NOT NULL CHECK(length(name) BETWEEN 2 AND 200),
 birth_date date,
 sex text NOT NULL CHECK(sex IN ('male','female','other','unknown')),
 identity_status text NOT NULL CHECK(identity_status IN ('temporary','unverified','verified')),
 identity_kind text NOT NULL CHECK(identity_kind IN ('known','unknown','infant')),
 infant_of_patient_id uuid,
 phone text NOT NULL DEFAULT '',
 email text NOT NULL DEFAULT '',
 address text NOT NULL DEFAULT '',
 verification_source text NOT NULL CHECK(verification_source IN ('document_seen','patient_statement','referral_document','unknown')),
 evidence_note text NOT NULL DEFAULT '',
 verified_by uuid REFERENCES iam.users(id),
 verified_at timestamptz,
 status text NOT NULL DEFAULT 'active' CHECK(status IN ('active','merged')),
 merged_into uuid,
 version bigint NOT NULL DEFAULT 1 CHECK(version>0),
 created_by uuid NOT NULL REFERENCES iam.users(id),
 updated_by uuid NOT NULL REFERENCES iam.users(id),
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(id,facility_id), UNIQUE(facility_id,mrn),
 FOREIGN KEY(merged_into,facility_id) REFERENCES mpi.patients(id,facility_id),
 FOREIGN KEY(infant_of_patient_id,facility_id) REFERENCES mpi.patients(id,facility_id),
 CHECK(merged_into IS NULL OR merged_into<>id),
 CHECK(infant_of_patient_id IS NULL OR infant_of_patient_id<>id),
 CHECK((status='active' AND merged_into IS NULL) OR (status='merged' AND merged_into IS NOT NULL)),
 CHECK(identity_kind<>'unknown' OR identity_status='temporary'),
 CHECK(identity_status<>'verified' OR (verification_source<>'unknown' AND verified_by IS NOT NULL AND verified_at IS NOT NULL AND length(evidence_note)>=5))
);
CREATE INDEX patients_demographic ON mpi.patients(facility_id,lower(name),birth_date);
CREATE INDEX patients_alias ON mpi.patients(facility_id,merged_into);
CREATE TABLE mpi.identifiers (
 id uuid PRIMARY KEY,
 facility_id uuid NOT NULL,
 patient_id uuid NOT NULL,
 system text NOT NULL,
 value text NOT NULL,
 normalized_value text NOT NULL,
 active boolean NOT NULL DEFAULT true,
 verified_at timestamptz,
 created_by uuid NOT NULL REFERENCES iam.users(id),
 created_at timestamptz NOT NULL DEFAULT now(),
 retired_at timestamptz,
 FOREIGN KEY(patient_id,facility_id) REFERENCES mpi.patients(id,facility_id)
);
CREATE UNIQUE INDEX identifier_current_claim ON mpi.identifiers(facility_id,system,normalized_value) WHERE active;
CREATE INDEX identifier_patient ON mpi.identifiers(facility_id,patient_id,active);
CREATE TABLE mpi.related_people (
 id uuid PRIMARY KEY,
 facility_id uuid NOT NULL,
 patient_id uuid NOT NULL,
 name text NOT NULL,
 relationship text NOT NULL,
 related_patient_id uuid,
 phone text NOT NULL DEFAULT '',
 email text NOT NULL DEFAULT '',
 evidence_type text NOT NULL,
 evidence_reference text NOT NULL,
 valid_from timestamptz NOT NULL,
 valid_until timestamptz,
 active boolean NOT NULL DEFAULT true,
 created_by uuid NOT NULL REFERENCES iam.users(id),
 created_at timestamptz NOT NULL DEFAULT now(),
 retired_at timestamptz,
 FOREIGN KEY(patient_id,facility_id) REFERENCES mpi.patients(id,facility_id),
 FOREIGN KEY(related_patient_id,facility_id) REFERENCES mpi.patients(id,facility_id),
 CHECK(valid_until IS NULL OR valid_until>valid_from),
 CHECK(related_patient_id IS NULL OR related_patient_id<>patient_id)
);
CREATE INDEX related_patient ON mpi.related_people(facility_id,patient_id,active);
CREATE TABLE mpi.snapshots (
 id uuid PRIMARY KEY,
 facility_id uuid NOT NULL,
 patient_id uuid NOT NULL,
 version bigint NOT NULL,
 payload jsonb NOT NULL,
 kind text NOT NULL,
 reason text NOT NULL,
 actor_id uuid NOT NULL REFERENCES iam.users(id),
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(patient_id,version),
 FOREIGN KEY(patient_id,facility_id) REFERENCES mpi.patients(id,facility_id)
);
CREATE TABLE mpi.corrections (
 id uuid PRIMARY KEY,
 facility_id uuid NOT NULL,
 patient_id uuid NOT NULL,
 base_version bigint NOT NULL,
 version bigint NOT NULL DEFAULT 1 CHECK(version>0),
 status text NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','approved','rejected')),
 reason text NOT NULL CHECK(length(reason) BETWEEN 10 AND 500),
 verification_source text NOT NULL,
 evidence_note text NOT NULL DEFAULT '',
 patch jsonb NOT NULL,
 proposed_by uuid NOT NULL REFERENCES iam.users(id),
 reviewed_by uuid REFERENCES iam.users(id),
 review_note text NOT NULL DEFAULT '',
 created_at timestamptz NOT NULL DEFAULT now(),
 reviewed_at timestamptz,
 FOREIGN KEY(patient_id,facility_id) REFERENCES mpi.patients(id,facility_id),
 CHECK(reviewed_by IS NULL OR reviewed_by<>proposed_by),
 CHECK(status='pending' OR (reviewed_by IS NOT NULL AND reviewed_at IS NOT NULL))
);
CREATE INDEX correction_queue ON mpi.corrections(facility_id,status,created_at);
CREATE TABLE mpi.registrations (
 id uuid PRIMARY KEY,
 facility_id uuid NOT NULL,
 key_hash text NOT NULL,
 payload_hash text NOT NULL,
 patient_id uuid NOT NULL,
 response jsonb NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(facility_id,key_hash),
 FOREIGN KEY(patient_id,facility_id) REFERENCES mpi.patients(id,facility_id)
);
GRANT USAGE ON SCHEMA mpi TO aluraya_runtime;
GRANT SELECT,INSERT,UPDATE ON mpi.mrn_counters,mpi.patients,mpi.identifiers,mpi.related_people,mpi.corrections TO aluraya_runtime;
GRANT SELECT,INSERT ON mpi.snapshots,mpi.registrations TO aluraya_runtime;
REVOKE UPDATE,DELETE,TRUNCATE ON mpi.snapshots,mpi.registrations FROM aluraya_runtime;
REVOKE DELETE,TRUNCATE ON mpi.mrn_counters,mpi.patients,mpi.identifiers,mpi.related_people,mpi.corrections FROM aluraya_runtime;
