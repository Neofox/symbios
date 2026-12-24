import { readFileSync } from "node:fs";
import { Box3, type Group, type Mesh, type Object3D, Vector3 } from "three";
import { GLTFLoader } from "three/addons/loaders/GLTFLoader.js";
import { expect, test } from "vitest";
import { AnimalController, animalClip } from "./animal.ts";

const runtime = new URL("../../../../../assets/runtime/creatures/", import.meta.url);
async function load(name: string): Promise<Group & { controller: (id?: string) => AnimalController }> {
  const b = readFileSync(new URL(`${name}.glb`, runtime));
  const gltf = await new GLTFLoader().parseAsync(b.buffer.slice(b.byteOffset, b.byteOffset + b.byteLength) as ArrayBuffer, "");
  return Object.assign(gltf.scene, { controller: (id = "ent_000101") => new AnimalController(gltf.scene, gltf.animations, id) });
}

/** The lowest drawn point under a node, in metres. */
function lowest(o: Object3D): number {
  o.updateWorldMatrix(true, true);
  let y = Infinity;
  const p = new Vector3();
  o.traverse((m) => {
    const at = (m as Mesh).geometry?.getAttribute("position");
    for (let i = 0; at && i < at.count; i++) y = Math.min(y, p.fromBufferAttribute(at, i).applyMatrix4(m.matrixWorld).y);
  });
  return y;
}

test("an animal walks when it moves and does what it does when it stands", () => {
  expect(animalClip("graze", 0)).toBe("graze");
  expect(animalClip("sleep", 0)).toBe("sleep");
  expect(animalClip("watch", 0)).toBe("watch");
  // Between two of the server's words the picture decides: no walking on the spot, no sliding.
  expect(animalClip("walk", 0)).toBe("idle");
  expect(animalClip("graze", 0.5)).toBe("walk");
  expect(animalClip("flee", 3)).toBe("run");
});

test("a sheep has no run and trots instead, faster than it walks", async () => {
  const sheep = await load("animal.sheep");
  const c = sheep.controller();
  c.update(0.016, "flee", 2);
  expect(c.current).toBe("walk");
  c.update(0.016, "graze", 0);
  expect(c.current).toBe("graze");
});

test("a flock does not chew in step", async () => {
  const [a, b] = [await load("animal.sheep"), await load("animal.sheep")];
  a.controller("ent_000101").update(0.016, "graze", 0);
  b.controller("ent_000102").update(0.016, "graze", 0);
  const turn = (g: Group) => g.getObjectByName("head")!.rotation.x;
  expect(turn(a)).not.toBeCloseTo(turn(b), 3);
});

test.each(["animal.sheep", "animal.rabbit"])("%s stays on the ground in every clip and turns no part inside out", async (name) => {
  const animal = await load(name);
  const c = animal.controller();
  for (const [mode, speed, floats] of [["graze", 0, 0], ["watch", 0, 0], ["rest", 0, 0], ["sleep", 0, 0], ["walk", 0.75, 0.13], ["flee", 3, 0.25]] as const) {
    c.settle();
    for (let i = 0; i < 40; i++) {
      c.update(0.05, mode, speed);
      const y = lowest(animal);
      expect(y, `${mode} ${i}`).toBeGreaterThan(-0.07);
      expect(y, `${mode} ${i}`).toBeLessThan(floats + 0.05);
    }
  }
  const size = new Box3().setFromObject(animal).getSize(new Vector3());
  expect(size.length()).toBeLessThan(2);
});
