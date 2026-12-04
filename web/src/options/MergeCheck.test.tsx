// The Merge Check checkbox in the Factories section of Project Options
// (code-central-1469): off to begin with, saved through set_merge_check.
import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { newWorld, type World } from "../api/core/core";
import { renderApp as renderAt, scenario, settle } from "../worldTesting";

const renderApp = (w: World) => renderAt(w, "/?view=project-options&project=acme");

const section = () => within(screen.getByRole("main", { name: "Project Options" })).getByRole("group", { name: "Factories" });
const box = () => within(section()).getByRole("checkbox", { name: "Merge Check" });
const form = () => within(box().closest("form")!);
const fresh = async (opts: { archived?: boolean } = {}) => {
  const w = await newWorld();
  const s = scenario(w);
  await s.project("acme", "Acme");
  if (opts.archived) await s.archive("acme");
  return w;
};

describe("the Merge Check checkbox", () => {
  it("is off to begin with, saying what it does", async () => {
    await renderApp(await fresh());

    expect(box()).not.toBeChecked();
    expect(box()).toHaveAccessibleDescription(expect.stringContaining("Check Command"));
  });

  it("shows the Project's value", async () => {
    const w = await fresh();
    await w.api.setMergeCheck("acme", true);
    await renderApp(w);

    expect(box()).toBeChecked();
  });

  it("saves through set_merge_check and says Saved", async () => {
    const w = await fresh();
    await renderApp(w);

    await userEvent.click(box());
    await userEvent.click(form().getByRole("button", { name: "Save" }));
    await settle(w);

    expect(w.calls).toContain("setMergeCheck");
    expect((await w.api.listProjects())[0].merge_check).toBe(true);
    expect(form().getByRole("status")).toHaveTextContent("Saved");
  });

  it("is disabled on an Archived Project", async () => {
    await renderApp(await fresh({ archived: true }));

    expect(box()).toBeDisabled();
  });
});
