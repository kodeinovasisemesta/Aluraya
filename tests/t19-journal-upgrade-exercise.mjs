// The test database was migrated using only 1–52. The API created the journal
// and history with its existing workflow; six temporary model-compatibility
// columns are removed before the real migrator applies 53.
import assert from "node:assert/strict";

export async function exerciseUpgrade({sql,journalID,pass,migrate}) {
  assert.equal((await sql("SELECT max(version) FROM platform.schema_migrations;")).trim(),"52");
  const approved=await sql(`SELECT row_to_json(j)::jsonb - ARRAY['withdrawal_requested_by','withdrawal_requested_at','withdrawal_reason','withdrawal_reviewed_by','withdrawal_reviewed_at','withdrawal_review_reason']::text[] FROM finance.journals j WHERE id='${journalID}'::uuid;`);
  const history=await sql(`SELECT coalesce(jsonb_agg(to_jsonb(h) ORDER BY h.version),'[]'::jsonb) FROM finance.journal_history h WHERE journal_id='${journalID}'::uuid;`);
  assert.equal((await sql(`SELECT status FROM finance.journals WHERE id='${journalID}'::uuid;`)).trim(),"approved");
  await sql(`ALTER TABLE finance.journals DROP COLUMN withdrawal_requested_by, DROP COLUMN withdrawal_requested_at, DROP COLUMN withdrawal_reason, DROP COLUMN withdrawal_reviewed_by, DROP COLUMN withdrawal_reviewed_at, DROP COLUMN withdrawal_review_reason;`);
  assert.equal(await sql(`SELECT row_to_json(j)::jsonb FROM finance.journals j WHERE id='${journalID}'::uuid;`),approved);
  await migrate();
  assert.equal(await sql(`SELECT row_to_json(j)::jsonb - ARRAY['withdrawal_requested_by','withdrawal_requested_at','withdrawal_reason','withdrawal_reviewed_by','withdrawal_reviewed_at','withdrawal_review_reason']::text[] FROM finance.journals j WHERE id='${journalID}'::uuid;`),approved,"Migration preserves approved journal and source");
  assert.equal(await sql(`SELECT coalesce(jsonb_agg(to_jsonb(h) ORDER BY h.version),'[]'::jsonb) FROM finance.journal_history h WHERE journal_id='${journalID}'::uuid;`),history,"Migration preserves full history");
  assert.equal((await sql("SELECT count(*) FROM platform.schema_migrations WHERE version=53;")).trim(),"1", "Withdrawal migration was applied");
  assert.ok(Number((await sql("SELECT max(version) FROM platform.schema_migrations;")).trim()) >= 53);
  pass("migration 52 to 53 preserves an existing approved journal, source snapshot and full history");
}
