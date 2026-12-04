// Where the Phone section sits in Options: the real App on the WASM Core,
// at ?view=options. Below the phone breakpoint it comes first, Push
// notifications at its top and no QR code, since the phone is what would
// scan it; above it, it sits after the other Options.
import { screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { atPhoneWidth } from "../phone/phoneLayoutTesting";
import { settle } from "../worldTesting";
import { openPhone as open, phone } from "./phoneTesting";

const ON = { on: true, address: "laptop.tail1234.ts.net", login: "me@example.com" };
const options = () => screen.getByRole("main", { name: "Options" });
const headings = (el: HTMLElement, level: number) => within(el).getAllByRole("heading", { level }).map((h) => h.textContent);

async function openOn() {
  const w = await open();
  w.setTailnet(ON);
  await settle(w);
}

describe("the Phone section's place in Options", () => {
  it("comes first on the phone, Push notifications at its top and no QR code", async () => {
    atPhoneWidth();
    await openOn();
    expect(headings(options(), 2)[0]).toBe("Phone");
    expect(headings(phone(), 3)).toEqual(["Push notifications", "Tailnet"]);
    expect(within(phone()).getByRole("link", { name: "https://laptop.tail1234.ts.net" })).toBeInTheDocument();
    expect(within(phone()).queryByRole("img")).toBeNull();
  });

  it("comes after the other Options above the breakpoint, with the QR code", async () => {
    await openOn();
    expect(headings(options(), 2).at(-1)).toBe("Phone");
    expect(headings(phone(), 3)).toEqual(["Tailnet", "Push notifications"]);
    expect(within(phone()).getByRole("img", { name: "QR code for https://laptop.tail1234.ts.net" })).toBeInTheDocument();
  });
});
