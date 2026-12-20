import {
  CURRENT_PROTOCOL_VERSION, parse, validate, type BlockExtent, type BlockPos, type BlockWorld, type LabExperiment, type LabFrame,
  type LabLayerPage, type LabLayerRequest, type LabRequest, type LabStart, type StreamMessage,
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

export async function loadLabStart(runDigest?: string, timeoutMillis = DEFAULT_BLOCKS_TIMEOUT_MILLIS): Promise<LabStart> {
  // LabStart includes the opening block export, before the socket watchdog runs.
  const query = runDigest === undefined ? "" : `?runDigest=${parse("LabDigest", runDigest)}`;
  const response = await fetch("/v1/lab/start" + query, { cache: "no-store", signal: AbortSignal.timeout(timeoutMillis) });
  if (!response.ok) throw Error(`Lab start returned HTTP ${response.status}`);
  const start = parse("LabStart", await response.json());
  const { manifest, blocks, assetManifest, defaultSupport } = start;
  if (start.protocolVersion !== CURRENT_PROTOCOL_VERSION || manifest.protocolVersion !== CURRENT_PROTOCOL_VERSION)
    throw Error("Incompatible lab protocol version");
  const runs = start.runs, capabilities = start.capabilities ?? [];
  if (runs || runDigest || capabilities.some(c => c !== "vegetation")) {
    const selected = runDigest ? runs?.find(run => run.runDigest === runDigest) : runs?.[0];
    if (!runs || !selected || selected.runDigest !== start.runDigest ||
      selected.key.caseId !== start.experiment.caseId || selected.key.arm !== start.experiment.arm ||
      selected.durationTicks !== start.checkpoints?.at(-1)?.tick ||
      (runs.length === 2) !== capabilities.includes("comparison") ||
      new Set(runs.map(r => r.runDigest)).size !== runs.length)
      throw Error("Invalid lab run selection");
  }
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

function matchesLayer(a: LabLayerRequest, b: LabLayerRequest): boolean {
  return a.runDigest === b.runDigest && a.epoch === b.epoch && a.tick === b.tick &&
    a.eventCursor === b.eventCursor && a.generation === b.generation && a.layer === b.layer &&
    a.x === b.x && a.y === b.y && a.z === b.z && a.width === b.width && a.depth === b.depth;
}

function checkTiles({ request: q, tiles }: LabLayerPage, size: BlockExtent): void {
  if (tiles.length !== q.width * q.depth) throw Error("Wrong layer tile count");
  for (const [i, tile] of tiles.entries()) {
    const { x, z, sample, weather, ownerId } = tile;
    if (x !== q.x + i % q.width || z !== q.z + Math.floor(i / q.width)) throw Error("Wrong layer tile order");
    const outside = x < 0 || z < 0 || x >= size.x || z >= size.z || (q.y !== undefined && (q.y < 0 || q.y >= size.y));
    if ((tile.status === "outside") !== outside) throw Error("Wrong layer bounds");
    if (tile.status === "ok") {
      const bed = sample?.support;
      if (!bed || !weather || bed.x !== x || bed.z !== z || bed.y < 0 || bed.y >= size.y ||
        (q.y !== undefined && bed.y !== q.y)) throw Error("Wrong layer support or missing reading");
      // The region is local to the block volume (ADR 0013), even on an offset plot.
      const north = z < Math.floor(size.z / 2), west = x < Math.floor(size.x / 2);
      const region = north ? (west ? "northwest" : "northeast") : (west ? "southwest" : "southeast");
      if (weather.region !== region) throw Error("Wrong layer weather region");
    } else if (sample || weather || ownerId !== undefined) throw Error("Reading on absent layer support");
  }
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
  #layer: LabLayerRequest | undefined;
  #discardLayer = false;
  #page: LabLayerPage | undefined;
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
  get layerPending(): boolean { return this.#layer !== undefined; }

  cancelLayer(): void {
    // The server is already reading this command. Retain its slot until
    // the matching reply so rapid camera motion cannot queue old views.
    this.#discardLayer = true;
    this.#page = undefined;
  }

  takeLayer(): LabLayerPage | undefined {
    const page = this.#page;
    this.#page = undefined;
    return page;
  }

  request(request: LabRequest): void {
    const target = request.targetTick;
    if (this.busy || target < this.#tick || target > this.#tick + MAX_BATCH_TICKS) throw Error("Unexpected lab target");
    const q = request.layer;
    if (q) {
      if (this.layerPending || this.#page || request.support || request.checkpointTick !== undefined ||
        !this.#start.capabilities?.includes("layers") || q.runDigest !== this.#start.runDigest ||
        q.epoch !== this.#epoch || q.eventCursor !== this.#cursor || q.tick !== this.#tick || target !== this.#tick ||
        q.width * q.depth > 256 || q.x + q.width - 1 > 65535 || q.z + q.depth - 1 > 65535)
        throw Error("Unexpected lab layer request");
      this.#layer = q;
      this.#discardLayer = false;
      return;
    }
    this.cancelLayer();
    this.#target = target;
    this.#support = request.support ?? this.#support;
  }

  receive(data: unknown): void {
    // Cancelled reads can finish after a pan, seek or probe. A page never
    // acknowledges a simulation advance, even when both name the same tick.
    if (typeof data === "object" && data !== null && "type" in data && data.type === "lab_layer" &&
      this.#start.capabilities?.includes("layers")) {
      const page = parse("LabLayerPage", data);
      if (!this.#layer || !matchesLayer(this.#layer, page.request)) return;
      this.#layer = undefined;
      if (this.#discardLayer) return;
      checkTiles(page, this.#start.blocks.volume.size);
      this.#page = page;
      return;
    }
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
    this.cancelLayer();
    this.#layer = undefined;
    this.#batch.reset();
    this.clearPending();
    this.frame = undefined;
  }
}
