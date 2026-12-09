// Run only within the T11 synthetic database; sources originate in owning services.
import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";

export async function exercisePrecheck({ call, item, request, expect, sql, maker, checker, clinician,
  facility, chargeIntent, journalFixture, date, key, pass, email, login, enroll }) {
  const base = "finance/journals", approvedID = journalFixture.journal_withdraw_approved_id;
  const endpoint = id => `${base}/${id}/precheck`;
  const check = (result, name) => result.checks.find(row => row.code === name)?.status;
  const probe = async id => {
    const result = await item("GET", endpoint(id), maker);
    assert.equal(result.journal_id, id);
    assert.ok(result.journal_version > 0 && !Number.isNaN(Date.parse(result.checked_at)));
    assert.deepEqual(result.checks.map(row => row.code), ["journal_status", "source", "period", "accounts", "balance"]);
    assert.ok(result.checks.every(row => row.label && row.detail && ["pass", "fail"].includes(row.status)));
    assert.ok(result.limitations.length > 0);
    assert.equal(result.eligible_for_preparation, result.checks.every(row => row.status === "pass"));
    return result;
  };
  expect(await request("GET", endpoint(approvedID)), 401, "anonymous precheck");
  await call("GET", endpoint(approvedID), clinician, undefined, 403);
  const foreignFacility = randomUUID(), foreignUser = randomUUID();
  await sql(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '${foreignUser}'::uuid,'${email("precheck-foreign")}','Synthetic Foreign Precheck Admin',password_hash,'admin','${foreignFacility}'::uuid,'${randomUUID()}'::uuid,true FROM iam.users WHERE id='${maker.user.id}'::uuid;`);
  const foreign = await login(email("precheck-foreign")); await enroll(foreign);
  await call("GET", endpoint(approvedID), foreign, undefined, 404);
  await call("GET", endpoint(randomUUID()), maker, undefined, 404);
  const before = await item("GET", `${base}/${approvedID}`, maker);
  const sourceBefore = await item("GET", `finance/intents/${chargeIntent.id}`, maker);
  const approved = await probe(approvedID);
  assert.equal(approved.eligible_for_preparation, true);
  assert.equal(approved.journal_version, before.version);
  assert.deepEqual(await item("GET", `${base}/${approvedID}`, maker), before);
  assert.deepEqual(await item("GET", `finance/intents/${chargeIntent.id}`, maker), sourceBefore);
  const pending = await probe(journalFixture.journal_withdraw_pending_id);
  assert.equal(check(pending, "journal_status"), "fail");
  const withdrawn = await probe(journalFixture.journal_approved_id);
  assert.equal(check(withdrawn, "journal_status"), "fail");
  const draft = await item("POST", base, maker, { source_kind:"intent", source_id:journalFixture.journal_spare_intent_id,
    period_id:journalFixture.journal_period_id, accounting_date:date(0), reason:"Synthetic precheck draft reason", evidence_ref:"SYN-PRECHECK", idempotency_key:key() }, 201);
  assert.equal(check(await probe(draft.id), "journal_status"), "fail");
  const cancelledPeriodID = (await sql(`SELECT id FROM finance.journals WHERE facility_id='${facility}'::uuid AND source_id='${journalFixture.journal_spare_intent_id}'::uuid AND status='withdrawn' ORDER BY created_at DESC LIMIT 1;`)).trim();
  assert.ok(cancelledPeriodID);
  assert.equal(check(await probe(cancelledPeriodID), "period"), "fail");
  pass("precheck scopes finance permissions, facility and status; reading leaves source and journal unchanged");

  // Corrupt an isolated test row under database-owner privileges to prove that
  // the balance check detects inconsistent immutable evidence. Restore it even
  // when the assertion fails; normal runtime cannot bypass this guard.
  const linesBefore = (await sql(`SELECT lines::text FROM finance.journals WHERE id='${approvedID}'::uuid;`)).trim();
  await sql(`ALTER TABLE finance.journals DISABLE TRIGGER protect_journal; UPDATE finance.journals SET lines=jsonb_set(lines,'{0,dr}',to_jsonb('999999999.0000'::text)) WHERE id='${approvedID}'::uuid; ALTER TABLE finance.journals ENABLE TRIGGER protect_journal;`);
  try { assert.equal(check(await probe(approvedID), "balance"), "fail"); }
  finally {
    const escaped = linesBefore.replaceAll("'", "''");
    await sql(`ALTER TABLE finance.journals DISABLE TRIGGER protect_journal; UPDATE finance.journals SET lines='${escaped}'::jsonb WHERE id='${approvedID}'::uuid; ALTER TABLE finance.journals ENABLE TRIGGER protect_journal;`);
  }
  assert.equal(check(await probe(approvedID), "balance"), "pass");
  const account = await item("GET", `finance/accounts/${before.lines[0].account_id}`, maker);
  await item("POST", `finance/accounts/${account.id}/retire`, maker, {version:account.version, reason:"Synthetic retired account for precheck verification"});
  assert.equal(check(await probe(approvedID), "accounts"), "fail");
  assert.deepEqual(await item("GET", `${base}/${approvedID}`, maker), before);
  assert.deepEqual(await item("GET", `finance/intents/${chargeIntent.id}`, maker), sourceBefore);
  pass("precheck flags inconsistent journal lines and account retirement without rewriting source snapshots");

  const audits = JSON.parse(await sql(`SELECT coalesce(json_agg(json_build_object('actor',actor_id,'action',action,'object_id',object_id,'details',details)),'[]'::json)::text FROM audit.events WHERE facility_id='${facility}'::uuid AND action='finance.journal.precheck.read' AND object_id='${approvedID}';`));
  assert.ok(audits.some(row => row.actor === maker.user.id && JSON.stringify(row.details) === "{}"));
  assert.ok(audits.every(row => row.actor !== clinician.user.id));
  await sql(`CREATE FUNCTION audit.synthetic_block_journal_precheck() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='finance.journal.precheck.read' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_block_journal_precheck BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_journal_precheck();`);
  try {
    const blocked = await request("GET", endpoint(approvedID), {session:maker});
    assert.equal(blocked.response.status, 503);
    assert.equal(blocked.value.item, undefined);
  } finally { await sql("DROP TRIGGER synthetic_block_journal_precheck ON audit.events; DROP FUNCTION audit.synthetic_block_journal_precheck();"); }
  assert.deepEqual(await item("GET", `${base}/${approvedID}`, maker), before);
  pass("precheck records a minimal audited read and fails closed when audit is unavailable");
}
