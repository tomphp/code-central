// The phone's Project picker button (Spec code-central-1446): the Project
// in scope, or All Projects, full width under a view's head; tapping it
// opens the Project picker popup, which chooses the Project of the view.
import { useState } from "react";
import type { ProjectRow } from "../api/types";
import { Caret } from "../controls/Icon";
import { ProjectPickerPopup } from "../controls/ProjectPickerPopup";
import { ProjectRibbon } from "../controls/ProjectRibbon";
import { useProjectScope } from "../projectScope";
import type { UiLocation } from "../url";
import "./projectPickerButton.css";

// ProjectPickerButtonProps: projects are those the popup lists.
export interface ProjectPickerButtonProps {
  projects: ProjectRow[];
  // project is the Project in scope, undefined for All Projects.
  project?: string;
  // withoutAll leaves All Projects out of the popup, or offers it when
  // false; left out, All Projects is left out while there is a Sole Project.
  withoutAll?: boolean;
  navigate(patch: Partial<UiLocation>): void;
}

// ProjectPickerButton names the Project in scope and opens the Project
// picker popup, whose choice navigates the view to that Project.
export function ProjectPickerButton({ projects, project, withoutAll, navigate }: ProjectPickerButtonProps) {
  const [open, setOpen] = useState(false);
  const { sole } = useProjectScope();
  const name = project ? (projects.find((p) => p.key === project)?.display_name ?? project) : "All Projects";

  return (
    <>
      <button type="button" className="phone-project-picker" aria-label={`Project: ${name}`} onClick={() => setOpen(true)}>
        {project && <ProjectRibbon projectKey={project} />}
        <span>{name}</span>
        <Caret />
      </button>
      {open && (
        <ProjectPickerPopup
          projects={projects}
          value={project}
          withoutAll={withoutAll ?? sole}
          onClose={() => setOpen(false)}
          onChoose={(key) => {
            setOpen(false);
            navigate({ project: key });
          }}
        />
      )}
    </>
  );
}
