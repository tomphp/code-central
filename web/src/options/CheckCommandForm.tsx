import { useId } from "react";
import { useApi } from "../live";
import type { ProjectRow } from "../api/types";
import { Button } from "../controls/Button";
import { Field } from "../controls/Field";
import { Refusal } from "./Refusal";
import { useProjectForm } from "./useProjectForm";

// CheckCommandForm is the Project's Check Command, the default for each
// Repository without its own, with its own Save.
export function CheckCommandForm({ project }: { project: ProjectRow }) {
  const api = useApi();
  const { draft, edit, dirty, saved, error, invalid, submit, errorId } = useProjectForm({
    project,
    toDraft: (p) => ({ command: p.check_command }),
    toInput: (d) => d.command,
    save: (command) => api.setCheckCommand(project.key, command),
  });
  const id = useId();

  return (
    <form aria-label="Check Command" onSubmit={submit}>
      <Field
        label="Check Command"
        hintId={`${id}-hint`}
        hint={
          <>
            The command an agent runs in a Repository to check its code, such as <code>npm run check</code>. Today
            only Conflict Claims run it, after resolving a merge or rebase. Left empty, they follow the
            Repository&apos;s own docs, such as CLAUDE.md or README, instead.
          </>
        }
      >
        <input
          value={draft.command}
          placeholder="npm run check"
          onChange={(e) => edit({ command: e.target.value })}
          {...invalid("check_command")}
          aria-describedby={`${id}-hint`}
        />
      </Field>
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
