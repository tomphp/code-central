// projectRow is a Project row for the Project pickers' tests and stories:
// only what the pickers read, its key, name, Factory Status and archiving.
import type { FactoryStatusName, ProjectRow } from "../api/types";

export const projectRow = (key: string, display_name: string, status: FactoryStatusName = "offline", archived = false) =>
  ({ key, display_name, archived, factory_status: { status, factories: [] } }) as unknown as ProjectRow;
