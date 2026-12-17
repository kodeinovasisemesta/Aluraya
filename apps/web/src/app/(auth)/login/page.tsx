import { redirect } from "next/navigation";
import { roleHome } from "@/lib/role-navigation";
import { Box, Flex, HStack, Text } from "@chakra-ui/react";
import { Activity, ShieldCheck } from "lucide-react";
import { getSession, localDemoLogin, serviceHealth } from "@/lib/api/server";
import { LoginForm } from "@/features/auth/login-form";

export const dynamic = "force-dynamic";
export const metadata = { title: "Masuk" };
export default async function Login({ searchParams }: { searchParams: Promise<{ verify?: string | string[] }> }) {
  const session = await getSession();
  if (session) redirect(session.mfa_setup_required ? "/security" : roleHome(session.user.role));
  const [ready, localDemo, params] = await Promise.all([serviceHealth(), localDemoLogin(), searchParams]);
  return <Flex minH="100vh" direction={{ base: "column", lg: "row" }}>
    <Flex bg="brand.800" color="white" w={{ base: "full", lg: "44%" }} p={{ base: "7", lg: "14" }} direction="column" justify="space-between" minH={{ base: "220px", lg: "100vh" }}>
      <HStack gap="3"><Activity size={28} strokeWidth={1.6} /><Text fontSize="30px" letterSpacing="-1px" fontWeight="500">aluraya.</Text></HStack>
      <Box py={{ base: "8", lg: "16" }}><Text fontSize="10px" letterSpacing="2px" color="#B4C1CB" mb="6">MENYATUKAN ALUR LAYANAN KESEHATAN</Text><Text fontWeight="700" fontSize={{ base: "32px", lg: "50px" }} lineHeight="1.12" letterSpacing="-1.2px" maxW="440px">Satu fondasi.<br />Layanan yang<br />saling terhubung.</Text><Text color="#B4C1CB" fontSize="13px" lineHeight="1.9" maxW="330px" mt="7">Ruang kerja yang tertata untuk orang-orang di balik setiap perjalanan pasien.</Text></Box>
      <HStack gap="2" color="#B4C1CB" fontSize="11px"><ShieldCheck size={16} /><Text>Akses personal. Aktivitas dapat ditelusuri.</Text></HStack>
    </Flex>
    <Flex flex="1" p={{ base: "7", md: "14" }} align="center" justify="center" bg="#F6F8F9">
      <LoginForm ready={ready} localDemo={localDemo} verify={params.verify === "1"} />
    </Flex>
  </Flex>;
}
