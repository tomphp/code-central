import { useId, type ReactNode } from "react";
import { useApi } from "../live";
import type { ProjectRow, ProjectView } from "../api/types";
import { Button } from "../controls/Button";
import { Refusal } from "./Refusal";
import { useProjectForm } from "./useProjectForm";

// StageGuidesSection is the Project's Stage Guides settings (Specs
// code-central-441 and code-central-464): the Subagent Exploration and Model
// Assignment checkboxes, each with its own Save. Like the other sections it
// follows the Project as read.
export function StageGuidesSection({ project }: { project: ProjectRow }) {
  const api = useApi();
  return (
    <fieldset id="project-options-stage-guides" className="project-options-section" disabled={project.archived}>
      <legend>Stage Guides</legend>
      <StageGuideCheckbox
        label="Subagent Exploration"
        project={project}
        stored={(p) => p.stage_guides.subagent_exploration}
        save={(on) => api.setSubagentExploration(project.key, on)}
      >
        While on, the implementation guide tells the agent to ask an Explore
        subagent when understanding existing code means reading across several
        files, so only its conclusion stays in context. Turn it off if your
        agents have no subagents or can&apos;t afford them. A change applies
        from the next Claim and the next <code>get_stage_guide</code> call, not to a
        running or resumed session.
      </StageGuideCheckbox>
      <StageGuideCheckbox
        label="Model Assignment"
        project={project}
        stored={(p) => p.stage_guides.model_assignment}
        save={(on) => api.setModelAssignment(project.key, on)}
      >
        While on, the tickets Stage gives each Ticket it creates a model and
        effort, chosen from the Project&apos;s Reported Models. A change applies
        from the next <code>get_stage_guide</code> call.
      </StageGuideCheckbox>
    </fieldset>
  );
}

// StageGuideCheckbox is one Project checkbox with its hint and its own
// Save; stored reads its value from the Project and save resolves to the
// Project as it now stands.
export function StageGuideCheckbox({
  label,
  project,
  stored,
  save,
  children,
}: {
  label: string;
  project: ProjectRow;
  stored: (project: ProjectView) => boolean;
  save: (on: boolean) => Promise<ProjectView>;
  children: ReactNode;
}) {
  const { draft, edit, dirty, saved, error, submit, errorId } = useProjectForm({
    project,
    toDraft: (p) => ({ on: stored(p) }),
    toInput: (d) => d.on,
    save,
  });
  const id = useId();

  return (
    <form onSubmit={submit} className="stage-guide-row">
      <label>
        <input
          type="checkbox"
          checked={draft.on}
          onChange={(e) => edit({ on: e.target.checked })}
          aria-describedby={`${id}-hint`}
        />{" "}
        {label}
      </label>
      <p id={`${id}-hint`} className="project-options-hint">
        {children}
      </p>
      {error && <Refusal id={errorId} error={error} />}
      <div className="project-options-actions">
        <Button type="submit" variant="primary" disabled={!dirty}>
          Save
        </Button>
        {saved && (
          <span role="status" className="muted">
            Saved
          </span>
        )}
      </div>
    </form>
  );
}
