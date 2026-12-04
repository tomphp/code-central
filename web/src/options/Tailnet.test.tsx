// The Phone section's Tailnet block: the real App on the WASM Core, at
// ?view=options. It checks what the human sees of the Tailnet State and the
// QR code, and that they follow a change without a reload.
import { within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { settle } from "../worldTesting";
import { openPhone as open, tailnet } from "./phoneTesting";

const line = () => within(tailnet()).getByRole("status");

const ON = { on: true, address: "laptop.tail1234.ts.net", login: "me@example.com" };

describe("the Tailnet block", () => {
  it("says which reason the tailnet is off for, each in serve's words", async () => {
    const w = await open();
    const reasons = [
      "Tailscale is not installed or not running",
      "logged out of Tailscale",
      "this machine is a tagged node",
      "no Serve config proxies HTTPS to this port",
    ];
    for (const reason of reasons) {
      w.setTailnet({ on: false, reason });
      await settle(w);
      expect(line()).toHaveTextContent(`Tailnet: off (${reason})`);
      expect(within(tailnet()).queryByRole("img")).toBeNull();
      expect(within(tailnet()).queryByRole("link")).toBeNull();
    }
  });

  it("says only that it is off before tailscaled has been looked at", async () => {
    await open();
    expect(line()).toHaveTextContent(/^Tailnet: off$/);
  });

  it("shows the URL and a QR code of it, drawn in the browser, when it is on", async () => {
    const w = await open();
    w.setTailnet(ON);
    await settle(w);

    expect(line()).toHaveTextContent("Tailnet: https://laptop.tail1234.ts.net for me@example.com");
    expect(within(tailnet()).getByRole("link", { name: "https://laptop.tail1234.ts.net" })).toHaveAttribute("href", "https://laptop.tail1234.ts.net");
    const qr = within(tailnet()).getByRole("img", { name: "QR code for https://laptop.tail1234.ts.net" });
    expect(qr.tagName.toLowerCase()).toBe("svg");
    expect(qr.querySelector("path")).not.toBeNull();
    expect(tailnet().querySelector("img")).toBeNull();
  });

  it("follows the tailnet without a reload: off, then on, then another address", async () => {
    const w = await open();
    w.setTailnet({ on: false, reason: "logged out of Tailscale" });
    await settle(w);
    expect(line()).toHaveTextContent("logged out of Tailscale");

    w.setTailnet(ON);
    await settle(w);
    expect(line()).toHaveTextContent("Tailnet: https://laptop.tail1234.ts.net");

    w.setTailnet({ ...ON, address: "desk.tail1234.ts.net" });
    await settle(w);
    expect(within(tailnet()).getByRole("img", { name: "QR code for https://desk.tail1234.ts.net" })).toBeInTheDocument();
  });
});
