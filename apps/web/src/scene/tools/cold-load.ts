// Cold-load profile of the viewer. Each run opens a page in a fresh browser context (empty cache)
// and times it from navigation to the end of the first animation frame in which the scene is
// ready (`window.symbios.ready`: the accepted baseline's terrain, props and scatter all drawn).
// It reads back the `symbios:*` User Timing spans (scene/timing.ts), the long tasks and the long
// animation frames, and reports the median over the runs.
//
//   pnpm --filter @symbios/web dev --port 5200     # live also needs the runtime behind /v1
//   pnpm --filter @symbios/web run cold-load --base http://127.0.0.1:5200 [--runs 3]
//     [--pages live,day] [--out apps/web/.captures/cold-load] [--max-task 60]
//
// With --max-task, it exits non-zero when a page's median longest main-thread task is longer than
// that many milliseconds. The browser reports only tasks over 50 ms, so a page without one has a
// longest task of 0.
//
// Headed Chrome through playwright-core, like the capture tool, so WebGL runs on the real GPU.
import { mkdirSync, writeFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { chromium } from "playwright-core";

const args = process.argv.slice(2);
const opt = (name: string, def: string) => {
  const i = args.indexOf(`--${name}`);
  return i >= 0 && args[i + 1] ? args[i + 1]! : def;
};
const repo = fileURLToPath(new URL("../../../../../", import.meta.url));
const base = opt("base", "http://127.0.0.1:5173");
const runs = Number(opt("runs", "3"));
const out = resolve(repo, opt("out", "apps/web/.captures/cold-load"));
const VIEWPORT = { width: 1600, height: 900 };
const DPR = 2;
const PAGES: Record<string, string> = { live: "hud=0", day: "stream=day&hud=0" };
const pages = opt("pages", "live,day").split(",");
const maxTask = Number(opt("max-task", "Infinity"));
const failures: string[] = [];
for (const p of pages) if (!(p in PAGES)) throw new Error(`unknown page "${p}"; valid: ${Object.keys(PAGES).join(", ")}`);
/** Spans after ready that still belong to the load (props and scatter swap in, late tasks). */
const TAIL_MILLIS = 1500;

interface Span {
  name: string;
  start: number;
  duration: number;
}
interface Task {
  start: number;
  duration: number;
}
interface Frame extends Task {
  blocking: number;
  scripts: { invoker: string; fn: string; duration: number }[];
}
interface Run {
  readyMillis: number;
  spans: Span[];
  longTasks: Task[];
  frames: Frame[];
  errors: string[];
}

// Runs in the page before any of its scripts.
function probe(): void {
  const load: { readyAt: number | undefined; longTasks: Task[]; frames: Frame[] } = { readyAt: undefined, longTasks: [], frames: [] };
  (window as unknown as { __load: typeof load }).__load = load;
  new PerformanceObserver((list) => {
    for (const e of list.getEntries()) load.longTasks.push({ start: e.startTime, duration: e.duration });
  }).observe({ type: "longtask", buffered: true });
  new PerformanceObserver((list) => {
    for (const e of list.getEntries() as (PerformanceEntry & { blockingDuration: number; scripts: { invoker: string; sourceFunctionName: string; duration: number }[] })[]) {
      load.frames.push({
        start: e.startTime,
        duration: e.duration,
        blocking: e.blockingDuration,
        scripts: e.scripts.map((s) => ({ invoker: s.invoker, fn: s.sourceFunctionName, duration: Math.round(s.duration) })),
      });
    }
  }).observe({ type: "long-animation-frame", buffered: true });
  // Ready is read right after each animation-frame callback, so the frame that first draws it counts.
  const raf = window.requestAnimationFrame.bind(window);
  window.requestAnimationFrame = (cb) =>
    raf((t) => {
      cb(t);
      if (load.readyAt === undefined && (window as unknown as { symbios?: { ready: boolean } }).symbios?.ready === true) load.readyAt = performance.now();
    });
}

const browser = await chromium.launch({
  channel: "chrome",
  headless: false,
  args: ["--hide-scrollbars", "--disable-background-timer-throttling", "--disable-renderer-backgrounding", "--disable-backgrounding-occluded-windows"],
});

async function once(query: string): Promise<Run> {
  const ctx = await browser.newContext({ viewport: VIEWPORT, deviceScaleFactor: DPR });
  const page = await ctx.newPage();
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(String(e)));
  page.on("console", (m) => {
    if (m.type() === "error") errors.push(m.text());
  });
  await page.addInitScript(probe);
  await page.goto(`${base}/?${query}&dpr=${DPR}`);
  await page.waitForFunction(() => (window as unknown as { __load: { readyAt?: number } }).__load.readyAt !== undefined, undefined, { timeout: 90_000, polling: 100 });
  await page.waitForTimeout(TAIL_MILLIS);
  const run = await page.evaluate(() => {
    const load = (window as unknown as { __load: { readyAt: number; longTasks: Task[]; frames: Frame[] } }).__load;
    const spans = performance
      .getEntriesByType("measure")
      .filter((e) => e.name.startsWith("symbios:"))
      .map((e) => ({ name: e.name.slice("symbios:".length), start: e.startTime, duration: e.duration }));
    return { readyMillis: load.readyAt, spans, longTasks: load.longTasks, frames: load.frames };
  });
  await ctx.close();
  return { ...run, errors };
}

const median = (xs: number[]): number => {
  const s = [...xs].sort((a, b) => a - b);
  return s.length === 0 ? NaN : s.length % 2 ? s[(s.length - 1) / 2]! : (s[s.length / 2 - 1]! + s[s.length / 2]!) / 2;
};
const r = (x: number): number => Math.round(x * 10) / 10;

mkdirSync(out, { recursive: true });
const report: Record<string, unknown> = { base, runs, viewport: VIEWPORT, deviceScaleFactor: DPR, capturedAt: new Date().toISOString(), pages: {} };
for (const name of pages) {
  // One unmeasured load warms the dev server's module transforms and the runtime.
  await once(PAGES[name]!);
  const results: Run[] = [];
  for (let i = 0; i < runs; i++) results.push(await once(PAGES[name]!));
  // Per run: each span name's total and longest single span, up to ready plus the tail.
  const names = [...new Set(results.flatMap((x) => x.spans.map((s) => s.name)))];
  const phases: Record<string, { total: number; max: number; count: number }> = {};
  for (const n of names) {
    const per = results.map((x) => x.spans.filter((s) => s.name === n));
    phases[n] = {
      total: r(median(per.map((p) => p.reduce((a, s) => a + s.duration, 0)))),
      max: r(median(per.map((p) => Math.max(0, ...p.map((s) => s.duration))))),
      count: median(per.map((p) => p.length)),
    };
  }
  const longest = results.map((x) => Math.max(0, ...x.longTasks.map((t) => t.duration)));
  const summary = {
    readyMillis: results.map((x) => Math.round(x.readyMillis)),
    readyMedian: Math.round(median(results.map((x) => x.readyMillis))),
    longestTask: longest.map(Math.round),
    longestTaskMedian: Math.round(median(longest)),
    longTasksOver50: results.map((x) => x.longTasks.length),
    phases,
    errors: results.flatMap((x) => x.errors),
  };
  (report.pages as Record<string, unknown>)[name] = { summary, runs: results };
  if (summary.longestTaskMedian > maxTask) failures.push(`${name}: median longest task ${summary.longestTaskMedian} ms > ${maxTask} ms`);
  console.log(`${name}: ready ${summary.readyMillis.join(", ")} ms (median ${summary.readyMedian}); longest task ${summary.longestTask.join(", ")} ms (median ${summary.longestTaskMedian}); long tasks ${summary.longTasksOver50.join(", ")}`);
  for (const [n, p] of Object.entries(phases)) console.log(`  ${n.padEnd(22)} total ${String(p.total).padStart(7)} ms  max ${String(p.max).padStart(7)} ms  x${p.count}`);
  // The longest frames of the median run, with their scripts, to attribute the stalls.
  const mid = results.map((x, i) => [x.readyMillis, i] as const).sort((a, b) => a[0] - b[0])[Math.floor(results.length / 2)]![1];
  for (const f of [...results[mid]!.frames].sort((a, b) => b.duration - a.duration).slice(0, 4)) {
    console.log(`  frame at ${Math.round(f.start)} ms: ${Math.round(f.duration)} ms (blocking ${Math.round(f.blocking)}): ${f.scripts.map((s) => `${s.invoker}${s.fn ? `/${s.fn}` : ""} ${s.duration}`).join("; ")}`);
  }
}
writeFileSync(join(out, "cold-load.json"), `${JSON.stringify(report, null, 2)}\n`);
console.log(`wrote ${join(out, "cold-load.json")}`);
await browser.close();
for (const f of failures) console.error(`FAIL ${f}`);
if (failures.length > 0) process.exit(1);
