ALTER TABLE platform.outbox_events ADD COLUMN correlation_id text NOT NULL DEFAULT '' CHECK (length(correlation_id) <= 64);
