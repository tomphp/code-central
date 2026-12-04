import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import type { ProjectTicket } from "../live";
import { Needing } from "../needsme/fixture";
import { TicketCard } from "./TicketCard";

const t = { id: "acme-7", title: "Add a login page", blocked: false, state: "In Progress" as const, updated: "2026-11-07T09:00:00Z" };
const link = { href: "/acme-7", onClick: () => {} };

describe("TicketCard", () => {
  it("is one link holding the Ticket's ID and title, with nothing optional", () => {
    render(<TicketCard t={t} link={link} />);
    const card = screen.getByRole("link");
    expect(card.className).toBe("board-card");
    expect(card.getAttribute("href")).toBe("/acme-7");
    expect(screen.getByRole("button", { name: "acme-7" })).toBeTruthy();
    expect(screen.getByText("Add a login page").className).toBe("board-card-title");
    expect(card.querySelector(".stage-badge, .board-blocked, .board-card-spec")).toBeNull();
    expect(screen.queryByRole("img", { name: "Needs you" })).toBeNull();
  });

  it("shows its kind, Blocked, the needs-you dot and its Spec", () => {
    render(
      <Needing tickets={[t as ProjectTicket]} reasons={{ [t.id]: "in_review" }}>
        <TicketCard t={{ ...t, blocked: true }} link={link} badge="Prototype" spec={{ title: "Sign-in" }} />
      </Needing>,
    );
    const card = screen.getByRole("link");
    expect(card.className).toBe("board-card needs reason-in_review");
    expect(screen.getByText("Prototype").className).toBe("stage-badge");
    expect(screen.getByTitle("Has open Blockers")).toHaveTextContent(/^Blocked$/);
    expect(screen.getByRole("img", { name: "Needs you" }).className).toBe("dot reason-in_review");
    const specLine = card.querySelector(".board-card-spec")!;
    expect(specLine.textContent).toBe("Sign-in");
    expect(specLine.querySelector(".kind-badge")).toBeNull();
  });

  it("shows its CI badge before Blocked and the needs-you dot, and none when Done", () => {
    const { rerender } = render(
      <Needing tickets={[t as ProjectTicket]} reasons={{ [t.id]: "in_review" }}>
        <TicketCard t={{ ...t, blocked: true, ci_result: "failed" }} link={link} />
      </Needing>,
    );
    const top = screen.getByRole("link").querySelector(".board-card-top")!;
    const order = [".ci-badge", ".board-blocked", ".dot"].map((s) => Array.from(top.children).indexOf(top.querySelector(s)!));
    expect(order).toEqual([...order].sort((a, b) => a - b));
    expect(top.querySelector(".ci-badge")!.textContent).toBe("CI failed");
    rerender(<TicketCard t={{ ...t, state: "Done", ci_result: "passed" }} link={link} />);
    expect(screen.queryByText("CI passed")).toBeNull();
  });

  it("shows its State chip and Reason badge in the Needs Me column", () => {
    render(
      <Needing tickets={[t as ProjectTicket]} reasons={{ [t.id]: "silent_claim" }}>
        <TicketCard t={t} link={link} inNeedsMe />
      </Needing>,
    );
    expect(screen.getByText("In Progress").className).toBe("state-chip st-in-progress");
    expect(screen.getByText("Silent Claim").className).toBe("reason reason-silent_claim");
  });

  it("pulses when it joins its column", () => {
    render(<TicketCard t={t} link={link} joined />);
    const card = screen.getByRole("link");
    expect(card.getAttribute("data-pulsing")).toBe("true");
    expect(card.className).toBe("board-card pulse-1");
  });

  it("pulses when its Ticket is updated", () => {
    const { rerender } = render(<TicketCard t={t} link={link} />);
    expect(screen.getByRole("link").hasAttribute("data-pulsing")).toBe(false);
    rerender(<TicketCard t={{ ...t, updated: "2026-11-07T09:01:00Z" }} link={link} />);
    expect(screen.getByRole("link").getAttribute("data-pulsing")).toBe("true");
  });
});
