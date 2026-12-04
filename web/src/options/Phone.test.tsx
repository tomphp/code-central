// The Phone section's Push notifications block: the real App on the WASM
// Core, at ?view=options, with a stand-in browser (a fake PushManager and
// service worker). It checks what the human sees and does: the state of
// the Push Subscription, turning it on and off for this device, a refused
// permission, and a browser that can't push.
import { within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { newWorld, type World } from "../api/core/core";
import { ApiError } from "../api/types";
import { NEED_HOME_SCREEN, NEED_PUSH_API, PERMISSION_REFUSED } from "../phone/push";
import { FakePushBrowser, IPAD, noPushAPI, notInstalled, PUSH_SUBSCRIPTION } from "../phone/pushTesting";
import { renderApp, settle } from "../worldTesting";
import { openPhone as open, push } from "./phoneTesting";

const state = () => within(push()).getByRole("status");
const button = (name: string) => within(push()).getByRole("button", { name });

async function tap(w: World, name: string) {
  await userEvent.click(button(name));
  await settle(w);
}

const base64url = (b: Uint8Array) => btoa(String.fromCharCode(...b)).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");

describe("the Push notifications block", () => {
  it("is off at first, in the Phone section of Options", async () => {
    await open();
    expect(state()).toHaveTextContent("Off: no device gets Push Notifications.");
    expect(button("Turn on for this device")).toBeEnabled();
    expect(within(push()).queryByRole("alert")).toBeNull();
  });

  it("asks for permission on the tap, subscribes with the VAPID public key and keeps the Push Subscription", async () => {
    const browser = new FakePushBrowser();
    const w = await open(browser);
    expect(browser.permission).toBe("default");

    await tap(w, "Turn on for this device");
    expect(browser.permission).toBe("granted");
    expect(base64url(browser.key!)).toBe((await w.api.phone()).vapid_public_key);
    expect((await w.api.phone()).push).toMatchObject({ on: true, device: "iPhone", endpoint: browser.subscription!.endpoint });
    expect(state()).toHaveTextContent("On for this device, turned on just now.");
    expect(button("Turn off")).toBeEnabled();
  });

  it("names an iPad, whose Safari says it is a Mac, by its touch screen", async () => {
    const w = await open(new FakePushBrowser(IPAD, 5));
    await tap(w, "Turn on for this device");
    expect((await w.api.phone()).push.device).toBe("iPad");
  });

  it("turns off: this device unsubscribes and the Push Subscription goes", async () => {
    const browser = new FakePushBrowser();
    const w = await open(browser);
    await tap(w, "Turn on for this device");

    await tap(w, "Turn off");
    expect(browser.subscription).toBeUndefined();
    expect((await w.api.phone()).push).toEqual({ on: false });
    expect(state()).toHaveTextContent("Off: no device gets Push Notifications.");
    expect(button("Turn on for this device")).toBeEnabled();
  });

  it("shows another device's Push Subscription, set elsewhere, and replaces it with this device's", async () => {
    const browser = new FakePushBrowser();
    const w = await open(browser);
    await w.api.setPushSubscription({ subscription: PUSH_SUBSCRIPTION, device: "Android" });
    await settle(w);
    expect(state()).toHaveTextContent("On for another device, Android, turned on just now.");

    await w.advance(3 * 60 * 60 * 1000);
    await tap(w, "Turn on for this device");
    expect((await w.api.phone()).push).toMatchObject({ device: "iPhone", endpoint: browser.subscription!.endpoint });
    expect(state()).toHaveTextContent("On for this device, turned on just now.");
  });

  it("follows a Push Subscription set and cleared elsewhere, without a reload", async () => {
    const w = await open();
    await w.api.setPushSubscription({ subscription: PUSH_SUBSCRIPTION, device: "Pixel" });
    await settle(w);
    expect(state()).toHaveTextContent("On for another device, Pixel, turned on just now.");

    await w.advance(2 * 24 * 60 * 60 * 1000);
    await w.api.clearPushSubscription();
    await settle(w);
    expect(state()).toHaveTextContent("Off: no device gets Push Notifications.");
  });

  it("replaces a Push Subscription this browser had before, made with an old key", async () => {
    const browser = new FakePushBrowser();
    const w = await open(browser);
    await tap(w, "Turn on for this device");
    const old = browser.subscription!.endpoint;
    await w.api.clearPushSubscription();
    await settle(w);

    await tap(w, "Turn on for this device");
    expect(browser.subscription!.endpoint).not.toBe(old);
    expect((await w.api.phone()).push.endpoint).toBe(browser.subscription!.endpoint);
  });

  it("says how to allow notifications when the permission is refused, and keeps none", async () => {
    const browser = new FakePushBrowser();
    browser.prompt = "denied";
    const w = await open(browser);

    await tap(w, "Turn on for this device");
    expect(within(push()).getByRole("alert")).toHaveTextContent(PERMISSION_REFUSED);
    expect(browser.subscription).toBeUndefined();
    expect((await w.api.phone()).push).toEqual({ on: false });
  });

  it("shows the service's refusal, and clears it once a later tap succeeds", async () => {
    const w = await open();
    vi.spyOn(w.api, "setPushSubscription").mockRejectedValueOnce(new ApiError(0, "service_unavailable", "Code Central isn't reachable"));

    await tap(w, "Turn on for this device");
    expect(within(push()).getByRole("alert")).toHaveTextContent("Code Central isn't reachable");

    await tap(w, "Turn on for this device");
    expect(within(push()).queryByRole("alert")).toBeNull();
    expect(state()).toHaveTextContent("On for this device");
  });

  it("shows the last Push Notification that failed, and why", async () => {
    const w = await newWorld();
    await w.api.setPushSubscription({ subscription: PUSH_SUBSCRIPTION, device: "iPhone" });
    w.failPush(503, "Service Unavailable");
    w.advance(2 * 60 * 60 * 1000);
    await renderApp(w, "/?view=options", w.api, new FakePushBrowser());
    expect(push()).toHaveTextContent("The last Push Notification failed 2h ago: 503 Service Unavailable");
  });

  it("shows the last failure as it happens, and an expired Push Subscription as off", async () => {
    const w = await open();
    await w.api.setPushSubscription({ subscription: PUSH_SUBSCRIPTION, device: "iPhone" });
    await settle(w);
    expect(push()).not.toHaveTextContent("failed");

    w.failPush(503, "Service Unavailable");
    await settle(w);
    expect(push()).toHaveTextContent("The last Push Notification failed just now: 503 Service Unavailable");
    expect(state()).toHaveTextContent("On for another device");

    w.failPush(410, "Gone");
    await settle(w);
    expect(state()).toHaveTextContent("Off: no device gets Push Notifications.");
    expect(push()).toHaveTextContent("expired: turn it on again on the phone");
  });

  it("says to add Code Central to the Home Screen on iOS before it is installed, in place of the button", async () => {
    const w = await open(notInstalled());
    await w.api.setPushSubscription({ subscription: PUSH_SUBSCRIPTION, device: "Android" });
    await settle(w);
    expect(within(push()).queryByRole("button")).toBeNull();
    expect(push()).toHaveTextContent(NEED_HOME_SCREEN);
    expect(state()).toHaveTextContent("On for another device, Android");
  });

  it("says what the browser needs when it has no service workers or Push API", async () => {
    await open(noPushAPI());
    expect(within(push()).queryByRole("button")).toBeNull();
    expect(push()).toHaveTextContent(NEED_PUSH_API);
  });
});
