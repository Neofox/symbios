import { describe, expect, it } from "vitest";
import type { CameraView } from "./camera.ts";
import { ShadowRefresh, shadowSeen } from "./shadow-refresh.ts";

function islandView(): CameraView {
  return { target: [0, 4, 0], yaw: 0.6, pitch: 0.8, height: 235, perspective: true };
}

const sun = [0, 1, 0] as const;

describe("shadow map refresh", () => {
  it("keeps a stationary map across render frames, with an occasional safety refresh", () => {
    const cache = new ShadowRefresh();
    const view = islandView();
    expect(cache.shouldRefresh(0, view, sun, false)).toBe(true);
    for (let now = 16; now <= 1000; now += 16) expect(cache.shouldRefresh(now, view, sun, false)).toBe(false);
    expect(cache.shouldRefresh(2000, view, sun, false)).toBe(true);
    expect(cache.shouldRefresh(2016, view, sun, false)).toBe(false);
  });

  it("samples a visible animated caster at a higher rate for a close-up than for the island", () => {
    function passes(height: number) {
      const cache = new ShadowRefresh();
      const view = { ...islandView(), height };
      let count = 0;
      for (let now = 0; now < 1000; now += 10) if (cache.shouldRefresh(now, view, sun, true)) count++;
      return count;
    }
    expect(passes(4)).toBeGreaterThanOrEqual(24);
    expect(passes(46)).toBeGreaterThanOrEqual(8);
    expect(passes(46)).toBeLessThan(passes(4));
    expect(passes(235)).toBeGreaterThanOrEqual(2);
    expect(passes(235)).toBeLessThanOrEqual(4);
  });

  it("refreshes as animation enters or leaves the view", () => {
    const cache = new ShadowRefresh();
    const view = islandView();
    expect(cache.shouldRefresh(0, view, sun, false)).toBe(true);
    expect(cache.shouldRefresh(10, view, sun, true)).toBe(true);
    expect(cache.shouldRefresh(20, view, sun, true)).toBe(false);
    expect(cache.shouldRefresh(30, view, sun, false)).toBe(true);
  });

  it("invalidates for camera pan, height, orbit and projection changes", () => {
    const cache = new ShadowRefresh();
    const view = islandView();
    expect(cache.shouldRefresh(0, view, sun, false)).toBe(true);
    for (const axis of [0, 1, 2] as const) {
      view.target[axis] += 0.5;
      expect(cache.shouldRefresh(1, view, sun, false)).toBe(true);
    }
    view.height *= 0.9;
    expect(cache.shouldRefresh(2, view, sun, false)).toBe(true);
    view.yaw += 0.05;
    expect(cache.shouldRefresh(3, view, sun, false)).toBe(true);
    view.pitch += 0.05;
    expect(cache.shouldRefresh(4, view, sun, false)).toBe(true);
    view.perspective = false;
    expect(cache.shouldRefresh(5, view, sun, false)).toBe(true);
    expect(cache.shouldRefresh(6, view, sun, false)).toBe(false);
  });

  it("accumulates small camera and sun movements against the last rendered map", () => {
    const cache = new ShadowRefresh();
    const view = islandView();
    const key: [number, number, number] = [0, 1, 0];
    expect(cache.shouldRefresh(0, view, key, false)).toBe(true);
    view.target[0] += 0.01;
    expect(cache.shouldRefresh(1, view, key, false)).toBe(false);
    view.target[0] += 0.4;
    expect(cache.shouldRefresh(2, view, key, false)).toBe(true);
    key[0] = 0.0001;
    expect(cache.shouldRefresh(3, view, key, false)).toBe(false);
    key[0] = 0.01;
    expect(cache.shouldRefresh(4, view, key, false)).toBe(true);
    expect(cache.shouldRefresh(5, view, key, false)).toBe(false);
  });

  it("coalesces upstream geometry, viewport or caster invalidations into one pass", () => {
    const cache = new ShadowRefresh();
    const view = islandView();
    expect(cache.shouldRefresh(0, view, sun, false)).toBe(true);
    cache.invalidate();
    cache.invalidate();
    expect(cache.shouldRefresh(1, view, sun, false)).toBe(true);
    expect(cache.shouldRefresh(2, view, sun, false)).toBe(false);
  });
});

it("minds an animal's shadow only near what the view looks at", () => {
  const close = { target: [5, 0, 5] as [number, number, number], yaw: 0, pitch: 0.5, height: 4, perspective: true };
  expect(shadowSeen(12, 5, close)).toBe(true);
  expect(shadowSeen(40, 5, close)).toBe(false);
  expect(shadowSeen(40, 5, { ...close, height: 60 })).toBe(true);
});
