CREATE TABLE emr.diagnostic_results (
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,order_id uuid NOT NULL,encounter_id uuid NOT NULL,
 source_domain text NOT NULL CHECK(source_domain IN ('diagnostics.lab','diagnostics.radiology')),
 source_key text NOT NULL,source_revision bigint NOT NULL CHECK(source_revision>0),
 payload_hash text NOT NULL CHECK(length(payload_hash)=64),payload jsonb NOT NULL CHECK(jsonb_typeof(payload)='object'),
 actor_id uuid NOT NULL REFERENCES iam.users(id),received_at timestamptz NOT NULL,
 UNIQUE(facility_id,source_domain,source_key,source_revision),
 FOREIGN KEY(order_id,facility_id) REFERENCES emr.orders(id,facility_id),
 FOREIGN KEY(encounter_id,facility_id) REFERENCES frontdesk.encounters(id,facility_id)
);
CREATE INDEX emr_diagnostic_context ON emr.diagnostic_results(facility_id,encounter_id,received_at DESC,id);
GRANT SELECT,INSERT ON emr.diagnostic_results TO aluraya_runtime;
REVOKE UPDATE,DELETE,TRUNCATE ON emr.diagnostic_results FROM aluraya_runtime;
CREATE TABLE revenue.performed_examination_receipts (
 facility_id uuid NOT NULL,source_domain text NOT NULL CHECK(source_domain IN ('diagnostics.lab','diagnostics.radiology')),
 source_key text NOT NULL,payload_hash text NOT NULL,result jsonb NOT NULL,created_at timestamptz NOT NULL,
 PRIMARY KEY(facility_id,source_domain,source_key)
);
GRANT SELECT,INSERT ON revenue.performed_examination_receipts TO aluraya_runtime;
REVOKE UPDATE,DELETE,TRUNCATE ON revenue.performed_examination_receipts FROM aluraya_runtime;
