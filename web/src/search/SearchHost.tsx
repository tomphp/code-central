// SearchHost hosts the search palette over the views: it opens from the
// header's search box, `/` and Cmd/Ctrl-K, and opening a Hit navigates to
// its page.
import { useCallback, useMemo, useState, type ReactNode } from "react";
import type { UiLocation } from "../url";
import { SearchOpenerContext, useSearchShortcuts } from "./opener";
import { SearchPalette } from "./SearchPalette";
import { openPatch } from "./query";

export interface SearchHostProps {
  loc: UiLocation;
  navigate(patch: Partial<UiLocation>): void;
  // project is the current Project, the one searched; with none, every
  // Project in active is.
  project?: string;
  active: string[];
  children: ReactNode;
}

export function SearchHost({ loc, navigate, project, active, children }: SearchHostProps) {
  const [searching, setSearching] = useState(false);
  const openSearch = useCallback(() => setSearching(true), []);
  useSearchShortcuts(openSearch);
  // Keyed on the keys, not the array, so an Inbox refetch doesn't search again.
  const activeKeys = active.join(" ");
  const projects = useMemo(() => (project ? [project] : activeKeys.split(" ").filter(Boolean)), [project, activeKeys]);

  return (
    <SearchOpenerContext.Provider value={openSearch}>
      {children}
      {searching && (
        <SearchPalette
          projects={projects}
          project={project}
          onClose={() => setSearching(false)}
          onOpen={(id, kind) => {
            setSearching(false);
            navigate(openPatch(loc, id, kind));
          }}
        />
      )}
    </SearchOpenerContext.Provider>
  );
}
