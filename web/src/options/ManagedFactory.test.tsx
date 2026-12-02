// The Managed Factory block in the Factories section of Project Options
// (code-central-1378): its settings form, its status and its controls.
import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { newWorld, WORLD_HOST, type World } from "../api/core/core";
import { renderApp as renderAt, scenario, settle } from "../worldTesting";

const renderApp = (w: World) => renderAt(w, "/?view=project-options&project=acme");

const block = () =>
  within(within(screen.getByRole("main", { name: "Project Options" })).getByRole("group", { name: "Factories" })).getByRole("group", {
    name: "Managed Factory",
  });
const textbox = (name: string) => within(block()).getByRole("textbox", { name });
const checkbox = (name: string) => within(block()).getByRole("checkbox", { name });
const button = (name: string) => within(block()).getByRole("button", { name });
const maybeButton = (name: string) => within(block()).queryByRole("button", { name });
const fresh = async (opts: { archived?: boolean } = {}) => {
  const w = await newWorld();
  const s = scenario(w);
  await s.project("acme", "Acme");
  if (opts.archived) await s.archive("acme");
  return w;
};
const configured = async (path = "/work/acme") => {
  const w = await fresh();
  await w.api.setManagedFactory("acme", { host: WORLD_HOST, path });
  return w;
};
const managed = async (w: World) => (await w.api.listProjects())[0].managed_factory;
const beat = { factory: "f1", host: WORLD_HOST, state: "online", interval_seconds: 30, managed: true } as const;
const running = async () => {
  const w = await configured();
  await w.api.startManagedFactory("acme");
  w.reportManagedFactoryRun("acme", WORLD_HOST);
  await scenario(w).reportHeartbeat("acme", beat);
  return w;
};

describe("the Managed Factory settings form", () => {
  it("prefills the Host with the service's host", async () => {
    await renderApp(await fresh());

    expect(textbox("Host")).toHaveValue(WORLD_HOST);
  });

  it("describes each field and switch with its hint", async () => {
    await renderApp(await fresh());

    expect(textbox("Path")).toHaveAccessibleDescription("The absolute path of the Home Repository's clone on that host.");
    expect(within(block()).getByRole("spinbutton", { name: "Poll (seconds)" })).toHaveAccessibleDescription("At least 5.");
    expect(checkbox("No chat")).toHaveAccessibleDescription("The Project's Chat is unavailable through this Factory.");
  });

  it("sets it up from a Path alone and says Saved", async () => {
    const w = await fresh();
    await renderApp(w);

    expect(button("Save")).toBeDisabled();
    await userEvent.type(textbox("Path"), "/work/acme");
    await userEvent.click(button("Save"));
    await settle(w);

    expect(w.calls).toContain("setManagedFactory");
    expect(await managed(w)).toMatchObject({ host: WORLD_HOST, path: "/work/acme", harness: "claude", auto_start: true });
    expect(within(block()).getByRole("status")).toHaveTextContent("Saved");
  });

  it("saves every setting", async () => {
    const w = await fresh();
    await scenario(w).reportModels("acme", { effort_levels: ["low", "medium", "high"], aliases: ["opus"], model_flag: "--model", effort_flag: "--effort" });
    await renderApp(w);

    await userEvent.clear(textbox("Host"));
    await userEvent.type(textbox("Host"), "desktop");
    await userEvent.type(textbox("Path"), "/work/acme");
    await userEvent.selectOptions(within(block()).getByRole("combobox", { name: "Harness" }), "copilot");
    await userEvent.type(textbox("Model"), "opus");
    await userEvent.type(textbox("Effort"), "high");
    await userEvent.click(checkbox("Bypass permissions"));
    await userEvent.click(checkbox("No chat"));
    await userEvent.click(checkbox("Verbose"));
    await userEvent.click(checkbox("Auto start"));
    await userEvent.clear(within(block()).getByRole("spinbutton", { name: "Poll (seconds)" }));
    await userEvent.type(within(block()).getByRole("spinbutton", { name: "Poll (seconds)" }), "60");
    await userEvent.type(textbox("Harness Args"), "--max-turns 5");
    await userEvent.click(button("Save"));
    await settle(w);

    expect(await managed(w)).toMatchObject({
      host: "desktop",
      path: "/work/acme",
      harness: "copilot",
      model: "opus",
      effort: "high",
      bypass_permissions: true,
      no_chat: true,
      verbose: true,
      auto_start: false,
      poll_seconds: 60,
      harness_args: ["--max-turns", "5"],
    });
  });

  it("shows the stored settings, with Harness Args as one quoted line", async () => {
    const w = await fresh();
    await w.api.setManagedFactory("acme", {
      host: WORLD_HOST,
      path: "/work/acme",
      harness: "copilot",
      model: "opus",
      no_chat: true,
      poll_seconds: 45,
      harness_args: ["--append-system-prompt", "be brief", "--max-turns", "5"],
    });
    await renderApp(w);

    expect(textbox("Path")).toHaveValue("/work/acme");
    expect(within(block()).getByRole("combobox", { name: "Harness" })).toHaveValue("copilot");
    expect(textbox("Model")).toHaveValue("opus");
    expect(checkbox("No chat")).toBeChecked();
    expect(checkbox("Verbose")).not.toBeChecked();
    expect(within(block()).getByRole("spinbutton", { name: "Poll (seconds)" })).toHaveValue(45);
    expect(textbox("Harness Args")).toHaveValue('--append-system-prompt "be brief" --max-turns 5');
  });

  it("splits a quoted Harness Args line into arguments", async () => {
    const w = await configured();
    await renderApp(w);

    await userEvent.type(textbox("Harness Args"), '--append-system-prompt "be brief" -v');
    await userEvent.click(button("Save"));
    await settle(w);

    expect((await managed(w))?.harness_args).toEqual(["--append-system-prompt", "be brief", "-v"]);
  });

  it("names an unclosed quote and saves nothing", async () => {
    const w = await configured();
    await renderApp(w);

    await userEvent.type(textbox("Harness Args"), '--append-system-prompt "be brief');

    expect(within(block()).getByRole("alert")).toHaveTextContent("unclosed double quote");
    expect(button("Save")).toBeDisabled();
  });

  it("shows the Refusal, with its reason, for a Path the Core refuses", async () => {
    const w = await fresh();
    await renderApp(w);

    await userEvent.type(textbox("Path"), "work/acme");
    await userEvent.click(button("Save"));
    await settle(w);

    expect(within(block()).getByRole("alert")).toHaveTextContent("isn't absolute");
    expect(within(block()).queryByRole("status")).not.toBeInTheDocument();
    expect(await managed(w)).toBeUndefined();
  });

  it("is disabled on an Archived Project", async () => {
    await renderApp(await fresh({ archived: true }));

    expect(textbox("Path")).toBeDisabled();
  });
});

describe("the Managed Factory's status and controls", () => {
  it("offers only Start while it is stopped", async () => {
    const w = await configured();
    await w.api.drainManagedFactory("acme");
    await renderApp(w);

    expect(block()).toHaveTextContent("Stopped");
    expect(button("Start")).toBeEnabled();
    expect(maybeButton("Drain")).not.toBeInTheDocument();
    expect(maybeButton("Force stop")).not.toBeInTheDocument();
  });

  it("starts it, and then offers Drain and Force stop", async () => {
    const w = await configured();
    await w.api.drainManagedFactory("acme");
    await renderApp(w);

    await userEvent.click(button("Start"));
    await settle(w);

    expect(w.calls).toContain("startManagedFactory");
    expect(block()).toHaveTextContent("Starting");
    expect(maybeButton("Start")).not.toBeInTheDocument();
    expect(button("Drain")).toBeEnabled();
    expect(button("Force stop")).toBeEnabled();
  });

  it("shows it running, as its Heartbeat reports it", async () => {
    await renderApp(await running());

    expect(block()).toHaveTextContent(`Running on ${WORLD_HOST}`);
    expect(maybeButton("Start")).not.toBeInTheDocument();
  });

  it("drains it, and then offers only Force stop", async () => {
    const w = await running();
    await renderApp(w);

    await userEvent.click(button("Drain"));
    await settle(w);

    expect(w.calls).toContain("drainManagedFactory");
    expect(block()).toHaveTextContent(`Draining on ${WORLD_HOST}`);
    expect(maybeButton("Start")).not.toBeInTheDocument();
    expect(maybeButton("Drain")).not.toBeInTheDocument();
    expect(button("Force stop")).toBeEnabled();
  });

  it("force stops it", async () => {
    const w = await running();
    await renderApp(w);

    await userEvent.click(button("Force stop"));
    await settle(w);

    expect(w.calls).toContain("forceStopManagedFactory");
    expect(block()).toHaveTextContent("Stopped");
    expect(maybeButton("Force stop")).not.toBeInTheDocument();
  });

  it("shows a crashing run as restarting, with its last line", async () => {
    const w = await running();
    w.reportManagedFactoryRun("acme", WORLD_HOST, { restarts: 3, lastLine: "panic: boom", nextStart: new Date(Date.now() + 60_000) });
    await renderApp(w);

    expect(block()).toHaveTextContent("Restarting on laptop after 3 crashes: panic: boom");
  });

  it("shows a run by another service, with its host", async () => {
    const w = await configured();
    w.reportManagedFactoryRun("acme", "desktop");
    await renderApp(w);

    expect(block()).toHaveTextContent("Running on desktop");
  });

  it("says Restart needed once the settings differ from those it started with", async () => {
    const w = await running();
    await renderApp(w);
    expect(block()).not.toHaveTextContent("Restart needed");

    await w.api.setManagedFactory("acme", { host: WORLD_HOST, path: "/work/elsewhere" });
    await settle(w);

    expect(block()).toHaveTextContent("Restart needed");
  });

  it("shows the Refusal when Start is refused", async () => {
    const w = await configured();
    await w.api.drainManagedFactory("acme");
    await w.api.setManagedFactory("acme", { host: "desktop", path: "/work/acme" });
    await renderApp(w);

    await userEvent.click(button("Start"));
    await settle(w);

    expect(within(block()).getByRole("alert")).toBeInTheDocument();
  });

  it("offers no controls to a Factory that was started by hand", async () => {
    const w = await fresh();
    await scenario(w).reportHeartbeat("acme", { ...beat, managed: false });
    await renderApp(w);

    expect(within(block()).queryByRole("button", { name: /Start|Drain|Force stop|Remove/ })).not.toBeInTheDocument();
  });
});

describe("removing the Managed Factory", () => {
  it("removes it, and the form is empty again", async () => {
    const w = await configured();
    await w.api.drainManagedFactory("acme");
    await renderApp(w);

    await userEvent.click(button("Remove"));
    await settle(w);

    expect(w.calls).toContain("removeManagedFactory");
    expect(await managed(w)).toBeUndefined();
    expect(textbox("Path")).toHaveValue("");
    expect(maybeButton("Remove")).not.toBeInTheDocument();
  });

  it("shows the Refusal while it is running", async () => {
    const w = await running();
    await renderApp(w);

    await userEvent.click(button("Remove"));
    await settle(w);

    expect(within(block()).getByRole("alert")).toHaveTextContent("running or draining");
    expect(await managed(w)).toBeDefined();
  });
});
