import { useApi } from "../live";
import { NEEDS_ME_REASONS, type NeedsMeReason, type ProjectRow } from "../api/types";
import { Button } from "../controls/Button";
import { REASON_LABEL } from "../format";
import { Refusal } from "./Refusal";
import { useProjectForm } from "./useProjectForm";

// FocusSection is the Project's Focus Kinds (Spec code-central-550): a
// "Show in Focus" checkbox per Needs Me reason, in Needs Me group order,
// checked unless the reason is in the Project's off list. Save sends the
// whole off list.
export function FocusSection({ project }: { project: ProjectRow }) {
  const api = useApi();
  const { draft, edit, dirty, saved, error, submit, errorId } = useProjectForm({
    project,
    toDraft: (p) => ({ off: p.focus_kinds.off }),
    toInput: (d) => d.off,
    save: (off) => api.setFocusKinds(project.key, off),
  });

  const toggle = (reason: NeedsMeReason, shown: boolean) =>
    edit(({ off }) => ({ off: NEEDS_ME_REASONS.filter((r) => (r === reason ? !shown : off.includes(r))) }));

  return (
    <fieldset id="project-options-focus" className="project-options-section" disabled={project.archived}>
      <legend>Focus</legend>
      <p className="project-options-hint">
        A reason that is off stays in Needs Me, its count, its dots and
        Notifications, but its items don&apos;t show in Focus Mode or open the
        Focus popup.
      </p>
      <form onSubmit={submit}>
        <table className="project-options-focus">
          <thead>
            <tr>
              <th scope="col">Needs Me reason</th>
              <th scope="col">Show in Focus</th>
            </tr>
          </thead>
          <tbody>
            {NEEDS_ME_REASONS.map((reason) => (
              <tr key={reason}>
                <th scope="row">{REASON_LABEL[reason]}</th>
                <td>
                  <input
                    type="checkbox"
                    aria-label={REASON_LABEL[reason]}
                    checked={!draft.off.includes(reason)}
                    onChange={(e) => toggle(reason, e.target.checked)}
                  />
                </td>
              </tr>
            ))}
          </tbody>
        </table>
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
