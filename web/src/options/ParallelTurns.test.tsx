// The Parallel Turns form in the Factories section of Project Options
// (code-central-1329): a number field saved through set_parallel_turns.
import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { newWorld, type World } from "../api/core/core";
import { renderApp as renderAt, scenario, settle } from "../worldTesting";

const renderApp = (w: World) => renderAt(w, "/?view=project-options&project=acme");

const section = () => within(screen.getByRole("main", { name: "Project Options" })).getByRole("group", { name: "Factories" });
const field = () => within(section()).getByRole("spinbutton", { name: "Parallel Turns" });
const form = () => within(field().closest("form")!);
const save = () => form().getByRole("button", { name: "Save" });
const fresh = async (opts: { archived?: boolean } = {}) => {
  const w = await newWorld();
  const s = scenario(w);
  await s.project("acme", "Acme");
  if (opts.archived) await s.archive("acme");
  return w;
};

describe("the Parallel Turns form", () => {
  it("shows 3 when unset, with its limits", async () => {
    await renderApp(await fresh());

    expect(field()).toHaveValue(3);
    expect(field()).toHaveAttribute("min", "1");
    expect(field()).toHaveAttribute("max", "20");
    expect(field()).toHaveAccessibleDescription(expect.stringContaining("Chat replies don't count"));
  });

  it("shows the Project's value", async () => {
    const w = await fresh();
    await w.api.setParallelTurns("acme", 7);
    await renderApp(w);

    expect(field()).toHaveValue(7);
  });

  it("saves through set_parallel_turns and says Saved", async () => {
    const w = await fresh();
    await renderApp(w);

    await userEvent.clear(field());
    await userEvent.type(field(), "5");
    await userEvent.click(save());
    await settle(w);

    expect(w.calls).toContain("setParallelTurns");
    expect((await w.api.listProjects())[0].parallel_turns).toBe(5);
    expect(form().getByRole("status")).toHaveTextContent("Saved");
  });

  it("shows the Refusal for a value the Core refuses", async () => {
    const w = await fresh();
    await renderApp(w);

    await userEvent.clear(field());
    await userEvent.type(field(), "21");
    await userEvent.click(save());
    await settle(w);

    expect(form().getByRole("alert")).toBeInTheDocument();
    expect(form().queryByRole("status")).not.toBeInTheDocument();
  });

  it("is disabled on an Archived Project", async () => {
    await renderApp(await fresh({ archived: true }));

    expect(field()).toBeDisabled();
  });

  it("follows a save made elsewhere, as another tab would", async () => {
    const w = await fresh();
    await renderApp(w);

    await w.api.setParallelTurns("acme", 9);
    await settle(w);

    expect(field()).toHaveValue(9);
  });
});
