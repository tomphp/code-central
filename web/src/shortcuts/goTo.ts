import { activityPatch, boardPatch, type UiLocation } from "../url";
import type { ShortcutAction } from "./table";

export type GoTo = Extract<ShortcutAction, `go-${string}`>;

// goToPatch is the change to loc that a go-to makes, keeping loc's Project
// as that view's link does, or none when loc is already its view and list.
export function goToPatch(loc: UiLocation, to: GoTo): Partial<UiLocation> | undefined {
  const inbox = loc.view === "inbox" && !loc.state;
  switch (to) {
    case "go-inbox":
      return inbox && !loc.list ? undefined : { view: "inbox", list: undefined, state: undefined };
    case "go-requirements":
      return inbox && loc.list === "requirements" ? undefined : { view: "inbox", list: "requirements", state: undefined };
    case "go-tickets":
      return inbox && loc.list === "tickets" ? undefined : { view: "inbox", list: "tickets", state: undefined };
    case "go-board":
      return loc.view === "board" ? undefined : boardPatch(loc);
    case "go-activity":
      return loc.view === "activity" ? undefined : activityPatch(loc);
    case "go-focus":
      return loc.view === "focus" ? undefined : { view: "focus" };
  }
}
