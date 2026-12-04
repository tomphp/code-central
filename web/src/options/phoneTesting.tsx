// Shared set-up for the Phone section's tests: the real App on the WASM
// Core at ?view=options, with a stand-in browser, and the section's regions.
import { screen, within } from "@testing-library/react";
import { newWorld } from "../api/core/core";
import type { PushWindow } from "../phone/push";
import { FakePushBrowser } from "../phone/pushTesting";
import { renderApp } from "../worldTesting";

export const phone = () => screen.getByRole("region", { name: "Phone" });
export const push = () => within(phone()).getByRole("region", { name: "Push notifications" });
export const tailnet = () => within(phone()).getByRole("region", { name: "Tailnet" });

// openPhone renders Options on a fresh world, in browser.
export async function openPhone(browser: PushWindow = new FakePushBrowser()) {
  const w = await newWorld();
  await renderApp(w, "/?view=options", w.api, browser);
  return w;
}
