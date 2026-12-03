// End-to-end (`make e2e`): Playwright drives a real browser against the UI
// embedded in the built binary. The human files a Bug from + New ▾ and finds
// it on the Bugs Spec. Browser set-up as in round.e2e.test.ts.
import { chromium, type Browser } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { serve, type Service } from "./serve";

describe("end-to-end: the human files a Bug from + New ▾", () => {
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

  it("files a Bug, which opens on the Bugs Spec as a Ready Ticket labelled bug", async () => {
    await svc.agent("/api/projects/create_project", { key: "acme", display_name: "Acme" });
    const page = await browser.newPage();
    await page.goto(`${svc.url}/?view=inbox&project=acme`);

    await page.getByRole("button", { name: "More to create" }).click();
    await page.getByRole("menuitem", { name: "Bug" }).click();
    const modal = page.getByRole("dialog", { name: "New Bug" });
    await modal.getByRole("textbox", { name: "Bug" }).fill("Save does nothing\nI clicked Save; nothing happened.");
    await modal.getByRole("button", { name: "Submit bug" }).click();
    await modal.waitFor({ state: "detached" });

    const id = new URL(page.url()).searchParams.get("ticket")!;
    const get = async (path: string) => (await fetch(`${svc.url}${path}`, { headers: { "X-Code-Central-Actor": "human" } })).json();
    const bug = await get(`/api/p/acme/tickets/${id.split("-").pop()}`);
    expect(bug).toMatchObject({ title: "Save does nothing", state: "Ready", labels: ["bug"], spec: { title: "Bugs" } });
    expect((await get(`/api/p/acme/specs/${bug.spec.id.split("-").pop()}`)).tickets.map((t: { id: string }) => t.id)).toContain(id);
  }, 30_000);
});
