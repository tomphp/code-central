// Focus Mode's ticket= link: the real App on a WASM Core world, opened as a
// tapped Push Notification opens it. It starts on that Ticket's Focus Item,
// carries on in the usual order, and drops the parameter once applied.
import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { acme, allClearOn, focus, renderApp, settle, waiting } from "./worldTesting";

const item = () => within(focus()).getByRole("article", { name: "Focus Item" });

describe("the ticket= link", () => {
  it("opens on that Ticket's Focus Item, then continues in the usual order", async () => {
    const { w, review } = await waiting();
    await renderApp(w, `/?view=focus&ticket=${review}`);
    expect(within(item()).getByText("Login page")).toBeInTheDocument();

    await userEvent.click(within(item()).getByRole("button", { name: "Skip" }));
    await settle(w);
    expect(within(item()).getByText("Pick a colour")).toBeInTheDocument();
  });

  it("opens on a Round's first open Question", async () => {
    const { w, asked } = await waiting();
    await renderApp(w, `/?view=focus&ticket=${asked}`);
    expect(within(item()).getByText("Pick a colour")).toBeInTheDocument();
    expect(within(item()).getAllByRole("textbox").length).toBeGreaterThan(0);
  });

  it("removes the parameter from the URL once applied", async () => {
    const { w, review } = await waiting();
    await renderApp(w, `/?view=focus&project=acme&ticket=${review}`);
    await settle(w);
    expect(window.location.search).toBe("?view=focus&project=acme");
  });

  it("opens as usual, saying the Ticket needs nothing, when it has no Focus Item", async () => {
    const { w, s } = await acme();
    await allClearOn(w);
    const ready = await s.ticket("acme", { title: "Pick a colour" });
    await s.ticket("acme", { title: "Login page", state: "In Review" });
    await renderApp(w, `/?view=focus&ticket=${ready}`);
    await settle(w);

    expect(within(focus()).getByRole("status")).toHaveTextContent("#2 needs nothing from you now");
    expect(within(item()).getByText("Login page")).toBeInTheDocument();
    expect(window.location.search).toBe("?view=focus");
  });

  it("says it too when nothing needs the human at all", async () => {
    const { w, s } = await acme();
    await allClearOn(w);
    const ready = await s.ticket("acme", { title: "Pick a colour" });
    await renderApp(w, `/?view=focus&ticket=${ready}`);
    await settle(w);

    expect(within(focus()).getByRole("status")).toHaveTextContent("needs nothing from you now");
    expect(screen.getByRole("region", { name: "All clear" })).toBeInTheDocument();
  });
});
