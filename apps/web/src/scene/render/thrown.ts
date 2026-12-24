import type { Aabb, AnimalPrey, Slug, Vec3 } from "@symbios/contracts";
import { Box3, BufferAttribute, BufferGeometry, Group, MathUtils, Mesh, type Object3D, Vector3 } from "three";
import { VoxelGrid } from "../voxel/grid.ts";
import { meshVoxels } from "../voxel/mesher.ts";
import { buildPalette } from "../voxel/palette.ts";
import { voxelMaterial } from "./materials.ts";

/**
 * What a creature throws to an animal or for it, and what the animal carries. The world says what lies on
 * the ground for it, and where (`AnimalBody.after`), in the moment in which the paw lets go. The way there
 * is the viewer's: a short arc from the paw, a hop, and it lies. When the animal lays something before a
 * creature, that goes from its mouth into the paw. Cosmetic only.
 */

/** Seconds of a flight over so many metres, and how high it goes over the straight way. */
export const flightSeconds = (metres: number): number => MathUtils.clamp(0.4 + 0.055 * metres, 0.42, 0.95);
const lob = (metres: number) => 0.3 + 0.15 * metres;
/** After it came down it hops once: for so many seconds and so many metres high. */
const HOP = 0.26, HOPS = 0.13;

/** Where a thing is `seconds` after the paw let go of it, and how far it has turned over. Then it lies. */
export function flightAt(from: Vec3, to: Vec3, seconds: number, out: Vector3): { turns: number; lies: boolean } {
  const far = Math.hypot(to.x - from.x, to.z - from.z), lasts = flightSeconds(far), t = Math.min(1, seconds / lasts);
  const hop = MathUtils.clamp((seconds - lasts) / HOP, 0, 1);
  out.set(MathUtils.lerp(from.x, to.x, t), MathUtils.lerp(from.y, to.y, t) + 4 * lob(far) * t * (1 - t) + 4 * HOPS * hop * (1 - hop), MathUtils.lerp(from.z, to.z, t));
  // It comes down the right way up.
  return { turns: Math.max(1, Math.round(lasts * 2.4)) * t, lies: hop === 1 };
}

/** Metres of a mouth: nothing in it is longer or thicker, but for a stick, which stands out at both sides. */
const LONG = 0.72, THICK = 0.22;
/** A twig is drawn larger than in a paw, or nobody would see it from afar. */
const LARGER = 1.2;

/** How a thing lies between the teeth: its longest side across, and small enough. */
export function inMouth({ min, max }: Aabb): { turn: "none" | "y" | "z"; scale: number } {
  const x = max.x - min.x, y = max.y - min.y, z = max.z - min.z;
  const turn = x >= y && x >= z ? "none" : z >= y ? "y" : "z";
  const long = Math.max(x, y, z), thick = x + y + z - long - Math.min(x, y, z);
  return { turn, scale: Math.min(LARGER, LONG / long, Math.max(0.5, THICK / thick)) };
}

/** Food that has no model of its own is a bite with a lighter top: what it is made of, and what is on it. */
const BITES: Readonly<Record<Slug, readonly [string, string]>> = {
  "food.apple": ["#bd4735", "#d8705a"], "food.baked_apple": ["#9c5a35", "#c98652"], "food.bread": ["#b07a40", "#dcb273"], "food.pie": ["#c08a4a", "#a2455a"],
  "food.pancake": ["#c99348", "#ecc681"], "food.fish_soup": ["#7d5a3c", "#e0c08a"], "food.mushroom_soup": ["#7d5a3c", "#b79a72"],
};
const PLAIN = ["#9b6c48", "#c49a66"] as const;
const bites = new Map<string, BufferGeometry>();

function bite(slug: Slug): BufferGeometry {
  const made = bites.get(slug);
  if (made) return made;
  const [crust, top] = BITES[slug] ?? PLAIN;
  const paints = buildPalette({ paletteId: "palette.bite", version: 1, colors: [{ name: "crust", hex: crust }, { name: "top", hex: top }] });
  const grid = new VoxelGrid(5, 3, 5);
  for (let x = 0; x < 5; x++) for (let z = 0; z < 5; z++) {
    const corner = (x === 0 || x === 4) && (z === 0 || z === 4), edge = x === 0 || x === 4 || z === 0 || z === 4;
    if (!corner) for (let y = 0; y < 2; y++) grid.set(x, y, z, paints.index("crust"));
    if (!edge) grid.set(x, 2, z, paints.index("top"));
  }
  const { positions, colors, indices } = meshVoxels(grid, paints, { voxelSize: 1 / 20, pivotVoxel: [2.5, 0, 2.5] });
  const g = new BufferGeometry().setAttribute("position", new BufferAttribute(positions, 3)).setAttribute("color", new BufferAttribute(colors, 3)).setIndex(new BufferAttribute(indices, 1));
  bites.set(slug, g);
  return g;
}

/** A bite of food that has no model. */
export function biteOf(slug: Slug): Mesh {
  const mesh = new Mesh(bite(slug), voxelMaterial({ fx: false }));
  mesh.castShadow = mesh.receiveShadow = true;
  return mesh;
}

/** Sets a model on the middle of its underside, so that it lies on the ground wherever its own pivot is. */
function laid(model: Object3D): Object3D {
  const box = new Box3().setFromObject(model), middle = box.getCenter(new Vector3());
  model.position.sub(middle.setY(box.min.y));
  const holder = new Group();
  holder.add(model);
  return holder;
}

/** Seconds in which it is all eaten, and what is left of it then for the last gulp. */
const EATEN = 3.6, LEFT = 0.25;
/** Seconds from the animal's mouth into a paw. */
const GIVEN = 0.38;

/** Everything that flies or lies on account of one animal. */
export class Thrown {
  readonly group = new Group();
  readonly #model: (slug: Slug) => Promise<Object3D>;
  /** What lies there for it, or is on its way. */
  #prey: { key: string; to: Vector3; way: number; since: number; from: Vector3 | undefined; eaten: number; node: Object3D | undefined; lies: boolean } | undefined;
  /** What goes from its mouth into a paw. */
  #gift: { since: number; from: Vector3; node: Object3D | undefined } | undefined;
  readonly #at = new Vector3();
  #count = 0;

  constructor(model: (slug: Slug) => Promise<Object3D>) {
    this.group.name = "thrown";
    this.#model = model;
  }

  /** After a seek: nothing is in the air. */
  settle(): void {
    if (this.#prey) this.#prey.from = undefined;
    this.#drop(this.#gift);
    this.#gift = undefined;
  }

  /**
   * Draws the world at `now` in simulated milliseconds. `hand` is where a paw has just let go of it, if one is known to,
   * and `nose` the ground before the animal's nose, if it eats. Returns whether something that lies there changed.
   */
  update(after: AnimalPrey | undefined, now: number, seconds: number, hand: (() => Vector3 | undefined) | undefined, nose: Vector3 | undefined): boolean {
    const key = after && `${after.itemType} ${after.position.x} ${after.position.y} ${after.position.z}`;
    let changed = false;
    if (key !== this.#prey?.key) {
      changed = this.#prey !== undefined;
      this.#drop(this.#prey);
      this.#prey = after && key ? { key, to: new Vector3(after.position.x, after.position.y, after.position.z), way: this.#count++ * 2.4, since: now, from: hand?.()?.clone(), eaten: 0, node: undefined, lies: false } : undefined;
      const prey = this.#prey;
      if (prey) void this.#model(after!.itemType).then((o) => {
        if (this.#prey !== prey) return;
        this.group.add((prey.node = laid(o)));
      });
    }
    const p = this.#prey;
    if (p?.node) {
      const flight = p.from && flightAt(p.from, p.to, (now - p.since) / 1000, this.#at);
      if (!flight) this.#at.copy(p.to);
      p.eaten = nose ? p.eaten + seconds : 0;
      // It pushes its food along with its nose, and then there is less and less of it.
      if (nose) this.#at.lerp(nose, MathUtils.smoothstep(p.eaten, 0, 0.35));
      p.node.position.copy(this.#at);
      p.node.rotation.set(flight && !flight.lies ? flight.turns * Math.PI * 2 : 0, p.way, 0, "YXZ");
      p.node.scale.setScalar(1 - (1 - LEFT) * Math.min(1, p.eaten / EATEN));
      const lies = !flight || flight.lies;
      changed ||= lies !== p.lies || nose !== undefined;
      p.lies = lies;
    }
    return changed;
  }

  /** The animal lays something before a creature. */
  give(slug: Slug, from: Vector3, now: number): void {
    this.#drop(this.#gift);
    const gift = this.#gift = { since: now, from: from.clone(), node: undefined as Object3D | undefined };
    void this.#model(slug).then((o) => {
      if (this.#gift !== gift) return;
      this.group.add((gift.node = laid(o)));
      gift.node.visible = false;
    });
  }

  /** `hand` is the paw that takes it, wherever that is by now. */
  handOver(now: number, hand: Vector3 | undefined): void {
    const g = this.#gift;
    if (!g) return;
    const t = (now - g.since) / 1000 / GIVEN;
    if (t >= 1 || t < 0 || !hand) {
      this.#drop(g);
      this.#gift = undefined;
    } else if (g.node) {
      g.node.visible = true;
      g.node.position.lerpVectors(g.from, hand, t).y += 0.6 * t * (1 - t);
      g.node.rotation.y = 3 * t;
      g.node.scale.setScalar(1 - 0.5 * MathUtils.smoothstep(t, 0.7, 1));
    }
  }

  #drop(thing: { node: Object3D | undefined } | undefined): void {
    if (thing?.node) this.group.remove(thing.node);
  }

  dispose(): void {
    this.#prey = this.#gift = undefined;
    this.group.removeFromParent();
  }
}
