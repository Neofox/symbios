// User Timing for the load phases. Each span becomes a `symbios:<name>` measure: it shows in a
// DevTools performance trace, and tools/cold-load.ts reads it back. Cheap, but call it per phase,
// never per chunk.

/**
 * At most this many `symbios:` measures are kept. The browser keeps measures until the page clears
 * them, and some spans (a slow render, an edit) recur for as long as the page runs. A cold load
 * records about a hundred (tools/cold-load.ts reads them all at ready plus its tail); when the
 * count reaches this, every `symbios:` measure is cleared and counting starts again.
 */
export const MAX_MEASURES = 1000;

let recorded = 0;

/** Clears every `symbios:` measure, those observer.ts records directly included; others stay. */
function clearOurs(): void {
  const names = new Set<string>();
  for (const e of performance.getEntriesByType("measure")) if (e.name.startsWith("symbios:")) names.add(e.name);
  for (const n of names) performance.clearMeasures(n);
  recorded = 0;
}

/** Records the span from `start` to `end` as the measure `symbios:<name>`. */
export function measure(name: string, start: number, end = performance.now()): void {
  if (recorded >= MAX_MEASURES) clearOurs();
  performance.measure(`symbios:${name}`, { start, end });
  recorded++;
}

/** Runs `run` and records it as the measure `symbios:<name>`, whether it returns or throws. */
export function timed<T>(name: string, run: () => T): T {
  const start = performance.now();
  try {
    return run();
  } finally {
    measure(name, start);
  }
}
