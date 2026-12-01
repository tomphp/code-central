import { useId } from "react";
import { useApi } from "../live";
import { AUTO_ACCEPT_KINDS, type AutoAccept, type AutoAcceptKind, type ProjectRow } from "../api/types";
import { Button } from "../controls/Button";
import { AUTO_ACCEPT_KIND_NAME } from "../ticket/autoAccept";
import { Refusal } from "./Refusal";
import { useProjectForm } from "./useProjectForm";

// kindsOn is the setting with every kind explicit: a kind it leaves out is off.
const kindsOn = (setting: AutoAccept) =>
  Object.fromEntries(AUTO_ACCEPT_KINDS.map((k) => [k, setting[k] ?? false])) as Record<AutoAcceptKind, boolean>;

// AutoAcceptSection is the Project's Auto-accept setting (Spec
// code-central-536): one checkbox per Auto-accept kind and one Save. Like
// the other sections it follows the Project as read.
export function AutoAcceptSection({ project }: { project: ProjectRow }) {
  const api = useApi();
  const id = useId();
  const { draft, edit, dirty, saved, error, submit, errorId } = useProjectForm({
    project,
    toDraft: (p) => kindsOn(p.auto_accept),
    toInput: (d): AutoAccept => d,
    save: (kinds) => api.setAutoAccept(project.key, kinds),
  });

  return (
    <fieldset id="project-options-auto-accept" className="project-options-section" disabled={project.archived}>
      <legend>Auto-accept</legend>
      <form onSubmit={submit}>
        <p id={`${id}-hint`} className="project-options-hint">
          While a kind is on, a Ticket of that kind that finishes is accepted for you at once, so it never waits in
          In Review. Turning a kind on accepts nothing already In Review. Prototypes and Map Tickets are never
          auto-accepted.
        </p>
        {AUTO_ACCEPT_KINDS.map((kind) => (
          <div key={kind}>
            <label>
              <input
                type="checkbox"
                checked={draft[kind]}
                onChange={(e) => edit({ [kind]: e.target.checked })}
                aria-describedby={`${id}-hint`}
              />{" "}
              {AUTO_ACCEPT_KIND_NAME[kind]}
            </label>
          </div>
        ))}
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
    </fieldset>
  );
}
