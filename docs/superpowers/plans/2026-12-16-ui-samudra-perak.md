# UI Aluraya "Samudra dan perak" Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Mengganti tampilan staf Aluraya ke palet "Samudra dan perak", membangun shell baru, dan merombak lima halaman inti.

**Architecture:** Palet menjadi token Chakra di `src/theme/`. Warna hex hijau yang tertulis langsung dipetakan ke palet baru oleh skrip sekali jalan. Tes mencegah warna lama muncul lagi. Komponen bersama baru di `src/components/platform/` dipakai lima halaman inti. Logika murni (masking nama, usia, label hitungan, ringkasan triase) dipisah ke modul `.ts` yang diuji dengan `node --test`.

**Tech Stack:** Next.js 16 (App Router), Chakra UI 3.38, lucide-react, TypeScript; tes `node --test` atas file `.ts`.

**Spec:** `docs/superpowers/specs/2026-12-16-ui-samudra-perak-design.md`

## Global Constraints

- Semua teks UI dalam bahasa Indonesia, sentence case.
- Palet: sidebar `#0A2E44`, utama `#0077A8`, utama tegas `#005A80`, aksen `#0BB8E6` (tidak untuk teks di atas putih), tint `#E6F4FA`, perak `#A7ADB3`, latar `#F3F6F8`, kartu `#FFFFFF` dengan garis `#E1E7EC`, teks `#0F2537`, teks sekunder `#5B6B7A`, sukses `#15803D`/`#E8F5EC`, peringatan `#B45309`/`#FEF3E2`, bahaya `#B42318`/`#FEF3F2`.
- Warna triase di `features/episodes/board.tsx` (`triageStyle`) tidak diubah.
- Huruf Plus Jakarta Sans lewat `next/font/google`, fallback `'Segoe UI', sans-serif`.
- Tidak mengubah API, backend, izin, atau alur bisnis. Tidak ada angka atau grafik tanpa sumber API.
- Next.js 16: baca `node_modules/next/dist/docs/` untuk `next/font` dan App Router sebelum menulis kode (`apps/web/AGENTS.md`).
- Setiap task diakhiri dengan `npm run typecheck`, `npm run lint`, dan `npm test` di `apps/web` yang lolos, lalu commit.

## Review Focus

1. Daftar lebih dari 100 item (batas API): kartu statistik harus menampilkan "100+", bukan "100". Diuji di Task 3 (`countLabel`).
2. Nama pasien kosong, satu huruf, bergelar ("dr. Andi", "Ns. Rina") atau berspasi ganda saat disamarkan. Diuji di Task 3 (`maskName`).
3. Tanggal lahir kosong, di masa depan, atau bayi di bawah 1 bulan. Diuji di Task 3 (`ageLabel`).
4. Episode IGD tanpa triase atau dengan kode yang tidak dikenal harus masuk hitungan "Belum triase" atau "Lainnya", tidak hilang. Diuji di Task 6 (`triageSummary`).
5. Role tanpa izin frontdesk/episodes membuka Ringkasan: kartu yang tidak berizin tidak boleh memanggil API (yang akan 403) dan tidak dirender. Diuji di Task 6 (`dashboardCards`).

---

### Task 1: Token palet, huruf dan gaya global

**Files:**
- Create: `apps/web/src/theme/palette.ts`, `apps/web/tests/palette.test.mjs`
- Modify: `apps/web/src/theme/system.ts`, `apps/web/src/app/globals.css`, `apps/web/src/app/layout.tsx`

**Interfaces:**
- Produces: `palette` (objek `as const` dengan kunci `sidebar, primary, primaryStrong, accent, tint, silver, page, card, line, text, textMuted, success, successBg, warning, warningBg, danger, dangerBg`) dan `contrastRatio(fg: string, bg: string): number` dari `src/theme/palette.ts`. Token Chakra `brand.50…950` ber-hue biru dengan `brand.600 = #0077A8` dan `brand.700 = #005A80`, ditambah semantic tokens `bg.page`, `bg.card`, `border.line`, `fg.default`, `fg.muted`, `sidebar.bg`, `sidebar.fg`, `sidebar.active`.

- [ ] **Step 1:** Install dependensi dari akar repo: `npm ci`. Expected: `node_modules` terbentuk tanpa error.
- [ ] **Step 2: Tulis tes gagal** `tests/palette.test.mjs`: `contrastRatio("#FFFFFF","#0077A8") >= 4.5`, `contrastRatio(palette.textMuted, palette.page) >= 4.5`, `contrastRatio(palette.text, palette.card) >= 7`, `contrastRatio(palette.success, palette.successBg) >= 4.5`, sama untuk warning dan danger, `contrastRatio("#B9C7D2", palette.sidebar) >= 4.5`, dan `contrastRatio("#FFFFFF","#0BB8E6") < 4.5` (aksen memang tidak boleh untuk teks).
- [ ] **Step 3:** Jalankan `npm test` di `apps/web`. Expected: FAIL karena modul tidak ada.
- [ ] **Step 4:** Implementasikan `palette.ts` (rumus luminans relatif WCAG 2.x) dan perbarui `system.ts` dengan ramp `brand` biru serta semantic tokens di atas. `globals.css`: latar body `#F3F6F8`, teks `#0F2537`, `::selection` `#CDE9F5`, `:focus-visible` outline `#0077A8`. `layout.tsx`: muat Plus Jakarta Sans (bobot 400–700) sebagai variabel CSS yang dipakai token `fonts.body/heading`.
- [ ] **Step 5:** `npm test`, `npm run typecheck`, `npm run lint`. Expected: semua lolos.
- [ ] **Step 6:** Commit `feat(web): token palet Samudra dan perak dan huruf Plus Jakarta Sans`.

### Task 2: Pemetaan warna lama di seluruh halaman

**Files:**
- Create: `apps/web/scripts/legacy-colors.mjs`, `apps/web/tests/legacy-colors.test.mjs`
- Modify: semua `.tsx` di `apps/web/src` yang memuat hex hijau lama (sekitar 94 file, oleh skrip)

**Interfaces:**
- Produces: `legacyHexMap(hex: string): string | null` dan `KEEP` (Set hex yang tidak boleh diubah: warna triase di `board.tsx`, merah/oranye bahaya, dan semua nilai `palette`) dari `scripts/legacy-colors.mjs`. Dijalankan sebagai `node scripts/legacy-colors.mjs --write`.

- [ ] **Step 1: Tulis tes gagal** `tests/legacy-colors.test.mjs`. Tes ini memindai semua `.tsx` di `src` dan mengumpulkan hex 6 digit. Untuk setiap hex di luar `KEEP`, hue HSL-nya tidak boleh berada di 60–170° dengan saturasi > 8%, karena itu ciri abu hijau atau hijau merek lama. Tambahkan juga `legacyHexMap("#e1e7dc")` mengembalikan abu biru dengan lightness ±3% dari asal dan hue 195–215°, serta `legacyHexMap("#b42318") === null`.
- [ ] **Step 2:** `npm test`. Expected: FAIL dengan daftar file dan hex hijau.
- [ ] **Step 3:** Implementasikan `legacyHexMap`. Abu hijau dan netral hangat (saturasi ≤ 35%) menjadi hue 205° dengan saturasi ≤ 22% dan lightness tetap. Hijau merek (saturasi > 35%) dipetakan ke ramp `brand` terdekat menurut lightness. Oranye/cokelat peringatan (hue 15–40°) menjadi `#B45309`/`#FEF3E2` menurut lightness. Mode `--write` mengganti teks di file dengan mempertahankan huruf besar-kecil, lalu mencetak jumlah per file.
- [ ] **Step 4:** Jalankan `node scripts/legacy-colors.mjs --write`, lalu `npm test`, `npm run typecheck`, `npm run lint`. Expected: lolos; `git diff --stat` hanya mengubah literal warna.
- [ ] **Step 5:** Commit `refactor(web): petakan warna hijau lama ke palet baru`.

### Task 3: Helper privasi, usia dan hitungan

**Files:**
- Create: `apps/web/src/lib/privacy.ts`, `apps/web/src/lib/age.ts`, `apps/web/src/lib/count.ts`, `apps/web/tests/display-helpers.test.mjs`

**Interfaces:**
- Produces: `maskName(name: string): string`, `ageLabel(birthDate: string | null | undefined, now: Date): string`, `countLabel(count: number, limit: number): string`.

- [ ] **Step 1: Tulis tes gagal:**
  - `maskName("Andi Kurniawan") === "An** Ku*******"`, `maskName("dr. Andi") === "dr. An**"`, `maskName("Ns. Rina Sari") === "Ns. Ri** Sa**"`, `maskName("Al") === "A*"`, `maskName("  Budi   Santoso ") === "Bu** Sa*****"`, `maskName("") === "—"`. Gelar adalah kata yang diakhiri titik dan tidak disamarkan.
  - Dengan `now = new Date("2026-12-16T03:00:00Z")`: `ageLabel("1990-12-17", now) === "35 thn"`, `ageLabel("1990-12-16", now) === "36 thn"`, `ageLabel("2026-05-01", now) === "7 bln"`, `ageLabel("2026-12-10", now) === "6 hr"`, `ageLabel(null, now) === "Usia belum diketahui"`, `ageLabel("2027-01-01", now) === "Usia belum diketahui"`.
  - `countLabel(0,100) === "0"`, `countLabel(42,100) === "42"`, `countLabel(100,100) === "100+"`.
- [ ] **Step 2:** `npm test`. Expected: FAIL.
- [ ] **Step 3:** Implementasikan ketiganya. Hitungan usia memakai tanggal kalender WIB.
- [ ] **Step 4:** `npm test`, `npm run typecheck`, `npm run lint`. Expected: lolos.
- [ ] **Step 5:** Commit `feat(web): helper samaran nama, usia dan label hitungan`.

### Task 4: Komponen bersama

**Files:**
- Create: `apps/web/src/components/platform/stat-card.tsx`, `section-card.tsx`, `status-badge.tsx`, `patient-header.tsx`, `underline-tabs.tsx`, `privacy.tsx`
- Modify: `apps/web/src/components/platform/shell.tsx` (hanya `PageIntro` dan `Notice`)

**Interfaces:**
- Consumes: `palette`, `maskName`, `ageLabel` (Task 1, 3).
- Produces:
  - `StatCard({ icon: LucideIcon, label: string, value?: string, hint?: string, tone?: "primary"|"success"|"warning"|"danger"|"neutral", loading?: boolean, href?: string })`
  - `SectionCard({ title: string, icon?: LucideIcon, action?: ReactNode, children })`
  - `StatusBadge({ tone: "primary"|"success"|"warning"|"danger"|"neutral", children })`
  - `PatientHeader({ name: string, mrn: string, birthDate?: string|null, sex?: string, allergy?: string, badges?: { label: string; tone: StatusBadge tone }[], visit?: { label: string; value: ReactNode }[], note?: ReactNode })`. Avatar memakai inisial; nama melewati `usePrivacy().display(name)`.
  - `UnderlineTabs<T extends string>({ value: T, items: { value: T; label: string; icon: LucideIcon }[], onChange(v: T): void })` dengan `role="tablist"`, `aria-selected`, dan navigasi panah kiri/kanan.
  - `PrivacyProvider`, `usePrivacy(): { hidden: boolean; toggle(): void; display(name: string): string }`; nilai disimpan di localStorage `aluraya.privacy.hidden`.
  - `PageIntro` mendapat prop opsional `backHref?: string` dan tampilan baru (judul 24px/650, remah roti, aksi kanan), tanpa mengubah prop yang sudah ada.

- [ ] **Step 1:** Implementasikan komponen dengan token dari Task 1, tanpa hex mentah selain `palette`.
- [ ] **Step 2:** `npm test`, `npm run typecheck`, `npm run lint`. Expected: lolos; tes warna lama tetap hijau.
- [ ] **Step 3:** Commit `feat(web): komponen kartu, badge, tab dan kepala pasien`.

### Task 5: Shell baru

**Files:**
- Modify: `apps/web/src/components/platform/shell.tsx`

**Interfaces:**
- Consumes: `PrivacyProvider`, `usePrivacy` (Task 4).
- Produces: `Shell` dan `navigationFor` dengan tanda tangan tetap; `sections` tidak berubah isinya.

- [ ] **Step 1:** Sidebar `#0A2E44` lebar 256px. Item aktif memakai latar `#0077A8` dengan teks putih; item lain `#B9C7D2` dengan hover `rgba(255,255,255,.06)`. Judul kelompok bisa dilipat seperti sekarang. Logo "aluraya" memakai tanda + berwarna `#0BB8E6`. Kartu pengguna dan tombol keluar ada di bawah.
- [ ] **Step 2:** Mode ciut ke 76px (ikon saja, `title` berisi label), disimpan di localStorage `aluraya.nav.mini`.
- [ ] **Step 3:** Di bawah `lg`, tombol hamburger di header membuka laci menu (Chakra `Drawer`) yang berisi navigasi yang sama, menggantikan deretan tombol horizontal. Laci menutup saat rute berganti.
- [ ] **Step 4:** Header putih 68px berisi `QuickMenu`, tombol "Sembunyikan identitas" (ikon `EyeOff`/`Eye`, `aria-pressed`), penanda DEVELOPMENT, jam WIB, dan avatar dengan nama dan role. Bungkus anak dengan `PrivacyProvider`.
- [ ] **Step 5:** `npm test` (termasuk `role-navigation.test.mjs`), `npm run typecheck`, `npm run lint`. Expected: lolos.
- [ ] **Step 6:** Commit `feat(web): shell sidebar biru tua, laci tablet dan mode samaran`.

### Task 6: Halaman Ringkasan

**Files:**
- Create: `apps/web/src/features/platform/dashboard-cards.ts`, `apps/web/src/features/episodes/triage-summary.ts`, `apps/web/tests/dashboard.test.mjs`
- Modify: `apps/web/src/features/platform/overview.tsx`, `apps/web/src/features/episodes/board.tsx` (ekspor `triageStyle` dan `rank` saja)

**Interfaces:**
- Consumes: `StatCard`, `SectionCard`, `countLabel`.
- Produces:
  - `dashboardCards(permissions: string[]): ("bookings"|"queue"|"acute"|"untriaged")[]`: `bookings` dan `queue` butuh `frontdesk.read`; `acute` dan `untriaged` butuh `episodes.read`.
  - `triageSummary(items: { id: string }[], triage: Record<string, { level_code: string }>): { counts: Record<string, number>; untriaged: number; other: number }`, dengan kunci `counts` mengikuti `triageStyle`.

- [ ] **Step 1: Tulis tes gagal:** `dashboardCards(["frontdesk.read"])` berisi persis `["bookings","queue"]`; `dashboardCards([])` kosong; `dashboardCards(["episodes.read","frontdesk.read"])` berisi keempatnya. `triageSummary` untuk 4 item dengan triase `{a:ATS1,b:ATS3,c:"XYZ"}` menghasilkan `counts.ATS1 === 1`, `counts.ATS3 === 1`, `other === 1`, `untriaged === 1`.
- [ ] **Step 2:** `npm test`. Expected: FAIL.
- [ ] **Step 3:** Implementasikan kedua fungsi. Perbarui `overview.tsx` dengan urutan: sapaan (tanpa Georgia), baris `StatCard` dari `dashboardCards`, dan akses cepat bergaya kartu baru. Data diambil dengan `limit=100`: booking hari ini lewat `frontdesk/bookings?date=…`, antrean lewat `frontdesk/queue?date=…`, serta episode IGD aktif dan yang belum triase lewat endpoint papan IGD `?kind=emergency&status=active`. Label memakai `countLabel`, dan kartu mengarah ke halaman terkait. Saat gagal, kartu menampilkan "—" dengan `hint` "Gagal memuat"; tidak ada angka karangan. Status sistem untuk admin tetap ada.
- [ ] **Step 4:** `npm test`, `npm run typecheck`, `npm run lint`. Expected: lolos.
- [ ] **Step 5:** Commit `feat(web): ringkasan dengan statistik dari data asli`.

### Task 7: Data pasien dan detail pasien

**Files:**
- Modify: `apps/web/src/features/mpi/workspace.tsx`, `search.tsx`, `detail.tsx`

**Interfaces:**
- Consumes: `PatientHeader`, `SectionCard`, `StatusBadge`, `usePrivacy`.

- [ ] **Step 1:** Pencarian menjadi kolom besar di atas. Hasil tampil dalam tabel padat (avatar inisial, nama lewat `display()`, No. RM, tanggal lahir + `ageLabel`, jenis kelamin, aksi "Buka"). Keadaan kosong mengajak "Daftarkan pasien baru" bila berizin.
- [ ] **Step 2:** `detail.tsx` memakai `PatientHeader` di atas, dan panel lain dibungkus `SectionCard`. Semua fungsi lama tetap ada.
- [ ] **Step 3:** `npm test`, `npm run typecheck`, `npm run lint`. Expected: lolos.
- [ ] **Step 4:** Commit `feat(web): tampilan baru data dan detail pasien`.

### Task 8: Rekam medis pasien

**Files:**
- Modify: `apps/web/src/features/emr/workspace.tsx`, `apps/web/src/features/emr/shared.tsx` (`Panel` dan `Status` memakai `SectionCard`/`StatusBadge` dengan tanda tangan tetap)

**Interfaces:**
- Consumes: `PatientHeader`, `UnderlineTabs`, `SectionCard`, `StatusBadge`.

- [ ] **Step 1:** Ganti `PatientBar` dengan `PatientHeader` yang menempel (`position: sticky; top: 68px`) dan memuat versi identitas serta peringatan alias seperti sekarang.
- [ ] **Step 2:** Tab menjadi `UnderlineTabs`. Urutan dan label: `timeline` "Ringkasan" (LayoutList), `documents` "SOAP" (FileText), `safety` "Asesmen" (ClipboardCheck), `orders` "Order" (Send), `prescription` "e-Resep" (Pill), `diagnostics` "Hasil penunjang" (FlaskConical), `consents` "Persetujuan" (FileSignature), `care` "Asuhan & eMAR" (HeartPulse), `tasks` "Tugas & hasil kritis" (BellRing). Tab `prescription` merender `Orders` dengan `initialKind="prescription"`. Konfirmasi perubahan yang belum disimpan saat berpindah tab tetap ada.
- [ ] **Step 3:** Tab Ringkasan memakai grid dua kolom di `xl`. Kolom kiri berisi asesmen keperawatan, "Pemeriksaan dan permintaan", dan timeline dokumen. Kolom kanan berisi ringkasan alergi/masalah dan `ClinicalCompletion`.
- [ ] **Step 4:** Worklist `/emr` memakai tabel baru dengan avatar inisial dan `display()`.
- [ ] **Step 5:** `npm test`, `npm run typecheck`, `npm run lint`. Expected: lolos.
- [ ] **Step 6:** Commit `feat(web): rekam medis pasien bertab dengan kepala pasien`.

### Task 9: Pendaftaran & antrean dan papan IGD

**Files:**
- Modify: `apps/web/src/features/frontdesk/today.tsx`, `apps/web/src/features/episodes/board.tsx`

**Interfaces:**
- Consumes: `StatCard`, `SectionCard`, `StatusBadge`, `triageSummary`, `countLabel`.

- [ ] **Step 1:** `today.tsx`: baris `StatCard` (booking hari ini, sudah check-in, menunggu) dihitung dari permintaan `limit=100` tanpa filter dengan `countLabel`, lalu tabel booking di dalam `SectionCard`. Alur check-in tidak berubah.
- [ ] **Step 2:** `board.tsx`: strip kartu per kategori triase dari `triageSummary` memakai warna `triageStyle` (ditambah "Belum triase" dan "Lainnya"). Klik kartu memfilter tabel. Chip dan tabel memakai gaya baru; `triageStyle` tidak berubah.
- [ ] **Step 3:** `npm test`, `npm run typecheck`, `npm run lint`. Expected: lolos.
- [ ] **Step 4:** Commit `feat(web): pendaftaran dan papan IGD bergaya baru`.

### Task 10: Verifikasi menyeluruh

- [ ] **Step 1:** Jalankan `npm run build` di `apps/web`. Expected: build sukses.
- [ ] **Step 2:** Jalankan `impeccable detect --json --changed` dari `apps/web`, lalu perbaiki temuan yang relevan.
- [ ] **Step 3:** Bila Docker menyala, jalankan `make up` dan buka http://localhost:3100. Cek Ringkasan, Data pasien, Rekam medis, Pendaftaran, dan Papan IGD di lebar 1440, 1024 dan 768, termasuk mode samaran dan sidebar ciut. Bila Docker mati, jalankan `npm run dev` dan cek halaman login, lalu laporkan bahwa halaman berdata belum dicek.
- [ ] **Step 4:** Commit perbaikan `fix(web): perbaikan hasil pemeriksaan visual`.
