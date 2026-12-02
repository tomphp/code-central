import { useEffect, useId, useState, type FormEvent } from "react";
import { useApi } from "../live";
import type { ApiError, ManagedFactoryView } from "../api/types";
import { Button } from "../controls/Button";
import { Field } from "../controls/Field";
import { HARNESSES, MIN_POLL_SECONDS, draftOf, settingsOf, type ManagedFactoryDraft } from "./managedFactoryDraft";
import { Refusal } from "./Refusal";

// ManagedFactoryForm is the Managed Factory's settings (Spec
// code-central-1368), a new one on the service's host until saved. It
// follows the stored settings; the Core refuses what it doesn't take.
export function ManagedFactoryForm({
  project,
  managed,
  serviceHost,
}: {
  project: string;
  managed: ManagedFactoryView | undefined;
  serviceHost: string;
}) {
  const api = useApi();
  const stored = draftOf(managed, serviceHost);
  const storedJSON = JSON.stringify(stored);
  const [draft, setDraft] = useState(stored);
  const [error, setError] = useState<ApiError>();
  const [saved, setSaved] = useState(false);
  const id = useId();
  useEffect(() => setDraft(JSON.parse(storedJSON)), [storedJSON]);

  const parsed = settingsOf(draft);
  const problem = "problem" in parsed ? parsed.problem : undefined;
  const changed = JSON.stringify(draft) !== storedJSON;
  const savable = changed && !problem && draft.path.trim() !== "" && draft.host.trim() !== "";
  const edit = (change: Partial<ManagedFactoryDraft>) => {
    setDraft({ ...draft, ...change });
    setError(undefined);
    setSaved(false);
  };
  const save = (e: FormEvent) => {
    e.preventDefault();
    if (!("settings" in parsed)) return;
    setError(undefined);
    api.setManagedFactory(project, parsed.settings).then(() => setSaved(true), (e: ApiError) => setError(e));
  };
  const hintId = (field: string, hint?: string) => (hint ? `${id}-${field}` : undefined);
  const text = (label: string, field: "host" | "path" | "model" | "effort" | "harnessArgs", hint?: string) => (
    <Field label={label} hint={hint} hintId={hintId(field, hint)}>
      <input
        type="text"
        value={draft[field]}
        aria-describedby={hintId(field, hint)}
        onChange={(e) => edit({ [field]: e.target.value })}
      />
    </Field>
  );
  const toggle = (label: string, field: "autoStart" | "bypassPermissions" | "noChat" | "verbose", hint: string) => (
    <div className="project-options-choice">
      <label>
        <input
          type="checkbox"
          checked={draft[field]}
          aria-describedby={`${id}-${field}`}
          onChange={(e) => edit({ [field]: e.target.checked })}
        />{" "}
        {label}
      </label>
      <p className="project-options-hint" id={`${id}-${field}`}>
        {hint}
      </p>
    </div>
  );

  return (
    <form onSubmit={save} noValidate>
      {text("Host", "host", "The host whose service runs the Factory.")}
      {text("Path", "path", "The absolute path of the Home Repository's clone on that host.")}
      <Field label="Harness">
        <select value={draft.harness} onChange={(e) => edit({ harness: e.target.value })}>
          {HARNESSES.map((h) => (
            <option key={h}>{h}</option>
          ))}
        </select>
      </Field>
      {text("Model", "model")}
      {text("Effort", "effort")}
      {text("Harness Args", "harnessArgs", "As one line, quoting any argument that holds a space.")}
      <Field label="Poll (seconds)" hint={`At least ${MIN_POLL_SECONDS}.`} hintId={`${id}-poll`}>
        <input
          type="number"
          min={MIN_POLL_SECONDS}
          step={1}
          value={draft.poll}
          aria-describedby={`${id}-poll`}
          onChange={(e) => edit({ poll: e.target.value })}
        />
      </Field>
      {toggle("Auto start", "autoStart", "The service starts it with no Start from you. A Stop overrides it until the next Start.")}
      {toggle("Bypass permissions", "bypassPermissions", "Every session runs in bypassPermissions mode.")}
      {toggle("No chat", "noChat", "The Project's Chat is unavailable through this Factory.")}
      {toggle("Verbose", "verbose", "The Log has a line for each tool call the agents make.")}
      {problem && (
        <p className="warning" role="alert">
          Harness Args: {problem}
        </p>
      )}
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
