"use client";

import type { ReactNode } from "react";
import { Dialog, Portal } from "@chakra-ui/react";
import { useWorkspaceNavigation } from "./shared";

export function TransactionDialog({ open, title, close, children }: {
  open: boolean;
  title: string;
  close: () => void;
  children: ReactNode;
}) {
  const navigation = useWorkspaceNavigation();
  return (
    <Dialog.Root open={open} size="lg" scrollBehavior="inside" placement="center"
      lazyMount unmountOnExit onOpenChange={({ open: next }) => {
        if (!next && navigation.canLeave()) {
          navigation.clearDirty();
          close();
        }
      }}>
      <Portal>
        <Dialog.Backdrop />
        <Dialog.Positioner p={{ base: "2", md: "4" }}>
          <Dialog.Content maxH="90dvh">
            <Dialog.Header><Dialog.Title>{title}</Dialog.Title></Dialog.Header>
            <Dialog.Body>{children}</Dialog.Body>
          </Dialog.Content>
        </Dialog.Positioner>
      </Portal>
    </Dialog.Root>
  );
}
