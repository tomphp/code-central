import { useEffect, useId, useState, type FormEvent } from "react";
import { useApi } from "../live";
import type { ApiError, ManagedFactoryView } from "../api/types";
import { Button } from "../controls/Button";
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
  const text = (label: string, field: "host" | "path" | "model" | "effort" | "harnessArgs", hint?: string) => (
    <div>
      <label>
        {label}
        <input
          type="text"
          value={draft[field]}
          aria-describedby={hint ? `${id}-${field}` : undefined}
          onChange={(e) => edit({ [field]: e.target.value })}
        />
      </label>
      {hint && (
        <span id={`${id}-${field}`} className="project-options-hint">
          {hint}
        </span>
      )}
    </div>
  );
  const toggle = (label: string, field: "autoStart" | "bypassPermissions" | "noChat" | "verbose") => (
    <label>
      <input type="checkbox" checked={draft[field]} onChange={(e) => edit({ [field]: e.target.checked })} /> {label}
    </label>
  );

  return (
    <form onSubmit={save} noValidate>
      {text("Host", "host", "The host whose service runs the Factory.")}
      {text("Path", "path", "The absolute path of the Home Repository's clone on that host.")}
      <label>
        Harness
        <select value={draft.harness} onChange={(e) => edit({ harness: e.target.value })}>
          {HARNESSES.map((h) => (
            <option key={h}>{h}</option>
          ))}
        </select>
      </label>
      {text("Model", "model")}
      {text("Effort", "effort")}
      <label>
        Poll (seconds)
        <input type="number" min={MIN_POLL_SECONDS} step={1} value={draft.poll} onChange={(e) => edit({ poll: e.target.value })} />
      </label>
      {toggle("Auto start", "autoStart")}
      {toggle("Bypass permissions", "bypassPermissions")}
      {toggle("No chat", "noChat")}
      {toggle("Verbose", "verbose")}
      {text("Harness Args", "harnessArgs", "As one line, quoting any argument that holds a space.")}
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
