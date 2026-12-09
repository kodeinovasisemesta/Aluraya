CREATE TABLE emr.outpatient_completions (
 id uuid PRIMARY KEY,
 facility_id uuid NOT NULL,
 encounter_id uuid NOT NULL,
 original_patient_id uuid NOT NULL,
 patient_version bigint NOT NULL CHECK(patient_version > 0),
 encounter_version bigint NOT NULL CHECK(encounter_version > 0),
 document_id uuid NOT NULL,
 document_sha256 text NOT NULL CHECK(length(document_sha256)=64),
 review_hash text NOT NULL CHECK(length(review_hash)=64),
 reviewed_snapshot jsonb NOT NULL CHECK(jsonb_typeof(reviewed_snapshot)='object'),
 followup_instructions text NOT NULL DEFAULT '' CHECK(length(followup_instructions)<=4000),
 responsible_user_id uuid NOT NULL REFERENCES iam.users(id),
 completed_at timestamptz NOT NULL,
 UNIQUE(encounter_id,facility_id),
 FOREIGN KEY(encounter_id,facility_id) REFERENCES frontdesk.encounters(id,facility_id),
 FOREIGN KEY(document_id,facility_id) REFERENCES emr.documents(id,facility_id)
);
GRANT SELECT,INSERT ON emr.outpatient_completions TO aluraya_runtime;
REVOKE UPDATE,DELETE,TRUNCATE ON emr.outpatient_completions FROM aluraya_runtime;
