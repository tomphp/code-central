// The search palette (Spec code-central-1387): a query field over the
// search operation, its Hits listed as they rank. Up and Down move the
// selection, Enter opens it, and an Exact ID opens on Enter at once.
import { Fragment, useEffect, useRef, useState } from "react";
import { Modal } from "../controls/Modal";
import { StateChip } from "../controls/StateChip";
import { ApiError, type RecordKind, type SearchHit } from "../api/types";
import { useApi } from "../live";
import { exactIdOf, SEARCH_DEBOUNCE_MS, searchProjects } from "./query";

export interface SearchPaletteProps {
  // projects are the Projects searched; project is the current one, which
  // a bare number names an ID in.
  projects: string[];
  project?: string;
  onOpen(id: string, kind?: RecordKind): void;
  onClose(): void;
}

type Answer = { query: string } & ({ hits: SearchHit[] } | { building: true } | { error: string });

export function SearchPalette({ projects, project, onOpen, onClose }: SearchPaletteProps) {
  const api = useApi();
  const [query, setQuery] = useState("");
  const [answer, setAnswer] = useState<Answer>();
  const [selected, setSelected] = useState(0);
  const [retries, setRetries] = useState(0);
  const enterPending = useRef(false);
  const open = useRef(onOpen);
  open.current = onOpen;
  const q = query.trim();

  useEffect(() => {
    if (!q) return;
    let live = true;
    const timer = setTimeout(() => {
      searchProjects(api, projects, q).then(
        (hits) => {
          if (!live) return;
          if (enterPending.current && hits[0]) open.current(hits[0].id, hits[0].kind);
          setAnswer({ query: q, hits });
          setSelected(0);
        },
        (e: unknown) => {
          if (!live) return;
          if (e instanceof ApiError && e.code === "index_building") {
            setAnswer({ query: q, building: true });
            setRetries((n) => n + 1);
          } else setAnswer({ query: q, error: e instanceof Error ? e.message : String(e) });
        },
      );
    }, SEARCH_DEBOUNCE_MS);
    return () => {
      live = false;
      clearTimeout(timer);
    };
  }, [api, projects, q, retries]);

  const shown = q ? answer : undefined;
  const hits = shown && "hits" in shown ? shown.hits : [];
  const current = shown?.query === q && "hits" in shown;

  const onKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      const step = e.key === "ArrowDown" ? 1 : -1;
      setSelected((i) => Math.min(Math.max(i + step, 0), Math.max(hits.length - 1, 0)));
    } else if (e.key === "Enter") {
      e.preventDefault();
      const hit = current ? hits[selected] : undefined;
      const id = exactIdOf(q, project);
      if (hit) onOpen(hit.id, hit.kind);
      else if (!current && id) onOpen(id);
      else if (!current && q) enterPending.current = true;
    }
  };

  return (
    <Modal label="Search" onClose={onClose}>
      <div className="search-palette">
        <input
          className="search-query"
          role="combobox"
          aria-label="Search"
          aria-expanded={hits.length > 0}
          aria-controls="search-hits"
          aria-activedescendant={hits.length > 0 ? `search-hit-${selected}` : undefined}
          autoFocus
          autoComplete="off"
          placeholder="Search Specs and Tickets"
          value={query}
          onChange={(e) => {
            enterPending.current = false;
            setQuery(e.target.value);
          }}
          onKeyDown={onKeyDown}
        />
        {shown && "building" in shown && <p className="search-note">The Search Index is still building</p>}
        {shown && "error" in shown && <p role="alert" className="warning">{shown.error}</p>}
        {current && hits.length === 0 && <p className="search-note">No Specs or Tickets match</p>}
        <ul id="search-hits" role="listbox" aria-label="Search results" className="search-hits">
          {hits.map((h, i) => (
            <HitRow key={h.id} id={`search-hit-${i}`} hit={h} selected={i === selected} onPoint={() => setSelected(i)} onOpen={() => onOpen(h.id, h.kind)} />
          ))}
        </ul>
      </div>
    </Modal>
  );
}

interface HitRowProps {
  id: string;
  hit: SearchHit;
  selected: boolean;
  onPoint(): void;
  onOpen(): void;
}

function HitRow({ id, hit, selected, onPoint, onOpen }: HitRowProps) {
  return (
    <li id={id} role="option" aria-selected={selected} className="search-hit" onMouseMove={onPoint} onClick={onOpen}>
      <div className="search-hit-head">
        <span className="search-kind">{hit.kind === "spec" ? "Spec" : "Ticket"}</span>
        <span className="search-id">{hit.id}</span>
        <span className="search-title">{hit.title}</span>
        {hit.state ? <StateChip state={hit.state} /> : hit.finished && <span className="search-finished">finished</span>}
      </div>
      <div className="search-hit-detail">
        {hit.spec_title && <span className="search-spec">{hit.spec_title}</span>}
        <span className="search-field">{hit.field}</span>
        <span className="search-snippet">
          {hit.snippet.map((s, i) => (s.match ? <mark key={i}>{s.text}</mark> : <Fragment key={i}>{s.text}</Fragment>))}
        </span>
      </div>
    </li>
  );
}
