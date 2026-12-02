import type { ProjectRow } from "../api/types";
import { useServiceHost } from "../live";
import { FactoryLogPanel } from "./FactoryLogPanel";
import { ManagedFactoryControls } from "./ManagedFactoryControls";
import { ManagedFactoryForm } from "./ManagedFactoryForm";

// ManagedFactoryBlock is the Project's Managed Factory (Spec
// code-central-1368), the Factory its service starts, supervises and stops.
// It has its status and controls once it is set up; a Factory started by
// hand has neither.
export function ManagedFactoryBlock({ project }: { project: ProjectRow }) {
  const serviceHost = useServiceHost(project.key);
  const managed = project.managed_factory;
  return (
    <fieldset className="project-options-subsection">
      <legend>Managed Factory</legend>
      <p className="project-options-hint">
        The Factory this Project's service starts on its host, restarts when it crashes, and stops when the human asks.
      </p>
      {managed && <ManagedFactoryControls project={project.key} managed={managed} />}
      <ManagedFactoryForm project={project.key} managed={managed} serviceHost={serviceHost} />
      {managed && (
        <div className="project-options-log">
          <strong className="project-options-subhead">Log</strong>
          <FactoryLogPanel project={project.key} />
        </div>
      )}
    </fieldset>
  );
}
