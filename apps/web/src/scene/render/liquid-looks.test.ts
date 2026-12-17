import { describe, expect, it } from "vitest";
import { FALL_DEFAULTS, fallLook, ICE_LOOK, LIQUID_LOOKS, liquidLook } from "./liquid-looks.ts";

describe("liquid looks (plan 5, L3, I33)", () => {
  it("water's look is today's colour and opacity, with the default falls", () => {
    expect(liquidLook("water")).toEqual({ color: [28, 191, 255], opacity: 192 / 255, fall: FALL_DEFAULTS });
    expect(LIQUID_LOOKS.water).toBe(liquidLook("water"));
    expect(liquidLook("water").fall).toBe(FALL_DEFAULTS);
    expect(Object.keys(LIQUID_LOOKS)).toEqual(["water"]);
  });

  it("water's falls are the dense look chosen at the look gate (V3)", () => {
    const f = FALL_DEFAULTS;
    expect(f.cube).toBe(0.5 / 4); // 1/4 block
    // Water's colour mixed 40 % toward white.
    const water = liquidLook("water").color;
    f.color.forEach((c, k) => expect(c).toBeCloseTo(water[k]! + 0.4 * (255 - water[k]!), 9));
    expect(f.headMm).toEqual([125, 2000]);
    expect([f.referenceHeadMm, f.perLip, f.speed, f.gravity]).toEqual([375, 32, 0.5, 9.8]);
    expect(f.perLipRange).toEqual([8, 32]);
    expect(f.speedRange).toEqual([0.2, 1.0]);
    expect(Object.isFrozen(f) && Object.isFrozen(f.color) && Object.isFrozen(f.headMm)).toBe(true);
  });

  it("`fallLook` is the liquid's own falls look, and throws for an unknown slug", () => {
    expect(fallLook("water")).toBe(FALL_DEFAULTS);
    expect(() => fallLook("test_slurry")).toThrow(/"test_slurry"/);
  });

  it("`liquidLook` throws for an unknown slug", () => {
    expect(() => liquidLook("test_slurry")).toThrow(/"test_slurry"/);
    // Not a key of the table, though every object has it.
    expect(() => liquidLook("constructor")).toThrow(/"constructor"/);
  });
});

describe("ice look (W2.1)", () => {
  it("a frozen body draws pale and nearly opaque, and an unfrozen one is unchanged", () => {
    expect(liquidLook("water", true)).toBe(ICE_LOOK);
    expect(liquidLook("water", false)).toBe(liquidLook("water"));
    const water = liquidLook("water");
    expect(ICE_LOOK.opacity).toBeGreaterThan(water.opacity);
    expect(ICE_LOOK.opacity).toBeLessThanOrEqual(1);
    // Paler than water in red and green, and still a blue-white.
    expect(ICE_LOOK.color[0]).toBeGreaterThan(water.color[0]);
    expect(ICE_LOOK.color[1]).toBeGreaterThan(water.color[1]);
    expect(ICE_LOOK.color[2]).toBeGreaterThanOrEqual(ICE_LOOK.color[0]);
    expect(Math.min(...ICE_LOOK.color)).toBeGreaterThan(200);
    expect(ICE_LOOK.fall).toBe(FALL_DEFAULTS);
    expect(Object.isFrozen(ICE_LOOK) && Object.isFrozen(ICE_LOOK.color)).toBe(true);
    expect(Object.keys(LIQUID_LOOKS)).toEqual(["water"]); // the table still holds liquids, not states
  });

  it("an unknown liquid still throws when asked frozen", () => {
    expect(() => liquidLook("test_slurry", true)).toThrow(/"test_slurry"/);
  });
});
