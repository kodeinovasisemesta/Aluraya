import assert from 'node:assert/strict';

// Uses only isolated synthetic users and cash master created by the parent runner.
export async function exerciseCashCutoff({call,item,request,expect,sql,base,record,fm,fr,fv,noMfa,clinician,key,pass,ledgerSnapshot}) {
  const path=`${base}/${record.id}/cutoff`;
  const data=(cutoff='2026-01-01T00:00:00+07:00')=>({cutoff_at:cutoff,evidence_ref:'Synthetic cash count at explicit cutoff',request_key:key()});
  const before=await ledgerSnapshot();
  expect(await request('GET',path),401,'anonymous cutoff');
  await call('GET',path,noMfa,undefined,403);
  await call('GET',path,clinician,undefined,403);
  await call('POST',path,fv,data(),403);
  await call('POST',path,fr,data(),403);
  expect(await request('POST',path,{session:fm,csrf:'bad',body:data()}),403,'cutoff CSRF');
  assert.equal((await call('GET',path,fv)).item,null);
  for(const ts of ['2025-12-31T23:59:59+07:00','2026-01-02T00:00:00+07:00','2026-01-01T00:00:00','2026-02-30T00:00:00+07:00','2026-01-01T00:00:00.1234567+07:00']) await call('POST',path,fm,data(ts),422);
  const input=data('2025-12-31T17:00:00Z'); // midnight WIB on opening_date
  const creates=await Promise.all([request('POST',path,{session:fm,body:input}),request('POST',path,{session:fm,body:input})]);
  assert.deepEqual(creates.map(x=>x.response.status).sort(),[200,201]);
  let cutoff=creates[0].value.item;assert.equal(cutoff.id,creates[1].value.item.id);assert.equal(cutoff.status,'draft');
  await call('POST',path,fm,{...input,evidence_ref:'Different same key evidence'},409);
  await call('POST',path,fm,data(),409);
  pass('cutoff MFA, roles, valid WIB date, RFC3339 precision and create replay');
  await call('PATCH',path,fm,{version:cutoff.version+1,cutoff_at:'2026-01-01T01:00:00+07:00',evidence_ref:'Synthetic correction evidence'},409);
  cutoff=await item('PATCH',path,fm,{version:cutoff.version,cutoff_at:'2026-01-01T01:00:00+07:00',evidence_ref:'Synthetic corrected cutoff evidence'});
  cutoff=await item('POST',`${path}/submit`,fm,{version:cutoff.version});
  await call('POST',`${path}/approve`,fm,{version:cutoff.version},403);
  cutoff=await item('POST',`${path}/return`,fr,{version:cutoff.version,reason:'Synthetic return for correction'});assert.equal(cutoff.status,'draft');
  cutoff=await item('POST',`${path}/submit`,fm,{version:cutoff.version});
  const historyBefore=(await call('GET',`${path}/history`,fv)).items.length;
  await sql("CREATE FUNCTION audit.synthetic_block_cash_cutoff() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='finance.cash_bank_cutoff.approve' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$; CREATE TRIGGER synthetic_block_cash_cutoff BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_cash_cutoff();");
  try {await call('POST',`${path}/approve`,fr,{version:cutoff.version},503);} finally {await sql('DROP TRIGGER synthetic_block_cash_cutoff ON audit.events; DROP FUNCTION audit.synthetic_block_cash_cutoff();');}
  const failed=(await call('GET',path,fv)).item;assert.equal(failed.status,'submitted');assert.equal(failed.version,cutoff.version);assert.equal((await call('GET',`${path}/history`,fv)).items.length,historyBefore);
  pass('cutoff review audit failure rolls back status and history');
  const approvals=await Promise.all([request('POST',`${path}/approve`,{session:fr,body:{version:cutoff.version}}),request('POST',`${path}/approve`,{session:fr,body:{version:cutoff.version}})]);
  assert.deepEqual(approvals.map(x=>x.response.status).sort(),[200,409]); cutoff=approvals.find(x=>x.response.status===200).value.item;
  assert.equal(cutoff.status,'approved');assert.equal(new Date(cutoff.cutoff_at).toISOString(),'2025-12-31T18:00:00.000Z');
  await call('POST',`${path}/cancel`,fm,{version:cutoff.version,reason:'Synthetic cancellation reason'},409);
  await call('PATCH',path,fm,{version:cutoff.version,cutoff_at:'2026-01-01T02:00:00+07:00',evidence_ref:'Synthetic immutable evidence'},409);
  assert.ok((await call('GET',`${path}/history`,fv)).items.length>=5);
  let bypass=false;
  try {await sql(`SET ROLE aluraya_runtime; UPDATE finance.cash_bank_cutoffs SET cutoff_at=cutoff_at+interval '1 hour',version=version+1 WHERE id='${cutoff.id}'::uuid;`);bypass=true;} catch {}
  assert.equal(bypass,false,'SQL guard must reject editing approved cutoff');
  let tampered=false;
  try {await sql(`SET ROLE aluraya_runtime; UPDATE finance.cash_bank_cutoff_history SET reason='tampered' WHERE cutoff_id='${cutoff.id}'::uuid;`);tampered=true;} catch {}
  assert.equal(tampered,false,'cutoff history is append-only to runtime');
  assert.equal(await ledgerSnapshot(),before,'cutoff must not change ledger, billing or settlement');
  pass('independent review, approval race, approved immutable and no posting');
  return cutoff;
}
