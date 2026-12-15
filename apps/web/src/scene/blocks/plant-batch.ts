import { comparePlantKeys, validatePlantEdits, type BlocksChangedEvent, type PlantKey, type WorldEvent } from "@symbios/contracts";

/** Plant and terrain edits never share a revision (ADR 0015). An eat
 * spends a named owner's product and publishes one changed fill band. */
export function checkPlantChange(p: BlocksChangedEvent): void {
  const edits = p.plants;
  if (!edits) {
    if (p.cause === "vegetation" || p.cause === "eat") throw Error("Missing plant part");
    return;
  }
  if (p.changes.length || p.chunks.length || p.water.bodies.length || p.water.removed.length)
    throw Error("Mixed plant and terrain edits");
  if (p.cause === "vegetation") return;
  if ((p.cause !== "clear" && p.cause !== "gather" && p.cause !== "eat") ||
      edits.part !== 0 || edits.parts !== 1 || edits.upserts.length + edits.removed.length !== 1 ||
      (p.cause === "clear") !== (edits.removed.length === 1))
    throw Error("Invalid plant action");
  if (p.cause === "eat" && (!edits.upserts[0]!.ownerId.startsWith("ent_") || p.scenery.length))
    throw Error("Invalid meal owner or edits");
}

/** A single epoch's contiguous, schema-decoded events. An epoch change or
 * history break must reset this assembler, including its duplicate-tick guard. */
export class PlantBatch {
  #events: WorldEvent[] = [];
  #last: PlantKey | undefined;
  #parts = 0;
  #publishedTick: number | undefined;
  #upserts = 0;
  #removed = 0;

  get firstSeq(): number | undefined { return this.#events[0]?.seq; }
  get lastSeq(): number | undefined { return this.pending ? this.firstSeq! + this.#parts - 1 : undefined; }
  get pending(): boolean { return this.#events.length !== 0; }

  reset(): void {
    this.#events = [];
    this.#last = undefined;
    this.#parts = this.#upserts = this.#removed = 0;
    this.#publishedTick = undefined;
  }

  push(event: WorldEvent): readonly WorldEvent[] | undefined {
    const p = event.payload;
    if (p.type === "blocks_changed") checkPlantChange(p);
    if (p.type !== "blocks_changed" || !p.plants) {
      if (this.pending) throw Error("Missing plant part");
      return [event];
    }
    const edits = p.plants;
    validatePlantEdits(edits);
    if (p.cause === "vegetation" && this.#publishedTick === event.tick) throw Error("Repeated vegetation tick");

    const first = this.#events[0] ?? event;
    if (!this.pending) this.#parts = edits.parts;
    if (edits.part !== this.#events.length || edits.parts !== this.#parts || first.seq + edits.part !== event.seq ||
        first.tick !== event.tick || first.worldId !== event.worldId) throw Error("Discontinuous plant batch");
    this.#upserts += edits.upserts.length;
    this.#removed += edits.removed.length;
    if (this.#upserts > 32768 || this.#removed > 32768) throw Error("Oversized plant batch");
    const keys = [...edits.upserts.map(u => u.ownerId), ...edits.removed].sort(comparePlantKeys);
    if (this.#last !== undefined && comparePlantKeys(this.#last, keys[0]!) >= 0) throw Error("Unordered plant parts");
    this.#last = keys.at(-1);
    // The store additionally checks that every adopted removal has an overlay.
    let index = 0;
    for (const s of p.scenery) {
      index = edits.removed.indexOf(s.id, index);
      if (!s.cleared || index < 0) throw Error("Unpaired plant overlay");
      index++;
    }
    this.#events.push(event);
    if (this.#events.length < this.#parts) return undefined;
    const result = this.#events;
    this.reset();
    this.#publishedTick = event.tick;
    return result;
  }
}
