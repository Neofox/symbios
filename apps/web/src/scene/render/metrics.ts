import type { WebGLRenderer } from "three";

/**
 * Render metrics (architecture §5): frame interval and CPU render time
 * percentiles, draw calls, triangles, GPU memory objects, and GPU time where
 * EXT_disjoint_timer_query_webgl2 is exposed. rAF intervals alone only show
 * vsync, so CPU frame cost is reported next to them. Allocation-free per frame.
 */

export interface MetricsSnapshot {
  frames: number;
  intervalP50: number;
  intervalP95: number;
  intervalP99: number;
  cpuP50: number;
  cpuP95: number;
  cpuP99: number;
  gpuP50: number | undefined;
  gpuP95: number | undefined;
  fps: number;
  calls: number;
  triangles: number;
  geometries: number;
  textures: number;
  heapMB: number | undefined;
  pixelRatio: number;
  width: number;
  height: number;
  renderer: string;
  longFrames: number;
}

class Ring {
  readonly buf: Float64Array;
  n = 0;
  i = 0;
  readonly #sorted: Float64Array;
  constructor(size: number) {
    this.buf = new Float64Array(size);
    this.#sorted = new Float64Array(size);
  }
  push(v: number): void {
    this.buf[this.i] = v;
    this.i = (this.i + 1) % this.buf.length;
    this.n = Math.min(this.n + 1, this.buf.length);
  }
  percentiles(ps: number[]): number[] {
    if (this.n === 0) return ps.map(() => 0);
    const s = this.#sorted.subarray(0, this.n);
    s.set(this.buf.subarray(0, this.n));
    s.sort();
    return ps.map((p) => s[Math.min(this.n - 1, Math.floor(p * this.n))]!);
  }
  reset(): void {
    this.n = 0;
    this.i = 0;
  }
}

interface TimerExt {
  TIME_ELAPSED_EXT: number;
  GPU_DISJOINT_EXT: number;
}

export class RenderMetrics {
  readonly #interval = new Ring(1800);
  readonly #cpu = new Ring(1800);
  readonly #gpu = new Ring(600);
  #last = 0;
  #frames = 0;
  #long = 0;
  readonly #gl: WebGL2RenderingContext;
  readonly #ext: TimerExt | null;
  #queries: WebGLQuery[] = [];
  #active: WebGLQuery | null = null;
  readonly rendererName: string;

  constructor(renderer: WebGLRenderer) {
    this.#gl = renderer.getContext() as WebGL2RenderingContext;
    this.#ext = this.#gl.getExtension("EXT_disjoint_timer_query_webgl2") as TimerExt | null;
    const dbg = this.#gl.getExtension("WEBGL_debug_renderer_info");
    this.rendererName = dbg ? String(this.#gl.getParameter(dbg.UNMASKED_RENDERER_WEBGL)) : String(this.#gl.getParameter(this.#gl.RENDERER));
  }

  get gpuTimerAvailable(): boolean {
    return this.#ext !== null;
  }

  beginFrame(now: number): void {
    if (this.#last) {
      const dt = now - this.#last;
      this.#interval.push(dt);
      if (dt > 50) this.#long++;
    }
    this.#last = now;
    this.#frames++;
    if (this.#ext && !this.#active && this.#queries.length < 4) {
      const q = this.#gl.createQuery();
      if (q) {
        this.#gl.beginQuery(this.#ext.TIME_ELAPSED_EXT, q);
        this.#active = q;
      }
    }
  }

  endFrame(cpuMillis: number): void {
    this.#cpu.push(cpuMillis);
    if (this.#ext && this.#active) {
      this.#gl.endQuery(this.#ext.TIME_ELAPSED_EXT);
      this.#queries.push(this.#active);
      this.#active = null;
    }
    if (this.#ext && this.#queries.length) {
      const q = this.#queries[0]!;
      if (this.#gl.getQueryParameter(q, this.#gl.QUERY_RESULT_AVAILABLE)) {
        const disjoint = this.#gl.getParameter(this.#ext.GPU_DISJOINT_EXT) as boolean;
        if (!disjoint) this.#gpu.push((this.#gl.getQueryParameter(q, this.#gl.QUERY_RESULT) as number) / 1e6);
        this.#gl.deleteQuery(q);
        this.#queries.shift();
      }
    }
  }

  reset(): void {
    this.#interval.reset();
    this.#cpu.reset();
    this.#gpu.reset();
    this.#frames = 0;
    this.#long = 0;
    this.#last = 0;
  }

  snapshot(renderer: WebGLRenderer): MetricsSnapshot {
    const [i50, i95, i99] = this.#interval.percentiles([0.5, 0.95, 0.99]);
    const [c50, c95, c99] = this.#cpu.percentiles([0.5, 0.95, 0.99]);
    const gpu = this.#gpu.n ? this.#gpu.percentiles([0.5, 0.95]) : undefined;
    const info = renderer.info;
    const mem = (performance as Performance & { memory?: { usedJSHeapSize: number } }).memory;
    return {
      frames: this.#frames,
      intervalP50: i50!,
      intervalP95: i95!,
      intervalP99: i99!,
      cpuP50: c50!,
      cpuP95: c95!,
      cpuP99: c99!,
      gpuP50: gpu?.[0],
      gpuP95: gpu?.[1],
      fps: i50 ? 1000 / i50 : 0,
      calls: info.render.calls,
      triangles: info.render.triangles,
      geometries: info.memory.geometries,
      textures: info.memory.textures,
      heapMB: mem ? mem.usedJSHeapSize / 1048576 : undefined,
      pixelRatio: renderer.getPixelRatio(),
      width: renderer.domElement.width,
      height: renderer.domElement.height,
      renderer: this.rendererName,
      longFrames: this.#long,
    };
  }
}
