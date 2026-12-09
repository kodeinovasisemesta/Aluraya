CREATE SCHEMA master AUTHORIZATION aluraya_migrator;
CREATE TABLE master.organization_nodes (
  id uuid PRIMARY KEY,
  facility_id uuid NOT NULL,
  kind text NOT NULL CHECK (kind IN ('facility','unit','room','bed','warehouse','service_class')),
  parent_id uuid,
  code text NOT NULL CHECK (length(code) BETWEEN 1 AND 64),
  name text NOT NULL CHECK (length(name) BETWEEN 2 AND 200),
  attributes jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(attributes)='object'),
  active boolean NOT NULL DEFAULT true,
  version integer NOT NULL DEFAULT 1 CHECK (version>0),
  created_by uuid NOT NULL REFERENCES iam.users(id),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE(facility_id,id),
  FOREIGN KEY(facility_id,parent_id) REFERENCES master.organization_nodes(facility_id,id),
  CHECK ((kind='facility' AND id=facility_id AND parent_id IS NULL) OR (kind<>'facility' AND parent_id IS NOT NULL))
);
CREATE UNIQUE INDEX org_code_unique ON master.organization_nodes(facility_id,kind,lower(code));
CREATE INDEX org_parent ON master.organization_nodes(facility_id,parent_id);

CREATE TABLE master.catalog_entries (
  id uuid PRIMARY KEY,
  lineage_id uuid NOT NULL,
  facility_id uuid NOT NULL,
  kind text NOT NULL CHECK (kind IN ('diagnosis','procedure','examination','unit')),
  code text NOT NULL,
  name text NOT NULL,
  code_system text NOT NULL,
  code_version text NOT NULL,
  effective_from date NOT NULL,
  effective_to date,
  mapping jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(mapping)='object'),
  revision integer NOT NULL DEFAULT 1 CHECK(revision>0),
  version integer NOT NULL DEFAULT 1 CHECK(version>0),
  status text NOT NULL DEFAULT 'draft' CHECK(status IN ('draft','review','active','retired')),
  created_by uuid NOT NULL REFERENCES iam.users(id),
  reviewed_by uuid REFERENCES iam.users(id),
  updated_by uuid REFERENCES iam.users(id),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE(lineage_id,revision),
  CHECK(effective_to IS NULL OR effective_to>=effective_from),
  CHECK(reviewed_by IS NULL OR reviewed_by<>created_by),
  CHECK(reviewed_by IS NULL OR updated_by IS NULL OR reviewed_by<>updated_by),
  CHECK(status NOT IN ('active','retired') OR reviewed_by IS NOT NULL)
);
CREATE UNIQUE INDEX catalog_revision_code ON master.catalog_entries(facility_id,kind,lower(code),revision);
CREATE UNIQUE INDEX catalog_single_active ON master.catalog_entries(lineage_id) WHERE status='active';
CREATE INDEX catalog_lookup ON master.catalog_entries(facility_id,kind,code,status);

-- Published references retain their clinical meaning. A changed definition is
-- inserted as a new revision; retirement changes only lifecycle metadata.
CREATE FUNCTION master.protect_catalog_revision() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF ROW(NEW.id,NEW.lineage_id,NEW.facility_id,NEW.kind,NEW.code,NEW.revision,NEW.created_by,NEW.created_at)
     IS DISTINCT FROM ROW(OLD.id,OLD.lineage_id,OLD.facility_id,OLD.kind,OLD.code,OLD.revision,OLD.created_by,OLD.created_at) THEN
    RAISE EXCEPTION 'catalog revision identity is immutable' USING ERRCODE='23514';
  END IF;
  IF OLD.status <> 'draft' AND
     ROW(NEW.name,NEW.code_system,NEW.code_version,NEW.effective_from,NEW.effective_to,NEW.mapping,NEW.updated_by)
     IS DISTINCT FROM ROW(OLD.name,OLD.code_system,OLD.code_version,OLD.effective_from,OLD.effective_to,OLD.mapping,OLD.updated_by) THEN
    RAISE EXCEPTION 'submitted catalog content is immutable' USING ERRCODE='23514';
  END IF;
  IF NEW.version<>OLD.version+1 OR NOT (
    (OLD.status='draft' AND NEW.status IN ('draft','review')) OR
    (OLD.status='review' AND NEW.status='active') OR
    (OLD.status='active' AND NEW.status='retired')
  ) THEN
    RAISE EXCEPTION 'invalid catalog revision transition' USING ERRCODE='23514';
  END IF;
  RETURN NEW;
END;
$$;
CREATE TRIGGER protect_catalog_revision BEFORE UPDATE ON master.catalog_entries
FOR EACH ROW EXECUTE FUNCTION master.protect_catalog_revision();

GRANT USAGE ON SCHEMA master TO aluraya_runtime;
GRANT SELECT,INSERT,UPDATE ON ALL TABLES IN SCHEMA master TO aluraya_runtime;
REVOKE DELETE,TRUNCATE ON ALL TABLES IN SCHEMA master FROM aluraya_runtime;
