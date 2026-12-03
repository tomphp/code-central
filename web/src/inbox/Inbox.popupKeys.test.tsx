// The free-text popup's own keys: ⌘↵ / Ctrl↵ submits, ⌘⇧↵ / Ctrl⇧↵ saves a draft, and the buttons' tooltips name them.
import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { settle } from "../worldTesting";
import { world, renderApp, nav } from "./Inbox.testutil";

const dialog = () => screen.getByRole("dialog");
const textBox = () => within(dialog()).getByRole("textbox");
const button = (name: string) => within(dialog()).getByRole("button", { name });

async function openRequirement() {
  const w = await world();
  await renderApp(w);
  await userEvent.click(within(nav()).getByRole("button", { name: "New requirement" }));
  return w;
}

async function openBug() {
  const w = await world();
  await renderApp(w);
  await userEvent.click(within(nav()).getByRole("button", { name: "More to create" }));
  await userEvent.click(within(screen.getByRole("menu")).getByRole("menuitem", { name: "Bug" }));
  return w;
}

afterEach(() => vi.restoreAllMocks());

describe.each([
  ["⌘", "Meta", "MacIntel"],
  ["Ctrl", "Control", "Win32"],
])("the popup keys with %s", (mod, key, platform) => {
  const chord = (rest: string) => userEvent.keyboard(`{${key}>}${rest}{/${key}}`);
  const onPlatform = () => vi.spyOn(navigator, "platform", "get").mockReturnValue(platform);

  it("names the chords in the buttons' tooltips", async () => {
    onPlatform();
    await openRequirement();
    expect(button("Submit requirement")).toHaveAttribute("title", `${mod}↵`);
    expect(button("Save as Draft")).toHaveAttribute("title", `${mod}⇧↵`);
  });

  it("submits from the text box, the Project select and the Straight checkbox, without a newline", async () => {
    onPlatform();
    const w = await openRequirement();
    await userEvent.type(textBox(), "Dark mode");
    await chord("{Enter}");
    await settle(w);

    expect(w.calls).toContain("submitRequirement");
    expect(screen.queryByRole("dialog")).toBeNull();
    expect((await w.api.findSpecs("acme")).map((s) => s.title)).toContain("Dark mode");
  });

  it.each([
    ["the Project select", () => within(dialog()).getByRole("combobox", { name: "Project" })],
    ["the Straight to Spec checkbox", () => within(dialog()).getByRole("checkbox")],
    ["the Cancel button", () => button("Cancel")],
  ])("submits from %s", async (_, target) => {
    onPlatform();
    const w = await openRequirement();
    await userEvent.type(textBox(), "Dark mode");
    target().focus();
    await chord("{Enter}");
    await settle(w);

    expect(w.calls).toContain("submitRequirement");
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("saves a draft with the shifted chord", async () => {
    onPlatform();
    const w = await openBug();
    await userEvent.type(textBox(), "Crashes");
    await chord("{Shift>}{Enter}{/Shift}");
    await settle(w);

    expect(screen.queryByRole("dialog")).toBeNull();
    const created = (await w.api.findTickets("acme")).find((t) => t.title === "Crashes")!;
    expect(created.state).toBe("Draft");
  });

  it("does nothing while the buttons are disabled, and types no newline", async () => {
    onPlatform();
    const w = await openRequirement();
    await chord("{Enter}");
    await chord("{Shift>}{Enter}{/Shift}");
    await settle(w);

    expect(w.calls).not.toContain("submitRequirement");
    expect(textBox()).toHaveValue("");
    expect(dialog()).toBeInTheDocument();
  });

  it("submits the other draftable popups too", async () => {
    onPlatform();
    const w = await openBug();
    await userEvent.type(textBox(), "Crashes");
    await chord("{Enter}");
    await settle(w);
    expect(w.calls).toContain("submitBug");
  });
});
