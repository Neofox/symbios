import type { Activity, AnimalBody, BlockPos, BlockVolumeSpec, Construction, Entity, GrowthStage, LabPlant, RestorationRule, Vec3, Work, WorkshopRules } from "@symbios/contracts";
import { Box3, Group, type Material, MathUtils, Matrix4, Mesh, type Object3D, type Raycaster, Vector3 } from "three";
import type { PoseInterpolator, VisualPose } from "../stream/interpolation.ts";
import type { WorldStore } from "../stream/world-store.ts";
import type { Ground } from "../blocks/ground.ts";
import { type Cast, castAt, drawsIn, lastDrawnIn, lingers } from "../cast.ts";
import { type Done, deedsAt, lastDeed } from "../deeds.ts";
import { type Brought, broughtAt, isBeacon } from "../restoring.ts";
import { Passage } from "./boat.ts";
import { AssetLibrary, type AssetTemplate } from "./assets.ts";
import { type DrawnWork, drawWork, PLACE } from "./works.ts";
import { approachCoverage, canopyMaterial, type FollowSightline, isCanopy } from "./follow-occlusion.ts";
import { OPENING_SECONDS, veiled } from "./cutaway.ts";
import { shadesLamps } from "./lamp-rig.ts";
import { authoredLamp, type Lamp, type LightHint } from "./lamplight.ts";
import { AnimalController, GLAD_SECONDS } from "./animal.ts";
import { CreatureController } from "./creature.ts";
import { Desk } from "./desk.ts";
import { Door, DOOR_AHEAD, type Doorway, type Leaf, leafAt, type Solid, type Walker } from "./door.ts";
import { Feet, type Floor, LOOK_AHEAD } from "./feet.ts";
import { Fire } from "./fire.ts";
import { Lid } from "./lid.ts";
import { SHADOW_LAYER } from "./terrain-lod.ts";
import { across, ladderAt, objectStance, perchFor, RUG_METERS, type Surroundings } from "./perch.ts";
import { Tackle } from "./tackle.ts";
import { biteOf, inMouth, Thrown } from "./thrown.ts";
import { MOMENT, type Stand, VEILED_MILLIS } from "./rebuild.ts";
import { Flag, setWind, swing, threadsOf } from "./wind.ts";
import { DRUM, type Paws, pawsAt, playingAt, soundsOf } from "../tune.ts";
import { wrapAngle } from "../stream/interpolation.ts";

/**
 * Stable entity → visual registry. Visuals are created on first sight, swapped
 * from placeholder to model when the GLB arrives, and removed when the entity
 * leaves the projection. Transforms come only from the WorldStore (static
 * entities) or the interpolator (moving ones); the registry never moves
 * anything on its own.
 */

const STAGES: GrowthStage[] = ["seed", "sprout", "young", "mature", "fruiting", "withered"];

/** A due tick alone is never evidence that a batch is ready. */
export function stationVariant(entity: Entity): "idle" | "working" | "ready" {
  return entity.job?.state === "running" ? "working" : entity.job?.state ?? "idle";
}

/** What is left of a burning lamp's light beside the sun's. */
const LAMP_BY_DAY = 0.15;

interface Hints {
  /** The part rides on its entity's water body surface (lily pads). */
  float?: true;
  variant?: { station?: ReturnType<typeof stationVariant>; growthStage?: GrowthStage; fill?: "full" | "partial" | "empty" };
  light?: LightHint;
}

interface Visual {
  id: string;
  /** Latest projection, including changes received while the model was loading. */
  entity: Entity;
  /** Whose model it draws. */
  readonly assetId: string;
  /** An old thing that got a stage back: what it will look like, and from which moment of the world. */
  next?: { readonly assetId: string; at: number; template?: AssetTemplate };
  /** The displayed sample can lag behind the projection by several ticks. */
  pose: VisualPose | undefined;
  lampStrength: number;
  root: Group;
  model: Object3D | undefined;
  creature: CreatureController | undefined;
  animal: AnimalController | undefined;
  /** What the server said an animal is and does, as each moment is drawn. It knows more than that already. */
  bodies?: { at: number; animal: AnimalBody }[];
  /** What it has in its mouth. */
  mouthful?: { slug: string; obj: Object3D | undefined } | undefined;
  /** What was thrown to it or for it, and what it lays before somebody. */
  thrown?: Thrown;
  /** A creature's or an animal's drawn height: over a step it climbs or descends, where the kernel changes it at once. */
  feet: Feet | undefined;
  variantKey: string;
  variants: { node: Object3D; hints: Hints }[];
  /** Parts on a water surface: the node, its authored height and its lowest point below its joint, in metres. */
  floats: { node: Object3D; rest: number; base: number }[];
  canopy?: { material: Material; mesh: Mesh };
  occlusion?: { line?: FollowSightline; revision: number; matrix: Matrix4; blocksCanopy: boolean };
  lights: Lamp[];
  placementWarned: boolean;
  /** Stepping off a ladder: where it left the rungs, until it is on the floor beside it. */
  offLadder: Vec3 | undefined;
  /** A door's leaf, as authored and as its creatures move it, and the turn it is drawn at. */
  door?: { node: Object3D; leaf: Leaf; motion: Door; turn: number; seen: boolean };
  plantParts?: { node: Object3D; roll: number; height: number }[];
  /** Held item slug and its visual, parented to the right paw, or to the mouth or the belly while it plays on it. */
  held: { slug: string; playing: boolean; obj: Object3D | undefined } | undefined;
  /** A boat on its way in or out, in the model's frame alone. */
  passage?: Passage;
  /** The placed thing that it is picking up, and then what it was, for as long as it looks at it. */
  picks?: { id: string; found?: { slug: string; until: number } };
  /** What was written, painted or carved on it: as last seen, and as drawn. */
  work?: { seen: Work | undefined; key: string | undefined; drawn: DrawnWork | undefined };
  /** A letter box's flag, and how far up it is: 0 to 1. */
  flag?: { hinge: Object3D; up: number };
  /** What a creature that fishes has on its line, and the water that it reaches: the middle of a surface block. */
  cast?: { seen: Cast; reaches: Vec3 };
  tackle?: Tackle;
  /** The flames of a campfire or in a stove. They are seen while it burns. */
  fire?: Fire;
  /** The screen and the stool of a desk with a machine on it. */
  desk?: Desk;
  /** The lid of a chest. */
  lid?: Lid;
  /** The cloth of a flag, and the threads of a wind chime: what the wind moves. */
  cloth?: Flag;
  threads?: readonly Object3D[];
  /** While it stands where a house is open: the share of it that is still seen, and what it is made of otherwise. */
  veil?: { left: { value: number }; meshes: { mesh: Mesh; material: Material }[] };
}

/** What stands in a wall, and belongs to it. */
export const FIXTURES: ReadonlySet<string> = new Set(["furniture.door", "furniture.window"]);

/** Seconds between two seeks of a lab that plays. When it plays fast every batch of ticks is one, and a door swings as it does in play. */
const APART = 1;

/** Paw position in the arm_r joint frame (metres): just in front of the paw. */
const HAND_OFFSET: [number, number, number] = [0, -4 / 16, 1.2 / 16];
/** Where a flute is blown, up its shaft from the low end, and that place's distance from the tip of the snout (metres). */
const BLOWN = 11.5 / 16;
const AT_MOUTH: [number, number, number] = [0, -1.4 / 16, 0.7 / 16];
/** The flute lies across the mouth, its low end out past the right paw and a little down. */
const ACROSS = -84 * Math.PI / 180;
/** Where a drum's foot hangs before the belly, in the body's own frame (metres). The paws reach its skin there. */
const AT_BELLY: [number, number, number] = [0, -2.4 / 16, 8 / 16];
/** Milliseconds for which a creature looks at a small thing that it has picked up. */
const LOOKS = 1900;
/** A placed thing that fits a paw is no higher than this, in metres. There it is drawn at this much of its size, which is larger than life. */
const IN_PAW = 0.65, HELD = 0.72;

/** Metres over the middle of a light's top at which its lamp is, until its model says where. */
const LAMP_OVER = 0.6;
/** Seconds for a letter box's flag to go up or down. */
const FLAG_SECONDS = 0.6;

/** In its paw between two casts. */
const ROD = "tool.rod";
/** How far before an animal its nose is on the ground when it eats, in metres. */
const NOSE = 0.78;
/** Where hearts rise from: over an animal's head, and so far before its middle, in metres. */
const OVER_HEAD = 0.95, HEAD_AHEAD = 0.4;
/** Milliseconds after which nobody remembers who threw something. */
const FORGOTTEN = 1500;
/** A creature that is faster than this has got up and walks (m/s). */
const STILL = 0.12;
/** A creature that rests within this many metres of a burning fire turns to it, if both are about as high. */
const BY_FIRE = 3, AS_HIGH = 1.5;

/**
 * Cosmetic foot placement, never authoritative: the top of the block support near an interpolated
 * pose, probed one block above it, so a creature halfway up a step meets the step and one under a
 * bridge or a cave roof stays on the ground below it. Without support within about one block (or
 * without a verified ground), the pose's own Y is kept.
 */
export function footY(ground: Ground | undefined, x: number, y: number, z: number): number {
  return footing(ground, x, y, z) ?? y;
}

/** The support footY finds, or undefined without one. */
function footing(ground: Ground | undefined, x: number, y: number, z: number): number | undefined {
  if (ground === undefined) return undefined;
  const bm = ground.store.volume.blockMeters;
  const top = ground.supportBelow(x, y + bm, z)?.topY;
  return top !== undefined && Math.abs(top - y) <= bm * 1.1 ? top : undefined;
}

export class EntityRegistry {
  readonly group = new Group();
  readonly #visuals = new Map<string, Visual>();
  /** Departed boats leave the registry and picking at once. Their models linger for one glide. */
  readonly #departed = new Set<Visual>();
  readonly #motion = !globalThis.matchMedia?.("(prefers-reduced-motion:reduce)").matches;
  #first = true;
  readonly #lib: AssetLibrary;
  /** The verified block world's queries, for cosmetic foot placement; set by the scene. */
  ground: Ground | undefined;
  volume: BlockVolumeSpec;
  workshop: WorkshopRules | undefined;
  restorations: readonly RestorationRule[] | undefined;
  stepMillis = 100;
  readonly #conditions = new Map<string, number>();
  shadowRevision = 0;
  readonly #surface = new Vector3();
  readonly #tip = new Vector3();
  /** The rugs that lie about: their edges, and how high one stands on them. */
  readonly #rugs: { x0: number; x1: number; z0: number; z1: number; y: number; top: number }[] = [];
  readonly #floor: Floor = (x, y, z) => {
    const floor = footing(this.ground, x, y, z);
    if (floor === undefined) return undefined;
    const rug = this.#rugs.find((r) => x > r.x0 && x < r.x1 && z > r.z0 && z < r.z1 && Math.abs(r.y - floor) < 0.01);
    return rug ? rug.top : floor;
  };
  /** A seek or a new stream since the last frame, the seconds since the one before, and whether the doors still move after it. */
  #sought = false;
  #calm = Infinity;
  #swinging = false;
  readonly warnings: string[] = [];
  /** How many things are out of the picture, or on their way. */
  #veiled = 0;
  /** A visitor's letter waits to be read. Every letter box opens on the same letters, so all their flags are up. */
  letterWaits = false;
  /** What the animals did in the last seconds, as the world is drawn. */
  deeds: readonly Done[] = [];
  /** What was brought to an old thing in the last seconds, as the world is drawn. */
  brought: readonly Brought[] = [];
  /** Who strokes an animal now, and who last threw something to it and when, by the animal's ID. */
  readonly #strokes = new Map<string, VisualPose>();
  readonly #throwers = new Map<string, { visual: Visual; at: number }>();
  readonly #hand = new Vector3();
  readonly #nose = new Vector3();

  constructor(lib: AssetLibrary, volume: BlockVolumeSpec) {
    this.volume = volume;
    this.#lib = lib;
    this.group.name = "entities";
  }

  get size(): number {
    return this.#visuals.size;
  }

  object(id: string): Object3D | undefined {
    return this.#visuals.get(id)?.root;
  }

  setPlantConditions(plants: readonly LabPlant[]): void {
    this.#conditions.clear();
    for (const p of plants) this.#conditions.set(p.ownerId, p.conditionPermille);
    for (const v of this.#visuals.values()) this.#posePlant(v);
  }

  #posePlant(v: Visual): void {
    if (!v.plantParts) return;
    const stress = 1 - (this.#conditions.get(v.id) ?? 1000) / 1000;
    for (const { node, roll, height } of v.plantParts) {
      const lean = roll + stress * 1.15;
      if (node.rotation.z === lean) continue;
      node.rotation.z = lean;
      node.scale.y = height * (1 - stress * 0.43);
      this.shadowRevision++;
    }
  }

  pick(ray: Raycaster, maxDistance = Infinity): string | undefined {
    return this.pickHit(ray, maxDistance)?.id;
  }

  pickHit(ray: Raycaster, maxDistance = Infinity): { id: string; distance: number; waterBodyId?: string } | undefined {
    for (const hit of ray.intersectObject(this.group, true)) {
      if (hit.distance > maxDistance) break;
      const id = visibleEntityId(hit.object);
      if (id !== undefined) {
        const e = this.#visuals.get(id)?.entity;
        const marker = e?.kind === "water" && e.waterBodyId;
        return { id, distance: hit.distance, ...(marker && { waterBodyId: marker }) };
      }
    }
    return undefined;
  }

  creature(id: string): CreatureController | undefined {
    return this.#visuals.get(id)?.creature;
  }

  /**
   * Where a thing is seen. A creature in its bed, on a seat or at its machine is drawn there, up to a metre
   * from its own position (perch.ts). The height stays its own.
   */
  seenAt(id: string, out: Vector3): Vector3 | undefined {
    const v = this.#visuals.get(id);
    if (!v) return undefined;
    if (v.creature) v.creature.root.getWorldPosition(out);
    else out.copy(v.root.position);
    return out.setY(v.root.position.y);
  }

  /** Where the notes come from, in the world: the far end of the flute that it holds to its mouth, or the skin of its drum. */
  instrumentEnd(id: string, out: Vector3): Vector3 | undefined {
    const v = this.#visuals.get(id);
    if (v?.held?.slug === DRUM) {
      const skin = this.#lib.definition(`item.${DRUM}`)?.attachmentPoints.find((p) => p.name === "skin")?.position;
      return skin && v.held.obj?.localToWorld(out.copy(skin));
    }
    return v?.model?.getObjectByName("muzzle")?.localToWorld(out.set(-BLOWN, 0, AT_MOUTH[2]));
  }

  /** What is to be seen of the creature's fishing now, if it fishes. */
  cast(id: string): Cast | undefined {
    return this.#visuals.get(id)?.cast?.seen;
  }

  animal(id: string): AnimalController | undefined {
    return this.#visuals.get(id)?.animal;
  }

  /** The hens that are awake. */
  *hens(): Iterable<string> {
    for (const { id, entity: { animal } } of this.#visuals.values()) if (animal?.species === "animal.hen" && animal.mode !== "sleep") yield id;
  }

  /** The place over an animal's head. */
  overHead(id: string, out: Vector3): Vector3 | undefined {
    const root = this.#visuals.get(id)?.root;
    return root && out.set(root.position.x + Math.sin(root.rotation.y) * HEAD_AHEAD, root.position.y + OVER_HEAD, root.position.z + Math.cos(root.rotation.y) * HEAD_AHEAD);
  }

  /** Where a thing stands, and how large it is by now. */
  standOf(id: string): Stand | undefined {
    const v = this.#visuals.get(id), box = v && this.#lib.definition(v.entity.assetId)?.boundsMeters;
    return box && { at: v.root.position, half: Math.max(box.max.x - box.min.x, box.max.z - box.min.z) / 2, high: box.max.y };
  }

  /** The lamp of a light that was built up again, once its model shows that: in the asset's own `light`, or over the middle of its top. */
  beacon(out: Vector3): Vector3 | undefined {
    for (const v of this.#visuals.values()) {
      if (!v.entity.restoration || v.assetId !== v.entity.assetId || !isBeacon(v.entity, this.restorations)) continue;
      const def = this.#lib.definition(v.assetId), box = def?.boundsMeters;
      const at = def?.attachmentPoints.find((p) => p.name === "light")?.position ?? (box && { x: (box.min.x + box.max.x) / 2, y: box.max.y + LAMP_OVER, z: (box.min.z + box.max.z) / 2 });
      if (at) return v.root.localToWorld(out.copy(at));
    }
    return undefined;
  }

  /** Everything that moves by itself, creatures and animals, as drawn. */
  *movers(): Iterable<Object3D> {
    for (const v of this.#visuals.values()) if (v.creature || v.animal) yield v.root;
  }

  /** Fades a canopy that stands between the camera and the sightline's target. */
  updateOcclusion(sightline: FollowSightline | undefined, dt: number): void {
    for (const v of this.#visuals.values()) {
      const state = v.occlusion;
      if (!state) continue;
      v.root.updateWorldMatrix(true, false);
      if (sightline && (state.line !== sightline || state.revision !== sightline.revision || !state.matrix.equals(v.root.matrixWorld))) {
        state.line = sightline;
        state.revision = sightline.revision;
        state.matrix.copy(v.root.matrixWorld);
        if (v.canopy) {
          v.canopy.mesh.updateWorldMatrix(true, false);
          state.blocksCanopy = sightline.hits(v.canopy.mesh.geometry, v.canopy.mesh.matrixWorld);
        }
      }
      if (v.canopy) {
        const mat = v.canopy.material;
        mat.opacity = approachCoverage(mat.opacity, !!sightline && state.blocksCanopy, dt);
      }
    }
  }

  /** The cells of the doors and windows. */
  *fixtures(): Iterable<BlockPos> {
    for (const { entity: { assetId, construction: c } } of this.#visuals.values()) {
      if (!c || !FIXTURES.has(assetId)) continue;
      const { width, depth } = across(c), high = Math.ceil((this.#lib.definition(assetId)?.boundsMeters.max.y ?? 0) / this.volume.blockMeters);
      for (let y = 0; y < high; y++) for (let z = 0; z < depth; z++) for (let x = 0; x < width; x++) yield { x: c.anchor.x + x, y: c.anchor.y + y, z: c.anchor.z + z };
    }
  }

  /**
   * Takes what stands in a cell that `open` names out of the picture, little by little, and brings it back. It keeps
   * its shadow and its light.
   */
  conceal(open: ((x: number, y: number, z: number) => boolean) | undefined, seconds: number): void {
    if (!open && !this.#veiled) return;
    this.#veiled = 0;
    for (const v of this.#visuals.values()) {
      if (v.passage) continue;
      const c = v.entity.construction, gone = open !== undefined && c !== undefined && v.model !== undefined && standsIn(c, open);
      if (!gone && !v.veil) continue;
      this.#veiled++;
      v.veil ??= veil(v.model!);
      const { left, meshes } = v.veil, was = left.value;
      left.value = MathUtils.clamp(was + (gone ? -seconds : seconds) / OPENING_SECONDS, 0, 1);
      if (left.value === 1) this.#unveil(v);
      else if ((left.value === 0) !== (was === 0)) for (const { mesh } of meshes) {
        // The sun still sees it, and so do the lamps on their own layer.
        mesh.layers[left.value ? "enable" : "disable"](0);
        mesh.layers[left.value ? "disable" : "enable"](SHADOW_LAYER);
      }
    }
  }

  #unveil(v: Visual): void {
    for (const { mesh, material } of v.veil?.meshes ?? []) {
      (mesh.material as Material).dispose();
      mesh.material = material;
      mesh.layers.enable(0);
      mesh.layers.disable(SHADOW_LAYER);
    }
    delete v.veil;
  }

  /** After a seek or on a new stream: draw every creature and door in place, with no ease onto a bed, a seat, a ladder or a step and no swing. */
  settle(): void {
    this.#sought = true;
    for (const v of this.#departed) this.#remove(v);
    for (const v of this.#visuals.values()) {
      v.creature?.settle();
      v.animal?.settle();
      v.feet?.settle();
      v.thrown?.settle();
      if (v.passage) {
        this.#unveil(v);
        v.model?.position.set(0, 0, 0);
        v.model?.rotation.set(0, 0, 0);
        delete v.passage;
        this.shadowRevision++;
      }
      delete v.bodies;
      delete v.picks;
      if (v.next) v.next.at = -Infinity;
    }
  }

  /** Draws the world `dt` seconds after the last frame. A lab says whether it plays, and how many seconds its own time went on. */
  sync(store: WorldStore, interp: PoseInterpolator, dt: number, lamplight: number, lab?: { playing: boolean; played: number }): void {
    const played = lab?.played ?? dt;
    // A paused lab's own time stands still, and the interpolator's runs on.
    const now = Math.min(interp.renderTime, store.simMillis);
    const seen = new Set<string>();
    /** Who sits at a machine now, by the desk's ID. */
    const typing = new Map<string, Object3D>();
    /** The chests that somebody is at. */
    const opened = new Set<string>();
    const wind = setWind(now, store.environment);
    this.deeds = deedsAt(store.recentEvents, now, GLAD_SECONDS);
    this.brought = broughtAt(store.recentEvents, now, MOMENT);
    this.#watchHandling(now);
    this.#layRugs();
    const around: Surroundings = {
      volume: this.volume,
      entities: store.entities,
      objects: this.workshop?.objects ?? [],
      height: (assetId) => this.#lib.definition(assetId)?.boundsMeters.max.y,
      seat: (assetId) => this.#lib.definition(assetId)?.attachmentPoints.find((p) => p.name === "seat")?.position,
      support: (x, y, z) => this.ground?.supportBelow(x, y + this.volume.blockMeters, z)?.topY,
    };
    for (const id of store.sortedIds()) {
      const e = store.entities.get(id)!;
      // The committed plant owns this pivot, including its picking and canopy fade.
      if (this.ground?.store.plant(id)) continue;
      seen.add(id);
      let v = this.#visuals.get(id);
      if (v && v.assetId !== e.assetId) {
        const next = this.#becomes(v, e, store.simMillis, now);
        if (next) {
          this.#remove(v);
          v = next === "new" ? undefined : this.#create(e, next);
        }
      }
      const landing = !v && e.trade && !this.#first && !this.#sought && this.#motion;
      if (!v) v = this.#create(e);
      v.entity = e;
      v.pose = interp.visuals.get(id);
      if (e.creature) this.#fish(v, store, now);
      v.lampStrength = lamplight;
      const { x, y, z } = v.root.position;
      const yaw = v.root.rotation.y;
      this.#place(v, e, around, interp, played);
      if (landing) v.passage = new Passage(v.root, this.ground, store.simMillis, false);
      if (!v.feet && (x !== v.root.position.x || y !== v.root.position.y || z !== v.root.position.z || yaw !== v.root.rotation.y)) this.shadowRevision++;
      this.#float(v);
      v.fire?.update(now);
      if (v.threads) swing(v.threads, now, wind, e.placedItemType === "furniture.kite");
      this.#applyAppearance(v);
      this.#applyWork(v);
      if (v.passage) this.#glide(v, now);
      this.#raiseFlag(v, dt);
      if (v.creature) {
        if (v.pose) {
          const target = v.pose.activity && (store.targetPosition(v.pose.activity, interp.visuals) ?? this.#fireBy(v.pose));
          const perch = perchFor(v.pose, e.creature?.asleep, around);
          if (perch?.kind === "desk") typing.set(v.pose.activity!.targetEntityId!, v.model!);
          v.creature.lift = v.cast?.seen.lift ?? 0;
          v.creature.clock = now / 1000;
          v.creature.into = v.pose.activity ? (now - v.pose.activity.startedTick * this.stepMillis) / 1000 : 0;
          v.creature.paws = this.#drumming(v.pose, now);
          const { activity } = v.pose;
          if ((activity?.kind === "put_in" || activity?.kind === "take_out") && activity.phase === "perform" && activity.targetEntityId) opened.add(activity.targetEntityId);
          this.#picks(v, store, now);
          v.creature.finds = v.picks?.found !== undefined;
          v.creature.update(dt, e, v.pose, targetYaw(target, v.pose), perch, target ? target.y - v.root.position.y : 0);
        }
        this.#applyHeld(v);
        this.#drawTackle(v);
      }
      if (e.animal) this.#drawAnimal(v, e.animal, store.simMillis, now, dt, played);
    }
    for (const v of [...this.#visuals.values()]) {
      if (!seen.has(v.id)) {
        if (v.entity.trade && v.model && this.#motion && !this.#sought) {
          this.#visuals.delete(v.id);
          delete v.root.userData.entityId;
          v.passage = new Passage(v.root, this.ground, store.simMillis, true);
          this.#departed.add(v);
        } else this.#remove(v);
      } else if (v.desk?.update(typing.get(v.id), now, dt, lamplight, this.#sought)) this.shadowRevision++;
      else if (v.lid?.update(opened.has(v.id), !!v.entity.inventory?.items.length, played, this.#sought)) this.shadowRevision++;
    }
    for (const v of this.#departed) {
      if (v.passage!.finished(now)) this.#remove(v);
      else this.#glide(v, now);
    }
    if (seen.size) this.#first = false;
    this.#swingDoors(interp, dt, played, lab?.playing === true);
  }

  #glide(v: Visual, now: number): void {
    if (!v.model || !v.passage) return;
    const left = v.passage.draw(v.model, now);
    if (left < 1) (v.veil ??= veil(v.model)).left.value = left;
    else if (v.veil) this.#unveil(v);
    if (v.passage.finished(now)) delete v.passage;
    this.shadowRevision++;
  }

  #layRugs(): void {
    this.#rugs.length = 0;
    for (const { entity: { assetId, construction: c } } of this.#visuals.values()) {
      const def = c && this.#lib.definition(assetId);
      if (!def || def.blocksNavigation || def.boundsMeters.max.y > RUG_METERS) continue;
      const { x, y, z } = objectStance(c, this.volume), { width, depth } = across(c), half = this.volume.blockMeters / 2;
      this.#rugs.push({ x0: x - width * half, x1: x + width * half, z0: z - depth * half, z1: z + depth * half, y, top: y + def.boundsMeters.max.y });
    }
  }

  /** The paws of a creature that plays the drum: over its skin between two tunes too. */
  #drumming({ activity, heldItem }: VisualPose, now: number): Paws | undefined {
    if (heldItem !== DRUM || activity?.kind !== "play" || activity.phase !== "perform") return undefined;
    const playing = playingAt(activity, now, this.stepMillis);
    return playing ? pawsAt(soundsOf(playing.tune), playing.at) : { right: 1, left: 1 };
  }

  /** Finds out who strokes an animal, and whose paw is about to let go of something. */
  #watchHandling(now: number): void {
    this.#strokes.clear();
    for (const [id, { at }] of this.#throwers) if (Math.abs(now - at) > FORGOTTEN) this.#throwers.delete(id);
    for (const v of this.#visuals.values()) {
      const a = v.creature && v.pose?.activity;
      if (a?.kind !== "handle_animal" || a.phase !== "perform" || !a.targetEntityId) continue;
      if (a.how === "stroke") this.#strokes.set(a.targetEntityId, v.pose!);
      if (a.how === "feed" || a.how === "throw") this.#throwers.set(a.targetEntityId, { visual: v, at: now });
    }
  }

  /** An animal's clip and bearing, what it carries, and what lies there for it. */
  #drawAnimal(v: Visual, newest: AnimalBody, simMillis: number, now: number, dt: number, played: number): void {
    const bodies = v.bodies ??= [{ at: -Infinity, animal: newest }];
    if (bodies.at(-1)!.animal !== newest) bodies.push({ at: simMillis, animal: newest });
    const had = bodies[0]!.animal;
    while (bodies[1] && (bodies[1].at <= now || bodies.length > 64)) bodies.shift();
    const { mode, trust, carries, after } = bodies[0]!.animal;
    const done = lastDeed(this.deeds, v.id), stroker = this.#strokes.get(v.id), { position: at, rotation } = v.root;
    v.animal?.update(dt, mode, v.pose?.visualSpeed ?? 0, {
      trust, carries: carries !== undefined, done,
      strokedFrom: stroker && wrapAngle(Math.atan2(stroker.x - at.x, stroker.z - at.z) - rotation.y),
    });
    if (had.carries && !carries && v.mouthful?.obj && done?.creatureId && (done.deed === "fetched" || done.deed === "brought")) {
      this.#thrownOf(v).give(had.carries, v.mouthful.obj.getWorldPosition(this.#hand), now);
    }
    this.#applyMouthful(v, carries);
    if (!after && !v.thrown) return;
    const thrown = this.#thrownOf(v), thrower = this.#throwers.get(v.id)?.visual;
    const nose = mode === "eat" ? this.#nose.set(at.x + Math.sin(rotation.y) * NOSE, at.y, at.z + Math.cos(rotation.y) * NOSE) : undefined;
    if (thrown.update(after, now, played, had.after === after ? undefined : () => thrower && this.#paw(thrower), nose)) this.shadowRevision++;
    thrown.handOver(now, done?.creatureId === undefined ? undefined : this.#paw(this.#visuals.get(done.creatureId)));
  }

  #thrownOf(v: Visual): Thrown {
    if (!v.thrown) {
      v.thrown = new Thrown(async (slug) => {
        const id = this.#inPaw(slug), t = id === undefined ? undefined : await this.#lib.get(id);
        if (!t || t.placeholder) return biteOf(slug);
        const o = AssetLibrary.instantiate(t);
        if (id === slug) o.scale.setScalar(HELD);
        return o;
      });
      this.group.add(v.thrown.group);
    }
    return v.thrown;
  }

  /** The right paw of a creature as drawn. */
  #paw(v: Visual | undefined): Vector3 | undefined {
    return (v?.model?.getObjectByName("grip_r") ?? v?.model?.getObjectByName("arm_r"))?.getWorldPosition(this.#hand);
  }

  /** Puts what an animal carries between its teeth. */
  #applyMouthful(v: Visual, slug: string | undefined): void {
    if (!v.model || v.mouthful?.slug === slug) return;
    v.mouthful?.obj?.removeFromParent();
    const mouthful = v.mouthful = slug === undefined ? undefined : { slug, obj: undefined as Object3D | undefined };
    const assetId = slug && this.#inPaw(slug), mouth = v.model.getObjectByName("mouth");
    if (!mouthful || !assetId || !mouth) return;
    void this.#lib.get(assetId).then((t) => {
      if (v.mouthful !== mouthful || t.placeholder || !t.def) return;
      const { min, max } = t.def.boundsMeters, { turn, scale } = inMouth(t.def.boundsMeters);
      const o = AssetLibrary.instantiate(t);
      if (turn !== "none") o.rotation[turn] = Math.PI / 2;
      o.scale.setScalar(scale);
      o.position.set(min.x + max.x, min.y + max.y, min.z + max.z).multiplyScalar(-scale / 2).applyQuaternion(o.quaternion);
      mouth.add(o);
      shadesLamps(o);
      mouthful.obj = o;
    });
  }

  /** Remembers what it picks up. Once that is gone from the ground, it has it, and looks at it if it fits its paw. */
  #picks(v: Visual, store: WorldStore, now: number): void {
    const { activity } = v.pose!;
    const id = activity?.kind === "pick_up" && activity.phase === "perform" ? activity.targetEntityId : undefined;
    const picks = v.picks;
    if (picks && !picks.found && !store.entities.has(picks.id)) {
      const slug = this.#visuals.get(picks.id)?.entity.placedItemType;
      if (slug && this.#inPaw(slug)) picks.found = { slug, until: now + LOOKS };
      else delete v.picks;
    } else if (id !== undefined && picks?.id !== id && store.entities.has(id)) v.picks = { id };
    else if (picks && (picks.found ? now >= picks.found.until || now < picks.found.until - LOOKS : id === undefined && store.entities.has(picks.id))) delete v.picks;
  }

  /** The model of an item in a paw: its own, or that of a small thing which looks the same wherever it is. */
  #inPaw(slug: string): string | undefined {
    if (this.#lib.definition(`item.${slug}`)) return `item.${slug}`;
    const def = this.#lib.definition(slug);
    return def && !def.blocksNavigation && def.footprint.width === 1 && def.footprint.depth === 1 && def.boundsMeters.max.y <= IN_PAW ? slug : undefined;
  }

  #swingDoors(interp: PoseInterpolator, dt: number, played: number, playing: boolean): void {
    // A seek is drawn at once. In the run of them that a fast lab plays, only the last is, when it stops there.
    const atOnce = this.#sought ? !playing || this.#calm > APART : this.#swinging && !playing;
    if (this.#sought) this.#swinging = !atOnce;
    else if (!playing || this.#calm > APART) this.#swinging = false;
    this.#calm = this.#sought ? dt : this.#calm + dt;
    this.#sought = false;
    let walkers: Walker[] | undefined;
    for (const v of this.#visuals.values()) {
      const { door } = v, c = v.entity.construction;
      if (!door) continue;
      let turn = 0;
      if (c?.state === "complete") {
        if (!walkers) {
          walkers = [];
          for (const { id, creature, entity: { animal }, pose, root } of this.#visuals.values()) {
            // Of the animals only one that can be won over ever goes indoors.
            if ((creature || animal?.trust) && pose) walkers.push({ x: pose.x, y: root.position.y, z: pose.z, yaw: pose.yaw, speed: pose.visualSpeed, way: interp.way(id, DOOR_AHEAD, goesOn(animal)) });
          }
        }
        const half = this.volume.blockMeters / 2;
        const at: Doorway = { ...objectStance(c, this.volume), halfWidth: c.footprint.width * half, halfDepth: c.footprint.depth * half, leaf: door.leaf };
        turn = door.motion.update(at, walkers, this.#solidFor(v.entity), played, atOnce || !door.seen);
        door.seen = true;
      }
      if (turn === door.turn) continue;
      door.turn = turn;
      const { x, z, yaw } = leafAt(door.leaf, ((c?.footprint.depth ?? 0) * this.volume.blockMeters) / 2, turn);
      door.node.position.x = x;
      door.node.position.z = z;
      door.node.rotation.y = yaw;
      this.shadowRevision++;
    }
  }

  /**
   * Finds what there is to see of a creature's cast. The server clears its activity and its hand between
   * two casts. It sits on with its rod then, until the line is in and a next cast had the time to begin.
   */
  #fish(v: Visual, store: WorldStore, now: number): void {
    delete v.cast;
    const { pose, entity: { creature } } = v;
    let activity: Activity | undefined = pose?.activity;
    if (!pose || (activity && (activity.kind !== "fish" || activity.phase !== "perform"))) return;
    const last = lastDrawnIn(store.recentEvents, v.id, now);
    if (!activity) {
      if (!last || !lingers(last, now) || creature?.asleep || creature?.dozingSince !== undefined || pose.visualSpeed > STILL) return;
      activity = { commandId: last.key, kind: "fish", phase: "perform", progress: 1, startedTick: Math.floor(last.at / this.stepMillis), targetPosition: this.#middle(last.cell) };
      v.pose = { ...pose, activity, heldItem: ROD };
    }
    const reaches = last && drawsIn(last, now) ? this.#middle(last.cell) : activity.targetPosition;
    if (reaches) v.cast = { seen: castAt(activity, last, now, this.stepMillis), reaches };
  }

  #middle(cell: BlockPos): Vec3 {
    const { origin: o, blockMeters: b } = this.volume;
    return { x: o.x + (cell.x + 0.5) * b, y: o.y + (cell.y + 0.5) * b, z: o.z + (cell.z + 0.5) * b };
  }

  /** Hangs the line on the tip of the rod in its paw, and lays the float on the real surface of the water. */
  #drawTackle(v: Visual): void {
    const tip = v.cast && v.held?.obj && this.#lib.definition(`item.${v.held.slug}`)?.attachmentPoints.find((p) => p.name === "tip");
    const water = tip && this.#waterAt(v.cast!.reaches);
    if (!water) return v.tackle?.hide();
    if (!v.tackle) {
      v.tackle = new Tackle(this.#lib, this.workshop?.fishing?.catches.map((c) => c.itemType) ?? []);
      this.group.add(v.tackle.group);
    }
    v.tackle.show(v.cast!.seen, v.held!.obj!.localToWorld(this.#tip.copy(tip!.position)), water);
  }

  /** The surface in the block around `p`, or in the one below when the water has gone down since. */
  #waterAt(p: Vec3): Vector3 | undefined {
    const { origin: o, blockMeters: b } = this.volume;
    const cell = { x: Math.floor((p.x - o.x) / b), y: Math.floor((p.y - o.y) / b), z: Math.floor((p.z - o.z) / b) };
    for (let down = 0; down < 2; down++, cell.y--) {
      const body = this.ground?.waterAtCell(cell);
      if (body) return this.#surface.set(p.x, Math.min(body.levelMm / 1000, o.y + (cell.y + 1) * b), p.z);
    }
    return undefined;
  }

  /** Every fire that burns now, and whether that is behind a door. */
  *fires(): Iterable<{ id: string; closed: boolean }> {
    for (const { id, fire, entity } of this.#visuals.values()) if (fire && stationVariant(entity) === "working") yield { id, closed: fire.closed };
  }

  /** The nearest burning fire that a creature rests at. */
  #fireBy({ x, y, z, activity }: VisualPose): Vec3 | undefined {
    if (activity?.kind !== "rest" || activity.phase !== "perform") return undefined;
    let near = BY_FIRE, by: Vec3 | undefined;
    for (const { fire, entity, root: { position: p } } of this.#visuals.values()) {
      const far = Math.hypot(p.x - x, p.z - z);
      if (!fire || stationVariant(entity) !== "working" || Math.abs(p.y - y) > AS_HIGH || far >= near) continue;
      near = far;
      by = p;
    }
    return by;
  }

  /** What a door's leaf cannot go through: blocks, and the box of every other placed object. */
  #solidFor(door: Entity): Solid {
    const { origin, blockMeters } = this.volume;
    let boxes: Box3[] | undefined;
    const p = new Vector3();
    return (x, y, z) => {
      if (this.ground?.solidAt({ x: Math.floor((x - origin.x) / blockMeters), y: Math.floor((y - origin.y) / blockMeters), z: Math.floor((z - origin.z) / blockMeters) })) return true;
      if (!boxes) {
        boxes = [];
        for (const { entity: { id, assetId, construction: c } } of this.#visuals.values()) {
          if (!c || id === door.id) continue;
          const at = objectStance(c, this.volume), { width, depth } = across(c), half = blockMeters / 2;
          const height = this.#lib.definition(assetId)?.boundsMeters.max.y ?? blockMeters;
          boxes.push(new Box3(new Vector3(at.x - width * half, at.y, at.z - depth * half), new Vector3(at.x + width * half, at.y + height, at.z + depth * half)));
        }
      }
      p.set(x, y, z);
      return boxes.some((box) => box.containsPoint(p));
    };
  }

  /** Every lamp among the entities, burning or not. */
  *lamps(): Iterable<Lamp> {
    for (const v of this.#visuals.values()) yield* v.lights;
  }

  /**
   * What a thing whose asset changed is drawn as from now on: at once as something new, or not yet. An old thing
   * that got a stage back keeps its look until the dust hides it and the new model is there.
   */
  #becomes(v: Visual, { assetId, restoration }: Entity, simMillis: number, now: number): AssetTemplate | "new" | undefined {
    if (!restoration || !v.model) return "new";
    if (v.next?.assetId !== assetId) {
      const next: NonNullable<Visual["next"]> = v.next = { assetId, at: this.#sought ? -Infinity : simMillis + VEILED_MILLIS };
      void this.#lib.get(assetId).then((t) => { next.template = t; });
    }
    return now >= v.next.at ? v.next.template : undefined;
  }

  /** With a `template` that is there already its model is seen in this very frame. */
  #create(e: Entity, template?: AssetTemplate): Visual {
    const root = new Group();
    root.name = `entity_${e.id}`;
    root.userData.entityId = e.id;
    const v: Visual = { id: e.id, entity: e, assetId: e.assetId, pose: undefined, lampStrength: 0, root, model: undefined, creature: undefined, animal: undefined, feet: e.kind === "creature" || e.kind === "animal" ? new Feet() : undefined, variantKey: "", variants: [], floats: [], lights: [], placementWarned: false, offLadder: undefined, held: undefined };
    this.#visuals.set(e.id, v);
    this.group.add(root);
    if (template) this.#attach(v, template);
    else void this.#lib.get(e.assetId).then((t) => this.#attach(v, t));
    return v;
  }

  #attach(v: Visual, t: AssetTemplate): void {
    if (this.#visuals.get(v.id) !== v) return; // removed meanwhile
    const model = AssetLibrary.instantiate(t);
    v.model = model;
    v.root.add(model);
    const fire = Fire.of(model);
    if (fire) v.fire = fire;
    const desk = Desk.of(model);
    if (desk) v.desk = desk;
    const lid = Lid.of(model);
    if (lid) v.lid = lid;
    const cloth = Flag.of(model);
    if (cloth) v.cloth = cloth;
    const threads = threadsOf(model);
    if (threads.length) v.threads = threads;
    bear(model, undefined);
    shadesLamps(model);
    this.shadowRevision++;
    model.traverse((o) => {
      if (isCanopy(o.name) && o instanceof Mesh) {
        const material = canopyMaterial(o.material as Material, false);
        o.material = material;
        v.canopy = { material, mesh: o };
      }
      const h = (o.userData as { symbios?: Hints }).symbios;
      if (!h) return;
      if (h.variant) v.variants.push({ node: o, hints: h });
      if (h.float) v.floats.push(floatingPart(o));
      if (h.light) v.lights.push(authoredLamp(o, h.light));
    });
    if (v.entity.kind === "flora") {
      const stages = v.variants.filter(part => part.hints.variant?.growthStage).map(part => part.node);
      v.plantParts = (stages.length ? stages : [model]).map(node => ({ node, roll: node.rotation.z, height: node.scale.y }));
      this.#posePlant(v);
    }
    const leaf = v.entity.construction && model.getObjectByName("frame") && model.getObjectByName("leaf");
    if (leaf) v.door = { node: leaf, leaf: authoredLeaf(leaf), motion: new Door(), turn: 0, seen: false };
    if (v.canopy) v.occlusion = { revision: -1, matrix: new Matrix4(), blocksCanopy: false };
    const flag = this.workshop?.objects.find((o) => o.itemType === v.entity.placedItemType)?.letterBox && model.getObjectByName("flag");
    if (flag) v.flag = { hinge: hinged(flag), up: this.letterWaits ? 1 : 0 };
    this.#float(v);
    if (t.def?.category === "animal") v.animal = new AnimalController(model, t.clips, v.id, v.entity.animal?.species);
    else if (t.def?.category === "creature" || t.clips.length) v.creature = new CreatureController(model, t.clips);
    this.#applyAppearance(v);
    this.#applyWork(v);
    this.#raiseFlag(v, Infinity);
    if (v.creature) this.#applyHeld(v);
  }

  #place(v: Visual, e: Entity, around: Surroundings, interp: PoseInterpolator, played: number): void {
    const c = e.construction;
    if (c) {
      // Grid-placed: the integer anchor is authoritative (ADR 0012); the pivot is the footprint centre.
      const { x, y, z, yaw } = objectStance(c, this.volume);
      const p = e.transform.position;
      if (!v.placementWarned && (Math.abs(p.x - x) > 0.01 || Math.abs(p.y - y) > 0.01 || Math.abs(p.z - z) > 0.01)) {
        v.placementWarned = true;
        this.warnings.push(`${e.id} ${e.assetId}: transform (${p.x}, ${p.z}) disagrees with construction footprint centre (${x}, ${z}); using the footprint`);
      }
      v.root.position.set(x, y, z);
      v.root.rotation.y = yaw;
      return;
    }
    const pose = v.pose;
    if (pose) {
      let y = pose.y;
      if (v.feet) {
        // On a ladder the rungs hold the creature, not the floor under them, and the step off one goes down to it.
        if (ladderAt(pose, around)) v.offLadder = { x: pose.x, y, z: pose.z };
        else if (v.offLadder) {
          const down = Math.abs(y - footY(this.ground, pose.x, y, pose.z)) < 0.01;
          if (down) v.feet.settle();
          if (down || Math.hypot(pose.x - v.offLadder.x, pose.z - v.offLadder.z) > this.volume.blockMeters) v.offLadder = undefined;
        }
        if (v.offLadder) v.feet.hold(pose);
        else y = v.feet.place(pose, this.#floor, interp.way(v.id, LOOK_AHEAD, goesOn(e.animal)), played);
      }
      v.root.position.set(pose.x, y, pose.z);
      v.root.rotation.y = pose.yaw;
    } else {
      const p = e.transform.position;
      v.root.position.set(p.x, p.y, p.z);
      v.root.rotation.y = e.transform.yaw;
    }
  }

  /**
   * Sets each floating part on the surface of its entity's water body (`levelMm / 1000`), so its lowest
   * point lies on the drawn water as the level moves. Without a verified ground, a body ID or that body,
   * the part keeps its authored height. The asset pivot turns only about y, so this moves the part up or
   * down and nothing else.
   */
  #float(v: Visual): void {
    if (v.floats.length === 0) return;
    const id = v.entity.waterBodyId;
    const body = id === undefined ? undefined : this.ground?.store.waterBody(id);
    for (const f of v.floats) {
      let y = f.rest;
      const parent = f.node.parent;
      if (body !== undefined && parent !== null) {
        parent.updateWorldMatrix(true, false);
        f.node.getWorldPosition(this.#surface).y = body.levelMm / 1000 - f.base;
        y = parent.worldToLocal(this.#surface).y;
      }
      if (f.node.position.y === y) continue;
      f.node.position.y = y;
      this.shadowRevision++;
    }
  }

  #applyAppearance(v: Visual): void {
    const e = v.entity;
    if (v.lights.length) {
      // Placed work lights burn day and night, even under a roof. By day the eye hardly sees it.
      // The item grants that effect, never the mesh alone.
      let strength = v.lampStrength;
      if (e.placedItemType) {
        const rule = this.workshop?.objects.find(obj => obj.itemType === e.placedItemType && obj.assetId === e.assetId);
        strength = e.construction?.state === "complete" && rule?.lightPermille ? MathUtils.lerp(LAMP_BY_DAY, 1, v.lampStrength) : 0;
      }
      for (const lamp of v.lights) lamp.strength = strength * (v.fire?.glow ?? 1);
    }
    if (!v.variants.length) return;
    const stage = e.growth?.stage;
    const r = e.resource;
    const fill = r ? (r.quantity <= 0 ? "empty" : r.quantity / Math.max(1, r.maxQuantity) > 0.6 ? "full" : "partial") : undefined;
    const station = stationVariant(e);
    const key = `${stage}|${fill}|${station}`;
    if (key === v.variantKey) return;
    v.variantKey = key;
    // Growth: the highest available stage not beyond the current one.
    const avail = [...new Set(v.variants.map((x) => x.hints.variant?.growthStage).filter((s): s is GrowthStage => !!s))];
    let pick: GrowthStage | undefined;
    if (avail.length) {
      const cur = stage ? STAGES.indexOf(stage) : STAGES.indexOf("mature");
      const sorted = avail.sort((a, b) => STAGES.indexOf(a) - STAGES.indexOf(b));
      pick = sorted.filter((s) => STAGES.indexOf(s) <= cur).at(-1) ?? sorted[0];
    }
    for (const { node, hints } of v.variants) {
      const vg = hints.variant!;
      let vis = !vg.station || vg.station === station;
      if (vg.growthStage) vis &&= vg.growthStage === pick;
      if (vg.fill) vis &&= fill === undefined ? vg.fill === "full" : vg.fill === fill || (vg.fill === "partial" && fill === "full");
      if (node.visible !== vis) this.shadowRevision++;
      node.visible = vis;
    }
  }

  /** Draws what is written, painted or carved on the object, once that changed. */
  #applyWork(v: Visual): void {
    // The order board has a sign's face. A delivery changes the remaining stacks, not its lettering.
    const words = v.entity.trade?.words;
    if (words && v.work?.seen?.words === words) return;
    const work = words ? { words } : v.entity.work;
    if (!v.model || (v.work ? v.work.seen === work : !work)) return;
    // A snapshot brings the same work as a new object.
    const key = work && JSON.stringify(work);
    const same = v.work?.key === key;
    v.work = { seen: work, key, drawn: v.work?.drawn };
    if (same) return;
    this.#unveil(v);
    v.work.drawn?.dispose();
    const points = this.#lib.definition(v.entity.assetId)?.attachmentPoints ?? [];
    v.work.drawn = work && drawWork(work, (kind) => points.find((p) => p.name === PLACE[kind])?.position);
    if (v.work.drawn) v.model.add(v.work.drawn.group);
    v.cloth?.paint(work?.picture);
    bear(v.model, work);
    this.shadowRevision++;
  }

  #raiseFlag(v: Visual, dt: number): void {
    const { flag } = v;
    if (!flag) return;
    const goal = this.letterWaits ? 1 : 0;
    flag.up = MathUtils.clamp(goal, flag.up - dt / FLAG_SECONDS, flag.up + dt / FLAG_SECONDS);
    // Down, it lies along the side of the box.
    const turn = (1 - MathUtils.smoothstep(flag.up, 0, 1)) * (Math.PI / 2);
    if (flag.hinge.rotation.x === turn) return;
    flag.hinge.rotation.x = turn;
    this.shadowRevision++;
  }

  /** Shows the held item in the right paw, or at the mouth or before the belly while it plays; nothing when no model of it fits there. */
  #applyHeld(v: Visual): void {
    const slug = (v.pose ? v.pose.heldItem : v.entity.creature?.heldItem) ?? v.picks?.found?.slug;
    const playing = v.pose?.activity?.kind === "play";
    if (v.held?.slug === slug && (!v.held || v.held.playing === playing)) return;
    if (v.held?.obj) {
      v.held.obj.removeFromParent();
      this.shadowRevision++;
    }
    v.held = slug ? { slug, playing, obj: undefined } : undefined;
    if (!slug) return;
    const assetId = this.#inPaw(slug);
    if (!assetId) return;
    const held = v.held!;
    void this.#lib.get(assetId).then((t) => {
      if (this.#visuals.get(v.id) !== v || v.held !== held || t.placeholder) return;
      const body = playing && slug === DRUM ? v.model?.getObjectByName("body") : undefined;
      if (body) {
        const o = AssetLibrary.instantiate(t);
        o.position.set(...AT_BELLY);
        body.add(o);
        shadesLamps(o);
        held.obj = o;
        this.shadowRevision++;
        return;
      }
      const mouth = playing ? v.model?.getObjectByName("muzzle") : undefined;
      if (mouth) {
        const o = AssetLibrary.instantiate(t);
        o.rotation.z = ACROSS;
        o.position.set(0, -BLOWN, 0).applyQuaternion(o.quaternion);
        o.position.x += AT_MOUTH[0];
        o.position.y += AT_MOUTH[1];
        o.position.z += AT_MOUTH[2];
        mouth.add(o);
        shadesLamps(o);
        held.obj = o;
        this.shadowRevision++;
        return;
      }
      const grip = v.model?.getObjectByName("grip_r");
      const hand = grip ?? v.model?.getObjectByName("arm_r");
      if (!hand) return;
      const o = AssetLibrary.instantiate(t);
      const socket = t.def?.attachmentPoints.find(point => point.name === "grip");
      if (socket) {
        // Tool +Y points up the shaft. Cant it forward across the paw
        // so a raised arm lifts the head and a downstroke clears the sleeve.
        o.rotation.set(110 * Math.PI / 180, -socket.yaw, 0);
        const p = socket.position;
        o.position.set(-p.x, -p.y, -p.z).applyQuaternion(o.quaternion);
      }
      // A find lies on the tip of its paw, where one sees it too when the paw is before its face.
      if (assetId === slug) {
        o.scale.setScalar(HELD);
        o.position.set(0, -2.5 / 16, 0);
        o.rotation.x = Math.PI / 2;
      }
      if (!grip) {
        o.position.x += HAND_OFFSET[0];
        o.position.y += HAND_OFFSET[1];
        o.position.z += HAND_OFFSET[2];
      }
      hand.add(o);
      shadesLamps(o);
      held.obj = o;
      this.shadowRevision++;
    });
  }

  #remove(v: Visual): void {
    this.group.remove(v.root);
    this.#unveil(v);
    if (v.model) this.shadowRevision++;
    v.canopy?.material.dispose();
    v.work?.drawn?.dispose();
    v.cloth?.dispose();
    v.tackle?.dispose();
    v.thrown?.dispose();
    v.fire?.dispose();
    v.desk?.dispose();
    v.creature?.mixer.stopAllAction();
    v.animal?.mixer.stopAllAction();
    if (!this.#departed.delete(v)) this.#visuals.delete(v.id);
  }
}

/** Whether an animal is on its way somewhere: the stream never says where to. */
const goesOn = (animal: AnimalBody | undefined): boolean => animal?.trust !== undefined && (animal.mode === "walk" || animal.mode === "run" || animal.mode === "flee");

/** Shows the parts of a model that go with what it bears: the rough stone until a shape is carved, and a book shut until it is written in. */
function bear(model: Object3D, work: Work | undefined): void {
  for (const [part, shown] of [["rough", !work?.shape], ["shut", !work?.pages], ["open", !!work?.pages]] as const) {
    const node = model.getObjectByName(part);
    if (node) node.visible = shown;
  }
}

function standsIn(c: Construction, open: (x: number, y: number, z: number) => boolean): boolean {
  const { width, depth } = across(c), { x, y, z } = c.anchor;
  for (let dz = 0; dz < depth; dz++) for (let dx = 0; dx < width; dx++) if (open(x + dx, y, z + dz)) return true;
  return false;
}

/** Gives every part of a model a material of its own that can dissolve. */
function veil(model: Object3D): NonNullable<Visual["veil"]> {
  const left = { value: 1 }, meshes: { mesh: Mesh; material: Material }[] = [];
  model.traverse((mesh) => {
    if (!(mesh instanceof Mesh)) return;
    const material = mesh.material as Material;
    meshes.push({ mesh, material });
    mesh.material = veiled(material, left);
  });
  return { left, meshes };
}

/** The yaw from the creature's own to its target, or undefined without one to turn to. */
function targetYaw(target: Vec3 | undefined, me: VisualPose): number | undefined {
  if (!target || Math.hypot(target.x - me.x, target.z - me.z) < 0.05) return undefined;
  return wrapAngle(Math.atan2(target.x - me.x, target.z - me.z) - me.yaw);
}

/** A floating part as authored: its height, and its lowest point below its joint in world metres. */
function floatingPart(node: Object3D): Visual["floats"][number] {
  node.updateWorldMatrix(true, true);
  const base = new Box3().setFromObject(node).min.y - node.getWorldPosition(new Vector3()).y;
  return { node, rest: node.position.y, base };
}

/** Hangs a letter box's flag on the foot of its pole, where it turns down. */
function hinged(flag: Object3D): Object3D {
  const { parent } = flag;
  const hinge = new Group();
  if (!parent) return hinge;
  parent.updateWorldMatrix(true, true);
  const { min, max } = boxIn(parent.matrixWorld.clone().invert(), flag);
  const half = (max.x - min.x) / 2;
  hinge.position.set(min.x + half, min.y + half, min.z + half);
  flag.position.sub(hinge.position);
  parent.add(hinge);
  hinge.add(flag);
  return hinge;
}

/** The box of everything drawn at and under `node`, whose matrices are up to date, in the frame that `into` leads to. */
function boxIn(into: Matrix4, node: Object3D): Box3 {
  const box = new Box3();
  node.traverse((o) => {
    if (!(o instanceof Mesh)) return;
    o.geometry.computeBoundingBox();
    box.union(o.geometry.boundingBox!.clone().applyMatrix4(new Matrix4().multiplyMatrices(into, o.matrixWorld)));
  });
  return box;
}

/** A door's leaf as authored: where it hangs in the model, and its box about its hinge. */
function authoredLeaf(node: Object3D): Leaf {
  node.updateWorldMatrix(true, true);
  const box = boxIn(node.matrixWorld.clone().invert(), node);
  return { hinge: { x: node.position.x, z: node.position.z }, min: box.min, max: box.max };
}

// Raycaster intersects hidden geometry too. A parent can hide even the entity root.
function visibleEntityId(hit: Object3D): string | undefined {
  let id: string | undefined;
  for (let node: Object3D | null = hit; node; node = node.parent) {
    if (!node.visible) return undefined;
    id ??= node.userData.entityId as string | undefined;
  }
  return id;
}
