// The live Factory Log panel in the Managed Factory block (code-central-1379).
import { screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { newWorld, WORLD_HOST, type World } from "../api/core/core";
import { renderApp, scenario } from "../worldTesting";

const logPanel = () => screen.getByRole("log", { name: "Factory Log" });
const lines = () => within(logPanel()).queryAllByText(/^line /).map((e) => e.textContent);
// waits: the stream's lines arrive after the panel opens
const eventually = (check: () => void) => waitFor(check);

const configured = async () => {
  const w = await newWorld();
  await scenario(w).project("acme", "Acme");
  await w.api.setManagedFactory("acme", { host: WORLD_HOST, path: "/work/acme" });
  return w;
};
const open = (w: World) => renderApp(w, "/?view=project-options&project=acme");

describe("the Factory Log panel", () => {
  it("shows the buffered lines on opening, then follows each new one", async () => {
    const w = await configured();
    w.appendFactoryLog("acme", "line 1");
    w.appendFactoryLog("acme", "line 2");
    await open(w);

    await eventually(() => expect(lines()).toEqual(["line 1", "line 2"]));
    w.appendFactoryLog("acme", "line 3");
    await eventually(() => expect(lines()).toEqual(["line 1", "line 2", "line 3"]));
  });

  it("resumes after a dropped stream without repeating or missing a line", async () => {
    const w = await configured();
    w.appendFactoryLog("acme", "line 1");
    await open(w);
    await eventually(() => expect(lines()).toEqual(["line 1"]));

    w.dropStreams();
    w.appendFactoryLog("acme", "line 2");

    await eventually(() => expect(lines()).toEqual(["line 1", "line 2"]));
  });

  it("says where the Log is when another service runs the Managed Factory", async () => {
    const w = await configured();
    w.reportManagedFactoryRun("acme", "desktop");
    await open(w);

    await eventually(() => expect(logPanel()).toHaveTextContent("This Log is on desktop."));
    expect(lines()).toEqual([]);
  });

  it("is not shown before the Managed Factory is set up", async () => {
    const w = await newWorld();
    await scenario(w).project("acme", "Acme");
    await open(w);

    expect(screen.queryByRole("log", { name: "Factory Log" })).toBeNull();
  });
});
