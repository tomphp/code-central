// The Remembered list: the Inbox list the human last picked, kept per
// browser. Where localStorage is unavailable, Needs Me.
import { STATES, type State } from "../api/types";
import type { List, UiLocation } from "../url";

const KEY = "code-central.inbox.list";

export interface PickedList {
  list?: List;
  state?: State;
}

const NEEDS_ME = "needs-me";

function token({ list, state }: PickedList): string {
  return state ?? list ?? NEEDS_ME;
}

function parse(value: string | null): PickedList {
  if (value === "tickets" || value === "requirements") return { list: value };
  const state = STATES.find((s) => s === value);
  return state ? { state } : {};
}

export function storedList(): PickedList {
  try {
    return parse(localStorage.getItem(KEY));
  } catch {
    return {};
  }
}

export function storeList(pick: PickedList): void {
  try {
    localStorage.setItem(KEY, token(pick));
  } catch {
    // The pick then lasts only as long as the URL.
  }
}

// backPatch is the change a view's Back button makes: to where loc says it
// came from, else to the Remembered list.
export function backPatch(loc: UiLocation): Partial<UiLocation> {
  return loc.back ?? rememberedListPatch(loc);
}

// rememberedListPatch is the change to loc that opens the Inbox on the
// Remembered list, in loc's Project and grouping, with nothing selected.
export function rememberedListPatch(loc: UiLocation): Partial<UiLocation> {
  const { list, state } = storedList();
  return {
    view: "inbox",
    project: loc.project,
    group: loc.group,
    list,
    state,
    requirement: undefined,
    ticket: undefined,
    open: undefined,
  };
}
