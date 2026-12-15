import type {
  Activity,
  Entity,
  EntityDelta,
  Environment,
  RuntimeStatus,
  Vec3,
  WorldEvent,
  WorldSnapshot,
} from "@symbios/contracts";

/**
 * Observer-side projection of the authoritative world: the last snapshot plus
 * every delta applied in order (ADR 0005). It holds data and never simulates:
 * nothing here advances needs, growth or actions. Renderers read it; panels
 * may share it.
 */
export class WorldStore {
  readonly entities = new Map<string, Entity>();
  environment: Environment | undefined;
  status: RuntimeStatus | undefined;
  worldId: string | undefined;
  epoch: string | undefined;
  revision: number | undefined;
  tick = 0;
  simMillis = 0;
  /** Durable events applied in seq order (bounded ring for the HUD). */
  readonly recentEvents: WorldEvent[] = [];
  readonly maxRecentEvents: number;

  constructor(maxRecentEvents = 32) {
    this.maxRecentEvents = maxRecentEvents;
  }

  // A driver used without BlockSync retains immediate entity semantics.
  #plants: Map<string, Entity> | undefined;

  stagePlants(): void {
    this.#plants = new Map();
  }

  /** Capture this exact projection: more deltas can arrive while HTTP catches up. */
  plantProjection(): ReadonlyMap<string, Entity> {
    return new Map(this.#plants);
  }

  publishPlants(plants: ReadonlyMap<string, Entity>): void {
    for (const [id, e] of this.entities) if (e.growth) this.entities.delete(id);
    for (const [id, e] of plants) this.entities.set(id, e);
  }

  #upsert(e: Entity): void {
    const target = e.growth && this.#plants ? this.#plants : this.entities;
    target.set(e.id, structuredClone(e));
  }

  applySnapshot(s: WorldSnapshot): void {
    this.#plants?.clear();
    for (const [id, e] of this.entities) if (!this.#plants || !e.growth) this.entities.delete(id);
    for (const e of s.entities) this.#upsert(e);
    this.environment = structuredClone(s.environment);
    this.status = structuredClone(s.status);
    this.worldId = s.worldId;
    this.epoch = s.epoch;
    this.revision = s.revision;
    this.tick = s.tick;
    this.simMillis = s.simMillis;
  }

  /** Applies upserts, then poses, then removals (ADR 0005 rule 2). */
  applyDelta(d: EntityDelta): void {
    for (const e of d.upserts ?? []) this.#upsert(e);
    for (const p of d.poses ?? []) {
      const staged = this.#plants?.get(p.entityId);
      const e = staged ? { ...staged } : this.entities.get(p.entityId);
      if (staged && e) this.#plants!.set(p.entityId, e);
      if (!e) continue;
      e.transform = structuredClone(p.transform);
      if (p.activity) e.activity = structuredClone(p.activity);
      else delete e.activity;
    }
    for (const id of d.removals ?? []) {
      if (!this.#plants?.delete(id)) this.entities.delete(id);
    }
    if (d.environment) this.environment = structuredClone(d.environment);
    if (d.status) this.status = structuredClone(d.status);
    this.revision = d.revision;
    this.tick = d.tick;
    this.simMillis = d.simMillis;
  }

  /** A resolved position (e.g. the chosen water cell) takes precedence
   * over a marker pivot, which can be on a different part of the bank. */
  targetPosition(activity: Activity, poses?: ReadonlyMap<string, Vec3>): Vec3 | undefined {
    const id = activity.targetEntityId;
    return activity.targetPosition ?? (id ? poses?.get(id) ?? this.entities.get(id)?.transform.position : undefined);
  }

  applyEvent(e: WorldEvent): void {
    this.recentEvents.push(e);
    if (this.recentEvents.length > this.maxRecentEvents) this.recentEvents.shift();
  }

  /** Entity IDs in ascending order, so iteration never depends on map order. */
  sortedIds(): string[] {
    return [...this.entities.keys()].sort();
  }
}
