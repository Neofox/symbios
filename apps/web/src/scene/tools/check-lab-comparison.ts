// Run against two CLI-selected irrigation recordings. Read the expected
// values from disk, independently of the socket, HTTP pages and UI helpers.
import assert from "node:assert/strict";
import { mkdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { parseArgs } from "node:util";
import { LabLayerValues, parse } from "@symbios/contracts";
import { chromium } from "playwright-core";

const { values: { url, left, right, out } } = parseArgs({ options: {
  url: { type: "string" }, left: { type: "string" }, right: { type: "string" }, out: { type: "string" },
} });
assert(url && left && right && out, "Use --url URL --left TREATMENT --right CONTROL --out NEW_DIR");
mkdirSync(out);
const start = parse("LabStart", await (await fetch(new URL("/v1/lab/start", url))).json());
const sites = [left, right].map((dir, i) => {
  const run = parse("LabRun", JSON.parse(readFileSync(join(dir, "run.json"), "utf8")));
  assert.equal(run.runDigest, start.runs?.[i]?.runDigest);
  assert.equal(run.key.caseId, "irrigation");
  assert.equal(run.key.arm, i ? "control" : "treatment");
  const lines = readFileSync(join(dir, "history.jsonl"), "utf8").trim().split("\n");
  return new Map(lines.map(line => {
    const sample = parse("LabHistorySample", JSON.parse(line));
    const site = sample.sites.find(s => s.name === "plant");
    assert(site?.sample?.soil && site.plant);
    assert.deepEqual(site.support, { x: 19, y: 3, z: 7 });
    return [sample.tick, { water: site.sample.soil.waterMl, uptake: site.uptakeMl, condition: site.plant.conditionPermille / 10 }];
  }));
});
const browser = await chromium.launch({ channel: "chrome", headless: true });
const page = await browser.newPage({ viewport: { width: 1500, height: 960 } });
const errors: string[] = [];
page.on("pageerror", e => errors.push(e.message));
const panel = page.locator("#lab-comparison");
const ready = (tick: number, side: string) =>
  page.locator(`#lab-comparison[data-active="${side}"][data-ready=true][data-tick="${tick}"]`).waitFor();
async function seek(tick: number) {
  await page.getByLabel("Target tick").fill(String(tick));
  await page.getByRole("button", { name: "Go", exact: true }).click();
  await ready(tick, "A");
}
async function check(tick: number) {
  const [a,b] = sites.map(s => s.get(tick));
  assert(a && b);
  for (const metric of ["water", "uptake", "condition"] as const) {
    const x: number | undefined = a[metric], y: number | undefined = b[metric];
    assert(x !== undefined && y !== undefined);
    const row = panel.locator(`[data-metric="${metric}"]`);
    for (const [key, want] of Object.entries({ A: x, B: y, delta: y - x })) {
      const cell = row.locator(`[data-value="${key}"]`);
      const raw = await cell.getAttribute("data-raw");
      assert(raw !== null && Math.abs(Number(raw) - want) < 1e-8,
        `tick ${tick}, ${metric} ${key}: expected ${want}, displayed ${raw}`);
      assert((await cell.innerText()).includes(metric === "condition" ? key === "delta" ? "pp" : "%" : "mL"));
    }
  }
  console.log("Verified plant readings", tick, a, b);
}
const capture = (name: string) => page.screenshot({ path: join(out, name + ".png") });
const mapped = () => page.waitForFunction(() => {
  const label = document.querySelector(".lab-map .lab-note")?.textContent ?? "";
  const counts = label.match(/(\d+) \/ (\d+) columns/);
  return counts && Number(counts[1]) > 0 && counts[1] === counts[2];
});
try {
  await page.goto(url);
  await ready(0, "A");
  await page.getByLabel("Recorded site").selectOption("plant");
  for (const tick of [20, 21, 25]) {
    await seek(tick);
    await check(tick);
    await capture("dig-" + tick);
  }
  const jump = panel.locator('.lab-events button[data-tick="25"]').first();
  await jump.waitFor();
  await seek(72000);
  await check(72000);
  await capture("end");
  const layer = page.getByLabel("Map layer");
  for (const key of LabLayerValues) {
    await layer.selectOption(key);
    await mapped();
    assert.equal(await panel.getAttribute("data-tick"), "72000");
  }
  await layer.selectOption("moisture");
  await page.getByLabel("Surface mode").selectOption("slice");
  await page.getByLabel("Support height").fill("3");
  await page.getByLabel("Support height").press("Enter");
  await mapped();
  for (const side of ["B", "A"]) {
    await panel.locator(`button[data-side="${side}"]`).click();
    await ready(72000, side);
    await mapped();
    await check(72000);
    await capture("moisture-" + side);
  }
  await jump.click();
  await ready(25, "A");
  await check(25);
  await seek(20);
  await check(20);
  assert.doesNotMatch(await panel.locator(".lab-events").innerText(), /first flow|completed/i);
  await capture("rewind");
  assert.deepEqual(errors, []);
} catch (e) {
  await capture("failure");
  console.error(errors, await panel.textContent({ timeout: 1500 }).catch(() => "No comparison panel"));
  throw e;
} finally {
  await browser.close();
}
