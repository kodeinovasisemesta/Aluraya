"use client";

import { useState } from "react";
import Link from "next/link";
import { Box, Button, Flex, Grid, HStack, Popover, Portal, Text, VisuallyHidden } from "@chakra-ui/react";
import { ArrowUpRight, Bell, CalendarDays, CheckCircle2, ChevronDown, ChevronUp, ClipboardList, FlaskConical,
  HeartPulse, Landmark, Pill, ReceiptText, RefreshCw, ScanLine, Stethoscope, Wallet, Warehouse, Wrench, X } from "lucide-react";
import { useTasks } from "./task-feed";
import type { Task, Team } from "./tasks";

const icons = {
  desk: CalendarDays, care: HeartPulse, doctor: Stethoscope, lab: FlaskConical, radiology: ScanLine,
  pharmacy: Pill, billing: ReceiptText, cashier: Wallet, finance: Landmark, ipsrs: Wrench, stock: Warehouse, attendance: CalendarDays, payroll: ReceiptText,
} satisfies Record<Team, typeof Bell>;

const clock = new Intl.DateTimeFormat("id-ID", { timeZone: "Asia/Jakarta", hour: "2-digit", minute: "2-digit" });
const stamp = new Intl.DateTimeFormat("id-ID", { timeZone: "Asia/Jakarta", day: "numeric", month: "short", year: "numeric" });
function updatedAt(task: Task, asOf: string) {
  const time = new Date(task.updatedAt);
  return stamp.format(time) === stamp.format(new Date(asOf)) ? clock.format(time) + " WIB" : stamp.format(time);
}

function TaskLink({ task, asOf, onSelect }: { task: Task; asOf: string; onSelect?: () => void }) {
  const Icon = icons[task.team];
  return <Box asChild display="flex" alignItems="center" gap="3" p="3" bg="white" minW="0" boxShadow="0 0 0 1px #E1E6EA"
    _hover={{ bg: "#E6F4FA" }} _focusVisible={{ outline: "2px solid", outlineColor: "brand.600", outlineOffset: "-2px" }}>
    <Link prefetch={false} href={task.href} data-task-key={task.key} onClick={onSelect}>
      <Box color="brand.700" bg="#ECF0F3" p="2" borderRadius="lg" flexShrink="0"><Icon size={18} aria-hidden /></Box>
      <Box flex="1" minW="0">
        <Text fontSize="xs" color="#5D686F" mb=".5">{task.unit} · <VisuallyHidden>Diperbarui </VisuallyHidden>{updatedAt(task, asOf)}</Text>
        <Text fontSize="sm" lineHeight="1.35" fontWeight="600" color="brand.800">{task.title}</Text>
      </Box>
      <Text fontSize="md" fontWeight="600" fontVariantNumeric="tabular-nums" color="brand.700">
        {task.count.toLocaleString("id-ID")}<VisuallyHidden> tugas</VisuallyHidden>
      </Text>
      <ArrowUpRight size={15} color="#687782" aria-hidden />
    </Link>
  </Box>;
}

function TaskList({ onSelect }: { onSelect?: () => void }) {
  const feed = useTasks();
  const [expanded, setExpanded] = useState(false);
  if (!feed) return null;
  const { snapshot, refreshing, problem, expired, refresh } = feed;
  const compact = !!onSelect;
  const rows = snapshot?.items ?? [];
  const limit = 6;
  const shown = compact || expanded ? rows : rows.slice(0, limit);
  return <>
    <Flex align="center" justify="space-between" gap="2" wrap="wrap" px={compact ? "3" : "4"} py="3" bg="#F3F5F7" color="brand.800"
      position={compact ? "sticky" : "relative"} top="0" zIndex="1">
      <Box>
        {compact
          ? <Popover.Title fontSize="md" fontWeight="600">Notifikasi antarunit</Popover.Title>
          : <HStack gap="2"><ClipboardList size={18} aria-hidden /><Text as="h2" id="tugas-aktif" fontWeight="600">Tugas aktif</Text>
              {snapshot && <Text as="span" bg="brand.700" borderRadius="full" color="white" px="2" py=".5" fontSize="xs">{snapshot.total.toLocaleString("id-ID")}</Text>}
            </HStack>}
        {snapshot && <Text fontSize="xs" mt="1" color="#58656F">{clock.format(new Date(snapshot.asOf))} WIB · diperbarui tiap menit</Text>}
      </Box>
      <HStack gap="1">
        {!expired && <Button type="button" variant="outline" size="sm" bg="white" aria-label="Perbarui tugas"
          colorPalette="brand" disabled={refreshing} onClick={refresh}>
          <RefreshCw size={15} aria-hidden />{!compact && "Perbarui"}
        </Button>}
        {compact && <Popover.CloseTrigger asChild>
          <Button type="button" variant="ghost" size="sm" aria-label="Tutup notifikasi"><X size={17} /></Button>
        </Popover.CloseTrigger>}
      </HStack>
    </Flex>
    {problem ? <Text p="4" role="status" color="#87451d" fontSize="sm">{problem}</Text>
      : !snapshot ? <Text p="4" color="#5D686F" fontSize="sm" role="status">Memuat tugas…</Text>
      : !rows.length ? <HStack px="4" py="5" gap="2" color="#4A5C68">
          <CheckCircle2 size={18} aria-hidden /><Text fontSize="sm">Belum ada tugas aktif untuk peran Anda.</Text>
        </HStack>
      : <Grid aria-label="Daftar tugas aktif" as="nav" gap="1px" bg="white" borderTopWidth="1px" borderColor="#E1E6EA"
          templateColumns={compact ? "minmax(0, 1fr)" : "repeat(auto-fit, minmax(min(100%, 20rem), 1fr))"}>
          {shown.map(task => <TaskLink key={task.key} task={task} asOf={snapshot.asOf} onSelect={onSelect} />)}
        </Grid>}
    {!compact && rows.length > limit && <Button type="button" variant="ghost" width="full" borderRadius="0" colorPalette="brand"
      fontSize="sm" aria-expanded={expanded} onClick={() => setExpanded(!expanded)}>
      {expanded ? <><ChevronUp size={16} />Tampilkan lebih sedikit</> : <><ChevronDown size={16} />Lihat {rows.length - limit} jenis tugas lainnya</>}
    </Button>}
  </>;
}

export function TaskDashboard() {
  const feed = useTasks();
  if (!feed) return null;
  return <Box as="section" aria-labelledby="tugas-aktif" borderWidth="1px" borderColor="#D7DFE5"
    bg="white" mb="7" borderRadius="xl" overflow="hidden">
    <TaskList />
  </Box>;
}

export function TaskBell() {
  const feed = useTasks();
  const [open, setOpen] = useState(false);
  if (!feed) return null;
  const total = feed.snapshot?.total;
  return <Popover.Root open={open} onOpenChange={({ open }) => {
    setOpen(open);
    if (open && !feed.expired) feed.refresh();
  }} lazyMount unmountOnExit positioning={{ placement: "bottom-end", gutter: 12, overflowPadding: 12 }}>
    <Popover.Trigger asChild>
      <Button type="button" variant="ghost" position="relative" p="2" colorPalette="brand" aria-label="Notifikasi antarunit"
        aria-describedby="status-tugas" title="Notifikasi antarunit" flexShrink="0">
        <Bell size={20} aria-hidden />
        {(!!total || feed.problem) && <Box as="span" position="absolute" top="-1" right="-1" aria-hidden
          minW="19px" lineHeight="19px" borderRadius="full" bg={feed.problem ? "#91470e" : "brand.700"}
          color="white" fontSize="11px" px="1" fontWeight="600">{feed.problem ? "!" : total && total > 99 ? "99+" : total}</Box>}
      </Button>
    </Popover.Trigger>
    <VisuallyHidden id="status-tugas" role="status">{feed.problem ?? (total !== undefined ? total.toLocaleString("id-ID") + " tugas aktif" : "")}</VisuallyHidden>
    <Portal>
      <Popover.Positioner>
        <Popover.Content aria-label="Notifikasi antarunit" w="min(25rem, calc(100vw - 2rem))" maxH="min(32rem, calc(100dvh - 7rem))"
          overflowY="auto" borderRadius="xl" border="1px solid #D7DFE5" bg="white" boxShadow="0 12px 32px rgba(30,50,30,.12)">
          <TaskList onSelect={() => setOpen(false)} />
        </Popover.Content>
      </Popover.Positioner>
    </Portal>
  </Popover.Root>;
}
