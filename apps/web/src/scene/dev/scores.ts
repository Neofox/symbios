import { parse, parseJSON, type ActionCommand, type PlayParams } from "@symbios/contracts";
import { DRUM, tuneMillis } from "../tune.ts";
import type { Heard } from "./flute.ts";

/** A performance keeps the original command intact. Neither a download nor a file is ever submitted to the island. */
export type Score = ActionCommand & { action: PlayParams };
export const PAGE_SIZE = 32;
export const MAX_FILE_BYTES = 64 * 1024;

/** The same limits as tuneMillis in the world. The contract alone allows a minute of rests and longer tunes. */
export function readScore(text: string): Score {
  const command = parseJSON("ActionCommand", text);
  const { action } = command;
  if (action.kind !== "play" || (action.itemType !== "tool.flute" && action.itemType !== DRUM)) throw new Error("Unknown instrument");
  const { tune } = action;
  if (tuneMillis(tune) > 60_000 || !tune.notes.some(n => n.pitch !== undefined) ||
      /[\p{Cc}]/u.test((tune.title ?? "").replace(/[\t\n]/g, ""))) throw new Error("Invalid tune");
  return { ...command, action };
}

/** Only the island can attest that something was played there. A local file never gets a share link. */
export function songLink(page: string, id: string): string {
  const url = new URL(page);
  url.hash = "";
  url.search = new URLSearchParams({ song: parse("CommandId", id) }).toString();
  return url.href;
}

/** Pages of completed performances, newest first. A requested command has exactly one row. */
export async function performances(world: string, query: { before?: string; commandId?: string }, signal: AbortSignal): Promise<Score[]> {
  const params = new URLSearchParams();
  if (query.before !== undefined) params.set("before", parse("CommandId", query.before));
  if (query.commandId !== undefined) params.set("commandId", parse("CommandId", query.commandId));
  const res = await fetch(`/v1/worlds/${encodeURIComponent(world)}/performances${params.size ? "?" + params : ""}`, {
    headers: { Accept: "application/x-ndjson" }, signal: AbortSignal.any([signal, AbortSignal.timeout(12_000)]),
  });
  if (!res.ok) throw new Error("Cannot load performances");
  const body = (await res.text()).trimEnd();
  const rows = body ? body.split("\n") : [];
  if (rows.length > PAGE_SIZE) throw new Error("Too many performances");
  const scores = rows.map(readScore);
  const ids = new Set(scores.map(s => s.commandId));
  if (scores.some(s => s.worldId !== world) || ids.size !== scores.length ||
      (query.before !== undefined && ids.has(query.before)) ||
      (query.commandId !== undefined && (scores.length !== 1 || !ids.has(query.commandId)))) {
    throw new Error("Unexpected performance");
  }
  return scores;
}

/** A clock independent of the live creature. A seek always starts a fresh queue in Flute, even a very short one. */
export class Replay {
  readonly score: Score;
  readonly duration: number;
  #key = 0;
  #at = 0;
  #start: number | undefined;

  constructor(score: Score) {
    this.score = score;
    this.duration = tuneMillis(score.action.tune);
  }

  get at(): number { return this.#at; }
  get playing(): boolean { return this.#start !== undefined; }

  play(now: number): void {
    this.#start = now;
    this.seek(this.#at >= this.duration ? 0 : this.#at, now);
  }

  pause(): void {
    this.#start = undefined;
  }

  seek(ms: number, now: number): void {
    this.#key++;
    this.#at = Math.max(0, Math.min(ms, this.duration));
    if (this.#at >= this.duration) this.pause();
    if (this.playing) this.#start = now - this.#at;
  }

  frame(now: number): Heard | undefined {
    if (this.#start === undefined) return undefined;
    this.#at = Math.min(this.duration, Math.max(this.#at, now - this.#start));
    if (this.#at >= this.duration) {
      this.pause();
      return undefined;
    }
    const { tune, itemType } = this.score.action;
    return { key: `replay-${this.score.commandId}-${this.#key}`, tune, at: this.#at, drum: itemType === DRUM, distance: 0, pan: 0 };
  }
}
