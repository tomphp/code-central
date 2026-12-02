// End-to-end (`make e2e`): Playwright drives a real browser against the UI
// embedded in the built binary. The human sets up a Project's Managed
// Factory in Project Options on the service's own host, starts it, stops it
// by force, starts and drains it, and removes it (Spec code-central-1368).
// The Factory it starts runs against the scratch service with the fake
// claude on PATH, and finds no Ready Ticket. Browser set-up as in round.e2e.test.ts.
import { execFileSync } from "node:child_process";
import { mkdtemp, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { chromium, type Browser } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { serve, type Service } from "./serve";

async function cloneOf(project: string, serviceURL: string): Promise<string> {
  const dir = await mkdtemp(join(tmpdir(), "cc-ui-e2e-clone-"));
  const mcp = { mcpServers: { "code-central": { type: "http", url: `${serviceURL}/p/${project}/mcp` } } };
  await writeFile(join(dir, ".mcp.json"), JSON.stringify(mcp));
  const git = (...args: string[]) => execFileSync("git", ["-C", dir, "-c", "user.name=e2e", "-c", "user.email=e2e@example.com", ...args]);
  git("init", "--quiet");
  git("add", ".mcp.json");
  git("commit", "--quiet", "-m", "mcp");
  return dir;
}

describe("end-to-end: the human sets up and controls a Managed Factory", () => {
  let svc: Service;
  let browser: Browser;
  let clone: string;
  beforeAll(async () => {
    const channel = process.env.PLAYWRIGHT_CHANNEL ?? "chrome";
    [svc, browser] = await Promise.all([serve(), chromium.launch(channel ? { channel } : {})]);
    clone = await cloneOf("acme", svc.url);
  }, 30_000);
  afterAll(async () => {
    await browser?.close();
    await svc?.stop();
    if (clone) await rm(clone, { recursive: true, force: true });
  });

  it("is saved on the service's host and starts, is force stopped, started again, drained and removed", async () => {
    const page = await browser.newPage();
    page.setDefaultTimeout(8_000);
    await svc.agent("/api/projects/create_project", { key: "acme", display_name: "Acme" });
    await page.goto(`${svc.url}/?view=project-options&project=acme`);
    const block = page.getByRole("group", { name: "Managed Factory" });
    const status = (text: RegExp) => block.getByText(text).waitFor();
    const started = /^(Starting|Running)/;

    const host = block.getByRole("textbox", { name: "Host" });
    await expect.poll(() => host.inputValue()).not.toBe("");
    await block.getByRole("textbox", { name: "Path" }).fill(clone);
    await block.getByRole("button", { name: "Save" }).click();
    await block.getByRole("status").getByText("Saved").waitFor();
    await status(started);
    expect(await block.getByRole("button", { name: "Start" }).count()).toBe(0);
    await block.getByRole("log", { name: "Factory Log" }).waitFor();

    await block.getByRole("button", { name: "Force stop" }).click();
    await status(/^Stopped$/);
    expect(await block.getByRole("button", { name: "Drain" }).count()).toBe(0);
    expect(await block.getByRole("button", { name: "Force stop" }).count()).toBe(0);

    await block.getByRole("button", { name: "Start" }).click();
    await status(started);
    await block.getByRole("button", { name: "Drain" }).click();
    await status(/^Stopped$/);

    await block.getByRole("button", { name: "Remove" }).click();
    await block.getByRole("button", { name: "Remove" }).waitFor({ state: "detached" });
    expect(await (await fetch(`${svc.url}/api/projects/acme`)).json()).not.toHaveProperty("managed_factory");
  });
});
