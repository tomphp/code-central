// `p`: the Project picker popup over the views with a Project picker or
// Project filters, choosing the Project of the view showing.
import { useMemo, useState } from "react";
import type { ProjectRow } from "../api/types";
import { ProjectPickerPopup } from "../controls/ProjectPickerPopup";
import { useProjectScope } from "../projectScope";
import type { UiLocation, View } from "../url";
import { useShortcutHandlers, type ShortcutHandlers } from "./KeyboardShortcuts";

const PICKER_VIEWS: readonly View[] = ["inbox", "focus", "board", "activity", "ci", "usage"];

export interface ProjectPickerKeyProps {
  // view is the view showing; p opens the popup only on one in PICKER_VIEWS.
  view: View;
  navigate(patch: Partial<UiLocation>): void;
  // projects is undefined until the Project list loads.
  projects?: ProjectRow[];
}

export function ProjectPickerKey({ view, navigate, projects }: ProjectPickerKeyProps) {
  const [open, setOpen] = useState(false);
  const { project, sole } = useProjectScope();
  const available = !!projects && PICKER_VIEWS.includes(view);
  const handlers = useMemo<ShortcutHandlers>(() => (available ? { "project-picker": () => setOpen(true) } : {}), [available]);
  useShortcutHandlers(handlers);

  if (!open || !projects) return null;
  return (
    <ProjectPickerPopup
      projects={projects}
      value={project}
      withoutAll={sole}
      onClose={() => setOpen(false)}
      onChoose={(key) => {
        setOpen(false);
        navigate({ project: key });
      }}
    />
  );
}
