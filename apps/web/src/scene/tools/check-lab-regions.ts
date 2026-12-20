// Use the geometry edge (A) and deck (B) recordings, seed 20261208.
// Both regions are called "trial". They cover different support cells.
import assert from "node:assert/strict";
import { parseArgs } from "node:util";
import { parse } from "@symbios/contracts";
import { chromium } from "playwright-core";

const { values: { url } } = parseArgs({ options: { url: { type: "string" } } });
assert(url, "Use --url URL");
const start = parse("LabStart", await (await fetch(new URL("/v1/lab/start", url))).json());
assert.deepEqual(start.runs?.map(r => r.key.arm), ["edge", "deck"]);
assert(!start.matchedRegions?.includes("trial"));

const browser = await chromium.launch({ channel: "chrome", headless: true });
const page = await browser.newPage({ viewport: { width: 1500, height: 960 } });
const panel = page.locator("#lab-comparison");
const region = page.getByLabel("Population region");
const species = page.getByLabel("Biomass share species");
const layer = page.getByLabel("Map layer");
const mode = page.getByLabel("Surface mode");
const height = page.getByLabel("Support height");
const errors: string[] = [];
page.on("pageerror", e => errors.push(e.message));

async function check(side: string, tick: number) {
  await page.locator(`#lab-comparison[data-ready=true][data-active="${side}"][data-tick="${tick}"]`).waitFor();
  await page.locator("[data-metric=abundance] [data-value=B][data-raw]").waitFor();
  assert.equal(await region.inputValue(), "trial");
  assert.equal(await species.inputValue(), "flora.wheat");
  const raw = (metric: string, key: string) =>
    panel.locator(`[data-metric="${metric}"] [data-value="${key}"]`).getAttribute("data-raw");
  assert.equal(await raw("abundance", "A"), tick ? "0" : "1");
  assert.equal(await raw("abundance", "B"), tick ? "1" : "0");
  assert.equal(await raw("abundance", "delta"), null);
  if (tick) assert.equal(await raw("share", "B"), "100");
  console.log(side, tick, "trial retained, no delta between different supports");
}

try {
  await page.goto(url);
  await page.locator("#lab-comparison[data-ready=true][data-tick='0']").waitFor();
  await panel.getByRole("button", { name: "Plants", exact: true }).click();
  await region.selectOption("trial");
  await species.selectOption("flora.wheat");
  await panel.locator("[data-metric=share] button").click();
  await check("A", 0);
  await page.getByLabel("Target tick").fill("864000");
  await page.getByRole("button", { name: "Go", exact: true }).click();
  await check("A", 864000);
  await layer.selectOption("moisture");
  await mode.selectOption("slice");
  await height.fill("4");
  await height.press("Enter");
  await panel.locator("[data-side=B]").click();
  await check("B", 864000);
  assert.equal(await layer.inputValue(), "moisture");
  assert.equal(await mode.inputValue(), "slice");
  assert.equal(await height.inputValue(), "4");
  assert.equal(await panel.locator("[data-metric=share] button").getAttribute("aria-pressed"), "true");
  assert.deepEqual(errors, []);
} finally {
  await browser.close();
}
