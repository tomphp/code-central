// The Inbox's last grouping of a State list, kept per browser and shared
// with the Board view. With newPreference.ts and rememberedList.ts, the only
// places the UI touches localStorage; where it is unavailable, By Ticket.
import { FINISHED, STATES, type State } from "../api/types";

const KEY = "code-central.inbox.group";

export type Group = "spec" | "ticket";

export function storedGroup(): Group {
  try {
    return localStorage.getItem(KEY) === "spec" ? "spec" : "ticket";
  } catch {
    return "ticket";
  }
}

export function storeGroup(group: Group): void {
  try {
    localStorage.setItem(KEY, group);
  } catch {
    // The choice then lasts only as long as the URL.
  }
}

// Show finished is kept beside the grouping: on only once chosen.
const FINISHED_KEY = "code-central.inbox.finished";

export function storedFinished(): boolean {
  try {
    return localStorage.getItem(FINISHED_KEY) === "1";
  } catch {
    return false;
  }
}

export function storeFinished(on: boolean): void {
  try {
    localStorage.setItem(FINISHED_KEY, on ? "1" : "0");
  } catch {
    // The choice then lasts only as long as the URL.
  }
}

// The Board's hidden columns are kept beside them too, comma-separated;
// none stored is undefined, for the Board's default, and an empty value is
// every column shown.
const HIDDEN_KEY = "code-central.board.hide";

export function storedHidden(): State[] | undefined {
  try {
    const hidden = localStorage.getItem(HIDDEN_KEY)?.split(",");
    return hidden && STATES.filter((s) => hidden.includes(s));
  } catch {
    return undefined;
  }
}

export function storeHidden(hidden: readonly State[]): void {
  try {
    localStorage.setItem(HIDDEN_KEY, hidden.join(","));
  } catch {
    // The choice then lasts only as long as the URL.
  }
}

// hiddenColumns is the Board's hidden columns in effect: the address's
// hide, else the browser's last pick, else Done and Cancelled.
export function hiddenColumns(hide?: readonly State[]): readonly State[] {
  return hide ?? storedHidden() ?? FINISHED;
}

// Whether the Board shows its Needs Me column is kept beside them: off
// unless chosen, and none stored is undefined.
const NEEDS_KEY = "code-central.board.needs";

export function storedNeedsMe(): boolean | undefined {
  try {
    const on = localStorage.getItem(NEEDS_KEY);
    return on === null ? undefined : on === "1";
  } catch {
    return undefined;
  }
}

export function storeNeedsMe(on: boolean): void {
  try {
    localStorage.setItem(NEEDS_KEY, on ? "1" : "0");
  } catch {
    // The choice then lasts only as long as the URL.
  }
}

// needsMeColumn is whether the Board shows its Needs Me column: the
// address's needs, else the browser's last pick, else off.
export function needsMeColumn(needs?: boolean): boolean {
  return needs ?? storedNeedsMe() ?? false;
}
