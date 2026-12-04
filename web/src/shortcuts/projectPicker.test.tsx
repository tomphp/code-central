// The Project picker popup's key (Spec code-central-1420): the real App on a
// WASM Core world, driven by keys and read from the address.
import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { newWorld } from "../api/core/core";
import { projectPicker } from "../testPickers";
import { renderApp, scenario, settle } from "../focus/worldTesting";

async function world({ sole = false } = {}) {
  const w = await newWorld();
  const s = scenario(w);
  await s.project("acme", "Acme");
  if (!sole) await s.project("beta", "Beta");
  return w;
}

async function at(path: string, w?: Awaited<ReturnType<typeof world>>) {
  const fake = w ?? (await world());
  await renderApp(fake, path);
  await settle(fake);
}

const address = () => Object.fromEntries(new URLSearchParams(window.location.search));
const popup = () => screen.queryByRole("dialog", { name: "Choose a Project" });
const choices = () => within(screen.getByRole("listbox", { name: "Projects" })).getAllByRole("option").map((o) => o.textContent?.replace("✓", ""));

describe("p", () => {
  it.each(["view=inbox", "view=focus", "view=board", "view=activity", "view=ci", "view=usage"])("opens the Project picker popup on %s", async (view) => {
    await at(`/?${view}&project=acme`);
    await userEvent.keyboard("p");
    expect(popup()).toBeInTheDocument();
    expect(screen.getByRole("combobox", { name: "Filter Projects" })).toHaveFocus();
  });

  it.each(["view=options&from=inbox", "view=project-options"])("does nothing on %s", async (view) => {
    await at(`/?${view}&project=acme`);
    await userEvent.keyboard("p");
    expect(popup()).toBeNull();
  });

  it("filters, and Enter sets the Inbox's Project as its Project filter does", async () => {
    await at("/?view=inbox&project=acme&list=tickets");
    await userEvent.keyboard("p");
    await userEvent.keyboard("BET{Enter}");
    expect(popup()).toBeNull();
    expect(address()).toEqual({ view: "inbox", project: "beta", list: "tickets" });
  });

  it("chooses with the arrows on the Usage view, All Projects clearing the Project", async () => {
    await at("/?view=usage&project=acme&days=90");
    await userEvent.keyboard("p");
    expect(choices()).toEqual(["All Projects", "Acme", "Beta"]);
    await userEvent.keyboard("{ArrowDown}{Enter}");
    expect(address()).toEqual({ view: "usage", project: "beta", days: "90" });
    await userEvent.keyboard("p{ArrowUp}{ArrowUp}{Enter}");
    expect(address()).toEqual({ view: "usage", days: "90" });
  });

  it("just closes when the current Project is chosen", async () => {
    await at("/?view=usage&project=acme");
    const [before, entries] = [window.location.search, window.history.length];
    await userEvent.keyboard("p{Enter}");
    expect(popup()).toBeNull();
    expect(window.location.search).toBe(before);
    expect(window.history.length).toBe(entries);
  });

  it("leaves All Projects out with a Sole Project, starting on it", async () => {
    await at("/?view=inbox", await world({ sole: true }));
    await userEvent.keyboard("p");
    expect(choices()).toEqual(["Acme"]);
    expect(screen.getByRole("option", { selected: true })).toHaveTextContent("Acme");
  });

  it("is ignored while a popup is open", async () => {
    await at("/?view=inbox&project=acme");
    await userEvent.keyboard("/");
    (document.activeElement as HTMLElement).blur();
    await userEvent.keyboard("p");
    expect(popup()).toBeNull();
  });

  it("tells assistive technology p on the Project picker's button, without drawing it", async () => {
    await at("/?view=board&project=acme");
    const button = projectPicker(document.body);
    expect(button).toHaveAttribute("aria-keyshortcuts", "p");
    expect(button).toHaveTextContent(/^Acme\s*\S?$/);
    expect(button).toHaveAccessibleName(/^Projects.*Acme$/);
  });
});
