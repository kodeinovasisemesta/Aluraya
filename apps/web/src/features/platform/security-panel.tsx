"use client";

import { useState, type FormEvent } from "react";
import { useRouter } from "next/navigation";
import { Box, Button, Field, Grid, Input, Text } from "@chakra-ui/react";
import { Check, KeyRound, ShieldCheck } from "lucide-react";
import { Notice, PageIntro, useSession } from "@/components/platform/shell";
import { apiRequest } from "@/lib/api/client";
import { ApiError } from "@/lib/api/types";
import { roleHome, roleLabel } from "@/lib/role-navigation";

export function SecurityPanel() {
  const session = useSession();
  const router = useRouter();
  const [setup, setSetup] = useState<{ secret: string; otpauth_uri: string } | null>(null);
  const [codes, setCodes] = useState<string[]>([]);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  async function signInWithVerification() {
    setError(""); setBusy(true);
    try {
      await apiRequest("auth/logout", { method: "POST", body: "{}" }, session.csrf_token);
    } catch (e) {
      if (!(e instanceof ApiError && e.status === 401)) {
        setError("Sesi belum berhasil diakhiri. Periksa koneksi dan coba lagi.");
        setBusy(false);
        return;
      }
    }
    window.location.replace("/login?verify=1");
  }
  async function begin() {
    setError(""); setBusy(true);
    try { setSetup(await apiRequest("auth/mfa/setup", { method: "POST", body: "{}" }, session.csrf_token)); }
    catch (e) { setError(e instanceof Error ? e.message : "Pengaturan belum berhasil."); }
    finally { setBusy(false); }
  }
  async function confirm(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); setError(""); setBusy(true);
    const code = new FormData(event.currentTarget).get("code");
    try { const result = await apiRequest<{ recovery_codes: string[] }>("auth/mfa/confirm", { method: "POST", body: JSON.stringify({ code }) }, session.csrf_token); setCodes(result.recovery_codes); setSetup(null); }
    catch (e) { setError(e instanceof Error ? e.message : "Kode belum dapat diverifikasi."); }
    finally { setBusy(false); }
  }
  return <>
    <PageIntro eyebrow="PLATFORM / KEAMANAN" title="Lindungi akses personal Anda." description={session.local_demo_password_only
      ? "Anda masuk dengan email dan kata sandi untuk demo lokal. Sejumlah tindakan Finance tetap memerlukan verifikasi dua langkah."
      : "Autentikasi dua langkah menambahkan kode dari aplikasi autentikator pada proses masuk. Petugas yang diwajibkan harus menyelesaikannya sebelum membuka ruang kerja."} />
    {error && <Notice error>{error}</Notice>}
    <Grid templateColumns={{ base: "1fr", lg: "1.5fr 1fr" }} gap="6">
      <Box p="7" borderRadius="xl" border="1px solid #D7DFE5" bg="white">
        <ShieldCheck size={25} color="#0A87BA" /><Text as="h2" fontSize="17px" fontWeight="600" mt="5" mb="3">Autentikasi dua langkah</Text>
        {session.local_demo_password_only ? <>
          <Text fontSize="sm" mb="4">{session.user.mfa_enabled
            ? "Autentikator masih terhubung ke akun ini. Anda dapat masuk kembali dengan kode untuk memverifikasi sesi."
            : "Untuk menautkan autentikator, masuk kembali dengan verifikasi dan buka Keamanan akun."}</Text>
          <Button colorPalette="brand" onClick={signInWithVerification} loading={busy}>Keluar dan masuk dengan verifikasi</Button>
        </> : codes.length > 0 ? <>
          <Notice>Simpan kode pemulihan ini sekarang. Setiap kode hanya dapat digunakan satu kali dan tidak akan ditampilkan kembali.</Notice>
          <Box as="pre" whiteSpace="pre-wrap" p="5" bg="#EFF3F5" borderRadius="lg" fontSize="13px" lineHeight="2">{codes.join("\n")}</Box>
          <Button mt="5" colorPalette="brand" onClick={() => { setCodes([]); router.replace(roleHome(session.user.role)); router.refresh(); }}><Check size={15} />Saya sudah menyimpan kode</Button>
        </> : session.user.mfa_enabled ? <Notice>Autentikasi dua langkah sudah aktif untuk akun ini.</Notice> : setup ? <>
          <Text color="fg.muted" fontSize="13px" lineHeight="1.9" mb="4">Tambahkan akun TOTP di aplikasi autentikator dengan kunci di bawah. Setelah itu masukkan kode enam digit untuk mengaktifkannya.</Text>
          <Box as="code" display="block" p="4" bg="#EFF3F5" wordBreak="break-all" borderRadius="lg" mb="5" userSelect="all">{setup.secret}</Box>
          <form onSubmit={confirm}><Field.Root required><Field.Label>Kode autentikator</Field.Label><Input name="code" inputMode="numeric" autoComplete="one-time-code" pattern="[0-9]{6}" minLength={6} maxLength={6} required placeholder="6 digit" /></Field.Root><Button mt="5" type="submit" colorPalette="brand" loading={busy}>Verifikasi & aktifkan</Button></form>
        </> : <><Text color="fg.muted" fontSize="13px" lineHeight="1.9" mb="5">Siapkan aplikasi autentikator yang mendukung TOTP. Kunci pengaturan hanya ditampilkan saat proses ini.</Text><Button colorPalette="brand" onClick={begin} loading={busy}><KeyRound size={15} />Aktifkan dua langkah</Button></>}
      </Box>
      <Box p="7" borderRadius="xl" bg="#E9EEF1"><Text fontSize="13px" fontWeight="600" mb="4">Akun dan ruang lingkup</Text>{[["Nama", session.user.name], ["Role", roleLabel(session.user.role)], ["Fasilitas", session.user.facility_id], ["Unit", session.user.unit_id]].map(([label,value]) => <Box key={label} mb="4"><Text fontSize="11px" color="#7B8993" mb="1">{label}</Text><Text fontSize="12px" overflowWrap="anywhere">{value}</Text></Box>)}<Text fontSize="11px" color="#74818B" lineHeight="1.9" mt="6">Perubahan penugasan dilakukan administrator. Role belum menggantikan credentialing dan privilege klinis yang akan dikelola pada modul People.</Text></Box>
    </Grid>
  </>;
}
