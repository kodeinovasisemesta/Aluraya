"use client";

import { Box, Button, Heading, Text } from "@chakra-ui/react";

export default function ErrorPage({ reset }: { error: Error & { digest?: string }; reset: () => void }) {
  return <Box maxW="lg" mx="auto" p="10" mt="20">
    <Text color="brand.700" mb="3">ALURAYA</Text>
    <Heading mb="3">Halaman belum dapat dimuat</Heading>
    <Text color="fg.muted" mb="6">Coba lagi. Data yang sudah tersimpan di server tetap tersedia.</Text>
    <Button colorPalette="brand" onClick={reset}>Coba lagi</Button>
  </Box>;
}
