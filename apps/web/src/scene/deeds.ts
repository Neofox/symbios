import type { AnimalDeed, AnimalDeedEvent, WorldEvent } from "@symbios/contracts";

/**
 * What animals did a moment ago, laid out in the world's time, for whoever draws it (render/animal.ts,
 * render/hearts.ts) and whoever sounds it (dev/dog-voice.ts). A late viewer is told nothing old.
 */

export interface Done extends Omit<AnimalDeedEvent, "type"> {
  /** Another one for each deed. */
  readonly key: string;
  /** Seconds since it. */
  readonly age: number;
}

/** The deeds of the last `seconds` before `simMillis`, the oldest first. The stream can know one some moments before it is drawn. */
export function deedsAt(events: readonly WorldEvent[], simMillis: number, seconds: number): Done[] {
  const out: Done[] = [];
  for (const { seq, simMillis: at, payload } of events) {
    const age = (simMillis - at) / 1000;
    if (payload.type !== "animal_deed" || age < 0 || age >= seconds) continue;
    const { type: _, ...deed } = payload;
    out.push({ ...deed, key: `${seq} ${deed.deed}`, age });
  }
  return out;
}

/** The last thing that this animal did, or the last of some kinds. */
export function lastDeed(done: readonly Done[], animalId: string, ...kinds: AnimalDeed[]): Done | undefined {
  return done.findLast((d) => d.animalId === animalId && (!kinds.length || kinds.includes(d.deed)));
}
