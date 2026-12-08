import { describe, expect, it } from "vitest";
import { lightingFor, shadeRatios } from "./daylight.ts";
import { createWater } from "./water.ts";
import island from "../../../../../assets/source/terrain/island.terrain.ts";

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

  it("lights water with the same ambient as the ground", () => {
    const rig = createWater(island.build());
    const l = lightingFor(0.5, 1);
    rig.update(l);
    for (const mesh of [rig.sea, rig.inland, rig.falls]) {
      const u = (mesh.material as import("three").ShaderMaterial).uniforms;
      expect(u.uAmbientI!.value).toBe(l.ambientIntensity);
      expect((u.uAmbient!.value as import("three").Color).getHex()).not.toBe(0);
    }
  });
});
