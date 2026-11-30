// Auto-accept as the UI shows it (Spec code-central-536): the names of the
// Auto-accept kinds and the line a Move that an auto-accept made reads as.
import type { AutoAcceptCause, AutoAcceptKind, MoveView, TicketView } from "../api/types";

export const AUTO_ACCEPT_KIND_NAME: Record<AutoAcceptKind, string> = {
  grilling: "Grilling outcomes",
  spec: "Spec recommendation",
  tickets: "Tickets Stage",
  implementation: "Implementation results",
  merge: "Merge results",
};

export const AUTO_ACCEPT_LABEL = "auto-accept";

type MoveTicket = Pick<TicketView, "spec" | "auto_accept_kind">;

function causeText(cause: AutoAcceptCause, t: MoveTicket): string {
  switch (cause) {
    case "project":
      return t.auto_accept_kind ? `Project setting: ${AUTO_ACCEPT_KIND_NAME[t.auto_accept_kind]}` : "Project setting";
    case "ticket-label":
      return "auto-accept Label";
    case "spec-label":
      return `auto-accept Label on ${t.spec.title}`;
  }
}

// moveText is a Move's history line: "In Review → Accepted by human", and
// for an auto-accept "…, Auto-accepted (Project setting: Implementation
// results)".
export function moveText(m: MoveView, t: MoveTicket): string {
  const text = `${m.from ? `${m.from} → ` : ""}${m.to} by ${m.actor}`;
  return m.cause ? `${text}, Auto-accepted (${causeText(m.cause, t)})` : text;
}
