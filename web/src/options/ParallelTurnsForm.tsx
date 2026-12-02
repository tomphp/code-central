import { useEffect, useId, useState, type FormEvent } from "react";
import { useApi } from "../live";
import type { ApiError, ProjectRow } from "../api/types";
import { Button } from "../controls/Button";
import { Field } from "../controls/Field";
import { Refusal } from "./Refusal";

// ParallelTurnsForm is the Project's Parallel Turns setting (Spec
// code-central-1319): one number and one Save. It follows the Project as read.
export function ParallelTurnsForm({ project }: { project: ProjectRow }) {
  const api = useApi();
  const stored = project.parallel_turns;
  const [draft, setDraft] = useState(String(stored));
  const [error, setError] = useState<ApiError>();
  const [saved, setSaved] = useState(false);
  const id = useId();
  useEffect(() => setDraft(String(stored)), [stored]);

  const changed = draft !== String(stored);
  const savable = changed && draft.trim() !== "";
  const save = (e: FormEvent) => {
    e.preventDefault();
    setError(undefined);
    api.setParallelTurns(project.key, Number(draft)).then(
      (v) => {
        setDraft(String(v.parallel_turns));
        setSaved(true);
      },
      (e: ApiError) => setError(e),
    );
  };

  return (
    <form onSubmit={save} noValidate>
      <Field
        label="Parallel Turns"
        hintId={`${id}-hint`}
        hint="The most Claim Turns each Factory runs at once. Chat replies don't count. Lowering it stops no Turn that is running."
      >
        <input
          type="number"
          min={1}
          max={20}
          step={1}
          value={draft}
          aria-describedby={error ? `${id}-hint ${id}-error` : `${id}-hint`}
          onChange={(e) => {
            setDraft(e.target.value);
            setError(undefined);
            setSaved(false);
          }}
        />
      </Field>
      {error && <Refusal id={`${id}-error`} error={error} />}
      <div className="project-options-actions">
        <Button type="submit" variant="primary" disabled={!savable}>
          Save
        </Button>
        {saved && !changed && (
          <span role="status" className="muted">
            Saved
          </span>
        )}
      </div>
    </form>
  );
}
