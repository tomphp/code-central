// The Bug badge, the Bug kind label and the Verdict chip, seen in Needs Me,
// the Focus Item, All Tickets and the Ticket view.
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { renderApp as renderInbox, startWorld, list, nav } from "../inbox/Inbox.testutil";
import { renderApp as renderFocus, renderLive } from "../worldTesting";
import { TicketDetail } from "./TicketDetail";
import { VerdictChip } from "./VerdictChip";

describe("the Verdict chip", () => {
  it.each([
    ["confirmed", "Confirmed", "verdict-danger"],
    ["not-reproduced", "Not reproduced", "verdict-neutral"],
    ["not-a-bug", "Not a bug", "verdict-neutral"],
  ])("reads %s as %s", (verdict, text, tone) => {
    render(<VerdictChip verdict={verdict} />);
    expect(screen.getByText(text)).toHaveClass("label", "verdict-chip", tone);
  });

  it.each([[undefined], [""], ["maybe"]])("shows nothing for %j", (verdict) => {
    const { container } = render(<VerdictChip verdict={verdict} />);
    expect(container).toBeEmptyDOMElement();
  });
});

async function bugWorld(tags: Record<string, string> = { verdict: "confirmed" }) {
  const { w, s } = await startWorld("acme");
  const spec = await s.spec("acme", { title: "Login" });
  const bug = await s.ticket("acme", { title: "Login fails", spec, state: "In Review", labels: ["bug"], tags });
  const plain = await s.ticket("acme", { title: "Login page", spec, state: "In Review" });
  return { w, s, bug, plain };
}

describe("a Bug in Needs Me", () => {
  it("shows the Bug badge and Verdict chip on its row only", async () => {
    const { w, bug, plain } = await bugWorld();
    await renderInbox(w);
    const row = within(list()).getByRole("link", { name: new RegExp(bug) });
    expect(within(row).getByText("Bug")).toHaveClass("label", "bug-badge");
    expect(within(row).getByText("Confirmed")).toBeInTheDocument();
    const other = within(list()).getByRole("link", { name: new RegExp(plain) });
    expect(within(other).queryByText("Bug")).toBeNull();
    expect(within(other).queryByText("Confirmed")).toBeNull();
  });

  it("shows no chip for an unset Verdict", async () => {
    const { w, bug } = await bugWorld({});
    await renderInbox(w);
    const row = within(list()).getByRole("link", { name: new RegExp(bug) });
    expect(within(row).getByText("Bug")).toBeInTheDocument();
    expect(row.querySelector(".verdict-chip")).toBeNull();
  });
});

describe("a Bug Focus Item", () => {
  it("shows the Bug badge and Verdict chip", async () => {
    const { w, s } = await startWorld("acme");
    await s.ticket("acme", { title: "Login fails", state: "In Review", labels: ["bug"], tags: { verdict: "not-a-bug" } });
    await renderFocus(w);
    const item = screen.getByRole("article", { name: "Focus Item" });
    expect(within(item).getByText("Bug")).toHaveClass("label", "bug-badge");
    expect(within(item).getByText("Not a bug")).toBeInTheDocument();
  });
});

describe("a Bug in All Tickets", () => {
  it("is kinded Bug, with its Verdict chip", async () => {
    const { w, bug, plain } = await bugWorld({ verdict: "not-reproduced" });
    await renderInbox(w);
    await userEvent.click(within(nav()).getByRole("button", { name: /^All Tickets/ }));
    const row = within(list()).getByRole("link", { name: new RegExp(bug) });
    expect(within(row).getByText("Bug")).toBeInTheDocument();
    expect(within(row).getByText("Not reproduced")).toBeInTheDocument();
    const other = within(list()).getByRole("link", { name: new RegExp(plain) });
    expect(other).not.toHaveTextContent(/Bug|Not reproduced/);
  });
});

describe("a Bug's Ticket view", () => {
  it("shows the Verdict chip next to its Labels", async () => {
    const { w, bug } = await bugWorld();
    await renderLive(w, <TicketDetail project="acme" ticket={await w.api.getTicket("acme", bug)} now={w.now()} />);
    const d = screen.getByRole("article", { name: "Ticket details" });
    expect(within(d).getByText("bug")).toBeInTheDocument();
    expect(within(d).getByText("Confirmed")).toBeInTheDocument();
  });
});
