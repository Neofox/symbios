import { InstancedMesh, Matrix4, Vector3 } from "three";
import { expect, it, vi } from "vitest";
import { FloatingNotes, MOST } from "./notes.ts";

const tune = { eighthMillis: 200, notes: [{ pitch: 72, eighths: 2 }, { eighths: 1 }, { pitch: 74, eighths: 1 }, { pitch: 76, eighths: 4 }] };
const at = (ms: number, key = "cmd_a") => ({ key, tune, at: ms });
const end = new Vector3(3, 7, -2);
const meshes = (n: FloatingNotes) => n.group.children as InstancedMesh[];

it("lets a note go as each tone begins, and none in a rest", () => {
  const notes = new FloatingNotes();
  const seen = [0, 100, 399, 450, 590, 600, 700, 800, 1500].map((ms) => {
    notes.follow("pip", at(ms), end);
    return notes.size;
  });
  expect(seen).toEqual([1, 1, 1, 1, 1, 2, 2, 3, 3]);
  // The next time it plays is another tune.
  notes.follow("pip", undefined, undefined);
  notes.follow("pip", at(0, "cmd_b"), end);
  expect(notes.size).toBe(4);
});

it("does not throw all the earlier notes at a late viewer", () => {
  const notes = new FloatingNotes();
  notes.follow("pip", at(850), end);
  // The tone of 600 and the one of 800 have just begun. The first one is long over.
  expect(notes.size).toBe(2);
});

it("lifts them from the end of the flute, and takes them away again", () => {
  const notes = new FloatingNotes();
  notes.follow("pip", at(0), end);
  const height = () => {
    const m = new Matrix4(), p = new Vector3();
    meshes(notes)[0]!.getMatrixAt(0, m);
    return p.setFromMatrixPosition(m);
  };
  notes.update(0.1, 0);
  const first = height();
  expect(first.distanceTo(end)).toBeLessThan(0.3);
  notes.update(1, 0);
  expect(height().y).toBeGreaterThan(first.y + 0.2);
  expect(meshes(notes)[0]!.visible).toBe(true);
  notes.update(2, 0);
  expect(notes.size).toBe(0);
  expect(meshes(notes).some((m) => m.visible)).toBe(false);
});

it("stands still for whoever wants less motion", () => {
  const notes = new FloatingNotes(false);
  notes.follow("pip", at(0), end);
  const where = () => {
    const m = new Matrix4();
    meshes(notes)[0]!.getMatrixAt(0, m);
    return new Vector3().setFromMatrixPosition(m).toArray();
  };
  notes.update(0.5, 0);
  const then = where();
  notes.update(0.8, 0);
  expect(where()).toEqual(then);
});

it("never has more in the air than it has room for, and frees what it drew with", () => {
  const notes = new FloatingNotes();
  const quick = { eighthMillis: 100, notes: Array.from({ length: 96 }, (_, i) => ({ pitch: 48 + (i % 49), eighths: 1 })) };
  for (let ms = 0; ms < 9600; ms += 50) notes.follow("pip", { key: "cmd_q", tune: quick, at: ms }, end);
  notes.update(0.01, 0);
  expect(meshes(notes).map((m) => m.count)).toEqual([MOST, MOST]);
  const freed = vi.fn();
  for (const m of meshes(notes)) m.geometry.addEventListener("dispose", freed);
  notes.dispose();
  expect(freed).toHaveBeenCalledTimes(2);
});
