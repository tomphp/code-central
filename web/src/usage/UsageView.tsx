// Usage (Spec code-central-201): what agents have consumed in one
// Project, or in all of them, over the last 7, 30 or 90 days, in four
// tabs in this order (Spec code-central-752): Token usage, a bar per day
// filtered by kind of session; Context Size, each kind of session's peaks
// and then the recent sessions, each a main session with its Subagents
// nested under it, each linking to its Ticket and opening its Session
// popup; the Code Central calls table, one row per MCP operation,
// sortable by each column; and Storage (Spec code-central-1032), the
// Store, each Project's records, the memory and the services. The scope
// and range in the header apply to every tab but Storage, which the scope
// narrows to its Project's counts and which hides the range. Storage
// loads each time it is opened, never on switching Project, and never
// live. The open tab is in the address as tab= (none = Token usage),
// and so is the open session, whose Session popup shows over the Context
// Size tab whatever tab= says. ×, Escape or a click outside closes it to
// Usage as it was, on the Context Size tab. Usage loads when opened and
// whenever its scope or range changes, never on switching tab or opening
// a session, and never live. Back returns to the view it was opened from.
// The page below the header is UsageBody.
import { useState } from "react";
import { ProjectPicker } from "../controls/ProjectPicker";
import { useProjectScope } from "../projectScope";
import { ViewHeader } from "../controls/ViewHeader";
import { sessionKey, USAGE_DAYS, type ProjectRow, type UsageDays } from "../api/types";
import { useStorage, useUsage } from "../live";
import { USAGE_TABS, type UiLocation } from "../url";
import { backPatch } from "../inbox/rememberedList";
import { SessionPopup } from "./SessionPopup";
import { DEFAULT_SORT, nextSort, UsageBody } from "./UsageBody";
import { Button } from "../controls/Button";
import { backLabel } from "../controls/backLabel";
import { projectName } from "../controls/ProjectName";
import "./usage.css";
import { Select } from "../controls/Select";
import { PhoneHead } from "../phone/PhoneHead";
import { usePhoneLayout } from "../phone/phoneLayout";
import { ProjectPickerButton } from "../phone/ProjectPickerButton";

export interface UsageViewProps {
  // projects are every Project, Archived ones too, for the scope picker.
  projects?: ProjectRow[];
  loc: UiLocation;
  navigate(patch: Partial<UiLocation>): void;
  // now is the clock the Storage tab's service renewals are measured against.
  now: Date;
}

export function UsageView({ projects = [], loc, navigate, now }: UsageViewProps) {
  const { project, sole, resolved } = useProjectScope();
  const days = loc.days ?? USAGE_DAYS[0];
  // A session in the address opens over the Context Size tab, whatever tab= says.
  const tab = loc.session ? "context" : (loc.tab ?? USAGE_TABS[0]);
  const usage = useUsage(resolved ? { project, days } : undefined);
  const storage = useStorage(tab === "storage");
  const [sort, setSort] = useState(DEFAULT_SORT);
  const scopeName = project ? projectName(projects, project) : "All Projects";
  const onPhone = usePhoneLayout();
  const rangeSelect = (
    <label>
      <span className="view-picker-label">Range</span>
      <Select
        value={String(days)}
        onChange={(v) => navigate({ days: Number(v) as UsageDays })}
        options={USAGE_DAYS.map((d) => ({ value: String(d), label: `Last ${d} days` }))}
      />
    </label>
  );

  return (
    <main aria-label="Usage" className="usage view-shell">
      {onPhone ? (
        <PhoneHead
          title="Usage"
          picker={<ProjectPickerButton projects={projects} project={project} navigate={navigate} />}
          controls={tab !== "storage" ? { label: "Range", content: rangeSelect } : undefined}
        />
      ) : (
        <ViewHeader
          title="Usage"
          left={
            <>
              <ProjectPicker projects={projects} value={project} withoutAll={sole} onChange={(project) => navigate({ project })} />
              {tab !== "storage" && rangeSelect}
            </>
          }
          right={<Button onClick={() => navigate(backPatch(loc))}>{backLabel(loc)}</Button>}
        />
      )}
      <UsageBody
        data={usage.data}
        error={usage.error?.message}
        days={days}
        scopeName={scopeName}
        here={loc}
        projectName={(key) => projectName(projects, key)}
        navigate={navigate}
        sort={sort}
        onSort={(key) => setSort((s) => nextSort(s, key))}
        tab={tab}
        storage={storage.data}
        storageError={storage.error?.message}
        project={project}
        now={now}
        // The Session popup covers the tabs, but a switch under it would close
        // the session too, since it shows over Context Size only.
        onTab={(to) => {
          if (to !== tab) navigate({ tab: to, session: undefined });
        }}
      />
      {loc.session && (
        <SessionPopup
          // Keyed so another session, such as a Subagent's parent, starts from nothing.
          key={sessionKey(loc.session)}
          session={loc.session}
          here={loc}
          navigate={navigate}
          // It closes to the Context Size tab it showed over, though the address may have left the tab out.
          onClose={() => navigate({ session: undefined, tab: "context" })}
        />
      )}
    </main>
  );
}
