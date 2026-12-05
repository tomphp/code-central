// The Activity view: the Activity Dashboard in a view of its own, opened
// from the Inbox's Admin section. It shows the dashboard whatever needs the
// human and whatever Focus Mode shows when nothing does, for one Project or
// every active one, chosen with its Projects picker. Back returns to the
// view it was opened from.
import type { Api } from "../api/api";
import { backLabel } from "../controls/backLabel";
import { Loading } from "../controls/Empty";
import { ProjectPicker } from "../controls/ProjectPicker";
import { useProjectScope } from "../projectScope";
import { ViewHeader } from "../controls/ViewHeader";
import type { ProjectRow } from "../api/types";
import { ActivityDashboard } from "../focus/ActivityDashboard";
import type { InboxData } from "../live";
import type { UiLocation } from "../url";
import { backPatch } from "../inbox/rememberedList";
import { Button } from "../controls/Button";
import { PhoneHead } from "../phone/PhoneHead";
import { usePhoneLayout } from "../phone/phoneLayout";
import { ProjectPickerButton } from "../phone/ProjectPickerButton";
import "../focus/focus.css";

export interface ActivityViewProps {
  api: Api;
  now: Date;
  data?: InboxData;
  loc: UiLocation;
  navigate(patch: Partial<UiLocation>): void;
}

export function ActivityView({ api, now, data, loc, navigate }: ActivityViewProps) {
  const { project, sole } = useProjectScope();
  const projects: ProjectRow[] = data?.projects ?? [];
  const onPhone = usePhoneLayout();

  return (
    <main aria-label="Activity" className="activity view-shell">
      {onPhone ? (
        <PhoneHead title="Activity" picker={<ProjectPickerButton projects={projects} project={project} navigate={navigate} />} />
      ) : (
        <ViewHeader
          title="Activity"
          left={<ProjectPicker projects={projects} value={project} withoutAll={sole} onChange={(project) => navigate({ project })} />}
          right={<Button onClick={() => navigate(backPatch(loc))}>{backLabel(loc)}</Button>}
        />
      )}
      {data ? <ActivityDashboard api={api} now={now} data={data} loc={loc} navigate={navigate} /> : <Loading />}
    </main>
  );
}
