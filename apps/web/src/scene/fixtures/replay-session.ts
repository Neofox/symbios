import type { BlockRules, BlockWorld, StreamMessage, WorldSnapshot } from "@symbios/contracts";
import { streamFixtures, WorldSnapshotFixtures } from "@symbios/contracts/fixtures";
import { blocksChangedOf } from "../blocks/events.ts";
import { BlockSync } from "../blocks/sync.ts";
import { StreamDriver } from "../stream/driver.ts";
import { ReplayTransport } from "../stream/replay.ts";
import { DayStream } from "./day-stream.ts";
import { RecordedBlocks } from "./recorded-blocks.ts";

/** The recordings the dev page can replay with the runtime stopped. */
export const REPLAY_STREAMS = ["day", "island-walk", "revision-gap", "epoch-change", "dig-a-hole", "build-a-wall", "breach-the-lake"] as const;

export interface ReplaySessionOptions {
  /** "day" or a contract stream fixture name; an unknown name replays island-walk. */
  readonly stream: string;
  /** The frozen starting export (no epoch), from fetchRecordedWorld or the Node loader. */
  readonly world: BlockWorld;
  readonly rules: BlockRules;
  /** Sim seconds into the day stream (day only). */
  readonly seekSeconds?: number;
  readonly rate?: number;
  readonly latencyMillis?: number;
  /** The wall clock the transport is pumped with; performance.now by default. */
  readonly now?: () => number;
}

export interface ReplaySession {
  /** The recording actually replayed. */
  readonly stream: string;
  readonly transport: ReplayTransport;
  readonly driver: StreamDriver;
  readonly sync: BlockSync;
  readonly blocks: RecordedBlocks;
  readonly day: DayStream | undefined;
  detach(): void;
}

/**
 * A recorded stream wired as the live page wires a server: ReplayTransport feeds a StreamDriver,
 * and a BlockSync follows it with the recording's block download (RecordedBlocks). The sync and
 * the adapter are attached before the driver receives anything.
 */
export function replaySession(o: ReplaySessionOptions): ReplaySession {
  const now = o.now ?? (() => performance.now());
  let messages: readonly StreamMessage[];
  let resync: (attempt: number) => WorldSnapshot | undefined;
  let day: DayStream | undefined;
  let stream = o.stream;
  let transport: ReplayTransport | undefined;
  const answerEpochs: string[] = [];
  if (stream === "day") {
    const d = (day = new DayStream());
    const first = d.messages[1]!;
    const t0 = first.type === "snapshot" ? first.snapshot.simMillis : 0;
    const seek = (o.seekSeconds ?? 0) * 1000;
    messages = seek > 0 ? d.from(t0 + seek) : d.messages;
    resync = () => d.snapshotAt(transport!.simAt(now()));
  } else {
    if (streamFixtures[stream] === undefined) stream = "island-walk";
    messages = streamFixtures[stream]!;
    // A fixture ends at its resync; answer with the shared snapshot in the newest epoch, as a server would.
    const hello = [...messages].reverse().find((m) => m.type === "hello");
    const epoch = hello?.type === "hello" ? hello.epoch : WorldSnapshotFixtures["island-midmorning"]!.epoch;
    answerEpochs.push(epoch);
    resync = () => ({ ...structuredClone(WorldSnapshotFixtures["island-midmorning"]!), epoch, revision: 200 });
  }
  const answer = resync;
  transport = new ReplayTransport(messages, {
    rate: o.rate ?? 1,
    resyncSnapshot: (_reason, attempt) => answer(attempt),
    history: day?.history ?? [],
    ...(o.latencyMillis !== undefined ? { latencyMillis: o.latencyMillis } : {}),
  });
  const driver = new StreamDriver(transport);
  const blocks = new RecordedBlocks(o.world, RecordedBlocks.epochsOf(messages, ...answerEpochs), RecordedBlocks.firstEditOf(messages));
  const sync = new BlockSync({ worldId: o.world.worldId, rules: o.rules, source: blocks, changeOf: blocksChangedOf(o.rules) });
  const detachBlocks = blocks.attach(driver);
  const detachSync = sync.attach(driver);
  return {
    stream,
    transport,
    driver,
    sync,
    blocks,
    day,
    detach() {
      detachSync();
      detachBlocks();
    },
  };
}
