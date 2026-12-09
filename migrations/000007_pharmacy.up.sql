CREATE SCHEMA pharmacy AUTHORIZATION aluraya_migrator;
CREATE TABLE pharmacy.formulary (
  id uuid PRIMARY KEY,
  lineage_id uuid NOT NULL,
  facility_id uuid NOT NULL,
  code text NOT NULL,
  name text NOT NULL,
  code_system text NOT NULL,
  code_version text NOT NULL,
  dosage_form text NOT NULL,
  strength text NOT NULL,
  base_unit text NOT NULL,
  dispense_unit text NOT NULL,
  conversion_factor numeric(20,6) NOT NULL CHECK(conversion_factor>0),
  effective_from date NOT NULL,
  effective_to date,
  mapping jsonb NOT NULL DEFAULT '{}'::jsonb CHECK(jsonb_typeof(mapping)='object'),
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
CREATE UNIQUE INDEX formulary_revision_code ON pharmacy.formulary(facility_id,lower(code),revision);
CREATE UNIQUE INDEX formulary_single_active ON pharmacy.formulary(lineage_id) WHERE status='active';
CREATE INDEX formulary_lookup ON pharmacy.formulary(facility_id,code,status);

CREATE FUNCTION pharmacy.protect_formulary_revision() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF ROW(NEW.id,NEW.lineage_id,NEW.facility_id,NEW.code,NEW.revision,NEW.created_by,NEW.created_at)
     IS DISTINCT FROM ROW(OLD.id,OLD.lineage_id,OLD.facility_id,OLD.code,OLD.revision,OLD.created_by,OLD.created_at) THEN
    RAISE EXCEPTION 'formulary revision identity is immutable' USING ERRCODE='23514';
  END IF;
  IF OLD.status <> 'draft' AND
     ROW(NEW.name,NEW.code_system,NEW.code_version,NEW.dosage_form,NEW.strength,NEW.base_unit,NEW.dispense_unit,NEW.conversion_factor,NEW.effective_from,NEW.effective_to,NEW.mapping,NEW.updated_by)
     IS DISTINCT FROM ROW(OLD.name,OLD.code_system,OLD.code_version,OLD.dosage_form,OLD.strength,OLD.base_unit,OLD.dispense_unit,OLD.conversion_factor,OLD.effective_from,OLD.effective_to,OLD.mapping,OLD.updated_by) THEN
    RAISE EXCEPTION 'submitted formulary content is immutable' USING ERRCODE='23514';
  END IF;
  IF NEW.version<>OLD.version+1 OR NOT (
    (OLD.status='draft' AND NEW.status IN ('draft','review')) OR
    (OLD.status='review' AND NEW.status='active') OR
    (OLD.status='active' AND NEW.status='retired')
  ) THEN
    RAISE EXCEPTION 'invalid formulary revision transition' USING ERRCODE='23514';
  END IF;
  RETURN NEW;
END;
$$;
CREATE TRIGGER protect_formulary_revision BEFORE UPDATE ON pharmacy.formulary
FOR EACH ROW EXECUTE FUNCTION pharmacy.protect_formulary_revision();
GRANT USAGE ON SCHEMA pharmacy TO aluraya_runtime;
GRANT SELECT,INSERT,UPDATE ON pharmacy.formulary TO aluraya_runtime;
REVOKE DELETE,TRUNCATE ON pharmacy.formulary FROM aluraya_runtime;
