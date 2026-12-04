// The Keyboard shortcuts: the one table the host's sequence reader reads
// and the Keyboard shortcuts popup lists.

export type ShortcutAction =
  | "go-inbox"
  | "go-requirements"
  | "go-tickets"
  | "go-board"
  | "go-activity"
  | "go-focus"
  | "project-picker"
  | "shortcuts-popup"
  | "new-requirement"
  | "new-map"
  | "new-small-change"
  | "new-bug";

export interface Shortcut {
  // keys is the key, or the two keys in order, that run action.
  keys: readonly string[];
  action: ShortcutAction;
  does: string;
  group: "Go to" | "New" | "Other";
}

// SHORTCUTS are every Keyboard shortcut, in the order the popup lists them.
export const SHORTCUTS: readonly Shortcut[] = [
  { keys: ["g", "i"], action: "go-inbox", does: "Inbox", group: "Go to" },
  { keys: ["g", "r"], action: "go-requirements", does: "Requirements view", group: "Go to" },
  { keys: ["g", "t"], action: "go-tickets", does: "All Tickets view", group: "Go to" },
  { keys: ["g", "b"], action: "go-board", does: "Board view", group: "Go to" },
  { keys: ["g", "a"], action: "go-activity", does: "Activity view", group: "Go to" },
  { keys: ["g", "f"], action: "go-focus", does: "Focus Mode", group: "Go to" },
  { keys: ["n", "r"], action: "new-requirement", does: "New Requirement", group: "New" },
  { keys: ["n", "m"], action: "new-map", does: "New Map", group: "New" },
  { keys: ["n", "s"], action: "new-small-change", does: "New Small Change", group: "New" },
  { keys: ["n", "b"], action: "new-bug", does: "New Bug", group: "New" },
  { keys: ["p"], action: "project-picker", does: "Choose a Project", group: "Other" },
  { keys: ["?"], action: "shortcuts-popup", does: "Keyboard shortcuts", group: "Other" },
];

// POPUP_CHORDS are the keys every free-text popup answers to, held with ⌘ or Ctrl.
export const POPUP_CHORDS: readonly { chord: string; does: string }[] = [
  { chord: "↵", does: "Submit" },
  { chord: "⇧↵", does: "Save as Draft" },
];

// keysOf is how action's keys are written, as aria-keyshortcuts and the Keyboard shortcuts popup show them.
export function keysOf(action: ShortcutAction): string {
  return SHORTCUTS.find((s) => s.action === action)!.keys.join(" ");
}
