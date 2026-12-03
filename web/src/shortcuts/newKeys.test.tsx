// The New Keyboard shortcuts (Spec code-central-1420): the real App on a WASM
// Core world, opening the popups of the view's + New ▾.
import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { newWorld } from "../api/core/core";
import { renderApp, scenario, settle } from "../focus/worldTesting";

async function world() {
  const w = await newWorld();
  const s = scenario(w);
  await s.project("acme", "Acme");
  await s.project("beta", "Beta");
  return w;
}

const popups = [
  ["nr", "New requirement"],
  ["nm", "New Map"],
  ["ns", "New Small Change"],
  ["nb", "New Bug"],
] as const;

describe("the New keys", () => {
  it.each(popups)("%s opens %s on the Inbox", async (keys, name) => {
    await renderApp(await world(), "/?view=inbox&project=acme");
    await userEvent.keyboard(keys);
    expect(screen.getByRole("dialog", { name })).toBeInTheDocument();
  });

  it.each(["board", "focus"])("open the popup on the %s view, and submitting says what was added", async (view) => {
    const w = await world();
    await renderApp(w, `/?view=${view}&project=acme`);
    await userEvent.keyboard("ns");
    const modal = screen.getByRole("dialog", { name: "New Small Change" });
    await userEvent.type(within(modal).getByRole("textbox"), "Offline mode");
    await userEvent.click(within(modal).getByRole("button", { name: "Submit small change" }));
    await settle(w);
    expect(screen.getByText("Small Change added")).toBeInTheDocument();
  });

  it("open what was made on the Inbox, as the menu item does", async () => {
    const w = await world();
    await renderApp(w, "/?view=inbox&project=acme");
    await userEvent.keyboard("ns");
    const modal = screen.getByRole("dialog", { name: "New Small Change" });
    await userEvent.type(within(modal).getByRole("textbox"), "Offline mode");
    await userEvent.click(within(modal).getByRole("button", { name: "Submit small change" }));
    await settle(w);
    expect(window.location.search).toContain("ticket=");
  });

  it("apply the Last Project", async () => {
    await renderApp(await world(), "/?view=inbox");
    await userEvent.keyboard("nb");
    await userEvent.selectOptions(within(screen.getByRole("dialog")).getByRole("combobox", { name: "Project" }), "beta");
    await userEvent.keyboard("{Escape}");
    await userEvent.keyboard("nr");
    expect(within(screen.getByRole("dialog")).getByRole("combobox", { name: "Project" })).toHaveValue("beta");
  });

  it.each(["activity", "usage", "options&from=inbox"])("do nothing on the %s view", async (view) => {
    await renderApp(await world(), `/?view=${view}&project=acme`);
    await userEvent.keyboard("nrnmnsnb");
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("do nothing once the view with + New ▾ is left", async () => {
    await renderApp(await world(), "/?view=inbox&project=acme");
    await userEvent.keyboard("ga");
    await userEvent.keyboard("nr");
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("show on the menu items, hidden from assistive technology", async () => {
    await renderApp(await world(), "/?view=inbox&project=acme");
    await userEvent.click(screen.getByRole("button", { name: "More to create" }));
    const menu = screen.getByRole("menu");
    for (const [name, keys] of [["Requirement", "n r"], ["Map", "n m"], ["Small Change", "n s"], ["Bug", "n b"]]) {
      const item = within(menu).getByRole("menuitem", { name });
      expect(item).toHaveAttribute("aria-keyshortcuts", keys);
      expect(within(item).getByText(keys)).toHaveAttribute("aria-hidden", "true");
    }
  });
});
