import type { Entity, RestorationRule, Slug, Vec3, WorldEvent } from "@symbios/contracts";
import { going, type Pretends } from "./pretend-dog.ts";

/**
 * `beacon=lit` on the development server, over a recording: a made-up lighthouse and four made-up hens to look at,
 * for no recording has them yet. Like the dog of pretend-dog.ts they are put into the page's own copy of the
 * world after every message. The hour is `seek`'s: `?stream=day&seek=470&beacon=lit` is at night.
 *
 *   ruin, base, tower, room, lit   the lighthouse at each of its stages
 *   build                          somebody brings something every other second, and a stage is done every 7 seconds
 *
 * The hens and an egg are by the garden (`view=hens` and `spot=x,z`), and the creature has two worn tools.
 */

type Scene = "ruin" | "base" | "tower" | "room" | "lit" | "build";
const STAGES: readonly Scene[] = ["ruin", "base", "tower", "room", "lit"];
const CREATURE = "ent_000001", LIGHTHOUSE = "ent_lighthouse", AT: Vec3 = { x: 91.5, y: 5, z: 60.5 };
/** Seconds for a stage of the scene that builds, and how often something is brought in it. */
export const STAGE_SECONDS = 7;
const BRINGS = 3;

/** Where hens are at a moment, around the middle of their place. */
export function hensAt(t: number): (ReturnType<typeof going> & { mode: "graze" | "walk" | "watch" | "rest" | "flee" })[] {
  const round = 24;
  const hen = (i: number, a: readonly [number, number], b: readonly [number, number], still: "graze" | "rest") => {
    const s = (t + i * 7.3) % round;
    if (s < 12) {
      const g = going(s, 7, a, b, 0.5);
      return { ...g, mode: g.speed ? "walk" as const : s > 5.6 && s < 7 ? "watch" as const : still };
    }
    const g = going(s, 18, b, a, i === 1 ? 1.8 : 0.5);
    return { ...g, mode: g.speed ? (i === 1 ? "flee" as const : "walk" as const) : "graze" as const };
  };
  return [hen(0, [-0.6, -1.3], [0.9, -0.2], "graze"), hen(1, [1.3, -0.9], [-0.7, 0.6], "graze"), hen(2, [-1.6, 0.4], [-0.4, 1.4], "rest"), hen(3, [0.9, 1.4], [2, 0.2], "graze")];
}

export function pretendBeacon(wanted: string | null, spot: readonly [number, number], rule: RestorationRule | undefined, from = 0): Pretends | undefined {
  const scene = [...STAGES, "build" as const].find((s) => s === wanted);
  if (!scene || !rule) return undefined;
  const stages = rule.stages.length - 1;
  let began: number | undefined, last = -1, told = -1, seq = 9_500_000;
  return (store, place, into) => {
    if (!store.entities.size) return undefined;
    began ??= store.simMillis - from * 1000;
    const t = (store.simMillis - began) / 1000;
    const step = scene === "build" ? Math.floor(t / STAGE_SECONDS) % (stages + 1) : STAGES.indexOf(scene);
    const { assetId, wants } = rule.stages[step]!;
    // While it is built, each thing that was brought is no longer wanted.
    const part = scene === "build" ? Math.min(wants.length - 1, Math.floor((t % STAGE_SECONDS) / BRINGS)) : 0;
    const restoration = { stage: step, stages, wants: wants.slice(Math.max(0, part)) };
    const moved: Entity[] = [
      { id: LIGHTHOUSE, kind: "structure", assetId, label: rule.label, transform: { position: AT, yaw: 0 }, affordances: ["inspect", "put_in"], restoration },
      ...hensAt(t).map(({ x, z, yaw, mode }, i): Entity => ({
        id: `ent_00012${i + 1}`, kind: "animal", assetId: "animal.hen", label: "hen", transform: { position: { x: spot[0] + x, y: place.floor(spot[0] + x, spot[1] + z), z: spot[1] + z }, yaw }, animal: { species: "animal.hen", mode },
      })),
    ];
    const egg = { x: spot[0] + 0.25, z: spot[1] + 0.25 }, item: Slug = "food.egg";
    moved.push({ id: "ent_pretendegg", kind: "prop", assetId: "curio.egg", placedItemType: item, transform: { position: { ...egg, y: place.floor(egg.x, egg.z) }, yaw: 0.4 } });
    const pip = store.entities.get(CREATURE);
    if (pip?.creature) pip.creature.wear = [{ itemType: "tool.axe", used: 24, lasts: 40 }, { itemType: "tool.knife", used: 28, lasts: 30 }];
    for (const e of moved) store.entities.set(e.id, e);
    if (store.simMillis !== last) into(moved.filter((e) => e.animal), 0.5);
    last = store.simMillis;
    if (scene === "build") {
      const n = Math.floor(t / STAGE_SECONDS) * 10 + (part < 0 ? 0 : part);
      if (n !== told && told >= 0 && !(step === 0 && part === 0)) {
        const event: WorldEvent = { seq: seq++, worldId: store.worldId ?? "wld_island", tick: store.tick, simMillis: store.simMillis, wallUnixMillis: 0, actorId: CREATURE, subjectIds: [LIGHTHOUSE],
          payload: { type: "restoration", entityId: LIGHTHOUSE, restoration, assetId, done: part <= 0 } };
        store.applyEvent(event);
      }
      told = n;
    }
    return t;
  };
}
