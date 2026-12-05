// The Inbox at phone width: two sideways strips under a head with + New, and
// an open Ticket or Spec taking the screen under a Back bar. Above the
// breakpoint the rail and three panes are as they were.
import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it } from "vitest";
import { STATES } from "../api/types";
import { world, renderApp, list, params, requirements } from "../inbox/Inbox.testutil";
import { storedList } from "../inbox/rememberedList";
import { settle } from "../worldTesting";
import { atPhoneWidth } from "./phoneLayoutTesting";

const strip = (name: string) => screen.getByRole("group", { name });
const filterLabels = (name: string) => [...strip(name).querySelectorAll("button.filter")].map((b) => b.textContent?.replace(/\s*\d+$/, ""));
const back = () => screen.getByRole("button", { name: "Back" });

async function openInbox(path = "") {
  const w = await world();
  await renderApp(w, `/?view=inbox${path}`);
  return w;
}

describe("the Inbox on a phone", () => {
  beforeEach(atPhoneWidth);

  it("opens across All Projects", async () => {
    await openInbox();
    expect(within(strip("Projects")).getByRole("button", { name: /^All Projects/ })).toHaveAttribute("aria-pressed", "true");
  });

  it("has a Projects strip, each Project with its Factory Status dot and count", async () => {
    await openInbox();
    expect(filterLabels("Projects")).toEqual(["All Projects", "Acme", "Beta"]);
    expect(within(strip("Projects")).getAllByRole("img", { name: /^Factory Status/ })).toHaveLength(2);
    expect(within(strip("Projects")).getByRole("button", { name: /^Acme/ })).toHaveTextContent(/\d+$/);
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
    await userEvent.click(within(strip("Projects")).getByRole("button", { name: /^Acme/ }));
    await userEvent.click(within(strip("Lists")).getByRole("button", { name: /^Ready/ }));
    await settle(w);
    expect(params().get("project")).toBe("acme");
    expect(params().get("state")).toBe("Ready");
    expect(within(strip("Lists")).getByRole("button", { name: /^Ready/ })).toHaveAttribute("aria-pressed", "true");
    expect(within(list()).getAllByRole("link").map((a) => a.dataset.id)).toEqual(["acme-5"]);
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
    expect(screen.queryByRole("group", { name: "Projects" })).toBeNull();

    await userEvent.click(back());
    await settle(w);
    expect(params().get("ticket")).toBeNull();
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
  it("keeps the rail and its three panes, with no strips and no Back bar", async () => {
    await openInbox("&ticket=acme-5");
    expect(screen.getByRole("navigation", { name: "Filters" })).toBeInTheDocument();
    expect(list()).toBeVisible();
    expect(screen.getByRole("complementary", { name: "Ticket" })).toBeVisible();
    expect(screen.queryByRole("group", { name: "Projects" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Back" })).toBeNull();
  });
});
