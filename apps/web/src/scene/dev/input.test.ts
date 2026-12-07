import { expect, it } from "vitest";
import { CameraRig } from "../render/camera.ts";
import { bindCameraInput } from "./input.ts";

function viewer() {
  const canvas = Object.assign(new EventTarget(), { clientWidth: 1024, clientHeight: 768, setPointerCapture() {} });
  const rig = new CameraRig();
  rig.goal.height = 20;
  const picks: number[][] = [];
  bindCameraInput(canvas as unknown as HTMLElement, rig, (x, y) => picks.push([x, y]));
  function touch(type: string, id: number, x: number, y = 100) {
    canvas.dispatchEvent(Object.assign(new Event(type), {
      pointerType: "touch", pointerId: id, clientX: x, clientY: y, offsetX: x, offsetY: y, button: 0,
    }));
  }
  return { rig, picks, touch };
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

it("turns with a two-finger twist and combines the reverse twist with a pinch", () => {
  const { rig, picks, touch } = viewer();
  const { yaw, pitch } = rig.goal;
  rig.follow = { id: "sprout", get: () => [0, 0, 0] };
  touch("pointerdown", 1, 50, 100);
  touch("pointerdown", 2, 150, 100);
  touch("pointermove", 1, 100, 50);
  touch("pointermove", 2, 100, 150);
  expect(rig.goal.yaw).toBeCloseTo(yaw + Math.PI / 2);
  expect(rig.goal.height).toBeCloseTo(20);

  touch("pointermove", 2, 125, 100);
  touch("pointermove", 1, 75, 100);
  touch("pointerup", 1, 75, 100);
  touch("pointerup", 2, 125, 100);
  expect(rig.goal.yaw).toBeCloseTo(yaw);
  expect(rig.goal.height).toBeCloseTo(40);
  expect(rig.goal.pitch).toBe(pitch);
  expect(rig.follow?.id).toBe("sprout");
  expect(picks).toEqual([]);
});

it("takes the short turn when one finger crosses the angle boundary", () => {
  const { rig, touch } = viewer();
  const yaw = rig.goal.yaw;
  touch("pointerdown", 1, 150, 100);
  touch("pointerdown", 2, 50, 99);
  touch("pointermove", 2, 50, 101);
  expect(rig.goal.yaw - yaw).toBeCloseTo(-0.02, 4);
});

it("resumes a one-finger pan after a pinch and only picks on a fresh tap", () => {
  const { rig, picks, touch } = viewer();
  touch("pointerdown", 1, 100);
  touch("pointerdown", 2, 200);
  touch("pointerup", 2, 200);
  const before = [...rig.goal.target];
  touch("pointermove", 1, 110);
  expect(rig.goal.target).not.toEqual(before);
  touch("pointerup", 1, 110);
  expect(picks).toEqual([]);
  touch("pointerdown", 3, 25);
  touch("pointerup", 3, 25);
  expect(picks).toEqual([[25, 100]]);
});

it.each(["pointercancel", "lostpointercapture"])("drops an interrupted contact on %s", (end) => {
  const { rig, picks, touch } = viewer();
  touch("pointerdown", 1, 100);
  touch(end, 1, 100);
  const before = [...rig.goal.target];
  touch("pointermove", 1, 150);
  expect(rig.goal.target).toEqual(before);
  touch("pointerdown", 2, 80);
  touch("pointerup", 2, 80);
  expect(picks).toEqual([[80, 100]]);
});
