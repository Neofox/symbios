import {
  CURRENT_PROTOCOL_VERSION, parse, validate, type BlockPos, type BlockWorld, type LabExperiment, type LabFrame,
  type LabRequest, type LabStart, type StreamMessage,
} from "@symbios/contracts";
import { DEFAULT_BLOCKS_TIMEOUT_MILLIS } from "../../observer.ts";
import { PlantBatch } from "../blocks/plant-batch.ts";
import { BlockStore } from "../blocks/store.ts";
import { validateBlockAssets } from "../render/block-assets.ts";
import { islandPalette } from "../voxel/palette.ts";

export const MAX_BATCH_TICKS = 3000;
const MAX_BATCH_EVENTS = 8192;

export function sameSupport(a: BlockPos, b: BlockPos): boolean {
  return a.x === b.x && a.y === b.y && a.z === b.z;
}

export async function loadLabStart(timeoutMillis = DEFAULT_BLOCKS_TIMEOUT_MILLIS): Promise<LabStart> {
  // LabStart includes the opening block export, before the socket watchdog runs.
  const response = await fetch("/v1/lab/start", { cache: "no-store", signal: AbortSignal.timeout(timeoutMillis) });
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
  if (start.runDigest || start.inputDigest || start.checkpoints) {
    const refs = start.checkpoints;
    if (!start.runDigest || !start.inputDigest || !refs?.length || refs[0]!.tick !== 0 ||
      refs.some((r,i) => r.runDigest !== start.runDigest || r.inputDigest !== start.inputDigest ||
        (i > 0 && (r.tick <= refs[i-1]!.tick || r.eventCursor < refs[i-1]!.eventCursor))))
      throw Error("Invalid lab checkpoint index");
  }
  return start;
}

/** A fresh document can replay only the experiment whose controls the user left. */
export interface LabResume extends LabExperiment {
  bundleId: string;
  runDigest?: string;
  tick: number;
  support: BlockPos;
  speed: number;
  playing: boolean;
}

export function resumeLab(start: LabStart, saved: unknown): LabResume | undefined {
  const state = saved as LabResume | null;
  if (state?.bundleId !== start.bundleId || state.runDigest !== start.runDigest || state.tick > (start.checkpoints?.at(-1)?.tick ?? Infinity) || state.caseId !== start.experiment.caseId || state.arm !== start.experiment.arm ||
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

  baseline: BlockWorld | undefined;
  readonly #checkpoint: number | undefined;
  constructor(start: LabStart, tick = 0, support = start.defaultSupport) {
    this.#start = start;
    this.#support = support;
    if (start.runDigest) {
      const ref = start.checkpoints?.find(r => r.tick === tick);
      if (!ref || ref.runDigest !== start.runDigest) throw Error("Unknown lab checkpoint");
      this.#checkpoint = this.#target = ref.tick;
      this.#cursor = ref.eventCursor;
    }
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
    if (this.#epoch && this.#checkpoint !== undefined && !this.baseline) {
      const blocks = parse("BlockWorld", data);
      validateBlockAssets(blocks, this.#start.manifest, this.#start.assetManifest);
      if (blocks.epoch !== this.#epoch || blocks.eventCursor !== this.#cursor)
        throw Error("Lab baseline does not match checkpoint");
      this.baseline = blocks;
      return;
    }
    if (typeof data === "object" && data !== null && "type" in data && data.type === "lab_fields") {
      if (this.#batch.pending) throw Error("Unfinished lab plant batch");
      const f = parse("LabFrame", data);
      const bed = f.probe.status === "ok" ? f.probe.sample.support : f.probe.support;
      if (this.#sample || f.bundleId !== this.#start.bundleId || f.epoch !== this.#epoch ||
        f.tick !== this.#target || f.eventCursor !== this.#cursor || !sameSupport(bed, this.#support))
        throw Error("Field sample does not match the requested batch");
      if (f.vegetation) {
        const plant = f.plants.find(p => sameSupport(p.support, bed));
        if (!sameSupport(f.vegetation.support, bed) || plant?.ownerId !== f.vegetation.ownerId ||
          (plant && plant !== f.plants[0])) throw Error("Wrong pinned plant");
      } else if (this.#checkpoint !== undefined) throw Error("Missing vegetation probe");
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
        // Snow cover is in the world fingerprint, so a snow_cover_changed moves the revision too.
        if (this.#batch.push(e) && (e.payload.type === "blocks_changed" || e.payload.type === "snow_cover_changed"))
          this.#blockRevision = e.seq;
        this.#cursor = e.seq;
        break;
      }
      case "snapshot": {
        const s = m.snapshot;
        if (this.#tick < 0 && this.baseline) {
          if (s.blocks.fingerprint !== this.baseline.fingerprint || s.blocks.revision > this.#cursor)
            throw Error("Lab checkpoint summary diverged");
          this.#blockRevision = s.blocks.revision;
        }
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
