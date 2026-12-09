CREATE TABLE emr.outpatient_procedures (
 id uuid PRIMARY KEY,
 facility_id uuid NOT NULL,
 encounter_id uuid NOT NULL,
 order_id uuid NOT NULL,
 task_id uuid NOT NULL,
 original_patient_id uuid NOT NULL,
 code text NOT NULL,
 quantity numeric(20,4) NOT NULL CHECK(quantity > 0),
 occurred_at timestamptz NOT NULL,
 evidence text NOT NULL CHECK(length(evidence) BETWEEN 10 AND 2000),
 practitioner_id uuid NOT NULL REFERENCES iam.users(id),
 practitioner_snapshot jsonb NOT NULL CHECK(jsonb_typeof(practitioner_snapshot)='object'),
 created_at timestamptz NOT NULL,
 UNIQUE(facility_id,order_id),
 UNIQUE(facility_id,task_id),
 UNIQUE(id,facility_id),
 FOREIGN KEY(encounter_id,facility_id) REFERENCES frontdesk.encounters(id,facility_id),
 FOREIGN KEY(order_id,facility_id) REFERENCES emr.orders(id,facility_id),
 FOREIGN KEY(task_id,facility_id) REFERENCES emr.order_tasks(id,facility_id)
);
CREATE TABLE emr.outpatient_procedure_charges (
 procedure_id uuid PRIMARY KEY,
 facility_id uuid NOT NULL,
 tariff_id uuid NOT NULL,
 charge_id uuid NOT NULL,
 created_at timestamptz NOT NULL,
 UNIQUE(facility_id,charge_id),
 FOREIGN KEY(procedure_id,facility_id) REFERENCES emr.outpatient_procedures(id,facility_id),
 FOREIGN KEY(charge_id,facility_id) REFERENCES revenue.charges(id,facility_id)
);
GRANT SELECT,INSERT ON emr.outpatient_procedures,emr.outpatient_procedure_charges TO aluraya_runtime;
REVOKE UPDATE,DELETE,TRUNCATE ON emr.outpatient_procedures,emr.outpatient_procedure_charges FROM aluraya_runtime;
