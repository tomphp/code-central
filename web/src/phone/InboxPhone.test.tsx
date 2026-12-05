// The Inbox at phone width: a Phone head titled Inbox with + New, the Project
// picker button and the Lists strip, and an open Ticket or Spec taking the
// screen under a Back bar. Above the breakpoint the rail and three panes are
// as they were.
import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it } from "vitest";
import type { World } from "../api/core/core";
import { STATES } from "../api/types";
import { world, renderApp, startWorld, list, params, requirements } from "../inbox/Inbox.testutil";
import { storedList } from "../inbox/rememberedList";
import { settle } from "../worldTesting";
import { atPhoneWidth } from "./phoneLayoutTesting";

const strip = (name: string) => screen.getByRole("group", { name });
const filterLabels = (name: string) => [...strip(name).querySelectorAll("button.filter")].map((b) => b.textContent?.replace(/\s*\d+$/, ""));
const back = () => screen.getByRole("button", { name: "Back" });
const projectButton = () => within(screen.getByRole("banner")).getByRole("button", { name: /^Project: / });

async function openPicker(w: World) {
  await userEvent.click(projectButton());
  await settle(w);
  return within(screen.getByRole("listbox", { name: "Projects" }));
}

async function chooseProject(w: World, name: RegExp) {
  await openPicker(w);
  await userEvent.click(within(screen.getByRole("listbox", { name: "Projects" })).getByRole("option", { name }));
  await settle(w);
}

async function openInbox(path = "") {
  const w = await world();
  await renderApp(w, `/?view=inbox${path}`);
  return w;
}

describe("the Inbox on a phone", () => {
  beforeEach(atPhoneWidth);

  it("is a head titled Inbox with + New ▾, the Project picker button and the Lists strip, and no Projects strip", async () => {
    await openInbox();
    const head = within(screen.getByRole("banner"));
    expect(head.getByRole("heading", { level: 1, name: "Inbox" })).toBeInTheDocument();
    expect(head.getByRole("button", { name: "New requirement" })).toBeInTheDocument();
    expect(head.getByRole("group", { name: "Lists" })).toBeInTheDocument();
    expect(screen.queryByRole("group", { name: "Projects" })).toBeNull();
  });

  it("opens across All Projects, named on the Project picker button", async () => {
    await openInbox();
    expect(projectButton()).toHaveAccessibleName("Project: All Projects");
  });

  it("lists each Project in the picker popup with its Factory Status dot and no count", async () => {
    const w = await openInbox();
    const options = (await openPicker(w)).getAllByRole("option");
    expect(options.map((o) => o.textContent?.replace("✓", ""))).toEqual(["All Projects", "Acme", "Beta"]);
    expect(options.flatMap((o) => within(o).queryAllByRole("img", { name: /^Factory Status/ }))).toHaveLength(2);
  });

  it("lists an Archived Project under its heading", async () => {
    const { w, s } = await startWorld("acme", "old");
    await s.human(`${s.projectPath("old")}/archive_project`, {});
    await renderApp(w, "/?view=inbox");
    const archived = (await openPicker(w)).getByRole("group", { name: "Archived" });
    expect(within(archived).getByRole("option", { name: /Old/ })).toBeInTheDocument();
  });

  it("has a lists strip: Needs Me, All Tickets, the States, then Specs", async () => {
    await openInbox();
    expect(filterLabels("Lists")).toEqual(["Needs Me", "All Tickets", ...STATES, "Specs"]);
  });

  it("keeps the list picked in the strip, Specs too", async () => {
    await openInbox();
    await userEvent.click(within(strip("Lists")).getByRole("button", { name: /^Specs/ }));
    expect(storedList()).toEqual({ list: "requirements" });
    await userEvent.click(within(strip("Lists")).getByRole("button", { name: /^All Tickets/ }));
    expect(storedList()).toEqual({ list: "tickets" });
  });

  it("scopes to a Project and shows a list on a tap", async () => {
    const w = await openInbox();
    await chooseProject(w, /Acme/);
    await userEvent.click(within(strip("Lists")).getByRole("button", { name: /^Ready/ }));
    await settle(w);
    expect(params().get("project")).toBe("acme");
    expect(projectButton()).toHaveAccessibleName("Project: Acme");
    expect(params().get("state")).toBe("Ready");
    expect(within(strip("Lists")).getByRole("button", { name: /^Ready/ })).toHaveAttribute("aria-pressed", "true");
    expect(within(list()).getAllByRole("link").map((a) => a.dataset.id)).toEqual(["acme-5"]);
  });

  it("keeps the list choice when a Project is chosen from the picker", async () => {
    const w = await openInbox("&state=Ready");
    await chooseProject(w, /Beta/);
    expect(params().get("project")).toBe("beta");
    expect(params().get("state")).toBe("Ready");
  });

  it("shows no rail and no pane while nothing is open", async () => {
    await openInbox();
    expect(screen.queryByRole("navigation", { name: "Filters" })).toBeNull();
    expect(screen.queryByRole("complementary", { name: "Ticket" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Back" })).toBeNull();
  });

  it("has + New in its head", async () => {
    await openInbox();
    await userEvent.click(within(screen.getByRole("banner")).getByRole("button", { name: "New requirement" }));
    expect(screen.getByRole("dialog", { name: "New requirement" })).toBeVisible();
  });
});

describe("an open Ticket or Spec on a phone", () => {
  beforeEach(atPhoneWidth);

  it("takes the screen under a Back bar, which returns to the list", async () => {
    const w = await openInbox("&state=Ready&ticket=acme-5");
    expect(screen.getByRole("complementary", { name: "Ticket" })).toBeVisible();
    expect(screen.queryByRole("main", { name: "Tickets" })).toBeNull();
    expect(screen.queryByRole("heading", { level: 1, name: "Inbox" })).toBeNull();
    expect(screen.queryByRole("button", { name: /^Project: / })).toBeNull();

    await userEvent.click(back());
    await settle(w);
    expect(params().get("ticket")).toBeNull();
    expect(screen.getByRole("heading", { level: 1, name: "Inbox" })).toBeVisible();
    expect(params().get("state")).toBe("Ready");
    expect(list()).toBeVisible();
    expect(screen.queryByRole("button", { name: "Back" })).toBeNull();
  });

  it("opens from a row of the list", async () => {
    const w = await openInbox("&state=Ready");
    await userEvent.click(within(list()).getByRole("link", { name: /Acme ready/ }));
    await settle(w);
    expect(params().get("ticket")).toBe("acme-5");
    expect(back()).toBeVisible();
  });

  it("is a Spec under Back too, leaving the Specs list it was opened from", async () => {
    const w = await requirements();
    await renderApp(w, "/?view=inbox&list=requirements&requirement=acme-15");
    expect(screen.queryByRole("main", { name: "Tickets" })).toBeNull();

    await userEvent.click(back());
    await settle(w);
    expect(params().get("requirement")).toBeNull();
    expect(params().get("list")).toBe("requirements");
    expect(list()).toBeVisible();
  });
});

describe("the Inbox above the breakpoint", () => {
  it("keeps the rail and its three panes, with no Phone head and no Back bar", async () => {
    await openInbox("&ticket=acme-5");
    const rail = screen.getByRole("navigation", { name: "Filters" });
    expect(within(rail).getByRole("heading", { level: 1, name: "Code Central" })).toBeInTheDocument();
    expect(within(rail).getByRole("button", { name: /^All Projects/ })).toBeInTheDocument();
    expect(list()).toBeVisible();
    expect(screen.getByRole("complementary", { name: "Ticket" })).toBeVisible();
    expect(screen.queryByRole("heading", { level: 1, name: "Inbox" })).toBeNull();
    expect(screen.queryByRole("button", { name: /^Project: / })).toBeNull();
    expect(screen.queryByRole("button", { name: "Back" })).toBeNull();
  });
});
