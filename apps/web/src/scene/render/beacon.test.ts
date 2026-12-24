import { type Mesh, ShaderLib, type ShaderMaterial, Vector3, type WebGLProgramParametersWithUniforms, type WebGLRenderer } from "three";
import { expect, it } from "vitest";
import { BeaconLight, beaconUniforms, bearingAt, burning, TURN_MILLIS } from "./beacon.ts";
import { sunDirection } from "./daylight.ts";
import { voxelMaterial } from "./materials.ts";

const at = new Vector3(91.5, 15.6, 60.5);
const night = { simMillis: 0, seconds: 1 / 60, jumped: false, sunElevation: -0.6, rain: 0, height: 900 };
const lit = () => beaconUniforms.uBeaconLight.value.x;

it("burns from dusk to dawn, softer in rain, and never by day", () => {
  const hours = Array.from({ length: 24 }, (_, h) => burning(sunDirection(h / 24)[1], 0));
  expect(hours.slice(0, 5).every((b) => b === 1)).toBe(true);
  expect(hours.slice(8, 17).every((b) => b === 0)).toBe(true);
  expect(hours[22]).toBe(1);
  let last = 1;
  for (let e = -0.3; e < 0.3; e += 0.01) {
    expect(burning(e, 0)).toBeLessThanOrEqual(last);
    last = burning(e, 0);
  }
  expect(burning(-0.6, 1)).toBeLessThan(0.5);
  expect(burning(-0.6, 1)).toBeGreaterThan(0.3);
});

it("turns once in twelve seconds of the world, and stands still with it", () => {
  expect(bearingAt(TURN_MILLIS * 7000)).toBeCloseTo(0, 6);
  expect(bearingAt(TURN_MILLIS * 7000 + TURN_MILLIS / 4)).toBeCloseTo(Math.PI / 2, 6);
  const light = new BeaconLight();
  for (let t = 0; t <= 3000; t += 1000 / 60) light.update({ at }, { ...night, simMillis: t });
  expect(light.bearing).toBeCloseTo(Math.PI / 2, 1);
  const was = light.bearing;
  light.update({ at }, { ...night, simMillis: 3000, seconds: 0 });
  expect(light.bearing).toBeCloseTo(was, 6);
});

it("does not show the steps in which the world's time comes, and goes with it after a jump", () => {
  const light = new BeaconLight(), step = (Math.PI * 2 * 1000) / TURN_MILLIS / 60;
  light.update({ at }, night);
  for (let i = 1; i < 600; i++) {
    const was = light.bearing;
    light.update({ at }, { ...night, simMillis: Math.floor((i * 1000) / 60 / 100) * 100 });
    const moved = (light.bearing - was + Math.PI * 2) % (Math.PI * 2);
    expect(moved).toBeGreaterThan(0.8 * step);
    expect(moved).toBeLessThan(1.2 * step);
  }
  light.update({ at }, { ...night, simMillis: 500_000, jumped: true });
  expect(light.bearing).toBeCloseTo(bearingAt(500_000), 6);
});

it("comes on slowly in the night in which the tower is finished, and is out without one", () => {
  const light = new BeaconLight();
  light.update(undefined, night);
  expect([light.group.visible, lit()]).toEqual([false, 0]);
  light.update({ at }, night);
  expect(light.level).toBeLessThan(0.05);
  for (let i = 0; i < 120; i++) light.update({ at }, night);
  expect(light.level).toBe(1);
  expect(light.group.visible).toBe(true);
  expect(lit()).toBeGreaterThan(1);
  const [x, z, dx, dz] = beaconUniforms.uBeacon.value.toArray();
  expect([x, z]).toEqual([91.5, 60.5]);
  expect(Math.hypot(dx!, dz!)).toBeCloseTo(1, 6);
  // At noon nothing of it is drawn, and no pixel does more than ask.
  light.update({ at }, { ...night, sunElevation: 0.8, jumped: true });
  expect([light.group.visible, lit()]).toEqual([false, 0]);
  // A page that is opened at night finds it burning.
  const later = new BeaconLight();
  later.update({ at }, night);
  expect(later.level).toBe(1);
  later.dispose();
  expect(lit()).toBe(0);
});

it("keeps its beams still for somebody who asks for less motion", () => {
  const light = new BeaconLight(false);
  light.update({ at }, night);
  const was = light.bearing;
  for (let t = 0; t < 5000; t += 50) light.update({ at }, { ...night, simMillis: t });
  expect(light.bearing).toBe(was);
  light.dispose();
});

it("lights the ground through the moon's shadows, so that no cave and no room gets any of it", () => {
  const shader = { uniforms: {}, vertexShader: ShaderLib.standard.vertexShader, fragmentShader: ShaderLib.standard.fragmentShader } as unknown as WebGLProgramParametersWithUniforms;
  voxelMaterial({ fx: false }).onBeforeCompile(shader, undefined as unknown as WebGLRenderer);
  expect(shader.uniforms.uBeaconLight).toBe(beaconUniforms.uBeaconLight);
  // It is a part of the directional light's colour, which three takes the shadow from after that.
  const { fragmentShader: f } = shader, adds = f.indexOf("light.color += beaconOn(vCloudAt)");
  expect(adds).toBeGreaterThan(f.indexOf("void getDirectionalLightInfo"));
  expect(adds).toBeLessThan(f.indexOf("light.visible = true", adds));
  expect(f.indexOf("vec3 beaconOn(")).toBeLessThan(adds);
});

it("draws two meshes, before no depth of their own", () => {
  const { group } = new BeaconLight();
  const drawn = group.children as Mesh[];
  expect(drawn).toHaveLength(2);
  for (const m of drawn) expect([(m.material as ShaderMaterial).depthWrite, (m.material as ShaderMaterial).depthTest, m.castShadow]).toEqual([false, true, false]);
});

it("keeps the tower’s shadow samples fixed across neighbouring pixels without changing other voxels", () => {
  const tower = voxelMaterial({ fx: true, steadyShadow: true });
  expect(tower.customProgramCacheKey()).not.toBe(voxelMaterial({ fx: true }).customProgramCacheKey());
  const shader = { uniforms: {}, vertexShader: ShaderLib.standard.vertexShader, fragmentShader: ShaderLib.standard.fragmentShader } as unknown as WebGLProgramParametersWithUniforms;
  tower.onBeforeCompile(shader, undefined as unknown as WebGLRenderer);
  expect(shader.fragmentShader).toContain("float theta = float( sampleIndex ) * goldenAngle;");
  expect(shader.fragmentShader).not.toContain("goldenAngle + phi");
  expect(shader.uniforms.uBeaconLight).toBe(beaconUniforms.uBeaconLight);
});
