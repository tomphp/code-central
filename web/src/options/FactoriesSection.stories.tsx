import type { Meta, StoryObj } from "@storybook/react-vite";
import { FactoriesSection } from "./FactoriesSection";
import { optionsWorld } from "./storyFixtures";

const meta = {
  title: "Options/FactoriesSection",
  render: (_args, { loaded }) => <FactoriesSection {...loaded.world} />,
} satisfies Meta;
export default meta;
type Story = StoryObj<typeof meta>;

export const Online: Story = {
  ...optionsWorld(async (s, w) => {
    await s.reportHeartbeat("acme", { factory: "factory-1", host: "dev-box", state: "online", interval_seconds: 30 });
    w.advance(10_000);
  }),
};
export const NoFactories: Story = { ...optionsWorld() };

const MANAGED = { host: "laptop", path: "/work/acme" };

export const ManagedFactoryStopped: Story = {
  ...optionsWorld(async (_s, w) => {
    await w.api.setManagedFactory("acme", MANAGED);
  }),
};
export const ManagedFactoryRunning: Story = {
  ...optionsWorld(async (s, w) => {
    await w.api.setManagedFactory("acme", MANAGED);
    await w.api.startManagedFactory("acme");
    w.reportManagedFactoryRun("acme", "laptop");
    await s.reportHeartbeat("acme", { factory: "factory-1", host: "laptop", state: "online", interval_seconds: 30, managed: true });
  }),
};
export const ManagedFactoryRestartNeeded: Story = {
  ...optionsWorld(async (s, w) => {
    await w.api.setManagedFactory("acme", MANAGED);
    await w.api.startManagedFactory("acme");
    w.reportManagedFactoryRun("acme", "laptop");
    await s.reportHeartbeat("acme", { factory: "factory-1", host: "laptop", state: "online", interval_seconds: 30, managed: true });
    await w.api.setManagedFactory("acme", { ...MANAGED, model: "opus" });
  }),
};
export const ManagedFactoryFailed: Story = {
  ...optionsWorld(async (_s, w) => {
    await w.api.setManagedFactory("acme", MANAGED);
    w.failManagedFactory("acme", "claude isn't installed on this host");
  }),
};
