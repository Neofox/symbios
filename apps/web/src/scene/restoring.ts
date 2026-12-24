import type { Entity, RestorationRule, WorldEvent } from "@symbios/contracts";

/**
 * An old thing that is built up again, such as the lighthouse: what somebody brought for it a moment ago, laid
 * out in the world's time, for whoever draws it (render/rebuild.ts) and whoever sounds it (dev/flute.ts).
 */

export interface Brought {
  /** Another one for each time. */
  readonly key: string;
  readonly entityId: string;
  /** With it the stage was done, and the thing looks different now. */
  readonly done: boolean;
  /** Seconds since it. */
  readonly age: number;
}

/** What was brought in the last `seconds` before `simMillis`, the oldest first. A late viewer is shown nothing old. */
export function broughtAt(events: readonly WorldEvent[], simMillis: number, seconds: number): Brought[] {
  const out: Brought[] = [];
  for (const { seq, simMillis: at, payload } of events) {
    const age = (simMillis - at) / 1000;
    if (payload.type === "restoration" && age >= 0 && age < seconds) out.push({ key: `${seq} brought`, entityId: payload.entityId, done: payload.done, age });
  }
  return out;
}

/** Whether nothing is missing any more. */
export const isRestored = ({ restoration: r }: Pick<Entity, "restoration">): boolean => r !== undefined && r.stage >= r.stages;

/** Whether it is a light that burns by night from now on. */
export function isBeacon(e: Pick<Entity, "restoration" | "assetId">, rules: readonly RestorationRule[] | undefined): boolean {
  return isRestored(e) && rules?.find((r) => r.stages.at(-1)?.assetId === e.assetId)?.light === true;
}
