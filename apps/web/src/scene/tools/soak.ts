// Emit one JSON record per minute during an uninterrupted 1080p Chrome run.
// Usage: node soak.ts [url] [--minutes N] (default 30). The first record carries
// coldLoadMs: from just before page.goto until the creature's first current frame.
import { setTimeout as delay } from "node:timers/promises";
import { chromium } from "playwright-core";
import { DAY_SECONDS } from "../fixtures/day-stream.ts";

const args = process.argv.slice(2);
const minutesAt = args.indexOf("--minutes");
const minutesArg = minutesAt < 0 ? "30" : args.splice(minutesAt, 2)[1];
if (!minutesArg || !/^[1-9]\d*$/.test(minutesArg)) throw new Error("--minutes needs a positive whole number");
const minutes = Number(minutesArg);
const url = new URL(args[0] ?? "http://127.0.0.1:5173/");
const minuteMs = 60_000;
url.search = new URLSearchParams({
  stream: "day", rate: String(DAY_SECONDS / (minutes * 60)), view: "island", hud: "0", quality: "high", dpr: "1",
}).toString();
const browser = await chromium.launch({
  channel: "chrome", headless: false,
  args: ["--disable-background-timer-throttling", "--disable-renderer-backgrounding", "--disable-backgrounding-occluded-windows", "--enable-precise-memory-info"],
});
try {
  const page = await browser.newPage({ viewport: { width: 1920, height: 1080 }, deviceScaleFactor: 1 });
  const cdp = await page.context().newCDPSession(page);
  const errors: string[] = [];
  page.on("pageerror", e => errors.push(String(e)));
  page.on("console", m => { if (m.type() === "error") errors.push(m.text()); });
  page.on("requestfailed", r => errors.push(`${r.url()} ${r.failure()?.errorText}`));
  await page.addInitScript(() => {
    document.addEventListener("webglcontextlost", () => console.error("WebGL context lost"), true);
  });
  const loadStart = performance.now();
  await page.goto(url.href);
  await page.waitForFunction(() => window.symbios?.scene.entities.creature("ent_000001")?.current);
  const coldLoadMs = Math.round(performance.now() - loadStart);
  await page.evaluate(() => window.symbios!.scene.metrics.reset());
  const start = performance.now();
  const bookmarks = ["1", "3", "4", "6", "9"]; // island, creature, cottage, spine, map
  console.log(JSON.stringify({ coldLoadMs, browser: browser.version(), url: url.href, started: new Date().toISOString() }));
  let lastFrame = -1;
  let lastTick = -1;
  for (let minute = 0; minute <= minutes; minute++) {
    await delay(Math.max(0, start + minute * minuteMs - performance.now()));
    const sample = await page.evaluate(() => {
      const { scene, driver } = window.symbios!;
      return {
        ...scene.metrics.snapshot(scene.renderer), tick: driver.store.tick, phase: driver.info.phase,
        cursor: driver.info.eventCursor, decisions: driver.decisions.length,
        contextLost: scene.renderer.getContext().isContextLost(),
        warnings: [...scene.lib.warnings, ...scene.entities.warnings],
      };
    });
    // Collect at the same camera bookmark after each complete ten-minute block.
    // The timed sample above always precedes this diagnostic GC.
    let retainedHeapBytes: number | undefined;
    if (minute % 10 === 0) {
      await cdp.send("HeapProfiler.collectGarbage");
      retainedHeapBytes = (await cdp.send("Runtime.getHeapUsage")).usedSize;
    }
    const elapsedMs = Math.round(performance.now() - start);
    const bookmark = minute ? bookmarks[(minute - 1) % bookmarks.length] : "1";
    console.log(JSON.stringify({ minute, elapsedMs, bookmark, ...sample, retainedHeapBytes, errors }));
    if (sample.frames <= lastFrame || sample.tick <= lastTick || sample.contextLost || sample.warnings.length || errors.length) {
      throw new Error(`Scene failed the stability check at minute ${minute}`);
    }
    lastFrame = sample.frames;
    lastTick = sample.tick;
    if (minute < minutes) await page.keyboard.press(bookmarks[minute % bookmarks.length]!);
  }
} finally {
  await browser.close();
}
