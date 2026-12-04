import type { ProjectRow } from "../api/types";
import { FactoryList, NO_HEARTBEATS } from "../factory/FactoryStatus";
import { ManagedFactoryBlock } from "./ManagedFactoryBlock";
import { MergeCheckForm } from "./MergeCheckForm";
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
    <fieldset id="project-options-factories" className="project-options-section" disabled={project.archived}>
      <legend>Factories</legend>
      <ManagedFactoryBlock project={project} />
      <fieldset className="project-options-subsection">
        <legend>Turns</legend>
        <ParallelTurnsForm project={project} />
      </fieldset>
      <fieldset className="project-options-subsection">
        <legend>Landing</legend>
        <MergeCheckForm project={project} />
      </fieldset>
      <fieldset className="project-options-subsection">
        <legend>Permissions</legend>
        <PermissionsForm project={project} />
      </fieldset>
      <fieldset className="project-options-subsection">
        <legend>Running Factories</legend>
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
    </fieldset>
  );
}
