-- Internal idempotency foundation; no runtime permission, endpoint, or seed.
CREATE TABLE finance.native_post_requests (
 facility_id uuid NOT NULL,
 actor_id uuid NOT NULL REFERENCES iam.users(id),
 request_key uuid NOT NULL,
 payload_hash text NOT NULL CHECK (payload_hash ~ '^[a-f0-9]{64}$'),
 journal_id uuid NOT NULL,
 entry_id uuid NOT NULL REFERENCES finance.native_ledger_entries(id),
 created_at timestamptz NOT NULL,
 PRIMARY KEY(facility_id,actor_id,request_key),
 FOREIGN KEY(journal_id,facility_id) REFERENCES finance.journals(id,facility_id)
);
CREATE FUNCTION finance.validate_native_post_request() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NOT EXISTS (SELECT 1 FROM finance.native_ledger_entries e
   WHERE e.id=NEW.entry_id AND e.facility_id=NEW.facility_id AND e.journal_id=NEW.journal_id) THEN
  RAISE EXCEPTION 'native posting request must match entry' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END; $$;
CREATE TRIGGER validate_native_post_request BEFORE INSERT ON finance.native_post_requests
 FOR EACH ROW EXECUTE FUNCTION finance.validate_native_post_request();
CREATE FUNCTION finance.protect_native_post_request() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'native posting requests are append-only' USING ERRCODE='23514'; END; $$;
CREATE TRIGGER protect_native_post_request BEFORE UPDATE OR DELETE ON finance.native_post_requests
 FOR EACH ROW EXECUTE FUNCTION finance.protect_native_post_request();
REVOKE ALL ON finance.native_post_requests FROM PUBLIC, aluraya_runtime;
