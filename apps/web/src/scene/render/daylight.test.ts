import { Color, SRGBColorSpace } from "three";
import { describe, expect, it } from "vitest";
import { clearDaylight, CLOUD_DEPTH, lightingFor, type LightingState, shadeRatios, sunDirection } from "./daylight.ts";
import { createWater } from "./water.ts";
import { body, fixture, floor } from "../blocks/test-fixture.ts";

describe("daylight", () => {
  it("matches the voxel-look study's noon contrast", () => {
    const r = shadeRatios(lightingFor(0.5, 1));
    expect(r.shadowTop).toBeGreaterThanOrEqual(0.25);
    expect(r.shadowTop).toBeLessThanOrEqual(0.31);
    expect(r.shadeSide).toBeGreaterThanOrEqual(0.18);
    expect(r.shadeSide).toBeLessThanOrEqual(0.23);
  });

  it("counts ambient light in the shade", () => {
    const l = lightingFor(0.5, 1);
    expect(shadeRatios({ ...l, ambientIntensity: 0 }).shadowTop).toBeLessThan(shadeRatios(l).shadowTop);
  });

  it("lets the sun's height alone set a clear day's light", () => {
    // The kernel's clear daylight falls with the sun. That is already in the keys.
    for (const tod of [0.27, 0.3, 0.4, 0.5, 0.7, 0.735]) {
      const low = lightingFor(tod, sunDirection(tod)[1]);
      expect(low.keyIntensity).toBeCloseTo(lightingFor(tod, 1).keyIntensity, 9);
      expect(low.ambientIntensity).toBeCloseTo(lightingFor(tod, 1).ambientIntensity, 9);
    }
    // A winter noon, or a sensor in the shade, still dims the day.
    expect(lightingFor(0.5, 0.35).keyIntensity).toBeLessThan(0.8 * lightingFor(0.5, 1).keyIntensity);
  });

  it("leaves what a cloud takes from the sun to its shadow", () => {
    for (const tod of [0.3, 0.5, 0.72]) for (const cloud of [0.2, 0.6, 1]) {
      const clear = Math.max(0, sunDirection(tod)[1]);
      const l = lightingFor(tod, clearDaylight(clear * (1 - CLOUD_DEPTH * cloud), cloud), cloud);
      expect(l.keyIntensity, `${tod} at ${cloud}`).toBeCloseTo(lightingFor(tod, clear).keyIntensity, 9);
    }
  });

  it("takes the clouds out of the world's daylight by the kernel's law", () => {
    for (const cloud of [0, 0.35, 1]) expect(clearDaylight(0.6 * (1 - CLOUD_DEPTH * cloud), cloud)).toBeCloseTo(0.6, 9);
    expect(clearDaylight(1, 1)).toBe(1);
    expect(clearDaylight(-1, 0)).toBe(0);
  });

  it("greys a covered sky and leaves a fair one blue", () => {
    const spread = (c: readonly number[]) => Math.max(...c) - Math.min(...c);
    const clear = lightingFor(0.5, 1), fair = lightingFor(0.5, 1, 0.4), grey = lightingFor(0.5, 1, 1);
    expect(fair.skyZenith).toEqual(clear.skyZenith);
    expect(spread(grey.skyZenith)).toBeLessThan(0.4 * spread(clear.skyZenith));
    expect(grey.fog).toEqual(grey.skyHorizon);
  });

  it("never jumps, not even when the light changes from the sun to the moon", () => {
    const parts = (l: LightingState) => [
      ...l.keyDir.map((v) => v * l.keyIntensity), ...l.keyColor.map((v) => v * l.keyIntensity),
      ...l.hemiSky.map((v) => v * l.hemiIntensity), ...l.hemiGround.map((v) => v * l.hemiIntensity), ...l.ambientColor.map((v) => v * l.ambientIntensity),
      ...l.skyZenith, ...l.skyHorizon, ...l.waterLight, ...l.cloudLit, ...l.cloudShade, l.night, l.exposure,
    ];
    const steps = 20_000; // 4.3 seconds of the world's day
    for (const cloud of [0, 0.7]) {
      const worst = { jump: 0, part: -1, tod: 0 };
      let last = parts(lightingFor(0, 0, cloud));
      for (let i = 1; i <= steps; i++) {
        const tod = i / steps;
        const now = parts(lightingFor(tod % 1, Math.max(0, sunDirection(tod)[1]), cloud));
        for (let k = 0; k < now.length; k++) {
          const jump = Math.abs(now[k]! - last[k]!);
          if (jump > worst.jump) Object.assign(worst, { jump, part: k, tod });
        }
        last = now;
      }
      expect(worst.jump, JSON.stringify(worst)).toBeLessThan(0.012);
    }
  });

  it("keeps a low sun's light on level ground, and its disc where it is", () => {
    const l = lightingFor(0.735, 1);
    expect(l.sunDir[1]).toBeLessThan(0.1);
    expect(l.keyDir[1]).toBeGreaterThan(0.2);
    const noon = lightingFor(0.5, 1);
    noon.keyDir.forEach((v, i) => expect(v).toBeCloseTo(noon.sunDir[i]!, 9));
  });

  it("lights water with the same ambient as the ground", () => {
    const rig = createWater();
    const f = fixture((set) => {
      floor(set);
      set(5, 3, 5, "water");
    }, [body("p1", { x: 5, y: 3, z: 5 }, -300)]);
    rig.apply(f.ground);
    const l = lightingFor(0.5, 1);
    rig.update(l);
    const light = rig.material.uniforms.uLight!.value as Color;
    const ambient = new Color().setRGB(...l.ambientColor, SRGBColorSpace);
    // The study's water at noon: the ambient's red and green, by the height of the light.
    const want = Math.hypot(ambient.r, ambient.g) * (l.keyDir[1] * 0.5 + 0.5);
    for (const v of light.toArray()) expect(v).toBeCloseTo(want, 6);
    expect(rig.group.children).toHaveLength(1);
    rig.dispose();
  });
});
