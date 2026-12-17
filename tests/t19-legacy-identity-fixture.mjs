// The staged migration scenarios run current bootstrap/login on schemas 52–77.
// This temporary catalog exists only in the freshly created test DB. Remove it
// before applying the real role migration so the upgrade exercises original data.
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";

async function requireLegacyDatabase(sql) {
  const current = (await sql("SELECT current_database() WHERE (SELECT max(version) FROM platform.schema_migrations)<85;")).trim();
  assert.match(current, /^aluraya_(?:t11|t19_(?:journal|withdraw|cash_bank|cutoff))_[0-9]+_[a-f0-9]+_test$/);
}

export async function installLegacyIdentity(sql) {
  await requireLegacyDatabase(sql);
  const identity = await readFile(new URL("../migrations/000085_identity_roles.up.sql", import.meta.url), "utf8");
  const [catalog, constraints] = identity.split("ALTER TABLE iam.users DROP CONSTRAINT users_role_check;");
  assert.ok(constraints);
  await sql(`BEGIN;
    ALTER TABLE iam.users ADD COLUMN permissions jsonb;
    ${catalog}
    GRANT SELECT ON iam.roles TO aluraya_runtime;
    COMMIT;`);
}

export async function removeLegacyIdentity(sql) {
  await requireLegacyDatabase(sql);
  await sql("BEGIN; DROP TABLE iam.roles; ALTER TABLE iam.users DROP COLUMN permissions; COMMIT;");
}
