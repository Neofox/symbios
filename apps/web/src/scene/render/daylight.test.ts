import { Color, SRGBColorSpace } from "three";
import { describe, expect, it } from "vitest";
import { lightingFor, shadeRatios } from "./daylight.ts";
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

  it("lights water with the same ambient as the ground", () => {
    const rig = createWater();
    const f = fixture((set) => {
      floor(set);
      set(5, 3, 5, "water");
    }, [body("p1", { x: 5, y: 3, z: 5 }, -250)]);
    rig.apply(f.ground);
    const l = lightingFor(0.5, 1);
    rig.update(l);
    const u = rig.material.uniforms;
    expect((u.uAmbient!.value as import("three").Color).getHex()).not.toBe(0);
    expect((u.uAmbient!.value as import("three").Color).getHex()).toBe(new Color().setRGB(...l.ambientColor, SRGBColorSpace).getHex());
    expect(rig.group.children).toHaveLength(1);
    rig.dispose();
  });
});
