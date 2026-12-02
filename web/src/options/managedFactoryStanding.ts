// What a Managed Factory's status means for the human: its words and which
// of Start, Drain and Force stop apply, read from the status the Core gives.
import type { ManagedFactoryView } from "../api/types";

type Standing = Pick<ManagedFactoryView, "status" | "stop" | "service_host" | "failure" | "restarting">;

// A stopped Managed Factory whose row is still live is stopping: drained or
// force stopped, and not yet gone.
const isStopping = (m: Standing) => m.status === "stopped" && !!m.service_host;
const isDraining = (m: Standing) => isStopping(m) && m.stop?.kind === "drain";

// managedFactoryControls says which of Start, Drain and Force stop apply to
// a Managed Factory where it stands: Start when nothing runs it, Drain while
// it runs or waits to, and Force stop for those and while it drains.
export function managedFactoryControls(m: Standing) {
  const draining = isDraining(m);
  const runsOrWaits = m.status !== "stopped" && m.status !== "failed";
  const running = runsOrWaits && m.status !== "waiting";
  return {
    draining,
    start: !running && !isStopping(m),
    drain: runsOrWaits,
    forceStop: runsOrWaits || draining,
  };
}

export function managedFactoryStatusText(m: Standing): string {
  const on = m.service_host ? ` on ${m.service_host}` : "";
  if (isDraining(m)) return `Draining${on}`;
  switch (m.status) {
    case "failed":
      return `Failed: ${m.failure?.reason ?? "unknown reason"}`;
    case "waiting":
      return "Waiting for its service to start it";
    case "restarting": {
      const { restarts = 0, last_line = "" } = m.restarting ?? {};
      return `Restarting${on} after ${restarts} ${restarts === 1 ? "crash" : "crashes"}${last_line && `: ${last_line}`}`;
    }
    case "stopped":
      return "Stopped";
    case "starting":
      return `Starting${on}`;
    case "running":
    case "elsewhere":
      return `Running${on}`;
  }
}
