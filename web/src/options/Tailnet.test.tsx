// The Phone section's Tailnet block and its live updates: the real App on
// the WASM Core, at ?view=options, with a stand-in browser. It checks what
// the human sees of the Tailnet State, the QR code, the Push Subscription
// and the last failure, and that each follows a change without a reload.
import { screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { newWorld } from "../api/core/core";
import { FakePushBrowser, PUSH_SUBSCRIPTION } from "../phone/pushTesting";
import { renderApp, settle } from "../worldTesting";

const phone = () => screen.getByRole("region", { name: "Phone" });
const tailnet = () => within(phone()).getByRole("region", { name: "Tailnet" });
const line = () => within(tailnet()).getByRole("status");
const push = () => within(phone()).getByRole("region", { name: "Push notifications" });

const ON = { on: true, address: "laptop.tail1234.ts.net", login: "me@example.com" };

async function open() {
  const w = await newWorld();
  await renderApp(w, "/?view=options", w.api, new FakePushBrowser());
  return w;
}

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

describe("the Push notifications block follows the service", () => {
  it("shows a Push Subscription made elsewhere, with its label and date, and its removal", async () => {
    const w = await open();
    expect(within(push()).getByRole("status")).toHaveTextContent("Off");

    await w.api.setPushSubscription({ subscription: PUSH_SUBSCRIPTION, device: "Pixel" });
    await settle(w);
    expect(within(push()).getByRole("status")).toHaveTextContent("On for another device, Pixel, turned on just now.");

    await w.advance(2 * 24 * 60 * 60 * 1000);
    await w.api.clearPushSubscription();
    await settle(w);
    expect(within(push()).getByRole("status")).toHaveTextContent("Off");
  });

  it("shows the last failure as it happens", async () => {
    const w = await open();
    await w.api.setPushSubscription({ subscription: PUSH_SUBSCRIPTION, device: "iPhone" });
    await settle(w);
    expect(push()).not.toHaveTextContent("failed");

    w.failPush(503, "Service Unavailable");
    await settle(w);
    expect(push()).toHaveTextContent("The last Push Notification failed just now: 503 Service Unavailable");
  });

  it("shows an expired subscription as off, with why it went", async () => {
    const w = await open();
    await w.api.setPushSubscription({ subscription: PUSH_SUBSCRIPTION, device: "iPhone" });
    await settle(w);

    w.failPush(410, "Gone");
    await settle(w);
    expect(within(push()).getByRole("status")).toHaveTextContent("Off: no device gets Push Notifications.");
    expect(push()).toHaveTextContent("expired: turn it on again on the phone");
  });
});
