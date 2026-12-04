import { useApi } from "../live";
import type { ProjectRow } from "../api/types";
import { StageGuideCheckbox } from "./StageGuidesSection";

// MergeCheckForm is the Project's Merge Check setting (code-central-1469):
// one checkbox and one Save.
export function MergeCheckForm({ project }: { project: ProjectRow }) {
  const api = useApi();
  return (
    <StageGuideCheckbox
      label="Merge Check"
      project={project}
      stored={(p) => p.merge_check}
      save={(on) => api.setMergeCheck(project.key, on)}
    >
      While on, the Factory runs the Check Command on the tree of a merge it
      made before it advances the Base to it. If the check fails, the Base stays
      where it was and the Ticket goes back to Ready with the output. Work that
      joins by fast-forward, work already on the Base and a Repository whose
      landing waits on CI aren&apos;t checked. Off to begin with; read on every
      poll.
    </StageGuideCheckbox>
  );
}
