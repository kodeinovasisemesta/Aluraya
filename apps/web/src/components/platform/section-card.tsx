import { Box, Flex, HStack, Text } from "@chakra-ui/react";
import type { LucideIcon } from "lucide-react";

export function SectionCard({ title, icon: Icon, action, children }: { title?: string; icon?: LucideIcon; action?: React.ReactNode; children: React.ReactNode }) {
  return <Box as="section" bg="white" border="1px solid" borderColor="border.line" borderRadius="xl" p={{ base: "4", md: "5" }} mb="5" minW="0">
    {(title || action) && <Flex justify="space-between" align="center" gap="3" mb="4" flexWrap="wrap">
      {title && <HStack gap="2.5" minW="0">{Icon && <Box color="brand.600" display="inline-flex"><Icon size={18} strokeWidth={1.9} aria-hidden /></Box>}<Text as="h2" fontSize="16px" fontWeight="650" color="fg">{title}</Text></HStack>}
      {action && <Box flexShrink="0">{action}</Box>}
    </Flex>}
    {children}
  </Box>;
}
