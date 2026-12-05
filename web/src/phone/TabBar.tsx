// The Tab bar: the phone's bottom navigation on every view, Focus with the
// Needs Me count, the Inbox, and More, whose sheet reaches the other views.
import { useState } from "react";
import { More, Station, Tray } from "../controls/Icon";
import { rememberedListPatch } from "../inbox/rememberedList";
import { useNeedsMe } from "../needsme/context";
import { useProjectScope } from "../projectScope";
import { clickTo, hrefFor, type UiLocation } from "../url";
import { MoreSheet } from "./MoreSheet";
import "./phone.css";

// TabBarProps carry the address, which the tabs' links keep, and how to move.
export interface TabBarProps {
  loc: UiLocation;
  navigate(patch: Partial<UiLocation>): void;
}

type Tab = "focus" | "inbox" | "more";

// tabOf is the tab a view sits under: every view but Focus and the Inbox is
// reached through More.
const tabOf = (view: UiLocation["view"]): Tab => (view === "focus" || view === "inbox" ? view : "more");

// TabBar is the Tab bar, its current tab marked, the Needs Me count of the
// Project in scope on Focus.
export function TabBar({ loc, navigate }: TabBarProps) {
  const [moreOpen, setMoreOpen] = useState(false);
  const { project } = useProjectScope();
  const count = useNeedsMe().count(project);
  const current = (tab: Tab) => (tabOf(loc.view) === tab ? "page" : undefined);
  const inbox: Partial<UiLocation> = loc.view === "inbox" ? { view: "inbox" } : rememberedListPatch(loc);

  return (
    <>
      <nav aria-label="Tab bar" className="tab-bar">
        <a href={hrefFor({ ...loc, view: "focus" })} onClick={clickTo(navigate, { view: "focus" })} aria-current={current("focus")}>
          <Station size={20} />
          <span>Focus</span> {count > 0 && <span className="tab-bar-count">{count}</span>}
        </a>
        <a href={hrefFor({ ...loc, ...inbox })} onClick={clickTo(navigate, inbox)} aria-current={current("inbox")}>
          <Tray size={20} />
          <span>Inbox</span>
        </a>
        <button type="button" onClick={() => setMoreOpen(true)} aria-current={current("more")}>
          <More size={20} />
          <span>More</span>
        </button>
      </nav>
      {moreOpen && <MoreSheet loc={loc} navigate={navigate} project={project} onClose={() => setMoreOpen(false)} />}
    </>
  );
}
