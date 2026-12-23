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
