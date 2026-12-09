CREATE TABLE revenue.charges (
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,kind text NOT NULL CHECK(kind IN ('charge','reversal')),
 quote_id uuid NOT NULL,source_domain text NOT NULL,source_key text NOT NULL,source_revision bigint NOT NULL CHECK(source_revision>0),component_key text NOT NULL,event_kind text NOT NULL CHECK(event_kind IN ('performed_procedure','performed_examination','dispensed_drug','occupied_room','completed_support','completed_package')),
 synthetic boolean NOT NULL,payload_hash text NOT NULL,request_key text NOT NULL DEFAULT '',
 original_patient_id uuid NOT NULL,canonical_patient_id uuid NOT NULL,patient_snapshot jsonb NOT NULL,price_snapshot jsonb NOT NULL,
 currency text NOT NULL CHECK(currency='IDR'),quantity numeric(20,4) NOT NULL,net_amount numeric(20,4) NOT NULL,patient_amount numeric(20,4) NOT NULL,payer_amount numeric(20,4) NOT NULL,
 finance_intent_id uuid NOT NULL,reversal_of_id uuid,reason text NOT NULL DEFAULT '',created_by uuid NOT NULL REFERENCES iam.users(id),created_at timestamptz NOT NULL,
 UNIQUE(id,facility_id),FOREIGN KEY(reversal_of_id,facility_id) REFERENCES revenue.charges(id,facility_id),
 FOREIGN KEY(original_patient_id,facility_id) REFERENCES mpi.patients(id,facility_id),FOREIGN KEY(canonical_patient_id,facility_id) REFERENCES mpi.patients(id,facility_id),
 CHECK(quantity NOT IN ('NaN'::numeric,'Infinity'::numeric,'-Infinity'::numeric) AND net_amount NOT IN ('NaN'::numeric,'Infinity'::numeric,'-Infinity'::numeric) AND patient_amount NOT IN ('NaN'::numeric,'Infinity'::numeric,'-Infinity'::numeric) AND payer_amount NOT IN ('NaN'::numeric,'Infinity'::numeric,'-Infinity'::numeric)),
 CHECK(patient_amount+payer_amount=net_amount),
 CHECK((kind='charge' AND reversal_of_id IS NULL AND quantity>0 AND net_amount>=0 AND patient_amount>=0 AND payer_amount>=0) OR (kind='reversal' AND reversal_of_id IS NOT NULL AND quantity<0 AND net_amount<=0 AND patient_amount<=0 AND payer_amount<=0 AND length(btrim(reason))>=10)),
 CHECK(NOT synthetic OR source_domain='development.manual')
);
CREATE UNIQUE INDEX charge_source_revision ON revenue.charges(facility_id,source_domain,source_key,event_kind,component_key,source_revision) WHERE kind='charge';
CREATE UNIQUE INDEX charge_full_reverse_once ON revenue.charges(reversal_of_id) WHERE reversal_of_id IS NOT NULL;
CREATE UNIQUE INDEX charge_reverse_request ON revenue.charges(facility_id,request_key) WHERE kind='reversal';
CREATE INDEX charges_scope ON revenue.charges(facility_id,created_at DESC,id);
CREATE TABLE revenue.source_claims (
 facility_id uuid NOT NULL,source_domain text NOT NULL,source_key text NOT NULL,event_kind text NOT NULL,component_key text NOT NULL,last_revision bigint NOT NULL DEFAULT 0 CHECK(last_revision>=0),active_charge_id uuid,last_charge_id uuid,
 PRIMARY KEY(facility_id,source_domain,source_key,event_kind,component_key),
 FOREIGN KEY(active_charge_id,facility_id) REFERENCES revenue.charges(id,facility_id),FOREIGN KEY(last_charge_id,facility_id) REFERENCES revenue.charges(id,facility_id)
);
GRANT SELECT,INSERT ON revenue.charges TO aluraya_runtime;
GRANT SELECT,INSERT,UPDATE ON revenue.source_claims TO aluraya_runtime;
REVOKE UPDATE,DELETE,TRUNCATE ON revenue.charges FROM aluraya_runtime;
REVOKE DELETE,TRUNCATE ON revenue.source_claims FROM aluraya_runtime;
