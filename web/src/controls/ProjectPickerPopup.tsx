// The Project picker popup that `p` opens (Spec code-central-1420): the
// Project picker's list in a popup, under a filter box that matches a
// Project's name and key. Up and Down move the active entry, Enter chooses it.
import { useEffect, useId, useRef, useState, type KeyboardEvent } from "react";
import type { ProjectRow } from "../api/types";
import { inOrder, pickerEntries, PickerEntryLabel, type PickerEntry, type PickerGroups } from "./ProjectPicker";
import { PopupShell } from "./PopupShell";

export interface ProjectPickerPopupProps {
  projects: ProjectRow[];
  // value is the current Project's key, undefined for All Projects.
  value?: string;
  // withoutAll drops the All Projects choice, while there is a Sole Project.
  withoutAll?: boolean;
  // onChoose is called with another Project than value, undefined for All Projects.
  onChoose(key: string | undefined): void;
  onClose(): void;
}

export function ProjectPickerPopup({ projects, value, withoutAll, onChoose, onClose }: ProjectPickerPopupProps) {
  const listId = useId();
  const [query, setQuery] = useState("");
  const groups = filtered(pickerEntries(projects, value, withoutAll), query);
  const entries = inOrder(groups);
  const [active, setActive] = useState(() => Math.max(entries.findIndex((e) => e.key === value), 0));
  const optionId = (i: number) => `${listId}-${i}`;

  const choose = (e: PickerEntry) => (e.key === value ? onClose() : onChoose(e.key));
  const onKeyDown = (e: KeyboardEvent) => {
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      const step = e.key === "ArrowDown" ? 1 : -1;
      setActive((i) => Math.min(Math.max(i + step, 0), Math.max(entries.length - 1, 0)));
    } else if (e.key === "Enter" && !e.nativeEvent.isComposing && entries[active]) {
      e.preventDefault();
      choose(entries[active]);
    }
  };

  const option = (e: PickerEntry) => {
    const i = entries.indexOf(e);
    return <Option key={e.key ?? ""} id={optionId(i)} entry={e} active={i === active} current={e.key === value} onPoint={() => setActive(i)} onChoose={() => choose(e)} />;
  };

  return (
    <PopupShell title="Choose a Project" size="narrow" onClose={onClose}>
      <div className="project-popup">
        <input
          className="project-popup-filter"
          role="combobox"
          aria-label="Filter Projects"
          aria-expanded={entries.length > 0}
          aria-controls={listId}
          aria-activedescendant={entries[active] ? optionId(active) : undefined}
          autoFocus
          autoComplete="off"
          placeholder="Filter by name or key"
          value={query}
          onChange={(e) => {
            setQuery(e.target.value);
            setActive(0);
          }}
          onKeyDown={onKeyDown}
        />
        {entries.length === 0 && <p className="project-popup-note">No Projects match</p>}
        <div id={listId} role="listbox" aria-label="Projects" className="project-popup-list">
          {[...groups.all, ...groups.current].map(option)}
          {groups.archived.length > 0 && (
            <div role="group" aria-labelledby={`${listId}-archived`}>
              <div className="popover-heading" id={`${listId}-archived`}>
                Archived
              </div>
              {groups.archived.map(option)}
            </div>
          )}
          {groups.unknown.map(option)}
        </div>
      </div>
    </PopupShell>
  );
}

// filtered keeps the entries whose name or key holds query, case-insensitively.
function filtered(groups: PickerGroups, query: string): PickerGroups {
  const q = query.trim().toLowerCase();
  const matches = (e: PickerEntry) => e.name.toLowerCase().includes(q) || !!e.key?.toLowerCase().includes(q);
  const keep = (entries: PickerEntry[]) => entries.filter(matches);
  return { all: keep(groups.all), current: keep(groups.current), archived: keep(groups.archived), unknown: keep(groups.unknown) };
}

interface OptionProps {
  id: string;
  entry: PickerEntry;
  active: boolean;
  current: boolean;
  onPoint(): void;
  onChoose(): void;
}

// Option is one entry, scrolled into view as it becomes active.
function Option({ id, entry, active, current, onPoint, onChoose }: OptionProps) {
  const row = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (active) row.current?.scrollIntoView?.({ block: "nearest" });
  }, [active]);
  return (
    <div ref={row} id={id} role="option" aria-selected={current} className={active ? "active" : undefined} onMouseMove={onPoint} onClick={onChoose}>
      <PickerEntryLabel entry={entry} />
      <span className="check" aria-hidden="true">
        {current ? "✓" : ""}
      </span>
    </div>
  );
}
