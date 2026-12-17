-- The registration snapshot is immutable. An episode with unknown coverage
-- can receive a single, independently traceable confirmation after intake.
CREATE TABLE frontdesk.episode_coverage_confirmations (
 episode_id uuid PRIMARY KEY,
 facility_id uuid NOT NULL,
 episode_version bigint NOT NULL CHECK (episode_version > 1),
 coverage_snapshot jsonb NOT NULL CHECK (
   jsonb_typeof(coverage_snapshot) = 'object' AND
   COALESCE(coverage_snapshot->>'pricing_status','') IN ('self_pay','contract_reference')
 ),
 actor_id uuid NOT NULL REFERENCES iam.users(id),
 created_at timestamptz NOT NULL,
 FOREIGN KEY (episode_id,facility_id) REFERENCES frontdesk.episodes(id,facility_id),
 FOREIGN KEY (episode_id,episode_version) REFERENCES frontdesk.episode_history(episode_id,version)
);
GRANT SELECT, INSERT ON frontdesk.episode_coverage_confirmations TO aluraya_runtime;
REVOKE UPDATE, DELETE, TRUNCATE ON frontdesk.episode_coverage_confirmations FROM aluraya_runtime;

-- Store the service-time class and minimal payer references, never prices
-- supplied by a client. Legacy rows continue to resolve against dated history.
ALTER TABLE emr.outpatient_procedures ADD COLUMN coverage_snapshot jsonb
 CHECK (coverage_snapshot IS NULL OR jsonb_typeof(coverage_snapshot) = 'object');

ALTER TABLE frontdesk.episodes ADD COLUMN service_class_name text NOT NULL DEFAULT '';
CREATE INDEX episode_location_versions ON frontdesk.episode_history(facility_id,episode_id,version DESC)
 WHERE action IN ('registered','placed','transferred');
