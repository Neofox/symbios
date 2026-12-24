import type { Activity } from "@symbios/contracts";
import { expect, it } from "vitest";
import { pawsAt, playingAt, soundsOf, tuneMillis } from "./tune.ts";

const tune = { eighthMillis: 200, notes: [{ pitch: 72, eighths: 2 }, { eighths: 1 }, { pitch: 74, eighths: 1 }, { pitch: 74, eighths: 4 }] };
const play: Activity = { commandId: "cmd_00000000000000000000000001", kind: "play", phase: "perform", progress: 0, startedTick: 50, tune };

it("lays the notes out in time, with the rests as gaps", () => {
  expect(soundsOf(tune)).toEqual([{ from: 0, until: 400, pitch: 72 }, { from: 600, until: 800, pitch: 74 }, { from: 800, until: 1600, pitch: 74 }]);
  expect(tuneMillis(tune)).toBe(1600);
});

it("tells whoever comes late how far the tune is, from its first tick to its last", () => {
  expect(playingAt(play, 5000, 100)).toEqual({ key: play.commandId, tune, at: 0 });
  expect(playingAt(play, 5700, 100)?.at).toBe(700);
  // The drawn world can lag behind the first tick by a hair.
  expect(playingAt(play, 4990, 100)?.at).toBe(0);
  expect(playingAt(play, 6599, 100)?.at).toBe(1599);
  expect(playingAt(play, 6600, 100)).toBeUndefined();
});

it("hears nothing from another action, or before the playing begins", () => {
  const { tune: _, ...bare } = play;
  for (const other of [undefined, bare, { ...play, phase: "approach" }, { ...play, kind: "wait" }] as (Activity | undefined)[]) expect(playingAt(other, 5000, 100)).toBeUndefined();
});

it("brings the paws down by turns, each on its beat, and raises it before", () => {
  const sounds = soundsOf({ eighthMillis: 200, notes: Array(6).fill({ pitch: 60, eighths: 2 }) });
  sounds.forEach(({ from }, i) => {
    const { right, left } = pawsAt(sounds, from);
    expect(i % 2 ? left : right, `${i}`).toBe(0);
    expect(i % 2 ? right : left, `${i}`).toBe(1);
    if (i) expect(Math.max(...Object.values(pawsAt(sounds, from - 90))), `${i}`).toBeGreaterThan(2.5);
  });
  // Before the tune and after it they wait.
  expect([pawsAt(sounds, -500), pawsAt(sounds, 9000)]).toEqual([{ right: 1, left: 1 }, { right: 1, left: 1 }]);
  // No jump from one frame to the next, not even in a quick tune.
  const quick = soundsOf({ eighthMillis: 100, notes: Array(40).fill({ pitch: 60, eighths: 1 }) });
  for (let at = 0; at < 4000; at += 4) expect(Math.abs(pawsAt(quick, at + 4).right - pawsAt(quick, at).right), `${at}`).toBeLessThan(0.45);
});
