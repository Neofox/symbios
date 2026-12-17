import type { BlockRules, WorldEvent } from "@symbios/contracts";
import { checkPlantChange } from "./plant-batch.ts";
import type { BlockChange, CellWrite } from "./store.ts";

/**
 * The decoder BlockSync binds as `changeOf`: the block change a durable `blocks_changed` event
 * carries (ADR 0012, E1 and E2), as the store's seam. Other payloads change no block and decode to
 * undefined. The event itself was validated on receipt.
 *
 * - Material slugs become indices in the rules' order, the store's table. An unknown slug throws:
 *   the sync then treats the event as unreadable and reloads.
 * - Each change is one cell write (`from` is checked against the store) and one explicit wet write,
 *   both in the event's order. A change whose `from` equals its `to` writes only its wet bit.
 * - A change that makes a cell liquid (`to` is a fluid, `from` differs) names its body, copied
 *   into the write (plan 5, V1 and I19); one without it throws. `body` is present exactly then:
 *   any other change that carries one throws too.
 * - A chunk stamp's `c` is the flat chunk index, and its revision is the event's seq.
 * - Water bodies and removed IDs pass through; only gathers replace the optional gather overlay.
 *   That includes a body's `frozen` flag, so an `ice` event (body records only, no cells or chunks)
 *   freezes or thaws it.
 * - A `snow_cover_changed` event decodes to a change that writes no cell and names its patches
 *   (W2.1). The world fingerprint hashes snow cover, so its seq becomes the block summary's
 *   revision like any other change's.
 */
export function blocksChangedOf(rules: BlockRules): (event: WorldEvent) => BlockChange | undefined {
  const index = new Map(rules.materials.map((m, i) => [m.slug, i]));
  const fluid = rules.materials.map((m) => m.category === "fluid");
  return (event) => {
    const p = event.payload;
    if (p.type === "snow_cover_changed") {
      return { cells: [], wet: [], bodies: [], removedBodies: [], chunks: [], scenery: [], snow: p.patches.map((q) => ({ x: q.x, z: q.z, level: q.level })) };
    }
    if (p.type !== "blocks_changed") return undefined;
    checkPlantChange(p);
    const material = (slug: string, k: number): number => {
      const m = index.get(slug);
      if (m === undefined) throw new Error(`event ${event.seq}: change ${k}: unknown material "${slug}"`);
      return m;
    };
    const cells = p.changes.map((c, k): CellWrite => {
      const pos = { x: c.b.x, y: c.b.y, z: c.b.z };
      const from = material(c.from, k), to = material(c.to, k);
      if (!fluid[to] || from === to) {
        if (c.body !== undefined) throw new Error(`event ${event.seq}: change ${k}: (${pos.x},${pos.y},${pos.z}) names body "${c.body}" but does not become liquid`);
        return { pos, from, to };
      }
      if (c.body === undefined) throw new Error(`event ${event.seq}: change ${k}: (${pos.x},${pos.y},${pos.z}) becomes "${c.to}" but names no body`);
      return { pos, from, to, body: c.body };
    });
    return {
      ...(p.plants ? { plants: p.plants } : {}),
      cells,
      wet: p.changes.map((c) => ({ pos: { x: c.b.x, y: c.b.y, z: c.b.z }, wet: c.wet })),
      bodies: p.water.bodies,
      removedBodies: p.water.removed,
      chunks: p.chunks.map((s) => ({ i: s.c, revision: event.seq, fingerprint: s.fingerprint })),
      scenery: p.scenery.map((s) => ({ id: s.id, cleared: s.cleared, ...(p.cause === "gather" ? { gathersLeft: s.gathersLeft } : {}) })),
    };
  };
}

/** PlantBatch already excluded terrain writes and checked continuity.
 * Preserve the final event's seq as the one revision for all parts. */
export function joinedChange(events: readonly WorldEvent[], decode: (e: WorldEvent) => BlockChange | undefined): BlockChange | undefined {
  if (events.length === 1) return decode(events[0]!);
  const changes = events.map(e => decode(e)!);
  return {
    ...changes[0]!,
    plants: {
      upserts: changes.flatMap(c => c.plants!.upserts),
      removed: changes.flatMap(c => c.plants!.removed),
    },
    scenery: changes.flatMap(c => c.scenery),
  };
}
