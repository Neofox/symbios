// Cross-check distant seeks against selected rows read directly from disk.
// Example ticks on seasons: 21600000,30240000,47520000,21600000.
import assert from "node:assert/strict";
import { createReadStream, mkdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { createInterface } from "node:readline";
import { parseArgs } from "node:util";
import { createGunzip } from "node:zlib";
import { parse, type LabHistorySample } from "@symbios/contracts";
import { chromium } from "playwright-core";

const { values: { url, run, ticks, out } } = parseArgs({ options: {
  url: { type: "string" }, run: { type: "string" }, ticks: { type: "string" }, out: { type: "string" },
} });
assert(url && run && ticks && out, "Use --url URL --run DIR --ticks T1,T2,... --out NEW_DIR");
const visits = ticks.split(",").map(Number);
const index = parse("LabRun", JSON.parse(readFileSync(join(run, "run.json"), "utf8")));
const start = parse("LabStart", await (await fetch(new URL("/v1/lab/start", url))).json());
assert.equal(start.runs?.length, 1);
assert.equal(start.runDigest, index.runDigest);
const samples = new Map<number, LabHistorySample>();
const wanted = new Set(visits);
const lines = createInterface({ input: createReadStream(join(run, "history.jsonl.gz")).pipe(createGunzip()), crlfDelay: Infinity });
for await (const line of lines) {
  const data: unknown = JSON.parse(line);
  if (!data || typeof data !== "object" || !("tick" in data) || typeof data.tick !== "number" || !wanted.has(data.tick)) continue;
  const sample = parse("LabHistorySample", data);
  samples.set(sample.tick, sample);
}
assert.equal(samples.size, wanted.size, "Each requested tick must be recorded");
mkdirSync(out);
const browser = await chromium.launch({ channel: "chrome", headless: true });
const page = await browser.newPage({ viewport: { width: 1440, height: 960 } });
const errors: string[] = [];
page.on("pageerror", e => errors.push(e.message));
const requests: string[] = [];
page.on("request", r => {
  const u = new URL(r.url());
  if (u.pathname === "/v1/lab/history") requests.push(u.search);
});
const panel = page.locator("#lab-comparison");
const ready = (t: number) => page.locator(`#lab-comparison[data-ready=true][data-tick="${t}"]`).waitFor();
const select = (name: string) => panel.getByRole("button", { name, exact: true }).click();
async function expectReading(metric: string, expected: number) {
  const cell = panel.locator(`[data-metric="${metric}"] [data-value=A]`);
  await page.waitForFunction(({ metric, expected }) => {
    const raw = document.querySelector(`#lab-comparison [data-metric="${metric}"] [data-value=A]`)?.getAttribute("data-raw");
    return !!raw && Number(raw) === expected;
  }, { metric, expected });
  assert.equal(Number(await cell.getAttribute("data-raw")), expected, metric);
}
try {
  await page.goto(url);
  await ready(0);
  for (const [i, tick] of visits.entries()) {
    const row = samples.get(tick)!;
    const before = requests.length;
    await page.getByLabel("Target tick").fill(String(tick));
    await page.getByRole("button", { name: "Go", exact: true }).click();
    await ready(tick);
    const frame = await page.evaluate(() => {
      const frame = window.symbios!.scene.fieldFrame!;
      return { tick: frame.tick, cursor: frame.eventCursor, epoch: frame.epoch, soil: frame.probe.status === "ok" ? frame.probe.sample.soil : undefined };
    });
    assert.equal(frame.tick, tick);
    assert.equal(frame.cursor, row.eventCursor);
    assert(requests.slice(before).every(q => new URLSearchParams(q).get("runDigest") === index.runDigest));
    await select("Water");
    await expectReading("soil", row.water.soilMl);
    await expectReading("snowfall", row.water.admittedSnowMl);
    await select("Plants");
    await page.getByLabel("Population region").selectOption("global");
    await expectReading("mass", row.biomass);
    await expectReading("abundance", row.abundance);
    await select("Weather");
    await page.getByLabel("Weather region").selectOption("northwest");
    const nw = row.environments.find(e => e.region === "northwest")!;
    const air = nw.variables.find(v => v.variable === "air_temperature")!.value;
    await expectReading("air", air);
    console.log(tick, "cursor", frame.cursor, "northwest °C", air, "snow mL", row.water.snowMl,
      "probe", frame.soil?.frozen, frame.soil?.snowMm, "pages", requests.length - before);
    await page.screenshot({ path: join(out, i + "-" + tick + ".png") });
  }
  assert.deepEqual(errors, []);
} catch (error) {
  await page.screenshot({ path: join(out, "failure.png") });
  console.error(errors, requests.slice(-4), await panel.textContent({ timeout: 1000 }).catch(() => "No panel"));
  throw error;
} finally {
  await browser.close();
}
