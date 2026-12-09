CREATE TABLE platform.outbox_events (
    id uuid PRIMARY KEY,
    facility_id uuid NOT NULL,
    kind text NOT NULL,
    source_key text NOT NULL,
    payload jsonb NOT NULL,
    payload_hash text NOT NULL,
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','processing','retry_wait','delivered','unknown','dead_letter')),
    attempts integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    available_at timestamptz NOT NULL DEFAULT now(),
    lease_token uuid,
    leased_until timestamptz,
    last_error_code text,
    created_at timestamptz NOT NULL DEFAULT now(),
    delivered_at timestamptz,
    UNIQUE(facility_id,kind,source_key)
);
CREATE INDEX outbox_pending ON platform.outbox_events(available_at,created_at) WHERE status IN ('pending','retry_wait','processing');
CREATE INDEX outbox_facility ON platform.outbox_events(facility_id,created_at DESC);

CREATE TABLE platform.inbox_receipts (
    consumer text NOT NULL,
    event_id uuid NOT NULL REFERENCES platform.outbox_events(id),
    received_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY(consumer,event_id)
);

-- An internal-only effect used to demonstrate durable processing. It never
-- represents a BPJS/SATUSEHAT delivery or a clinical transaction.
CREATE TABLE platform.noop_effects (
    event_id uuid PRIMARY KEY REFERENCES platform.outbox_events(id),
    processed_at timestamptz NOT NULL DEFAULT now()
);

GRANT SELECT,INSERT,UPDATE ON platform.outbox_events TO aluraya_runtime;
GRANT SELECT,INSERT ON platform.inbox_receipts,platform.noop_effects TO aluraya_runtime;
