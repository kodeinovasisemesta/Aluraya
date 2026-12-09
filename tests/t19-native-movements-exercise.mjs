import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import path from "node:path";

// Invoked only from the T11 runner on its disposable synthetic PostgreSQL DB.
export async function exerciseNativeMovements({call,item,request,expect,sql,maker,checker,clinician,facility,chargeIntent,pass,root,origin,email,password,makerSecret,access,writeFile,unlink,delay,login,enroll,entry_reversed_id,entry_unreversed_id,original_period_id,reversal_period_id,setMovementFixtureCreated}) {
  const route="finance/native-ledger-movements", get=async(period,query="",actor=maker)=>item("GET",`${route}?period_id=${period}${query}`,actor);
  const detail=async(period,account,query="",actor=maker)=>item("GET",`${route}/${account}?period_id=${period}${query}`,actor);
  const scaled=x=>{assert.match(String(x),/^-?\d+(?:\.\d{1,4})?$/);const neg=String(x).startsWith("-");const [whole,frac=""]=(neg?String(x).slice(1):String(x)).split(".");return (neg?-1n:1n)*(BigInt(whole)*10000n+BigInt(frac.padEnd(4,"0")));};
  const same=(actual,expected,label)=>assert.equal(scaled(actual),scaled(expected),label);
  const base=JSON.parse(await sql(`SELECT jsonb_build_object('journal_id',j.id,'source_id',e.source_id,'binding_id',e.binding_id,'period_id',e.period_id,'reverse_period_id',r.period_id,'accounting_date',e.accounting_date,'actor_id',j.created_by,'account_id',(e.lines->0->>'account_id'))::text FROM finance.native_ledger_entries e JOIN finance.journals j ON j.id=e.journal_id JOIN finance.native_ledger_reversals r ON r.original_entry_id=e.id WHERE e.id='${entry_reversed_id}'::uuid;`));
  assert.equal(base.period_id,original_period_id);assert.equal(base.reverse_period_id,reversal_period_id);assert.notEqual(base.period_id,base.reverse_period_id);
  const sqlTotals=async id=>JSON.parse(await sql(`WITH e AS (SELECT * FROM finance.native_ledger_entries WHERE facility_id='${facility}'::uuid AND period_id='${id}'::uuid), r AS (SELECT * FROM finance.native_ledger_reversals WHERE facility_id='${facility}'::uuid AND period_id='${id}'::uuid) SELECT jsonb_build_object('entries',(SELECT count(*) FROM e),'reversals',(SELECT count(*) FROM r),'original_dr',(SELECT coalesce(sum(total_dr),0)::text FROM e),'original_cr',(SELECT coalesce(sum(total_cr),0)::text FROM e),'reversal_dr',(SELECT coalesce(sum(total_dr),0)::text FROM r),'reversal_cr',(SELECT coalesce(sum(total_cr),0)::text FROM r))::text;`));
  async function check(period) {
    const data=await get(period), expected=await sqlTotals(period);
    assert.equal(data.period.id,period);assert.ok(Number.isFinite(Date.parse(data.checked_at)));assert.equal(data.counts.entries,expected.entries);assert.equal(data.counts.reversals,expected.reversals);
    for(const name of ["original_dr","original_cr","reversal_dr","reversal_cr"])same(data.totals[name],expected[name],name);
    assert.equal(scaled(data.totals.total_dr),scaled(expected.original_dr)+scaled(expected.reversal_dr));assert.equal(scaled(data.totals.total_cr),scaled(expected.original_cr)+scaled(expected.reversal_cr));
    return data;
  }
  const a=await check(original_period_id),b=await check(reversal_period_id);
  assert.ok(a.counts.entries>0,"source period has original entries");assert.ok(b.counts.reversals>0,"distinct reversal period has reversal");
  // The original entry is not relocated when reversed in a different period.
  assert.equal(Number(await sql(`SELECT count(*) FROM finance.native_ledger_entries WHERE id='${entry_reversed_id}'::uuid AND period_id='${original_period_id}'::uuid;`)),1);
  assert.equal(Number(await sql(`SELECT count(*) FROM finance.native_ledger_reversals WHERE original_entry_id='${entry_reversed_id}'::uuid AND period_id='${reversal_period_id}'::uuid;`)),1);
  const account=a.accounts.find(x=>x.account_id===base.account_id);assert.ok(account,"original account visible");
  const drill=await detail(original_period_id,base.account_id);assert.equal(drill.period_id,original_period_id);assert.equal(drill.account_id,base.account_id);assert.ok(drill.movements.some(m=>m.kind==='entry'&&m.entry_id===entry_reversed_id));assert.ok(drill.movements.every(m=>m.kind==='entry'||m.kind==='reversal'));
  const revDetail=await detail(reversal_period_id,base.account_id);assert.ok(revDetail.movements.some(m=>m.kind==='reversal'&&m.entry_id===entry_reversed_id));
  pass("native movements keep original and reversal in their own periods and expose source lines");

  expect(await request("GET",`${route}?period_id=${original_period_id}`),401,"anonymous movement summary");await call("GET",`${route}?period_id=${original_period_id}`,clinician,undefined,403);
  await call("GET",`${route}?period_id=invalid`,maker,undefined,422);await call("GET",`${route}?period_id=${randomUUID()}`,maker,undefined,404);await call("GET",`${route}/${randomUUID()}?period_id=${original_period_id}`,maker,undefined,404);
  const foreignID=randomUUID(),foreignFacility=randomUUID();await sql(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) SELECT '${foreignID}'::uuid,'${email("movement-foreign")}','Synthetic movement foreign',password_hash,'admin','${foreignFacility}'::uuid,'${randomUUID()}'::uuid,true FROM iam.users WHERE id='${maker.user.id}'::uuid;`);
  const foreign=await login(email("movement-foreign"));await enroll(foreign);await call("GET",`${route}?period_id=${original_period_id}`,foreign,undefined,404);await call("GET",`${route}/${base.account_id}?period_id=${original_period_id}`,foreign,undefined,404);
  const snapshot=()=>sql(`SELECT jsonb_build_object('entry',(SELECT jsonb_agg(to_jsonb(e) ORDER BY id) FROM finance.native_ledger_entries e),'reversal',(SELECT jsonb_agg(to_jsonb(r) ORDER BY id) FROM finance.native_ledger_reversals r),'journal',(SELECT jsonb_agg(to_jsonb(j) ORDER BY id) FROM finance.journals j),'binding',(SELECT jsonb_agg(to_jsonb(g) ORDER BY id) FROM finance.gl_owner_bindings g),'sources',(SELECT jsonb_agg(to_jsonb(s) ORDER BY id) FROM finance.posting_intents s))::text;`);
  const before=await snapshot();await get(original_period_id);await detail(original_period_id,base.account_id);assert.equal(await snapshot(),before,"read must not mutate domain records");
  await sql(`CREATE FUNCTION audit.synthetic_block_movement() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action LIKE 'finance.native_ledger.movement%' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_block_movement BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_movement();`);
  try {for(const path of [`${route}?period_id=${original_period_id}`,`${route}/${base.account_id}?period_id=${original_period_id}`]) {const res=await request("GET",path,{session:maker});expect(res,503,"movement audit failure");assert.equal(res.value.item,undefined);}} finally {await sql("DROP TRIGGER synthetic_block_movement ON audit.events; DROP FUNCTION audit.synthetic_block_movement();");}
  assert.equal(await snapshot(),before,"audit failure must not mutate domain records");
  pass("native movements enforce scoped access, audit fail-closed and read-only domain state");
  // Build a high-cardinality, balanced synthetic dataset in this disposable DB.
  // These rows have real facility/source/journal/binding/account relationships;
  // triggers are bypassed only in this isolated test transaction so the report
  // can exercise aggregate amounts above numeric(20,4) without using production data.
  const ids=Array.from({length:23},(_,i)=>({n:i+1,account:randomUUID(),source:randomUUID(),journal:randomUUID(),binding:randomUUID(),entry:randomUUID()}));
  const tuples=ids.map(x=>`(${x.n},'${x.account}'::uuid,'${x.source}'::uuid,'${x.journal}'::uuid,'${x.binding}'::uuid,'${x.entry}'::uuid)`).join(",");
  const active=JSON.parse(await sql(`SELECT jsonb_build_object('id',a.id,'code',a.code,'name',a.name,'category',a.category,'normal_balance',a.normal_balance,'version',a.version)::text FROM finance.accounts a WHERE a.facility_id='${facility}'::uuid AND a.status='active' ORDER BY a.code,a.id LIMIT 1;`));assert.ok(active?.id);
  await sql(`CREATE TABLE public.synthetic_movement_ids(n int,account_id uuid,source_id uuid,journal_id uuid,binding_id uuid,entry_id uuid); INSERT INTO public.synthetic_movement_ids VALUES ${tuples};
BEGIN; SET LOCAL session_replication_role='replica';
INSERT INTO finance.accounts SELECT (jsonb_populate_record(NULL::finance.accounts,to_jsonb(a)||jsonb_build_object('id',v.account_id,'code','SYN_MOV_'||lpad(v.n::text,3,'0'),'name','Synthetic movement account '||v.n))).* FROM finance.accounts a CROSS JOIN public.synthetic_movement_ids v WHERE a.id='${active.id}'::uuid;
INSERT INTO finance.posting_intents SELECT (jsonb_populate_record(NULL::finance.posting_intents,to_jsonb(s)||jsonb_build_object('id',v.source_id,'source_key','synthetic.movement:'||v.source_id::text,'patient_amount', CASE WHEN v.n=1 THEN 0.0001::numeric ELSE 9000000000000000::numeric END,'payer_amount',0::numeric,'net_amount',CASE WHEN v.n=1 THEN 0.0001::numeric ELSE 9000000000000000::numeric END,'total_dr',CASE WHEN v.n=1 THEN 0.0001::numeric ELSE 9000000000000000::numeric END,'total_cr',CASE WHEN v.n=1 THEN 0.0001::numeric ELSE 9000000000000000::numeric END,'lines',jsonb_build_array(jsonb_build_object('account_code','SYN_MOV_'||lpad(v.n::text,3,'0'),'dimension','patient_ar','dr',CASE WHEN v.n=1 THEN '0.0001' ELSE '9000000000000000.0000' END,'cr','0.0000'),jsonb_build_object('account_code','${active.code}','dimension','unbilled_revenue','dr','0.0000','cr',CASE WHEN v.n=1 THEN '0.0001' ELSE '9000000000000000.0000' END),jsonb_build_object('account_code','${active.code}','dimension','payer_ar','dr','0.0000','cr','0.0000'))))).* FROM finance.posting_intents s CROSS JOIN public.synthetic_movement_ids v WHERE s.id='${chargeIntent.id}'::uuid;
INSERT INTO finance.journals SELECT (jsonb_populate_record(NULL::finance.journals,to_jsonb(j)||jsonb_build_object('id',v.journal_id,'source_id',v.source_id,'source_snapshot',j.source_snapshot||jsonb_build_object('id',v.source_id,'source_key',s.source_key,'total_dr',s.total_dr::text,'total_cr',s.total_cr::text,'lines',s.lines),'total_dr',s.total_dr,'total_cr',s.total_cr,'lines',jsonb_build_array(jsonb_build_object('account_id',a.id,'account_code',a.code,'account_name',a.name,'account_category',a.category,'normal_balance',a.normal_balance,'account_version',a.version,'dimension','patient_ar','dr',CASE WHEN v.n=1 THEN '0.0001' ELSE '9000000000000000.0000' END,'cr','0.0000'),jsonb_build_object('account_id',b.id,'account_code',b.code,'account_name',b.name,'account_category',b.category,'normal_balance',b.normal_balance,'account_version',b.version,'dimension','unbilled_revenue','dr','0.0000','cr',CASE WHEN v.n=1 THEN '0.0001' ELSE '9000000000000000.0000' END))))).* FROM finance.journals j CROSS JOIN public.synthetic_movement_ids v JOIN finance.posting_intents s ON s.id=v.source_id JOIN finance.accounts a ON a.id=v.account_id CROSS JOIN finance.accounts b WHERE j.id='${base.journal_id}'::uuid AND b.id='${active.id}'::uuid;
INSERT INTO finance.gl_owner_bindings SELECT (jsonb_populate_record(NULL::finance.gl_owner_bindings,to_jsonb(b)||jsonb_build_object('id',v.binding_id,'source_id',v.source_id))).* FROM finance.gl_owner_bindings b CROSS JOIN public.synthetic_movement_ids v WHERE b.id='${base.binding_id}'::uuid;
INSERT INTO finance.native_ledger_entries SELECT (jsonb_populate_record(NULL::finance.native_ledger_entries,to_jsonb(e)||jsonb_build_object('id',v.entry_id,'journal_id',v.journal_id,'binding_id',v.binding_id,'source_id',v.source_id,'total_dr',j.total_dr,'total_cr',j.total_cr,'lines',j.lines))).* FROM finance.native_ledger_entries e CROSS JOIN public.synthetic_movement_ids v JOIN finance.journals j ON j.id=v.journal_id WHERE e.id='${entry_reversed_id}'::uuid;
COMMIT;`);
  const stress=await check(original_period_id);assert.ok(scaled(stress.totals.original_dr)>99999999999999999999n,"sum exceeds numeric(20,4) without overflow");assert.equal(stress.accounts.length,20);assert.equal(stress.has_more,true);
  const page2=await get(original_period_id,"&offset=20");assert.ok(page2.accounts.length>0);assert.equal(page2.has_more,false);
  assert.deepEqual(page2.totals,stress.totals);const allAccounts=[...stress.accounts,...page2.accounts];assert.equal(new Set(allAccounts.map(x=>x.account_id)).size,allAccounts.length);assert.ok(ids.every(x=>allAccounts.some(a=>a.account_id===x.account)),"all synthetic accounts are included");
  const tiny=allAccounts.find(x=>x.account_id===ids[0].account);same(tiny.original_dr,"0.0001","fraction preserved");
  const many=await detail(original_period_id,active.id);assert.equal(many.movements.length,20);assert.equal(many.has_more,true);const many2=await detail(original_period_id,active.id,"&offset=20");assert.ok(many2.movements.length>0);assert.notDeepEqual(many2.movements,many.movements);
  pass("movement summaries and drilldowns paginate across 23 accounts with exact fractional and wide aggregates");
  assert.ok(allAccounts.some(x=>x.account_status==='retired'),"retired accounts remain valid in historical movement reports");
  // The serving endpoint must fail closed on any corrupted document in period,
  // even when the account-specific drilldown would otherwise hide that row.
  const corrupt=ids[0], foreignAccount=randomUUID();
  await sql(`BEGIN; SET LOCAL session_replication_role='replica'; INSERT INTO finance.accounts SELECT (jsonb_populate_record(NULL::finance.accounts,to_jsonb(a)||jsonb_build_object('id','${foreignAccount}'::uuid,'facility_id','${foreignFacility}'::uuid,'code','SYN_FOREIGN_MOV','name','Synthetic foreign account'))).* FROM finance.accounts a WHERE id='${active.id}'::uuid; COMMIT; CREATE TABLE public.synthetic_move_backup AS SELECT e.id,e.lines,e.total_dr,e.total_cr,j.id journal_id,j.lines journal_lines,j.total_dr journal_dr,j.total_cr journal_cr,j.source_snapshot journal_source_snapshot FROM finance.native_ledger_entries e JOIN finance.journals j ON j.id=e.journal_id WHERE e.id='${corrupt.entry}'::uuid;`);
  const change=async(set,body)=>{
    await sql(`BEGIN; SET LOCAL session_replication_role='replica'; UPDATE finance.native_ledger_entries SET ${set} WHERE id='${corrupt.entry}'::uuid; UPDATE finance.journals j SET lines=e.lines,total_dr=e.total_dr,total_cr=e.total_cr FROM finance.native_ledger_entries e WHERE j.id=e.journal_id AND e.id='${corrupt.entry}'::uuid; COMMIT;`);
    try {await body();} finally {await sql(`BEGIN; SET LOCAL session_replication_role='replica'; UPDATE finance.native_ledger_entries e SET lines=b.lines,total_dr=b.total_dr,total_cr=b.total_cr FROM public.synthetic_move_backup b WHERE e.id=b.id; UPDATE finance.journals j SET lines=b.journal_lines,total_dr=b.journal_dr,total_cr=b.journal_cr FROM public.synthetic_move_backup b WHERE j.id=b.journal_id; COMMIT;`);}
  };
  const blocked=async()=>{for(const p of [`${route}?period_id=${original_period_id}`,`${route}/${active.id}?period_id=${original_period_id}`]){const r=await request('GET',p,{session:maker});expect(r,409,'corrupt ledger must fail closed');assert.equal(r.value.item,undefined);}};
  await change(`lines='[42]'::jsonb`,blocked);
  await change(`lines=jsonb_set(lines,'{0,dr}','"NaN"'::jsonb)`,blocked);
  await change(`lines=jsonb_set(lines,'{0,account_id}','"invalid"'::jsonb)`,blocked);
  await change(`lines=jsonb_set(jsonb_set(lines,'{0,account_id}',to_jsonb('${foreignAccount}'::text)),'{0,account_code}',to_jsonb('SYN_FOREIGN_MOV'::text))`,blocked);
  await change(`total_dr=total_dr+1,total_cr=total_cr+1`,blocked);
  for(const snapshot of [`jsonb_set(source_snapshot,'{total_dr}','"999.0000"'::jsonb)`,`jsonb_set(source_snapshot,'{total_dr}',to_jsonb(0.0001::numeric))`,`jsonb_set(source_snapshot,'{recorded_at}','"not-a-date"'::jsonb)`]) {
    await sql(`BEGIN; SET LOCAL session_replication_role='replica'; UPDATE finance.journals SET source_snapshot=${snapshot} WHERE id='${corrupt.journal}'::uuid; COMMIT;`);
    try {await blocked();} finally {await sql(`BEGIN; SET LOCAL session_replication_role='replica'; UPDATE finance.journals j SET source_snapshot=b.journal_source_snapshot FROM public.synthetic_move_backup b WHERE j.id=b.journal_id; COMMIT;`);}
  }

  // Source and source snapshot can agree with each other while differing from
  // the journal; equal totals must not hide a mismatched account/dimension.
  const sourceLines=(await sql(`SELECT lines::text FROM finance.posting_intents WHERE id='${corrupt.source}'::uuid;`)).trim();
  await sql(`BEGIN; SET LOCAL session_replication_role='replica'; UPDATE finance.posting_intents SET lines=jsonb_set(lines,'{0,account_code}',to_jsonb('SYN_SOURCE_CORRUPT'::text)) WHERE id='${corrupt.source}'::uuid; UPDATE finance.journals j SET source_snapshot=jsonb_set(j.source_snapshot,'{lines}',s.lines) FROM finance.posting_intents s WHERE j.id='${corrupt.journal}'::uuid AND s.id='${corrupt.source}'::uuid; COMMIT;`);
  try {await blocked();} finally {await sql(`BEGIN; SET LOCAL session_replication_role='replica'; UPDATE finance.posting_intents SET lines='${sourceLines.replaceAll("'","''")}'::jsonb WHERE id='${corrupt.source}'::uuid; UPDATE finance.journals j SET source_snapshot=b.journal_source_snapshot FROM public.synthetic_move_backup b WHERE j.id=b.journal_id; COMMIT;`);}
  // A reversal may be in another period, but its original must remain inside
  // the original period as well; invalidating both matching dates isolates this guard.
  const originalDate=(await sql(`SELECT accounting_date::text FROM finance.native_ledger_entries WHERE id='${entry_reversed_id}'::uuid;`)).trim();
  await sql(`BEGIN; SET LOCAL session_replication_role='replica'; UPDATE finance.native_ledger_entries e SET accounting_date=(SELECT start_date-1 FROM finance.periods p WHERE p.id=e.period_id) WHERE id='${entry_reversed_id}'::uuid; UPDATE finance.journals j SET accounting_date=e.accounting_date FROM finance.native_ledger_entries e WHERE j.id=e.journal_id AND e.id='${entry_reversed_id}'::uuid; COMMIT;`);
  try{for(const p of [`${route}?period_id=${reversal_period_id}`,`${route}/${base.account_id}?period_id=${reversal_period_id}`]){const res=await request('GET',p,{session:maker});expect(res,409,'invalid original period must fail closed');assert.equal(res.value.item,undefined);}}
  finally{await sql(`BEGIN; SET LOCAL session_replication_role='replica'; UPDATE finance.native_ledger_entries SET accounting_date='${originalDate}'::date WHERE id='${entry_reversed_id}'::uuid; UPDATE finance.journals SET accounting_date='${originalDate}'::date WHERE id='${base.journal_id}'::uuid; COMMIT;`);}
  const rBackup=JSON.parse(await sql(`SELECT to_jsonb(r)::text FROM finance.native_ledger_reversals r WHERE original_entry_id='${entry_reversed_id}'::uuid;`));
  await sql(`BEGIN; SET LOCAL session_replication_role='replica'; UPDATE finance.native_ledger_reversals SET lines='[42]'::jsonb WHERE id='${rBackup.id}'::uuid; COMMIT;`);
  try{for(const p of [`${route}?period_id=${reversal_period_id}`,`${route}/${base.account_id}?period_id=${reversal_period_id}`]){const res=await request('GET',p,{session:maker});expect(res,409,'corrupt reversal must fail closed');assert.equal(res.value.item,undefined);}}
  finally{await sql(`BEGIN; SET LOCAL session_replication_role='replica'; UPDATE finance.native_ledger_reversals SET lines='${JSON.stringify(rBackup.lines).replaceAll("'","''")}'::jsonb WHERE id='${rBackup.id}'::uuid; COMMIT;`);}
  await sql('DROP TABLE public.synthetic_move_backup;');await check(original_period_id);await check(reversal_period_id);
  pass("malformed lines, invalid amounts/identifiers, foreign accounts, mismatched headers and corrupted reversals fail closed");
  // Establish snapshot before a concurrently committed account status change.
  const changing=stress.accounts.find(x=>ids.some(i=>i.account===x.account_id));assert.ok(changing);assert.equal(changing.account_status,'active');
  const lockName=`synthetic_movement_${randomUUID().replaceAll('-','')}`, holderName=`${lockName}_holder`, advisory=4815791051;
  const holder=sql(`SET application_name='${holderName}'; SELECT pg_advisory_lock(${advisory}); SELECT pg_sleep(120);`).catch(()=>{});let writer;
  try {
    let ready=false;for(let i=0;i<100;i++){if(Number(await sql(`SELECT count(*) FROM pg_stat_activity a JOIN pg_locks l ON l.pid=a.pid WHERE a.application_name='${holderName}' AND l.locktype='advisory' AND l.granted;`))>0){ready=true;break;}await delay(100);}assert.ok(ready,'advisory holder not ready');
    writer=sql(`SET application_name='${lockName}'; BEGIN; LOCK TABLE finance.accounts IN ACCESS EXCLUSIVE MODE; ALTER TABLE finance.accounts DISABLE TRIGGER protect_account; UPDATE finance.accounts SET status='retired',retired_by='${maker.user.id}'::uuid,retired_at=now(),retire_reason='Synthetic movement snapshot test',version=version+1 WHERE id='${changing.account_id}'::uuid; SELECT pg_advisory_xact_lock(${advisory}); ALTER TABLE finance.accounts ENABLE TRIGGER protect_account; COMMIT;`);
    let locked=false;for(let i=0;i<100;i++){if(Number(await sql(`SELECT count(*) FROM pg_stat_activity WHERE application_name='${lockName}' AND wait_event_type='Lock' AND wait_event='advisory';`))>0){locked=true;break;}await delay(100);}assert.ok(locked,'synthetic account writer did not hold lock');
    const pending=get(original_period_id);let waiting=false;for(let i=0;i<120;i++){if(Number(await sql(`SELECT count(*) FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock' AND query ILIKE '%WITH params AS%' AND application_name NOT IN ('${lockName}','${holderName}');`))>0){waiting=true;break;}await delay(100);}assert.ok(waiting,'movement reader did not wait for synthetic table lock');
    await sql(`SELECT pg_cancel_backend(pid) FROM pg_stat_activity WHERE application_name='${holderName}';`);await holder;await writer;const during=await pending;
    assert.equal(during.accounts.find(x=>x.account_id===changing.account_id)?.account_status,'active','reader retains original snapshot');
    const after=await get(original_period_id);assert.equal(after.accounts.find(x=>x.account_id===changing.account_id)?.account_status,'retired','new read sees committed status');assert.ok(Date.parse(during.checked_at)<=Date.parse(after.checked_at));
  } finally {
    await sql(`SELECT pg_cancel_backend(pid) FROM pg_stat_activity WHERE application_name='${holderName}';`).catch(()=>{});await holder;if(writer)await writer.catch(()=>{});
    await sql(`BEGIN; SET LOCAL session_replication_role='replica'; UPDATE finance.accounts SET status='active',retired_by=NULL,retired_at=NULL,retire_reason='',version=version-1 WHERE id='${changing.account_id}'::uuid; COMMIT;`);
  }
  pass('movement overview uses a consistent snapshot across a concurrent account change');

  if(process.argv.includes('--native-movements-ui')) {
    const fixture=path.join(root,'work/t19-native-movements-ui-fixture.json'),done=path.join(root,'work/t19-native-movements-ui-done');await unlink(done).catch(()=>{});
    const acct=allAccounts.find(x=>x.account_id===base.account_id);assert.ok(acct,"original account must appear in the paginated summary");
    const reversedAccount=b.accounts.find(x=>x.account_id===base.account_id);assert.ok(reversedAccount);
    await writeFile(fixture,JSON.stringify({origin,email:email('maker'),password,totp_secret:makerSecret,original_period_id,reversal_period_id,account_id:acct.account_id,account_code:acct.account_code,expected_original_dr:acct.original_dr,expected_reversal_dr:reversedAccount.reversal_dr,entry_id:entry_reversed_id}),{mode:0o600,flag:'wx'});
    setMovementFixtureCreated?.(true);
    try {console.log(`NATIVE_MOVEMENTS_UI_READY ${origin}`);const deadline=Date.now()+15*60000;let complete=false;while(Date.now()<deadline){try{await access(done);complete=true;break;}catch{}await delay(1000);}if(!complete)throw Error('Synthetic movement UI handoff timed out');}
    finally {await unlink(fixture).catch(()=>{});await unlink(done).catch(()=>{});setMovementFixtureCreated?.(false);}
  }
}
