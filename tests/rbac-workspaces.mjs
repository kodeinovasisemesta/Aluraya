import assert from "node:assert/strict";

// Exercise the assigned profiles via the UI, independently of the sidebar definition.
// Only the disposable journey supplies a request function and creates synthetic records.
const duties = {
  admin: ["/access", "identity.users.write"],
  reviewer: ["/governance", "governance.review"],
  dokter: ["/emr", "emr.order"],
  perawat: ["/care", "care.write"],
  viewer: ["/workspace", "scope.read"],
  "apoteker.verifikasi": ["/dispensing", "pharmacy.dispensing.review"],
  loket: ["/frontdesk", "frontdesk.write"],
  admisi: ["/acute", "episodes.write"],
  lab: ["/diagnostics?kind=lab", "lab.write"],
  radiologi: ["/diagnostics?kind=radiology", "radiology.write"],
  apoteker: ["/dispensing", "pharmacy.dispensing.write"],
  casemix: ["/claims", "claims.write"],
  invoice: ["/billing", "billing.invoice.write"],
  kasir: ["/billing", "billing.cashier.write"],
  "supervisor.kasir": ["/billing", "billing.shift.review"],
  "finance.maker": ["/revenue/accounting", "finance.write"],
  "finance.reviewer": ["/revenue/accounting", "finance.review"],
  "finance.poster": ["/revenue/accounting", "finance.post"],
  "finance.viewer": ["/revenue/accounting", "finance.read"],
  manajemen: ["/files", "files.read"],
  rekammedis: ["/patients", "mpi.merge"],
  gudang: ["/supply", "supply.write"],
};

const menus = {
  "/patients": "mpi.read", "/frontdesk": "frontdesk.read", "/acute": "episodes.read", "/beds": "adt.read",
  "/emr": "emr.read", "/care": "care.read", "/diagnostics?kind=lab": "lab.read diagnostics.read",
  "/diagnostics?kind=radiology": "radiology.read diagnostics.read", "/dispensing": "pharmacy.dispensing.read",
  "/supply": "supply.read", "/billing": "billing.read", "/claims": "claims.read", "/revenue": "revenue.read",
  "/revenue/accounting": "finance.read", "/revenue/cash-bank": "finance.read",
  "/people/attendance": "people.attendance.read", "/people/payroll": "people.payroll.read",
  "/quality": "quality.read quality.report", "/governance": "governance.read", "/masters": "master.write",
  "/people": "people.read clinical.privilege.check", "/access": "identity.users.read", "/audit": "audit.read",
  "/files": "files.read", "/outbox": "integrations.read", "/pilot": "pilot.read", "/modules": "identity.users.read",
};

// These privileges must stay separate even if a future seed grants too much.
// Calls are limited to the disposable database. A missing resource (404) or
// invalid body (400) would not prove the API checked authorization first.
const sampleID = "00000000-0000-4000-8000-000000000001";
const deniedActions = [
  ["mpi.read", "mpi/patients/search", ["viewer"]],
  ["mpi.write", "mpi/patients", ["viewer","kasir"]],
  ["mpi.merge", "mpi/merges", ["loket","admisi"]],
  ["mpi.review", `mpi/corrections/${sampleID}/approve`, ["loket","admisi"]],
  ["frontdesk.write", "frontdesk/bookings", ["admisi","manajemen"]],
  ["identity.users.write", "admin/users", ["loket","manajemen","gudang"]],
  ["billing.invoice.write", "revenue/billing/invoice-operations", ["kasir","supervisor.kasir"]],
  ["billing.cashier.write", "revenue/billing/cashier/payments", ["invoice","supervisor.kasir"]],
  ["billing.shift.review", `revenue/billing/cashier/shifts/${sampleID}/approve-close`, ["kasir","invoice"]],
  ["finance.write", "finance/journals", ["finance.reviewer","finance.poster","finance.viewer"]],
  ["finance.review", `finance/journals/${sampleID}/approve`, ["finance.maker","finance.poster","finance.viewer"]],
  ["finance.post", `finance/journals/${sampleID}/post`, ["finance.maker","finance.reviewer","finance.viewer"]],
];

const recentRoute="mpi/patients/recent";

async function checkRecentPatients({page,button,open,request,session}) {
  const newest=[];
  for(let index=0;index<11;index++) {
    const {patient}=await request("mpi/patients",session,{
      name:`Pasien Simulasi Daftar ${String(index).padStart(2,"0")}`,sex:"unknown",
      identity_status:"unverified",identity_kind:"known",verification_source:"patient_statement",
    });
    newest.unshift(patient);
  }
  const heading=page.getByText("Pasien terbaru",{exact:true});
  const query=page.locator('main input[name="query"]');
  // Links remain stable when the privacy toggle masks displayed names.
  async function checkRows(ids) {
    await page.locator(`main tbody a[href="/patients/${ids[0]}"]`).waitFor();
    const links=page.locator('main tbody a[href^="/patients/"]');
    assert.deepEqual(await links.evaluateAll(nodes=>nodes.map(n=>n.pathname)),ids.map(id=>"/patients/"+id));
  }
  async function recent(offset,action) {
    const [response]=await Promise.all([page.waitForResponse(r=>{
      const url=new URL(r.url());
      return r.request().method()==="GET" && url.pathname==="/api/backend/"+recentRoute
        && url.searchParams.get("limit")==="10" && url.searchParams.get("offset")===String(offset);
    }),action()]);
    assert.ok(response.ok());
    const data=await response.json();
    assert.equal(data.limit,10);
    assert.equal(data.offset,offset);
    const ids=data.items.map(item=>item.id);
    const expected=newest.slice(offset,offset+10).map(patient=>patient.id);
    assert.deepEqual(ids.slice(0,expected.length),expected);
    assert.ok(ids.length<=10);
    if(!offset) assert.equal(data.has_more,true);
    await heading.waitFor();
    await checkRows(ids);
    assert.equal(await button("Sebelumnya").isDisabled(),offset===0);
    assert.equal(await button("Berikutnya").isEnabled(),data.has_more);
  }
  await recent(0,()=>open("/patients"));
  await recent(10,()=>button("Berikutnya").click());
  await recent(0,()=>button("Sebelumnya").click());
  await recent(10,()=>button("Berikutnya").click());
  await recent(0,()=>button("Cari pasien").click());
  const target=newest.at(-1);
  await query.fill(target.name);
  await button("Cari pasien").click();
  await checkRows([target.id]);
  assert.ok(!await heading.isVisible());
  await recent(0,()=>query.clear());
  for (let i=0;i<2;i++) {
    await query.fill(target.name);
    await recent(0,()=>button("Hapus filter").click());
    assert.equal(await query.inputValue(),"");
  }
}

async function checkPatientValidation(page,button) {
  const field=name=>page.locator(`main input[name="${name}"]`);
  const precheck=()=>button("Periksa kandidat duplikat").click();
  async function invalid(name,expected) {
    await precheck();
    await page.waitForFunction(key=>document.activeElement?.getAttribute("name")===key,name);
    const input=field(name);
    assert.equal(await input.getAttribute("aria-invalid"),"true",name);
    await input.locator("..").locator('[data-part="error-text"]').filter({hasText:expected}).waitFor();
    await page.locator('[role="alert"]').filter({hasText:expected}).waitFor();
  }
  // Block any accidental create. The response monitor treats this as a failure.
  const create="**/api/backend/mpi/patients";
  await page.route(create,route=>route.fulfill({status:405}));
  await button("Buat identitas pasien baru").click();
  await field("phone").fill("12");
  await invalid("name",/nama pasien/i);
  assert.equal(await field("phone").getAttribute("aria-invalid"),"true");
  await field("name").fill("Pasien Simulasi Validasi");
  await invalid("phone",/telepon pasien.*5 digit/i);
  await field("phone").fill("081200000000");
  await button("Tambah hubungan").click();
  const row=`related.${await field("related_rows").inputValue()}.`;
  const start="2024-01-01T08:00";
  for(const [key,value] of Object.entries({name:"Wali Simulasi",relationship:"Wali",evidence_type:"Surat",evidence_reference:"UJI-01",valid_from:start,valid_until:start})) {
    await field(row+key).fill(value);
  }
  await invalid(row+"valid_until",/berlaku sampai.*setelah waktu mulai/i);
  await field(row+"valid_until").fill("2025-01-01T08:00");

  await page.route("**/api/backend/mpi/patients/matches",route=>route.fulfill({
    status:422,headers:{"x-aluraya-test":"invalid-birth-date"},
    json:{error:{code:"INVALID_MPI_DATA",field:"birth_date",message:"Periksa tanggal lahir simulasi."}},
  }),{times:1});
  await invalid("birth_date",/tanggal lahir/i);
  await field("birth_date").fill("1990-01-01");
  await precheck();
  await button("Konfirmasi pendaftaran pasien baru").waitFor();
  assert.equal(await page.locator('main input[aria-invalid="true"]').count(),0);
  await button("Konfirmasi pendaftaran pasien baru").click();
  await page.locator('main input[name="review_confirmed"][aria-invalid="true"]:focus').waitFor();
  await page.reload({waitUntil:"networkidle"});
  await page.unroute(create);
}

export async function checkWorkspaces({browser,root,sessions,mrn,request}) {
  assert.match(root, /^http:\/\/(127\.0\.0\.1|localhost):\d+$/);
  assert.deepEqual(Object.keys(sessions).sort(),Object.keys(duties).sort());
  const failures=[];
  let pages=0;
  async function run(label) {
    const session=sessions[label];
    const can=permission=>session.permissions.includes(permission);
    const [home,grant]=duties[label];
    assert.equal(session.user.email,label+".test@aluraya.local");
    assert.ok(can(grant),label+" lacks "+grant);
    assert.equal(session.mfa_setup_required,false);
    const ctx=await browser.newContext({locale:"id-ID",timezoneId:"Asia/Jakarta",viewport:{width:1440,height:1000}});
    let current=home;
    try {
      await ctx.addCookies([{name:"aluraya_session",value:session.cookie.split("=")[1],url:root,httpOnly:true}]);
      const page=await ctx.newPage();
      page.setDefaultTimeout(9000);
      const button=name=>page.getByRole("button",{name,exact:true});
      const open=async route=>{
        current=route;
        await page.goto(root+route,{waitUntil:"networkidle"});
        await page.locator("main").waitFor();
        pages++;
      };
      page.on("pageerror",error=>failures.push([label,current,error.name]));
      page.on("response",r=>{
        if(r.status()===422 && r.headers()["x-aluraya-test"]==="invalid-birth-date") return;
        if(r.status()>=400) failures.push([label,current,r.status(),new URL(r.url()).pathname.replace(/[a-f\d-]{32,}/gi,"id")]);
      });
      await open(home);
      const links=await page.locator("aside nav a").evaluateAll(els=>els.map(el=>el.getAttribute("href")));
      const expected=["/workspace","/security",...Object.keys(menus).filter(url=>menus[url].split(" ").some(can))];
      assert.deepEqual([...links].sort(),expected.sort(),label+" sidebar");
      assert.ok(links.includes(home));
      if(request) {
        await assert.rejects(request("people/payroll-runs",session),{status:403});
        if(label==="viewer") await assert.rejects(request(recentRoute+"?limit=10&offset=0",session),{status:403});
        for(const [permission,route,actors] of deniedActions) {
          if (!actors.includes(label)) continue;
          assert.ok(!can(permission),label+" should not have "+permission);
          await assert.rejects(request(route,session,{}),{status:403},label+" "+permission);
        }
      }
      for(const link of [home,...links.filter(x=>x!==home)]) {
        if(request && label==="loket" && link==="/patients") await checkRecentPatients({page,button,open,request,session});
        else if(link!==home) await open(link);
        if(link==="/patients") {
          assert.equal(await button("Pasien baru").isVisible(),can("mpi.write"));
          assert.ok(await button("Cari pasien").isVisible());
          assert.equal(await page.locator('main a[href="/patients/reviews"]').isVisible(),["mpi.review","mpi.merge","mpi.recover"].some(can));
        }
        if(link==="/frontdesk") {
          const canRegister=can("frontdesk.write")&&can("mpi.read");
          assert.equal(await page.locator('main a[href="/frontdesk/daftar"]').isVisible(),canRegister);
          assert.equal(await button("Siapkan Demo Hari Ini").isVisible(),label==="admin");
          await open("/frontdesk/bookings");
          assert.equal(await button("Booking / pendaftaran datang langsung").isVisible(),canRegister);
          await open("/frontdesk/schedules");
          assert.equal(await button("Buat jadwal").isVisible(),["frontdesk.schedule.write","master.read","people.read","catalog.read"].every(can));
          assert.equal(await button("Catat ketidaktersediaan").isVisible(),can("frontdesk.schedule.write")&&can("people.read"));
        }
        if(link==="/billing") {
          assert.equal(await button("Sumber & paket").isVisible(),can("billing.invoice.write")||can("billing.write"));
          assert.equal(await button("Tindakan tertunda").isVisible(),can("billing.procedure.charge"));
        }
        if(link==="/files") assert.equal(await page.locator('main input[type="file"]').count(),Number(can("files.write")));
        if(link==="/quality") {
          assert.equal(await button("Tambah").isVisible(),can("quality.report"));
          assert.equal(await page.locator("main table").count(),Number(can("quality.read")));
        }
      }
      if(label==="loket") {
        await open("/frontdesk/daftar");
        assert.ok(await button("Buat identitas pasien baru").isVisible());
        if(request) await checkPatientValidation(page,button);
        await page.locator('input[name="identity_lookup"]').fill(mrn);
        await button("Cari pasien").click();
        await button("Pilih pasien").click();
        await page.locator("#reg-schedule").waitFor();
        if(request) {
          await page.locator("#reg-schedule").selectOption({index:1});
          await button("Lanjut ke penjamin").click();
          await button("Periksa pendaftaran").click();
          await button("Simpan booking dan lanjut ke check-in").waitFor();
          await assert.rejects(request("quality/cases",session),{status:403});
          await open("/quality");
          await button("Tambah").click();
          await page.locator('select[name="type"]').selectOption("incident");
          await page.locator('select[name="unit_id"]').selectOption(session.user.unit_id);
          await page.locator('[name="title"]').fill("Laporan uji sintetis");
          await page.locator('main [name="description"]').fill("Pengujian akses pelapor tanpa hak melihat daftar.");
          await page.locator('[name="occurred_at"]').fill("2024-01-01T07:00");
          await button("Simpan").click();
          await page.getByText("Laporan terkirim ke tim mutu.",{exact:true}).waitFor();
          assert.equal(await page.locator("main table").count(),0);
        }
      }
      if (label==="admisi" || label==="manajemen") {
        await open("/frontdesk/daftar");
        assert.ok(await page.getByText(/Akses Frontdesk belum diberikan/).isVisible());
        assert.equal(await button("Cari pasien").count(),0);
      }
      if (label==="viewer") {
        await open("/patients");
        assert.ok(await page.getByText(/Akses MPI belum diberikan/).isVisible());
        assert.equal(await button("Cari pasien").count(),0);
      }
      console.log("CHECK",label,session.user.role,links.length,"menus");
    } catch(err) {
      failures.push([label,current,err.name,err.message.split("\n").slice(0,3).join(" ").slice(0,144)]);
    } finally { await ctx.close(); }
  }
  const queue=Object.keys(duties);
  await Promise.all(Array.from({length:4},async()=>{while(queue.length) await run(queue.shift());}));
  console.log("Checked",pages,"page visits and",Object.keys(duties).length*Object.keys(menus).length,"menu decisions");
  if(failures.length) {
    for(const row of failures) console.error("REVIEW",...row);
    throw Error(failures.length+" workspace checks need review");
  }
  console.log("PASS 22 role workspaces, permissions, MPI and restricted actions");
}
