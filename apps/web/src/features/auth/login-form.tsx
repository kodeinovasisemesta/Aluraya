"use client";

import { useCallback, useState, useSyncExternalStore, type FormEvent } from "react";
import { useRouter } from "next/navigation";
import { Box, Button, Field, Heading, HStack, Input, Text } from "@chakra-ui/react";
import { ArrowRight, Eye, EyeOff, LockKeyhole } from "lucide-react";
import { apiRequest } from "@/lib/api/client";
import { roleHome } from "@/lib/role-navigation";
import type { Session } from "@/lib/api/types";
import { Notice } from "@/components/platform/shell";
import { loginPayload, showVerification } from "./login-policy";

const hydrationSubscription = () => () => {};
const clientReady = () => true;
const serverReady = () => false;

export function LoginForm({ ready, localDemo, verify }: { ready: boolean; localDemo: boolean; verify: boolean }) {
  const hydrated = useSyncExternalStore(hydrationSubscription, clientReady, serverReady);
  const [email, setEmail] = useState("");
  const readPrefill = useCallback((input: HTMLInputElement | null) => {
    if (input) setEmail(input.value);
  }, []);
  const showCodes = showVerification(email, localDemo, verify);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [showPassword, setShowPassword] = useState(false);
  const router = useRouter();
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!hydrated || !ready || busy) return;
    const payload = loginPayload(new FormData(event.currentTarget), localDemo, verify);
    setEmail(payload.email);
    if (!showCodes && showVerification(payload.email, localDemo, verify)) {
      setError("Periksa email yang terisi otomatis. Masukkan kode jika autentikator sudah aktif, lalu pilih Masuk kembali.");
      return;
    }
    setError(""); setBusy(true);
    try {
      const session = await apiRequest<Session>("auth/login", { method: "POST", body: JSON.stringify(payload) });
      router.replace(session.mfa_setup_required ? "/security" : roleHome(session.user.role)); router.refresh();
    } catch (e) { setError(e instanceof Error ? e.message : "Belum dapat masuk."); }
    finally { setBusy(false); }
  }
  return <Box w="full" maxW="420px">
    <HStack color="brand.700" mb="7" gap="2"><LockKeyhole size={17} /><Text fontSize="11px" letterSpacing="1.4px" fontWeight="600">AKSES RUANG KERJA</Text></HStack>
    <Heading as="h1" fontSize="36px" fontWeight="700" letterSpacing="-.6px" mb="3">Selamat datang kembali.</Heading>
    <Text fontSize="13px" color="#646C73" lineHeight="1.8" mb="8">
      {localDemo && verify ? "Masuk dengan verifikasi dua langkah untuk tindakan yang memerlukannya."
        : localDemo && !showCodes ? "Mode demo lokal. Akun @aluraya.local cukup menggunakan email dan kata sandi."
        : "Masuk dengan akun staf yang telah dibuat oleh administrator Aluraya."}
    </Text>
    {!ready && <Notice error>Layanan belum siap. Pastikan database, migration dan API berjalan, lalu coba masuk kembali.</Notice>}
    {error && <Notice error>{error}</Notice>}
    <form method="post" onSubmit={submit}>
      <Field.Root mb="5" required>
        <Field.Label fontSize="12px">Email staf</Field.Label>
        <Input ref={readPrefill} name="email" type="email" autoComplete="username" placeholder="nama@rumahsakit.id" size="lg" bg="white"
          onChange={event => setEmail(event.currentTarget.value)} onBlur={event => setEmail(event.currentTarget.value)} />
      </Field.Root>
      <Field.Root mb="5" required>
        <Field.Label fontSize="12px">Kata sandi</Field.Label>
        <Box position="relative" w="full">
          <Input name="password" type={showPassword ? "text" : "password"} autoComplete="current-password" placeholder="Masukkan kata sandi" size="lg" bg="white" pe="14" />
          {hydrated && <Button
            type="button"
            variant="ghost"
            size="lg"
            position="absolute"
            top="0"
            right="0"
            minW="48px"
            aria-label={showPassword ? "Sembunyikan kata sandi" : "Tampilkan kata sandi"}
            aria-pressed={showPassword}
            onClick={() => setShowPassword(value => !value)}
          >
            {showPassword ? <EyeOff size={20} aria-hidden="true" /> : <Eye size={20} aria-hidden="true" />}
          </Button>}
        </Box>
      </Field.Root>
      {showCodes && <>
        <Field.Root mb="5">
          <Field.Label fontSize="12px">Kode autentikator <Text as="span" color="fg.muted">(jika sudah aktif)</Text></Field.Label>
          <Input name="mfa_code" inputMode="numeric" autoComplete="one-time-code" pattern="[0-9]{6}" maxLength={6} placeholder="6 digit" size="lg" bg="white" />
          <Field.HelperText>Masukkan kode 6 digit dari aplikasi autentikator yang terhubung ke akun Anda.</Field.HelperText>
        </Field.Root>
        <details style={{ marginBottom: 24, color: "#6C747A", fontSize: 12 }}><summary style={{ cursor: "pointer" }}>Gunakan kode pemulihan</summary><Input mt="3" name="recovery_code" autoComplete="off" placeholder="Kode pemulihan sekali pakai" bg="white" /></details>
      </>}
      <Button type="submit" colorPalette="brand" size="lg" w="full" disabled={!hydrated || !ready || busy} loading={busy} loadingText="Memverifikasi">Masuk ke Aluraya<ArrowRight size={16} /></Button>
    </form>
    <Text fontSize="11px" color="#8A9093" mt="6" lineHeight="1.8">Belum memiliki akun? Hubungi administrator. Pembuatan akun mandiri untuk staf tidak dibuka.</Text>
  </Box>;
}
