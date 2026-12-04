// End-to-end (`make e2e`): Playwright drives a real browser at an iPhone
// viewport with touch against the UI embedded in the built binary, for the
// phone scope only: the human answers a live Round in Focus Mode by tapping,
// opens the Inbox strips and a Ticket under Back, submits work from a
// full-screen New popup, opens the More sheet and sees the Phone section
// first in Options. No push subscription is made.
// Browser set-up as in round.e2e.test.ts.
import { chromium, devices, type Browser, type Page } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { serve, type Service } from "./serve";

const iPhone = devices["iPhone 13"];

describe("end-to-end: the phone", () => {
  let svc: Service;
  let browser: Browser;
  let page: Page;
  beforeAll(async () => {
    const channel = process.env.PLAYWRIGHT_CHANNEL ?? "chrome";
    [svc, browser] = await Promise.all([serve(), chromium.launch(channel ? { channel } : {})]);
    page = await (await browser.newContext(iPhone)).newPage();
  }, 30_000);
  afterAll(async () => {
    await browser?.close();
    await svc?.stop();
  });

  const read = async (path: string) => (await fetch(`${svc.url}${path}`, { headers: { "X-Code-Central-Actor": "human" } })).json();

  it("answers a live Round in Focus Mode by tapping, then opens the Inbox strips and a Ticket under Back", async () => {
    await svc.agent("/api/projects/create_project", { key: "acme", display_name: "Acme" });
    const spec: string = (await svc.agent("/api/p/acme/create_spec", { title: "Login", body: "" })).id;
    const id: string = (await svc.agent("/api/p/acme/create_ticket", { spec, title: "Login form", state: "Ready" })).id;
    const n = id.split("-").pop();

    await page.goto(svc.url + "/?view=focus");
    const focus = page.getByRole("main", { name: "Focus Mode" });
    await focus.getByRole("region", { name: "Activity Dashboard" }).waitFor();
    const tabs = page.getByRole("navigation", { name: "Tab bar" });
    await tabs.waitFor();

    const { claim_id } = await svc.agent("/api/p/acme/claim", { ticket: id, session_id: "e2e-session" });
    await svc.agent(`/api/p/acme/tickets/${n}/post_round`, {
      claim_id,
      questions: [{ title: "Which database?", body: "Postgres or SQLite?", recommended: "SQLite" }],
    });

    const question = focus.getByRole("article", { name: "Focus Item" }).getByRole("region", { name: "Question" });
    await question.getByRole("heading", { name: "Which database?" }).waitFor();
    await tabs.getByText("1", { exact: true }).waitFor();
    await question.getByRole("button", { name: "Answer" }).tap();
    await focus.getByRole("region", { name: "Resume or release" }).waitFor();
    expect((await read(`/api/p/acme/tickets/${n}`)).rounds[0].questions[0]).toMatchObject({ status: "answered", answer: "SQLite" });

    await tabs.getByRole("link", { name: "Inbox" }).tap();
    const projects = page.getByRole("group", { name: "Projects" });
    const lists = page.getByRole("group", { name: "Lists" });
    await projects.getByRole("button", { name: /^Acme/ }).tap();
    await lists.getByRole("button", { name: /^Answered/ }).tap();
    const row = page.getByRole("main", { name: "Tickets" }).getByRole("link", { name: new RegExp(id) });
    await row.tap();
    await page.getByRole("complementary", { name: "Ticket" }).waitFor();
    expect(await projects.count()).toBe(0);

    await page.getByRole("button", { name: "Back" }).tap();
    await row.waitFor();
    expect(await page.getByRole("complementary", { name: "Ticket" }).count()).toBe(0);
  }, 30_000);

  it("submits work from a full-screen New popup", async () => {
    await page.goto(svc.url + "/?view=inbox");
    await page.getByRole("banner").getByRole("button", { name: "New requirement" }).tap();
    const popup = page.getByRole("dialog", { name: "New requirement" });
    const { width, height } = page.viewportSize()!;
    expect(await popup.boundingBox()).toMatchObject({ x: 0, y: 0, width, height });

    await popup.getByRole("textbox").fill("Dark mode\nFollow the system.");
    await popup.getByRole("button", { name: "Submit requirement" }).tap();
    await popup.waitFor({ state: "detached" });

    await page.waitForURL(/requirement=acme-/);
    const spec = new URL(page.url()).searchParams.get("requirement")!;
    expect(await read(`/api/p/acme/specs/${spec.split("-").pop()}`)).toMatchObject({ title: "Dark mode" });
  }, 30_000);

  it("opens the More sheet, and Options shows the Phone section first", async () => {
    await page.goto(svc.url + "/?view=focus");
    await page.getByRole("navigation", { name: "Tab bar" }).getByRole("button", { name: "More" }).tap();
    const sheet = page.getByRole("dialog", { name: "More" });
    await sheet.getByRole("link", { name: "Board" }).waitFor();
    await sheet.getByRole("link", { name: "Options", exact: true }).tap();

    const options = page.getByRole("main", { name: "Options" });
    await options.getByRole("region", { name: "Phone" }).waitFor();
    const first = await options.locator(".options-body > *").first().getAttribute("aria-labelledby");
    expect(first).toBe("option-phone");
  }, 30_000);
});
