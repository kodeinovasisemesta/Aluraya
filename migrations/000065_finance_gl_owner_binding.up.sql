-- A future trusted posting/outbox writer must commit the binding atomically with
-- its real side effect. A binding alone is not evidence of posting or delivery.
CREATE TABLE finance.gl_owner_bindings (
 id uuid PRIMARY KEY,
 facility_id uuid NOT NULL,
 owner_id uuid NOT NULL,
 owner_version bigint NOT NULL CHECK (owner_version > 0),
 mode text NOT NULL CHECK (mode IN ('native','erp')),
 binding_kind text NOT NULL CHECK (binding_kind IN ('native_posting','erp_delivery')),
 source_kind text NOT NULL CHECK (source_kind ~ '^[a-z][a-z0-9_.-]{0,63}$'),
 source_id uuid NOT NULL,
 created_at timestamptz NOT NULL,
 FOREIGN KEY(owner_id, facility_id) REFERENCES finance.gl_owner_decisions(id, facility_id),
 UNIQUE(facility_id, binding_kind, source_kind, source_id),
 CHECK ((mode = 'native' AND binding_kind = 'native_posting') OR
        (mode = 'erp' AND binding_kind = 'erp_delivery'))
);
CREATE INDEX gl_owner_bindings_facility ON finance.gl_owner_bindings(facility_id, owner_id);

CREATE FUNCTION finance.validate_gl_owner_binding() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE owner_row finance.gl_owner_decisions%ROWTYPE;
BEGIN
 SELECT * INTO owner_row FROM finance.gl_owner_decisions
   WHERE id=NEW.owner_id AND facility_id=NEW.facility_id FOR UPDATE;
 IF NOT FOUND OR owner_row.status <> 'approved' OR owner_row.mode <> NEW.mode OR owner_row.version <> NEW.owner_version THEN
  RAISE EXCEPTION 'approved GL owner/version does not match binding' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END; $$;
CREATE TRIGGER validate_gl_owner_binding BEFORE INSERT ON finance.gl_owner_bindings
 FOR EACH ROW EXECUTE FUNCTION finance.validate_gl_owner_binding();

CREATE FUNCTION finance.protect_gl_owner_binding() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 RAISE EXCEPTION 'GL owner binding is append-only' USING ERRCODE='23514';
END; $$;
CREATE TRIGGER protect_gl_owner_binding BEFORE UPDATE OR DELETE ON finance.gl_owner_bindings
 FOR EACH ROW EXECUTE FUNCTION finance.protect_gl_owner_binding();

CREATE FUNCTION finance.guard_bound_gl_owner() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF OLD.status='approved' AND NEW.status='draft' THEN
  -- With REPEATABLE READ a transaction may have taken its snapshot before a
  -- binding committed while it waited on the owner row lock. The guard relies
  -- on READ COMMITTED's fresh statement snapshot after acquiring that lock.
  IF current_setting('transaction_isolation') <> 'read committed' THEN
   RAISE EXCEPTION 'GL owner reopening requires read committed isolation' USING ERRCODE='23514';
  END IF;
  IF EXISTS (SELECT 1 FROM finance.gl_owner_bindings WHERE facility_id=OLD.facility_id AND owner_id=OLD.id) THEN
   RAISE EXCEPTION 'GL owner has binding' USING ERRCODE='23514';
  END IF;
 END IF;
 RETURN NEW;
END; $$;
CREATE TRIGGER guard_bound_gl_owner BEFORE UPDATE ON finance.gl_owner_decisions
 FOR EACH ROW EXECUTE FUNCTION finance.guard_bound_gl_owner();

GRANT SELECT ON finance.gl_owner_bindings TO aluraya_runtime;
REVOKE INSERT, UPDATE, DELETE, TRUNCATE ON finance.gl_owner_bindings FROM aluraya_runtime;
