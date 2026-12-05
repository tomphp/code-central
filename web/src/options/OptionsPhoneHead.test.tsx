// Project Options and Options on the phone: the Phone head replaces the
// view head and the Back-to button; above the breakpoint the heads are unchanged.
import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { newWorld } from "../api/core/core";
import { atPhoneWidth } from "../phone/phoneLayoutTesting";
import { renderApp } from "../worldTesting";
import { acme } from "./ProjectOptions.testutil";

const head = (name: string) => within(screen.getByRole("main", { name })).getByRole("banner");
const projectButton = (name: string) => within(head(name)).queryByRole("button", { name: /^Project: / });

describe("Project Options' head on the phone", () => {
  it("is titled Project Options with the picker button and no Controls row or Back-to button", async () => {
    const { w } = await acme();
    atPhoneWidth();
    await renderApp(w, "/?view=project-options&project=acme");
    const h = head("Project Options");
    expect(within(h).getByRole("heading", { level: 1, name: "Project Options" })).toBeInTheDocument();
    expect(projectButton("Project Options")).toHaveAccessibleName("Project: Acme");
    expect(within(h).queryByRole("group")).toBeNull();
    expect(screen.queryByRole("link", { name: "Back to the inbox" })).toBeNull();
  });

  it("offers no All Projects, and choosing a Project changes only the Project", async () => {
    const { w, s } = await acme();
    await s.project("beta", "Beta");
    atPhoneWidth();
    await renderApp(w, "/?view=project-options&project=acme");
    await userEvent.click(projectButton("Project Options")!);
    const options = within(screen.getByRole("listbox", { name: "Projects" })).getAllByRole("option");
    expect(options.map((o) => o.textContent)).not.toContainEqual(expect.stringContaining("All Projects"));
    await userEvent.click(options.find((o) => /Beta/.test(o.textContent!))!);
    const params = new URLSearchParams(window.location.search);
    expect(params.get("view")).toBe("project-options");
    expect(params.get("project")).toBe("beta");
  });

  it("is the laptop's above the breakpoint", async () => {
    const { w } = await acme();
    await renderApp(w, "/?view=project-options&project=acme");
    expect(screen.getByRole("link", { name: "Back to the inbox" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /^Project: / })).toBeNull();
  });
});

describe("Options' head on the phone", () => {
  it("is a title row only: no picker button, no Back-to button", async () => {
    const w = await newWorld();
    atPhoneWidth();
    await renderApp(w, "/?view=options");
    expect(within(head("Options")).getByRole("heading", { level: 1, name: "Options" })).toBeInTheDocument();
    expect(projectButton("Options")).toBeNull();
    expect(screen.queryByRole("button", { name: /^Back to/ })).toBeNull();
  });

  it("is the laptop's above the breakpoint", async () => {
    const w = await newWorld();
    await renderApp(w, "/?view=options");
    expect(screen.getByRole("button", { name: "Back to the Inbox" })).toBeInTheDocument();
  });
});
