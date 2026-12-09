CREATE TABLE revenue.occupied_room_receipts (
 facility_id uuid NOT NULL,
 stay_id uuid NOT NULL,
 payload_hash text NOT NULL CHECK(payload_hash~'^[a-f0-9]{64}$'),
 source_snapshot jsonb NOT NULL CHECK(jsonb_typeof(source_snapshot)='object'),
 result jsonb NOT NULL CHECK(jsonb_typeof(result)='object' AND result ? 'charge_id' AND result ? 'finance_intent_id'),
 created_at timestamptz NOT NULL,
 PRIMARY KEY(facility_id,stay_id)
);
GRANT SELECT,INSERT ON revenue.occupied_room_receipts TO aluraya_runtime;
REVOKE UPDATE,DELETE,TRUNCATE ON revenue.occupied_room_receipts FROM aluraya_runtime;
