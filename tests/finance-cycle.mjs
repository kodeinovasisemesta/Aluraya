import assert from "node:assert/strict";
import { randomUUID as id } from "node:crypto";

// Called exclusively by the disposable journey fixture. No demo book is closed.
export async function exerciseClosing({get,request,login,enroll,accounts,maker,reviewer,poster,desk,period,today,price,action,closeInBrowser}) {
  const periods = "finance/periods";
  const previous = (await request(periods+"?status=reportable",maker)).items.find(p=>p.code.startsWith("DEMO_BUKU_"));
  assert.ok(previous);
  const path = periods+"/"+previous.id;
  const book = () => get(path+"/book-check",poster);
  const flow = periodID => get("finance/cash-flow?period_id="+periodID,poster);
  assert.equal((await flow(period.id)).totals.net,price);
  assert.equal((await get("finance/supplier-aging?as_of="+today,reviewer)).invoice_count,0);
  await assert.rejects(get(path+"/book-check",desk),{status:403});
  const early = await get(periods+"/"+period.id+"/book-check",maker);
  assert.equal(early.summary.ended,false);
  assert.equal(early.summary.other_periods,1);
  const before = await book();
  assert.deepEqual(before.blockers,[]);
  const reason = "SYN-AUDIT-REVIEW-001";
  const input = c => ({version:c.period.version, reason, check_hash:c.check_hash});
  await assert.rejects(get(path+"/close-request",maker,input(before)),{status:403});
  // MFA enrollment revokes prior sessions of that actor.
  await request("auth/logout",maker,{});
  await request("auth/logout",reviewer,{});
  const author = await login(accounts["finance.maker"],true);
  const checker = await login(accounts["finance.reviewer"],true);
  await enroll(author);
  await enroll(checker);
  await assert.rejects(get(periods+"/"+period.id+"/close-request",author,input(early)),{status:409});
  await assert.rejects(get(path+"/close-request",author,{...input(before),check_hash:"0".repeat(64)}),{status:409});
  await get(path+"/close-request",author,input(before));
  await assert.rejects(get(path+"/close-request",author,input(before)),{status:409});
  const count = async (actor,key) => (await request("workspace/tasks",actor)).items.find(t=>t.key===key)?.count ?? 0;
  assert.equal(await count(checker,"book_review"),1);
  assert.equal(await count(author,"book_review"),0);
  assert.equal((await request(periods+"?status=book-review",checker)).items[0].id,previous.id);
  const start = await book();
  assert.equal(start.period.book_requested_by,author.user.id);
  await assert.rejects(get(path+"/close-approve",author,input(start)),{status:403});
  const assets = "finance/fixed-assets";
  const opening = {kind:"asset_opening",request_key:id(),code:"DEMO_ALAT",name:"Alat simulasi",
    accounting_date:previous.start_date,cost:"1200000",residual:"120000",life_months:12,
    asset_account:"DEMO_FA",opening_account:"DEMO_FA_EQUITY",expense_account:"DEMO_FA_EXPENSE",
    accumulated_account:"DEMO_FA_ACCUM",evidence_ref:reason};
  const submit = async payload => {
    const row = await get(assets,author,payload);
    assert.equal((await get(assets,author,payload)).id,row.id);
    assert.equal((await book()).summary.pending_assets,1);
    assert.equal(await count(checker,"asset_review"),1);
    assert.equal(await count(author,"asset_review"),0);
    await assert.rejects(get(path+"/close-approve",checker,input(start)),{status:409});
    const approved = await get(assets+"/"+row.id+"/approve",checker,{request_key:id(),version:row.version,review_ref:reason});
    assert.ok(approved.settlement_id);
    assert.equal((await book()).summary.missing_journals,1);
    const prepared = await get("finance/journals",author,{source_kind:"settlement",source_id:approved.settlement_id,
      period_id:previous.id,accounting_date:payload.accounting_date,...action()});
    assert.equal((await book()).summary.unposted,1);
    const base = "finance/journals/"+prepared.id;
    const sent = await get(base+"/submit",author,{version:prepared.version});
    const reviewed = await get(base+"/approve",checker,{version:sent.version});
    await request(base+"/post",poster,{version:reviewed.version,request_key:id()});
    return row.id;
  };
  const assetID = await submit(opening);
  assert.equal((await book()).summary.depreciation_due,1);
  assert.equal(await count(author,"depreciation_due"),1);
  assert.equal(await count(checker,"depreciation_due"),0);
  await submit({kind:"asset_depreciation",request_key:id(),asset_id:assetID,accounting_date:opening.accounting_date,
    amount:"90000",evidence_ref:reason});
  const register = (await request(assets+"?filter=register",author)).items.find(a=>a.id===assetID);
  assert.equal(register.book_value,"1110000.0000");
  assert.equal(register.next_due,period.start_date);
  const changed = await book();
  assert.equal(changed.summary.depreciation_due,0);
  assert.notEqual(changed.check_hash,start.check_hash);
  assert.ok(changed.blockers.length);
  await assert.rejects(get(path+"/close-approve",checker,input(start)),{status:409});
  await get(path+"/close-return",checker,input(changed));
  console.log("PASS asset opening and depreciation posted, net book value Rp1.110.000, stale closing denied");
  const decide = async (op,expected) => {
    const ready = await book();
    assert.deepEqual(ready.blockers,[]);
    await get(path+"/"+op+"-request",author,input(ready));
    const body = input(await book());
    const review = () => get(path+"/"+op+"-approve",checker,body);
    const responses = await Promise.allSettled([review(),review()]);
    assert.equal(responses.filter(r=>r.status==="fulfilled" && r.value.status===expected).length,1);
    assert.equal(responses.filter(r=>r.status==="rejected" && r.reason.status===409).length,1);
  };
  if (closeInBrowser) await closeInBrowser({author,checker,previous});
  else await decide("close","closed");
  const closed = await get("finance/trial-balance?period_id="+previous.id,poster);
  assert.equal(closed.period.status,"closed");
  assert.equal(closed.totals.net_income,"-90000.0000");
  assert.equal(closed.totals.assets,"1110000.0000");
  assert.equal((await flow(previous.id)).totals.net,"0.0000");
  assert.equal((await flow(period.id)).totals.net,price);
  assert.equal((await get("finance/trial-balance?period_id="+period.id,poster)).totals.assets,"1460000.0000");
  assert.equal((await request(periods+"?status=closed",checker)).items[0].id,previous.id);
  assert.equal((await request(periods+"?status=open",checker)).items.length,1);
  await assert.rejects(get(assets,author,{...opening,code:"DEMO_BLOCKED",request_key:id()}),{status:409});
  await decide("reopen","open");
  await decide("close","closed");
  assert.equal(await count(checker,"book_review"),0);
  const events = (await request(path+"/history",poster)).items.map(e=>e.action);
  assert.deepEqual(events.slice(0,8),["close-approve","close-request","reopen-approve","reopen-request",
    "close-approve","close-request","close-return","close-request"]);
  console.log("PASS independent close/reopen, concurrent review, audit, carry forward, cash and supplier reports");
}
