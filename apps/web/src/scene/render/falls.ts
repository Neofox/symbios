import {
  BoxGeometry,
  Color,
  Group,
  InstancedBufferAttribute,
  InstancedMesh,
  MeshBasicMaterial,
  SRGBColorSpace,
} from "three";
import { baseMm, type BlockPos, type WaterBody } from "@symbios/contracts";
import type { Ground } from "../blocks/ground.ts";
import type { BlockPublication } from "../blocks/sync.ts";
import type { LightingState } from "./daylight.ts";
import { fallLook, type FallLook } from "./liquid-looks.ts";

/**
 * Falls as cube particles (plan 5, V3). Each verified fall `{at, to}` whose target lies below its
 * source gets one emitter on the face of its `at` cell that looks toward the target: the first of
 * +x, -x, +z, -z whose neighbour column holds the target at or below the lip, or, when none does
 * (the lip's pour lands elsewhere first), the first whose neighbour at the `at` cell's height is
 * not solid, else +x. An outlet may stay listed after a pool stops spilling. Its cubes leave that
 * face at the source's level, move outward and fall under gravity to the target's level, then
 * start again. Every number comes from the source body's liquid (`liquidLook(slug).fall`), rated by
 * the head, the source's level above the bottom of the `at` cell's layer. A cube's place is a pure
 * function of the fall's seed, its index and the time: the same falls at the same time draw the
 * same cubes.
 *
 * All cubes are one `InstancedMesh` of unit cubes in an unlit material, lit like the water surface
 * (`water.ts`) from the shared ambient and key direction. They cast and receive no shadow, are not
 * emissive and stay on the default layer.
 */

/**
 * Whether a pool pours with no spill head: a land sheet (liquids law 10) is a finite body all in one
 * layer, every cell of it air at the opening. The viewer does not hold the opening, so it reads a
 * body the kernel formed during the run (`wb_f` IDs) whose lips all lie in its anchor's layer as a
 * sheet. A part that split off an opening body in that body's own bed, or water standing in cells dug
 * out of the ground, reads as one too, although the kernel keeps its head: while such a pool fills
 * from above, its falls show up to one head early.
 */
export function pourWithoutHead(b: WaterBody): boolean {
  return b.kind === "pool" && b.id.startsWith("wb_f") && b.falls.every(({ at }) => at.y === b.anchor.y);
}

/** One fall's emitter. Everything but `key` and `at` is derived from the verified world and its look. */
export interface FallEmitter {
  /** `x,y,z,to` of the fall: its identity, and its seed's input. */
  readonly key: string;
  readonly at: BlockPos;
  /** The target body's ID. */
  readonly to: string;
  /** The source body's ID, and its liquid's slug (the anchor's material). */
  readonly from: string;
  readonly liquid: string;
  /** The lip face's outward direction along x and z: one of (±1, 0), (0, ±1). */
  readonly dir: readonly [number, number];
  /** The lip face's centre at the source's level, world metres. */
  readonly origin: readonly [number, number, number];
  /** The head, mm, clamped to the look's range. */
  readonly headMm: number;
  /** Cubes in flight. */
  readonly cubes: number;
  /** Outward speed, m/s. */
  readonly speed: number;
  /** Seconds from the lip to the target's level. */
  readonly life: number;
  /** FNV-1a of `key`. */
  readonly seed: number;
  readonly look: FallLook;
}

export interface FallsStats {
  /** Verified outlets, and visible cubes across active outlets. */
  emitters: number;
  cubes: number;
  /** Emitters the last apply added and removed, by `(at, to)`. */
  opened: number;
  closed: number;
}

export interface FallsRig {
  /** The cubes; add this to the scene. */
  readonly group: Group;
  /**
   * Follows `ground`: its falls' emitters, diffed by `(at, to)` against the last applied. A kept
   * fall takes its new head and rate. The publication is not needed to find them.
   */
  apply(ground: Ground, pub: BlockPublication | undefined): void;
  /** Places every cube at `nowMs` (any clock: positions depend on it alone) and lights them. */
  update(nowMs: number, light: LightingState): void;
  stats(): FallsStats;
  /** Verified outlet keys (`x,y,z,to`), including dormant outlets. */
  keys(): string[];
  dispose(): void;
}

/** FNV-1a, 32 bits, of the UTF-8 bytes of `s`. */
export function fallSeed(s: string): number {
  let h = 0x811c9dc5;
  for (const b of new TextEncoder().encode(s)) h = Math.imul(h ^ b, 0x01000193);
  return h >>> 0;
}

/** A uniform number in [0, 1) from three integers (an integer mix; no state). */
function unit(seed: number, i: number, k: number): number {
  let h = seed ^ Math.imul(i + 1, 0x9e3779b1) ^ Math.imul(k, 0x85ebca77);
  h = Math.imul(h ^ (h >>> 16), 0x7feb352d);
  h = Math.imul(h ^ (h >>> 15), 0x846ca68b);
  h ^= h >>> 16;
  return (h >>> 0) / 4294967296;
}

const DIRECTIONS = [[1, 0], [-1, 0], [0, 1], [0, -1]] as const;

const clamp = (v: number, [lo, hi]: readonly [number, number]): number => Math.min(hi, Math.max(lo, v));

/** The emitters of every fall of `ground`'s verified bodies, in body then fall order. */
export function fallEmitters(ground: Ground): FallEmitter[] {
  const store = ground.store;
  const v = store.volume;
  const bm = v.blockMeters;
  const layerMm = Math.round(bm * 1000);
  const base = baseMm(v);
  const out: FallEmitter[] = [];
  for (const b of store.water) {
    if (b.falls.length === 0) continue;
    const liquid = store.materials[store.materialAt(b.anchor)]!;
    const look = fallLook(liquid);
    for (const fall of b.falls) {
      const to = store.waterBody(fall.to);
      if (to === undefined || to.levelMm >= b.levelMm) continue;
      const { at } = fall;
      // The face whose neighbour column holds the target at or below the lip.
      let dir: readonly [number, number] | undefined;
      for (const d of DIRECTIONS) {
        for (let y = at.y; y >= 0 && dir === undefined; y--) {
          if (ground.waterAtCell({ x: at.x + d[0], y, z: at.z + d[1] })?.id === fall.to) dir = d;
        }
        if (dir !== undefined) break;
      }
      dir ??= DIRECTIONS.find((d) => !ground.solidAt({ x: at.x + d[0], y: at.y, z: at.z + d[1] })) ?? DIRECTIONS[0];
      const headMm = clamp(b.levelMm - (base + layerMm * at.y), look.headMm);
      const rate = headMm / look.referenceHeadMm;
      const key = `${at.x},${at.y},${at.z},${fall.to}`;
      out.push({
        key,
        at: { x: at.x, y: at.y, z: at.z },
        to: fall.to,
        from: b.id,
        liquid,
        dir,
        origin: [v.origin.x + (at.x + 0.5 + dir[0] / 2) * bm, b.levelMm / 1000, v.origin.z + (at.z + 0.5 + dir[1] / 2) * bm],
        headMm,
        cubes: clamp(Math.round(look.perLip * rate), look.perLipRange),
        speed: clamp(look.speed * rate, look.speedRange),
        life: Math.sqrt((2 * (b.levelMm - to.levelMm)) / 1000 / look.gravity),
        seed: fallSeed(key),
        look,
      });
    }
  }
  return out;
}

const sameEmitter = (a: FallEmitter, b: FallEmitter): boolean =>
  a.key === b.key && a.from === b.from && a.liquid === b.liquid && a.look === b.look && a.dir[0] === b.dir[0] && a.dir[1] === b.dir[1] &&
  a.origin[0] === b.origin[0] && a.origin[1] === b.origin[1] && a.origin[2] === b.origin[2] &&
  a.headMm === b.headMm && a.cubes === b.cubes && a.speed === b.speed && a.life === b.life;

/** An emitter as the per-frame loop reads it: numbers only. */
interface Drawn {
  readonly emitter: FallEmitter;
  /** First instance. */
  readonly offset: number;
  /** Where cubes start: the face's centre, a half cube out and a half cube down. */
  readonly x0: number;
  readonly y0: number;
  readonly z0: number;
  /** Half the room across the face. */
  readonly across: number;
}

export function createFalls(): FallsRig {
  const group = new Group();
  group.name = "falls";
  const geometry = new BoxGeometry(1, 1, 1);
  const material = new MeshBasicMaterial({ color: 0xffffff });
  material.name = "falls";
  const scratch = new Color();
  let mesh = cubesMesh(geometry, material, 0);
  group.add(mesh);
  let drawn: Drawn[] = [];
  let emitters = new Map<string, FallEmitter>();
  const stats: FallsStats = { emitters: 0, cubes: 0, opened: 0, closed: 0 };
  /** The last time placed: a layout between an update and the render places its cubes there. */
  let last = 0;
  const draining = new Map<string, number>();
  let expires = Infinity;
  let current: Ground | undefined;

  // Falls describe topology, not measured flux. Keep particles on spring-fed paths
  // even when their volumes are constant. Elsewhere give an observed loss a short
  // tail across water steps (500 ms apart). Never change the block mirror.
  function refreshSupply(now: number): void {
    if (!current) return;
    expires = Infinity;
    const supplied = new Set<string>();
    const volume = current.store.volume;
    const base = baseMm(volume);
    const layer = Math.round(volume.blockMeters * 1000);
    // Each target is strictly lower, so one pass covers the entire chain.
    for (const b of [...current.store.water].sort((a, b) => b.levelMm - a.levelMm)) {
      const until = draining.get(b.id) ?? 0;
      if (until > now) expires = Math.min(expires, until);
      else draining.delete(b.id);
      if (b.kind === "sea" || (b.inflowLitersPerTick ?? 0) > 0 || until > now) supplied.add(b.id);
      if (!supplied.has(b.id) || !b.falls.length) continue;
      // A reconnected lake may still retain the entire spring input. Use the
      // lowest visible outlet layer as a proxy for the engine's lowest lip.
      // An actual loss above takes precedence over this visual estimate.
      if (b.kind === "pool" && until <= now) {
        const spillHead = pourWithoutHead(b) ? 0 : (current.spillHeadMm(b.anchor) ?? Infinity);
        if (!b.falls.some(({ at }) => b.levelMm >= base + layer * at.y + spillHead)) {
          supplied.delete(b.id);
          continue;
        }
      }
      for (const f of b.falls) supplied.add(f.to);
    }
    const active = [...emitters.values()].filter((e) => supplied.has(e.from));
    if (drawn.length !== active.length || active.some((e, i) => drawn[i]?.emitter !== e)) {
      layout(active, current.store.volume.blockMeters);
    }
  }

  /** Every cube's place at `nowMs`, written into the matrices in place. */
  const place = (nowMs: number): void => {
    last = nowMs;
    if (drawn.length === 0) return;
    const t = nowMs / 1000;
    const m = mesh.instanceMatrix.array as Float32Array;
    // Indexed loops and locals only: nothing is allocated per frame.
    for (let n = 0; n < drawn.length; n++) {
      const d = drawn[n]!;
      const e = d.emitter;
      const { seed, life, speed, dir } = e;
      const g = e.look.gravity;
      // Across the face: x for a face along z, z for one along x.
      const ax = dir[1] !== 0 ? 1 : 0, az = dir[0] !== 0 ? 1 : 0;
      for (let i = 0; i < e.cubes; i++) {
        // Each cube runs its own phase of the fall's cycle, and takes a new place across the
        // face on each cycle.
        const s = t / life + unit(seed, i, 0);
        const cycle = Math.floor(s);
        const age = (s - cycle) * life;
        const across = (2 * unit(seed, i, cycle + 1) - 1) * d.across;
        const out = speed * age;
        const o = (d.offset + i) * 16;
        m[o + 12] = d.x0 + dir[0] * out + ax * across;
        m[o + 13] = d.y0 - 0.5 * g * age * age;
        m[o + 14] = d.z0 + dir[1] * out + az * across;
      }
    }
    mesh.instanceMatrix.needsUpdate = true;
  };

  /** Lays the cubes of `list` out: instance ranges, sizes and colours, placed at the last time drawn. */
  const layout = (list: readonly FallEmitter[], bm: number): void => {
    let total = 0;
    for (const e of list) total += e.cubes;
    const capacity = mesh.instanceMatrix.count;
    if (total > capacity) {
      group.remove(mesh);
      mesh.dispose();
      mesh = cubesMesh(geometry, material, Math.max(total, 2 * capacity));
      group.add(mesh);
    }
    const m = mesh.instanceMatrix.array as Float32Array;
    const c = mesh.instanceColor!.array as Float32Array;
    drawn = [];
    let offset = 0;
    for (const e of list) {
      const s = e.look.cube;
      scratch.setRGB(e.look.color[0] / 255, e.look.color[1] / 255, e.look.color[2] / 255, SRGBColorSpace);
      for (let i = offset; i < offset + e.cubes; i++) {
        m.fill(0, i * 16, i * 16 + 16);
        m[i * 16] = m[i * 16 + 5] = m[i * 16 + 10] = s;
        m[i * 16 + 15] = 1;
        c[i * 3] = scratch.r;
        c[i * 3 + 1] = scratch.g;
        c[i * 3 + 2] = scratch.b;
      }
      drawn.push({
        emitter: e,
        offset,
        x0: e.origin[0] + (e.dir[0] * s) / 2,
        y0: e.origin[1] - s / 2,
        z0: e.origin[2] + (e.dir[1] * s) / 2,
        across: (bm - s) / 2,
      });
      offset += e.cubes;
    }
    mesh.count = total;
    mesh.instanceColor!.needsUpdate = true;
    place(last);
    stats.cubes = total;
  };

  return {
    group,
    apply(ground, pub) {
      current = ground;
      if (pub?.kind !== "edit") draining.clear();
      else {
        for (const id of pub.changedBodies) {
          const before = pub.previous?.waterBody(id)?.volumeLiters;
          const after = ground.store.waterBody(id)?.volumeLiters;
          if (after === undefined) draining.delete(id);
          else if (before !== undefined && before > after) draining.set(id, last + 1200);
        }
      }
      const next = new Map<string, FallEmitter>();
      let opened = 0;
      for (const e of fallEmitters(ground)) {
        const old = emitters.get(e.key);
        if (old === undefined) opened++;
        const keep = old !== undefined && sameEmitter(old, e);
        next.set(e.key, keep ? old : e);
      }
      let closed = 0;
      for (const key of emitters.keys()) if (!next.has(key)) closed++;
      emitters = next;
      stats.emitters = next.size;
      stats.opened = opened;
      stats.closed = closed;
      refreshSupply(last);
    },
    update(nowMs, light) {
      // The water surface's light (water.ts), for an upward face.
      const a = light.ambientColor;
      scratch.setRGB(a[0], a[1], a[2], SRGBColorSpace);
      // Math.sqrt, not Math.hypot: V8 allocates for hypot's arguments.
      const intensity = Math.sqrt(scratch.r * scratch.r + scratch.g * scratch.g) * (light.keyDir[1] * 0.5 + 0.5);
      if (material.color.r !== intensity || material.color.g !== intensity || material.color.b !== intensity) material.color.setScalar(intensity);
      if (nowMs >= expires) refreshSupply(nowMs);
      place(nowMs);
    },
    stats: () => ({ ...stats }),
    keys: () => [...emitters.keys()],
    dispose() {
      group.remove(mesh);
      mesh.dispose();
      geometry.dispose();
      material.dispose();
      drawn = [];
      emitters = new Map();
      draining.clear();
      current = undefined;
    },
  };
}

/** An instanced mesh of `capacity` unit cubes, none drawn yet, with a colour per instance. */
function cubesMesh(geometry: BoxGeometry, material: MeshBasicMaterial, capacity: number): InstancedMesh {
  const mesh = new InstancedMesh(geometry, material, capacity);
  mesh.name = "falls_cubes";
  mesh.instanceColor = new InstancedBufferAttribute(new Float32Array(capacity * 3), 3);
  mesh.count = 0;
  mesh.castShadow = false;
  mesh.receiveShadow = false;
  // Cubes move every frame; the bounding sphere an InstancedMesh computes once would go stale.
  mesh.frustumCulled = false;
  return mesh;
}
