// The Keyboard shortcuts: the one table the host's sequence reader reads
// and the Keyboard shortcuts popup lists.

export type ShortcutAction = "go-inbox" | "go-requirements" | "go-tickets" | "go-board" | "go-activity" | "go-focus" | "project-picker";

export interface Shortcut {
  // keys is the key, or the two keys in order, that run action.
  keys: readonly string[];
  action: ShortcutAction;
  does: string;
  group: "Go to" | "Project";
}

// SHORTCUTS are every Keyboard shortcut, in the order the popup lists them.
export const SHORTCUTS: readonly Shortcut[] = [
  { keys: ["g", "i"], action: "go-inbox", does: "Inbox", group: "Go to" },
  { keys: ["g", "r"], action: "go-requirements", does: "Requirements view", group: "Go to" },
  { keys: ["g", "t"], action: "go-tickets", does: "All Tickets view", group: "Go to" },
  { keys: ["g", "b"], action: "go-board", does: "Board view", group: "Go to" },
  { keys: ["g", "a"], action: "go-activity", does: "Activity view", group: "Go to" },
  { keys: ["g", "f"], action: "go-focus", does: "Focus Mode", group: "Go to" },
  { keys: ["p"], action: "project-picker", does: "Choose a Project", group: "Project" },
];

// keysOf is how action's keys are written, as its hint and aria-keyshortcuts show them.
export function keysOf(action: ShortcutAction): string {
  return SHORTCUTS.find((s) => s.action === action)!.keys.join(" ");
}
