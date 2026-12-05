// The More sheet: the Tab bar's full-screen list of every view it has no
// tab for, Project Options only while a Project is in scope. The phone has
// no keyboard, so Keyboard shortcuts aren't in it. Choosing one closes it,
// on the bubble so the entry's own click runs first: closing on the capture
// unmounts the entry before a real tap reaches it.
import { useContext } from "react";
import { ActivityLink } from "../activity/ActivityLink";
import { BoardLink } from "../board/BoardLink";
import { CILink } from "../ci/CILink";
import { PopupShell } from "../controls/PopupShell";
import { OptionsLink } from "../options/OptionsLink";
import { SearchOpenerContext } from "../search/opener";
import { clickTo, hrefFor, type UiLocation } from "../url";
import { UsageLink } from "../usage/UsageLink";

// MoreSheetProps carry the address the entries' links keep, how to move, and
// how to close the sheet.
export interface MoreSheetProps {
  loc: UiLocation;
  navigate(patch: Partial<UiLocation>): void;
  // project is the Project in scope; none means All Projects.
  project?: string;
  onClose(): void;
}

// MoreSheet is the More sheet, one entry per view.
export function MoreSheet({ loc, navigate, project, onClose }: MoreSheetProps) {
  const openSearch = useContext(SearchOpenerContext);
  const entry = "more-entry";
  const projectOptions = { view: "project-options" as const, project };
  return (
    <PopupShell title="More" onClose={onClose}>
      <ul className="more-sheet" onClick={onClose}>
        {openSearch && (
          <li>
            <button type="button" className={entry} onClick={openSearch}>
              Search
            </button>
          </li>
        )}
        <li>
          <BoardLink loc={loc} navigate={navigate} className={entry} />
        </li>
        <li>
          <ActivityLink loc={loc} navigate={navigate} className={entry} />
        </li>
        {project && (
          <li>
            <a href={hrefFor(projectOptions)} onClick={clickTo(navigate, projectOptions)} className={entry}>
              Project Options
            </a>
          </li>
        )}
        <li>
          <CILink loc={loc} navigate={navigate} className={entry} />
        </li>
        <li>
          <UsageLink loc={loc} navigate={navigate} className={entry} />
        </li>
        <li>
          <OptionsLink loc={loc} navigate={navigate} className={entry} />
        </li>
      </ul>
    </PopupShell>
  );
}
