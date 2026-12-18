import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { once } from "node:events";
import { cp, mkdir } from "node:fs/promises";
import { setTimeout as delay } from "node:timers/promises";
import path from "node:path";

// Only called by the isolated, fully synthetic journey test.
export async function verifyBrowser({dir,port,webPort,adminCred,complete,withClosing,exercise,auditRoles}) {
  assert.ok(process.env.PLAYWRIGHT_MODULE_URL?.startsWith("file://"),"Supply the local Playwright module URL");
  const {chromium} = await import(process.env.PLAYWRIGHT_MODULE_URL);
  const web = path.join(dir,"standalone/apps/web");
  await cp("apps/web/.next/standalone",path.join(dir,"standalone"),{recursive:true,verbatimSymlinks:true});
  await cp("apps/web/.next/static",path.join(web,".next/static"),{recursive:true});
  const browser = await chromium.launch({headless:true});
  const root = "http://127.0.0.1:" + webPort;
  const server = spawn(process.execPath,[path.join(web,"server.js")],{
    cwd:web,env:{HOSTNAME:"127.0.0.1",PORT:String(webPort),PATH:process.env.PATH,HOME:process.env.HOME,NODE_ENV:"production",
      INTERNAL_API_URL:"http://127.0.0.1:" + port,NEXT_TELEMETRY_DISABLED:"1"},stdio:["ignore","ignore","inherit"],
  });
  try {
    for (let n=0;n<100;n++) {
      assert.equal(server.exitCode,null,"Test web server exited");
      if (await fetch(root+"/health").then(r=>r.ok).catch(()=>false)) break;
      await delay(100);
    }
    if (auditRoles) return await auditRoles(browser,root);
    await mkdir("work",{recursive:true});
    // Open each form before its transaction using a separate authenticated
    // context for the disposable professional who will actually confirm it.
    const {eid,finish} = await exercise(async (kind,session,id,expectedID) => {
      const ctx=await browser.newContext({locale:"id-ID",timezoneId:"Asia/Jakarta",viewport:{width:1440,height:1040}});
      try {
        await ctx.addCookies([{name:"aluraya_session",value:session.cookie.split("=")[1],url:root,httpOnly:true}]);
        const form=await ctx.newPage();
        form.setDefaultTimeout(9000);
        const click=name=>form.getByRole("button",{name,exact:true}).click();
        const path=kind==="procedure" ? "/emr/encounters/" : kind==="drug" ? "/dispensing/cases/" : "/diagnostics/cases/";
        if (kind==="drug") {
          await form.goto(root+"/dispensing?tab=cases");
          await form.getByText("Kasus pelayanan farmasi",{exact:true}).waitFor();
        }
        await form.goto(root+path+id,{waitUntil:"networkidle"});
        if(kind==="procedure") {
          await form.getByRole("tab",{name:"Order",exact:true}).click();
          await click("Rincian order");
          await click("Catat tindakan terlaksana");
        } else if(kind==="drug") {
          await click("Persiapan & serah obat");
          await click("Catat serah obat aktual");
        } else {
          await click("Hasil & rilis");
          await click("Tinjau dan rilis klinis");
        }
        await form.getByText(/dipilih otomatis/i).first().waitFor();
        assert.equal(await form.locator('select[name^="tariff_"]').inputValue(),expectedID,kind);
        console.log("PASS web tariff selected for "+kind);
      } finally {
        await ctx.close();
      }
    }, async (doctor,eid) => {
      const ctx=await browser.newContext({locale:"id-ID",timezoneId:"Asia/Jakarta"});
      try {
        await ctx.addCookies([{name:"aluraya_session",value:doctor.cookie.split("=")[1],url:root,httpOnly:true}]);
        const results=await ctx.newPage();
        results.setDefaultTimeout(9000);
        await results.goto(root+"/workspace");
        await results.locator('[data-task-key="lab_result"]').click();
        await results.getByText("Hasil penunjang yang telah dirilis",{exact:true}).waitFor();
        assert.equal(results.url(),root+"/emr/encounters/"+eid+"?tab=diagnostics");
        for (const label of [/^Laboratorium · /,/^Radiologi · /]) await results.getByText(label).first().waitFor();
        console.log("PASS doctor notification opens both released results in the correct encounter");
      } finally {
        await ctx.close();
      }
    });
    const page = await browser.newPage({locale:"id-ID",timezoneId:"Asia/Jakarta",reducedMotion:"reduce",viewport:{width:1440,height:1040}});
    const errors = [];
    page.on("pageerror",err=>errors.push(err.name));
    page.setDefaultTimeout(12000);
    const button = name => page.getByRole("button",{name,exact:true});
    const capture = async (selector,file) => {
      const panel = page.locator(selector);
      // A desktop-to-phone resize animates the sidebar margin. Check the final layout.
      await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(() => resolve()))));
      assert.ok(await panel.evaluate(node => node.scrollWidth <= node.clientWidth+1),file + " horizontal overflow");
      // Include the entire timeline without the sticky navigation covering its first rows.
      const viewport = page.viewportSize();
      const height = Math.ceil((await panel.boundingBox()).height) + 340;
      await page.setViewportSize({...viewport,height:Math.max(viewport.height,height)});
      await panel.evaluate(node => node.scrollIntoView({block:"center",behavior:"instant"}));
      await panel.screenshot({path:"work/"+file+".png",animations:"disabled"});
      await page.setViewportSize(viewport);
    };
    await page.goto(root+"/login",{waitUntil:"networkidle"});
    await page.getByLabel("Email staf",{exact:true}).fill(adminCred.email);
    await page.getByLabel("Kata sandi",{exact:true}).fill(adminCred.password);
    await button("Masuk ke Aluraya").click();
    await page.waitForURL(root+"/workspace");
    const staffTasks = 'section[aria-labelledby="tugas-aktif"]';
    const group = key => page.locator(staffTasks+' [data-task-key="'+key+'"]');
    await group("unbilled").waitFor();
    await group("journal_prepare").waitFor();
    if (complete) {
      await capture(staffTasks,"sprint2-dashboard");
      await page.setViewportSize({width:390,height:840});
      await button("Notifikasi antarunit").click();
      const panel = page.getByRole("dialog",{name:"Notifikasi antarunit"});
      await panel.locator('[data-task-key="journal_prepare"]').waitFor();
      await page.waitForFunction(()=>document.querySelector('[role="dialog"]')?.getBoundingClientRect().width>300);
      await panel.screenshot({path:"work/sprint2-notifications.png",animations:"disabled"});
      const rect = await panel.boundingBox();
      assert.ok(rect.x>=0 && rect.x+rect.width<=391,"Mobile popover cannot overflow");
      await panel.locator('[data-task-key="journal_prepare"]').click();
      await page.getByText("Rekonsiliasi sumber dan jurnal",{exact:true}).waitFor();
      assert.equal(await page.getByLabel("Status jurnal",{exact:true}).inputValue(),"none");
      await page.setViewportSize({width:1440,height:1040});
      await page.goto(root+"/workspace");
      await group("unbilled").click();
      await page.getByText("Pilih pasien dan sumber biaya aktual",{exact:true}).waitFor();
    }
    await finish(withClosing ? async ({author, checker, previous}) => {
      for (const actor of [author,checker]) {
        const ctx=await browser.newContext({locale:"id-ID",timezoneId:"Asia/Jakarta"});
        try {
          await ctx.addCookies([{name:"aluraya_session",value:actor.cookie.split("=")[1],url:root,httpOnly:true}]);
          const finance=await ctx.newPage();
          finance.setDefaultTimeout(10000);
          const click=name=>finance.getByRole("button",{name,exact:true}).click();
          if (actor===author) {
            await finance.goto(root+"/revenue/accounting?tab=fixed-assets");
            await click("Tambah aset awal");
            for (const [key,value] of Object.entries({life_months:"12",cost:"1200000",residual:"120000"})) {
              await finance.locator('input[name="'+key+'"]').fill(value);
            }
            await finance.getByText(/Penyusutan garis lurus bulan pertama.*90[.]000/).first().waitFor();
            for (const [label,code] of [["aset tetap","DEMO_FA"],["ekuitas saldo awal","DEMO_FA_EQUITY"],
              ["beban penyusutan","DEMO_FA_EXPENSE"],["akumulasi penyusutan","DEMO_FA_ACCUM"]]) {
              await click("Pilih "+label);
              await click("Pilih "+code);
            }
            await finance.goto(root+"/revenue/accounting?tab=book-closing");
          } else {
            await finance.goto(root+"/workspace");
            await finance.locator('[data-task-key="book_review"]').click();
          }
          await finance.getByLabel("Periode pembukuan",{exact:true}).selectOption(previous.id);
          const decision=actor===author ? "Ajukan penutupan" : "Tutup periode";
          await click(decision);
          const form=finance.locator("form").filter({has:finance.locator('textarea[name="reason"]')});
          await form.locator("textarea").fill("Bukti sintetis pemeriksaan periode");
          await form.locator('input[type="checkbox"]').check();
          await click(decision);
          await finance.getByText(actor===author ? "Permintaan menunggu pemeriksa lain." : "Periode ditutup.",{exact:true}).waitFor();
        } finally {
          await ctx.close();
        }
      }
      console.log("PASS web: asset preview and COA, closing requested and approved from two separate verified sessions");
    } : undefined);
    await page.goto(root+"/workspace");
    if (withClosing) {
      await group("depreciation_due").click();
      await page.getByText("Aset tetap dan penyusutan",{exact:true}).waitFor();
      assert.equal(await page.locator('select[name="filter"]').inputValue(),"due");
      await page.getByText(/DEMO_ALAT/).first().waitFor();
      await button("Tutup buku").click();
      const period=page.getByLabel("Periode pembukuan",{exact:true});
      await period.selectOption({label:await period.locator("option").filter({hasText:"DEMO_BUKU_"}).innerText()});
      await page.getByText("Pemeriksaan pembukaan kembali selesai tanpa kendala.",{exact:true}).waitFor();
      await page.screenshot({path:"work/sprint3-tutup-buku.png",animations:"disabled",fullPage:true});
      await button("Arus kas").click();
      const cash=page.getByLabel("Periode akuntansi",{exact:true});
      await cash.selectOption({label:await cash.locator("option").filter({hasText:"DEMO_RJ_"}).innerText()});
      await page.getByRole("table",{name:"Dokumen arus kas"}).waitFor();
      await page.screenshot({path:"work/sprint3-arus-kas.png",animations:"disabled",fullPage:true});
      await page.setViewportSize({width:390,height:840});
      await button("Umur utang").click();
      await page.getByText("Tidak ada sisa utang untuk tanggal dan pemasok ini.",{exact:true}).waitFor();
      assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=391));
      await page.setViewportSize({width:1440,height:1040});
      console.log("PASS web: task to due assets, closed report, cash flow and 390px supplier aging");
    } else await page.getByText("Belum ada tugas aktif untuk peran Anda.",{exact:true}).waitFor();
    assert.equal(await group("unbilled").count(),0);
    await page.goto(root+"/frontdesk",{waitUntil:"networkidle"});
    await button("Siapkan Demo Hari Ini").click();
    await button("Daftarkan pasien demo").waitFor();
    if(complete) {
      await page.getByText("Latihan empat layanan · Rp350.000",{exact:true}).click();
      await page.getByText("DEMO_S2_DRUG",{exact:true}).waitFor();
    }
    await capture('section[aria-labelledby="demo-harian"]',complete?"sprint2-demo":"journey-demo");
    await page.setViewportSize({width:390,height:840});
    await capture('section[aria-labelledby="demo-harian"]',complete?"sprint2-demo-mobile":"journey-demo-mobile");
    await button("Daftarkan pasien demo").click();
    assert.ok((await page.locator('input[name="identity_lookup"]').inputValue()).length>0);
    await button("Cari pasien").click();
    await button("Pilih pasien").click();
    await button("Lanjut ke penjamin").click();
    await page.goto(root+"/frontdesk/encounters/"+eid,{waitUntil:"networkidle"});
    const journalCount=complete ? 5 : 2;
    await page.getByText(journalCount+" dari "+journalCount+" dibukukan",{exact:true}).waitFor();
    const section = 'section[aria-labelledby="judul-perjalanan"]';
    await capture(section,complete?"sprint2-posted-mobile":"journey-posted-mobile");
    await page.setViewportSize({width:1440,height:1040});
    await capture(section,complete?"sprint2-posted":"journey-posted");
    const journey = page.locator(section);
    const receipt = journey.getByRole("link",{name:/Kuitansi/});
    const doc = await page.request.get(root + await receipt.getAttribute("href"));
    assert.ok(doc.ok());
    assert.ok((await doc.text()).includes((await receipt.innerText()).replace("Kuitansi ","").trim()));
    const journals = await journey.getByRole("link",{name:"Buka jurnal"}).evaluateAll(
      links=>links.map(link => link.href));
    assert.equal(new Set(journals).size,journalCount);
    await journey.getByRole("link",{name:"Buka invoice",exact:true}).click();
    const back = page.getByRole("link",{name:"Kembali ke ringkasan kunjungan"});
    await back.waitFor();
    assert.equal(await back.getAttribute("href"),"/frontdesk/encounters/"+eid);
    for (const journal of journals) {
      await page.goto(journal);
      await button("Buka entri buku besar").click();
      await page.getByText("Rincian catatan buku besar",{exact:true}).waitFor();
    }
    assert.deepEqual(errors,[]);
    console.log("PASS web: demo, prefilled registration, 390px layout, receipt, invoice return link and all ledger entries");
  } finally {
    await browser.close();
    if (server.exitCode===null && !server.signalCode) {
      const closed=once(server,"exit");
      server.kill("SIGTERM");
      await closed;
    }
  }
}
