import { comparePlantKeys } from "@symbios/contracts";
import type {
  ActionKind,
  ActionParams,
  BlockPos,
  DecisionProposal,
  DecisionRequest,
  EntityId,
  Observation,
  ObservedBlocks,
  ObservedScenery,
  Vec3,
} from "@symbios/contracts";
import { cellCentre, sameCell } from "./blocks.ts";
import type { Clock, MindProvider } from "./provider.ts";

/** Need levels below these trigger the matching behaviour. */
export const RULE_THRESHOLDS = { hydration: 0.35, satiety: 0.35, energy: 0.25 } as const;

const IDLE_WAIT_MILLIS = 5_000;

/** The island's reach for dig, build_block, gather and clear. The mind reads no manifest. */
const REACH_METERS = 2.5;

/** How close a walk toward material must end: its block is then within reach. */
const MATERIAL_ARRIVE_METERS = 2;

/** North (−Z), east (+X), south (+Z), west (−X): ADR 0003. */
const CARDINALS: readonly BlockPos[] = [
  { x: 0, y: 0, z: -1 },
  { x: 1, y: 0, z: 0 },
  { x: 0, y: 0, z: 1 },
  { x: -1, y: 0, z: 0 },
];

/**
 * Deterministic needs-driven fallback. It is the cognition used when no
 * budget is granted, when inference fails, and in tests. Same request in,
 * same actions out (latency aside).
 */
export class RuleBasedMindProvider implements MindProvider {
  readonly name = "rule_based" as const;
  readonly #now: Clock;

  constructor(now: Clock = Date.now) {
    this.#now = now;
  }

  async decide(req: DecisionRequest): Promise<DecisionProposal> {
    const started = this.#now();
    const [actions, rationale] = plan(req.observation);
    return {
      outcome: "proposal",
      requestId: req.requestId,
      provider: "rule_based",
      actions,
      goalChanges: [],
      memoryWrites: [],
      rationale,
      usage: { attempts: [] },
      latencyMillis: Math.max(0, this.#now() - started),
    };
  }
}

/**
 * Needs first, then work, then idling. Every branch proposes only kinds that
 * observation.availableActions lists: Go refuses any other kind.
 */
function plan(obs: Observation): [ActionParams[], string] {
  const needs = obs.self.body.needs;
  if (needs.hydration < RULE_THRESHOLDS.hydration) {
    const step = seek(obs, "drink", (target) => ({ kind: "drink", targetEntityId: target }));
    if (step) return [step, "Thirsty: heading for water."];
  }
  if (needs.satiety < RULE_THRESHOLDS.satiety) {
    const food = obs.self.inventory?.items.find((i) => i.itemType.startsWith("food.") && i.quantity > 0);
    if (food && available(obs, "eat")) {
      return [[{ kind: "eat", itemType: food.itemType }], `Hungry: eating ${food.itemType} from inventory.`];
    }
    const step = seek(obs, "eat", (target) => ({ kind: "eat", targetEntityId: target }));
    if (step) return [step, "Hungry: heading for food."];
  }
  if (needs.energy < RULE_THRESHOLDS.energy && available(obs, "sleep")) {
    return [[{ kind: "sleep" }], "Exhausted: sleeping."];
  }
  const job = work(obs);
  if (job) return job;
  if (available(obs, "wait")) {
    return [[{ kind: "wait", durationMillis: IDLE_WAIT_MILLIS }], "No urgent need; waiting."];
  }
  return [[], "Nothing I can do here; keeping my current activity."];
}

/**
 * Work once no need applies (I9): build with a carried block beside itself,
 * else gather, dig or clear something within reach (non-destructive first),
 * else walk toward the nearest diggable material.
 */
function work(obs: Observation): [ActionParams[], string] | undefined {
  const blocks = obs.blocks;
  const support = { ...blocks.cell, y: blocks.cell.y - 1 };
  const solid = (b: BlockPos) => blocks.nearby.some((n) => sameCell(n.b, b));
  // nearby lists blocks only, so props and entities are guessed from their
  // pivot positions: a heuristic that keeps the plan from repeating an edit Go
  // would refuse (placement_blocked, would_unsupport). Go stays the authority.
  const props = obs.scenery.map((s) => cellOf(blocks, s.position));
  const occupied = [...props, ...obs.visibleEntities.map((e) => cellOf(blocks, e.position))];
  const taken = (b: BlockPos) =>
    occupied.some((c) => sameCell(c, b)) || props.some((c) => sameCell({ ...c, y: c.y + 1 }, b));
  const bearing = (b: BlockPos) => occupied.some((c) => sameCell({ ...c, y: c.y - 1 }, b));

  const item = blocks.placeable[0];
  if (item !== undefined && available(obs, "build_block")) {
    for (const d of CARDINALS) {
      const cell = { x: blocks.cell.x + d.x, y: blocks.cell.y, z: blocks.cell.z + d.z };
      if (!solid(cell) && !taken(cell) && solid({ ...cell, y: cell.y - 1 })) {
        return [[{ kind: "build_block", itemType: item, cell }], `Building ${item} beside me.`];
      }
    }
  }
  if (available(obs, "gather")) {
    const product = (s: ObservedScenery) => s.products?.find((p) => p.fill !== "empty");
    const s = reachable(obs, (s) => {
      if (!s.gatherable) return false;
      if (s.stage === undefined && s.products === undefined) return true;
      return product(s) !== undefined;
    });
    if (s) {
      // Go lists only obtainable products, not every choice the species supports.
      const itemType = product(s)?.itemType;
      return [[{ kind: "gather", sceneryId: s.id, ...(itemType ? { itemType } : {}) }], `Gathering from the ${s.kind} beside me.`];
    }
  }
  if (available(obs, "dig")) {
    const diggable = new Set(blocks.nearest.map((m) => m.material));
    const target = blocks.nearby.find((n) => diggable.has(n.material) && !sameCell(n.b, support) && !bearing(n.b));
    if (target) return [[{ kind: "dig", cell: target.b }], `Digging the ${target.material} beside me.`];
  }
  if (available(obs, "clear")) {
    const s = reachable(obs, (s) => s.clearable);
    if (s) return [[{ kind: "clear", sceneryId: s.id }], `Clearing the ${s.kind} beside me.`];
  }
  if (available(obs, "move_to")) {
    const m = blocks.nearest.find((m) => !sameCell(m.b, support));
    if (m) {
      const centre = cellCentre(blocks, m.b);
      const top = { ...centre, y: centre.y + blocks.blockMeters / 2 };
      return [
        [{ kind: "move_to", position: top, arriveWithinMeters: MATERIAL_ARRIVE_METERS }],
        `Walking toward ${m.material} to dig.`,
      ];
    }
  }
  return undefined;
}

/** The cell holding position p. */
function cellOf(blocks: ObservedBlocks, p: Vec3): BlockPos {
  const m = blocks.blockMeters;
  return {
    x: Math.floor((p.x - blocks.origin.x) / m),
    y: Math.floor((p.y - blocks.origin.y) / m),
    z: Math.floor((p.z - blocks.origin.z) / m),
  };
}

/** The nearest matching scenery whose pivot is within reach; ties break on id. */
function reachable(obs: Observation, match: (s: ObservedScenery) => boolean): ObservedScenery | undefined {
  const from = obs.self.transform.position;
  return obs.scenery
    .filter((s) => match(s) && dist2(from, s.position) <= REACH_METERS * REACH_METERS)
    .sort((a, b) => dist2(from, a.position) - dist2(from, b.position) || comparePlantKeys(a.id, b.id))[0];
}

function dist2(a: Vec3, b: Vec3): number {
  const dx = a.x - b.x;
  const dy = a.y - b.y;
  const dz = a.z - b.z;
  return dx * dx + dy * dy + dz * dz;
}

function available(obs: Observation, kind: ActionKind) {
  return obs.availableActions.find((a) => a.kind === kind);
}

/**
 * When the runtime offers kind: use it on the nearest valid target, or, when
 * it lists no target yet, walk to the nearest visible entity that affords it.
 */
function seek(obs: Observation, kind: ActionKind, act: (target: EntityId) => ActionParams): ActionParams[] | undefined {
  const direct = available(obs, kind);
  if (!direct) return undefined;
  if (direct.targetEntityIds.length > 0) {
    return [act(nearest(obs, direct.targetEntityIds) ?? direct.targetEntityIds[0]!)];
  }
  const move = available(obs, "move_to");
  if (!move) return undefined;
  const candidates = obs.visibleEntities
    .filter((e) => e.affordances.includes(kind) && move.targetEntityIds.includes(e.entityId))
    .map((e) => e.entityId);
  const target = nearest(obs, candidates);
  if (target === undefined) return undefined;
  return [{ kind: "move_to", targetEntityId: target, arriveWithinMeters: 1 }, act(target)];
}

/** Nearest by reported distance; ties break on entity id for determinism. */
function nearest(obs: Observation, ids: readonly EntityId[]): EntityId | undefined {
  return obs.visibleEntities
    .filter((e) => ids.includes(e.entityId))
    .sort((a, b) => a.distanceMeters - b.distanceMeters || (a.entityId < b.entityId ? -1 : 1))[0]?.entityId;
}
