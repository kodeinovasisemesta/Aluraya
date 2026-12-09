// Optional integration checks in the T11 synthetic owner-composed scenario.
// No SQL inserts manufacture a financial source; charge and receipt originate
// through the clinical, Revenue, Billing and Finance owners.
import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";

export async function exerciseJournal({ call, item, request, expect, sql, maker, checker, clinician,
  facility, chargeIntent, receiptIntent, date, key, pass, ar, cash, email, login, enroll,
  spareChargeID, raceChargeID, uiReview }) {
  const base = "finance/journals", why = "Synthetic journal preparation and review only", evidence = "SYN-JOURNAL-EVIDENCE";
  const create = (kind, source, period, when = date(0), idempotency = key()) => ({
    source_kind: kind, source_id: source.id, period_id: period.id, accounting_date: when,
    reason: why, evidence_ref: evidence, idempotency_key: idempotency,
  });
  async function openPeriod(code, start, end) {
    let row = await item("POST", "finance/periods", maker, { code, name: "Synthetic journal period", start_date: start, end_date: end }, 201);
    row = await item("POST", `finance/periods/${row.id}/submit`, maker, { version: row.version });
    return item("POST", `finance/periods/${row.id}/approve`, checker, { version: row.version });
  }
  async function activeAccount(code, category = "asset", normal_balance = "debit") {
    let row = await item("POST", "finance/accounts", maker, { code, name: `Synthetic ${code}`, category, normal_balance }, 201);
    row = await item("POST", `finance/accounts/${row.id}/submit`, maker, { version: row.version });
    return item("POST", `finance/accounts/${row.id}/approve`, checker, { version: row.version });
  }
  expect(await request("GET", base), 401, "anonymous journals");
  await call("GET", base, clinician, undefined, 403);
  await call("POST", base, clinician, {}, 403);
  expect(await request("POST", base, { session: maker, csrf: "bad", body: {} }), 403, "journal CSRF");

  let pending = await item("POST", "finance/periods", maker, { code: "SYN_JOURNAL_PERIOD", name: "Synthetic current journal period", start_date: date(-2), end_date: date(2) }, 201);
  await call("POST", base, maker, create("intent", chargeIntent, pending), 409);
  pending = await item("POST", `finance/periods/${pending.id}/submit`, maker, { version: pending.version });
  const period = await item("POST", `finance/periods/${pending.id}/approve`, checker, { version: pending.version });
  await call("POST", base, maker, create("intent", chargeIntent, period, date(-3)), 422);
  await call("POST", base, maker, create("intent", chargeIntent, period), 409);
  await call("POST", base, maker, create("invalid", chargeIntent, period), 422);
  await call("POST", base, maker, create("intent", {id: randomUUID()}, period), 404);
  pass("journal creation requires an open period, in-range date and active mapped COA");

  // Separate codes are configured explicitly; no assumptions about official COA.
  const seen = new Set(), accounts = new Map();
  for (const [code, category, side] of [
    [ar.patient_ar_account, "asset", "debit"], [ar.payer_ar_account, "asset", "debit"],
    [ar.unbilled_revenue_account, "revenue", "credit"], [cash.cash_account, "asset", "debit"],
    [cash.bank_account, "asset", "debit"], [cash.deposit_liability_account, "liability", "credit"],
    [cash.discount_account, "expense", "debit"],
  ]) {
    if (!seen.has(code.toLowerCase())) { seen.add(code.toLowerCase()); accounts.set(code.toLowerCase(), await activeAccount(code, category, side)); }
  }
  const chargeBody = create("intent", chargeIntent, period, date(0), key());
  const attempts = await Promise.all(Array.from({length: 4}, () => request("POST", base, {session: maker, body: chargeBody})));
  if (!attempts.some(r => r.response.status === 201)) console.error("Journal create statuses:", attempts.map(r => ({status:r.response.status,error:r.value?.error?.message})));
  assert.equal(attempts.filter(r => r.response.status === 201).length, 1);
  assert.ok(attempts.every(r => [200,201].includes(r.response.status)));
  let journal = attempts[0].value.item;
  assert.ok(attempts.every(r => r.value.item.id === journal.id));
  assert.equal(journal.status, "draft");
  assert.equal(journal.source_kind, "intent"); assert.equal(journal.source_id, chargeIntent.id);
  assert.equal(journal.total_dr, chargeIntent.total_dr); assert.equal(journal.total_cr, chargeIntent.total_cr);
  assert.equal(journal.total_dr, journal.total_cr);
  const isZero = value => /^0+(?:\.0+)?$/.test(value);
  const actual = journal.lines.map(({account_code,dimension,dr,cr}) => ({account_code,dimension,dr,cr}));
  const expected = chargeIntent.lines.filter(line => !isZero(line.dr) || !isZero(line.cr))
    .map(({account_code,dimension,dr,cr}) => ({account_code,dimension,dr,cr}));
  assert.deepEqual(actual, expected, "Journal retains exact nonzero source lines and order");
  assert.equal(journal.source_snapshot.id,chargeIntent.id);
  assert.equal(journal.source_snapshot.status,"native_pending");
  assert.ok(journal.lines.every(line => line.account_id && line.account_version >= 1));
  await call("POST", base, maker, {...chargeBody, reason: "Synthetic changed replay payload"}, 409);
  await call("POST", base, maker, create("intent", chargeIntent, period), 409);
  await call("POST", `finance/periods/${period.id}/cancel`, checker, {version:period.version,reason:"Synthetic period cancellation must fail while journal exists"}, 409);
  pass("concurrent journal retries retain one source binding and prevent cancellation of its open period");

  const stale = journal.version;
  journal = await item("PATCH", `${base}/${journal.id}`, maker, {version:journal.version,accounting_date:date(0),reason:why,evidence_ref:evidence});
  await call("POST", `${base}/${journal.id}/submit`, maker, {version:stale}, 409);
  journal = await item("POST", `${base}/${journal.id}/submit`, maker, {version:journal.version});
  await call("POST", `${base}/${journal.id}/cancel`, maker, {version:journal.version,reason:why}, 409);
  await call("POST", `${base}/${journal.id}/approve`, maker, {version:journal.version}, 403);
  await call("POST", `${base}/${journal.id}/return`, maker, {version:journal.version,reason:why}, 403);
  journal = await item("POST", `${base}/${journal.id}/return`, checker, {version:journal.version,reason:"Synthetic reviewer requests correction"});
  assert.equal(journal.status,"draft");
  journal = await item("PATCH", `${base}/${journal.id}`, maker, {version:journal.version,accounting_date:date(1),reason:why,evidence_ref:evidence});
  journal = await item("POST", `${base}/${journal.id}/submit`, maker, {version:journal.version});
  journal = await item("POST", `${base}/${journal.id}/approve`, checker, {version:journal.version});
  assert.equal(journal.status,"approved");
  const history = await call("GET", `${base}/${journal.id}/history`, maker);
  assert.ok(history.items.some(v => v.action === "return" && v.reason === "Synthetic reviewer requests correction"));
  assert.ok(history.items.some(v => v.action === "approve" && v.actor_id === checker.user.id));
  await call("PATCH", `${base}/${journal.id}`, maker, {version:journal.version,accounting_date:date(0),reason:why,evidence_ref:evidence}, 409);
  assert.equal((await item("GET", `finance/intents/${chargeIntent.id}`, maker)).status, "native_pending");
  pass("independent review, return, revision and approval preserve source pending status and history");

  const settleInput=create("settlement",receiptIntent,period);
  let draft = await item("POST", base, maker, settleInput, 201);
  draft = await item("POST", `${base}/${draft.id}/cancel`, maker, {version:draft.version,reason:"Synthetic duplicate journal cancelled before review"});
  assert.equal(draft.status,"cancelled");
  const replacement=await item("POST",base,maker,create("settlement",receiptIntent,period),201);
  assert.notEqual(replacement.id,draft.id);
  const original=await item("GET", `finance/settlements/${receiptIntent.id}`, maker);
  assert.equal(original.status,"native_pending"); assert.equal(original.total_dr,original.total_cr);
  assert.equal(original.amount,"20.0000");
  pass("cancelling a draft retains history and allows one replacement without changing the source receipt");

  const foreignUser=randomUUID(), foreignFacility=randomUUID();
  await sql(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '${foreignUser}'::uuid,'${email("journal-foreign")}','Synthetic Foreign Journal Admin',password_hash,'admin','${foreignFacility}'::uuid,'${randomUUID()}'::uuid,true FROM iam.users WHERE id='${maker.user.id}'::uuid;`);
  const foreign=await login(email("journal-foreign")); await enroll(foreign);
  await call("GET",`${base}/${journal.id}`,foreign,undefined,404);
  await call("POST",base,foreign,create("intent",chargeIntent,period),404);
  let changed=false;
  try { await sql(`SET ROLE aluraya_runtime; UPDATE finance.journals SET status='posted' WHERE id='${journal.id}'::uuid;`); changed=true; } catch {}
  assert.equal(changed,false,"Runtime cannot claim a journal has been posted");
  let rewritten=false;
  try { await sql(`SET ROLE aluraya_runtime; UPDATE finance.journals SET source_snapshot='{}'::jsonb, version=version+1 WHERE id='${journal.id}'::uuid;`); rewritten=true; } catch {}
  assert.equal(rewritten,false,"Runtime cannot rewrite an approved journal source snapshot even with a new version");
  const historyID=history.items[0]?.id;assert.ok(historyID);
  let deleted=false; try {await sql(`SET ROLE aluraya_runtime; DELETE FROM finance.journal_history WHERE id='${historyID}'::uuid;`);deleted=true;} catch {}
  assert.equal(deleted,false,"Runtime cannot delete journal history");
  let changedHistory=false; try {await sql(`SET ROLE aluraya_runtime; UPDATE finance.journal_history SET reason='Synthetic alteration' WHERE id='${historyID}'::uuid;`);changedHistory=true;} catch {}
  assert.equal(changedHistory,false,"Runtime cannot update journal history");
  pass("journal data is facility scoped and runtime cannot rewrite status or delete historical records");

  // A cancelled draft releases its source and is not treated as a live journal
  // when deciding whether a mistaken period definition may be cancelled.
  let cancelledPeriod=await openPeriod("SYN_JOURNAL_CANCELLED_PERIOD",date(3),date(4));
  const raceSource=(await item("GET",`revenue/charges/${raceChargeID}`,maker)).finance_intent_id;
  let scratch=await item("POST",base,maker,create("intent",{id:raceSource},cancelledPeriod,date(3)),201);
  scratch=await item("POST",`${base}/${scratch.id}/cancel`,maker,{version:scratch.version,reason:"Synthetic abandoned draft before cancelling period"});
  cancelledPeriod=await item("POST",`finance/periods/${cancelledPeriod.id}/cancel`,checker,{version:cancelledPeriod.version,reason:"Synthetic mistaken period after cancelled journal"});
  assert.equal(cancelledPeriod.status,"cancelled");

  // The database runtime must not bypass period/date validation with SQL.
  const invalidInsert = (periodID, accountingDate) => `SET ROLE aluraya_runtime; INSERT INTO finance.journals(id,facility_id,source_kind,source_id,period_id,accounting_date,source_recorded_at,source_occurred_at,source_snapshot,period_snapshot,lines,currency,total_dr,total_cr,status,version,reason,evidence_ref,created_by,last_edited_by,created_at,updated_at) SELECT '${randomUUID()}'::uuid,facility_id,source_kind,'${randomUUID()}'::uuid,'${periodID}'::uuid,'${accountingDate}'::date,source_recorded_at,source_occurred_at,source_snapshot,period_snapshot,lines,currency,total_dr,total_cr,'draft',1,reason,evidence_ref,created_by,last_edited_by,created_at,updated_at FROM finance.journals WHERE id='${replacement.id}'::uuid;`;
  let badPeriodInserted=false;try{await sql(invalidInsert(cancelledPeriod.id,date(3)));badPeriodInserted=true;}catch{}
  assert.equal(badPeriodInserted,false,"Direct SQL cannot insert against a cancelled period");
  let badDateInserted=false;try{await sql(invalidInsert(period.id,date(-3)));badDateInserted=true;}catch{}
  assert.equal(badDateInserted,false,"Direct SQL cannot insert an out-of-range accounting date");
  pass("only cancelled drafts release their period, and direct SQL cannot bypass period/date guards");

  // Period cancellation and source binding serialize through the same row lock.
  const racePeriod=await openPeriod("SYN_JOURNAL_RACE",date(3),date(4));
  const raceBody=create("intent",{id:raceSource},racePeriod,date(3));
  const [created,cancelled]=await Promise.all([
    request("POST",base,{session:maker,body:raceBody}),
    request("POST",`finance/periods/${racePeriod.id}/cancel`,{session:checker,body:{version:racePeriod.version,reason:"Synthetic concurrent period cancellation"}}),
  ]);
  assert.ok([201,409].includes(created.response.status)); assert.ok([200,409].includes(cancelled.response.status));
  assert.notEqual(created.response.status===201,cancelled.response.status===200,"Exactly one of binding or period cancellation wins");
  const racePeriodFinal=await item("GET",`finance/periods/${racePeriod.id}`,maker);
  if (created.response.status===201) {
    assert.equal(racePeriodFinal.status,"open");
    assert.equal((await item("GET",`${base}/${created.value.item.id}`,maker)).period_id,racePeriod.id);
  } else {
    assert.equal(racePeriodFinal.status,"cancelled");
    const live=await call("GET",`${base}?source_kind=intent&source_id=${raceSource}`,maker);
    assert.ok(live.items.every(row => row.status === "cancelled"));
  }
  pass("a race between journal creation and period cancellation cannot retain an active journal on a cancelled period");

  const spare=(await item("GET",`revenue/charges/${spareChargeID}`,maker)).finance_intent_id;
  await sql(`CREATE FUNCTION audit.synthetic_block_journal_create() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='finance.journal.created' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_block_journal_create BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_journal_create();`);
  try {
    await call("POST",base,maker,create("intent",{id:spare},period),503);
  } finally {
    await sql("DROP TRIGGER synthetic_block_journal_create ON audit.events; DROP FUNCTION audit.synthetic_block_journal_create();");
  }
  const rolledBack = await sql(`SELECT count(*) FROM finance.journals WHERE facility_id='${facility}'::uuid AND source_kind='intent' AND source_id='${spare}'::uuid;`);
  assert.equal(Number(rolledBack),0,"Audit failure rolls back journal and source binding");
  assert.equal((await item("GET",`finance/intents/${spare}`,maker)).status,"native_pending");
  pass("audit failure rolls back journal creation without modifying the source intent");

  // Establish a real owner-created, cancelled template for tampering tests.
  // Roll back a valid direct insert first so a failing attack cannot pass only
  // because the SQL runtime lacks permission or the template is malformed.
  let template=await item("POST",base,maker,create("intent",{id:spare},period),201);
  template=await item("POST",`${base}/${template.id}/cancel`,maker,{version:template.version,reason:"Synthetic cancelled template for database guard checks"});
  const cloneInsert = ({sourceID="source_id",periodSnapshot="period_snapshot",sourceSnapshot="source_snapshot",lines="lines",dr="total_dr",cr="total_cr"} = {}) =>
    `BEGIN; SET LOCAL ROLE aluraya_runtime; INSERT INTO finance.journals(id,facility_id,source_kind,source_id,period_id,accounting_date,source_recorded_at,source_occurred_at,source_snapshot,period_snapshot,lines,currency,total_dr,total_cr,status,version,reason,evidence_ref,created_by,last_edited_by,created_at,updated_at) SELECT '${randomUUID()}'::uuid,facility_id,source_kind,${sourceID},period_id,accounting_date,source_recorded_at,source_occurred_at,${sourceSnapshot},${periodSnapshot},${lines},currency,${dr},${cr},'draft',1,reason,evidence_ref,created_by,last_edited_by,created_at,updated_at FROM finance.journals WHERE id='${template.id}'::uuid; ROLLBACK;`;
  await sql(cloneInsert());
  async function rejectSQL(options, description) {
    let accepted=false; try { await sql(cloneInsert(options)); accepted=true; } catch {}
    assert.equal(accepted,false,description);
  }
  await rejectSQL({sourceID:`'${randomUUID()}'::uuid`},"Runtime cannot invent a nonexistent source");
  await rejectSQL({sourceSnapshot:"'{}'::jsonb"},"Runtime cannot replace the immutable source snapshot");
  await rejectSQL({periodSnapshot:"'{}'::jsonb"},"Runtime cannot replace the validated period snapshot");
  await rejectSQL({lines:`jsonb_set(lines,'{0,account_id}',to_jsonb('${randomUUID()}'::text))`},"Runtime cannot bind an unknown COA account");
  await rejectSQL({lines:"jsonb_set(lines,'{0,account_code}',to_jsonb('SYN_WRONG_ACCOUNT'::text))"},"Runtime cannot change a source account code");
  const oneRupiahLines="(SELECT jsonb_agg(jsonb_set(jsonb_set(l,'{dr}',to_jsonb(CASE WHEN (l->>'dr')::numeric>0 THEN '1.0000'::text ELSE '0.0000'::text END)),'{cr}',to_jsonb(CASE WHEN (l->>'cr')::numeric>0 THEN '1.0000'::text ELSE '0.0000'::text END)) ORDER BY n) FROM jsonb_array_elements(lines) WITH ORDINALITY AS a(l,n))";
  await rejectSQL({lines:oneRupiahLines,dr:"1.0000::numeric",cr:"1.0000::numeric"},"Runtime cannot invent a balanced amount different from the source");

  // A real active account in another facility, even with identical code and
  // attributes, must not be substituted for this facility's account.
  const foreignReviewerID=randomUUID();
  await sql(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '${foreignReviewerID}'::uuid,'${email("journal-foreign-reviewer")}','Synthetic Foreign Journal Reviewer',password_hash,'admin','${foreignFacility}'::uuid,'${randomUUID()}'::uuid,true FROM iam.users WHERE id='${maker.user.id}'::uuid;`);
  const foreignReviewer=await login(email("journal-foreign-reviewer")); await enroll(foreignReviewer);
  const sourceLine=template.lines[0];
  let otherAccount=await item("POST","finance/accounts",foreign,{code:sourceLine.account_code,name:sourceLine.account_name,category:sourceLine.account_category,normal_balance:sourceLine.normal_balance},201);
  otherAccount=await item("POST",`finance/accounts/${otherAccount.id}/submit`,foreign,{version:otherAccount.version});
  otherAccount=await item("POST",`finance/accounts/${otherAccount.id}/approve`,foreignReviewer,{version:otherAccount.version});
  await rejectSQL({lines:`jsonb_set(lines,'{0,account_id}',to_jsonb('${otherAccount.id}'::text))`},"Runtime cannot substitute an account from another facility");
  assert.equal((await item("GET",`finance/intents/${spare}`,maker)).status,"native_pending");
  pass("runtime SQL requires the real source, balanced original amounts, period snapshot and active accounts from the same facility");

  // Preserve the spare source and active accounts for the browser handoff; the
  // non-interactive suite independently stresses account retirement races.
  if (!uiReview) {
    const changingAccount=accounts.get(ar.unbilled_revenue_account.toLowerCase());
    const [createVsRetire, retirement]=await Promise.all([
      request("POST",base,{session:maker,body:create("intent",{id:spare},period)}),
      request("POST",`finance/accounts/${changingAccount.id}/retire`,{session:maker,body:{version:changingAccount.version,reason:"Synthetic COA retirement during journal preparation"}}),
    ]);
    assert.equal(retirement.response.status,200);
    assert.ok([201,409].includes(createVsRetire.response.status));
    if (createVsRetire.response.status===201) {
      const pendingReview=createVsRetire.value.item;
      await call("POST",`${base}/${pendingReview.id}/submit`,maker,{version:pendingReview.version},409);
      await item("POST",`${base}/${pendingReview.id}/cancel`,maker,{version:pendingReview.version,reason:"Synthetic cancelled after concurrent account retirement"});
    }
    await rejectSQL({},"Runtime cannot reuse the now-retired COA snapshot");
    assert.equal((await item("GET",`finance/intents/${spare}`,maker)).status,"native_pending");
    pass("concurrent account retirement cannot produce an approvable journal from an inactive COA account");
  }
  return { journal_period_id:period.id, journal_accounting_date:date(0), journal_spare_intent_id:spare,
    journal_draft_id:replacement.id, journal_approved_id:journal.id };
}
