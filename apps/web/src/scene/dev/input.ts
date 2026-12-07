import type { CameraRig } from "../render/camera.ts";

function span(a: PointerEvent, b: PointerEvent): number {
  return Math.hypot(a.clientX - b.clientX, a.clientY - b.clientY);
}

/** Travel shared by both fingers on one axis. Opposing motion belongs to the pinch. */
function sharedTravel(a: number, b: number): number {
  return a * b > 0 ? Math.sign(a) * Math.min(Math.abs(a), Math.abs(b)) : 0;
}

/**
 * Touch: drag to orbit, move two fingers together to pan, pinch to zoom.
 * Mouse: left-drag pans, right-drag (or Alt+left) orbits, wheel zooms.
 */
export function bindCameraInput(el: HTMLElement, rig: CameraRig, onClick: (x: number, y: number) => void): () => void {
  const pointers: PointerEvent[] = [];
  let pair: { first: PointerEvent; second: PointerEvent; startSpan: number; startHeight: number } | undefined;
  let orbit = false;
  let canPick = false;
  let moved = 0;
  const resetPair = () => {
    const [first, second] = pointers;
    pair = pointers.length === 2 && first && second
      ? { first, second, startSpan: span(first, second), startHeight: rig.goal.height }
      : undefined;
  };
  const pan = (dx: number, dy: number) => rig.pan(-dx / (el.clientWidth || 1), dy / (el.clientHeight || 1));
  const down = (e: PointerEvent) => {
    const first = pointers[0];
    if (first && (first.pointerType !== "touch" || e.pointerType !== "touch")) return;
    el.setPointerCapture(e.pointerId);
    canPick = !first;
    if (!first) {
      orbit = e.pointerType === "touch" || e.button === 2 || e.altKey;
      moved = 0;
    }
    pointers.push(e);
    resetPair();
  };
  const move = (e: PointerEvent) => {
    const i = pointers.findIndex(p => p.pointerId === e.pointerId);
    const previous = pointers[i];
    if (!previous) return;
    pointers[i] = e;
    if (pair) {
      const first = pointers[0]!;
      const second = pointers[1]!;
      const distance = span(first, second);
      if (distance > 0) {
        if (pair.startSpan === 0) pair.startSpan = distance;
        const height = pair.startHeight * pair.startSpan / distance;
        rig.zoom(height / rig.goal.height);
      }
      // Pointer moves arrive separately. Wait for both before measuring a pan.
      if (first !== pair.first && second !== pair.second) {
        const dx = sharedTravel(first.clientX - pair.first.clientX, second.clientX - pair.second.clientX);
        const dy = sharedTravel(first.clientY - pair.first.clientY, second.clientY - pair.second.clientY);
        if (dx !== 0 || dy !== 0) pan(dx, dy);
        pair.first = first;
        pair.second = second;
      }
    } else if (pointers.length === 1) {
      const dx = e.clientX - previous.clientX;
      const dy = e.clientY - previous.clientY;
      if (dx === 0 && dy === 0) return;
      moved += Math.abs(dx) + Math.abs(dy);
      if (orbit) rig.orbit(-dx * 0.006, dy * 0.004);
      else pan(dx, dy);
    }
  };
  const end = (e: PointerEvent) => {
    const i = pointers.findIndex(p => p.pointerId === e.pointerId);
    if (i < 0) return;
    pointers.splice(i, 1);
    resetPair();
    if (e.type === "pointerup" && canPick && moved < 4) onClick(e.offsetX, e.offsetY);
  };
  const wheel = (e: WheelEvent) => {
    e.preventDefault();
    rig.zoom(Math.exp(e.deltaY * 0.0015));
  };
  const ctx = (e: Event) => e.preventDefault();
  el.addEventListener("pointerdown", down);
  el.addEventListener("pointermove", move);
  el.addEventListener("pointerup", end);
  el.addEventListener("pointercancel", end);
  el.addEventListener("lostpointercapture", end);
  el.addEventListener("wheel", wheel, { passive: false });
  el.addEventListener("contextmenu", ctx);
  return () => {
    el.removeEventListener("pointerdown", down);
    el.removeEventListener("pointermove", move);
    el.removeEventListener("pointerup", end);
    el.removeEventListener("pointercancel", end);
    el.removeEventListener("lostpointercapture", end);
    el.removeEventListener("wheel", wheel);
    el.removeEventListener("contextmenu", ctx);
  };
}
