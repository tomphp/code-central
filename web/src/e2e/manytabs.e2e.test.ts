// End-to-end (`make e2e`): the human keeps several Code Central tabs open
// in one browser, which shares its connections to the service between
// them, and an agent's new Requirement still shows on the Board without a
// refresh (code-central-1413).
// Browser set-up as in round.e2e.test.ts.
import { chromium, type Browser } from "playwright-core";
import { afterAll, beforeAll, describe, it } from "vitest";
import { serve, type Service } from "./serve";

// tabs is how many tabs the human keeps open: as many as the connections
// a browser opens to one host over HTTP/1.1.
const tabs = 6;

describe("end-to-end: the human keeps several tabs open", () => {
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

  it("an agent's new Requirement shows on the Board in the first tab without a refresh", async () => {
    await svc.agent("/api/projects/create_project", { key: "acme", display_name: "Acme" });
    const context = await browser.newContext();
    const pages = [];
    for (let i = 0; i < tabs; i++) {
      const page = await context.newPage();
      await page.goto(svc.url + "/?view=board&project=acme");
      await page.getByRole("main", { name: "Board" }).waitFor();
      pages.push(page);
    }

    await svc.agent("/api/p/acme/submit_requirement", { text: "Checkout" });

    await pages[0].getByRole("main", { name: "Board" }).getByText(/Checkout/).first().waitFor({ timeout: 5_000 });
  }, 60_000);
});
