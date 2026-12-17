// Extra synthetic services for the disposable registration-to-ledger scenario.
// Every operation uses the owning API and its own actor. No direct database writes.
import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import { baseTariffOptions, firstRelease, suggestedBaseTariff, tariffReferences } from "../apps/web/src/features/revenue/base-tariff.ts";
import { seedExtendedDemo } from "../deploy/seed-outpatient-extended.mjs";

const key = () => ({idempotency_key:randomUUID()});
const reason = "Simulasi layanan rawat jalan";
const evidence = "SYN-RJ-COMPLETE";
const pharmacyPath = "pharmacy/dispensing/";
const iso = (minutes=0) => new Date(Date.now()+minutes*60000).toISOString();

export async function prepareServices({request, get, login, approve, bindStaff, admin, validator,
  accounts, pharmacyVerifier, unit, facility, template, today}) {
  const lab = await login(accounts.lab);
  const radiology = await login(accounts.radiologi);
  const pharmacy = await login(accounts.apoteker);
  const catalog = (kind,code) => approve("master/catalogs",admin,validator,{
    kind,code,name:"DEMO "+code,code_system:"SYNTHETIC",code_version:"1",effective_from:today,mapping:{},
  });
  const tariff = (code,service_kind,service_code,price) => approve("revenue/tariffs",admin,validator,{
    code,name:"DEMO "+code,currency:"IDR",service_kind,service_code,price,effective_from:today,
  });
  // Model the older local package first. Sprint 2 may not replace its
  // prices, alter existing assignments or refill a previously used batch.
  const diagnosticAction = "DEMO_DX_AUTH";
  await catalog("procedure",diagnosticAction);
  const validatorID = await bindStaff(validator,"doctor","DEMO_LAB_VALIDATOR",diagnosticAction);
  for (const [kind,code,price] of [["lab","DEMO_LAB","50000"],["radiology","DEMO_RAD","100000"]]) {
    const exam = await catalog("examination",code+"_TEST");
    await approve("diagnostics/profiles",admin,validator,{
      ...key(),code:code+"_PROFILE",name:"DEMO "+kind,kind,examination_code:exam.code,
      unit_id:unit,validation_action_code:diagnosticAction,method:"SIMULASI_MANUAL",
      specimen_type:kind==="lab"?"SIMULASI_SPESIMEN":"",result_unit:kind==="lab"?"UNIT_SIMULASI":"",
      reference_range:kind==="lab"?"SIMULASI_BUKAN_RENTANG_KLINIS":"",
    });
    await tariff(code+"_TARIFF","examination",exam.code,price);
  }

  const rxAction = "DEMO_PHARM_AUTH";
  await catalog("procedure",rxAction);
  await bindStaff(admin,"pharmacist","DEMO_PREP",rxAction);
  const verifierID = await bindStaff(pharmacyVerifier,"pharmacist","DEMO_VERIFIER",rxAction);
  const policy = await approve(pharmacyPath+"policies",admin,validator,{
    ...key(),code:"DEMO_PHARM_POLICY",name:"DEMO Farmasi",unit_id:unit,action_code:rxAction,safety_template_id:template.id,
  });
  const originalDrug = await approve("pharmacy/formulary",admin,validator,{
    code:"DEMO_FAKE_DRUG",name:"DEMO Item Sintetis",dosage_form:"SIMULASI",strength:"SIMULASI",
    base_unit:"UNIT",dispense_unit:"UNIT",conversion_factor:"1.000000",control_class:"regular",
    code_system:"SYNTHETIC",code_version:"1",effective_from:today,mapping:{},
  });
  await tariff("DEMO_PHARM_PRICE","drug",originalDrug.code,"15000");
  const warehouse = await get("master/organization/warehouses",admin,{
    parent_id:facility,code:"DEMO_WAREHOUSE",name:"DEMO Gudang",
  });
  const location = await get("supply/locations",admin,{
    ...key(),warehouse_id:warehouse.id,code:"DEMO_PHARM_SHELF",name:"DEMO Rak Farmasi",
  });
  const item = await get("supply/items",admin,{
    ...key(),code:originalDrug.code+"_ITEM",name:"DEMO Item Farmasi",kind:"drug",drug_code:originalDrug.code,serial_tracked:false,expiry_required:true,
  });
  const batch = await get("supply/batches",admin,{
    ...key(),item_id:item.id,code:"DEMO_PHARM_BATCH",serial_number:"",expires_on:iso(30*1440).slice(0,10),
    status:"released",reason,evidence_ref:evidence,
  });
  await request("supply/receipts",admin,{
    ...key(),batch_id:batch.id,location_id:location.id,base_quantity:"100",kind:"receipt",source_key:randomUUID(),evidence_ref:evidence,occurred_at:iso(),reason,
  });
  const seed = () => seedExtendedDemo(request,admin,validator);
  await assert.rejects(seedExtendedDemo(request,admin,admin),/pemeriksa lokal/);
  await assert.rejects(seedExtendedDemo(request,{...admin,local_demo_password_only:false},validator),/pemeriksa lokal/);
  const {preparerID,diagnostics,drug,drugRate,stock} = await seed();
  const again = await seed();
  assert.equal(again.preparerID,preparerID);
  assert.deepEqual(again.stock,stock);
  assert.notEqual(batch.id,stock.batch_id);
  assert.deepEqual(again.diagnostics.map(d=>d.profile.id),diagnostics.map(d=>d.profile.id));
  assert.equal(again.drugRate.id,drugRate.id);
  const rates = (await request("revenue/tariffs",admin)).items;
  for (const [code,price] of [["DEMO_LAB_TARIFF","50000.0000"],["DEMO_RAD_TARIFF","100000.0000"],["DEMO_PHARM_PRICE","15000.0000"]]) {
    assert.equal(rates.find(rate=>rate.code===code && rate.status==="active")?.price,price);
  }
  const checkStock = async (onHand,reserved) => {
    const old = (await request("supply/balances?batch_id="+batch.id,pharmacy)).items;
    assert.equal(old.find(v=>v.location_id===location.id)?.on_hand,"100.0000");
    const balances = await request("supply/balances?batch_id="+stock.batch_id,pharmacy);
    const row = balances.items.find(v=>v.location_id===location.id && v.batch_id===stock.batch_id);
    assert.equal(row?.on_hand,onHand);
    assert.equal(row.reserved,reserved);
  };
  await checkStock("100.0000","0.0000");
  console.log("PASS restricted S2 seed replay, existing tariffs and original stock preserved");

  async function provide({eid,doctor,nurse,desk,bound,clinical,notify,inspectTariff}) {
    const prefix = "emr/encounters/"+eid;
    const order = async (kind,code,prescription) => {
      const draft = await get(prefix+"/orders",doctor,{
        ...clinical(),kind,code,priority:"routine",instructions:"Simulasi terisolasi",quantity:"1",requested_at:iso(),prescription,
      });
      return get("emr/orders/"+draft.id+"/submit",doctor,{...clinical(),version:draft.version});
    };
    const exams = [];
    for (const service of diagnostics) {
      const actor = service.kind==="lab" ? lab : radiology;
      exams.push({...service,actor,order:await order(service.kind,service.code)});
    }
    const {item:safety} = await request(prefix+"/safety",doctor,{
      ...clinical(),version:0,allergy_status:"reviewed_none",allergies:[],problems:[],source:reason,reviewed_at:iso(),
    },"PUT");
    const rx = await order("prescription",drug.code,{
      dose:"1.0000",dose_unit:"UNIT",route:"SYN_ROUTE",frequency:"SYN_FREQUENCY",duration:"SYN_DURATION",quantity_unit:drug.dispense_unit,
      allergy_review_version:safety.version,allergy_review_confirmed:true,allergy_review_reason:reason,
    });
    await notify("orders");
    // A lab operator cannot read radiology work, and vice versa.
    await assert.rejects(request("diagnostics/worklist?kind=radiology",lab),{status:403});
    await assert.rejects(request("diagnostics/worklist?kind=lab",radiology),{status:403});
    for (const exam of exams) {
      await runDiagnostic({request,get,validator,validatorID,bound,inspectTariff,...exam});
    }
    const results = (await request(prefix+"/diagnostic-results",doctor)).items;
    assert.deepEqual(results.map(v=>v.order_id).sort(),exams.map(v=>v.order.id).sort());
    console.log("PASS lab and radiology release replay, modality access, both reports in EMR");
    await dispense({request,get,bound,rx,policy,pharmacy,pharmacyVerifier,preparerID,verifierID,drugRate,stock,
      checkStock,doctor,nurse,desk,inspectTariff});
    await seed();
    await checkStock("99.0000","0.0000");
    await notify("results");
    console.log("PASS pharmacy roles, independent verification, handover replay and stock 100 → 99");
  }
  return {provide,checkStock,sessions:{lab,radiology,pharmacy,pharmacyVerifier,validator}};
}

async function activeCase(request,actor,key,id) {
  const {items} = await request("workspace/tasks",actor);
  assert.deepEqual(items.map(item => [item.key,item.count,item.target_id]), [[key,1,id]]);
}

// Feed actual API results into the same selectors that the two forms use.
async function preselection(request,actor,prefix,order,eventTime,rate) {
  const page = await request(prefix+"references?kind=tariff&limit=100&offset=0",actor);
  const options = baseTariffOptions(tariffReferences(page),rate.service_kind,rate.service_code);
  const suggested = suggestedBaseTariff(options,order.base_tariff_eligible,eventTime);
  assert.equal(suggested?.id,rate.id,"Expected an explicit self-pay suggestion for "+rate.code);
  assert.equal(suggested.price,rate.price);
  return suggested.id;
}

async function runDiagnostic({request,get,validator,validatorID,bound,inspectTariff,kind,actor,order,profile,rate}) {
  const lab = kind==="lab";
  const pending = await request("diagnostics/worklist?kind="+kind,actor);
  assert.ok(pending.items.some(v=>v.id===order.id));
  const accepted = await get("diagnostics/cases",actor,{...bound,...key(),order_id:order.id,profile_id:profile.id});
  const path = "diagnostics/cases/"+accepted.id;
  await activeCase(request,actor,kind+"_case",accepted.id);
  const data = () => ({...bound,...key(),reason,evidence_ref:evidence});
  const step = async (verb,extra) => {
    const {version} = await get(path,actor);
    return get(path+"/"+verb,actor,{...data(),version,...extra});
  };
  if (lab) {
    const specimen = await step("specimens",{reason:undefined,specimen_type:profile.specimen_type,collected_at:iso()});
    await get("diagnostics/specimens/"+specimen.id+"/receive",actor,{
      ...data(),version:specimen.version,scanned_barcode:specimen.barcode,occurred_at:iso(),
    });
  } else {
    await step("schedule",{modality:"SYN_MODALITY",starts_at:iso(-2),ends_at:iso(10)});
    await step("study",{status:"unavailable",study_instance_uid:"",archive_code:"",reason:"Simulasi tanpa PACS"});
  }
  await step("start",{scanned_barcode:accepted.barcode});
  await step("perform",{performed_at:iso()});
  const draft = await step("results",{
    reason:undefined,evidence_ref:undefined,method:profile.method,unit:profile.result_unit,reference_range:profile.reference_range,
    value:lab?"1.0000":"",interpretation:"",report:"Laporan simulasi terisolasi",source:"manual",observed_at:iso(),critical:false,critical_summary:"",
  });
  const resultPath = "diagnostics/results/"+draft.id;
  const validated = await get(resultPath+"/validate",validator,{...data(),version:draft.version});
  const current = await request(path+"/context",validator);
  assert.ok(firstRelease(current.item,validated,false));
  const tariff_id = await preselection(request,validator,"diagnostics/",current.order,current.item.performed_at,rate);
  await inspectTariff?.(kind,validator,accepted.id,tariff_id);
  const release = {...data(),version:validated.version,validator_staff_id:validatorID,tariff_id};
  for (let i=0;i<2;i++) {
    const result = await get(resultPath+"/release",validator,release);
    assert.equal(result.id,draft.id);
    assert.equal(result.status,"released");
  }
}

async function dispense({request,get,bound,rx,policy,pharmacy,pharmacyVerifier,preparerID,verifierID,drugRate,stock,
  checkStock,doctor,nurse,desk,inspectTariff}) {
  const pending = await request(pharmacyPath+"worklist",pharmacy);
  assert.ok(pending.items.some(v=>v.id===rx.id));
  const c = await get(pharmacyPath+"cases",pharmacy,{...bound,...key(),order_id:rx.id,policy_id:policy.id});
  const path = pharmacyPath+"cases/"+c.id;
  await activeCase(request,pharmacy,"dispensing_case",c.id);
  assert.equal((await request(path+"/context",pharmacy)).order.id,rx.id);
  assert.equal((await get(path,doctor)).id,c.id);
  for (const denied of [nurse,desk]) await assert.rejects(request(path,denied),{status:403});
  const data = (version,pharmacist_staff_id) => ({...bound,...key(),version,pharmacist_staff_id,reason,evidence_ref:evidence});
  await get(path+"/reviews",pharmacy,{
    ...data(c.version,preparerID),allergy_status:"reviewed_none",interaction_status:"reviewed_none",findings:"Simulasi farmasi",
    source_ref:evidence,decision:"approved",
  });
  const updated = await get(path,pharmacy);
  const prepared = await request(path+"/preparations",pharmacy,{
    ...data(updated.version,preparerID),kind:"normal",quantity:"1",allocations:[{...stock,quantity:"1"}],instructions:"Label simulasi",
  });
  await checkStock("100.0000","1.0000");
  assert.equal(prepared.lines.length,1);
  const prep = pharmacyPath+"preparations/"+prepared.item.id;
  await assert.rejects(request(prep+"/verify",pharmacy,data(prepared.item.version,preparerID)),{status:403});
  const verified = await get(prep+"/verify",pharmacyVerifier,data(prepared.item.version,verifierID));
  const current = await request(path+"/context",pharmacyVerifier);
  const handed_at = iso();
  const tariff_id = await preselection(request,pharmacyVerifier,pharmacyPath,current.order,handed_at,drugRate);
  await inspectTariff?.("drug",pharmacyVerifier,c.id,tariff_id);
  const handover = {
    ...data(verified.version,verifierID),recipient_name:"DEMO Penerima",recipient_role:"patient",handed_at,
    tariffs:[{line_id:prepared.lines[0].id,tariff_id}],
  };
  await request(prep+"/commit",pharmacyVerifier,handover);
  await request(prep+"/commit",pharmacyVerifier,handover);
  await checkStock("99.0000","0.0000");
}
