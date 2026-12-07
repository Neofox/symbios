import type {
  Entity,
  EntityDelta,
  Environment,
  RuntimeStatus,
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

  applySnapshot(s: WorldSnapshot): void {
    this.entities.clear();
    for (const e of s.entities) this.entities.set(e.id, structuredClone(e));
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
    for (const e of d.upserts ?? []) this.entities.set(e.id, structuredClone(e));
    for (const p of d.poses ?? []) {
      const e = this.entities.get(p.entityId);
      if (!e) continue;
      e.transform = structuredClone(p.transform);
      if (p.activity) e.activity = structuredClone(p.activity);
      else delete e.activity;
    }
    for (const id of d.removals ?? []) this.entities.delete(id);
    if (d.environment) this.environment = structuredClone(d.environment);
    if (d.status) this.status = structuredClone(d.status);
    this.revision = d.revision;
    this.tick = d.tick;
    this.simMillis = d.simMillis;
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
