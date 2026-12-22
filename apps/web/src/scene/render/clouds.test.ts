import type { Environment } from "@symbios/contracts";
import { MathUtils, ShaderLib, type WebGLProgramParametersWithUniforms, type WebGLRenderer } from "three";
import { describe, expect, it } from "vitest";
import { CLOUD_EDGE, CLOUD_MAP, CLOUD_SPEEDS, CLOUD_TILE, cloudDrift, cloudMix, cloudPattern, Clouds, cloudThreshold, cloudUniforms } from "./clouds.ts";
import { seaFloorUniforms, voxelMaterial } from "./materials.ts";
import { patchOnce } from "./shader-patch.ts";

const weather = (cloud: number, wind: number): Environment => ({
  timeOfDay: 0.5,
  daylight: 1,
  variables: [
    { variable: "cloud_cover", value: cloud, unit: "relative", source: "simulated", freshness: "fresh", updatedTick: 1 },
    { variable: "wind_speed", value: wind, unit: "meters_per_second", source: "simulated", freshness: "fresh", updatedTick: 1 },
  ],
});
const shown = () => ({
  drift: cloudUniforms.uCloudDrift.value.map((v) => v.toArray()),
  mix: cloudUniforms.uCloudMix.value.toArray(),
  cover: cloudUniforms.uCloudCover.value,
  blur: cloudUniforms.uCloudBlur.value,
  banks: cloudUniforms.uCloudBanks.value.toArray(),
});

describe("cloud pattern", () => {
  const map = cloudPattern();

  it("shades the share of the ground that the cover names, in every noise", () => {
    for (let layer = 0; layer < CLOUD_SPEEDS.length; layer++) {
      for (const cover of [0, 0.1, 0.25, 0.5, 0.75, 0.9, 1]) {
        const edge = cloudThreshold(cover);
        let sum = 0;
        for (let i = layer; i < map.length; i += 4) sum += MathUtils.smoothstep(map[i]! / 255, edge - CLOUD_EDGE, edge + CLOUD_EDGE);
        const share = sum / (CLOUD_MAP * CLOUD_MAP);
        expect(Math.abs(share - cover), `noise ${layer} at ${cover}: ${share.toFixed(3)}`).toBeLessThan(0.025);
        if (cover === 0) expect(share).toBeLessThan(0.002);
        if (cover === 1) expect(share).toBeGreaterThan(0.998);
      }
    }
  });

  it("is soft everywhere, across the seams too", () => {
    const at = (x: number, y: number, layer: number) => map[4 * ((x % CLOUD_MAP) + CLOUD_MAP * (y % CLOUD_MAP)) + layer]!;
    let steepest = 0;
    for (let layer = 0; layer < 3; layer++)
      for (let y = 0; y < CLOUD_MAP; y++)
        for (let x = 0; x < CLOUD_MAP; x++) steepest = Math.max(steepest, Math.abs(at(x + 1, y, layer) - at(x, y, layer)), Math.abs(at(x, y + 1, layer) - at(x, y, layer)));
    // Ranks out of 255 between texels 3 m apart. A shadow's edge spans 2 × CLOUD_EDGE of them, 46: at
    // its sharpest it is still 4 m wide.
    expect(steepest).toBeLessThan((46 * 3) / 4);
  });
});

describe("clouds", () => {
  it("shows a moment the same, whether played to or sought", () => {
    const at = 9_000_000;
    const played = new Clouds();
    for (let t = at - 60_000; t <= at; t += 50) played.update(t, weather(t < at - 30_000 ? 0.9 : 0.4, t < at - 30_000 ? 8 : 3), 0.05, "live");
    const a = shown();
    new Clouds().update(at, weather(0.4, 3), 0.016, "live");
    const b = shown();
    expect(a.drift).toEqual(b.drift);
    expect(a.banks).toEqual(b.banks);
    expect(a.blur).toBe(b.blur);
    expect(a.cover).toBeCloseTo(b.cover, 5);
    a.mix.forEach((v, i) => expect(v).toBeCloseTo(b.mix[i]!, 5));
  });

  it("drifts at the noises' own speeds, wrapped, years into a world", () => {
    for (const start of [0, 3 * 60 * 86_400_000]) {
      const a = cloudDrift(start), b = cloudDrift(start + 1000);
      CLOUD_SPEEDS.forEach((speed, i) => {
        const turn = (d: number) => d - Math.round(d);
        const metres = Math.hypot(turn(b[i]!.x - a[i]!.x), turn(b[i]!.z - a[i]!.z)) * CLOUD_TILE;
        expect(metres).toBeCloseTo(speed, 1);
        for (const v of [a[i]!.x, a[i]!.z]) expect(v >= 0 && v < 1).toBe(true);
      });
    }
  });

  it("mixes the noises by the wind without a jump", () => {
    let last = cloudMix(0);
    for (let wind = 0; wind <= 26; wind += 0.05) {
      const mix = cloudMix(wind);
      expect(mix[0] + mix[1] + mix[2]).toBeCloseTo(1, 9);
      mix.forEach((v, i) => expect(Math.abs(v - last[i]!)).toBeLessThan(0.03));
      last = mix;
    }
    expect(cloudMix(0)).toEqual([1, 0, 0]);
    expect(cloudMix(26)).toEqual([0, 0, 1]);
  });

  it("takes a change of weather slowly, and all at once after a seek", () => {
    const c = new Clouds();
    c.update(1000, weather(0.2, 3), 0.016, "live");
    expect(c.cover).toBeCloseTo(0.2, 9);
    let last = c.cover;
    for (let i = 1; i <= 600; i++) {
      c.update(1000 + i * 16, weather(1, 3), 0.016, "live");
      expect(Math.abs(c.cover - last)).toBeLessThan(0.01);
      last = c.cover;
    }
    expect(c.cover).toBeGreaterThan(0.99);
    expect(c.update(500, weather(0.3, 3), 0.016, "live")).toBe(true);
    expect(c.cover).toBeCloseTo(0.3, 9);
  });

  it("fades the pattern when played too fast to follow, and brings it back at rest", () => {
    const c = new Clouds();
    let t = 0;
    const run = (rate: number, pace: "still" | "free", seconds: number) => {
      for (let i = 0; i < seconds * 60; i++) c.update((t += pace === "free" ? (rate * 1000) / 60 : 0), weather(0.4, 4), 1 / 60, pace);
      return shown().blur;
    };
    expect(run(1, "free", 2)).toBe(0);
    expect(run(1800, "free", 2)).toBe(1);
    expect(run(0, "still", 3)).toBeLessThan(0.01);
    // A seek of a paused lab is one jump of its time, not speed.
    c.update((t += 3_600_000), weather(0.4, 4), 1 / 60, "still");
    expect(shown().blur).toBeLessThan(0.01);
  });

  it("takes a gap in a live stream for a jump, not for speed", () => {
    const c = new Clouds();
    c.update(0, weather(0.2, 6), 1 / 60, "live");
    for (let i = 1; i <= 60; i++) expect(c.update(i * 16, weather(0.2, 6), 1 / 60, "live")).toBe(false);
    // The tab slept ten minutes, in which it clouded over.
    expect(c.update(600_000, weather(0.9, 6), 0.25, "live")).toBe(true);
    expect(c.cover).toBeCloseTo(0.9, 9);
    c.update(600_016, weather(0.9, 6), 1 / 60, "live");
    expect(shown().blur).toBe(0);
  });

  it("has no clouds where the world names none", () => {
    const c = new Clouds();
    c.update(0, { timeOfDay: 0.5, daylight: 1, variables: [] }, 0.016, "live");
    expect(c.cover).toBe(0);
    c.update(16, undefined, 0.016, "live");
    expect(c.cover).toBe(0);
  });
});

describe("shader patches", () => {
  const compiled = (fx: boolean, ground = false) => {
    const shader = { uniforms: {}, vertexShader: ShaderLib.standard.vertexShader, fragmentShader: ShaderLib.standard.fragmentShader } as WebGLProgramParametersWithUniforms;
    voxelMaterial({ fx, ground }).onBeforeCompile(shader, undefined as unknown as WebGLRenderer);
    return shader;
  };

  it("puts the clouds over the key light of every voxel material, and over nothing else", () => {
    for (const fx of [false, true]) {
      const s = compiled(fx);
      expect(s.fragmentShader.match(/cloudLight\(vCloudAt\)/g)).toHaveLength(1);
      expect(s.fragmentShader).toContain("directionalLight.color * cloudLight(vCloudAt)");
      expect(s.vertexShader).toContain("vCloudAt = (modelMatrix * cloudAt).xz");
      expect(s.uniforms.uCloudMap).toBe(cloudUniforms.uCloudMap);
    }
  });

  it("fades the ground's sea floor toward the edge of the world, and nothing else's", () => {
    const ground = compiled(false, true), other = compiled(false);
    expect(ground.fragmentShader).toMatch(/#include <opaque_fragment>\nif \(vHeight < uSeaLevel\)/);
    expect(ground.vertexShader).toContain("vHeight = (modelMatrix * cloudAt).y;");
    expect(ground.uniforms.uSeaFar).toBe(seaFloorUniforms.uSeaFar);
    expect(other.fragmentShader).not.toContain("uSeaLevel");
    expect(voxelMaterial({ fx: false, ground: true })).not.toBe(voxelMaterial({ fx: false }));
  });

  it("fails when three.js moves what a patch replaces", () => {
    expect(patchOnce("a b c", "b", "x")).toBe("a x c");
    expect(() => patchOnce("a b c", "d", "x")).toThrow(/exactly one/);
    expect(() => patchOnce("b b", "b", "x")).toThrow(/exactly one/);
  });
});
