// What the New popups remember: the Last Project under All Projects and each
// kind's Unsent text. On a WASM Core world, through + New ▾, which on a phone
// is in the Inbox head.
import { cleanup, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import type { Api } from "../api/api";
import { settle } from "../worldTesting";
import { atPhoneWidth } from "../phone/phoneLayoutTesting";
import { world, renderApp, nav, startWorld } from "./Inbox.testutil";

const menuButton = () => within(nav()).getByRole("button", { name: "More to create" });
const dialog = () => screen.getByRole("dialog");
const projectSelect = () => within(dialog()).getByRole("combobox", { name: "Project" });
const textBox = () => within(dialog()).getByRole("textbox");

async function openFromMenu(item: string) {
  await userEvent.click(menuButton());
  await userEvent.click(within(screen.getByRole("menu")).getByRole("menuitem", { name: item }));
}

async function openPlus() {
  await userEvent.click(within(nav()).getByRole("button", { name: "New requirement" }));
}

const openPlusInPhoneHead = () => userEvent.click(within(screen.getByRole("banner")).getByRole("button", { name: "New requirement" }));

const cancel = () => userEvent.click(within(dialog()).getByRole("button", { name: "Cancel" }));

describe("a New popup on a phone", () => {
  it("is full-screen and keeps its Project, text, Straight to Spec and actions", async () => {
    atPhoneWidth();
    await renderApp(await world());
    await openPlusInPhoneHead();
    expect(dialog()).toHaveClass("modal-full");
    expect(projectSelect()).toBeInTheDocument();
    expect(textBox()).toBeInTheDocument();
    expect(within(dialog()).getByRole("checkbox", { name: /Straight to Spec/ })).toBeInTheDocument();
    for (const name of ["Cancel", "Save as Draft", "Submit requirement", "Close"]) {
      expect(within(dialog()).getByRole("button", { name })).toBeInTheDocument();
    }
  });
});

describe("the Last Project", () => {
  it.each([
    ["Cancel", cancel],
    ["Escape", () => userEvent.keyboard("{Escape}")],
    [
      "Submit",
      async () => {
        await userEvent.type(textBox(), "Crashes on save");
        await userEvent.click(within(dialog()).getByRole("button", { name: "Submit bug" }));
      },
    ],
  ])("is the Project a Bug popup was closed on by %s, for the next Requirement", async (_, close) => {
    const w = await world();
    await renderApp(w);
    await openFromMenu("Bug");
    await userEvent.selectOptions(projectSelect(), "beta");
    await close();
    await settle(w);

    await openPlus();
    expect(projectSelect()).toHaveValue("beta");
  });

  it("is the first Project when closed without touching the select", async () => {
    await renderApp(await world());
    await openPlus();
    await cancel();
    await openFromMenu("Map");
    expect(projectSelect()).toHaveValue("acme");
  });

  it("is kept across a reload", async () => {
    const w = await world();
    await renderApp(w);
    await openPlus();
    await userEvent.selectOptions(projectSelect(), "beta");
    await cancel();
    cleanup();

    await renderApp(w);
    await openPlus();
    expect(projectSelect()).toHaveValue("beta");
  });

  it("falls back to the first active Project once archived, and comes back once unarchived", async () => {
    const { w } = await startWorld("acme", "beta", "gamma");
    await renderApp(w);
    await openPlus();
    await userEvent.selectOptions(projectSelect(), "beta");
    await cancel();

    await w.api.archiveProject("beta");
    await settle(w);
    await openPlus();
    expect(projectSelect()).toHaveValue("acme");

    await w.api.unarchiveProject("beta");
    await settle(w);
    expect(projectSelect()).toHaveValue("beta");
  });

  it("is neither used nor changed by a filtered Project", async () => {
    const w = await world();
    await renderApp(w);
    await openPlus();
    await userEvent.selectOptions(projectSelect(), "beta");
    await cancel();
    cleanup();

    await renderApp(w, "/?project=acme");
    await openPlus();
    expect(within(dialog()).queryByRole("combobox")).toBeNull();
    await cancel();
    cleanup();

    await renderApp(w);
    await openPlus();
    expect(projectSelect()).toHaveValue("beta");
  });
});

describe("the Unsent text", () => {
  it("is kept when the popup is cancelled, and after a reload", async () => {
    const w = await world();
    await renderApp(w);
    await openPlus();
    await userEvent.type(textBox(), "Half a thought");
    await cancel();

    await openPlus();
    expect(textBox()).toHaveValue("Half a thought");
    await userEvent.keyboard("{Escape}");
    cleanup();

    await renderApp(w);
    await openPlus();
    expect(textBox()).toHaveValue("Half a thought");
  });

  it("is kept per kind, and shared by + New and the menu's Requirement", async () => {
    await renderApp(await world());
    await openFromMenu("Bug");
    await userEvent.type(textBox(), "A bug");
    await cancel();

    await openPlus();
    expect(textBox()).toHaveValue("");
    await userEvent.type(textBox(), "A requirement");
    await cancel();

    await openFromMenu("Requirement");
    expect(textBox()).toHaveValue("A requirement");
    await cancel();
    await openFromMenu("Bug");
    expect(textBox()).toHaveValue("A bug");
  });

  it("stays when the Project select or the Projects filter changes", async () => {
    await renderApp(await world());
    await openPlus();
    await userEvent.type(textBox(), "Stay put");
    await userEvent.selectOptions(projectSelect(), "beta");
    expect(textBox()).toHaveValue("Stay put");
    await cancel();

    await userEvent.click(within(nav()).getByRole("button", { name: /^Acme/ }));
    await openPlus();
    expect(textBox()).toHaveValue("Stay put");
  });

  it("is cleared by a successful Submit", async () => {
    const w = await world();
    await renderApp(w);
    await openPlus();
    await userEvent.type(textBox(), "Offline mode");
    await userEvent.click(within(dialog()).getByRole("button", { name: "Submit requirement" }));
    await settle(w);

    await openPlus();
    expect(textBox()).toHaveValue("");
  });

  it("is cleared by a successful Save as Draft", async () => {
    const w = await world();
    await renderApp(w);
    await openFromMenu("Small Change");
    await userEvent.type(textBox(), "Rename it");
    await userEvent.click(within(dialog()).getByRole("button", { name: "Save as Draft" }));
    await settle(w);

    await openFromMenu("Small Change");
    expect(textBox()).toHaveValue("");
  });

  it("is kept when a submit is refused", async () => {
    const w = await world();
    const refusing: Api = {
      ...w.api,
      submitSmallChange: async () => {
        throw new Error("the Project is archived");
      },
    };
    await renderApp(w, "/", refusing);
    await openFromMenu("Small Change");
    await userEvent.type(textBox(), "Rename it");
    await userEvent.click(within(dialog()).getByRole("button", { name: "Submit small change" }));
    await settle(w);
    await cancel();

    await openFromMenu("Small Change");
    expect(textBox()).toHaveValue("Rename it");
  });

  it("is not shown by a popup that remembers nothing, like Straight to Spec", async () => {
    await renderApp(await world());
    await openPlus();
    await userEvent.type(textBox(), "Mine");
    await userEvent.click(within(dialog()).getByRole("checkbox", { name: /Straight to Spec/ }));
    await cancel();

    await openPlus();
    expect(within(dialog()).getByRole("checkbox", { name: /Straight to Spec/ })).not.toBeChecked();
  });
});
