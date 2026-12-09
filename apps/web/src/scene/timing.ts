// User Timing for the load phases. Each span becomes a `symbios:<name>` measure: it shows in a
// DevTools performance trace, and tools/cold-load.ts reads it back. Cheap, but call it per phase,
// never per chunk.

/** Records the span from `start` to `end` as the measure `symbios:<name>`. */
export function measure(name: string, start: number, end = performance.now()): void {
  performance.measure(`symbios:${name}`, { start, end });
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
