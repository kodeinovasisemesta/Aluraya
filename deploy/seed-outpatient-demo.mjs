// Local add-on for the existing rawat jalan fixtures. Never reset a password, enrol
// MFA, post an entry, close a shift, or rewrite an existing Finance decision.
import { randomBytes, randomUUID } from "node:crypto";
import { readFile, writeFile, lstat } from "node:fs/promises";
import { fileURLToPath } from "node:url";
import { localAPI } from "./local-demo-api.mjs";

const roles = [
  ["loket", "pendaftaran", "Pendaftaran dan antrean"],
  ["admisi", "pendaftaran", "Admisi", ["scope.read","mpi.read","mpi.write","episodes.read","episodes.write","adt.read","adt.write"]],
  ["lab", "laboratorium", "Laboratorium"],
  ["radiologi", "radiologi", "Radiologi"],
  ["apoteker", "apoteker", "Farmasi"],
  ["casemix", "casemix", "Klaim"],
  ["invoice", "billing_invoice_officer", "Petugas invoice"],
  ["kasir", "billing_cashier", "Kasir tunai"],
  ["supervisor.kasir", "billing_shift_reviewer", "Pemeriksa shift"],
  ["finance.maker", "finance_maker", "Pembuat jurnal"],
  ["finance.reviewer", "finance_reviewer", "Pemeriksa jurnal"],
  ["finance.poster", "finance_poster", "Petugas pembukuan"],
  ["finance.viewer", "finance_viewer", "Peninjau Finance"],
  ["manajemen", "manajemen", "Manajemen"],
  ["rekammedis", "rekam_medis", "Rekam medis"],
  ["gudang", "gudang", "Gudang"],
];
const chart = [
  ["DEMO_PATIENT_AR", "Piutang pasien", "asset", "debit"],
  ["DEMO_PAYER_AR", "Piutang penjamin", "asset", "debit"],
  ["DEMO_UNBILLED", "Pendapatan layanan", "revenue", "credit"],
  ["DEMO_CASH_ACCOUNT", "Kas tunai", "asset", "debit"],
  ["DEMO_BANK", "Bank", "asset", "debit"],
  ["DEMO_DEPOSIT", "Deposit pasien", "liability", "credit"],
  ["DEMO_DISCOUNT", "Diskon", "expense", "debit"],
];
const assetAccounts = [
  ["DEMO_FA", "Aset tetap", "asset", "debit"],
  ["DEMO_FA_EQUITY", "Ekuitas saldo awal aset", "equity", "credit"],
  ["DEMO_FA_EXPENSE", "Beban penyusutan", "expense", "debit"],
  ["DEMO_FA_ACCUM", "Akumulasi penyusutan", "asset", "credit"],
];
const marker = "DEMO-RJ-LOKAL";
const path = file => fileURLToPath(new URL("../work/" + file, import.meta.url));
const emailFor = label => label + ".test@aluraya.local";
function check(ok, message) {
  if (!ok) throw new Error(message);
}

export function currentMonth(now) {
  const date = new Intl.DateTimeFormat("sv-SE", { timeZone: "Asia/Jakarta" }).format(now);
  const [year, month] = date.split("-").map(Number);
  const start = date.slice(0, 7) + "-01";
  return {code: "DEMO_RJ_" + start.slice(0,7).replace("-", ""), name: "DEMO Rawat jalan " + date.slice(0,7),
    start_date: start, end_date: new Date(Date.UTC(year,month,0)).toISOString().slice(0,10)};
}

async function credentials(users, file) {
  // The per-role seed can be safely resumed after a process interruption.
  const header = "Peran\tEmail\tKata sandi\tTugas";
  const lines = roles.map(([label, role, name]) => [role, emailFor(label), randomBytes(18).toString("base64url"), name].join("\t"));
  try {
    for (const [,email] of lines.map(row => row.split("\t"))) {
      if (users.some(u => u.email === email)) {
        await lstat(file).catch(() => { throw new Error("Akun demo sudah ada. Pulihkan daftar akses lokal sebelum melanjutkan."); });
        break;
      }
    }
    await writeFile(file, [header,...lines,""].join("\n"), {flag:"wx",mode:0o600});
  } catch (err) {
    if (err.code !== "EEXIST") throw err;
  }
  const stat = await lstat(file);
  check(stat.isFile() && (stat.mode & 0o077) === 0, "Periksa izin berkas akun lokal.");
  const [title,...rows] = (await readFile(file, "utf8")).trimEnd().split("\n");
  check(title === header && rows.length === roles.length, "Periksa daftar akun demo lokal.");
  const accounts = {};
  for (const [i,row] of rows.entries()) {
    const [role,email,password] = row.split("\t");
    const [label,code,name,permissions] = roles[i];
    check(role === code && email === emailFor(label) && password?.length >= 14, "Format akun demo tidak sesuai.");
    accounts[label] = {role,email,password,name:"DEMO " + name,permissions};
  }
  return accounts;
}

async function financeDefaults(request, maker, reviewer, withClosing) {
  const list = async path => (await request("finance/" + path + "?limit=100",maker)).items;
  const get = async path => (await request("finance/" + path, maker)).item;
  async function prepare(path, existing, input, status, singleton = false) {
    const post = async (route,who,body) => (await request("finance/" + route,who,body)).item;
    let doc = existing || await post(path,maker,input);
    const ref = singleton ? path : path + "/" + doc.id;
    if (existing && doc.status !== status) {
      // Never submit or approve a manually edited or returned document.
      check(doc.created_by === maker.user.id && !doc.reviewed_by &&
        Object.entries(input).every(([k,v]) => k === "request_key" || doc[k] === v),
        "Dokumen perlu diperiksa manual di " + path);
    }
    if (doc.status === "draft") doc = await post(ref + "/submit",maker,{version:doc.version});
    if (doc.status === "submitted" && doc.submitted_by === maker.user.id)
      doc = await post(ref + "/approve",reviewer,{version:doc.version});
    check(doc.status === status, "Status data demo perlu ditinjau di " + path);
    return doc;
  }
  const owner = await get("gl-owner");
  check(!owner || (owner.mode === "native" && owner.evidence_ref === marker), "Pemilik buku besar sudah ditetapkan di luar demo.");
  const accounts = await list("accounts");
  let cash;
  for (const [code, label, category, normal_balance] of (withClosing ? [...chart, ...assetAccounts] : chart)) {
    const doc = await prepare("accounts", accounts.find(a=>a.code===code), {code,name:"DEMO " + label,category,normal_balance},"active");
    check(doc.category === category && doc.normal_balance === normal_balance, "Periksa COA " + code);
    if (code === "DEMO_CASH_ACCOUNT") cash = doc;
  }
  const evidence = "Simulasi rawat jalan lokal";
  await prepare("gl-owner",owner,{mode:"native", reason:evidence, evidence_ref:marker},"approved",true);
  const period = currentMonth(new Date());
  const periods = await list("periods");
  const current = periods.find(p => p.status === "open" && p.start_date <= period.start_date && p.end_date >= period.end_date);
  if (!current) await prepare("periods",periods.find(p=>p.code===period.code),period,"open");
  if (withClosing) {
    // Never reopen a closed period or change a calendar that is already in use.
    const prior = currentMonth(new Date(Date.parse(period.start_date+"T00:00:00+07:00")-86400000));
    const overlap = periods.find(p => ["closed","open"].includes(p.status) &&
      p.start_date <= prior.end_date && p.end_date >= prior.start_date);
    if (!overlap) {
      const input = {...prior, code:prior.code.replace("RJ","BUKU"), name:"DEMO Pembukuan " + prior.start_date.slice(0,7)};
      await prepare("periods",periods.find(p=>p.code===input.code),input,"open");
      console.log("Periode latihan siap.",input.code);
    } else console.log("Kalender sebelumnya dipertahankan.",overlap.code,overlap.status);
  }
  const code = "DEMO_KAS_RJ";
  const fund = await prepare("cash-bank-accounts",(await list("cash-bank-accounts")).find(a=>a.code===code), {
    code, name:"DEMO Kas Rawat Jalan",kind:"cash",coa_account_id:cash.id,opening_amount:"0.0000",
    opening_date:period.start_date,opening_evidence:evidence,request_key:randomUUID()
  },"active");
  check(fund.kind === "cash" && fund.coa_account_id === cash.id && fund.opening_evidence === evidence, "Periksa sumber kas simulasi.");
  const cutoff = "cash-bank-accounts/" + fund.id + "/cutoff";
  await prepare(cutoff,await get(cutoff),{
    cutoff_at:fund.opening_date + "T00:00:00+07:00",evidence_ref:marker,request_key:randomUUID()
  },"approved",true);
}

export async function prepareOutpatientDemo(api, adminCredentials, file = path("akun-sprint1-lokal.tsv"), withClosing = false) {
  const {login,request} = api;
  check((await request("auth/login-policy")).local_demo_password_only === true, "Mode demo lokal belum aktif.");
  check(adminCredentials?.email === emailFor("admin"),"Admin demo rawat jalan tidak ditemukan.");
  const admin = await login(adminCredentials);
  const {unit_id, facility_id} = admin.user;
  const {users} = await request("admin/users",admin);
  check(admin.user.role === "admin" && users.length < 200 && users.every(u => u.email.endsWith("@aluraya.local")) &&
    ["dokter","perawat","reviewer"].every(label => users.some(u => u.active && u.email===emailFor(label) && u.unit_id===unit_id)),
    "Diperlukan fasilitas khusus demo rawat jalan.");
  const active = async route => (await request("finance/" + route + "?limit=100",admin)).items.filter(v=>v.status==="active");
  const [ar] = await active("mappings");
  const [cash] = await active("cash-mappings");
  const codes = [ar?.patient_ar_account,ar?.payer_ar_account,ar?.unbilled_revenue_account,cash?.cash_account,cash?.bank_account,cash?.deposit_liability_account,cash?.discount_account];
  check(ar?.code==="DEMO_AR" && cash?.code==="DEMO_CASH" && chart.every(([code],i)=>codes[i]===code), "Periksa mapping paket demo awal.");
  const accounts = await credentials(users, file);
  for (const data of Object.values(accounts)) {
    const user = users.find(u => u.email === data.email);
    if (!user) await request("admin/users",admin,{...data,facility_id,unit_id});
    else check(user.role === data.role && user.active && user.unit_id===unit_id && user.name === data.name, "Periksa akun demo " + data.email);
  }
  console.log("16 akun pendamping aktif.");
  for (const n of ["01","02","03"]) {
    const identifier = { system:"local_demo",value:"DEMO-RJ-HARIAN-" + n };
    const name = "DEMO Pasien Harian " + n;
    const rows = (await request("mpi/patients/search",admin,{identifier})).items;
    if (!rows.length) await request("mpi/patients",admin,{
      name, sex:"unknown", birth_date:"1990-01-" + n, identity_status:"unverified",identity_kind:"known",
      verification_source:"patient_statement",evidence_note:"Data sintetis untuk demo rawat jalan",identifiers:[identifier],
    });
    else check(rows.length===1 && rows[0].name===name,"Identitas pasien demo perlu diperiksa.");
  }
  console.log("Pasien simulasi siap.");
  const maker = await login(accounts["finance.maker"]);
  const reviewer = await login(accounts["finance.reviewer"]);
  await financeDefaults(request,maker,reviewer,withClosing);
  console.log("COA, periode, buku besar dan kas simulasi siap.");
  const cashier = await login(accounts.kasir);
  const shifts = await request("revenue/billing/shifts?mine=true&status=open",cashier);
  if (!shifts.items.length) await request("revenue/billing/cashier/shifts",cashier,{
    opening_cash:"0",reason:"Pembukaan shift kasir simulasi",evidence_ref:marker,idempotency_key:randomUUID()
  });
  console.log("Shift kasir tersedia.");
  return { admin, accounts, maker, reviewer, cashier };
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const api = localAPI();
  try {
    check(process.env.APP_ENV==="development" && process.env.LOCAL_DEMO_PASSWORD_ONLY==="true", "Gunakan make demo-outpatient di lingkungan demo lokal.");
    const {accounts} = JSON.parse(await readFile(path("manual-test-credentials.txt"),"utf8"));
    await prepareOutpatientDemo(api,accounts.find(a=>a.email===emailFor("admin")),undefined,process.argv.includes("--finance"));
    console.log("Daftar akun privat di work/akun-sprint1-lokal.tsv. Buka Loket hari ini sebagai admin demo.");
  } catch (err) {
    console.error(err.message);
    process.exitCode=1;
  } finally {
    await api.close();
  }
}
