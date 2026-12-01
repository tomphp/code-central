// useProjectForm is the lifecycle every Project Options form shares (Spec
// code-central-1304): a draft of the stored Project, whether it is dirty,
// and its save through an operation that returns the Project. It does no
// validation (ADR 0063): a Refusal comes from Go, and the form shows it.
import { useId, useState, type FormEvent } from "react";
import type { ApiError, ProjectView } from "../api/types";

export interface ProjectFormArgs<Draft, Input> {
  // project is the Project as stored.
  project: ProjectView;
  toDraft: (project: ProjectView) => Draft;
  // toInput is what Save sends for a draft.
  toInput: (draft: Draft) => Input;
  // save is the operation, bound to the Project, that Save calls.
  save: (input: Input) => Promise<ProjectView>;
}

// An Edit is a patch merged into the draft, or an updater of it.
export type Edit<Draft> = Partial<Draft> | ((draft: Draft) => Draft);

export function useProjectForm<Draft extends object, Input>({ project, toDraft, toInput, save }: ProjectFormArgs<Draft, Input>) {
  const stored = toDraft(project);
  const [draft, setDraft] = useState(stored);
  // A change to the stored value, by value rather than by reference,
  // replaces the draft, even a dirty one.
  const storedValue = JSON.stringify(stored);
  const [syncedTo, setSyncedTo] = useState(storedValue);
  if (storedValue !== syncedTo) {
    setSyncedTo(storedValue);
    setDraft(stored);
  }
  const [error, setError] = useState<ApiError>();
  const [saved, setSaved] = useState(false);
  const errorId = `${useId()}-error`;

  const edit = (change: Edit<Draft>) => {
    setDraft((d) => (typeof change === "function" ? change(d) : { ...d, ...change }));
    setError(undefined);
    setSaved(false);
  };
  const submit = (e: FormEvent) => {
    e.preventDefault();
    setError(undefined);
    save(toInput(draft)).then(
      (p) => {
        setDraft(toDraft(p));
        setSaved(true);
      },
      (e: ApiError) => setError(e),
    );
  };
  // invalid is the aria props for field when the Refusal names it.
  const invalid = (field: string) => (error?.field === field ? { "aria-invalid": true, "aria-describedby": errorId } : undefined);
  // dirty compares what Save would send, so a draft that differs only in
  // what toInput normalises away isn't dirty.
  const dirty = JSON.stringify(toInput(draft)) !== JSON.stringify(toInput(stored));

  // saved is whether to show "Saved": after a save, until the draft
  // differs from the stored value again.
  return { draft, edit, dirty, saved: saved && !dirty, error, invalid, submit, errorId };
}
