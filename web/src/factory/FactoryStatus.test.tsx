// The Factory Status dot in the left pane and the Factories section of
// Project Options, on the WASM Core (code-central-324).
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { newWorld } from "../api/core/core";
import { renderApp, scenario, settle } from "../worldTesting";
import { FactoryList } from "./FactoryStatus";

const nav = () => screen.getByRole("navigation", { name: "Filters" });
const beat = { factory: "code-central-factory", host: "laptop", interval_seconds: 30 } as const;

describe("Factory Status dot", () => {
  it.each([
    ["online", "Online", "online"],
    ["draining", "Draining", "draining"],
    ["stopping", "Offline", "offline"],
  ] as const)("is %s -> %s, named for it", async (state, label, cls) => {
    const w = await newWorld();
    const s = scenario(w);
    await s.project("acme", "Acme");
    await s.reportHeartbeat("acme", { ...beat, state });
    await renderApp(w, "/");
    const dot = within(nav()).getByRole("img", { name: `Factory Status: ${label}` });
    expect(dot).toHaveClass(cls);
    expect(dot).toHaveAttribute("tabindex", "0");
  });

  it("is Offline when no Factory has ever reported", async () => {
    const w = await newWorld();
    await scenario(w).project("acme", "Acme");
    await renderApp(w, "/");
    expect(within(nav()).getByRole("img", { name: "Factory Status: Offline" })).toHaveClass("offline");
  });

  it("is not shown on an Archived Project", async () => {
    const w = await newWorld();
    const s = scenario(w);
    await s.project("old", "Old");
    await w.api.archiveProject("old");
    await s.project("acme", "Acme");
    await renderApp(w, "/");
    within(nav()).getByRole("img", { name: "Factory Status: Offline" });
    expect(within(nav()).getAllByRole("img", { name: /Factory Status/ })).toHaveLength(1);
  });

  it("lists the Factories in a tooltip on hover and on focus", async () => {
    const w = await newWorld();
    const s = scenario(w);
    await s.project("acme", "Acme");
    await s.reportHeartbeat("acme", { ...beat, state: "online", note: "1 of 3 turns running" });
    await renderApp(w, "/");
    const dot = within(nav()).getByRole("img", { name: "Factory Status: Online" });
    expect(screen.queryByRole("tooltip")).not.toBeInTheDocument();

    await userEvent.hover(dot);
    expect(screen.getByRole("tooltip")).toHaveTextContent("code-central-factory on laptop: Online, last Heartbeat just now (1 of 3 turns running)");
    await userEvent.unhover(dot);
    expect(screen.queryByRole("tooltip")).not.toBeInTheDocument();

    await userEvent.tab();
    dot.focus();
    await settle(w);
    expect(screen.getByRole("tooltip")).toHaveTextContent("code-central-factory on laptop");
  });

  it("says no Factory has sent a Heartbeat when there are none", async () => {
    const w = await newWorld();
    await scenario(w).project("acme", "Acme");
    await renderApp(w, "/");
    await userEvent.hover(within(nav()).getByRole("img", { name: "Factory Status: Offline" }));
    expect(screen.getByRole("tooltip")).toHaveTextContent("No Factory has sent a Heartbeat since Code Central started.");
  });
});

describe("Project Options Factories section", () => {
  it("lists the Factories, a stopped one keeping its note", async () => {
    const w = await newWorld();
    const s = scenario(w);
    await s.project("acme", "Acme");
    await s.reportHeartbeat("acme", { ...beat, state: "stopping", note: "stopped: drained" });
    await renderApp(w, "/?view=project-options&project=acme");
    const group = screen.getByRole("group", { name: "Factories" });
    expect(group).toHaveTextContent("code-central-factory on laptop: Offline, last Heartbeat just now (stopped: drained)");
  });

  it("shows Chat support on each Factory", async () => {
    const w = await newWorld();
    const s = scenario(w);
    await s.project("acme", "Acme");
    await s.reportHeartbeat("acme", { ...beat, state: "online", chat: true });
    await s.reportHeartbeat("acme", { ...beat, factory: "other", state: "online" });
    await renderApp(w, "/?view=project-options&project=acme");
    const group = screen.getByRole("group", { name: "Factories" });
    expect(group).toHaveTextContent("code-central-factory on laptop: Online, last Heartbeat just now · Chat support");
    expect(group).toHaveTextContent("other on laptop: Online, last Heartbeat just now · no Chat support");
  });

  it("shows the service a Factory reports to when it is another", () => {
    const factory = { host: "box", status: "online", note: "", last_heartbeat: "2026-01-01T00:00:00Z", interval_seconds: 30, chat: false, managed: false } as const;
    render(
      <FactoryList
        now={new Date("2026-01-01T00:00:00Z")}
        status={{
          status: "online",
          factories: [
            { ...factory, name: "here" },
            { ...factory, name: "there", reports_to: "desktop" },
          ],
        }}
      />,
    );
    const [here, there] = screen.getAllByRole("listitem");
    expect(here).toHaveTextContent("here on box: Online, last Heartbeat just now · no Chat support");
    expect(here).not.toHaveTextContent("reports to");
    expect(there).toHaveTextContent("there on box: Online, last Heartbeat just now · no Chat support · reports to desktop");
  });

  it("marks the Managed Factory's row, and no other", () => {
    const factory = { host: "box", status: "online", note: "", last_heartbeat: "2026-01-01T00:00:00Z", interval_seconds: 30, chat: false } as const;
    render(
      <FactoryList
        now={new Date("2026-01-01T00:00:00Z")}
        status={{
          status: "online",
          factories: [
            { ...factory, name: "by-hand", managed: false },
            { ...factory, name: "by-service", managed: true },
          ],
        }}
      />,
    );
    const [byHand, byService] = screen.getAllByRole("listitem");
    expect(byHand).not.toHaveTextContent("Managed");
    expect(byService).toHaveTextContent("by-service on box: Online, last Heartbeat just now · no Chat support · Managed");
  });

  it("marks the row of a Factory the service started", async () => {
    const w = await newWorld();
    const s = scenario(w);
    await s.project("acme", "Acme");
    await s.reportHeartbeat("acme", { ...beat, state: "online", managed: true });
    await renderApp(w, "/?view=project-options&project=acme");
    expect(within(screen.getByRole("group", { name: "Factories" })).getByRole("listitem")).toHaveTextContent("· Managed");
  });

  it("shows the empty line with links to the guides", async () => {
    const w = await newWorld();
    await scenario(w).project("acme", "Acme");
    await renderApp(w, "/?view=project-options&project=acme");
    const group = screen.getByRole("group", { name: "Factories" });
    expect(group).toHaveTextContent("No Factory has sent a Heartbeat since Code Central started.");
    expect(within(group).getByRole("link", { name: "running a Factory" })).toHaveAttribute("href", "docs/running-the-factory.md");
    expect(within(group).getByRole("link", { name: "writing a Factory" })).toHaveAttribute("href", "docs/writing-a-factory.md");
  });
});
