import { describe, expect, it } from "vitest";
import type { Environment } from "@symbios/contracts";
import { EnvironmentFixtures } from "@symbios/contracts/fixtures";
import type { InstancedMesh } from "three";
import type { Ground } from "../blocks/ground.ts";
import { islandBlocks } from "../fixtures/island-export.ts";
import { BOOKMARKS, CameraRig, type CameraView } from "./camera.ts";
import { lightingFor } from "./daylight.ts";
import { amountOf, Rain, RAIN, SNOW } from "./rain.ts";

const NOON = lightingFor(0.5, 0.8, 0.9);
const FRAME = 1 / 60;

/** The weather of the fixture, with other readings. */
function weather(rate: number, celsius = 12, wind = 5): Environment {
  const env = structuredClone(EnvironmentFixtures["regional-weather"]!);
  const values: Record<string, number> = { precipitation_rate: rate, air_temperature: celsius, wind_speed: wind };
  for (const v of env.variables) v.value = values[v.variable] ?? v.value;
  return env;
}

function looking(view: CameraView, aspect = 16 / 9): CameraRig {
  const rig = new CameraRig();
  rig.setAspect(aspect);
  rig.go(view, true);
  rig.update(0);
  return rig;
}

const at = (view: CameraView, x: number, z: number, height = view.height): CameraView => ({ ...view, target: [x, islandBlocks().ground.exterior(x, z)!.topY, z], height });

/** What is shown at a moment, with the weather as it is. */
function shown(view: CameraView, env: Environment | undefined, seconds = 100, ground: Ground | undefined = islandBlocks().ground): Rain {
  const rain = new Rain();
  rain.update(seconds, FRAME, looking(view), env, ground, NOON);
  return rain;
}

const pieces = (mesh: InstancedMesh) => Array.from({ length: mesh.count }, (_, i) => {
  const m = mesh.instanceMatrix.array.slice(i * 16, i * 16 + 16);
  return { x: m[12]!, y: m[13]!, z: m[14]!, wide: Math.hypot(m[0]!, m[1]!, m[2]!), high: Math.hypot(m[4]!, m[5]!, m[6]!) };
});

describe("rain", () => {
  it("falls wherever the camera looks, whatever quarter of the island the reading names", () => {
    for (const region of ["northwest", "northeast", "southwest", "southeast"] as const) {
      for (const [x, z] of [[-60, -50], [50, -50], [-10, 12], [40, 50]] as const) {
        const { rain } = shown(at(BOOKMARKS.creature!, x, z), { ...weather(6), region });
        expect(rain.mesh.count, `${region}, seen at ${x}, ${z}`).toBeGreaterThan(1000);
      }
    }
  });

  it("is seen from close by, over the whole island and on the map", () => {
    for (const name of ["bank", "creature", "cottage", "home", "spine", "island", "map"]) {
      const view = BOOKMARKS[name]!, drops = pieces(shown(view, weather(2)).rain.mesh);
      const [x, , z] = view.target;
      for (const [east, south] of [[1, 1], [1, -1], [-1, 1], [-1, -1]] as const) {
        const there = drops.filter((d) => (d.x - x) * east > 0 && (d.z - z) * south > 0 && Math.abs(d.x - x) < view.height && Math.abs(d.z - z) < view.height);
        expect(there.length, `${name}, ${east}, ${south}`).toBeGreaterThan(50);
      }
    }
  });

  it.each([[20, 5, 112], [40, 14, 145]] as const)("keeps %i mm/h rain visible without thick foreground streaks between zoom levels", (rate, wind, maxLength) => {
    for (const height of [2.2, 4.2, 12, 46, 110, 235, 320]) {
      for (const perspective of [true, false]) {
        const view = { ...BOOKMARKS.home!, height, perspective }, { eye, distance } = { eye: looking(view).persp.position, distance: looking(view).distance };
        const pixels = (metres: number, d: { x: number; y: number; z: number }) =>
          (metres / (height / 900)) * (perspective ? distance / Math.hypot(d.x - eye.x, d.y - eye.y, d.z - eye.z) : 1);
        const drops = pieces(shown(view, weather(rate, 12, wind)).rain.mesh).filter((d) => d.high > 4 * d.wide);
        const wide = drops.map((d) => pixels(d.wide, d)).sort((a, b) => a - b), high = drops.map((d) => pixels(d.high, d));
        expect(wide[Math.floor(wide.length / 2)], `${height} m`).toBeGreaterThan(1.2);
        expect(wide.at(-1), `${height} m`).toBeLessThan(3.5);
        // Stronger wind also lengthens the diagonal of the streak.
        expect(Math.max(...high), `${height} m`).toBeLessThan(maxLength);
      }
    }
  });

  it("has more drops the harder it rains", () => {
    const counts = [0, 1, 3, 7, 20, 40].map((rate) => shown(BOOKMARKS.home!, weather(rate)).rain.mesh.count);
    expect(counts[0]).toBe(0);
    for (let i = 1; i < counts.length; i++) expect(counts[i]).toBeGreaterThan(1.3 * counts[i - 1]!);
    expect(amountOf(400)).toBe(1);
  });

  it("falls with the wind, and at the speed that belongs to the view", () => {
    const drop = (seconds: number, wind: number) => pieces(shown({ ...BOOKMARKS.map!, height: 256, target: [400, 0, 400] }, weather(7, 12, wind), seconds).rain.mesh)[0]!;
    const a = drop(100, 6), b = drop(100.02, 6);
    expect(a.y - b.y).toBeGreaterThan(0.02 * RAIN.speed(256) * 0.8);
    expect((b.x - a.x) / (a.y - b.y)).toBeCloseTo(0.92 * RAIN.lean(6), 2);
    expect(RAIN.lean(0)).toBe(0);
    const still = drop(100, 0), later = drop(100.02, 0);
    expect(later.x).toBe(still.x);
  });
});

describe("snow", () => {
  it("falls at 0 °C and below, and rain above it", () => {
    for (const [celsius, snows] of [[-6, true], [0, true], [0.1, false], [14, false]] as const) {
      const { rain, snow } = shown(BOOKMARKS.home!, weather(5, celsius));
      expect([rain.mesh.count > 0, snow.mesh.count > 0], `${celsius} °C`).toEqual([!snows, snows]);
    }
  });

  it("reads a missing or stale temperature as rain", () => {
    const stale = weather(5, -6), missing = weather(5, -6);
    stale.variables.find((v) => v.variable === "air_temperature")!.freshness = "stale";
    missing.variables = missing.variables.filter((v) => v.variable !== "air_temperature");
    for (const env of [stale, missing]) {
      const { rain, snow } = shown(BOOKMARKS.home!, env);
      expect([rain.mesh.count > 0, snow.mesh.count > 0]).toEqual([true, false]);
    }
  });

  it("sinks far slower than rain, in cubes of different sizes that sway", () => {
    for (const view of [4, 32, 256]) expect(SNOW.speed(view)).toBeLessThan(RAIN.speed(view) / 5);
    const flakes = (seconds: number) => pieces(shown({ ...BOOKMARKS.map!, height: 256, target: [400, 0, 400] }, weather(5, -3, 0), seconds).snow.mesh);
    const a = flakes(100), b = flakes(100.1), sizes = a.map((f) => f.wide).sort((p, q) => p - q);
    expect(sizes[Math.floor(sizes.length * 0.9)]!).toBeGreaterThan(1.8 * sizes[Math.floor(sizes.length * 0.1)]!);
    for (const f of a.slice(0, 50)) expect(f.high).toBeCloseTo(f.wide, 5);
    expect(new Set(a.slice(0, 50).map((f, i) => Math.sign(Math.round((b[i]!.x - f.x) * 1e4)))).size).toBeGreaterThan(1);
  });
});

describe("a roof", () => {
  const { ground } = islandBlocks();
  const kinds = [["rain", 12], ["snow", -4]] as const;

  it("keeps everything under it dry, in any wind", () => {
    for (const [kind, celsius] of kinds) {
      for (const wind of [0, 14]) {
        for (const view of [BOOKMARKS.cottage!, BOOKMARKS.tower!, BOOKMARKS.cave!, BOOKMARKS.pond!, BOOKMARKS.home!, BOOKMARKS.island!]) {
          for (const seconds of [10, 11.3]) {
            const all = pieces(shown(view, weather(20, celsius, wind), seconds)[kind].mesh);
            expect(all.length).toBeGreaterThan(500);
            // What hops out of a splash is left out: it may meet the foot of a wall, and hops less far than a wall is thick.
            const fallen = kind === "snow" ? all : all.filter((d) => Math.abs(d.wide - d.high) > 1e-6);
            // Where it flew or lay, its column had no higher block. (A matrix holds 32-bit numbers.)
            expect(fallen.filter((d) => (ground.exterior(d.x, d.z)?.topY ?? 0) > d.y + 0.001)).toEqual([]);
          }
        }
      }
    }
  });

  it("is what a drop splashes on, and so is the water of a pond", () => {
    // The slabs of the splashes are the only pieces wider than they are high.
    const slabs = pieces(shown(BOOKMARKS.pond!, weather(40, 12, 0)).rain.mesh).filter((d) => d.wide > 2 * d.high);
    expect(slabs.length).toBeGreaterThan(100);
    let wet = 0;
    for (const { x, y, z } of slabs) {
      const top = ground.exterior(x, z)!, pool = ground.waterAtCell({ x: top.block.x, y: top.block.y + 1, z: top.block.z });
      if (pool) wet++;
      expect(y).toBeCloseTo(Math.max(top.topY, (pool?.levelMm ?? -Infinity) / 1000), 3);
    }
    expect(wet).toBeGreaterThan(0);
  });

  it("shelters the ground behind it from a slanted rain", () => {
    // A flat floor, and a roof whose top is at 4.5 m over the eight metres west of x = 0.
    const flat = (blocks: (bx: number) => number, sea: boolean) => {
      const columns = Array.from({ length: 32 }, (_, cx) => Int16Array.from({ length: 256 }, (_, i) => blocks(cx * 16 + (i & 15))));
      return {
        store: { volume: { origin: { x: -128, y: 0, z: -128 }, size: { x: 512, y: 80, z: 512 }, blockMeters: 0.5 }, water: sea ? [{ kind: "sea", levelMm: 0 }] : [] },
        exteriorColumns: (cx: number) => columns[cx]!,
        exterior: (x: number, z: number) => ({ topY: 0.5, block: { x: Math.floor((x + 128) * 2), y: blocks(Math.floor((x + 128) * 2)), z: Math.floor((z + 128) * 2) } }),
        waterAtCell: () => undefined,
      } as unknown as Ground;
    };
    const view: CameraView = { target: [0, 1, 0], yaw: 0, pitch: 0.6, height: 8, perspective: false };
    const roofed = flat((bx) => (bx >= 240 && bx < 256 ? 8 : 0), true);
    // At 12 m/s it leans 0.6 m aside for each metre down, so what just misses the roof's edge lands 2.2 m behind it.
    const near = (g: Ground) => [1, 2, 3, 4].flatMap((s) => pieces(shown(view, weather(40, 12, 12), s, g).rain.mesh)).filter((d) => d.x > 0.1 && d.x < 1.8 && d.y < 1);
    expect(near(roofed)).toEqual([]);
    expect(near(flat(() => 0, true)).length).toBeGreaterThan(50);
    // A small world with nothing around it has no rain around it either.
    const alone = pieces(shown({ ...view, target: [127, 1, 0] }, weather(40), 1, flat(() => 0, false)).rain.mesh);
    expect(alone.length).toBeGreaterThan(100);
    expect(alone.filter((d) => d.x > 128.1)).toEqual([]);
  });
});

describe("the picture", () => {
  it("is empty without a fresh rate, without a ground and in dry weather", () => {
    const stale = weather(20), missing = weather(20);
    stale.variables.find((v) => v.variable === "precipitation_rate")!.freshness = "stale";
    missing.variables = missing.variables.filter((v) => v.variable !== "precipitation_rate");
    const rain = new Rain(), rig = looking(BOOKMARKS.home!), { ground } = islandBlocks();
    for (const [env, where] of [[stale, ground], [missing, ground], [undefined, ground], [weather(20), undefined], [weather(0), ground]] as const) {
      rain.update(1, Infinity, rig, weather(20), ground, NOON);
      expect(rain.rain.mesh.count).toBeGreaterThan(0);
      rain.update(1, Infinity, rig, env, where, NOON);
      expect([rain.rain.mesh.count, rain.snow.mesh.count, rain.amount]).toEqual([0, 0, 0]);
    }
  });

  it("is the same at the same time, however the viewer came to it", () => {
    const { ground } = islandBlocks();
    for (const [kind, celsius] of [["rain", 12], ["snow", -4]] as const) {
      const env = weather(9, celsius), rig = looking(BOOKMARKS.home!), rain = new Rain();
      for (const [view, seconds] of [["island", 40], ["cottage", 70], ["home", 400], ["home", 99]] as const) rain.update(seconds, FRAME, looking(BOOKMARKS[view]!), env, ground, NOON);
      const picture = () => rain[kind].mesh.instanceMatrix.array.slice(0, rain[kind].mesh.count * 16);
      rain.update(100, FRAME, rig, env, ground, NOON);
      const first = picture();
      expect(first).toEqual(shown(BOOKMARKS.home!, env, 100)[kind].mesh.instanceMatrix.array.slice(0, first.length));
      rain.update(100, FRAME, rig, env, ground, NOON);
      expect(picture()).toEqual(first);
      rain.update(100.05, FRAME, rig, env, ground, NOON);
      expect(picture()).not.toEqual(first);
    }
  });

  it("goes from one weather to the next in about two seconds, and at once after a jump", () => {
    const { ground } = islandBlocks(), rig = looking(BOOKMARKS.home!), rain = new Rain();
    const play = (env: Environment, seconds: number) => {
      const counts: [number, number][] = [];
      for (let t = 0; t < seconds; t += FRAME) {
        rain.update(100 + t, FRAME, rig, env, ground, NOON);
        counts.push([rain.rain.mesh.count, rain.snow.mesh.count]);
      }
      return counts;
    };
    play(weather(0), 0.1);
    const full = shown(BOOKMARKS.home!, weather(20)).rain.mesh.count;
    const starts = play(weather(20), 3);
    expect(starts[6]![0]).toBeGreaterThan(0);
    expect(starts[6]![0]).toBeLessThan(full * 0.4);
    expect(starts[60]![0]).toBeGreaterThan(full * 0.6);
    expect(rain.amount).toBe(amountOf(20));
    const turns = play(weather(20, -2), 3);
    expect(Math.min(...turns[20]!)).toBeGreaterThan(200);
    expect(turns.at(-1)![0]).toBe(0);
    rain.update(200, Infinity, rig, weather(0), ground, NOON);
    expect(rain.amount).toBe(0);
  });

  it("does not show what an open house keeps off, and shows all else as before", () => {
    const { ground } = islandBlocks(), rig = looking(BOOKMARKS.cottage!), [x0, , z0] = BOOKMARKS.cottage!.target;
    const over = (x: number, z: number) => Math.abs(x - x0) < 2.5 && Math.abs(z - z0) < 2.5;
    for (const [kind, celsius] of [["rain", 12], ["snow", -4]] as const) {
      const rain = new Rain(), all = pieces(shown(BOOKMARKS.cottage!, weather(20, celsius))[kind].mesh);
      const asked: number[] = [];
      rain.update(100, FRAME, rig, weather(20, celsius), ground, NOON, { covers: () => false, hides: (x, y, z) => (asked.push(y), over(x, z)) });
      const left = pieces(rain[kind].mesh);
      expect(asked.length).toBeGreaterThan(left.length / 3);
      expect(left.some((d) => over(d.x, d.z)), kind).toBe(false);
      expect(left).toEqual(all.filter((d) => !over(d.x, d.z)));
      // With nothing that lands anywhere, nothing falls.
      rain.update(100, FRAME, rig, weather(20, celsius), ground, NOON, { covers: () => true, hides: () => false });
      expect(rain[kind].mesh.count).toBe(0);
    }
  });

  it("takes two draw calls at most, and has room for the hardest weather", () => {
    const rain = new Rain();
    expect(rain.group.children).toEqual([rain.rain.mesh, rain.snow.mesh]);
    for (const [kind, celsius] of [["rain", 12], ["snow", -4]] as const) {
      for (const height of [2.2, 4, 8, 16, 32, 33, 64, 256, 512]) {
        const { mesh } = shown({ ...BOOKMARKS.map!, height, target: [400, 0, 400] }, weather(40, celsius))[kind];
        expect(mesh.count, `${kind} at ${height} m`).toBeLessThan(mesh.instanceMatrix.count - 3);
      }
    }
  });
});
