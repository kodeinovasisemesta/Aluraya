ALTER TABLE supply.movements DROP CONSTRAINT movements_kind_check;
ALTER TABLE supply.movements ADD CONSTRAINT movements_kind_check CHECK(kind IN('opening','receipt','transfer_out','transfer_in','issue','return','adjustment','destruction'));
ALTER TABLE supply.movements ADD CONSTRAINT destruction_negative CHECK(kind<>'destruction' OR delta<0);
CREATE TABLE revenue.dispensed_drug_receipts(
 facility_id uuid NOT NULL,source_key text NOT NULL,payload_hash text NOT NULL,result jsonb NOT NULL,created_at timestamptz NOT NULL,
 PRIMARY KEY(facility_id,source_key),CHECK(jsonb_typeof(result)='object')
);
GRANT SELECT,INSERT ON revenue.dispensed_drug_receipts TO aluraya_runtime;
REVOKE UPDATE,DELETE,TRUNCATE ON revenue.dispensed_drug_receipts FROM aluraya_runtime;
CREATE TABLE quality.adverse_sources(
 facility_id uuid NOT NULL,source_key text NOT NULL,payload_hash text NOT NULL,patient_id uuid NOT NULL,encounter_id uuid NOT NULL,
 result jsonb NOT NULL,created_at timestamptz NOT NULL,PRIMARY KEY(facility_id,source_key),CHECK(jsonb_typeof(result)='object'),
 FOREIGN KEY(encounter_id,facility_id) REFERENCES frontdesk.encounters(id,facility_id)
);
GRANT SELECT,INSERT ON quality.adverse_sources TO aluraya_runtime;
REVOKE UPDATE,DELETE,TRUNCATE ON quality.adverse_sources FROM aluraya_runtime;
