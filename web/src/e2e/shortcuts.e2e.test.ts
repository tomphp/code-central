// End-to-end (`make e2e`): Playwright drives a real browser against the UI
// embedded in the built binary. No browser default takes the Keyboard shortcuts
// or the popup chords: `n r` opens New Requirement, ⌘⇧↵ saves a draft, ⌘↵
// submits, and `g b` opens the Board with Back returning to the Inbox. Browser
// set-up as in round.e2e.test.ts.
import { chromium, type Browser } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { serve, type Service } from "./serve";

describe("end-to-end: the human drives the UI by keyboard", () => {
  let svc: Service;
  let browser: Browser;
  beforeAll(async () => {
    const channel = process.env.PLAYWRIGHT_CHANNEL ?? "chrome";
    [svc, browser] = await Promise.all([serve(), chromium.launch(channel ? { channel } : {})]);
  }, 30_000);
  afterAll(async () => {
    await browser?.close();
    await svc?.stop();
  });

  it("n r opens New Requirement, ⌘⇧↵ saves a draft and ⌘↵ submits another", async () => {
    await svc.agent("/api/projects/create_project", { key: "acme", display_name: "Acme" });
    const page = await browser.newPage();
    await page.goto(`${svc.url}/?view=inbox&project=acme`);
    const modal = page.getByRole("dialog", { name: "New requirement" });
    await page.getByRole("navigation", { name: "Filters" }).waitFor();

    await page.keyboard.press("n");
    await page.keyboard.press("r");
    await modal.waitFor({ timeout: 5000 });
    await modal.getByRole("textbox", { name: "Requirement" }).fill("Draft idea\nNot ready yet.");
    await page.keyboard.press("ControlOrMeta+Shift+Enter");
    await modal.waitFor({ state: "detached" });

    await page.keyboard.press("n");
    await page.keyboard.press("r");
    await modal.getByRole("textbox", { name: "Requirement" }).fill("Real idea\nGo ahead.");
    await page.keyboard.press("ControlOrMeta+Enter");
    await modal.waitFor({ state: "detached" });

    const specs = await (await fetch(`${svc.url}/api/p/acme/specs`, { headers: { "X-Code-Central-Actor": "human" } })).json();
    const titles = (specs.specs ?? specs).map((s: { title: string }) => s.title);
    expect(titles).toEqual(expect.arrayContaining(["Draft idea", "Real idea"]));
  }, 30_000);

  it("g b opens the Board and Back returns to the Inbox", async () => {
    const page = await browser.newPage();
    await page.goto(`${svc.url}/?view=inbox&project=acme`);
    await page.getByRole("navigation", { name: "Filters" }).waitFor();

    await page.keyboard.press("g");
    await page.keyboard.press("b");
    await page.waitForURL(/view=board/);

    await page.goBack();
    await page.waitForURL(/view=inbox/);
  }, 30_000);
});
