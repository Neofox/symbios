import type {
  ActionKind,
  ActionParams,
  DecisionProposal,
  DecisionRequest,
  EntityId,
  Observation,
} from "@symbios/contracts";
import type { Clock, MindProvider } from "./provider.ts";

/** Need levels below these trigger the matching behaviour. */
export const RULE_THRESHOLDS = { hydration: 0.35, satiety: 0.35, energy: 0.25 } as const;

const IDLE_WAIT_MILLIS = 5_000;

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
  return [[{ kind: "wait", durationMillis: IDLE_WAIT_MILLIS }], "No urgent need; waiting."];
}

function available(obs: Observation, kind: ActionKind) {
  return obs.availableActions.find((a) => a.kind === kind);
}

/**
 * Use the action on the nearest valid target when the runtime offers it;
 * otherwise walk to the nearest visible entity that affords it.
 */
function seek(obs: Observation, kind: ActionKind, act: (target: EntityId) => ActionParams): ActionParams[] | undefined {
  const direct = available(obs, kind);
  if (direct && direct.targetEntityIds.length > 0) {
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
