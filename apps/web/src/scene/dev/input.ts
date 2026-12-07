import type { CameraRig } from "../render/camera.ts";

/**
 * Observer input: look only. Left-drag pans, right-drag (or Alt+left) orbits,
 * wheel or pinch zooms, and a two-finger twist rotates the view.
 */
export function bindCameraInput(el: HTMLElement, rig: CameraRig, onClick: (x: number, y: number) => void): () => void {
  const pointers: PointerEvent[] = [];
  let orbit = false;
  let canPick = false;
  let moved = 0;
  const down = (e: PointerEvent) => {
    const first = pointers[0];
    if (first && (first.pointerType !== "touch" || e.pointerType !== "touch")) return;
    el.setPointerCapture(e.pointerId);
    canPick = !first;
    if (!first) {
      orbit = e.button === 2 || e.altKey;
      moved = 0;
    }
    pointers.push(e);
  };
  const move = (e: PointerEvent) => {
    const i = pointers.findIndex(p => p.pointerId === e.pointerId);
    const previous = pointers[i];
    if (!previous) return;
    pointers[i] = e;
    if (pointers.length === 2) {
      const other = pointers[1 - i]!;
      const oldX = previous.clientX - other.clientX;
      const oldY = previous.clientY - other.clientY;
      const newX = e.clientX - other.clientX;
      const newY = e.clientY - other.clientY;
      const before = Math.hypot(oldX, oldY);
      const after = Math.hypot(newX, newY);
      if (before > 0 && after > 0) {
        rig.zoom(before / after);
        // Cross and dot give the signed, shortest turn between the finger vectors.
        const cross = oldX * newY - oldY * newX;
        const dot = oldX * newX + oldY * newY;
        rig.rotate(Math.atan2(cross, dot));
      }
    } else if (pointers.length === 1) {
      const dx = e.clientX - previous.clientX;
      const dy = e.clientY - previous.clientY;
      if (dx === 0 && dy === 0) return;
      moved += Math.abs(dx) + Math.abs(dy);
      if (orbit) rig.orbit(-dx * 0.006, dy * 0.004);
      else rig.pan(-dx / (el.clientWidth || 1), dy / (el.clientHeight || 1));
    }
  };
  const end = (e: PointerEvent) => {
    const i = pointers.findIndex(p => p.pointerId === e.pointerId);
    if (i < 0) return;
    pointers.splice(i, 1);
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
