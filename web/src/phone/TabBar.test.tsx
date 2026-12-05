// The Tab bar and the More sheet: the real App on a WASM Core world, at
// phone width. Below the breakpoint every view has the Tab bar, Focus with
// the Needs Me count, the Inbox and More, whose full-screen sheet reaches
// every other view; above it nothing changes.
import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import type { World } from "../api/core/core";
import { focus, renderApp, settle, waiting } from "../focus/worldTesting";
import { storeList } from "../inbox/rememberedList";
import { atPhoneWidth } from "./phoneLayoutTesting";

const tabBar = () => screen.getByRole("navigation", { name: "Tab bar" });
const tab = (name: string | RegExp) => within(tabBar()).getByRole("link", { name });
const more = () => screen.getByRole("dialog", { name: "More" });
// entries are the More sheet's entries in order, each without its count.
const entries = () => within(more()).getAllByRole("listitem").map((e) => e.textContent?.replace(/\s*\d+$/, ""));
const params = () => new URLSearchParams(window.location.search);

// atPhone is waiting's world, with acme in scope unless allProjects, opened
// at url on a phone-sized screen.
async function atPhone(url: string, allProjects = false) {
  atPhoneWidth();
  const { w, s } = await waiting();
  if (allProjects) await s.project("beta", "Beta");
  await renderApp(w, url);
  return w;
}

async function tap(w: World, el: HTMLElement) {
  await userEvent.click(el);
  await settle(w);
}

async function openMore(w: World) {
  await tap(w, within(tabBar()).getByRole("button", { name: "More" }));
  return more();
}

describe("the Tab bar", () => {
  it.each(["focus", "inbox", "board", "activity", "project-options&project=acme", "ci", "usage", "options"])(
    "is on the %s view below the breakpoint, with Focus, the Inbox and More",
    async (view) => {
      await atPhone(`/?view=${view}`);
      expect(tab(/^Focus/)).toBeInTheDocument();
      expect(tab("Inbox")).toBeInTheDocument();
      expect(within(tabBar()).getByRole("button", { name: "More" })).toBeInTheDocument();
    },
  );

  it("isn't there above the breakpoint", async () => {
    const { w } = await waiting();
    await renderApp(w, "/?view=inbox");
    expect(screen.queryByRole("navigation", { name: "Tab bar" })).toBeNull();
  });

  it("counts Needs Me on the Focus tab and marks the view showing", async () => {
    const w = await atPhone("/?view=inbox&project=acme");
    expect(tab("Focus 3")).not.toHaveAttribute("aria-current");
    expect(tab("Inbox")).toHaveAttribute("aria-current", "page");

    await tap(w, tab("Focus 3"));
    expect(params().get("view")).toBe("focus");
    expect(tab("Focus 3")).toHaveAttribute("aria-current", "page");

    await tap(w, tab("Inbox"));
    expect(params().get("view")).toBe("inbox");
  });

  it("replaces Focus Mode's Exit and Search", async () => {
    await atPhone("/?view=focus");
    expect(within(focus()).queryByRole("button", { name: "Exit" })).toBeNull();
    expect(within(focus()).queryByRole("button", { name: "Search" })).toBeNull();
    expect(within(focus()).getByRole("button", { name: "New requirement" })).toBeInTheDocument();
  });
});

describe("the More sheet", () => {
  it("reaches every other view, with Project Options while a Project is in scope and no Keyboard shortcuts", async () => {
    const w = await atPhone("/?view=focus&project=acme");
    await openMore(w);
    expect(entries()).toEqual(["Search", "Board", "Activity", "Project Options", "CI", "Usage", "Options"]);
  });

  it("leaves Project Options out under All Projects", async () => {
    const w = await atPhone("/?view=focus", true);
    await openMore(w);
    expect(entries()).toEqual(["Search", "Board", "Activity", "CI", "Usage", "Options"]);
  });

  it("opens the view tapped and closes, with More the current tab", async () => {
    const w = await atPhone("/?view=focus&project=acme");
    await openMore(w);
    await tap(w, within(more()).getByRole("link", { name: "Project Options" }));

    expect(screen.queryByRole("dialog", { name: "More" })).toBeNull();
    expect(params().get("view")).toBe("project-options");
    expect(within(tabBar()).getByRole("button", { name: "More" })).toHaveAttribute("aria-current", "page");
  });

  it("opens Search", async () => {
    const w = await atPhone("/?view=inbox&project=acme");
    await openMore(w);
    await tap(w, within(more()).getByRole("button", { name: "Search" }));

    expect(screen.queryByRole("dialog", { name: "More" })).toBeNull();
    expect(within(screen.getByRole("dialog", { name: "Search" })).getByRole("combobox", { name: "Search" })).toHaveFocus();
  });
});

describe("the Inbox tab and the Remembered list", () => {
  it("links to the Remembered list from another view, in the Project in scope, with nothing selected", async () => {
    storeList({ list: "tickets" });
    const w = await atPhone("/?view=focus&project=acme");
    expect(tab("Inbox")).toHaveAttribute("href", "?view=inbox&project=acme&list=tickets");
    await tap(w, tab("Inbox"));
    expect(params().get("list")).toBe("tickets");
  });

  it("leaves the Inbox as it is, with a Ticket open", async () => {
    storeList({ list: "tickets" });
    const w = await atPhone("/?view=inbox&project=acme&state=Ready&ticket=acme-2");
    await tap(w, tab("Inbox"));
    expect(params().get("state")).toBe("Ready");
    expect(params().get("ticket")).toBe("acme-2");
  });
});
