// The Keyboard shortcuts popup's key (Spec code-central-1420): the real App on
// a WASM Core world, driven by keys.
import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { newWorld } from "../api/core/core";
import { renderApp, scenario, settle } from "../focus/worldTesting";
import { POPUP_CHORDS, SHORTCUTS } from "./table";

async function at(path: string) {
  const w = await newWorld();
  await scenario(w).project("acme", "Acme");
  await renderApp(w, path);
  await settle(w);
}

const popup = () => screen.queryByRole("dialog", { name: "Keyboard shortcuts" });
const rows = () => within(popup()!).getAllByRole("term").map((t) => [t.textContent, t.nextElementSibling?.textContent]);

describe("?", () => {
  afterEach(() => vi.restoreAllMocks());

  it.each(["inbox", "board", "activity", "usage", "focus", "ci"])("opens the popup on %s", async (view) => {
    await at(`/?view=${view}&project=acme`);
    await userEvent.keyboard("?");
    expect(popup()).toBeInTheDocument();
  });

  it("lists every shortcut of the table, then the chords, under their headings", async () => {
    vi.spyOn(navigator, "platform", "get").mockReturnValue("MacIntel");
    await at("/?view=inbox&project=acme");
    await userEvent.keyboard("?");
    const table = SHORTCUTS.map((s) => [s.keys.join(" "), s.does]);
    const chords = POPUP_CHORDS.map((c) => [`⌘${c.chord}`, c.does]);
    expect(rows()).toEqual([...table, ...chords]);
    const headings = within(popup()!).getAllByRole("region").map((r) => r.getAttribute("aria-label"));
    expect(headings).toEqual(["Go to", "New", "Other", "In a free-text popup"]);
  });

  it("shows Ctrl off a Mac", async () => {
    vi.spyOn(navigator, "platform", "get").mockReturnValue("Win32");
    await at("/?view=inbox&project=acme");
    await userEvent.keyboard("?");
    expect(rows()).toContainEqual(["Ctrl⇧↵", "Save as Draft"]);
  });

  it("closes on Escape", async () => {
    await at("/?view=inbox&project=acme");
    await userEvent.keyboard("?{Escape}");
    expect(popup()).toBeNull();
  });
});
