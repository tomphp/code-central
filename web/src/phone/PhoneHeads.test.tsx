// The Phone head on Activity, CI and Usage (Spec code-central-1495): the real
// App on a WASM Core world, at phone width and above it.
import { screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import userEvent from "@testing-library/user-event";
import { acme, renderApp, settle } from "../focus/worldTesting";
import { atPhoneWidth } from "./phoneLayoutTesting";

const view = (name: string) => screen.getByRole("main", { name });
const head = (name: string) => within(view(name)).getByRole("banner");
const back = (name: string) => within(view(name)).queryByRole("button", { name: /^Back/ });
const picker = (name: string) => within(head(name)).queryByRole("button", { name: /^Project: / });

const VIEWS = [
  { name: "Activity", url: "/?view=activity&project=acme" },
  { name: "CI", url: "/?view=ci&project=acme" },
  { name: "Usage", url: "/?view=usage&project=acme" },
];

describe.each(VIEWS)("$name on the phone", ({ name, url }) => {
  it("has its title and the Project picker button, and no Back-to button", async () => {
    const { w } = await acme();
    atPhoneWidth();
    await renderApp(w, url);
    expect(within(head(name)).getByRole("heading", { level: 1, name })).toBeInTheDocument();
    expect(picker(name)).toHaveAccessibleName("Project: Acme");
    expect(back(name)).toBeNull();
  });

  it("is the laptop's above the breakpoint: the Back-to button, and no Project picker button", async () => {
    const { w } = await acme();
    await renderApp(w, url);
    expect(back(name)).toBeInTheDocument();
    expect(picker(name)).toBeNull();
  });
});

describe("Activity and CI on the phone", () => {
  it.each(["activity", "ci"])("%s has no Controls row", async (v) => {
    const { w } = await acme();
    atPhoneWidth();
    await renderApp(w, `/?view=${v}&project=acme`);
    expect(within(screen.getByRole("banner")).queryByRole("group")).toBeNull();
  });
});

describe("Usage on the phone", () => {
  it("has the Range select in its Controls row", async () => {
    const { w } = await acme();
    atPhoneWidth();
    await renderApp(w, "/?view=usage&project=acme");
    const row = within(head("Usage")).getByRole("group", { name: "Range" });
    expect(within(row).getByRole("combobox")).toBeInTheDocument();
  });

  it("hides the Controls row on the Storage tab", async () => {
    const { w } = await acme();
    atPhoneWidth();
    await renderApp(w, "/?view=usage&project=acme&tab=storage");
    expect(within(head("Usage")).queryByRole("group")).toBeNull();
  });
});

describe("the Project picker button with a Sole Project", () => {
  it("names the Sole Project and offers no All Projects", async () => {
    const { w } = await acme();
    atPhoneWidth();
    await renderApp(w, "/?view=ci");
    expect(picker("CI")).toHaveAccessibleName("Project: Acme");
    await userEvent.click(picker("CI")!);
    await settle(w);
    const options = within(screen.getByRole("listbox", { name: "Projects" })).getAllByRole("option");
    expect(options.map((o) => o.textContent)).not.toContainEqual(expect.stringContaining("All Projects"));
  });
});
