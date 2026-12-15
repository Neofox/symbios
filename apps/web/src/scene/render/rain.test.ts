import { describe, expect, it } from "vitest";
import { EnvironmentFixtures } from "@symbios/contracts/fixtures";
import { islandBlocks } from "../fixtures/island-export.ts";
import { BOOKMARKS } from "./camera.ts";
import { createRain } from "./rain.ts";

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
