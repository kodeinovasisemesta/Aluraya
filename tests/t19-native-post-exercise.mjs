import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import { spawn } from "node:child_process";
import path from "node:path";

// Fixture is generated only inside T11's newly created disposable DB. The two
// primary journals originate from real charge and receipt owner flows.
export async function exerciseNativePosting({call,item,sql,maker,checker,clinician,facility,chargeIntent,receiptIntent,journalFixture,date,key,pass,env,dbURL,root}) {
  const journalBase="finance/journals";
  let settlement=await item("GET",`${journalBase}/${journalFixture.journal_draft_id}`,maker);
  settlement=await item("POST",`${journalBase}/${settlement.id}/submit`,maker,{version:settlement.version});
  settlement=await item("POST",`${journalBase}/${settlement.id}/approve`,checker,{version:settlement.version});
  assert.equal(settlement.source_id,receiptIntent.id);
  const labels=["owner_race","withdraw_race","posting_race","audit","retire","other","draft","cancelled"];
  const clones=Object.fromEntries(labels.map(label=>[label,randomUUID()]));
  const values=Object.values(clones).map(id=>`('${id}'::uuid)`).join(",");
  await sql(`INSERT INTO finance.posting_intents SELECT (jsonb_populate_record(NULL::finance.posting_intents,to_jsonb(i)||jsonb_build_object('id',v.id,'source_key','synthetic.post:'||v.id::text,'created_at',now()))).* FROM finance.posting_intents i CROSS JOIN (VALUES ${values}) v(id) WHERE i.id='${chargeIntent.id}'::uuid;`);
  let later=await item("POST","finance/periods",maker,{code:"SYN_POST_CANCEL",name:"Synthetic posting cancelled period",start_date:date(10),end_date:date(12)},201);
  later=await item("POST",`finance/periods/${later.id}/submit`,maker,{version:later.version});later=await item("POST",`finance/periods/${later.id}/approve`,checker,{version:later.version});
  const journals={charge:journalFixture.journal_approved_id,settlement:settlement.id};
  for(const label of labels){
    let j=await item("POST",journalBase,maker,{source_kind:"intent",source_id:clones[label],period_id:label==="cancelled"?later.id:journalFixture.journal_period_id,accounting_date:label==="cancelled"?date(10):date(0),reason:"Synthetic posting journal fixture",evidence_ref:"SYN-POST-TEST",idempotency_key:key()},201);
    if(label!=="draft"){j=await item("POST",`${journalBase}/${j.id}/submit`,maker,{version:j.version});j=await item("POST",`${journalBase}/${j.id}/approve`,checker,{version:j.version});}
    journals[label]=j.id;
  }
  const fixture={facility,maker:maker.user.id,checker:checker.user.id,clinician:clinician.user.id,journals,cancelledPeriod:later.id};
  const commandEnv={...env,TEST_DATABASE_URL:dbURL(process.env.MIGRATOR_DATABASE_URL),ALURAYA_SYNTHETIC_POST_FIXTURE:JSON.stringify(fixture),ALURAYA_NATIVE_POST_TEST:"1",ALURAYA_SYNTHETIC_RUNTIME_DSN:dbURL(process.env.DATABASE_URL)};
  const args=["test","-tags","aluraya_testfixture","./internal/modules/finance","-run","^TestNativePostingIntegration$","-count=1","-v"];
  await new Promise((resolve,reject)=>{
    const child=spawn("go",args,{cwd:path.join(root,"backend"),env:commandEnv,stdio:["ignore","pipe","pipe"]});
    let output="";child.stdout.on("data",v=>{output=(output+v).slice(-20000)});child.stderr.on("data",v=>{output=(output+v).slice(-20000)});
    child.once("error",()=>reject(Error("Synthetic Go integration test could not start")));
    child.once("close",code=>{if(code===0){console.log(output);resolve();}else reject(Error("Synthetic native posting Go integration failed:\n"+output));});
  });
  pass("native posting Go integration uses real charge and receipt owners and a disposable migrated database");
}
