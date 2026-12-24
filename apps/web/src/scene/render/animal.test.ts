import { readFileSync } from "node:fs";
import { Box3, type Group, type Mesh, type Object3D, Vector3 } from "three";
import { GLTFLoader } from "three/addons/loaders/GLTFLoader.js";
import { expect, test } from "vitest";
import type { AnimalMode, AnimalTrust } from "@symbios/contracts";
import type { Done } from "../deeds.ts";
import { AnimalController, animalClip } from "./animal.ts";

const runtime = new URL("../../../../../assets/runtime/creatures/", import.meta.url);
async function load(name: string): Promise<Group & { controller: (id?: string, species?: string) => AnimalController }> {
  const b = readFileSync(new URL(`${name}.glb`, runtime));
  const gltf = await new GLTFLoader().parseAsync(b.buffer.slice(b.byteOffset, b.byteOffset + b.byteLength) as ArrayBuffer, "");
  return Object.assign(gltf.scene, { controller: (id = "ent_000101", species?: string) => new AnimalController(gltf.scene, gltf.animations, id, species) });
}

const did = (deed: Done["deed"], age = 0): Done => ({ key: `1 ${deed}`, animalId: "ent_000101", deed, age });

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

test("a dog sits, eats and looks, and runs only when it is faster than on its way to food", () => {
  const dog = (mode: AnimalMode, speed: number) => animalClip(mode, speed, {}, 2.3);
  expect(["sit", "eat", "watch", "rest", "sleep"].map((mode) => dog(mode as AnimalMode, 0))).toEqual(["sit", "eat", "watch", "rest", "sleep"]);
  expect(dog("walk", 1.1)).toBe("walk");
  expect(dog("walk", 1.76)).toBe("walk");
  expect(dog("run", 3.6)).toBe("run");
  expect(dog("flee", 4.2)).toBe("run");
  // Its run has ended, and the server has not said so yet.
  expect(dog("run", 0)).toBe("idle");
});

test("a deed is seen once, for as long as it takes, and not in one that lies, eats or is on its way", () => {
  const clip = (deed: Done["deed"], age: number, mode: AnimalMode = "watch", speed = 0) => animalClip(mode, speed, { done: did(deed, age) });
  expect(clip("barked", 0.5)).toBe("bark");
  expect(clip("barked", 1.2)).toBe("watch");
  expect(clip("came", 0.2, "sit")).toBe("bow");
  expect(clip("grew_closer", 0.2, "rest")).toBe("rest");
  expect(clip("grew_closer", 0.2, "eat")).toBe("eat");
  expect(clip("came_ashore", 1)).toBe("shake");
  expect(clip("barked", 0.2, "run", 3)).toBe("run");
  expect(clip("ate", 0.2, "sit")).toBe("sit");
  expect(animalClip("sit", 0, { strokedFrom: 0.4, done: did("barked") })).toBe("stroked");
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

test("a sheep that is stroked stands still for it, and does not turn", async () => {
  const sheep = await load("animal.sheep");
  const c = sheep.controller();
  for (let i = 0; i < 20; i++) c.update(0.05, "watch", 0, { strokedFrom: 1.2 });
  expect(c.current).toBe("idle");
  expect(sheep.rotation.y).toBe(0);
});

/** A dog that has stood like this for a while, and where the tip of its tail and of its ear are, in its own frame. */
async function standing(trust: AnimalTrust, mode: AnimalMode = "watch", more = {}) {
  const dog = await load("animal.dog"), c = dog.controller();
  for (let i = 0; i < 40; i++) c.update(0.05, mode, 0, { trust, ...more });
  dog.updateWorldMatrix(true, true);
  const at = (part: string, x: number, y: number, z: number) => dog.getObjectByName(part)!.localToWorld(new Vector3(x, y, z).divideScalar(16));
  return { dog, c, tail: at("tail_tip", 0, 0, -5), ear: at("ear_r", 0, 5, 0) };
}

test("one sees from afar how a dog feels: the tail and the ears go up with its trust", async () => {
  const [strange, used, friend] = await Promise.all((["strange", "used_to_it", "friend"] as const).map((trust) => standing(trust)));
  expect(strange!.tail.y).toBeLessThan(0.3);
  expect(used!.tail.y).toBeGreaterThan(strange!.tail.y + 0.1);
  expect(friend!.tail.y).toBeGreaterThan(used!.tail.y + 0.1);
  expect(friend!.tail.y).toBeGreaterThan(0.75);
  // Laid back is behind where it stands.
  expect(strange!.ear.z).toBeLessThan(friend!.ear.z - 0.15);
});

test("a friend wags and a strange dog does not, however long one looks", async () => {
  const sweep = async (trust: AnimalTrust) => {
    const { dog, c } = await standing(trust), side: number[] = [];
    for (let i = 0; i < 60; i++) {
      c.update(0.033, "watch", 0, { trust });
      dog.updateWorldMatrix(true, true);
      side.push(dog.getObjectByName("tail_tip")!.localToWorld(new Vector3(0, 0, -5 / 16)).x);
    }
    return Math.max(...side) - Math.min(...side);
  };
  expect(await sweep("strange")).toBeLessThan(0.03);
  expect(await sweep("friend")).toBeGreaterThan(0.2);
});

test("a dog turns to the paw that strokes it, shuts its eyes, and opens them after", async () => {
  const { dog, c } = await standing("friend", "sit", { strokedFrom: 0.9 });
  expect(c.current).toBe("stroked");
  expect(dog.rotation.y).toBeCloseTo(0.9, 2);
  expect(dog.getObjectByName("eye_l")!.scale.y).toBeLessThan(0.3);
  for (let i = 0; i < 40; i++) c.update(0.05, "sit", 0, { trust: "friend" });
  expect(c.current).toBe("sit");
  expect(dog.rotation.y).toBeCloseTo(0, 2);
  const open: number[] = [];
  for (let i = 0; i < 10; i++) {
    c.update(0.05, "sit", 0, { trust: "friend" });
    open.push(dog.getObjectByName("eye_l")!.scale.y);
  }
  expect(Math.max(...open)).toBe(1);
});

test("a bark opens its mouth, and it can bark again", async () => {
  const dog = await load("animal.dog"), c = dog.controller();
  const widest = () => {
    let most = 0;
    for (let t = 0; t < 1.4; t += 0.05) {
      c.update(0.05, "watch", 0, { trust: "friend", done: did("barked", t) });
      most = Math.max(most, dog.getObjectByName("jaw")!.rotation.x);
    }
    return most;
  };
  c.update(0.05, "watch", 0, { trust: "friend" });
  expect(widest()).toBeGreaterThan(0.4);
  expect(c.current).toBe("watch");
  expect(widest()).toBeGreaterThan(0.4);
});

test("a dog keeps its feet on the ground in every clip and every mood", async () => {
  const dog = await load("animal.dog"), c = dog.controller();
  const clips: [AnimalMode, number, object, number][] = [
    ["watch", 0, {}, 0], ["sit", 0, {}, 0], ["rest", 0, {}, 0], ["sleep", 0, {}, 0], ["eat", 0, {}, 0], ["walk", 0, {}, 0], ["walk", 1.1, {}, 0.05], ["run", 3.6, {}, 0.28], ["flee", 4.2, {}, 0.28], ["sit", 0, { strokedFrom: 0 }, 0],
  ];
  for (const trust of ["strange", "friend"] as const) for (const [mode, speed, more, floats] of clips) {
    c.settle();
    for (let i = 0; i < 50; i++) {
      c.update(0.05, mode, speed, { trust, ...more });
      const y = lowest(dog);
      expect(y, `${trust} ${mode} ${i}`).toBeGreaterThan(-0.08);
      expect(y, `${trust} ${mode} ${i}`).toBeLessThan(floats + 0.05);
    }
  }
  for (const deed of ["barked", "came", "came_ashore"] as const) for (let age = 0; age < 1.5; age += 0.05) {
    c.update(0.05, "watch", 0, { trust: "friend", done: did(deed, age) });
    expect(lowest(dog), `${deed} ${age}`).toBeGreaterThan(-0.13);
  }
});

test.each(["animal.sheep", "animal.rabbit", "animal.hen"])("%s stays on the ground in every clip and turns no part inside out", async (name) => {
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

test("a hen runs from a speed at which a sheep still walks, and keeps step", async () => {
  const model = await load("animal.hen"), hen = model.controller("ent_000121", "animal.hen");
  for (const [mode, speed, clip] of [["graze", 0, "graze"], ["walk", 0.5, "walk"], ["flee", 1.8, "run"], ["rest", 0, "rest"], ["sleep", 0, "sleep"], ["flee", 0, "idle"]] as const) {
    hen.update(1 / 60, mode, speed);
    expect(hen.current, mode).toBe(clip);
  }
  const sheep = (await load("animal.hen")).controller("ent_000121", "animal.sheep");
  sheep.update(1 / 60, "walk", 1.3);
  hen.update(1 / 60, "walk", 1.3);
  expect([sheep.current, hen.current]).toEqual(["walk", "run"]);
});
