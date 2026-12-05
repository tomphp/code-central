// The go-to Keyboard shortcuts (Spec code-central-1420): the real App on a
// WASM Core world, driven by keys and read from the address.
import { fireEvent, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { newWorld } from "../api/core/core";
import { renderApp, scenario, settle } from "../focus/worldTesting";

async function world({ focusPopup = false } = {}) {
  const w = await newWorld();
  const s = scenario(w);
  await s.project("acme", "Acme");
  await s.project("beta", "Beta");
  await s.ticket("acme", { title: "Login page", state: "Failed" });
  if (focusPopup) await s.human("/api/set_options", { focus_clear: "all_clear", focus_popup: "on" });
  return w;
}

const address = () => Object.fromEntries(new URLSearchParams(window.location.search));
const nav = () => screen.getByRole("navigation", { name: "Filters" });

// unmoved is that keys leave the address and the history as they were.
async function unmoved(keys: () => Promise<unknown> | void) {
  const [before, entries] = [window.location.search, window.history.length];
  await keys();
  expect(window.location.search).toBe(before);
  expect(window.history.length).toBe(entries);
}

describe("the go-to keys", () => {
  it("g b opens the Board on the Project, and its Back returns to where it came from", async () => {
    const w = await world();
    await renderApp(w, "/?view=inbox&project=acme&list=tickets");
    await userEvent.keyboard("gb");
    expect(address()).toEqual({ view: "board", project: "acme", back: "view=inbox&project=acme&list=tickets" });
    await settle(w);
    await userEvent.click(screen.getByRole("button", { name: "Back to the Inbox" }));
    expect(address()).toEqual({ view: "inbox", project: "acme", list: "tickets" });
  });

  it("g a opens the Activity view on the Project, returning to Focus Mode", async () => {
    await renderApp(await world(), "/?view=focus&project=acme");
    await userEvent.keyboard("ga");
    expect(address()).toEqual({ view: "activity", project: "acme", back: "view=focus&project=acme" });
  });

  it("g b from a view the Board doesn't return to returns to the Inbox, as its address always does", async () => {
    const w = await world();
    await renderApp(w, "/?view=usage&project=acme");
    await userEvent.keyboard("gb");
    expect(address()).toMatchObject({ view: "board", project: "acme" });
    await settle(w);
    await userEvent.click(screen.getByRole("button", { name: "Back to the Inbox" }));
    expect(address()).toMatchObject({ view: "inbox" });
  });

  const views = ["view=board&project=acme", "view=activity&project=acme", "view=focus&project=acme", "view=usage&project=acme", "view=options&from=inbox&project=acme", "view=inbox&project=acme&state=Ready"];
  it.each(views)("from %s, g i, g r, g t and g f go to their views keeping the Project", async (from) => {
    const w = await world();
    for (const [keys, want] of [
      ["gi", { view: "inbox", project: "acme" }],
      ["gr", { view: "inbox", project: "acme", list: "requirements" }],
      ["gt", { view: "inbox", project: "acme", list: "tickets" }],
      ["gf", { view: "focus", project: "acme" }],
    ] as const) {
      await renderApp(w, `/?${from}`);
      await userEvent.keyboard(keys);
      expect(address()).toEqual(want);
    }
  });

  it.each([
    ["gi", "view=inbox&project=acme"],
    ["gr", "view=inbox&project=acme&list=requirements"],
    ["gt", "view=inbox&project=acme&list=tickets"],
    ["gb", "view=board&project=acme&group=spec"],
    ["ga", "view=activity&project=acme"],
    ["gf", "view=focus&project=acme"],
  ])("%s on its own view and list does nothing", async (keys, at) => {
    await renderApp(await world(), `/?${at}`);
    await unmoved(() => userEvent.keyboard(keys));
  });

  it("drops a sequence on Escape or an unknown second key", async () => {
    await renderApp(await world(), "/?view=inbox&project=acme");
    await unmoved(() => userEvent.keyboard("g{Escape}b"));
    await unmoved(() => userEvent.keyboard("gxb"));
  });

  it("drops a sequence on a key that may not act", async () => {
    await renderApp(await world(), "/?view=inbox&project=acme");
    await unmoved(() => userEvent.keyboard("g{Alt>}x{/Alt}b"));
  });

  it("tells assistive technology g f on the Focus button, without drawing it", async () => {
    await renderApp(await world(), "/?view=inbox");
    const focus = within(nav()).getByRole("button", { name: "Focus" });
    expect(focus).toHaveAttribute("aria-keyshortcuts", "g f");
    expect(focus).toHaveTextContent(/^Focus$/);
  });
});

describe("the keys are ignored", () => {
  it("while typing in a text field", async () => {
    await renderApp(await world(), "/?view=inbox&project=acme&list=tickets");
    const box = document.body.appendChild(document.createElement("input"));
    try {
      await userEvent.click(box);
      await unmoved(() => userEvent.keyboard("gb"));
    } finally {
      box.remove();
    }
  });

  it("while the Focus popup is open", async () => {
    await renderApp(await world({ focusPopup: true }), "/?view=inbox&project=acme");
    expect(screen.getByRole("dialog", { name: "Focus popup" })).toBeInTheDocument();
    await unmoved(() => userEvent.keyboard("gb"));
  });

  it("while Search is open, focus off its field", async () => {
    await renderApp(await world(), "/?view=inbox&project=acme");
    await userEvent.keyboard("/");
    (document.activeElement as HTMLElement).blur();
    await unmoved(() => userEvent.keyboard("gb"));
  });

  it.each(["Meta", "Control", "Alt"])("with %s held", async (modifier) => {
    await renderApp(await world(), "/?view=inbox&project=acme");
    await unmoved(() => userEvent.keyboard(`{${modifier}>}gb{/${modifier}}`));
  });

  it("on a repeat", async () => {
    await renderApp(await world(), "/?view=inbox&project=acme");
    await unmoved(() => {
      fireEvent.keyDown(document.body, { key: "g" });
      fireEvent.keyDown(document.body, { key: "b", repeat: true });
    });
  });

  it("from + New ▾'s open menu", async () => {
    const w = await world();
    await renderApp(w, "/?view=inbox&project=acme");
    await userEvent.click(within(nav()).getByRole("button", { name: "More to create" }));
    await settle(w);
    expect(screen.getByRole("menu")).toContainElement(document.activeElement as HTMLElement);
    await unmoved(() => userEvent.keyboard("gb"));
  });
});
