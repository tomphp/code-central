// End-to-end (`make e2e`): Playwright drives a real browser against the UI
// embedded in the built binary. The human presses `n r`, then ⌘⇧↵ to save a
// draft and ⌘↵ to submit, and `g b` then Back. Browser set-up as in
// round.e2e.test.ts.
import { chromium, type Browser } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { serve, type Service } from "./serve";

describe("end-to-end: the human drives the UI by keyboard", () => {
  let svc: Service;
  let browser: Browser;
  beforeAll(async () => {
    const channel = process.env.PLAYWRIGHT_CHANNEL ?? "chrome";
    [svc, browser] = await Promise.all([serve(), chromium.launch(channel ? { channel } : {})]);
    await svc.agent("/api/projects/create_project", { key: "acme", display_name: "Acme" });
  }, 30_000);
  afterAll(async () => {
    await browser?.close();
    await svc?.stop();
  });

  it("n r opens New Requirement, ⌘⇧↵ saves a draft and ⌘↵ submits another", async () => {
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

    const get = async (path: string) => (await fetch(`${svc.url}${path}`, { headers: { "X-Code-Central-Actor": "human" } })).json();
    const specs: { id: string; title: string }[] = await get("/api/p/acme/specs");
    const ticketStates = async (title: string) => {
      const spec = specs.find((s) => s.title === title)!;
      return (await get(`/api/p/acme/specs/${spec.id.split("-").pop()}`)).tickets.map((t: { state: string }) => t.state);
    };
    expect(new Set(await ticketStates("Draft idea"))).toEqual(new Set(["Draft"]));
    expect(await ticketStates("Real idea")).toContain("Ready");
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
