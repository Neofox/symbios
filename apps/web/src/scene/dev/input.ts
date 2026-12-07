import type { CameraRig } from "../render/camera.ts";

/**
 * Observer input: look only. Left-drag pans, right-drag (or Alt+left) orbits,
 * wheel zooms, Q/E rotate by 45°. Keyboard shortcuts are wired by the caller.
 */
export function bindCameraInput(el: HTMLElement, rig: CameraRig, onClick: (x: number, y: number) => void): () => void {
  let drag: { x: number; y: number; mode: "pan" | "orbit"; moved: number } | undefined;
  const down = (e: PointerEvent) => {
    el.setPointerCapture(e.pointerId);
    drag = { x: e.clientX, y: e.clientY, mode: e.button === 2 || e.altKey ? "orbit" : "pan", moved: 0 };
  };
  const move = (e: PointerEvent) => {
    if (!drag) return;
    const dx = e.clientX - drag.x;
    const dy = e.clientY - drag.y;
    drag.x = e.clientX;
    drag.y = e.clientY;
    drag.moved += Math.abs(dx) + Math.abs(dy);
    const h = el.clientHeight || 1;
    if (drag.mode === "pan") rig.pan(-dx / h / (el.clientWidth / h), dy / h);
    else rig.orbit(-dx * 0.006, dy * 0.004);
  };
  const up = (e: PointerEvent) => {
    if (drag && drag.moved < 4) onClick(e.offsetX, e.offsetY);
    drag = undefined;
  };
  const wheel = (e: WheelEvent) => {
    e.preventDefault();
    rig.zoom(Math.exp(e.deltaY * 0.0015));
  };
  const ctx = (e: Event) => e.preventDefault();
  el.addEventListener("pointerdown", down);
  el.addEventListener("pointermove", move);
  el.addEventListener("pointerup", up);
  el.addEventListener("wheel", wheel, { passive: false });
  el.addEventListener("contextmenu", ctx);
  return () => {
    el.removeEventListener("pointerdown", down);
    el.removeEventListener("pointermove", move);
    el.removeEventListener("pointerup", up);
    el.removeEventListener("wheel", wheel);
    el.removeEventListener("contextmenu", ctx);
  };
}
