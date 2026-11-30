// The Spec's Auto-accept switch, on the plain Spec and Requirement panes.
// Turning it on would accept the Tickets Go's view counts in
// auto_accept_sweep.
import type { SpecDetail } from "../api/types";
import { projectOf } from "../api/api";
import { AutoAcceptSwitch } from "../ticket/AutoAcceptSwitch";
import { AUTO_ACCEPT_LABEL } from "../ticket/autoAccept";

export function SpecAutoAccept({ spec, archived }: { spec: SpecDetail; archived?: boolean }) {
  if (spec.finished) return null;
  return (
    <AutoAcceptSwitch
      project={projectOf(spec.id)}
      target={spec.id}
      on={spec.labels.includes(AUTO_ACCEPT_LABEL)}
      accepts={spec.auto_accept_sweep ?? 0}
      archived={archived}
    />
  );
}
