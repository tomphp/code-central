// `make screenshot`: starts the demo store (internal/demostore) on a spare
// port, never 7733, screenshots one view of the embedded UI and stops it.
// Usage: node web/scripts/screenshot.mjs <path> <phone|desktop> <out.png> <port>
import { spawn } from "node:child_process";
import { createInterface } from "node:readline";
import { chromium } from "playwright-core";

const viewports = {
  phone: { viewport: { width: Number(process.env.WIDTH) || 390, height: 844 }, isMobile: true, hasTouch: true, deviceScaleFactor: 2 },
  desktop: { viewport: { width: 1280, height: 800 } },
};

const [path, preset, out, port] = process.argv.slice(2);
if (!viewports[preset]) {
  console.error(`viewport must be phone or desktop, not "${preset}"`);
  process.exit(1);
}

const demo = spawn("bin/demostore", ["-bin", "bin/code-central", "-port", port], {
  stdio: ["ignore", "pipe", "inherit"],
});
const stopDemo = () => demo.kill("SIGINT");
process.on("exit", stopDemo);

const base = await new Promise((resolve, reject) => {
  demo.on("exit", () => reject(new Error("the demo store exited before it was ready")));
  setTimeout(() => reject(new Error("the demo store was not ready in 60s")), 60_000).unref();
  createInterface({ input: demo.stdout }).on("line", (line) => {
    const m = line.match(/Open the embedded UI:\s+(\S+?)\/p\//);
    if (m) resolve(m[1]);
  });
});

const browser = await chromium.launch(process.env.PLAYWRIGHT_CHANNEL === "" ? {} : { channel: process.env.PLAYWRIGHT_CHANNEL ?? "chrome" });
try {
  const page = await (await browser.newContext(viewports[preset])).newPage();
  await page.goto(base + path);
  await page.getByRole("main").first().waitFor();
  await page.waitForTimeout(500);
  await page.screenshot({ path: out });
  console.log(`${preset} ${base}${path} -> ${out}`);
} finally {
  await browser.close();
  stopDemo();
}
