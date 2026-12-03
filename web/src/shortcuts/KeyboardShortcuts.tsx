// KeyboardShortcuts hosts the Keyboard shortcuts at the App's root: it owns
// their one keydown listener and the pending sequence, runs the go-tos, and
// runs what the controls showing register through useShortcutHandlers.
import { createContext, useCallback, useContext, useEffect, useMemo, useRef, type ReactNode } from "react";
import type { UiLocation } from "../url";
import { goToPatch, type GoTo } from "./goTo";
import { mayShortcutAct } from "./mayAct";
import { readKey, type Pending } from "./sequence";
import type { ShortcutAction } from "./table";

export type ShortcutHandlers = Partial<Record<ShortcutAction, () => void>>;

const ShortcutsContext = createContext<(handlers: ShortcutHandlers) => () => void>(() => () => {});

// useShortcutHandlers runs handlers on their Keyboard shortcuts while the
// caller is mounted; handlers must keep their identity between renders.
export function useShortcutHandlers(handlers: ShortcutHandlers) {
  const register = useContext(ShortcutsContext);
  useEffect(() => register(handlers), [register, handlers]);
}

export interface KeyboardShortcutsProps {
  loc: UiLocation;
  navigate(patch: Partial<UiLocation>): void;
  children: ReactNode;
}

export function KeyboardShortcuts({ loc, navigate, children }: KeyboardShortcutsProps) {
  const handlers = useRef(new Map<ShortcutAction, () => void>());
  const register = useCallback((more: ShortcutHandlers) => {
    const entries = Object.entries(more) as [ShortcutAction, () => void][];
    entries.forEach(([action, run]) => handlers.current.set(action, run));
    return () => entries.forEach(([action, run]) => handlers.current.get(action) === run && handlers.current.delete(action));
  }, []);
  useShortcutKeys(handlers.current);

  const goTos = useMemo(() => goToHandlers(loc, navigate), [loc, navigate]);
  useEffect(() => register(goTos), [register, goTos]);

  return <ShortcutsContext.Provider value={register}>{children}</ShortcutsContext.Provider>;
}

function goToHandlers(loc: UiLocation, navigate: (patch: Partial<UiLocation>) => void): ShortcutHandlers {
  const go = (to: GoTo) => () => {
    const patch = goToPatch(loc, to);
    if (patch) navigate(patch);
  };
  return {
    "go-inbox": go("go-inbox"),
    "go-requirements": go("go-requirements"),
    "go-tickets": go("go-tickets"),
    "go-board": go("go-board"),
    "go-activity": go("go-activity"),
    "go-focus": go("go-focus"),
  };
}

// MODIFIERS are keys pressed on their own to modify another, as Shift for
// `?`; they are no key of a sequence.
const MODIFIERS = new Set(["Shift", "Control", "Alt", "Meta", "CapsLock"]);

function useShortcutKeys(handlers: Map<ShortcutAction, () => void>) {
  useEffect(() => {
    let pending: Pending | undefined;
    const onKey = (e: KeyboardEvent) => {
      if (MODIFIERS.has(e.key) || !mayShortcutAct(e)) return;
      const read = readKey(pending, e.key, e.timeStamp);
      pending = read.pending;
      const run = read.action && handlers.get(read.action);
      if (!run) return;
      e.preventDefault();
      run();
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [handlers]);
}
