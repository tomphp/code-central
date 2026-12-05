// End-to-end (`make e2e`): Playwright drives a real browser at an iPhone
// viewport with touch against the UI embedded in the built binary, for the
// phone scope only: the human answers a live Round in Focus Mode by tapping,
// sees each next Question from its top in Focus Mode and the Focus popup,
// chooses a Project from the Inbox's picker button, opens its Lists strip and
// a Ticket under Back, sees the Phone head stay in view down a long list,
// submits work from a full-screen New popup, opens the More sheet and sees
// the Phone section first in Options, opens a view from it without a page
// reload and opens Search from it. No push subscription is made.
// Browser set-up as in round.e2e.test.ts.
import { chromium, devices, type Browser, type Locator, type Page } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { LONG_TITLE, seedLongEntries } from "./longEntries";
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
    await svc.agent("/api/projects/create_project", { key: "acme", display_name: "Acme" });
  }, 30_000);
  afterAll(async () => {
    await browser?.close();
    await svc?.stop();
  });

  it("stacks the Activity Dashboard's Count blocks as rows in Focus Mode and the Activity view, and CI Running opens the CI view", async () => {
    await svc.human("/api/p/acme/set_ci_tracking", { tracking: true, provider: "github_actions", repository: "acme/web", ignored_workflows: [] });

    for (const url of ["/?view=focus", "/?view=activity&project=acme"]) {
      await page.goto(svc.url + url);
      const dashboard = page.getByRole("region", { name: "Activity Dashboard" });
      await dashboard.getByRole("group", { name: "CI Running" }).waitFor();
      const frame = (await dashboard.boundingBox())!;
      const boxes = [];
      for (const name of ["Ready", "In Progress", "CI Running"]) {
        const block = dashboard.getByRole("group", { name });
        const box = (await block.boundingBox())!;
        const label = (await block.getByText(name, { exact: true }).boundingBox())!;
        const number = (await block.getByTestId("count").boundingBox())!;
        expect(box.width).toBeGreaterThan(frame.width * 0.9);
        expect(label.x + label.width).toBeLessThanOrEqual(number.x);
        expect(label.height).toBeLessThan(number.height * 1.5);
        expect(label.y).toBeLessThan(number.y + number.height);
        expect(number.y).toBeLessThan(label.y + label.height);
        boxes.push(box);
      }
      expect(boxes[0].y + boxes[0].height).toBeLessThanOrEqual(boxes[1].y);
      expect(boxes[1].y + boxes[1].height).toBeLessThanOrEqual(boxes[2].y);
    }

    await page.getByRole("region", { name: "Activity Dashboard" }).getByRole("group", { name: "CI Running" }).tap();
    await page.getByRole("main", { name: "CI" }).waitFor();
  }, 30_000);

  it("lays an In Progress entry out as its title, then one line of facts, then its latest Session Event, in Focus Mode and the Activity view", async () => {
    await seedLongEntries(svc);

    for (const url of ["/?view=focus", "/?view=activity&project=acme"]) {
      await page.goto(svc.url + url);
      const entries = page.getByRole("region", { name: "Activity Dashboard" }).getByRole("list", { name: "In Progress" }).getByRole("listitem");
      const stage = entries.filter({ has: page.locator(".stage-badge") });
      for (const entry of [entries.filter({ hasText: LONG_TITLE }), stage]) {
        const title = (await entry.locator(".dashboard-entry-title").boundingBox())!;
        const id = (await entry.locator(".tid").boundingBox())!;
        const event = (await entry.locator(".dashboard-entry-detail").boundingBox())!;
        expect(id.y).toBeGreaterThanOrEqual(title.y + title.height - 1);
        expect(event.y).toBeGreaterThanOrEqual(id.y + id.height - 1);
      }
      const badge = (await stage.locator(".stage-badge").boundingBox())!;
      const id = (await stage.locator(".tid").boundingBox())!;
      expect(Math.abs(badge.y + badge.height / 2 - (id.y + id.height / 2))).toBeLessThan(8);
    }
  }, 30_000);

  it("answers a live Round in Focus Mode by tapping, then opens the Inbox's Lists and a Ticket under Back", async () => {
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
    await tabs.getByRole("link", { name: "Focus 1" }).waitFor();
    await question.getByRole("button", { name: "Answer" }).tap();
    await focus.getByRole("region", { name: "Resume or release" }).waitFor();
    expect((await svc.read(`/api/p/acme/tickets/${n}`)).rounds[0].questions[0]).toMatchObject({ status: "answered", answer: "SQLite" });

    await tabs.getByRole("link", { name: "Inbox" }).tap();
    const title = page.getByRole("heading", { level: 1, name: "Inbox" });
    const projectButton = page.getByRole("button", { name: /^Project: / });
    const lists = page.getByRole("group", { name: "Lists" });
    await projectButton.tap();
    await page.getByRole("listbox", { name: "Projects" }).getByRole("option", { name: /Acme/ }).tap();
    await lists.getByRole("button", { name: /^Answered/ }).tap();
    const row = page.getByRole("main", { name: "Tickets" }).getByRole("link", { name: new RegExp(id) });
    await row.tap();
    await page.getByRole("complementary", { name: "Ticket" }).waitFor();
    expect(await title.count()).toBe(0);

    await page.getByRole("button", { name: "Back" }).tap();
    await row.waitFor();
    await title.waitFor();
    await projectButton.waitFor();
    await lists.waitFor();
    expect(await page.getByRole("complementary", { name: "Ticket" }).count()).toBe(0);
  }, 30_000);

  it("keeps the Phone head in view after scrolling a long Inbox list", async () => {
    const spec: string = (await svc.agent("/api/p/acme/create_spec", { title: "Long list", body: "" })).id;
    await Promise.all(Array.from({ length: 20 }, (_, i) => svc.agent("/api/p/acme/create_ticket", { spec, title: `Long list ticket ${i}`, state: "Ready" })));

    await page.goto(svc.url + "/?view=inbox&project=acme&state=Ready");
    const head = page.getByRole("banner");
    await head.waitFor();
    await page.getByRole("main", { name: "Tickets" }).getByRole("link").last().scrollIntoViewIfNeeded();
    expect(await page.evaluate(() => window.scrollY)).toBeGreaterThan(0);
    expect((await head.boundingBox())!.y).toBeLessThanOrEqual(1);
    expect(await head.getByRole("heading", { level: 1, name: "Inbox" }).isVisible()).toBe(true);
  }, 30_000);

  // postLongRound posts a Round of two Questions, each too long for the
  // screen, on a new Ticket, and returns the Ticket's ID.
  async function postLongRound(title: string) {
    const spec: string = (await svc.agent("/api/p/acme/create_spec", { title, body: "" })).id;
    const id: string = (await svc.agent("/api/p/acme/create_ticket", { spec, title, state: "Ready" })).id;
    const { claim_id } = await svc.agent("/api/p/acme/claim", { ticket: id, session_id: `e2e-${title}` });
    const long = Array.from({ length: 40 }, (_, i) => `Paragraph ${i} of the context.`).join("\n\n");
    await svc.agent(`/api/p/acme/tickets/${id.split("-").pop()}/post_round`, {
      claim_id,
      questions: [
        { title: "Which index?", body: long, recommended: "Trigram" },
        { title: "Which ranking?", body: long, recommended: "BM25" },
      ],
    });
    return id;
  }

  // answerScrolledDown answers the first Question from its answer box,
  // scrolled to, and expects the second to show from its top.
  async function answerScrolledDown(question: Locator, scrollTop: () => Promise<number>) {
    await question.getByRole("heading", { name: "Which index?" }).waitFor();
    await question.getByRole("textbox").scrollIntoViewIfNeeded();
    expect(await scrollTop()).toBeGreaterThan(0);
    await question.getByRole("button", { name: "Answer" }).tap();

    const next = question.getByRole("heading", { name: "Which ranking?" });
    await next.waitFor();
    expect((await next.boundingBox())!.y).toBeGreaterThanOrEqual(0);
  }

  it("shows the next Question from its top in Focus Mode after answering one scrolled down to its answer box", async () => {
    const id = await postLongRound("Search");
    await page.goto(svc.url + `/?view=focus&project=acme&ticket=${id}`);
    const question = page.getByRole("article", { name: "Focus Item" }).getByRole("region", { name: "Question" });
    await answerScrolledDown(question, () => page.evaluate(() => window.scrollY));
  }, 30_000);

  it("shows the next Question from its top in the Focus popup after answering one scrolled down to its answer box", async () => {
    const id = await postLongRound("Filters");
    await page.goto(svc.url + `/?view=board&project=acme&popup=${id}`);
    const popup = page.getByRole("dialog", { name: "Focus popup" });
    await answerScrolledDown(popup.getByRole("region", { name: "Question" }), () => popup.evaluate((el) => el.scrollTop));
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
    expect(await svc.read(`/api/p/acme/specs/${spec.split("-").pop()}`)).toMatchObject({ title: "Dark mode" });
  }, 30_000);

  it("opens the More sheet, and Options shows the Phone section first", async () => {
    await page.goto(svc.url + "/?view=focus");
    await page.getByRole("navigation", { name: "Tab bar" }).getByRole("button", { name: "More" }).tap();
    const sheet = page.getByRole("dialog", { name: "More" });
    await sheet.getByRole("link", { name: "Board" }).waitFor();
    await sheet.getByRole("link", { name: "Options", exact: true }).tap();

    const options = page.getByRole("main", { name: "Options" });
    await options.getByRole("region", { name: "Phone" }).waitFor();
    expect(await options.getByRole("region").first().getByRole("heading", { name: "Phone" }).count()).toBe(1);
  }, 30_000);

  it("opens a view from the More sheet without reloading the page", async () => {
    const sheet = await openMore();
    await page.evaluate(() => ((window as unknown as { loaded: boolean }).loaded = true));
    await sheet.getByRole("link", { name: "CI" }).tap();
    await page.getByRole("main", { name: "CI" }).waitFor();
    expect(await page.evaluate(() => (window as unknown as { loaded?: boolean }).loaded)).toBe(true);
  }, 30_000);

  it("opens the list last picked from the Inbox tab, and a Needs Me link still opens Needs Me", async () => {
    await page.goto(svc.url + "/?view=inbox&project=acme");
    const tabs = page.getByRole("navigation", { name: "Tab bar" });
    const allTickets = page.getByRole("group", { name: "Lists" }).getByRole("button", { name: /^All Tickets/ });
    await allTickets.tap();
    await tabs.getByRole("link", { name: /^Focus/ }).tap();
    await page.getByRole("main", { name: "Focus Mode" }).waitFor();
    await tabs.getByRole("link", { name: "Inbox" }).tap();
    await expect.poll(() => new URL(page.url()).searchParams.get("list")).toBe("tickets");
    expect(await allTickets.getAttribute("aria-pressed")).toBe("true");

    await page.goto(svc.url + "/?view=inbox");
    expect(await page.getByRole("group", { name: "Lists" }).getByRole("button", { name: /^Needs Me/ }).getAttribute("aria-pressed")).toBe("true");
    await tabs.getByRole("link", { name: /^Focus/ }).tap();
    await tabs.getByRole("link", { name: "Inbox" }).tap();
    await expect.poll(() => new URL(page.url()).searchParams.get("list")).toBe("tickets");
  }, 30_000);

  it("opens the search palette from the More sheet", async () => {
    await (await openMore()).getByRole("button", { name: "Search" }).tap();
    await page.getByRole("dialog", { name: "Search" }).getByRole("combobox", { name: "Search" }).waitFor({ timeout: 2000 });
  }, 30_000);

  async function openMore() {
    await page.goto(svc.url + "/?view=inbox&project=acme");
    await page.getByRole("navigation", { name: "Tab bar" }).getByRole("button", { name: "More" }).tap();
    return page.getByRole("dialog", { name: "More" });
  }
});
