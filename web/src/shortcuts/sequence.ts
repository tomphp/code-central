// The Keyboard shortcuts' sequence reader: from the pending first key, a
// key and its time, the action to run, a new pending first key, or nothing.
import { SHORTCUTS, type Shortcut, type ShortcutAction } from "./table";

// SEQUENCE_TIMEOUT_MS is how long after its first key a sequence's second may come.
export const SEQUENCE_TIMEOUT_MS = 1500;

// Pending is a sequence's first key, waiting for its second, and when it came.
export interface Pending {
  key: string;
  at: number;
}

// Read is what a key comes to: an action to run, a sequence begun, or neither.
export interface Read {
  action?: ShortcutAction;
  pending?: Pending;
}

// readKey reads key, pressed at, after pending: Escape, an unknown second
// key or a late one cancels the sequence, and a late one is read on its own.
export function readKey(pending: Pending | undefined, key: string, at: number, table: readonly Shortcut[] = SHORTCUTS): Read {
  if (key === "Escape") return {};
  const keys = pending && at - pending.at <= SEQUENCE_TIMEOUT_MS ? [pending.key, key] : [key];
  const action = table.find((s) => s.keys.join(" ") === keys.join(" "))?.action;
  if (action) return { action };
  if (keys.length === 1 && table.some((s) => s.keys.length === 2 && s.keys[0] === key)) return { pending: { key, at } };
  return {};
}
