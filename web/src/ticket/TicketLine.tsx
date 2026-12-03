// The Ticket row: the two-line row a list shows a Ticket in. Its first line
// is the Short ID, an optional Stage badge, the title, an optional State
// chip, the Link and Waiting badges, any badges the list adds, and the
// needs-you dot (none in Needs Me or Drafts); its
// second line is the latest Session Event, or the detail the list gives.
// The whole row is one link.
import type { MouseEvent, ReactNode } from "react";
import type { TicketRow } from "../api/types";
import { NeedsYouDot } from "../needsme/context";
import { StageBadge } from "../controls/StageBadge";
import { StateChip } from "../controls/StateChip";
import { ShortId } from "../inbox/ShortId";
import { RowLatestEvent } from "../LatestEvent";
import { LinkBadge } from "./LinkBadge";
import { WaitingBadge } from "./WaitingBadge";
import { PartlyLandedBadge } from "./PartlyLandedBadge";
import { VerdictChip } from "./VerdictChip";

// RowLink is what a row's link spreads on itself.
export interface RowLink {
  href: string;
  onClick(e: MouseEvent): void;
  "data-id": string;
  "aria-current"?: "true";
}

// InboxRowLinkFactory is a list's link to each of its Tickets, by ID.
export type InboxRowLinkFactory = (id: string) => RowLink;

// TicketLineTicket is what a row shows of its Ticket; a Needs Me row has
// it too.
export type TicketLineTicket = Pick<TicketRow, "id" | "title" | "state" | "link" | "waiting_for_spec" | "partly_landed" | "latest_event">;

// TicketLineProps are a Ticket row's Ticket, its link, and the parts the
// list shows.
export interface TicketLineProps {
  t: TicketLineTicket;
  link: RowLink;
  // badge is the Ticket's Stage or other kind, as a Stage badge.
  badge?: string;
  // verdict is a Bug's verdict Tag, shown as a chip after the badge.
  verdict?: string;
  // chip shows the Ticket's State, in a list of several States.
  chip?: boolean;
  // dotless leaves out the needs-you dot, as Needs Me's rows do (every
  // one needs the human) and Drafts' (they wait on no one).
  dotless?: boolean;
  // quiet dims the row, as Drafts' rows are.
  quiet?: boolean;
  // now shows the latest Session Event on the second line; detail replaces
  // it. With neither, the row is one line.
  now?: Date;
  detail?: ReactNode;
  // children are the list's own badges, after the Waiting badge.
  children?: ReactNode;
}

// TicketLine is the Ticket row.
export function TicketLine({ t, link, badge, verdict, chip, dotless, quiet, now, detail, children }: TicketLineProps) {
  return (
    <a className={quiet ? "row quiet" : "row"} {...link}>
      <span className="row-top">
        <ShortId id={t.id} />
        {badge && <StageBadge label={badge} />}
        <VerdictChip verdict={verdict} />
        <span className="row-title">{t.title}</span>
        {chip && <StateChip state={t.state} />}
        {t.link && <LinkBadge link={t.link} plain />}
        <WaitingBadge waiting={t.waiting_for_spec} />
        <PartlyLandedBadge partly={t.partly_landed} />
        {children}
        {!dotless && <NeedsYouDot id={t.id} />}
      </span>
      {detail !== undefined ? <span className="row-detail">{detail}</span> : now && <RowLatestEvent row={t} now={now} className="row-detail" />}
    </a>
  );
}

// TicketName is a Ticket's Short ID and title inline, for a list whose
// item is a button rather than a row: a Spec's Ticket list and a Map's
// nodes.
export function TicketName({ t }: { t: Pick<TicketRow, "id" | "title"> }) {
  return (
    <>
      <ShortId id={t.id} /> {t.title}
    </>
  );
}
