CREATE SCHEMA governance AUTHORIZATION aluraya_migrator;
CREATE SCHEMA quality AUTHORIZATION aluraya_migrator;

CREATE TABLE governance.document_streams (
    id uuid PRIMARY KEY,
    facility_id uuid NOT NULL,
    type text NOT NULL CHECK (type IN ('clinical_template','configuration','sop')),
    code text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (facility_id,type,code),
    UNIQUE (id,facility_id)
);
CREATE TABLE governance.documents (
    id uuid PRIMARY KEY,
    stream_id uuid NOT NULL,
    facility_id uuid NOT NULL,
    type text NOT NULL CHECK (type IN ('clinical_template','configuration','sop')),
    code text NOT NULL,
    title text NOT NULL,
    body text NOT NULL,
    content_type text NOT NULL CHECK (content_type IN ('text/plain','application/json')),
    revision integer NOT NULL CHECK (revision > 0),
    version integer NOT NULL DEFAULT 1 CHECK (version > 0),
    status text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','submitted','approved','active','retired')),
    effective_at timestamptz NOT NULL,
    created_by uuid NOT NULL REFERENCES iam.users(id),
    last_edited_by uuid NOT NULL REFERENCES iam.users(id),
    submitted_by uuid REFERENCES iam.users(id),
    reviewed_by uuid REFERENCES iam.users(id),
    reviewed_at timestamptz,
    published_at timestamptz,
    retired_at timestamptz,
    content_hash text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (stream_id,facility_id) REFERENCES governance.document_streams(id,facility_id),
    UNIQUE (stream_id,revision),
    CHECK (reviewed_by IS NULL OR (reviewed_by <> created_by AND reviewed_by <> last_edited_by AND reviewed_by <> submitted_by))
);
CREATE UNIQUE INDEX document_one_active ON governance.documents(stream_id) WHERE status='active';
CREATE INDEX documents_scope ON governance.documents(facility_id,type,status,created_at DESC);

CREATE FUNCTION governance.protect_reviewed_content() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.status IN ('submitted','approved','active','retired') AND
      ROW(NEW.stream_id,NEW.facility_id,NEW.type,NEW.code,NEW.title,NEW.body,NEW.content_type,NEW.revision,NEW.effective_at,NEW.created_by,NEW.last_edited_by)
      IS DISTINCT FROM
      ROW(OLD.stream_id,OLD.facility_id,OLD.type,OLD.code,OLD.title,OLD.body,OLD.content_type,OLD.revision,OLD.effective_at,OLD.created_by,OLD.last_edited_by) THEN
      RAISE EXCEPTION 'reviewed document content is immutable' USING ERRCODE='23514';
    END IF;
    IF OLD.content_hash <> '' AND NEW.content_hash IS DISTINCT FROM OLD.content_hash THEN
      RAISE EXCEPTION 'reviewed document hash is immutable' USING ERRCODE='23514';
    END IF;
    IF OLD.status IN ('approved','active','retired') AND
      ROW(NEW.submitted_by,NEW.reviewed_by,NEW.reviewed_at)
      IS DISTINCT FROM ROW(OLD.submitted_by,OLD.reviewed_by,OLD.reviewed_at) THEN
      RAISE EXCEPTION 'approved review evidence is immutable' USING ERRCODE='23514';
    END IF;
    IF OLD.published_at IS NOT NULL AND NEW.published_at IS DISTINCT FROM OLD.published_at THEN
      RAISE EXCEPTION 'publication evidence is immutable' USING ERRCODE='23514';
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER reviewed_document_immutable BEFORE UPDATE ON governance.documents
    FOR EACH ROW EXECUTE FUNCTION governance.protect_reviewed_content();

CREATE TABLE quality.cases (
    id uuid PRIMARY KEY,
    facility_id uuid NOT NULL,
    unit_id uuid NOT NULL,
    type text NOT NULL CHECK (type IN ('incident','complaint')),
    title text NOT NULL,
    description text NOT NULL,
    priority text NOT NULL CHECK (priority IN ('low','normal','high')),
    occurred_at timestamptz NOT NULL,
    reported_by uuid NOT NULL REFERENCES iam.users(id),
    assigned_to uuid REFERENCES iam.users(id),
    status text NOT NULL DEFAULT 'open' CHECK (status IN ('open','assigned','closed')),
    version integer NOT NULL DEFAULT 1 CHECK (version > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX cases_scope ON quality.cases(facility_id,reported_by,created_at DESC);

GRANT USAGE ON SCHEMA governance,quality TO aluraya_runtime;
GRANT SELECT,INSERT,UPDATE ON ALL TABLES IN SCHEMA governance,quality TO aluraya_runtime;
REVOKE DELETE,TRUNCATE ON ALL TABLES IN SCHEMA governance,quality FROM aluraya_runtime;
GRANT EXECUTE ON FUNCTION governance.protect_reviewed_content() TO aluraya_runtime;
