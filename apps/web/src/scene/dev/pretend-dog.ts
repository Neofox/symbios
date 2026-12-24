import type { Activity, AnimalDeedEvent, AnimalHandling, AnimalMode, AnimalPrey, AnimalTrust, Entity, Slug, Vec3, WorldEvent } from "@symbios/contracts";
import type { WorldStore } from "../stream/world-store.ts";

/**
 * `dog=play` on the development server, over a recording: a made-up dog to look at, for no recording has
 * one yet. It is put into the page's own copy of the world after every message, so nothing of it reaches
 * the world. `spot=x,z` is where it happens, and `dogfrom=<seconds>` where in it to begin.
 *
 *   play    it shakes itself, barks, is called, fed, stroked, sent after a stick and named, and then over again
 *   poses   one dog for each thing that a dog does, in a row
 *   finds   one dog for each thing that a dog brings
 *   moods   three dogs: a strange one, one that is used to the creature, and a friend
 *   fire    a friend that lies by a campfire beside the creature
 *   run     a dog that gallops round in a ring with a stick in its mouth
 *   walk    a dog that walks to and fro through the place, past the creature
 *   door    a dog that comes in through a door and goes out again: `spot=-10,8.25,7` is the cottage's, with its height
 */

type Scene = "play" | "poses" | "finds" | "moods" | "fire" | "run" | "walk" | "door";
const SCENES: readonly Scene[] = ["play", "poses", "finds", "moods", "fire", "run", "walk", "door"];
const CREATURE = "ent_000001", DOG = "ent_pretenddog";
/** The ticks of the made-up world are the recording's. */
const STEP = 100;

interface Placed {
  x: number;
  z: number;
  yaw: number;
  speed?: number;
}
interface Moment {
  dogs: (Placed & { id?: string; mode: AnimalMode; trust: AnimalTrust; name?: string; carries?: Slug; after?: { itemType: Slug; x: number; z: number } })[];
  creature?: Placed & { how?: AnimalHandling; since?: number; held?: Slug; rests?: boolean };
  /** Whatever happened by now in this round, by its second. */
  deeds?: readonly (readonly [number, Omit<AnimalDeedEvent, "type" | "animalId">])[];
  /** Seconds of a round. */
  round?: number;
  fire?: boolean;
}

/** From `a` to `b` in the seconds from `t0`, at so many metres a second, facing the way. */
export function going(t: number, t0: number, a: readonly [number, number], b: readonly [number, number], speed: number): Placed & { there: boolean } {
  const far = Math.hypot(b[0] - a[0], b[1] - a[1]), f = Math.min(1, Math.max(0, ((t - t0) * speed) / far));
  return { x: a[0] + (b[0] - a[0]) * f, z: a[1] + (b[1] - a[1]) * f, yaw: Math.atan2(b[0] - a[0], b[1] - a[1]), speed: f > 0 && f < 1 ? speed : 0, there: f === 1 };
}

const BEFORE: readonly [number, number] = [0, 1.6], FAR: readonly [number, number] = [-1.5, 9.5], STICK: readonly [number, number] = [5.2, 5.4];

/** The creature stands in the middle and looks to +z. */
export function playAt(seconds: number): Moment {
  const round = 36, t = seconds % round;
  const deeds: Moment["deeds"] = [
    [0.2, { deed: "came_ashore" }], [1.9, { deed: "barked" }], [5.4, { deed: "came", creatureId: CREATURE }], [13.6, { deed: "ate", creatureId: CREATURE, itemType: "food.fish" }],
    [18, { deed: "enjoyed", creatureId: CREATURE }], [26.6, { deed: "fetched", creatureId: CREATURE, itemType: "material.twig" }],
    [30, { deed: "named", creatureId: CREATURE, name: "Biscuit" }], [30.2, { deed: "grew_closer", creatureId: CREATURE, trust: "friend" }],
  ];
  const acts: [AnimalHandling, number, number, Slug?][] = [["call", 2, 1], ["feed", 7.5, 1.5, "food.fish"], ["stroke", 15, 3], ["throw", 20.5, 1.5, "material.twig"], ["name", 29, 1]];
  const now = acts.find(([, from, lasts]) => t >= from && t < from + lasts);
  const creature = { x: 0, z: 0, yaw: 0, ...(now ? { how: now[0], since: seconds - (t - now[1]), ...(now[3] ? { held: now[3] } : {}) } : {}) };
  const base = { trust: (t < 30.2 ? "used_to_it" : "friend") as AnimalTrust, ...(t >= 30 ? { name: "Biscuit" } : {}) };
  const toIt = Math.PI;
  const dog = (() => {
    if (t < 3) return { x: FAR[0], z: FAR[1], yaw: 3.0, mode: "watch" as const };
    if (t < 5.4) {
      const g = going(t, 3, FAR, BEFORE, 3.6);
      return { ...g, mode: g.there ? "watch" as const : "run" as const };
    }
    const here = { x: BEFORE[0], z: BEFORE[1], yaw: toIt };
    if (t < 9) return { ...here, mode: "sit" as const };
    if (t < 9.5) return { ...here, mode: "watch" as const, after: { itemType: "food.fish", x: here.x, z: here.z } };
    if (t < 13.6) return { ...here, mode: "eat" as const, after: { itemType: "food.fish", x: here.x, z: here.z } };
    if (t < 22) return { ...here, mode: "sit" as const };
    if (t < 22.5) return { ...here, mode: "watch" as const, after: { itemType: "material.twig", x: STICK[0], z: STICK[1] } };
    if (t < 26.6) {
      const out = going(t, 22.5, BEFORE, STICK, 3.6);
      if (!out.there) return { ...out, mode: "run" as const, after: { itemType: "material.twig", x: STICK[0], z: STICK[1] } };
      const back = going(t, 24.7, STICK, BEFORE, 3.6);
      return { ...back, mode: back.there || !back.speed ? "watch" as const : "run" as const, carries: "material.twig" };
    }
    return { ...here, mode: t < 34 ? "sit" as const : "watch" as const };
  })();
  return { round, deeds, creature, dogs: [{ ...dog, ...base }] };
}

const POSES: readonly [AnimalMode, AnimalTrust, Slug?][] = [
  ["watch", "used_to_it"], ["sit", "friend"], ["rest", "friend"], ["sleep", "friend"], ["eat", "used_to_it"], ["watch", "friend", "material.twig"], ["sit", "friend", "curio.pine_cone"], ["watch", "strange"],
];

function sceneAt(scene: Scene, t: number): Moment {
  switch (scene) {
    case "play":
      return playAt(t);
    case "poses":
      return { dogs: POSES.map(([mode, trust, carries], i) => ({ id: `${DOG}${i}`, x: (i % 4) * 2 - 3, z: Math.floor(i / 4) * 2.4 - 1.1, yaw: 0.5, mode, trust, ...(carries ? { carries } : {}), ...(mode === "eat" ? { after: { itemType: "food.berry", x: (i % 4) * 2 - 3, z: Math.floor(i / 4) * 2.4 - 1.1 } } : {}) })), creature: { x: -5, z: -1, yaw: 0.5 } };
    case "finds":
      return { dogs: ["material.twig", "curio.pine_cone", "curio.feather", "curio.pebble", "curio.shell", "curio.driftwood"].map((carries, i) => ({ id: `${DOG}${i}`, x: (i % 3) * 1.6 - 1.6, z: Math.floor(i / 3) * 1.8 - 0.6, yaw: 0.35, mode: "sit" as const, trust: "friend" as const, carries })) };
    case "moods":
      return { dogs: (["strange", "used_to_it", "friend"] as const).map((trust, i) => ({ id: `${DOG}${i}`, x: i * 2.3 - 2.3, z: 0, yaw: 1.05, mode: "watch" as const, trust })), creature: { x: 4.6, z: 0.6, yaw: -1.2 } };
    case "fire":
      return { fire: true, dogs: [{ x: 1.55, z: 0.25, yaw: -1.2, mode: t % 60 < 40 ? "rest" : "sleep", trust: "friend", name: "Biscuit" }], creature: { x: -1.6, z: 0.1, yaw: 1.57, rests: true } };
    case "run": {
      const r = 4, a = (t * 3.6) / r;
      return { dogs: [{ x: Math.cos(a) * r, z: -Math.sin(a) * r, yaw: Math.atan2(-Math.sin(a), -Math.cos(a)), speed: 3.6, mode: "run", trust: "friend", carries: "material.twig" }], creature: { x: 0, z: 0, yaw: 0.6 } };
    }
    case "door":
      return { dogs: [throughDoor(t)], creature: { x: 0.9, z: 2.6, yaw: -2.88 } };
    case "walk": {
      const lasts = 9, there = Math.floor(t / lasts) % 2 === 0, a = [-4, 1.6] as const, b = [4, 1.6] as const;
      return { dogs: [{ ...going(t % lasts, 0.5, there ? a : b, there ? b : a, 1.1), mode: "walk", trust: "friend" }], creature: { x: 0, z: 0, yaw: 0.6 } };
    }
  }
}

/** In by the door, which is at the middle of the place, a while on its rump in the room, and out again. */
function throughDoor(t: number): Moment["dogs"][number] {
  const way: readonly (readonly [number, number])[] = [[0.25, -3.6], [0.25, 0.6], [0.7, 1.4]];
  const s = t % 22, out = s >= 12, [a, b, c] = out ? [way[2]!, way[1]!, way[0]!] : [way[0]!, way[1]!, way[2]!];
  const first = going(s, out ? 12 : 1, a, b, 1.1), next = going(s, (out ? 12 : 1) + Math.hypot(b[0] - a[0], b[1] - a[1]) / 1.1, b, c, 1.1), now = first.there ? next : first;
  return { ...now, mode: now.speed ? "walk" : !out && s > 6 ? "sit" : "watch", trust: "friend", name: "Biscuit" };
}

export interface PretendedPlace {
  /** The ground's height in a column. */
  floor(x: number, z: number): number;
  /** The place on the grid of blocks for an object of one block, in the middle of which a point is. */
  anchor(at: Vec3): { x: number; y: number; z: number };
}

/**
 * Puts made-up things into `store` after each message and says at which second its scene is. `into` takes them as a
 * delta would bring them, with the speed of the fastest animal among them.
 */
export type Pretends = (store: WorldStore, place: PretendedPlace, into: (upserts: Entity[], speed: number) => void) => number | undefined;

/**
 * What puts the made-up dogs into `store` after each message and says at which second its scene is, or nothing
 * without a scene that is known. `into` takes them as a delta would bring them.
 */
export function pretendDog(wanted: string | null, spot: readonly [number, number], from = 0): Pretends | undefined {
  const scene = SCENES.find((s) => s === wanted);
  if (!scene) return undefined;
  let began: number | undefined, told = -1, seq = 9_000_000, last = -1;
  return (store, place, into) => {
    if (!store.entities.size) return undefined;
    began ??= store.simMillis - from * 1000;
    const t = (store.simMillis - began) / 1000, m = sceneAt(scene, t);
    const at = (p: { x: number; z: number }): Vec3 => ({ x: spot[0] + p.x, y: place.floor(spot[0] + p.x, spot[1] + p.z), z: spot[1] + p.z });
    const moved: Entity[] = [];
    let fastest = 0;
    for (const d of m.dogs) {
      const after: AnimalPrey | undefined = d.after && { itemType: d.after.itemType, position: at(d.after) };
      fastest = Math.max(fastest, d.speed ?? 0);
      moved.push({
        id: d.id ?? DOG, kind: "animal", assetId: "animal.dog", label: "dog", transform: { position: at(d), yaw: d.yaw },
        animal: { species: "animal.dog", mode: d.mode, trust: d.trust, ...(d.name ? { name: d.name } : {}), ...(d.carries ? { carries: d.carries } : {}), ...(after ? { after } : {}) },
      });
    }
    const creature = store.entities.get(CREATURE), c = m.creature;
    if (creature?.creature && c) {
      const { activity: _, creature: { heldItem: __, ...body }, ...rest } = creature;
      const does: Pick<Activity, "kind" | "how" | "targetEntityId"> | undefined = c.how ? { kind: "handle_animal", how: c.how, targetEntityId: DOG } : c.rests ? { kind: "rest" } : undefined;
      moved.push({
        ...rest, transform: { position: at(c), yaw: c.yaw }, creature: { ...body, asleep: false, ...(c.held ? { heldItem: c.held } : {}) },
        ...(does ? { activity: { commandId: `cmd_pretend${Math.round((c.since ?? 0) * 10)}`, phase: "perform", progress: 0.5, startedTick: Math.round((began + (c.since ?? 0) * 1000) / STEP), ...does } } : {}),
      });
    }
    if (m.fire) {
      const p = at({ x: 0, z: 0 });
      moved.push({
        id: "ent_pretendfire", kind: "furniture", assetId: "station.campfire", transform: { position: p, yaw: 0 }, placedItemType: "station.campfire",
        construction: { anchor: place.anchor(p), footprint: { width: 2, depth: 2 }, rotation: 0, state: "complete", progress: 1 },
        job: { recipeId: "recipe.charcoal", loadCommandId: "cmd_pretendfire", loadedTick: 0, dueTick: store.tick + 1000, state: "running" },
      });
    }
    for (const e of moved) store.entities.set(e.id, e);
    if (store.simMillis !== last) into(moved, fastest);
    last = store.simMillis;
    for (const [round, deeds] of m.deeds ? [[Math.floor(t / m.round!), m.deeds] as const] : []) {
      for (const [s, deed] of deeds) {
        const second = round * m.round! + s;
        if (second > t || second <= told || second < t - 1) continue;
        told = second;
        const event: WorldEvent = { seq: seq++, worldId: store.worldId ?? "wld_island", tick: store.tick, simMillis: began + second * 1000, wallUnixMillis: 0, subjectIds: [DOG], payload: { type: "animal_deed", animalId: DOG, ...deed } };
        store.applyEvent(event);
      }
    }
    return t;
  };
}
