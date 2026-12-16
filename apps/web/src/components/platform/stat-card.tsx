import Link from "next/link";
import { Box, HStack, Skeleton, Text } from "@chakra-ui/react";
import { ChevronRight, type LucideIcon } from "lucide-react";
import { toneColors, type Tone } from "./status-badge";

export function StatCard({ icon: Icon, label, value, hint, tone = "primary", loading = false, href }: { icon: LucideIcon; label: string; value?: string; hint?: string; tone?: Tone; loading?: boolean; href?: string }) {
  const color = toneColors[tone];
  const body = <>
    <HStack justify="space-between" align="start" mb="3">
      <Box display="inline-flex" p="2" borderRadius="lg" bg={color.bg} color={color.fg}><Icon size={18} strokeWidth={1.9} aria-hidden /></Box>
      {href && <Box color="#A7ADB3" className="stat-arrow" transition="transform .15s"><ChevronRight size={16} aria-hidden /></Box>}
    </HStack>
    <Text fontSize="13px" color="fg.muted" fontWeight="500">{label}</Text>
    {loading ? <Skeleton h="30px" w="64px" mt="1" borderRadius="md" /> : <Text fontSize="28px" fontWeight="700" letterSpacing="-.5px" lineHeight="1.15" mt="0.5" style={{ fontVariantNumeric: "tabular-nums" }}>{value ?? "—"}</Text>}
    {hint && <Text fontSize="12px" color="fg.muted" mt="1">{hint}</Text>}
  </>;
  const card = { display: "block", bg: "white", border: "1px solid", borderColor: "border.line", borderRadius: "xl", p: "5", minW: "0" } as const;
  if (!href) return <Box {...card}>{body}</Box>;
  return <Box asChild {...card} transition="border-color .15s, box-shadow .15s" _hover={{ borderColor: "brand.300", boxShadow: "0 6px 18px rgba(15,37,55,.08)", "& .stat-arrow": { transform: "translateX(2px)", color: "brand.600" } }}><Link href={href}>{body}</Link></Box>;
}
