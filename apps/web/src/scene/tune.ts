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
  /** It beats a drum. Without it, it blows its flute. */
  readonly drum?: boolean;
}

/** What the activity plays at the world's time `simMillis`, if it plays then. Whoever comes late is told the right place. */
export function playingAt(activity: Activity | undefined, simMillis: number, stepMillis: number): Playing | undefined {
  if (activity?.kind !== "play" || activity.phase !== "perform" || !activity.tune) return undefined;
  const at = Math.max(0, simMillis - activity.startedTick * stepMillis);
  return at < tuneMillis(activity.tune) ? { key: activity.commandId, tune: activity.tune, at } : undefined;
}

/** The instrument that is beaten, not blown. It has no tones of its own, so a tune's notes are its beats, a high one near the rim. */
export const DRUM = "tool.drum";

/** Milliseconds in which a paw is raised and comes down on the skin, and in which it goes back up. */
const DOWN = 170, UP = 140;

/** How high each paw is over the skin: 0 as it strikes, 1 where it waits, and more as it is raised. */
export interface Paws {
  readonly right: number;
  readonly left: number;
}

/** Where the paws are `at` milliseconds into a tune. They take turns, a beat for each note. */
export function pawsAt(sounds: readonly Sound[], at: number): Paws {
  const paws = [1, 1];
  for (const [i, { from }] of sounds.entries()) {
    const since = at - from;
    if (since < -DOWN) break;
    if (since >= UP) continue;
    const near = since < 0 ? 1 + since / DOWN : 1 - since / UP;
    paws[i % 2]! *= since < 0 ? (1 - near ** 3) * (1 + 3 * Math.sin(Math.PI * near)) : 1 - near ** 2;
  }
  return { right: paws[0]!, left: paws[1]! };
}
