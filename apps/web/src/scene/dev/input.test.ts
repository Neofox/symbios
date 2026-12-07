import { expect, it } from "vitest";
import { CameraRig } from "../render/camera.ts";
import { bindCameraInput } from "./input.ts";

function viewer() {
  const canvas = Object.assign(new EventTarget(), { clientWidth: 1024, clientHeight: 768, setPointerCapture() {} });
  const rig = new CameraRig();
  rig.goal.height = 20;
  rig.setAspect(1024 / 768);
  const picks: number[][] = [];
  bindCameraInput(canvas as unknown as HTMLElement, rig, (x, y) => picks.push([x, y]));
  function pointer(type: string, id: number, x: number, y = 100, pointerType = "touch", button = 0) {
    canvas.dispatchEvent(Object.assign(new Event(type), {
      pointerType, pointerId: id, clientX: x, clientY: y, offsetX: x, offsetY: y, button,
    }));
  }
  return { rig, picks, touch: pointer, pointer };
}

it("zooms with finger spacing in both directions while keeping the followed creature", () => {
  const { rig, touch } = viewer();
  rig.follow = { id: "sprout", get: () => [0, 0, 0] };
  const yaw = rig.goal.yaw;
  touch("pointerdown", 1, 100);
  touch("pointerdown", 2, 200);
  touch("pointermove", 1, 50);
  touch("pointermove", 2, 250);
  expect(rig.goal.height).toBeCloseTo(10);
  expect(rig.goal.yaw).toBeCloseTo(yaw);
  touch("pointermove", 2, 200);
  touch("pointermove", 1, 100);
  expect(rig.goal.height).toBeCloseTo(20);
  expect(rig.follow?.id).toBe("sprout");
});

it("orbits around the target with one finger and keeps following the creature", () => {
  const { rig, picks, touch } = viewer();
  const before = structuredClone(rig.goal);
  rig.follow = { id: "sprout", get: () => [0, 0, 0] };
  touch("pointerdown", 1, 50, 100);
  touch("pointermove", 1, 80, 120);
  touch("pointerup", 1, 80, 120);
  expect(rig.goal.yaw).toBeLessThan(before.yaw);
  expect(rig.goal.pitch).toBeGreaterThan(before.pitch);
  expect(rig.goal.target).toEqual(before.target);
  expect(rig.goal.height).toBe(before.height);
  expect(rig.follow?.id).toBe("sprout");
  expect(picks).toEqual([]);
});

it("pans with parallel touches, including at the zoom limit", () => {
  const { rig, touch } = viewer();
  rig.zoom(1000);
  rig.goal.yaw = 0;
  const before = structuredClone(rig.goal);
  rig.follow = { id: "sprout", get: () => [0, 0, 0] };
  touch("pointerdown", 1, 100, 100);
  touch("pointerdown", 2, 200, 100);
  touch("pointermove", 1, 130, 120);
  touch("pointermove", 2, 230, 120);
  expect(rig.goal.target[0]).toBeLessThan(before.target[0]);
  expect(rig.goal.target[2]).toBeLessThan(before.target[2]);
  expect(rig.goal.height).toBeCloseTo(before.height);
  expect(rig.goal.yaw).toBe(before.yaw);
  expect(rig.goal.pitch).toBe(before.pitch);
  expect(rig.follow).toBeUndefined();
});

it("pans vertically and zooms when a moving pair spreads horizontally", () => {
  const { rig, touch } = viewer();
  const before = structuredClone(rig.goal);
  touch("pointerdown", 1, 100, 100);
  touch("pointerdown", 2, 200, 100);
  touch("pointermove", 1, 50, 120);
  touch("pointermove", 2, 250, 120);
  expect(rig.goal.height).toBeCloseTo(10);
  expect(rig.goal.target).not.toEqual(before.target);
  expect(rig.goal.yaw).toBe(before.yaw);
});

it("resumes a one-finger orbit after a pinch and only picks on a fresh tap", () => {
  const { rig, picks, touch } = viewer();
  touch("pointerdown", 1, 100);
  touch("pointerdown", 2, 200);
  touch("pointermove", 1, 80);
  touch("pointermove", 2, 220);
  touch("pointerup", 2, 220);
  const before = structuredClone(rig.goal);
  touch("pointermove", 1, 90);
  expect(rig.goal.yaw).toBeLessThan(before.yaw);
  expect(rig.goal.target).toEqual(before.target);
  touch("pointerup", 1, 90);
  expect(picks).toEqual([]);
  touch("pointerdown", 3, 25);
  touch("pointerup", 3, 25);
  expect(picks).toEqual([[25, 100]]);
});

it("keeps left-drag pan and right-drag orbit for a mouse", () => {
  const { rig, pointer } = viewer();
  const before = structuredClone(rig.goal);
  pointer("pointerdown", 1, 50, 60, "mouse");
  pointer("pointermove", 1, 75, 70, "mouse");
  pointer("pointerup", 1, 75, 70, "mouse");
  expect(rig.goal.target).not.toEqual(before.target);
  expect(rig.goal.yaw).toBe(before.yaw);
  const target = [...rig.goal.target];
  pointer("pointerdown", 1, 50, 60, "mouse", 2);
  pointer("pointermove", 1, 75, 70, "mouse", 2);
  expect(rig.goal.yaw).toBeLessThan(before.yaw);
  expect(rig.goal.target).toEqual(target);
});

it.each(["pointercancel", "lostpointercapture"])("drops an interrupted contact on %s", (end) => {
  const { rig, picks, touch } = viewer();
  touch("pointerdown", 1, 100);
  touch(end, 1, 100);
  const before = structuredClone(rig.goal);
  touch("pointermove", 1, 150);
  expect(rig.goal).toEqual(before);
  touch("pointerdown", 2, 80);
  touch("pointerup", 2, 80);
  expect(picks).toEqual([[80, 100]]);
});
