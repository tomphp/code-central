import { useId, useState } from "react";
import { useApi } from "../live";
import type { ApiError, ManagedFactoryView, ProjectView } from "../api/types";
import { Button } from "../controls/Button";
import { managedFactoryControls, managedFactoryStatusText } from "./managedFactoryStanding";
import { Refusal } from "./Refusal";

// ManagedFactoryControls are the Managed Factory's status and what the human
// can do to it where it stands: Start, Drain, Force stop and Remove. A
// refusal of the Core is shown, whatever the action.
export function ManagedFactoryControls({ project, managed }: { project: string; managed: ManagedFactoryView }) {
  const api = useApi();
  const [error, setError] = useState<ApiError>();
  const [busy, setBusy] = useState(false);
  const id = useId();
  const { start, drain, forceStop } = managedFactoryControls(managed);

  const act = (call: (project: string) => Promise<ProjectView>) => () => {
    setError(undefined);
    setBusy(true);
    call(project).then(undefined, (e: ApiError) => setError(e)).finally(() => setBusy(false));
  };
  const action = (label: string, applies: boolean, call: (project: string) => Promise<ProjectView>, variant?: "danger") =>
    applies && (
      <Button type="button" variant={variant} disabled={busy} onClick={act(call)}>
        {label}
      </Button>
    );

  return (
    <div className="project-options-status">
      <div className="project-options-row">
        <p>{managedFactoryStatusText(managed)}</p>
        <div className="project-options-row-actions">
          {action("Start", start, api.startManagedFactory)}
          {action("Drain", drain, api.drainManagedFactory)}
          {action("Force stop", forceStop, api.forceStopManagedFactory, "danger")}
          {action("Remove", true, api.removeManagedFactory, "danger")}
        </div>
      </div>
      {managed.restart_needed && (
        <p className="warning">Restart needed: it runs with the settings it started with until it restarts.</p>
      )}
      {error && <Refusal id={`${id}-error`} error={error} />}
    </div>
  );
}
