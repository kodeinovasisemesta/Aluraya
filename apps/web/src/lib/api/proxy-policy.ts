import { isIP } from "node:net";

export function permittedPath(segments: string[]): boolean {
  if (segments.some(s => !s || s === "." || s === ".." || /[/\\\x00-\x20]/.test(s))) return false;
  if (segments[0] === "people" && segments[1] === "attendance-assignments") return segments.length === 2;
  if (
    (segments[0] === "people" && ["shifts", "payroll-runs"].includes(segments[1])) ||
    (segments[0] === "finance" && segments[1] === "payroll")
  ) {
    if (segments.length === 2) return true;
    const runs = segments[1] === "payroll-runs";
    if (runs && segments.length === 3 && segments[2] === "inputs") return true;
    if (!/^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/i.test(segments[2])) return false;
    if (runs && segments.length === 3) return true;
    if (segments.length !== 4) return false;
    if (runs) return ["approve", "return"].includes(segments[3]);
    if (segments[1] === "shifts") return ["history", "approve", "reject", "record"].includes(segments[3]);
    return ["funds", "accrue", "pay", "approve", "return"].includes(segments[3]);
  }
  if (segments[0] === "workspace") return segments.length === 2 && segments[1] === "tasks";
  if (segments[0] === "mpi") {
    return /^mpi\/(?:patients(?:\/(?:search|matches|resolve|[^/]+(?:\/(?:corrections|snapshots|ihs|prints))?))?|corrections(?:\/[^/]+(?:\/(?:approve|reject))?)?|merges(?:\/[^/]+(?:\/(?:approve|reject|recoveries))?)?|recoveries(?:\/[^/]+(?:\/(?:approve|reject))?)?)$/.test(
      segments.join("/")
    );
  }
  if (segments[0] === "governance" && segments[1] === "pilot") {
    return /^governance\/pilot\/(?:catalog|releases(?:\/[^/]+(?:\/(?:manifest|submit|revisions|decisions|evidence(?:\/[^/]+\/review)?|issues(?:\/[^/]+\/resolve)?))?)?)$/.test(
      segments.join("/")
    );
  }
  if (segments[0] === "care") {
    if (segments[1] === "mar")
      return /^care\/mar\/(?:encounters\/[^/]+(?:\/(?:sources|reconcile))?|policies\/[^/]+|prescriptions\/[^/]+|dispenses\/[^/]+|stock|drug|schedules(?:\/[^/]+\/(?:verify|events|stop))?|emergencies|events\/[^/]+\/(?:review-source|reviews|addenda|stock))$/.test(
        segments.join("/")
      );
    return /^care\/(?:worklist|references\/[^/]+|assignments(?:\/[^/]+\/revoke)?|encounters\/[^/]+(?:\/(?:notes|handovers|plans|critical|critical-records|nursing-procedures|consumables|fluids))?|(?:nursing-procedures|consumables|fluids)\/[^/]+\/cancel|notes\/[^/]+\/(?:finalize|addenda)|handovers\/[^/]+\/acknowledge|tasks\/[^/]+\/record|plans\/[^/]+\/evaluate)$/.test(
      segments.join("/")
    );
  }
  if (segments[0] === "frontdesk") {
    if (segments[1] === "daily-demo") return segments.length === 2;
    if (segments[1] === "episodes")
      return /^frontdesk\/episodes(?:\/(?:references|consultation-inbox|consultations\/[^/]+\/(?:respond|close)|[^/]+(?:\/(?:context|coverage|triage|outcome|physical-exit|administrative-completion|cancel|doctor-candidates|take-over|delegate|consultations|consultation-candidates|documents(?:\/[^/]+\/(?:download|withdraw))?))?))?$/.test(
        segments.join("/")
      );
    if (segments[1] === "adt")
      return /^frontdesk\/adt\/(?:references|board|capacity|beds(?:\/[^/]+(?:\/status)?)?|admissions(?:\/[^/]+(?:\/(?:reserve|place|cancel))?)?|allocations(?:\/[^/]+(?:\/(?:expire|exit|tariffs|room-charge))?)?|transfers(?:\/[^/]+(?:\/(?:receive|cancel))?)?|room-policies(?:\/[^/]+(?:\/(?:submit|approve))?)?)$/.test(
        segments.join("/")
      );
    return /^frontdesk\/(?:outpatient-board(?:\/nurse)?|outpatient-report(?:\/prints)?|chief-complaint-options|schedule-equipment|schedules(?:\/[^/]+(?:\/(?:publish|suspend|cancel|affected-bookings))?)?|leaves(?:\/[^/]+\/revoke)?|bookings(?:\/(?:search|[^/]+(?:\/(?:confirm|arrive|reschedule|cancel|no-show|check-in))?))?|encounters(?:\/(?:search|[^/]+(?:\/(?:admin-status|verification|summary|prints|chief-complaint|satusehat(?:\/in-progress)?))?))?|queue(?:\/(?:display|[^/]+(?:\/(?:call|start|skip|finish|cancel|prints))?))?)$/.test(
      segments.join("/")
    );
  }
  if (segments[0] === "emr") {
    return /^emr\/(?:worklist|encounters\/[^/]+\/(?:context|references|timeline|documents|safety|consents|orders|tasks|critical-results|diagnostic-results|completion|visit-options|visits|satusehat\/(?:conditions|finished|departure(?:\/(?:corrections|publication))?))|documents\/[^/]+(?:\/(?:finalize|addenda|export|prints))?|consents\/[^/]+\/revoke|orders\/[^/]+(?:\/(?:submit|cancel|corrections|stop|procedure-tariffs|performed))?|critical-results\/[^/]+\/(?:acknowledge|escalate)|visits\/pending|visits\/[^/]+\/(?:cancel|charge))$/.test(
      segments.join("/")
    );
  }
  if (segments[0] === "supply") {
    if (["transfers", "counts", "disposals"].includes(segments[1])) {
      if (segments.length === 2) return true;
      if (segments.length !== 4 || !/^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/i.test(segments[2])) return false;
      if (segments[1] === "transfers") return ["dispatch", "reject", "receive", "return"].includes(segments[3]);
      return (
        ["approve", "reject", "cancel", "history"].includes(segments[3]) ||
        (segments[1] === "counts" && segments[3] === "submit")
      );
    }
    if (segments[1] === "equipment-assets") return segments.length === 2;
    if (segments[1] === "equipment") {
      return (
        segments.length === 2 ||
        (segments.length === 4 &&
          /^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/i.test(segments[2]) &&
          ["history", "reassign", "damage", "plan", "reschedule", "start", "complete", "review"].includes(segments[3]))
      );
    }
    if (segments[1] === "purchase-returns") {
      return (
        segments.length === 2 ||
        (segments.length === 4 &&
          /^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/i.test(segments[2]) &&
          ["approve", "reject"].includes(segments[3]))
      );
    }
    if (segments[1] === "purchase-prices")
      return (
        segments.length === 2 ||
        (segments.length === 4 &&
          /^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/i.test(segments[2]) &&
          ["orders", "suppliers"].includes(segments[3]))
      );
    if (segments[1] === "budgets" || segments[1] === "reorder-rules") return segments.length === 2;
    if (segments[1] === "requisitions") {
      return (
        segments.length === 2 ||
        (segments.length === 4 &&
          /^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/i.test(segments[2]) &&
          ["quotes", "award", "decline", "order"].includes(segments[3]))
      );
    }
    return /^supply\/(?:suppliers|purchase-orders(?:\/[0-9a-fA-F]{8}(?:-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}\/(?:approve|cancel|receive))?|references|items(?:\/[^/]+)?|locations(?:\/[^/]+)?|batches(?:\/[^/]+(?:\/status)?)?|balances|movements|reconciliation|receipts|reservations(?:\/[^/]+\/release)?)$/.test(
      segments.join("/")
    );
  }
  if (segments[0] === "diagnostics") {
    return /^diagnostics\/(?:references|worklist|case-counts|profiles(?:\/[^/]+\/(?:submit|approve))?|cases(?:\/[^/]+(?:\/(?:context|label|cancel|specimens|resolve-mismatch|equipment|schedule|start|perform|study|viewer|results|communications|escalate))?)?|specimens\/[^/]+\/(?:label|receive|reject|recollect)|results\/[^/]+(?:\/(?:validate|release|prints))?)$/.test(
      segments.join("/")
    );
  }
  if (segments[0] === "revenue") {
    if (segments[1] === "billing")
      return /^revenue\/billing\/(?:capabilities|worklist|references|episode-reviews|inpatient-bills|pending-procedures|pending-care-items|care-items\/(?:nursing_procedure|consumable)\/[^/]+\/(?:tariffs|charge)|invoice-patient-lookup|cashier-patient-lookup|cashier\/(?:shifts(?:\/[^/]+\/(?:close|approve-close|return-close|recount))?|payments|payment-splits)|payment-splits|payment-methods(?:\/[^/]+)?|ready-to-bill|pharmacy-returns(?:\/[^/]+\/invoices)?|invoice-sources\/[^/]+\/context|invoice-operations(?:\/[^/]+\/(?:issue|void))?|procedures\/[^/]+\/(?:tariffs|charge)|invoices(?:\/[^/]+(?:\/(?:context|issue|void|return-valuation|prints))?)?|package-groups(?:\/[^/]+(?:\/(?:approve|reject))?)?|shifts(?:\/[^/]+(?:\/(?:close|approve-close|return-close|recount|history))?)?|payments(?:\/[^/]+(?:\/(?:dispatch|reconcile|cancel))?)?|deposits|deposit-applications|adjustments(?:\/[^/]+(?:\/(?:approve|reject))?)?|return-adjustments(?:\/[^/]+\/(?:approve|reject))?|draft-voids(?:\/[^/]+\/(?:approve|reject))?|refunds(?:\/[^/]+(?:\/(?:approve|reject|execute|dispatch|reconcile))?)?|receipts\/[^/]+(?:\/prints)?|reconciliation)$/.test(
        segments.join("/")
      );
    if (segments[1] === "claims")
      return /^revenue\/claims\/(?:worklist|profiles(?:\/[^/]+(?:\/(?:submit|approve|revise))?)?|cases(?:\/[^/]+(?:\/(?:context|codings|documents|grouper|deficiencies|packets|corrections|reconcile))?)?|packets\/[^/]+\/(?:submit|approve|export|handoffs)|handoffs\/[^/]+\/outcomes|outcomes\/[^/]+\/approve)$/.test(
        segments.join("/")
      );
    return /^revenue\/(?:guarantors(?:\/[^/]+)?|(?:contracts|tariffs|packages)(?:\/[^/]+(?:\/(?:submit|approve|revise))?)?|quotes(?:\/[^/]+)?|charges(?:\/(?:test|[^/]+(?:\/reverse)?))?)$/.test(
      segments.join("/")
    );
  }
  if (segments[0] === "finance") {
    if (
      segments[1] === "fixed-assets" ||
      (segments[1] === "periods" && segments[3]?.startsWith("book-")) ||
      (segments[1] === "periods" && /^(close|reopen)-/.test(segments[3]))
    ) {
      if (segments.length === 2) return segments[1] === "fixed-assets";
      if (segments.length !== 4 || !/^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i.test(segments[2]))
        return false;
      return segments[1] === "fixed-assets"
        ? ["approve", "return"].includes(segments[3])
        : segments[3] === "book-check" || /^(close|reopen)-(request|approve|return)$/.test(segments[3]);
    }
    if (segments[1] === "supplier-documents") {
      return (
        segments.length === 2 ||
        (segments.length === 3 && ["receipts", "funds", "returns"].includes(segments[2])) ||
        (segments.length === 4 &&
          /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i.test(segments[2]) &&
          ["approve", "return"].includes(segments[3]))
      );
    }
    if (segments[1] === "floor-stock" || segments[1] === "inventory-valuations") {
      return (
        segments.length === 2 ||
        (segments.length === 4 &&
          /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i.test(segments[2]) &&
          (["submit", "approve", "return"].includes(segments[3]) ||
            (segments[1] === "inventory-valuations" && segments[3] === "history")))
      );
    }
    if (
      segments.length === 2 &&
      [
        "trial-balance",
        "financial-statements",
        "account-ledger",
        "journal-report",
        "receivable-aging",
        "payer-receivables",
        "cash-flow",
        "supplier-aging",
        "procurement"
      ].includes(segments[1])
    )
      return true;
    if (segments[1] === "reports")
      return /^finance\/reports\/(?:income-statement|balance-sheet|account-ledger|journal-report)\/[a-fA-F0-9]{8}(?:-[a-fA-F0-9]{4}){3}-[a-fA-F0-9]{12}\/prints$/.test(
        segments.join("/")
      );
    if (
      segments.length === 4 &&
      ((segments[1] === "journals" && segments[3] === "post") ||
        (segments[1] === "reversal-proposals" && segments[3] === "execute"))
    ) {
      return /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i.test(segments[2]);
    }
    if (segments[1] === "cash-bank-accounts" && segments[3] === "reconciliation-worklist") {
      const id = /^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$/;
      return segments.length === 4 && id.test(segments[2] ?? "");
    }
    if (segments[1] === "cash-bank-accounts" && segments[3] === "payer-remittances") {
      const id = /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i;
      return (
        id.test(segments[2] ?? "") &&
        (segments.length === 4 ||
          (segments.length === 6 && id.test(segments[4]) && ["approve", "reject"].includes(segments[5])))
      );
    }
    if (segments[1] === "cash-bank-accounts" && segments[3] === "statement-lines") {
      const id = /^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$/;
      return (
        id.test(segments[2] ?? "") &&
        (segments.length === 4 ||
          (id.test(segments[4] ?? "") &&
            (segments.length === 5 ||
              (segments.length === 6 &&
                [
                  "history",
                  "submit",
                  "approve",
                  "return",
                  "cancel",
                  "void",
                  "groups",
                  "payer-remittance-preview"
                ].includes(segments[5])) ||
              (segments[5] === "groups" &&
                id.test(segments[6] ?? "") &&
                (segments.length === 7 ||
                  (segments.length === 8 &&
                    ["history", "submit", "approve", "return", "cancel", "void"].includes(segments[7])))))))
      );
    }
    if (segments[1] === "cash-bank-accounts" && segments[3] === "cutoff") {
      const id = /^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$/;
      return (
        id.test(segments[2] ?? "") &&
        (segments.length === 4 ||
          (segments.length === 5 && ["history", "submit", "approve", "return", "cancel"].includes(segments[4])))
      );
    }
    if (
      segments[1] === "cash-bank-accounts" &&
      ["receipts", "bindings", "refunds", "refund-bindings", "activity", "coverage"].includes(segments[3] ?? "")
    ) {
      const id = /^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$/;
      return (
        id.test(segments[2]) &&
        ((segments.length === 4 &&
          ["receipts", "bindings", "refunds", "refund-bindings", "activity", "coverage"].includes(segments[3])) ||
          (segments.length === 6 &&
            id.test(segments[4]) &&
            ((segments[3] === "receipts" && segments[5] === "bind") ||
              (segments[3] === "bindings" && segments[5] === "cancel") ||
              (segments[3] === "refunds" && segments[5] === "bind") ||
              (segments[3] === "refund-bindings" && segments[5] === "cancel"))))
      );
    }
    return /^finance\/(?:cash-bank-accounts(?:\/[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}(?:\/(?:history|submit|approve|return))?)?|reversal-proposals(?:\/[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}(?:\/(?:history|execution|submit|return|approve|reopen|cancel))?)?|native-ledger-movements(?:\/[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12})?|ledger-reconciliation|native-ledger(?:\/[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}(?:\/(?:reversal|reconciliation))?)?|gl-owner(?:\/(?:history|submit|approve|return|reopen))?|source-journal-queue|accounts(?:\/[^/]+(?:\/(?:submit|approve|return|retire|history))?)?|periods(?:\/[^/]+(?:\/(?:submit|approve|return|cancel|history))?)?|journals(?:\/[^/]+(?:\/(?:submit|approve|return|cancel|history|precheck|withdraw-request|withdraw-approve|withdraw-reject))?)?|(?:mappings|cash-mappings)(?:\/[^/]+(?:\/(?:submit|approve|return|revisions|coa-review))?)?|(?:intents|settlements)(?:\/[^/]+)?|sources\/(?:intent|settlement)\/[^/]+\/journal)$/.test(
      segments.join("/")
    );
  }
  if (segments[0] === "pharmacy" && segments[1] === "dispensing") {
    return /^pharmacy\/dispensing\/(?:references|worklist|case-counts|policies(?:\/[^/]+\/(?:submit|approve))?|cases(?:\/[^/]+(?:\/(?:context|cancel|reviews|clarifications|stock|preparations|returns|reconciliations|adverse-reactions))?)?|clarifications(?:\/[^/]+\/(?:approve|reject))?|preparations\/[^/]+\/(?:verify|cancel|commit|label)|traces|recalls|disposals(?:\/[^/]+\/approve)?)$/.test(
      segments.join("/")
    );
  }
  return /^(auth(?:\/.*)?|admin\/(?:users|roles)(?:\/[^/]+)?|audit\/events|break-glass(?:\/[^/]+(?:\/review)?)?|access\/check|system\/status|platform\/(?:outbox|files|metrics)(?:\/.*)?|files(?:\/.*)?|outbox(?:\/.*)?|master\/letterhead|master\/(?:organization\/(?:facilities|units|rooms|beds|warehouses|service-classes)|catalogs)(?:\/[^/]+(?:\/(?:submit|approve|revise))?)?|pharmacy\/formulary(?:\/[^/]+(?:\/(?:submit|approve|revise))?)?|people\/(?:staff|assignments|credentials|privileges)(?:\/[^/]+(?:\/(?:submit|approve|revoke))?)?|people\/privilege-check|governance\/documents(?:\/[^/]+(?:\/(?:submit|approve|publish|retire|revisions|snapshot))?)?|quality\/cases(?:\/[^/]+(?:\/assign)?)?)$/.test(
    segments.join("/")
  );
}

/** TRUSTED_PROXY_HOPS: reverse proxies (such as Caddy) in front of Next.js, 0–5. Anything else means none. */
export function trustedProxyHops(value: string | undefined): number {
  return value && /^[0-5]$/.test(value) ? Number(value) : 0;
}

/**
 * Browser address for the API's login limits. Each trusted proxy appends the
 * address it received from, so the entry `hops` from the right was written by
 * the outermost trusted proxy; anything further left came from the browser.
 */
export function forwardedClientIP(header: string | null, hops: number): string | undefined {
  if (!header || !Number.isInteger(hops) || hops < 1) return undefined;
  const entries = header.split(",").map(s => s.trim());
  const candidate = entries[entries.length - hops];
  return candidate && isIP(candidate) ? candidate : undefined;
}

export function sessionCookieOnly(header: string | null): string {
  return (
    header
      ?.split(";")
      .map(s => s.trim())
      .find(s => s.startsWith("aluraya_session=")) ?? ""
  );
}

export async function boundedBody(
  stream: ReadableStream<Uint8Array> | null,
  limit: number
): Promise<Uint8Array | undefined> {
  if (!stream) return undefined;
  const reader = stream.getReader();
  const chunks: Uint8Array[] = [];
  let size = 0;
  try {
    for (;;) {
      const { value, done } = await reader.read();
      if (done) break;
      size += value.byteLength;
      if (size > limit) {
        await reader.cancel();
        throw new RangeError("Request too large");
      }
      chunks.push(value);
    }
  } finally {
    reader.releaseLock();
  }
  const result = new Uint8Array(size);
  let offset = 0;
  for (const chunk of chunks) {
    result.set(chunk, offset);
    offset += chunk.byteLength;
  }
  return result;
}
