import type { BlockRules, WorldEvent } from "@symbios/contracts";
import type { BlockChange } from "./store.ts";

/**
 * The decoder BlockSync binds as `changeOf`: the block change a durable `blocks_changed` event
 * carries (ADR 0012, E1 and E2), as the store's seam. Other payloads change no block and decode to
 * undefined. The event itself was validated on receipt.
 *
 * - Material slugs become indices in the rules' order, the store's table. An unknown slug throws:
 *   the sync then treats the event as unreadable and reloads.
 * - Each change is one cell write (`from` is checked against the store) and one explicit wet write,
 *   both in the event's order. A change whose `from` equals its `to` writes only its wet bit.
 * - A chunk stamp's `c` is the flat chunk index, and its revision is the event's seq.
 * - Water bodies and removed IDs pass through; scenery keeps `cleared` only (I14).
 */
export function blocksChangedOf(rules: BlockRules): (event: WorldEvent) => BlockChange | undefined {
  const index = new Map(rules.materials.map((m, i) => [m.slug, i]));
  return (event) => {
    const p = event.payload;
    if (p.type !== "blocks_changed") return undefined;
    const material = (slug: string, k: number): number => {
      const m = index.get(slug);
      if (m === undefined) throw new Error(`event ${event.seq}: change ${k}: unknown material "${slug}"`);
      return m;
    };
    return {
      cells: p.changes.map((c, k) => ({ pos: { x: c.b.x, y: c.b.y, z: c.b.z }, from: material(c.from, k), to: material(c.to, k) })),
      wet: p.changes.map((c) => ({ pos: { x: c.b.x, y: c.b.y, z: c.b.z }, wet: c.wet })),
      bodies: p.water.bodies,
      removedBodies: p.water.removed,
      chunks: p.chunks.map((s) => ({ i: s.c, revision: event.seq, fingerprint: s.fingerprint })),
      scenery: p.scenery.map((s) => ({ id: s.id, cleared: s.cleared })),
    };
  };
}
