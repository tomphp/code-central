import { beforeEach, expect, it } from "vitest";
import type { ChangeEvent } from "../types";
import type { Driver } from "../driver";
import { PUSH_SUBSCRIPTION } from "../../phone/pushTesting";

export function phoneContract(driver: () => Driver) {
  let d: Driver;
  beforeEach(() => {
    d = driver();
  });

  // ---- The phone (Spec code-central-1446) ----

  it("reads no Push Subscription and a VAPID public key at first", async () => {
    const phone = await d.api.phone();
    expect(phone.push).toEqual({ on: false });
    expect(phone.vapid_public_key).toMatch(/^[A-Za-z0-9_-]{87}$/);
  });

  it("sets this browser's Push Subscription, replaces it, and clears it", async () => {
    const set = await d.api.setPushSubscription({ subscription: PUSH_SUBSCRIPTION, device: "iPhone" });
    expect(set.push).toMatchObject({ on: true, device: "iPhone", endpoint: PUSH_SUBSCRIPTION.endpoint });
    expect(set.push.made).toEqual(expect.any(String));

    const other = { ...PUSH_SUBSCRIPTION, endpoint: "https://push.example/other" };
    expect((await d.api.setPushSubscription({ subscription: other, device: "Android" })).push).toMatchObject({ device: "Android", endpoint: other.endpoint });

    expect((await d.api.clearPushSubscription()).push).toEqual({ on: false });
    expect((await d.api.phone()).push).toEqual({ on: false });
  });

  it("refuses a Push Subscription that isn't the push service's https URL", async () => {
    const bad = await d.api.setPushSubscription({ subscription: { ...PUSH_SUBSCRIPTION, endpoint: "http://push.example/1" }, device: "iPhone" }).catch((e) => e);
    expect(bad).toMatchObject({ status: 422, code: "invalid", field: "subscription.endpoint" });
    expect((await d.api.phone()).push).toEqual({ on: false });
  });

  it("sends phone.changed over the live feed when the Push Subscription changes", async () => {
    const got: ChangeEvent[] = [];
    let opened!: () => void;
    const open = new Promise<void>((r) => (opened = r));
    const stop = d.api.subscribe({ onEvent: (e) => got.push(e), onOpen: () => opened() });
    try {
      await open;
      await d.api.setPushSubscription({ subscription: PUSH_SUBSCRIPTION, device: "iPhone" });
      await expect.poll(() => got, { timeout: 5000 }).toEqual([{ type: "phone.changed" }]);
    } finally {
      stop();
    }
  });
}
