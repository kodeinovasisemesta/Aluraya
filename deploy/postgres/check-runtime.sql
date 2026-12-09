\set ON_ERROR_STOP on
BEGIN;
DO $$
BEGIN
    IF current_user <> 'aluraya_runtime' THEN
        RAISE EXCEPTION 'Privilege check must run as aluraya_runtime';
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = current_user AND (rolsuper OR rolcreatedb OR rolcreaterole OR rolbypassrls)) THEN
        RAISE EXCEPTION 'Runtime role has elevated cluster privileges';
    END IF;
    IF has_database_privilege(current_user, current_database(), 'CREATE') THEN
        RAISE EXCEPTION 'Runtime role must not CREATE schemas';
    END IF;
    IF EXISTS (
        SELECT 1 FROM pg_namespace
        WHERE nspname NOT LIKE 'pg_%' AND nspname <> 'information_schema'
          AND has_schema_privilege(current_user, oid, 'CREATE')
    ) THEN
        RAISE EXCEPTION 'Runtime role must not CREATE objects in any application schema';
    END IF;
    IF NOT has_table_privilege(current_user, 'platform.schema_migrations', 'SELECT')
       OR NOT has_table_privilege(current_user, 'platform.system_metadata', 'SELECT') THEN
        RAISE EXCEPTION 'Runtime must be able to inspect schema readiness';
    END IF;
    IF has_table_privilege(current_user, 'platform.schema_migrations', 'INSERT,UPDATE,DELETE,TRUNCATE')
       OR has_table_privilege(current_user, 'platform.system_metadata', 'INSERT,UPDATE,DELETE,TRUNCATE') THEN
        RAISE EXCEPTION 'Runtime must not modify migration history or system metadata';
    END IF;
    IF NOT EXISTS (SELECT 1 FROM platform.system_metadata WHERE key = 'app_name' AND value = 'Aluraya HIS') THEN
        RAISE EXCEPTION 'Initial migration metadata is missing';
    END IF;
END
$$;
ROLLBACK;

