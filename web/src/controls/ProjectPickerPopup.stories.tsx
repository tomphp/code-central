import type { Meta, StoryObj } from "@storybook/react-vite";
import type { FactoryStatusName, ProjectRow } from "../api/types";
import { ProjectPickerPopup } from "./ProjectPickerPopup";

const meta = { title: "Controls/Project picker popup" } satisfies Meta;
export default meta;
type Story = StoryObj<typeof meta>;

const project = (key: string, display_name: string, status: FactoryStatusName, archived = false) =>
  ({ key, display_name, archived, factory_status: { status, factories: [] } }) as unknown as ProjectRow;

const projects = [
  project("web", "Web app", "online"),
  project("api", "api service", "draining"),
  project("docs", "Docs", "offline"),
  project("old", "Old site", "offline", true),
];

const noop = () => {};

export const OnAProject: Story = { render: () => <ProjectPickerPopup projects={projects} value="api" onChoose={noop} onClose={noop} /> };
export const AllProjects: Story = { render: () => <ProjectPickerPopup projects={projects} onChoose={noop} onClose={noop} /> };
export const SoleProject: Story = {
  render: () => <ProjectPickerPopup projects={[projects[0], projects[3]]} value="web" withoutAll onChoose={noop} onClose={noop} />,
};
