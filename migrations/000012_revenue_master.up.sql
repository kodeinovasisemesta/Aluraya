CREATE SCHEMA revenue AUTHORIZATION aluraya_migrator;
CREATE TABLE revenue.guarantors (
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,code text NOT NULL,name text NOT NULL,
 kind text NOT NULL CHECK(kind IN ('bpjs','insurance','corporate','self_pay')),
 active boolean NOT NULL DEFAULT true,version bigint NOT NULL DEFAULT 1 CHECK(version>0),
 created_by uuid NOT NULL REFERENCES iam.users(id),updated_by uuid NOT NULL REFERENCES iam.users(id),
 created_at timestamptz NOT NULL DEFAULT now(),updated_at timestamptz NOT NULL DEFAULT now(),UNIQUE(id,facility_id)
);
CREATE UNIQUE INDEX guarantor_code ON revenue.guarantors(facility_id,lower(code));
CREATE TABLE revenue.contracts (
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,lineage_id uuid NOT NULL,revision integer NOT NULL CHECK(revision>0),version bigint NOT NULL DEFAULT 1 CHECK(version>0),
 code text NOT NULL,name text NOT NULL,currency text NOT NULL CHECK(currency='IDR'),
 guarantor_id uuid NOT NULL,coverage_percent numeric(20,4) NOT NULL CHECK(coverage_percent>=0 AND coverage_percent<=100 AND coverage_percent<>'NaN'::numeric),
 coverage_cap numeric(20,4) CHECK(coverage_cap>=0 AND coverage_cap<='9999999999999999.9999'::numeric AND coverage_cap=trunc(coverage_cap)),
 discount_percent numeric(20,4) NOT NULL CHECK(discount_percent>=0 AND discount_percent<=100 AND discount_percent<>'NaN'::numeric),
 discount_cap numeric(20,4) CHECK(discount_cap>=0 AND discount_cap<='9999999999999999.9999'::numeric AND discount_cap=trunc(discount_cap)),
 effective_from date NOT NULL,effective_until date,superseded_from date,
 status text NOT NULL DEFAULT 'draft' CHECK(status IN ('draft','submitted','active','retired')),
 created_by uuid NOT NULL REFERENCES iam.users(id),updated_by uuid NOT NULL REFERENCES iam.users(id),submitted_by uuid REFERENCES iam.users(id),reviewed_by uuid REFERENCES iam.users(id),
 created_at timestamptz NOT NULL DEFAULT now(),updated_at timestamptz NOT NULL DEFAULT now(),submitted_at timestamptz,reviewed_at timestamptz,
 FOREIGN KEY(guarantor_id,facility_id) REFERENCES revenue.guarantors(id,facility_id),UNIQUE(id,facility_id),UNIQUE(lineage_id,revision),
 CHECK(effective_until IS NULL OR effective_until>=effective_from),CHECK(superseded_from IS NULL OR superseded_from>effective_from),
 CHECK(reviewed_by IS NULL OR (reviewed_by<>created_by AND reviewed_by<>updated_by AND reviewed_by<>submitted_by)),
 CHECK(status NOT IN ('active','retired') OR (reviewed_by IS NOT NULL AND submitted_by IS NOT NULL AND reviewed_at IS NOT NULL)),
 CHECK(status<>'submitted' OR submitted_by IS NOT NULL)
);
CREATE UNIQUE INDEX contract_revision_code ON revenue.contracts(facility_id,lower(code),revision);
CREATE UNIQUE INDEX contract_one_active ON revenue.contracts(lineage_id) WHERE status='active';
CREATE UNIQUE INDEX contract_one_pending ON revenue.contracts(lineage_id) WHERE status IN ('draft','submitted');
CREATE TABLE revenue.tariffs (
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,lineage_id uuid NOT NULL,revision integer NOT NULL CHECK(revision>0),version bigint NOT NULL DEFAULT 1 CHECK(version>0),
 code text NOT NULL,name text NOT NULL,currency text NOT NULL CHECK(currency='IDR'),
 service_kind text NOT NULL CHECK(service_kind IN ('procedure','examination','drug','room','support')),service_code text NOT NULL,
 service_class_id uuid,contract_id uuid,price numeric(20,4) NOT NULL CHECK(price>=0 AND price<='9999999999999999.9999'::numeric),
 service_snapshot jsonb,class_snapshot jsonb,
 effective_from date NOT NULL,effective_until date,superseded_from date,
 status text NOT NULL DEFAULT 'draft' CHECK(status IN ('draft','submitted','active','retired')),
 created_by uuid NOT NULL REFERENCES iam.users(id),updated_by uuid NOT NULL REFERENCES iam.users(id),submitted_by uuid REFERENCES iam.users(id),reviewed_by uuid REFERENCES iam.users(id),
 created_at timestamptz NOT NULL DEFAULT now(),updated_at timestamptz NOT NULL DEFAULT now(),submitted_at timestamptz,reviewed_at timestamptz,
 FOREIGN KEY(contract_id,facility_id) REFERENCES revenue.contracts(id,facility_id),UNIQUE(id,facility_id),UNIQUE(lineage_id,revision),
 CHECK(effective_until IS NULL OR effective_until>=effective_from),CHECK(superseded_from IS NULL OR superseded_from>effective_from),
 CHECK(reviewed_by IS NULL OR (reviewed_by<>created_by AND reviewed_by<>updated_by AND reviewed_by<>submitted_by)),
 CHECK(status NOT IN ('active','retired') OR (reviewed_by IS NOT NULL AND submitted_by IS NOT NULL AND reviewed_at IS NOT NULL AND service_snapshot IS NOT NULL)),CHECK(status<>'submitted' OR submitted_by IS NOT NULL)
);
CREATE UNIQUE INDEX tariff_revision_code ON revenue.tariffs(facility_id,lower(code),revision);
CREATE UNIQUE INDEX tariff_one_active ON revenue.tariffs(lineage_id) WHERE status='active';
CREATE UNIQUE INDEX tariff_one_pending ON revenue.tariffs(lineage_id) WHERE status IN ('draft','submitted');
CREATE INDEX tariff_lookup ON revenue.tariffs(facility_id,service_kind,lower(service_code),service_class_id,contract_id,effective_from);
CREATE TABLE revenue.packages (
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,lineage_id uuid NOT NULL,revision integer NOT NULL CHECK(revision>0),version bigint NOT NULL DEFAULT 1 CHECK(version>0),
 code text NOT NULL,name text NOT NULL,currency text NOT NULL CHECK(currency='IDR'),price numeric(20,4) NOT NULL CHECK(price>=0 AND price<='9999999999999999.9999'::numeric),
 components jsonb NOT NULL CHECK(jsonb_typeof(components)='array' AND jsonb_array_length(components)>0),
 effective_from date NOT NULL,effective_until date,superseded_from date,
 status text NOT NULL DEFAULT 'draft' CHECK(status IN ('draft','submitted','active','retired')),
 created_by uuid NOT NULL REFERENCES iam.users(id),updated_by uuid NOT NULL REFERENCES iam.users(id),submitted_by uuid REFERENCES iam.users(id),reviewed_by uuid REFERENCES iam.users(id),
 created_at timestamptz NOT NULL DEFAULT now(),updated_at timestamptz NOT NULL DEFAULT now(),submitted_at timestamptz,reviewed_at timestamptz,
 UNIQUE(id,facility_id),UNIQUE(lineage_id,revision),CHECK(effective_until IS NULL OR effective_until>=effective_from),CHECK(superseded_from IS NULL OR superseded_from>effective_from),
 CHECK(reviewed_by IS NULL OR (reviewed_by<>created_by AND reviewed_by<>updated_by AND reviewed_by<>submitted_by)),
 CHECK(status NOT IN ('active','retired') OR (reviewed_by IS NOT NULL AND submitted_by IS NOT NULL AND reviewed_at IS NOT NULL)),CHECK(status<>'submitted' OR submitted_by IS NOT NULL)
);
CREATE UNIQUE INDEX package_revision_code ON revenue.packages(facility_id,lower(code),revision);
CREATE UNIQUE INDEX package_one_active ON revenue.packages(lineage_id) WHERE status='active';
CREATE UNIQUE INDEX package_one_pending ON revenue.packages(lineage_id) WHERE status IN ('draft','submitted');
CREATE TABLE revenue.quotes (
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,price_snapshot jsonb NOT NULL,
 created_by uuid NOT NULL REFERENCES iam.users(id),created_at timestamptz NOT NULL DEFAULT now(),expires_at timestamptz NOT NULL,
 UNIQUE(id,facility_id),CHECK(expires_at>created_at)
);
CREATE INDEX quote_scope ON revenue.quotes(facility_id,created_at DESC);
GRANT USAGE ON SCHEMA revenue TO aluraya_runtime;
GRANT SELECT,INSERT,UPDATE ON revenue.guarantors,revenue.contracts,revenue.tariffs,revenue.packages TO aluraya_runtime;
GRANT SELECT,INSERT ON revenue.quotes TO aluraya_runtime;
REVOKE UPDATE,DELETE,TRUNCATE ON revenue.quotes FROM aluraya_runtime;
REVOKE DELETE,TRUNCATE ON revenue.guarantors,revenue.contracts,revenue.tariffs,revenue.packages FROM aluraya_runtime;
