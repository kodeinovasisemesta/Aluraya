// Opt-in only. Additive fixtures for an existing synthetic outpatient facility.
// No resets, replacement prices, clinical events, payments or automatic posting.
import { randomUUID } from "node:crypto";
import { lstat, readFile } from "node:fs/promises";
import { fileURLToPath } from "node:url";
import { localAPI } from "./local-demo-api.mjs";

const key = () => ({idempotency_key:randomUUID()});
const day = time => new Intl.DateTimeFormat("sv-SE",{timeZone:"Asia/Jakarta"}).format(time);
const email = label => label+".test@aluraya.local";
const check = (valid, description) => {
  if (!valid) throw new Error("Periksa data simulasi "+description+".");
};

function single(rows, predicate, label) {
  const matches = rows.filter(predicate);
  check(matches.length <= 1,label);
  return matches[0];
}

export async function seedExtendedDemo(request, admin, reviewer) {
  check(admin.local_demo_password_only===true && reviewer.local_demo_password_only===true &&
    admin.user.role==="admin" && admin.user.email===email("admin") &&
    reviewer.user.role==="admin" && reviewer.user.email===email("reviewer") &&
    admin.user.facility_id===reviewer.user.facility_id && admin.user.unit_id===reviewer.user.unit_id,
    "administrator dan pemeriksa lokal");
  const unit_id = admin.user.unit_id;
  const {users} = await request("admin/users",admin);
  check(users.length<200 && users.every(u=>u.email.endsWith("@aluraya.local")),"fasilitas khusus demo lokal");
  function actor(label,role) {
    const user = users.find(u=>u.email===email(label));
    check(user?.active && user.unit_id===unit_id && (!role || user.role===role),label);
    return user;
  }
  actor("lab","laboratorium");
  actor("radiologi","radiologi");
  const pharmacist = actor("apoteker","apoteker");

  const post = async (route,body,session=admin) => (await request(route,session,body)).item;
  async function list(path) {
    const rows = [];
    for (let offset=0;offset<5000;offset+=100) {
      const join = path.includes("?") ? "&" : "?";
      const page = await request(path+join+"limit=100&offset="+offset,admin);
      rows.push(...page.items);
      if (page.items.length<100) return rows;
    }
    throw new Error("Daftar lebih besar dari cakupan demo lokal.");
  }
  const find = async (route,code) => single(await list(route),r=>r.code===code,code);
  const staff = await list("people/staff");
  for (const [code,login] of [["DEMO_DOC","dokter"],["DEMO_NURSE","perawat"],
    ["DEMO_LAB_VALIDATOR","reviewer"],["DEMO_VERIFIER","apoteker.verifikasi"]]) {
    check(staff.some(s=>s.active && s.employee_code===code && s.user_id===actor(login).id),code);
  }
  const consultation = await find("revenue/tariffs","DEMO_CONSULT_PRICE");
  check(consultation?.status==="active" && consultation.price==="75000.0000" &&
    consultation.service_code==="DEMO_CONSULT","tarif konsultasi");
  const location = await find("supply/locations","DEMO_PHARM_SHELF");
  const policy = await find("pharmacy/dispensing/policies","DEMO_PHARM_POLICY");
  check(location?.active && policy?.unit_id===unit_id && policy.action_code==="DEMO_PHARM_AUTH" &&
    policy.status==="active","rak dan kebijakan farmasi");
  const profiles = await list("diagnostics/profiles");
  const cases = [["lab","LAB","100000.0000"],["radiology","RAD","150000.0000"]].map(([kind,suffix,price])=>{
    const code = "DEMO_"+suffix+"_PROFILE";
    const base = single(profiles,p=>p.code===code,code);
    check(base?.status==="active" && base.unit_id===unit_id && base.kind===kind &&
      base.validation_action_code.startsWith("DEMO_") && base.method==="SIMULASI_MANUAL",code);
    return {prefix:"DEMO_S2_"+suffix,base,price};
  });

  // Resume only untouched documents owned by the demo setup accounts. Never
  // silently adopt a returned draft, a replacement revision or a changed rate.
  async function reviewed(path, existing, input, target="active") {
    const diagnostic = path==="diagnostics/profiles";
    const command = data => diagnostic ? {...key(),...data} : data;
    const row = existing || await post(path,command(input));
    const subject = input.code || path;
    check(row.created_by===admin.user.id && (!row.submitted_by || row.submitted_by===admin.user.id) &&
      !row.contract_id && !row.service_class_id && (!row.effective_until || input.effective_until) &&
      !row.superseded_from && !row.effective_to,subject);
    for (const [field,value] of Object.entries(input)) {
      if (field==="mapping") check(row.mapping && !Object.keys(row.mapping).length,subject);
      else if (typeof value==="string" && value.endsWith("Z") && Number.isFinite(Date.parse(value))) {
        check(Date.parse(row[field])===Date.parse(value),subject+" "+field);
      } else check(row[field]===value,subject+" "+field);
    }
    let current = row;
    const route = path+"/"+row.id;
    if (current.status==="draft" && current.version===1 && !current.reviewed_by)
      current = await post(route+"/submit",command({version:current.version}));
    if (["submitted","review"].includes(current.status) && current.version===2 && !current.reviewed_by)
      current = await post(route+"/approve",command({version:current.version}),reviewer);
    check(current.status===target && current.reviewed_by===reviewer.user.id && current.version===3,subject);
    return current;
  }

  // Link only the dedicated synthetic pharmacist. Reuse staff and grants on
  // future days. All other assignments and credentials are left unchanged.
  const employee_code = "DEMO_S2_PREP";
  const name = "DEMO S2 Apoteker Penyiap";
  const known = single(staff,s=>s.employee_code===employee_code || s.user_id===pharmacist.id,employee_code);
  const prep = known || await post("people/staff",{employee_code,name,profession:"pharmacist",user_id:pharmacist.id});
  check(prep.active && prep.employee_code===employee_code && prep.user_id===pharmacist.id && prep.name===name &&
    prep.profession==="pharmacist" && prep.created_by===admin.user.id && prep.version===1,employee_code);
  const staff_id = prep.id;
  const since = Date.parse(day(new Date(prep.created_at))+"T00:00:00+07:00");
  const after = days => new Date(since+days*86400000).toISOString();
  const today = day(new Date());
  check(Date.now()<Date.parse(after(300)),"masa berlaku penugasan S2");
  const owned = async kind => single(await list("people/"+kind+"?staff_id="+staff_id),()=>true,kind);
  const assignment = await owned("assignments") || await post("people/assignments",{
    staff_id,unit_id,effective_from:after(0),effective_until:after(365),
  });
  check(assignment.active && assignment.unit_id===unit_id && assignment.created_by===admin.user.id &&
    assignment.version===1 && Date.parse(assignment.effective_from)===since &&
    Date.parse(assignment.effective_until)===Date.parse(after(365)),"penugasan S2");
  const credential = await reviewed("people/credentials",await owned("credentials"),{
    staff_id,document_type:"SYNTHETIC-LICENSE",number:"DEMO-S2-PHARM",issuer:"Demo lokal",
    valid_from:after(0),valid_until:after(360),
  },"approved");
  await reviewed("people/privileges",await owned("privileges"),{
    staff_id,credential_id:credential.id,unit_id,action_code:policy.action_code,
    effective_from:after(0),effective_until:after(300),
  },"approved");

  const metadata = {code_system:"SYNTHETIC",code_version:"1",effective_from:day(new Date(since)),mapping:{}};
  async function priceFor(code,service_kind,service_code,price) {
    return reviewed("revenue/tariffs",await find("revenue/tariffs",code),{
      code,name:"DEMO S2 Tarif "+service_code,currency:"IDR",service_kind,service_code,price,effective_from:metadata.effective_from,
    });
  }
  const diagnostics = [];
  for (const {prefix,base,price} of cases) {
    const code = prefix+"_TEST";
    await reviewed("master/catalogs",await find("master/catalogs",code),{
      ...metadata,kind:"examination",code,name:"DEMO S2 Pemeriksaan "+base.kind,
    });
    const profileCode = prefix+"_PROFILE";
    const profile = await reviewed("diagnostics/profiles",single(profiles,p=>p.code===profileCode,profileCode),{
      code:profileCode,name:"DEMO S2 Profil "+base.kind,unit_id,kind:base.kind,examination_code:code,
      validation_action_code:base.validation_action_code,method:base.method,specimen_type:base.specimen_type,
      result_unit:base.result_unit,reference_range:base.reference_range,
    });
    const rate = await priceFor(prefix+"_TARIFF","examination",code,price);
    diagnostics.push({kind:base.kind,code,profile,rate});
  }
  const drug = await reviewed("pharmacy/formulary",await find("pharmacy/formulary","DEMO_S2_DRUG"),{
    ...metadata,code:"DEMO_S2_DRUG",name:"DEMO S2 Obat Simulasi",dosage_form:"SIMULASI",strength:"SIMULASI",
    base_unit:"UNIT",dispense_unit:"UNIT",conversion_factor:"1.000000",control_class:"regular",
  });
  const drugRate = await priceFor("DEMO_S2_DRUG_PRICE","drug",drug.code,"25000.0000");
  const item = await find("supply/items","DEMO_S2_DRUG_ITEM") || await post("supply/items",{
    ...key(),code:"DEMO_S2_DRUG_ITEM",name:"DEMO S2 Stok Simulasi",kind:"drug",drug_code:drug.code,serial_tracked:false,expiry_required:true,
  });
  check(item.active && item.created_by===admin.user.id && item.source_snapshot.id===drug.id &&
    item.version===1 && item.expiry_required && !item.serial_tracked,"item S2");
  const batch = await find("supply/batches","DEMO_S2_DRUG_BATCH") || await post("supply/batches",{
    ...key(),code:"DEMO_S2_DRUG_BATCH",item_id:item.id,serial_number:"",expires_on:day(new Date(after(360))),
    status:"released",reason:"Batch latihan rawat jalan S2",evidence_ref:"DEMO-S2-BATCH",
  });
  check(batch.created_by===admin.user.id && batch.item_id===item.id && batch.status==="released" &&
    batch.expires_on>today && batch.version===1,"batch S2");

  // Use a stable owner source and request ID. Never replenish a previously
  // used batch, even when its balance reaches zero or requests are replayed.
  const stock = {batch_id:batch.id,location_id:location.id};
  const source_key = "DEMO-S2-STOCK-"+batch.id;
  const movements = await list("supply/movements?batch_id="+batch.id);
  if (!movements.length) {
    await request("supply/receipts",admin,{
      ...stock,idempotency_key:batch.id,source_key,base_quantity:"100",kind:"receipt",
      evidence_ref:"DEMO-S2-STOCK",occurred_at:new Date(batch.created_at).toISOString(),reason:"Stok simulasi rawat jalan S2",
    });
  } else {
    check(movements.some(v=>v.kind==="receipt" && v.source_key===source_key && v.location_id===location.id &&
      v.delta==="100.0000" && v.created_by===admin.user.id),"bukti stok awal S2");
  }
  const {items} = await request("supply/balances?batch_id="+batch.id,admin);
  check(items.some(row=>row.location_id===location.id && !row.blocked && Number(row.available)>=1),"ketersediaan stok S2");
  return {preparerID:staff_id,diagnostics,drug,drugRate,stock};
}

if (process.argv[1]===fileURLToPath(import.meta.url)) {
  const api = localAPI();
  try {
    check(process.env.APP_ENV==="development" && process.env.LOCAL_DEMO_PASSWORD_ONLY==="true" &&
      (await api.request("auth/login-policy")).local_demo_password_only===true,"mode demo lokal");
    const file = new URL("../work/manual-test-credentials.txt",import.meta.url);
    const stat = await lstat(file);
    check(stat.isFile() && (stat.mode & 0o077)===0,"berkas privat akun demo");
    const {accounts} = JSON.parse(await readFile(file,"utf8"));
    const login = label => api.login(accounts.find(a=>a.email===email(label)));
    await seedExtendedDemo(api.request,await login("admin"),await login("reviewer"));
    console.log("Demo S2 siap. Gunakan DEMO_S2_LAB_TEST, DEMO_S2_RAD_TEST dan DEMO_S2_DRUG masing-masing satu unit.");
  } catch (err) {
    console.error(err.message);
    process.exitCode=1;
  } finally {
    await api.close();
  }
}
