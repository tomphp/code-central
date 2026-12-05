import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { projectRow } from "../controls/projectRowTesting";
import { ProjectScopeContext } from "../projectScope";
import { ProjectPickerButton } from "./ProjectPickerButton";

const projects = [projectRow("acme", "Acme"), projectRow("beta", "Beta")];

async function openWith(sole: boolean, withoutAll?: boolean) {
  render(
    <ProjectScopeContext.Provider value={{ project: "acme", sole, resolved: true }}>
      <ProjectPickerButton projects={projects} project="acme" withoutAll={withoutAll} navigate={vi.fn()} />
    </ProjectScopeContext.Provider>,
  );
  await userEvent.click(screen.getByRole("button", { name: "Project: Acme" }));
  return within(screen.getByRole("listbox", { name: "Projects" }))
    .getAllByRole("option")
    .map((o) => o.textContent?.replace("✓", ""));
}

describe("the Project picker button's All Projects", () => {
  it("is offered with no Sole Project", async () => {
    expect(await openWith(false)).toContain("All Projects");
  });

  it("is left out while there is a Sole Project", async () => {
    expect(await openWith(true)).not.toContain("All Projects");
  });

  it("is left out when withoutAll is given, Sole Project or not", async () => {
    expect(await openWith(false, true)).not.toContain("All Projects");
  });

  it("is offered when withoutAll is false, even with a Sole Project", async () => {
    expect(await openWith(true, false)).toContain("All Projects");
  });
});
