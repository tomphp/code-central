import type { ProjectRow } from "../api/types";
import { FactoryList, NO_HEARTBEATS } from "../factory/FactoryStatus";
import { ManagedFactoryBlock } from "./ManagedFactoryBlock";
import { ParallelTurnsForm } from "./ParallelTurnsForm";
import { PermissionsForm } from "./PermissionsForm";

// FactoriesSection lists the Project's Factories, as the dot's tooltip does.
export function FactoriesSection({
  project,
  now,
}: {
  project: ProjectRow;
  now: Date;
}) {
  const status = project.factory_status;
  return (
    <fieldset className="project-options-section" disabled={project.archived}>
      <legend>Factories</legend>
      <ManagedFactoryBlock project={project} />
      <ParallelTurnsForm project={project} />
      <PermissionsForm project={project} />
      {status.factories.length === 0 ? (
        <p className="factory-empty">
          {NO_HEARTBEATS} See{" "}
          <a href="docs/running-the-factory.md">running a Factory</a> and{" "}
          <a href="docs/writing-a-factory.md">writing a Factory</a>.
        </p>
      ) : (
        <FactoryList status={status} now={now} />
      )}
    </fieldset>
  );
}
