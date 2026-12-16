import { Box } from "@chakra-ui/react";

export type Tone = "primary" | "success" | "warning" | "danger" | "neutral";

export const toneColors: Record<Tone, { bg: string; fg: string }> = {
  primary: { bg: "#E6F4FA", fg: "#005A80" },
  success: { bg: "#E8F5EC", fg: "#157A3A" },
  warning: { bg: "#FEF3E2", fg: "#B45309" },
  danger: { bg: "#FEF3F2", fg: "#B42318" },
  neutral: { bg: "#EEF2F5", fg: "#4A5866" },
};

export function StatusBadge({ tone = "neutral", children }: { tone?: Tone; children: React.ReactNode }) {
  const color = toneColors[tone];
  return <Box as="span" display="inline-flex" alignItems="center" gap="1.5" px="2.5" py="1" borderRadius="full" bg={color.bg} color={color.fg} fontSize="12px" fontWeight="600" lineHeight="1.2" whiteSpace="nowrap">{children}</Box>;
}
