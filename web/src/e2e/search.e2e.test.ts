// End-to-end (`make e2e`): Playwright drives a real browser against the UI
// embedded in the built binary. The human opens the search palette with
// Cmd/Ctrl-K and opens a Ticket by its number, then by a comment's words.
// Browser set-up as in round.e2e.test.ts.
import { chromium, type Browser, type Page } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { numberOf } from "../api/api";
import { serve, type Service } from "./serve";

describe("end-to-end: the human finds a Ticket with the search palette", () => {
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

  const openPalette = async (page: Page) => {
    await page.getByRole("button", { name: "Search" }).waitFor();
    await page.keyboard.press("ControlOrMeta+k");
    return page.getByRole("dialog", { name: "Search" });
  };

  it("opens a Ticket by its number, and another by the words of a comment on it", async () => {
    await svc.agent("/api/projects/create_project", { key: "acme", display_name: "Acme" });
    const spec: string = (await svc.agent("/api/p/acme/create_spec", { title: "Theming", body: "" })).id;
    const login: string = (await svc.agent("/api/p/acme/create_ticket", { spec, title: "Login page", state: "Ready" })).id;
    const colours: string = (await svc.agent("/api/p/acme/create_ticket", { spec, title: "Pick a colour", state: "Ready" })).id;
    await svc.agent(`/api/p/acme/tickets/${numberOf(colours)}/comment`, { body: "Mind the wombat palette" });
    const page = await browser.newPage();
    await page.goto(`${svc.url}/?view=inbox`);
    const pane = page.getByRole("complementary", { name: "Ticket" });

    let palette = await openPalette(page);
    await palette.getByRole("combobox", { name: "Search" }).fill(numberOf(login));
    await page.keyboard.press("Enter");
    await palette.waitFor({ state: "detached" });
    await pane.getByText("Login page").first().waitFor();
    expect(new URL(page.url()).searchParams.get("ticket")).toBe(login);

    palette = await openPalette(page);
    await palette.getByRole("combobox", { name: "Search" }).fill("wombat");
    const hit = palette.getByRole("option", { name: new RegExp(colours) });
    await hit.waitFor();
    expect(await hit.textContent()).toContain("comment");
    await page.keyboard.press("Enter");
    await palette.waitFor({ state: "detached" });
    await pane.getByText("Pick a colour").first().waitFor();
    expect(new URL(page.url()).searchParams.get("ticket")).toBe(colours);
  });
});
