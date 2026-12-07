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
  touch("pointerdown", 1, 100);
  touch("pointerdown", 2, 200);
  touch("pointermove", 1, 50);
  touch("pointermove", 2, 250);
  expect(rig.goal.height).toBeCloseTo(10);
  touch("pointermove", 2, 200);
  touch("pointermove", 1, 100);
  expect(rig.goal.height).toBeCloseTo(20);
  expect(rig.follow?.id).toBe("sprout");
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
