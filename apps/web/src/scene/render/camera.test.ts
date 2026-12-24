import { Vector3 } from "three";
import { expect, it } from "vitest";
import { CameraRig } from "./camera.ts";

it.each([true, false])("draws its target away from the middle, where no card hides it (perspective %s)", (perspective) => {
  const rig = new CameraRig();
  rig.setAspect(1.6);
  rig.go({ target: [3, 1, 2], yaw: 0.4, pitch: 0.5, height: 5, perspective }, true);
  const drawn = () => {
    for (let i = 0; i < 20; i++) rig.update(1);
    rig.active.updateMatrixWorld();
    const { x, y } = new Vector3(3, 1, 2).project(rig.active);
    return [x, y];
  };
  for (const v of drawn()) expect(v).toBeCloseTo(0, 6);
  rig.offset = { x: -0.1, y: 0.2 };
  const [x, y] = drawn();
  expect(x).toBeCloseTo(-0.2, 6);
  expect(y).toBeCloseTo(-0.4, 6);
});

it("raises its eyes to the sky without going under its target, and looks down again", () => {
  const rig = new CameraRig();
  rig.setAspect(1.6);
  rig.go({ target: [3, 1, 2], yaw: 0.4, pitch: 0.5, height: 12, perspective: true }, true);
  const settle = () => {
    for (let i = 0; i < 40; i++) rig.update(1);
    const way = rig.persp.getWorldDirection(new Vector3());
    return { up: way.y, azimuth: Math.atan2(way.x, -way.z), over: rig.persp.position.y - 1, fov: rig.persp.fov };
  };
  const before = settle();
  rig.lookUp(Math.PI / 2);
  const raised = settle();
  expect(before.up).toBeLessThan(-0.4);
  expect(raised.up).toBeGreaterThan(0.05);
  expect(raised.azimuth).toBeCloseTo(Math.PI / 2, 3);
  expect(raised.over).toBeGreaterThan(1);
  expect(raised.fov).toBeGreaterThan(before.fov);
  // The target stays in the picture, low down.
  const { y } = new Vector3(3, 1, 2).project(rig.persp);
  expect(y).toBeGreaterThan(-1);
  expect(y).toBeLessThan(-0.4);
  rig.lookUp();
  expect(settle()).toMatchObject({ up: expect.closeTo(before.up, 3), fov: before.fov });
});

it("turns the short way to a part of the sky", () => {
  const rig = new CameraRig();
  for (const yaw of [-9, 0.62, 7]) {
    rig.go({ ...rig.goal, yaw, pitch: 0.5 }, true);
    rig.lookUp(2.4);
    expect(Math.abs(rig.goal.yaw - yaw)).toBeLessThanOrEqual(Math.PI + 1e-9);
    expect(Math.cos(rig.goal.yaw + 2.4)).toBeCloseTo(1, 9);
  }
});
