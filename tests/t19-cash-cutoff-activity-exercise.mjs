import assert from 'node:assert/strict';
// Boundary cases use the exact PostgreSQL microsecond timestamps of an actual T11 refund.
export async function exerciseCutoffActivity({call,item,sql,maker,checker,source,coaID,key,pass,request,expect,delay}) {
  const base='finance/cash-bank-accounts';
  const sourceID=source.id;
  assert.match(sourceID,/^[a-f0-9-]{36}$/);
  const date=(await sql(`SELECT to_char(occurred_at AT TIME ZONE 'Asia/Jakarta','YYYY-MM-DD') FROM finance.settlement_intents WHERE id='${sourceID}'::uuid;`)).trim();
  const stamps=(await sql(`SELECT to_char((occurred_at - interval '1 microsecond') AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')||'|'||to_char(occurred_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')||'|'||to_char((occurred_at + interval '1 microsecond') AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"') FROM finance.settlement_intents WHERE id='${sourceID}'::uuid;`)).trim().split('|');
  assert.equal(stamps.length,3);
  for (const [idx,expected] of ['at_or_after','at_or_after','before'].entries()) {
    let cash=await item('POST',base,maker,{code:`SYN_CUTOFF_BOUNDARY_${idx}`,name:`Synthetic boundary ${idx}`,kind:'cash',coa_account_id:coaID,bank_name:'',account_last4:'',opening_amount:'0',opening_date:date,opening_evidence:'Synthetic boundary account evidence',request_key:key()},201);
    cash=await item('POST',`${base}/${cash.id}/submit`,maker,{version:cash.version});
    cash=await item('POST',`${base}/${cash.id}/approve`,checker,{version:cash.version});
    let bind=await item('POST',`${base}/${cash.id}/refunds/${sourceID}/bind`,maker,{request_key:key(),evidence_ref:'Synthetic cutoff boundary source'},201);
    const initial=await call('GET',`${base}/${cash.id}/activity`,maker);
    assert.equal(initial.cutoff,null);assert.equal(initial.items.find(x=>x.binding_id===bind.id)?.cutoff_relation,null);
    let cutoff=await item('POST',`${base}/${cash.id}/cutoff`,maker,{cutoff_at:stamps[idx],evidence_ref:'Synthetic exact microsecond cutoff',request_key:key()},201);
    cutoff=await item('POST',`${base}/${cash.id}/cutoff/submit`,maker,{version:cutoff.version});
    const preapproval=await call('GET',`${base}/${cash.id}/activity`,maker);assert.equal(preapproval.cutoff,null);assert.equal(preapproval.items.find(x=>x.binding_id===bind.id)?.cutoff_relation,null);
    if(idx===0){
      await sql("CREATE FUNCTION audit.synthetic_hold_cutoff_activity() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='finance.cash_bank_activity.list' THEN PERFORM pg_advisory_xact_lock(91234568); END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_hold_cutoff_activity BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_hold_cutoff_activity();");
      const hold=sql('SELECT pg_advisory_lock(91234568); SELECT pg_sleep(8); SELECT pg_advisory_unlock(91234568);');
      try {
        await delay(350);const pending=request('GET',`${base}/${cash.id}/activity`,{session:maker});
        let blocked=false;for(let i=0;i<60;i++){if(Number((await sql("SELECT count(*) FROM pg_stat_activity WHERE datname=current_database() AND wait_event='advisory';")).trim())>0){blocked=true;break;}await delay(50);}assert.ok(blocked,'snapshot read must wait at audit');
        cutoff=await item('POST',`${base}/${cash.id}/cutoff/approve`,checker,{version:cutoff.version});
        const earlier=expect(await pending,200,'activity pre-approval snapshot');assert.equal(earlier.cutoff,null);assert.equal(earlier.items.find(x=>x.binding_id===bind.id)?.cutoff_relation,null);
      } finally {await hold;await sql('DROP TRIGGER synthetic_hold_cutoff_activity ON audit.events; DROP FUNCTION audit.synthetic_hold_cutoff_activity();');}
    } else cutoff=await item('POST',`${base}/${cash.id}/cutoff/approve`,checker,{version:cutoff.version});
    const out=await call('GET',`${base}/${cash.id}/activity`,maker);
    assert.equal(out.cutoff?.id,cutoff.id);assert.equal(out.cutoff?.version,cutoff.version);
    assert.equal(out.items.find(x=>x.binding_id===bind.id)?.cutoff_relation,expected,`activity ${idx} cutoff boundary`);
    bind=await item('POST',`${base}/${cash.id}/refund-bindings/${bind.id}/cancel`,checker,{version:bind.version,reason:'Release synthetic boundary refund'});
    assert.equal(bind.status,'cancelled');
  }
  pass('activity before, exactly at, and after cutoff at microsecond precision; draft ignored');
}
