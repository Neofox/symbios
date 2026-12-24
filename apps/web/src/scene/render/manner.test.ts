import type { AnimalTrust } from "@symbios/contracts";
import { describe, expect, it } from "vitest";
import type { AnimalClip } from "./animal.ts";
import { mannerOf } from "./manner.ts";

const TRUST: readonly AnimalTrust[] = ["strange", "used_to_it", "friend"];

describe("how a dog holds itself", () => {
  it.each(["idle", "watch", "walk", "eat"] as const)("carries its tail and its ears the higher the more it trusts (%s)", (clip) => {
    const [strange, used, friend] = TRUST.map((trust) => mannerOf(clip, { trust }));
    expect(strange!.tail).toBeLessThan(-45);
    expect(strange!.ears).toBeLessThan(-40);
    expect(strange!.wag).toBe(0);
    expect(strange!.low).toBeGreaterThan(0);
    for (const key of ["tail", "ears", "wag"] as const) {
      expect(used![key], key).toBeGreaterThan(strange![key]);
      expect(friend![key], key).toBeGreaterThan(used![key]);
    }
    expect(friend!.low).toBe(0);
  });

  it.each(["sit", "rest", "stroked"] as const)("leaves the tail on the ground, where it can only sweep (%s)", (clip) => {
    for (const trust of TRUST) for (const glad of [false, true]) expect(mannerOf(clip, { trust, glad }).tail).toBe(0);
    expect(mannerOf(clip, { trust: "friend" }).wag).toBeGreaterThan(10);
  });

  it("wags the more when something good just happened, whoever it is", () => {
    for (const trust of TRUST) {
      const calm = mannerOf("sit", { trust }), glad = mannerOf("sit", { trust, glad: true });
      expect(glad.wag).toBeGreaterThan(calm.wag);
      expect(glad.beats).toBeGreaterThan(calm.beats);
    }
    expect(mannerOf("watch", { trust: "strange", glad: true }).tail).toBeGreaterThan(0);
  });

  it("runs away with its tail between its legs, a friend too, and gallops after a stick with it up", () => {
    for (const trust of TRUST) expect(mannerOf("run", { trust, flees: true }).tail).toBeLessThan(-70);
    expect(mannerOf("run", { trust: "friend" }).tail).toBeGreaterThan(0);
    expect(mannerOf("run", { trust: "friend", glad: true }).wag).toBe(0);
  });

  it("holds its mouth open around what it carries, and pants only with an empty one, after a run, at rest", () => {
    const pants = (clip: AnimalClip, more: object) => mannerOf(clip, { trust: "friend", ...more }).pants;
    expect(mannerOf("walk", { trust: "friend", carries: true }).jaw).toBeGreaterThan(8);
    expect(mannerOf("walk", { trust: "friend" }).jaw).toBe(0);
    expect(pants("sit", { ran: true })).toBe(1);
    expect(pants("sit", {})).toBe(0);
    expect(pants("sit", { ran: true, carries: true })).toBe(0);
    expect(pants("run", { ran: true })).toBe(0);
    expect(mannerOf("sit", { trust: "strange", ran: true }).pants).toBe(0);
  });

  it("feels nothing in its sleep", () => {
    for (const trust of TRUST) expect(Object.values(mannerOf("sleep", { trust, glad: true })).every((v) => v === 0)).toBe(true);
  });
});
