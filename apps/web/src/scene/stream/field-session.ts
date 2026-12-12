import {
  CURRENT_PROTOCOL_VERSION, parse, validate, type BlockPos, type LabExperiment, type LabFrame,
  type LabRequest, type LabStart, type StreamMessage,
} from "@symbios/contracts";
import { PlantBatch } from "../blocks/plant-batch.ts";
import { BlockStore } from "../blocks/store.ts";
import { validateBlockAssets } from "../render/block-assets.ts";
import { islandPalette } from "../voxel/palette.ts";

export const MAX_BATCH_TICKS = 3000;
const MAX_BATCH_EVENTS = 8192;

export function sameSupport(a: BlockPos, b: BlockPos): boolean {
  return a.x === b.x && a.y === b.y && a.z === b.z;
}

export async function loadLabStart(): Promise<LabStart> {
  const response = await fetch("/v1/lab/start", { cache: "no-store" });
  if (!response.ok) throw Error(`Lab start returned HTTP ${response.status}`);
  const start = parse("LabStart", await response.json());
  const { manifest, blocks, assetManifest, defaultSupport } = start;
  if (start.protocolVersion !== CURRENT_PROTOCOL_VERSION || manifest.protocolVersion !== CURRENT_PROTOCOL_VERSION)
    throw Error("Incompatible lab protocol version");
  if (blocks.eventCursor !== 0 || blocks.epoch !== undefined) throw Error("Expected an initial lab export");
  if (assetManifest.paletteId !== islandPalette.id) throw Error(`Unsupported asset palette ${assetManifest.paletteId}`);
  validateBlockAssets(blocks, manifest, assetManifest);
  const verified = await BlockStore.load(blocks, manifest.blocks);
  if (!verified.contains(defaultSupport)) throw Error("Default lab support outside the export");
  return start;
}

/** A fresh document can replay only the experiment whose controls the user left. */
export interface LabResume extends LabExperiment {
  bundleId: string;
  tick: number;
  support: BlockPos;
  speed: number;
  playing: boolean;
}

export function resumeLab(start: LabStart, saved: unknown): LabResume | undefined {
  const state = saved as LabResume | null;
  if (state?.bundleId !== start.bundleId || state.caseId !== start.experiment.caseId || state.arm !== start.experiment.arm ||
    !validate("LabRequest", { targetTick: state.tick, support: state.support }).ok || !state.support ||
    !Number.isFinite(state.speed) || state.speed <= 0 || typeof state.playing !== "boolean") return undefined;
  return state;
}

/** One socket owns one epoch. Stage every public event and private reading until the
 * selected support and complete snapshot agree. A same-tick probe has its own acknowledgement. */
export class FieldSession {
  readonly #start: LabStart;
  #support: BlockPos;
  #epoch: string | undefined;
  #cursor = 1; // world_started is included in the initial snapshot
  #tick = -1;
  #target: number | undefined = 0;
  readonly #batch = new PlantBatch();
  #blockRevision = 0;
  #messages: StreamMessage[] = [];
  #sample: LabFrame | undefined;
  #complete = false;
  frame: LabFrame | undefined;

  constructor(start: LabStart) {
    this.#start = start;
    this.#support = start.defaultSupport;
  }
  get busy(): boolean { return this.#target !== undefined; }
  get tick(): number { return this.#tick; }
  get support(): BlockPos { return this.#support; }

  request(request: LabRequest): void {
    const target = request.targetTick;
    if (this.busy || target < this.#tick || target > this.#tick + MAX_BATCH_TICKS) throw Error("Unexpected lab target");
    this.#target = target;
    this.#support = request.support ?? this.#support;
  }

  receive(data: unknown): void {
    if (!this.busy || this.#complete) throw Error("Unrequested lab message");
    if (typeof data === "object" && data !== null && "type" in data && data.type === "lab_fields") {
      if (this.#batch.pending) throw Error("Unfinished lab plant batch");
      const f = parse("LabFrame", data);
      const bed = f.probe.status === "ok" ? f.probe.sample.support : f.probe.support;
      if (this.#sample || f.bundleId !== this.#start.bundleId || f.epoch !== this.#epoch ||
        f.tick !== this.#target || f.eventCursor !== this.#cursor || !sameSupport(bed, this.#support))
        throw Error("Field sample does not match the requested batch");
      this.#sample = f;
      this.#complete = this.#target === this.#tick;
      return;
    }
    const m = parse("StreamMessage", data);
    const world = this.#start.manifest;
    switch (m.type) {
      case "hello":
        if (this.#epoch || m.worldId !== world.worldId || m.protocolVersion !== this.#start.protocolVersion ||
          m.resume !== "snapshot" || m.stepMillis !== world.clock.stepMillis) throw Error("Unexpected lab handshake");
        this.#epoch = m.epoch;
        break;
      case "event": {
        const e = m.event;
        const previous = this.#messages.at(-1);
        const earliest = previous?.type === "event" ? previous.event.tick : this.#tick + 1;
        if (this.#tick < 0 || this.#sample || this.#messages.length >= MAX_BATCH_EVENTS || e.worldId !== world.worldId ||
          e.tick < earliest || e.tick > this.#target! || e.seq !== this.#cursor + 1 ||
          e.simMillis !== e.tick * world.clock.stepMillis) throw Error("Lab event sequence diverged");
        if (this.#batch.push(e) && e.payload.type === "blocks_changed") this.#blockRevision = e.seq;
        this.#cursor = e.seq;
        break;
      }
      case "snapshot": {
        const s = m.snapshot;
        if (!this.#sample || s.blocks.revision !== this.#blockRevision || s.protocolVersion !== world.protocolVersion || s.epoch !== this.#epoch ||
          s.worldId !== world.worldId || s.tick !== this.#target || s.revision !== s.tick + 1 ||
          s.simMillis !== s.tick * world.clock.stepMillis || s.eventCursor !== this.#cursor ||
          (s.tick === 0 && (s.blocks.fingerprint !== this.#start.blocks.fingerprint || s.blocks.revision !== 0)))
          throw Error("Lab snapshot does not match fields or block baseline");
        this.#complete = true;
        break;
      }
      default: throw Error("Unexpected lab message type");
    }
    this.#messages.push(m);
  }

  drain(): StreamMessage[] {
    if (!this.#complete) return [];
    const messages = this.#messages;
    this.frame = this.#sample;
    this.#tick = this.#target!;
    this.clearPending();
    return messages;
  }

  private clearPending(): void {
    this.#messages = [];
    this.#sample = undefined;
    this.#complete = false;
    this.#target = undefined;
  }

  clear(): void {
    this.#batch.reset();
    this.clearPending();
    this.frame = undefined;
  }
}
