// The go-to Keyboard shortcuts: where each takes the human from where they are.
import { activityPatch, boardPatch, type UiLocation } from "../url";
import { SHORTCUTS, type ShortcutAction } from "./table";

export type GoTo = Extract<ShortcutAction, `go-${string}`>;

export const GO_TOS = SHORTCUTS.map((s) => s.action).filter((a): a is GoTo => a.startsWith("go-"));

// goToPatch is the change to loc that a go-to makes, keeping loc's Project
// as that view's link does, or none when loc is already its view and list.
export function goToPatch(loc: UiLocation, to: GoTo): Partial<UiLocation> | undefined {
  switch (to) {
    case "go-inbox":
      return inboxList(loc, undefined);
    case "go-requirements":
      return inboxList(loc, "requirements");
    case "go-tickets":
      return inboxList(loc, "tickets");
    case "go-board":
      return loc.view === "board" ? undefined : boardPatch(loc);
    case "go-activity":
      return loc.view === "activity" ? undefined : activityPatch(loc);
    case "go-focus":
      return loc.view === "focus" ? undefined : { view: "focus" };
  }
}

function inboxList(loc: UiLocation, list: UiLocation["list"]): Partial<UiLocation> | undefined {
  const there = loc.view === "inbox" && !loc.state && loc.list === list;
  return there ? undefined : { view: "inbox", list, state: undefined };
}
