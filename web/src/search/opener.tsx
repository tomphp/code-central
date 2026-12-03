// What opens the search palette: the header's search box, `/` when focus
// isn't in a text field, and Cmd/Ctrl-K anywhere.
import { createContext, useContext, useEffect, useRef } from "react";
import { modalOpen } from "../controls/Modal";
import { mayShortcutAct } from "../shortcuts/mayAct";

// SearchOpenerContext opens the palette; the header's search box shows
// only under it.
export const SearchOpenerContext = createContext<(() => void) | undefined>(undefined);

// SearchBox is the header's search box, which opens the palette.
export function SearchBox() {
  const open = useContext(SearchOpenerContext);
  if (!open) return null;
  return (
    <button type="button" className="search-box" aria-label="Search" onClick={open}>
      <span>Search</span>
      <kbd>/</kbd>
    </button>
  );
}

// useSearchShortcuts calls open on `/` when a Keyboard shortcut may act,
// and on Cmd/Ctrl-K unless a modal is already open.
export function useSearchShortcuts(open: () => void) {
  const latest = useRef(open);
  latest.current = open;
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const commandK = e.key.toLowerCase() === "k" && (e.metaKey || e.ctrlKey) && !e.altKey && !e.shiftKey && !e.repeat && !modalOpen();
      const slash = e.key === "/" && mayShortcutAct(e);
      if (!commandK && !slash) return;
      e.preventDefault();
      latest.current();
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, []);
}
