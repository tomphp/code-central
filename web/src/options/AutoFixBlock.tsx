import { useId } from "react";
import { useApi } from "../live";
import type { AutoFixView, ProjectRow } from "../api/types";
import { Button } from "../controls/Button";
import { Field } from "../controls/Field";
import { Refusal } from "./Refusal";
import { useProjectForm } from "./useProjectForm";

// AutoFixDraft is the Auto-fix block's form: the limit as typed.
interface AutoFixDraft {
  on: boolean;
  instructions: string;
  limit: string;
}

const draftOf = (a: AutoFixView): AutoFixDraft => ({
  on: a.on,
  instructions: a.fix_instructions,
  limit: String(a.limit),
});

// AutoFixBlock is the Auto-fix setting (Spec code-central-1022) in the CI
// section of Project Options: the switch, the Fix instructions with a way
// back to the default, and the limit, saved with set_auto_fix. The caller
// shows it only while CI Tracking is on; Go checks every value.
export function AutoFixBlock({ project }: { project: ProjectRow }) {
  const api = useApi();
  const { default_fix_instructions } = project.ci.auto_fix;
  const id = useId();
  const { draft, edit, dirty, saved, error, invalid, submit, errorId } = useProjectForm({
    project,
    toDraft: (p) => draftOf(p.ci.auto_fix),
    toInput: (d) => ({ on: d.on, fix_instructions: d.instructions, limit: Number(d.limit) }),
    save: (input) => api.setAutoFix(project.key, input),
  });

  return (
    <form onSubmit={submit} role="group" aria-label="Auto-fix">
      <div className="project-options-choice">
        <label>
          <input
            type="checkbox"
            checked={draft.on}
            onChange={(e) => edit({ on: e.target.checked })}
            aria-describedby={`${id}-on`}
            {...invalid("on")}
          />{" "}
          Auto-fix
        </label>
        <p className="project-options-hint" id={`${id}-on`}>
          While on, a CI failure opens a fix Ticket for you instead of waiting in Needs Me, up to the limit of
          attempts for one failure. Past it, the failure comes back to you.
        </p>
      </div>
      <Field
        label="Fix instructions"
        hintId={`${id}-instructions`}
        hint="Added to every fix Ticket's description after its run summary, whether Auto-fix or you open it."
      >
        <textarea
          rows={6}
          value={draft.instructions}
          onChange={(e) => edit({ instructions: e.target.value })}
          aria-describedby={`${id}-instructions`}
          {...invalid("fix_instructions")}
        />
      </Field>
      <div className="project-options-actions">
        <Button
          type="button"
          disabled={draft.instructions === default_fix_instructions}
          onClick={() => edit({ instructions: default_fix_instructions })}
        >
          Use the default instructions
        </Button>
      </div>
      <Field label="Auto-fix limit" hintId={`${id}-limit`} hint="The most attempts per failure, 1 to 10.">
        <input
          type="number"
          value={draft.limit}
          onChange={(e) => edit({ limit: e.target.value })}
          aria-describedby={`${id}-limit`}
          {...invalid("limit")}
        />
      </Field>
      {error && <Refusal id={errorId} error={error} />}
      <div className="project-options-actions">
        <Button type="submit" variant="primary" disabled={!dirty}>
          Save Auto-fix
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
