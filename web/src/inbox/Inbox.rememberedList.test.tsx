// The Remembered list through the real App: a pick in the rail is kept, the
// ways into the Inbox that name no list open it, and the ones that name
// their own, or an address, don't touch it.
import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { focus, renderApp, waiting } from "../focus/worldTesting";
import { nav, params } from "./Inbox.testutil";
import { storedList, storeList } from "./rememberedList";

const pick = (name: RegExp) => userEvent.click(within(nav()).getByRole("button", { name }));
const click = (el: HTMLElement) => userEvent.click(el);

describe("picking a list in the rail", () => {
  it.each([
    ["Needs Me", /^Needs Me/, {}],
    ["All Tickets", /^All Tickets/, { list: "tickets" }],
    ["a State", /^Ready/, { state: "Ready" }],
  ] as const)("keeps %s", async (_, name, kept) => {
    const { w } = await waiting();
    await renderApp(w, "/?view=inbox&state=Draft");
    await pick(name);
    expect(storedList()).toEqual(kept);
  });

  it("isn't changed by arriving on a list by address", async () => {
    const { w } = await waiting();
    await renderApp(w, "/?view=inbox&list=tickets");
    expect(storedList()).toEqual({});
  });
});

describe("leaving a view with no back", () => {
  it.each([
    ["board", "Board"],
    ["activity", "Activity"],
    ["ci", "CI"],
    ["usage", "Usage"],
  ])("opens the Remembered list from the %s view", async (view, name) => {
    storeList({ state: "Ready" });
    const { w } = await waiting();
    await renderApp(w, `/?view=${view}&project=acme`);
    await click(within(screen.getByRole("main", { name })).getByRole("button", { name: "Back to the Inbox" }));
    expect(params().toString()).toBe("view=inbox&project=acme&state=Ready");
  });

  it("returns to Needs Me when the view was opened from it", async () => {
    storeList({ state: "Ready" });
    const { w } = await waiting();
    await renderApp(w, "/?view=board&back=view%3Dinbox");
    await click(within(screen.getByRole("main", { name: "Board" })).getByRole("button", { name: "Back to the Inbox" }));
    expect(params().toString()).toBe("view=inbox");
  });
});

describe("the other general ways into the Inbox", () => {
  it("opens the Remembered list from Focus Mode's Exit", async () => {
    storeList({ list: "tickets" });
    const { w } = await waiting();
    await renderApp(w, "/?view=focus&project=acme");
    await click(within(focus()).getByRole("button", { name: "Exit" }));
    expect(params().toString()).toBe("view=inbox&project=acme&list=tickets");
  });

  it("opens the Remembered list in the Project from Project Options' Back", async () => {
    storeList({ list: "requirements" });
    const { w } = await waiting();
    await renderApp(w, "/?view=project-options&project=acme");
    // waits: Project Options lists the Projects once they load
    await click(await screen.findByRole("link", { name: "Back to the inbox" }));
    expect(params().toString()).toBe("view=inbox&project=acme&list=requirements");
  });

  it("is Needs Me when none is kept", async () => {
    const { w } = await waiting();
    await renderApp(w, "/?view=focus&project=acme");
    await click(within(focus()).getByRole("button", { name: "Exit" }));
    expect(params().toString()).toBe("view=inbox&project=acme");
  });
});
