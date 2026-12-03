// `?`: the Keyboard shortcuts popup, on any view.
import { useMemo, useState } from "react";
import { useShortcutHandlers, type ShortcutHandlers } from "./KeyboardShortcuts";
import { ShortcutsPopup } from "./ShortcutsPopup";

export function ShortcutsKey() {
  const [open, setOpen] = useState(false);
  const handlers = useMemo<ShortcutHandlers>(() => ({ "shortcuts-popup": () => setOpen(true) }), []);
  useShortcutHandlers(handlers);
  return open ? <ShortcutsPopup onClose={() => setOpen(false)} /> : null;
}
