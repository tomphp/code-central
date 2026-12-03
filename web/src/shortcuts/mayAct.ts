// When a key may act as a Keyboard shortcut, one rule for them and `/`.
import { modalOpen } from "../controls/Modal";
import { isTextField } from "../focus/session";

// mayShortcutAct is whether a key may run a Keyboard shortcut, or `/` open
// Search: no popup is open, the key isn't typed into a text field or an
// open menu or listbox, no ⌘, Ctrl or Alt is held, and it isn't a repeat.
export function mayShortcutAct(e: KeyboardEvent): boolean {
  return !popupOpen() && !isTextField(e.target) && !inMenu(e.target) && !e.metaKey && !e.ctrlKey && !e.altKey && !e.repeat;
}

// popupOpen counts the Focus popup that opens by itself too, which
// modalOpen leaves out so Focus Pop-up doesn't wait on itself.
function popupOpen(): boolean {
  return modalOpen() || document.querySelector('[role="dialog"][aria-modal="true"]') !== null;
}

function inMenu(el: EventTarget | null): boolean {
  return el instanceof Element && el.closest('[role="menu"], [role="listbox"]') !== null;
}
