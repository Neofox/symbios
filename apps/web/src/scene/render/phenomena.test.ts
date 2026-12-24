import { type Environment, type Phenomenon, PhenomenonValues } from "@symbios/contracts";
import { EnvironmentFixtures } from "@symbios/contracts/fixtures";
import type { BufferGeometry, Mesh, ShaderMaterial } from "three";
import { afterEach, describe, expect, it } from "vitest";
import { islandBlocks } from "../fixtures/island-export.ts";
import { airUniforms, BOWS, mistFloor } from "./air.ts";
import { auroraUniforms } from "./aurora.ts";
import { BOOKMARKS, CameraRig } from "./camera.ts";
import { lightingFor } from "./daylight.ts";
import { Phenomena, stormUniforms } from "./phenomena.ts";
import { strikeAt } from "./sky-events.ts";
import { boltPath } from "./sky-sparks.ts";

const sky = (...phenomena: Phenomenon[]): Environment => ({ ...EnvironmentFixtures["regional-weather"]!, ...(phenomena.length ? { phenomena } : {}) });
const NOON = lightingFor(0.5, 0.8, 0.9), MORNING = lightingFor(0.32, 0.4), NIGHT = lightingFor(0, 0);
const PICTURE = { width: 1600, height: 900 };
const { ground } = islandBlocks();

function looking(name: string): CameraRig {
  const rig = new CameraRig();
  rig.go(BOOKMARKS[name]!, true);
  rig.update(0);
  return rig;
}

const made: Phenomena[] = [];
function scene(calm = false) {
  const p = new Phenomena(() => calm);
  made.push(p);
  return p;
}
afterEach(() => {
  for (const p of made.splice(0)) p.dispose();
});

/** Shows a moment that was sought. */
const at = (p: Phenomena, simMillis: number, env: Environment, light = NOON, view = "home") =>
  p.update({ simMillis, seconds: 0.016, jumped: true, env }, light, looking(view), ground, PICTURE);
/** What the shaders are told, and which meshes are drawn. */
const drawn = (p: Phenomena) => ({
  mist: airUniforms.uMist.value, bow: airUniforms.uBow.value, lights: auroraUniforms.uLights.value, storm: stormUniforms.uStorm.value, flash: stormUniforms.uFlash.value.w,
  meshes: p.group.children.filter((m) => m.visible).map((m) => m.name),
});
const NOTHING = { mist: 0, bow: 0, lights: 0, storm: 0, flash: 0, meshes: [] };

/** A moment in the middle of the first flash of a kind after `from`. */
function flash(bolt: boolean, from = 5_000_000): number {
  for (let t = from; ; t += 100) {
    const s = strikeAt(t);
    if (s?.bolt === bolt) return s.at + 130;
  }
}

describe("phenomena", () => {
  it("draws nothing, makes nothing and leaves the light alone without any", () => {
    const p = scene();
    for (const env of [sky(), { ...sky(), phenomena: undefined } as unknown as Environment]) {
      for (let t = 0; t < 200; t++) expect(p.update({ simMillis: 1000 * t, seconds: 0.016, jumped: false, env }, NOON, looking("home"), ground, PICTURE)).toBe(NOON);
      expect(drawn(p)).toEqual(NOTHING);
    }
    expect(p.any).toBe(false);
    expect(p.group.children).toHaveLength(0);
    expect(airUniforms.uMistFloor.value).toBeNull();
    expect(auroraUniforms.uLightsMap.value).toBeNull();
  });

  it("draws what the list has, and only that", () => {
    const night = 4_005_900, storm = flash(true);
    const moments: Record<Phenomenon, [number, typeof NOON]> = { thunder: [storm, NOON], fog: [0, MORNING], rainbow: [0, MORNING], shooting_stars: [night, NIGHT], northern_lights: [night, NIGHT] };
    const tells: Record<Phenomenon, (d: ReturnType<typeof drawn>) => boolean> = {
      thunder: (d) => d.storm > 0, fog: (d) => d.mist > 0, rainbow: (d) => d.bow > 0, shooting_stars: (d) => d.meshes.includes("falling stars"), northern_lights: (d) => d.lights > 0,
    };
    for (const wanted of PhenomenonValues) {
      const p = scene();
      at(p, moments[wanted][0], sky(wanted), moments[wanted][1]);
      const d = drawn(p);
      for (const other of PhenomenonValues) expect(tells[other](d), `${other} with ${wanted}`).toBe(other === wanted);
      p.dispose();
    }
    // Several at once.
    const p = scene();
    at(p, night, sky("shooting_stars", "northern_lights"), NIGHT);
    expect(tells.shooting_stars(drawn(p)) && tells.northern_lights(drawn(p))).toBe(true);
  });

  it("comes and goes within some seconds, at once after a jump, and is given back when it is gone", () => {
    const p = scene();
    at(p, 0, sky(), MORNING);
    let t = 0;
    const play = (env: Environment, seconds: number) => {
      const seen: number[] = [];
      for (const end = t + seconds * 1000; t < end;) seen.push((p.update({ simMillis: (t += 20), seconds: 0.02, jumped: false, env }, MORNING, looking("home"), ground, PICTURE), airUniforms.uMist.value));
      return seen;
    };
    const comes = play(sky("fog"), 12);
    expect(comes[0]).toBeLessThan(0.002);
    comes.forEach((v, i) => expect(v).toBeGreaterThanOrEqual(comes[i - 1] ?? 0));
    expect(comes[100]).toBeLessThan(comes.at(-1)! / 2);
    expect(p.shown.fog).toBe(1);
    expect(airUniforms.uMistFloor.value).not.toBeNull();
    const goes = play(sky(), 12);
    expect(goes[100]).toBeGreaterThan(goes[0]! / 2);
    expect(goes.at(-1)).toBe(0);
    expect(airUniforms.uMistFloor.value).toBeNull();
    at(p, t, sky("fog"), MORNING);
    expect(p.shown.fog).toBe(1);
  });

  it("is the same for whoever watched and whoever came late, and stands still in a pause", () => {
    const when = flash(true), look = (p: Phenomena) => {
      const bolt = p.group.children[0] as Mesh<BufferGeometry, ShaderMaterial>;
      return { ...drawn(p), way: stormUniforms.uFlash.value.toArray(), bright: bolt.material.uniforms.uBright!.value, places: [...bolt.geometry.getAttribute("position").array] };
    };
    const watched = scene();
    at(watched, when - 3000, sky("thunder"));
    for (let t = when - 2980; t <= when; t += 20) watched.update({ simMillis: t, seconds: 0.02, jumped: false, env: sky("thunder") }, NOON, looking("home"), ground, PICTURE);
    const a = look(watched);
    const late = scene();
    at(late, when, sky("thunder"));
    const b = look(late);
    expect(a.meshes).toEqual(["lightning"]);
    expect(a.places).toEqual(b.places);
    a.way.forEach((v, i) => expect(v).toBeCloseTo(b.way[i]!, 5));
    for (let k = 0; k < 50; k++) late.update({ simMillis: when, seconds: 0, jumped: false, env: sky("thunder") }, NOON, looking("home"), ground, PICTURE);
    expect(look(late)).toEqual(b);
  });
});

describe("a flash", () => {
  it("lights the ground for a moment, and less at night", () => {
    const p = scene(), when = flash(true);
    const rises = (light: typeof NOON) => {
      const before = at(p, when - 400, sky("thunder"), light).hemiIntensity;
      for (let k = 0; k < 400; k++) p.update({ simMillis: when - 400, seconds: 0.02, jumped: false, env: sky("thunder") }, light, looking("home"), ground, PICTURE);
      return at(p, when, sky("thunder"), light).hemiIntensity - before;
    };
    const day = rises(NOON);
    for (let k = 0; k < 400; k++) p.update({ simMillis: when - 400, seconds: 0.02, jumped: false, env: sky("thunder") }, NOON, looking("home"), ground, PICTURE);
    expect(day).toBeGreaterThan(0.3);
    expect(rises(NIGHT)).toBeLessThan(day);
  });

  it("is never followed by another one within four seconds of watching, however fast the world plays or somebody seeks", () => {
    for (const rate of [1, 1.5, 2, 10, 600, 7200]) {
      const p = scene(), began: number[] = [];
      let was = 0, seconds = 0;
      at(p, 0, sky("thunder"));
      for (let k = 1; k < 60 * 240; k++) {
        seconds += 1 / 60;
        // Now and then somebody seeks too.
        p.update({ simMillis: seconds * rate * 1000 + (k % 97 === 0 ? 1 : 0), seconds: 1 / 60, jumped: k % 97 === 0, env: sky("thunder") }, NOON, looking("home"), ground, PICTURE);
        const now = stormUniforms.uFlash.value.w;
        if (now > 0.05 && was <= 0.05) began.push(seconds);
        was = now;
      }
      if (rate === 1) expect(began.length).toBeGreaterThan(8);
      began.slice(1).forEach((s, i) => expect(s - began[i]!, `at ${rate}x`).toBeGreaterThanOrEqual(3.9));
      p.dispose();
    }
  });

  it("is only a slow glow in the clouds for somebody who asked for less motion", () => {
    const p = scene(true), when = flash(true) - 130;
    let brightest = 0;
    for (let age = 0; age < 1500; age += 20) {
      const lit = at(p, when + age, sky("thunder"));
      brightest = Math.max(brightest, stormUniforms.uFlash.value.w);
      expect(drawn(p).meshes).toEqual([]);
      expect(lit.hemiIntensity).toBeLessThan(NOON.hemiIntensity);
    }
    expect(brightest).toBeGreaterThan(0.2);
    expect(brightest).toBeLessThanOrEqual(0.3);
  });

  it("sends its thunder after it, also when the rain stops meanwhile, and none after a jump", () => {
    const when = flash(false), s = strikeAt(when)!, p = scene();
    at(p, when - 500, sky("thunder"));
    let heard = 0;
    for (let t = when - 480; t < s.heard + 1000; t += 20) {
      p.update({ simMillis: t, seconds: 0.02, jumped: false, env: t < when + 200 ? sky("thunder") : sky() }, NOON, looking("home"), ground, PICTURE);
      if (p.rolls.length) {
        expect(p.rolls.map((r) => r.key)).toEqual([s.key]);
        expect(Math.abs(t - s.heard)).toBeLessThanOrEqual(20);
        heard++;
      }
    }
    expect(heard).toBe(1);
    at(p, s.heard - 1, sky("thunder"));
    at(p, s.heard + 1, sky("thunder"));
    expect(p.rolls).toHaveLength(0);
    // Nor does somebody hear it who goes back to a fair day before the storm.
    at(p, s.heard - 40, sky());
    for (let t = s.heard - 20; t < s.heard + 100; t += 20) {
      p.update({ simMillis: t, seconds: 0.02, jumped: false, env: sky() }, NOON, looking("home"), ground, PICTURE);
      expect(p.rolls).toHaveLength(0);
    }
  });

  it("draws the same strike as the same bolt, from the clouds to the sea where it strikes", () => {
    const s = strikeAt(flash(true))!, a = boltPath(s, 0);
    expect(a).toEqual(boltPath(s, 0));
    expect(a.trunk.at(-1)).toEqual([expect.closeTo(s.x, 6), 0, expect.closeTo(s.z, 6)]);
    a.trunk.slice(1).forEach(([, y], i) => expect(y).toBeLessThan(a.trunk[i]![1]));
    expect(a.trunk[0]![1]).toBeGreaterThan(150);
    for (const branch of a.branches) expect(a.trunk).toContainEqual(branch[0]);
  });
});

describe("the map view", () => {
  it("has mist, and neither a bow, a bolt nor stars", () => {
    const p = scene();
    at(p, flash(true), sky("thunder", "rainbow", "fog"), MORNING, "map");
    expect(drawn(p)).toMatchObject({ bow: 0, meshes: [] });
    expect(airUniforms.uMist.value).toBeGreaterThan(0);
    at(p, 4_005_900, sky("shooting_stars"), NIGHT, "map");
    expect(drawn(p).meshes).toEqual([]);
  });
});

describe("a rainbow", () => {
  it("has red outside, 42 degrees from the point opposite the sun, and a second one around it the other way", () => {
    expect(BOWS.inner[1]).toBeGreaterThan(BOWS.inner[0]);
    expect((BOWS.inner[0] + BOWS.inner[1]) / 2).toBeCloseTo(41.5, 0);
    expect(BOWS.outer[1]).toBeLessThan(BOWS.outer[0]);
    expect((BOWS.outer[0] + BOWS.outer[1]) / 2).toBeCloseTo(52, 0);
  });

  it("stands opposite the sun, and is looked for there", () => {
    const p = scene();
    for (const hour of [0.33, 0.36, 0.62, 0.68]) {
      const light = lightingFor(hour, 0.6);
      at(p, 0, sky("rainbow"), light);
      expect(airUniforms.uAirSun.value.toArray()).toEqual([...light.sunDir]);
      const to = p.toward!, [x, , z] = light.sunDir, away = Math.acos((Math.sin(to) * -x + -Math.cos(to) * -z) / Math.hypot(x, z));
      expect(away).toBeLessThan(0.56);
    }
  });
});

describe("mist", () => {
  it("lies on low ground and water, and hardly on the hills", () => {
    const { top, amount } = mistFloor(ground), n = Math.sqrt(top.length), { origin, size, blockMeters } = ground.store.volume;
    const over = (x: number, z: number) => {
      const i = Math.floor(((x - origin.x) / (size.x * blockMeters)) * n) + n * Math.floor(((z - origin.z) / (size.z * blockMeters)) * n);
      const hit = ground.exterior(x, z), water = hit && ground.waterAtCell({ ...hit.block, y: hit.block.y + 1 });
      return { deep: top[i]! - Math.max(hit?.topY ?? 0, water ? water.levelMm / 1000 : 0), amount: amount[i]! };
    };
    const [, , lake] = [0, 0, over(50, -42)], sea = over(-125, 120);
    // The highest ground of the island.
    let hill = { x: 0, z: 0, y: -Infinity };
    for (let z = -100; z < 100; z += 2) for (let x = -100; x < 100; x += 2) {
      const y = ground.exterior(x, z)?.topY ?? -Infinity;
      if (y > hill.y) hill = { x, z, y };
    }
    for (const wet of [lake, sea]) {
      expect(wet.deep).toBeGreaterThan(1);
      expect(wet.amount).toBeGreaterThan(0.8);
    }
    expect(over(hill.x, hill.z).amount).toBeLessThan(lake.amount / 2);
  });

  it("never hides more than half of what the camera looks at from close by", () => {
    const p = scene();
    for (const view of ["creature", "bank", "garden", "pond"]) {
      at(p, 0, sky("fog"), MORNING, view);
      const rig = looking(view), through = Math.min(rig.distance, 3.5 / Math.sin(Math.max(0.18, rig.cur.pitch)));
      expect(1 - Math.exp(-airUniforms.uMist.value * through), view).toBeLessThan(0.5);
      expect(airUniforms.uMist.value).toBeGreaterThan(0.01);
    }
  });
});
