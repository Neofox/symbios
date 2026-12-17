import { describe, expect, it } from "vitest";
import { EnvironmentFixtures } from "@symbios/contracts/fixtures";
import { islandBlocks } from "../fixtures/island-export.ts";
import { BOOKMARKS } from "./camera.ts";
import { createRain, RAIN_FALL_SPEED, SNOW_FALL_SPEED } from "./rain.ts";

describe("regional rain", () => {
  it("only draws measured precipitation in the sampled quadrant, moving on the effects clock", () => {
    const { ground } = islandBlocks();
    const rain = createRain();
    const env = EnvironmentFixtures["regional-weather"]!;
    const pond = BOOKMARKS.pond!;
    const points = () => Array.from(rain.lines.geometry.getAttribute("position").array)
      .slice(0, rain.lines.geometry.drawRange.count * 3);
    rain.update(0, pond, env, ground);
    const wet = points();
    expect(wet.length).toBeGreaterThan(0);
    for (let i = 0; i < wet.length; i += 6) {
      expect(wet[i]).toBeGreaterThanOrEqual(0);
      expect(wet[i + 2]).toBeGreaterThanOrEqual(0);
      expect(wet[i + 1]).toBeGreaterThanOrEqual(ground.exterior(wet[i]!, wet[i + 2]!)?.topY ?? -8);
    }
    rain.update(0, pond, env, ground);
    expect(points()).toEqual(wet);
    rain.update(0.05, pond, env, ground);
    expect(points()).not.toEqual(wet);
    rain.update(1, BOOKMARKS.lake!, env, ground);
    expect(points()).toHaveLength(0);
    const nw = { ...env, region: "northwest" as const };
    const west = { ...pond, target: [-8, 1, -8] as [number, number, number] };
    rain.update(1, west, nw, ground);
    const northwest = points();
    expect(northwest.length).toBeGreaterThan(0);
    for (let i = 0; i < northwest.length; i += 6) {
      expect(northwest[i]).toBeLessThan(0);
      expect(northwest[i + 2]).toBeLessThan(0);
    }
    rain.update(2, pond, { ...env, variables: [] }, ground);
    expect(points()).toHaveLength(0);
    rain.update(3, pond, { ...env, variables: env.variables.map((v) => ({ ...v, value: 0 })) }, ground);
    expect(points()).toHaveLength(0);
    rain.dispose();
  });
});

it("does not show a stale precipitation sample", () => {
  const env = structuredClone(EnvironmentFixtures["regional-weather"]!);
  env.variables.find(v => v.variable === "precipitation_rate")!.freshness = "stale";
  const rain = createRain();
  rain.update(0, BOOKMARKS.pond!, env, islandBlocks().ground);
  expect(rain.lines.visible).toBe(false);
  rain.dispose();
});

describe("snowfall", () => {
  const withTemp = (celsius: number | undefined) => {
    const env = structuredClone(EnvironmentFixtures["regional-weather"]!);
    const t = env.variables.find(v => v.variable === "air_temperature")!;
    if (celsius === undefined) env.variables = env.variables.filter(v => v !== t);
    else t.value = celsius;
    return env;
  };
  const drawn = (r: { geometry: { getAttribute(n: string): { array: ArrayLike<number> }; drawRange: { count: number } } }, per: number) =>
    Array.from(r.geometry.getAttribute("position").array).slice(0, r.geometry.drawRange.count * per);

  it("draws flakes instead of streaks at 0 °C and streaks at 0.1 °C", () => {
    const { ground } = islandBlocks();
    const rain = createRain();
    const pond = BOOKMARKS.pond!;
    rain.update(0, pond, withTemp(0), ground);
    expect(rain.lines.visible).toBe(false);
    expect(rain.flakes.visible).toBe(true);
    expect(drawn(rain.flakes, 3).length).toBeGreaterThan(0);
    rain.update(0, pond, withTemp(-6), ground);
    expect(rain.flakes.visible).toBe(true);
    rain.update(0, pond, withTemp(0.1), ground);
    expect(rain.lines.visible).toBe(true);
    expect(rain.flakes.visible).toBe(false);
    expect(drawn(rain.flakes, 3)).toHaveLength(0);
    rain.dispose();
  });

  it("treats a missing or stale temperature as rain, and draws neither without precipitation", () => {
    const { ground } = islandBlocks();
    const rain = createRain();
    const pond = BOOKMARKS.pond!;
    rain.update(0, pond, withTemp(undefined), ground);
    expect([rain.lines.visible, rain.flakes.visible]).toEqual([true, false]);
    const stale = withTemp(-3);
    stale.variables.find(v => v.variable === "air_temperature")!.freshness = "stale";
    rain.update(0, pond, stale, ground);
    expect([rain.lines.visible, rain.flakes.visible]).toEqual([true, false]);
    const dry = withTemp(-3);
    dry.variables.find(v => v.variable === "precipitation_rate")!.value = 0;
    rain.update(0, pond, dry, ground);
    expect([rain.lines.visible, rain.flakes.visible]).toEqual([false, false]);
    rain.dispose();
  });

  it("flakes are larger, white and fall slower than streaks, stay in the sampled quadrant", () => {
    const { ground } = islandBlocks();
    const rain = createRain();
    const pond = BOOKMARKS.pond!;
    expect(SNOW_FALL_SPEED).toBeLessThan(RAIN_FALL_SPEED / 3);
    expect(rain.flakes.material.size).toBeGreaterThan(0.05);
    expect(rain.flakes.material.color.getHex()).toBe(0xffffff);
    rain.update(0, pond, withTemp(-2), ground);
    const a = drawn(rain.flakes, 3);
    rain.update(0.5, pond, withTemp(-2), ground);
    const b = drawn(rain.flakes, 3);
    expect(b).toHaveLength(a.length);
    const fell: number[] = [];
    for (let i = 0; i < a.length; i += 3) {
      expect(a[i]).toBeGreaterThanOrEqual(0);
      expect(a[i + 2]).toBeGreaterThanOrEqual(0);
      expect(b[i]).toBe(a[i]);
      expect(b[i + 2]).toBe(a[i + 2]);
      fell.push(a[i + 1]! - b[i + 1]!);
    }
    fell.sort((x, y) => x - y);
    expect(fell[Math.floor(fell.length / 2)]).toBeCloseTo(SNOW_FALL_SPEED * 0.5, 4);
    rain.dispose();
  });
});
