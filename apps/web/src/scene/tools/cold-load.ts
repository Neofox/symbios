// Cold-load profile of the viewer. Each run opens a page in a fresh browser context with the HTTP
// cache disabled and times it from navigation to the end of the first animation frame in which the
// scene is ready (`window.symbios.ready`: the accepted baseline's terrain, props and scatter all
// drawn). It reads back the `symbios:*` User Timing spans (scene/timing.ts), the long tasks, the
// long animation frames and the JavaScript heap (peak while loading; retained after a garbage
// collection at the end), and reports the median over the runs. Then the same context turns the
// cache back on, reloads once to fill it and once more to time a warm reload.
//
//   pnpm --filter @symbios/web dev --port 5200     # live also needs the runtime behind /v1
//   pnpm --filter @symbios/web run cold-load --base http://127.0.0.1:5200 [--runs 3]
//     [--pages live,day] [--out apps/web/.captures/cold-load] [--max-task 60] [--no-warm] [--window-position x,y]
//   pnpm --filter @symbios/web run cold-load --compare before=http://127.0.0.1:5201,after=http://127.0.0.1:5200 --pages day
//
// --compare times two or more servers (for example two revisions) under one browser, interleaving
// their runs (before, after, before, after, ...) so background load falls on both alike. It reports
// whether each later server's median ready time is at most the first one's. Only the ready signal
// is common to every revision; a revision without the spans simply has none.
//
// With --max-task, it exits non-zero when a page's median longest main-thread task is longer than
// that many milliseconds. The browser reports only tasks over 50 ms, so a page without one has a
// longest task of 0.
//
// Headed Chrome through playwright-core, like the capture tool, so WebGL runs on the real GPU.
import { mkdirSync, writeFileSync } from "node:fs";
import { loadavg } from "node:os";
import { join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { chromium, type BrowserContext, type Page } from "playwright-core";

const args = process.argv.slice(2);
const opt = (name: string, def: string) => {
  const i = args.indexOf(`--${name}`);
  return i >= 0 && args[i + 1] ? args[i + 1]! : def;
};
const repo = fileURLToPath(new URL("../../../../../", import.meta.url));
const compare = opt("compare", "");
const targets = compare
  ? compare.split(",").map((pair) => {
      const k = pair.indexOf("=");
      if (k <= 0) throw new Error(`--compare takes label=url pairs, got "${pair}"`);
      return { label: pair.slice(0, k), url: pair.slice(k + 1) };
    })
  : [{ label: "default", url: opt("base", "http://127.0.0.1:5173") }];
const runs = Number(opt("runs", "3"));
const out = resolve(repo, opt("out", "apps/web/.captures/cold-load"));
const warm = !args.includes("--no-warm");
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
interface Load {
  readyMillis: number;
  spans: Span[];
  longTasks: Task[];
  frames: Frame[];
  /** Largest used JavaScript heap sampled each frame up to ready plus the tail (MiB). */
  peakHeapMiB: number | undefined;
  /** Used JavaScript heap after a forced garbage collection at the end (MiB). */
  retainedHeapMiB: number;
  /** Bytes received over the network for the load, as the resource timing entries report them. */
  transferBytes: number;
}
interface Run extends Load {
  /** One-minute load average when the run started. */
  loadAverage: number;
  warmReadyMillis: number | undefined;
  errors: string[];
}

// Runs in the page before any of its scripts, on every navigation.
function probe(): void {
  const load: { readyAt: number | undefined; peakHeap: number; longTasks: Task[]; frames: Frame[] } = { readyAt: undefined, peakHeap: 0, longTasks: [], frames: [] };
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
  // performance.memory is a snapshot taken when it is read, so it is read every frame.
  const heap = () => (performance as Performance & { memory?: { usedJSHeapSize: number } }).memory?.usedJSHeapSize ?? 0;
  // Ready is read right after each animation-frame callback, so the frame that first draws it counts.
  const raf = window.requestAnimationFrame.bind(window);
  window.requestAnimationFrame = (cb) =>
    raf((t) => {
      cb(t);
      load.peakHeap = Math.max(load.peakHeap, heap());
      if (load.readyAt === undefined && (window as unknown as { symbios?: { ready: boolean } }).symbios?.ready === true) load.readyAt = performance.now();
    });
}

// --window-position x,y opens the window there (screen points, top-left origin). The display under
// it sets the refresh rate, and the viewer meshes its terrain a slice per frame: pin it when comparing.
const windowPosition = opt("window-position", "");
const browser = await chromium.launch({
  channel: "chrome",
  headless: false,
  args: [
    "--hide-scrollbars",
    "--disable-background-timer-throttling",
    "--disable-renderer-backgrounding",
    "--disable-backgrounding-occluded-windows",
    "--enable-precise-memory-info",
    ...(windowPosition ? [`--window-position=${windowPosition}`] : []),
  ],
});

/** Opens `url` (or reloads the page) and waits for ready plus the tail; returns what the page measured. */
async function measureLoad(page: Page, ctx: BrowserContext, url: string | undefined): Promise<Load> {
  if (url === undefined) await page.reload();
  else await page.goto(url);
  await page.waitForFunction(() => (window as unknown as { __load: { readyAt?: number } }).__load.readyAt !== undefined, undefined, { timeout: 90_000, polling: 100 });
  await page.waitForTimeout(TAIL_MILLIS);
  const load = await page.evaluate(() => {
    const l = (window as unknown as { __load: { readyAt: number; peakHeap: number; longTasks: Task[]; frames: Frame[] } }).__load;
    const spans = performance
      .getEntriesByType("measure")
      .filter((e) => e.name.startsWith("symbios:"))
      .map((e) => ({ name: e.name.slice("symbios:".length), start: e.startTime, duration: e.duration }));
    const transferBytes = (performance.getEntriesByType("resource") as PerformanceResourceTiming[]).reduce((a, e) => a + e.transferSize, 0);
    return { readyMillis: l.readyAt, peakHeap: l.peakHeap, spans, longTasks: l.longTasks, frames: l.frames, transferBytes };
  });
  const cdp = await ctx.newCDPSession(page);
  await cdp.send("HeapProfiler.collectGarbage");
  const retained = (await cdp.send("Runtime.getHeapUsage")).usedSize;
  await cdp.detach();
  const mib = (b: number) => Math.round((b / 1048576) * 10) / 10;
  const { peakHeap, ...rest } = load;
  return { ...rest, peakHeapMiB: peakHeap > 0 ? mib(peakHeap) : undefined, retainedHeapMiB: mib(retained) };
}

async function once(url: string, timeWarm: boolean): Promise<Run> {
  const loadAverage = Math.round(loadavg()[0]! * 100) / 100;
  const ctx = await browser.newContext({ viewport: VIEWPORT, deviceScaleFactor: DPR });
  const page = await ctx.newPage();
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(String(e)));
  page.on("console", (m) => {
    if (m.type() === "error") errors.push(m.text());
  });
  await page.addInitScript(probe);
  // The context starts with an empty cache; disabling it also keeps this load from reading anything
  // a previous request of the same load stored.
  const net = await ctx.newCDPSession(page);
  await net.send("Network.enable");
  await net.send("Network.setCacheDisabled", { cacheDisabled: true });
  const cold = await measureLoad(page, ctx, url);
  let warmReadyMillis: number | undefined;
  if (timeWarm) {
    // A load with the cache disabled stores nothing: one reload fills the cache, the next is warm.
    await net.send("Network.setCacheDisabled", { cacheDisabled: false });
    await measureLoad(page, ctx, undefined);
    warmReadyMillis = Math.round((await measureLoad(page, ctx, undefined)).readyMillis);
  }
  await ctx.close();
  return { ...cold, loadAverage, warmReadyMillis, errors };
}

const median = (xs: number[]): number => {
  const s = [...xs].sort((a, b) => a - b);
  return s.length === 0 ? NaN : s.length % 2 ? s[(s.length - 1) / 2]! : (s[s.length / 2 - 1]! + s[s.length / 2]!) / 2;
};
const r = (x: number): number => Math.round(x * 10) / 10;

function summarize(results: Run[]) {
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
  // First start of each span name: when the phase began, relative to navigation.
  const firstStart: Record<string, number> = {};
  for (const n of names) firstStart[n] = Math.round(median(results.map((x) => x.spans.find((s) => s.name === n)?.start ?? NaN).filter((v) => !Number.isNaN(v))));
  const longest = results.map((x) => Math.max(0, ...x.longTasks.map((t) => t.duration)));
  const warmRuns = results.map((x) => x.warmReadyMillis).filter((v): v is number => v !== undefined);
  const peaks = results.map((x) => x.peakHeapMiB).filter((v): v is number => v !== undefined);
  return {
    readyMillis: results.map((x) => Math.round(x.readyMillis)),
    readyMedian: Math.round(median(results.map((x) => x.readyMillis))),
    warmReadyMillis: warmRuns,
    warmReadyMedian: warmRuns.length ? Math.round(median(warmRuns)) : undefined,
    longestTask: longest.map(Math.round),
    longestTaskMedian: Math.round(median(longest)),
    longTasksOver50: results.map((x) => x.longTasks.length),
    peakHeapMiB: peaks,
    peakHeapMedianMiB: peaks.length ? r(median(peaks)) : undefined,
    retainedHeapMiB: results.map((x) => x.retainedHeapMiB),
    retainedHeapMedianMiB: r(median(results.map((x) => x.retainedHeapMiB))),
    transferKiB: results.map((x) => Math.round(x.transferBytes / 1024)),
    loadAverage: results.map((x) => x.loadAverage),
    phases,
    firstStart,
    errors: results.flatMap((x) => x.errors),
  };
}

mkdirSync(out, { recursive: true });
const report: Record<string, unknown> = {
  targets,
  runs,
  viewport: VIEWPORT,
  deviceScaleFactor: DPR,
  browser: browser.version(),
  capturedAt: new Date().toISOString(),
  pages: {},
};
for (const name of pages) {
  const query = `?${PAGES[name]!}&dpr=${DPR}`;
  // One unmeasured load per server warms the dev server's module transforms and the runtime.
  for (const t of targets) await once(`${t.url}/${query}`, false);
  const results = new Map(targets.map((t) => [t.label, [] as Run[]]));
  for (let i = 0; i < runs; i++) for (const t of targets) results.get(t.label)!.push(await once(`${t.url}/${query}`, warm));
  const perPage: Record<string, unknown> = {};
  for (const t of targets) {
    const rs = results.get(t.label)!;
    const summary = summarize(rs);
    perPage[t.label] = { url: t.url, summary, runs: rs };
    if (summary.longestTaskMedian > maxTask) failures.push(`${name} ${t.label}: median longest task ${summary.longestTaskMedian} ms > ${maxTask} ms`);
    const who = targets.length > 1 ? `${name} ${t.label}` : name;
    console.log(
      `${who}: ready ${summary.readyMillis.join(", ")} ms (median ${summary.readyMedian}); warm ${summary.warmReadyMillis.join(", ")} ms (median ${summary.warmReadyMedian ?? "-"}); ` +
        `longest task ${summary.longestTask.join(", ")} ms (median ${summary.longestTaskMedian}); long tasks ${summary.longTasksOver50.join(", ")}; ` +
        `heap peak ${summary.peakHeapMedianMiB ?? "-"} MiB, retained ${summary.retainedHeapMedianMiB} MiB; load average ${summary.loadAverage.join(", ")}`,
    );
    for (const [n, p] of Object.entries(summary.phases)) console.log(`  ${n.padEnd(22)} from ${String(summary.firstStart[n]).padStart(6)} ms  total ${String(p.total).padStart(7)} ms  max ${String(p.max).padStart(7)} ms  x${p.count}`);
    // The longest frames of the median run, with their scripts, to attribute the stalls.
    const mid = rs.map((x, i) => [x.readyMillis, i] as const).sort((a, b) => a[0] - b[0])[Math.floor(rs.length / 2)]![1];
    for (const f of [...rs[mid]!.frames].sort((a, b) => b.duration - a.duration).slice(0, 4)) {
      console.log(`  frame at ${Math.round(f.start)} ms: ${Math.round(f.duration)} ms (blocking ${Math.round(f.blocking)}): ${f.scripts.map((s) => `${s.invoker}${s.fn ? `/${s.fn}` : ""} ${s.duration}`).join("; ")}`);
    }
  }
  if (targets.length > 1) {
    const first = targets[0]!;
    const ref = (perPage[first.label] as { summary: { readyMedian: number } }).summary.readyMedian;
    const verdicts: Record<string, unknown> = {};
    for (const t of targets.slice(1)) {
      const m = (perPage[t.label] as { summary: { readyMedian: number } }).summary.readyMedian;
      verdicts[t.label] = { readyMedian: m, [`${first.label}ReadyMedian`]: ref, atMost: m <= ref };
      console.log(`${name}: ${t.label} median ready ${m} ms ${m <= ref ? "<=" : ">"} ${first.label} ${ref} ms`);
    }
    perPage.comparison = verdicts;
  }
  (report.pages as Record<string, unknown>)[name] = perPage;
}
writeFileSync(join(out, "cold-load.json"), `${JSON.stringify(report, null, 2)}\n`);
console.log(`wrote ${join(out, "cold-load.json")}`);
await browser.close();
for (const f of failures) console.error(`FAIL ${f}`);
if (failures.length > 0) process.exit(1);
