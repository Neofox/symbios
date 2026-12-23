import type { Activity, Tune } from "@symbios/contracts";

/** A tune laid out in time, for whoever draws it (render/notes.ts) and whoever sounds it (dev/flute.ts). */

/** One note that sounds, in milliseconds from the tune's start. */
export interface Sound {
  readonly from: number;
  readonly until: number;
  /** A MIDI key: 60 is middle C. */
  readonly pitch: number;
}

/** The notes without the rests between them. */
export function soundsOf({ eighthMillis, notes }: Tune): Sound[] {
  const out: Sound[] = [];
  let from = 0;
  for (const { pitch, eighths } of notes) {
    const until = from + eighths * eighthMillis;
    if (pitch !== undefined) out.push({ from, until, pitch });
    from = until;
  }
  return out;
}

export const tuneMillis = ({ eighthMillis, notes }: Tune): number => notes.reduce((sum, n) => sum + n.eighths, 0) * eighthMillis;

/** What a creature plays, and how many milliseconds it is into it. The key is another one for each time that it plays. */
export interface Playing {
  readonly key: string;
  readonly tune: Tune;
  readonly at: number;
}

/** What the activity plays at the world's time `simMillis`, if it plays then. Whoever comes late is told the right place. */
export function playingAt(activity: Activity | undefined, simMillis: number, stepMillis: number): Playing | undefined {
  if (activity?.kind !== "play" || activity.phase !== "perform" || !activity.tune) return undefined;
  const at = Math.max(0, simMillis - activity.startedTick * stepMillis);
  return at < tuneMillis(activity.tune) ? { key: activity.commandId, tune: activity.tune, at } : undefined;
}
