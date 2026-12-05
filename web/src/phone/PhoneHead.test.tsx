import { render, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { PhoneHead } from "./PhoneHead";

const banner = () => screen.getByRole("banner");

describe("the Phone head", () => {
  it("is a banner titled with the view's title", () => {
    render(<PhoneHead title="Activity" />);
    expect(within(banner()).getByRole("heading", { level: 1, name: "Activity" })).toBeInTheDocument();
    expect(within(banner()).queryByRole("group")).toBeNull();
  });

  it("holds the title's extra and the action on the title row, then the picker", () => {
    render(
      <PhoneHead
        title="Focus"
        titleExtra={<span>3 left</span>}
        action={<button type="button">New requirement</button>}
        picker={<button type="button">Project: Acme</button>}
      />,
    );
    expect(banner()).toHaveTextContent(/^Focus3 leftNew requirementProject: Acme$/);
  });

  it("exposes its Controls row as a group named by the view", () => {
    render(<PhoneHead title="Board" controls={{ label: "Board controls", content: <button type="button">Columns</button> }} />);
    const group = within(banner()).getByRole("group", { name: "Board controls" });
    expect(within(group).getByRole("button", { name: "Columns" })).toBeInTheDocument();
  });
});
