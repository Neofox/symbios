import type { Environment } from "@symbios/contracts";
import { Raycaster, Mesh, MeshBasicMaterial, Vector3 } from "three";
import { describe, expect, it } from "vitest";
import { clothWave } from "./materials.ts";
import { flagGeometry, layOut, setWind, swayAt } from "./wind.ts";
import { PIGMENTS } from "./works.ts";

const env = (speed: number) => ({ variables: [{ variable: "wind_speed", value: speed }] }) as unknown as Environment;
const waves = () => clothWave.uWaves.value.map((w) => w.x);

describe("the wind", () => {
  it("moves a cloth by the world's time alone, and as smoothly after a hundred days", () => {
    const strength = setWind(12_345, env(5)), at = waves();
    setWind(99_999, env(1));
    expect(waves()).not.toEqual(at);
    expect(setWind(12_345, env(5))).toBe(strength);
    expect(waves()).toEqual(at);
    const late = 100 * 86_400_000;
    setWind(late, env(5));
    const before = waves();
    setWind(late + 16, env(5));
    waves().forEach((w, i) => {
      const step = (w - before[i]! + Math.PI * 2) % (Math.PI * 2);
      expect(step).toBeGreaterThan(0.01);
      expect(step).toBeLessThan(0.12);
    });
  });

  it("is weaker in a calm and never tears", () => {
    expect(setWind(0, env(0))).toBeLessThan(setWind(0, env(6)));
    expect(setWind(0, env(40))).toBe(1);
    for (let t = 0; t < 60_000; t += 137) for (const angle of swayAt(t, 2, 1)) expect(Math.abs(angle)).toBeLessThan(0.16);
  });
});

describe("a flag", () => {
  const W = 14 / 16;
  /** The pigment that a ray from the front or from behind meets at x and y on the cloth, or undefined for the bare cloth. */
  const look = (rows: string[], x: number, y: number, from: 1 | -1) => {
    const mesh = new Mesh(flagGeometry(W, W, rows), new MeshBasicMaterial());
    const [hit] = new Raycaster(new Vector3(x * W, y * W, from), new Vector3(0, 0, -from)).intersectObject(mesh);
    const colour = mesh.geometry.getAttribute("color"), a = hit!.face!.a;
    const rgb = [colour.getX(a), colour.getY(a), colour.getZ(a)];
    return PIGMENTS.entries.find((p) => p.index && p.linear.every((v, i) => Math.abs(v - rgb[i]!) < 1e-6))?.name;
  };

  it("shows the picture the right way round on both sides, its first row on top", () => {
    const rows = ["rg", "by"];
    // From behind, the left is at the fly.
    for (const [from, left, right] of [[1, 0.25, 0.75], [-1, 0.75, 0.25]] as const) {
      expect([look(rows, left, 0.75, from), look(rows, right, 0.75, from), look(rows, left, 0.25, from), look(rows, right, 0.25, from)]).toEqual(["r", "g", "b", "y"]);
    }
  });

  it("leaves the dots and what is beside the picture bare", () => {
    expect(look(["r.", ".y"], 0.75, 0.75, 1)).toBeUndefined();
    // Three stripes fill the width of the cloth, and lie in its middle.
    const { cell, left, bottom } = layOut(3, 2, W, W);
    expect([cell * 3, left]).toEqual([W, 0]);
    expect(bottom).toBeCloseTo((W - 2 * cell) / 2);
    expect([look(["rwb", "rwb"], 0.1, 0.5, 1), look(["rwb", "rwb"], 0.1, 0.05, 1)]).toEqual(["r", undefined]);
  });

  it("bends in small pieces, however few and large its cells are", () => {
    for (const rows of [undefined, ["r"], Array<string>(24).fill("rb".repeat(12))]) {
      const at = flagGeometry(W, W, rows).getAttribute("position");
      for (let i = 0; i < at.count; i += 4) {
        const xs = [0, 1, 2, 3].map((k) => at.getX(i + k));
        expect(Math.max(...xs) - Math.min(...xs)).toBeLessThan(0.08);
      }
    }
  });
});
