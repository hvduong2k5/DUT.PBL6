/* Hosted, disposable fixture only. Report lab data without cookies, bodies or IDs. */
import { chromium } from "playwright-core";
import { readFileSync, writeFileSync } from "node:fs";
import { cpus, freemem } from "node:os";
import { statfsSync } from "node:fs";
import { performance } from "node:perf_hooks";
import { setTimeout as delay } from "node:timers/promises";

const [origin, output] = process.argv.slice(2);
if (process.env.GITHUB_ACTIONS !== "true" || !/^http:\/\/127\.0\.0\.1:\d+$/.test(origin)) {
  throw new Error("Requires a loopback CI fixture");
}
const result = { scope: "Single hosted runner, Next standalone production build, synthetic guest, sequential warm reads" };
const save = () => writeFileSync(output, JSON.stringify(result, null, 2));
const cpu = () => cpus().reduce((totals, core) => {
  totals.idle += core.times.idle;
  totals.total += Object.values(core.times).reduce((a, b) => a + b, 0);
  return totals;
}, {idle: 0, total: 0});

const before = cpu();
const samples = { list: [], detail: [] };
let errors = 0;
for (let i = 0; i < 40; i++) {
  await delay(2000); // Keep the same spacing as the functional fixture.
  const detail = i % 2 === 1;
  const start = performance.now();
  try {
    const response = await fetch(origin + "/api/catalog/products" + (detail ? "/test-product" : ""), {
      redirect: "error", signal: AbortSignal.timeout(10000),
    });
    const body = await response.json();
    const valid = detail ? body.variants?.[0]?.sku_code === "PEER" : body.items?.length > 0;
    if (response.status !== 200 || !valid) throw new Error("Invalid catalog response");
    samples[detail ? "detail" : "list"].push(performance.now() - start);
  } catch { errors++; }
}
const after = cpu();
const disk = statfsSync(".");
result.runner = {
  cpuBusyPercent: 100 * (1 - (after.idle - before.idle) / (after.total - before.total)),
  freeDiskPercent: 100 * disk.bavail / disk.blocks,
  freeMemoryMiB: Math.round(freemem() / 1048576),
};
result.reads = { attempts: 40, errors, errorPercent: errors * 100 / 40 };
for (const [route, times] of Object.entries(samples)) {
  times.sort((a,b) => a-b);
  result.reads[route] = { ok: times.length, p95Ms: times[Math.ceil(times.length * .95) - 1] ?? null };
}
save();

const browser = await chromium.launch({ channel: "chrome", headless: true });
try {
  const page = await browser.newPage({ viewport: {width: 1366, height: 768} });
  await page.route("**/*", route => {
    const url = new URL(route.request().url());
    return url.origin === origin ? route.continue() : route.abort();
  });
  const script = readFileSync(new URL("./node_modules/web-vitals/dist/web-vitals.iife.js", import.meta.url), "utf8");
  // Playwright may scope an init script to its own function. Register observers
  // in that same scope and expose only numeric results to the runner.
  await page.addInitScript({ content: script + `
    globalThis.readinessMetrics = {};
    const record = ({ name, value }) => { globalThis.readinessMetrics[name] = value; };
    for (const measure of [webVitals.onLCP, webVitals.onCLS, webVitals.onINP]) {
      measure(record, { reportAllChanges: true, durationThreshold: 16 });
    }
  ` });
  result.productPage = [];
  for (let run = 0; run < 3; run++) {
    const response = await page.goto(origin + "/products/test-product", { waitUntil: "domcontentloaded", timeout: 60000 });
    if (response?.status() !== 200) throw new Error("Product detail page did not return HTTP 200");
    await page.waitForFunction(() => Boolean(globalThis.readinessMetrics), null, { timeout: 5000 });
    const input = page.locator("#detail-quantity");
    await input.waitFor({timeout: 60000});
    await page.waitForTimeout(1500);
    await page.getByRole("button", {name: "Tăng số lượng", exact: true}).click();
    await page.waitForFunction(() => document.querySelector("#detail-quantity")?.value === "2");
    await page.getByRole("button", {name: "Giảm số lượng", exact: true}).click();
    await page.waitForFunction(() => document.querySelector("#detail-quantity")?.value === "1");
    await page.waitForTimeout(1500);
    result.productPage.push(await page.evaluate(() => {
      const {LCP = null, CLS = null, INP = null} = globalThis.readinessMetrics;
      return {LCP, CLS, INP};
    }));
    save();
  }
} finally { await browser.close(); }
console.log(JSON.stringify(result));
if (errors) throw new Error("Catalog reads failed");
