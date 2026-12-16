"use client";

import { Box, Flex, Grid, HStack, Text } from "@chakra-ui/react";
import { CalendarDays, IdCard, ShieldAlert, UserRound } from "lucide-react";
import { ageLabel } from "@/lib/age";
import { usePrivacy } from "./privacy";
import { StatusBadge, type Tone } from "./status-badge";

export const sexLabels: Record<string, string> = { male: "Laki-laki", female: "Perempuan", other: "Lainnya", unknown: "Belum diketahui" };

export function initials(name: string) {
  const words = name.trim().split(/\s+/).filter(word => word && !word.endsWith("."));
  return (words.slice(0, 2).map(word => word[0]).join("") || "?").toUpperCase();
}

export function PatientAvatar({ name, size = 40 }: { name: string; size?: number }) {
  return <Box w={`${size}px`} h={`${size}px`} flexShrink="0" borderRadius="full" bg="brand.50" color="brand.700" display="flex" alignItems="center" justifyContent="center" fontWeight="700" fontSize={`${Math.round(size * 0.36)}px`} aria-hidden>{initials(name)}</Box>;
}

function Field({ icon: Icon, label, value }: { icon: typeof IdCard; label: string; value: React.ReactNode }) {
  return <HStack gap="2" fontSize="13px" minW="0"><Box color="fg.muted" display="inline-flex"><Icon size={15} aria-hidden /></Box><Text color="fg.muted" w="96px" flexShrink="0">{label}</Text><Text fontWeight="500" minW="0" overflowWrap="anywhere">{value}</Text></HStack>;
}

export function PatientHeader({ name, mrn, birthDate, sex, allergy, badges = [], visit = [], note }: {
  name: string; mrn: string; birthDate?: string | null; sex?: string; allergy?: string;
  badges?: { label: string; tone: Tone }[]; visit?: { label: string; value: React.ReactNode }[]; note?: React.ReactNode;
}) {
  const { display } = usePrivacy();
  const born = birthDate ? `${birthDate.slice(0, 10).split("-").reverse().join("/")} (${ageLabel(birthDate, new Date())})` : "Belum diketahui";
  return <Box bg="white" border="1px solid" borderColor="border.line" borderRadius="xl" p={{ base: "4", md: "5" }} mb="5">
    <Flex gap={{ base: "4", md: "6" }} direction={{ base: "column", lg: "row" }} align={{ base: "stretch", lg: "center" }}>
      <HStack gap="4" align="start" flex="1" minW="0">
        <PatientAvatar name={name} size={64} />
        <Box minW="0" flex="1">
          <Text as="h2" fontSize={{ base: "18px", md: "21px" }} fontWeight="700" letterSpacing="-.3px" lineHeight="1.25" overflowWrap="anywhere">{display(name)}</Text>
          <Grid templateColumns={{ base: "1fr", md: "repeat(2, minmax(0,1fr))" }} columnGap="6" rowGap="1.5" mt="2.5">
            <Field icon={IdCard} label="No. RM" value={<span style={{ fontVariantNumeric: "tabular-nums" }}>{mrn}</span>} />
            <Field icon={CalendarDays} label="Tgl lahir" value={born} />
            {sex && <Field icon={UserRound} label="Jenis kelamin" value={sexLabels[sex] ?? sex} />}
            {allergy && <Field icon={ShieldAlert} label="Alergi" value={allergy} />}
          </Grid>
          {badges.length > 0 && <HStack gap="2" mt="3" flexWrap="wrap">{badges.map(badge => <StatusBadge key={badge.label} tone={badge.tone}>{badge.label}</StatusBadge>)}</HStack>}
        </Box>
      </HStack>
      {visit.length > 0 && <Box bg="bg.page" borderRadius="lg" p="4" minW={{ lg: "300px" }} flexShrink="0">
        <Grid templateColumns="auto 1fr" columnGap="4" rowGap="1.5" fontSize="13px">
          {visit.map(row => <Box key={row.label} display="contents"><Text color="fg.muted">{row.label}</Text><Box fontWeight="500" minW="0" overflowWrap="anywhere">{row.value}</Box></Box>)}
        </Grid>
      </Box>}
    </Flex>
    {note && <Box mt="4">{note}</Box>}
  </Box>;
}
