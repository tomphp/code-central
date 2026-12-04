// Focus Mode: one Focus Item at a time from Needs Me, filling the window
// with no nav, list or side pane. A view over the Focus session, which
// picks what to show and notes what happened to the item on screen; the
// data comes from live.tsx, as the Inbox's does. FocusBody lays it out. It
// never closes by itself.
import { useEffect, useState } from "react";
import type { Api } from "../api/api";
import type { FocusClear } from "../api/types";
import { shortOf } from "../inbox/ShortId";
import type { InboxData } from "../live";
import { useNeedsMe } from "../needsme/context";
import { useProjectScope } from "../projectScope";
import type { UiLocation } from "../url";
import { ActivityDashboard } from "./ActivityDashboard";
import { FocusBody } from "./FocusBody";
import { rowIsAbout, useFocusSession } from "./session";

export interface FocusProps {
  api: Api;
  now: Date;
  data?: InboxData;
  // focusClear is what to show when nothing needs the human: All clear,
  // or the Activity Dashboard.
  focusClear: FocusClear;
  loc: UiLocation;
  navigate(patch: Partial<UiLocation>): void;
  // replace changes the address without a history entry, to drop the
  // ticket= link once applied.
  replace(patch: Partial<UiLocation>): void;
}

export function Focus({ api, now, data, focusClear, loc, navigate, replace }: FocusProps) {
  // The session lives for this visit only: leaving Focus Mode or reloading
  // forgets its skips.
  const { project } = useProjectScope();
  const needsMe = useNeedsMe();
  // The ticket= link starts the visit on its Ticket; the address loses it
  // once the data is in, so a reload doesn't apply it again.
  const [startOn] = useState(loc.ticket);
  const session = useFocusSession({ api, project, startOn });
  const { say } = session;
  useEffect(() => {
    const ticket = loc.ticket;
    if (!data || !ticket) return;
    replace({ ticket: undefined });
    if (!needsMe.focusItems({ project }).some((row) => rowIsAbout(row, ticket))) {
      say(`${project ? shortOf(ticket) : ticket} needs nothing from you now`);
    }
  }, [data, loc.ticket, project, needsMe, replace, say]);
  const dashboard =
    data && focusClear === "activity_dashboard" ? (
      <ActivityDashboard api={api} now={now} data={data} loc={loc} navigate={navigate} />
    ) : undefined;

  return <FocusBody api={api} now={now} data={data} session={session} dashboard={dashboard} loc={loc} project={project} navigate={navigate} />;
}
