import type { Api } from "../api/api";
import type { RecordKind, SearchHit } from "../api/types";
import type { UiLocation } from "../url";

// SEARCH_DEBOUNCE_MS is how long the palette waits after a keystroke, or
// after the Search Index answers that it is still building, before it
// searches.
export const SEARCH_DEBOUNCE_MS = 150;

// exactIdOf is the full ID query names when it reads as one: a number or
// #number in project, or a full ID in any case. Undefined otherwise, or
// for a bare number with no Project to put it in.
export function exactIdOf(query: string, project: string | undefined): string | undefined {
  const q = query.trim();
  const n = /^#?(\d+)$/.exec(q)?.[1];
  if (n) return project && `${project}-${n}`;
  return /^[a-z0-9][a-z0-9._-]*-\d+$/i.test(q) ? q.toLowerCase() : undefined;
}

// openPatch opens id in the Inbox, as the kind given, or else as an ID
// Link does, the Inbox working out its kind.
export function openPatch(loc: UiLocation, id: string, kind?: RecordKind): Partial<UiLocation> {
  return {
    view: "inbox",
    project: loc.project && id.slice(0, id.lastIndexOf("-")),
    open: kind ? undefined : id,
    requirement: kind === "spec" ? id : undefined,
    ticket: kind === "ticket" ? id : undefined,
  };
}

// searchProjects searches each of projects: one Project's Hits as they
// rank, several Projects' Exact Hits first and then their other Hits taken
// in turn, each Project's best before any's next.
export async function searchProjects(api: Api, projects: string[], query: string): Promise<SearchHit[]> {
  const lists = await Promise.all(projects.map(async (p) => (await api.search(p, query)).hits));
  const exact = lists.flatMap((hits) => hits.filter((h) => h.exact));
  const ranked = lists.map((hits) => hits.filter((h) => !h.exact));
  const longest = Math.max(0, ...ranked.map((hits) => hits.length));
  const turns = Array.from({ length: longest }, (_, i) => ranked.flatMap((hits) => hits[i] ?? []));
  return [...exact, ...turns.flat()];
}
