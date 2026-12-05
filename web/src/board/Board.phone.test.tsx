// The Board on the phone (Spec code-central-1495): the real App at phone
// width. The Phone head holds the title, + New ▾, the Project picker button
// and the Controls row of the Ticket/Spec toggle and Columns ▾; no Back-to
// button, and the Board's columns still show under it.
import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it } from "vitest";
import { atPhoneWidth } from "../phone/phoneLayoutTesting";
import { board, click, loaded, renderApp, world } from "./Board.testutil";

beforeEach(() => {
  localStorage.clear();
  atPhoneWidth();
});

const head = () => within(board()).getByRole("banner");
const controls = () => within(head()).getByRole("group", { name: "Board controls" });

describe("the Board's Phone head", () => {
  it("holds the title, + New ▾ and the Project picker button", async () => {
    await renderApp(await world(), "/?view=board&project=acme");
    expect(within(head()).getByRole("heading", { level: 1, name: "Board" })).toBeInTheDocument();
    expect(within(head()).getByRole("button", { name: "New requirement" })).toBeInTheDocument();
    expect(within(head()).getByRole("button", { name: "Project: Acme" })).toBeInTheDocument();
  });

  it("chooses the Project from the picker button", async () => {
    await renderApp(await world(), "/?view=board&project=acme");
    await click(within(head()).getByRole("button", { name: "Project: Acme" }));
    const popup = screen.getByRole("dialog", { name: "Choose a Project" });
    await click(within(within(popup).getByRole("listbox")).getByRole("option", { name: /Beta/ }));
    expect(window.location.search).toBe("?view=board&project=beta");
  });

  it("puts the Ticket/Spec toggle and Columns ▾ in one Controls row", async () => {
    await renderApp(await world(), "/?view=board&project=acme");
    const row = within(controls());
    expect(row.getByRole("group", { name: "Group the board" })).toBeInTheDocument();
    expect(row.getByRole("button", { name: /^Columns/ })).toBeInTheDocument();
  });

  it("groups by Spec from the toggle and hides a column from Columns ▾", async () => {
    await renderApp(await world(), "/?view=board&project=acme");
    await click(within(controls()).getByRole("button", { name: "Spec" }));
    expect(window.location.search).toContain("group=spec");
    await click(within(controls()).getByRole("button", { name: /^Columns/ }));
    await click(within(controls()).getByRole("checkbox", { name: "Done" }));
    expect(window.location.search).toContain("hide=");
    loaded();
  });

  it("has no Back-to button", async () => {
    await renderApp(await world(), "/?view=board&project=acme");
    expect(within(board()).queryByRole("button", { name: /^Back to/ })).toBeNull();
  });

  it("opens a Ticket's popup from a card", async () => {
    await renderApp(await world(), "/?view=board&project=acme");
    await userEvent.click(loaded());
    expect(window.location.search).toContain("popup=");
  });
});
