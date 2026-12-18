"use client";

import { useEffect, useState } from "react";
import { Box, Flex, IconButton, Portal, Text } from "@chakra-ui/react";
import { CircleAlert, X } from "lucide-react";
import { ApiError } from "@/lib/api/types";
import type { PatientErrors } from "./patient-validation";

type Feedback = { message: string; count: number; target?: HTMLElement };

export function usePatientValidation() {
  const [errors, setErrors] = useState<PatientErrors>({});
  const [feedback, setFeedback] = useState<Feedback | null>(null);

  useEffect(() => {
    if (!feedback) return;
    // Wait for React to re-enable the fieldset and connect the inline error.
    if (feedback.target?.isConnected) {
      feedback.target.scrollIntoView({ block: "center", inline: "nearest" });
      feedback.target.focus({ preventScroll: true });
    }
    const timer = window.setTimeout(() => setFeedback(null), 8000);
    return () => window.clearTimeout(timer);
  }, [feedback]);

  function show(form: HTMLFormElement, issues: PatientErrors) {
    const controls = Array.from(form.elements);
    const first = controls.find((control): control is HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement =>
      (control instanceof HTMLInputElement || control instanceof HTMLTextAreaElement || control instanceof HTMLSelectElement)
      && control.type !== "hidden" && Object.hasOwn(issues, control.name));
    if (!first) return false;
    setErrors(issues);
    setFeedback({ count: Object.keys(issues).length, message: issues[first.name], target: first });
    return true;
  }

  function fromServer(form: HTMLFormElement | null, cause: unknown, fields: Record<string, string>) {
    if (!form || !(cause instanceof ApiError) || cause.status !== 422 || !cause.field) return false;
    const field = fields[cause.field] ?? cause.field;
    return show(form, { [field]: cause.message });
  }

  function clear() {
    setErrors({});
    setFeedback(null);
  }

  const toast = feedback && <Portal>
    <Flex role="alert" aria-atomic="true" position="fixed" zIndex="toast" top={{ base: "3", md: "5" }}
      right={{ base: "3", md: "5" }} w="min(26rem, calc(100vw - 1.5rem))" align="start" gap="3"
      p="4" borderRadius="lg" bg="white" boxShadow="lg" borderWidth="1px" borderColor="#F6D3CF"
      borderLeftWidth="4px" borderLeftColor="#B42318" color="#912018">
      <CircleAlert size={20} style={{ flexShrink: 0 }} aria-hidden />
      <Box flex="1">
        <Text fontSize="sm" fontWeight="700">{feedback.count === 1 ? "Periksa kolom ini" : `Periksa ${feedback.count} kolom yang ditandai`}</Text>
        <Text fontSize="sm" mt="1">{feedback.message}</Text>
      </Box>
      <IconButton type="button" size="xs" variant="ghost" aria-label="Tutup notifikasi validasi"
        onClick={() => setFeedback(null)}><X size={16} /></IconButton>
    </Flex>
  </Portal>;
  return { errors, setErrors, toast, show, clear, fromServer, dismiss: () => setFeedback(null) };
}
