import type { BlockVolumeSpec, Entity, GrowthStage, LabPlant, Vec3, WorkshopRules } from "@symbios/contracts";
import { Box3, Group, type Material, Matrix4, Mesh, type Object3D, type PointLight, type Raycaster, Vector3 } from "three";
import type { PoseInterpolator, VisualPose } from "../stream/interpolation.ts";
import type { WorldStore } from "../stream/world-store.ts";
import type { Ground } from "../blocks/ground.ts";
import { AssetLibrary, type AssetTemplate } from "./assets.ts";
import { approachCoverage, canopyMaterial, type FollowSightline, isCanopy } from "./follow-occlusion.ts";
import { addAuthoredLight, setLampStrength } from "./lamplight.ts";
import { SeeThrough } from "./see-through.ts";
import { MIDDLE_METERS, type SightBubble } from "./sight-bubble.ts";
import { CreatureController } from "./creature.ts";
import { ladderAt, objectStance, perchFor, type Surroundings } from "./perch.ts";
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

interface Hints {
  /** The part rides on its entity's water body surface (lily pads). */
  float?: true;
  variant?: { station?: ReturnType<typeof stationVariant>; growthStage?: GrowthStage; fill?: "full" | "partial" | "empty" };
  light?: { color: string; intensity: number; distance: number };
}

interface Visual {
  id: string;
  /** Latest projection, including changes received while the model was loading. */
  entity: Entity;
  /** The displayed sample can lag behind the projection by several ticks. */
  pose: VisualPose | undefined;
  lampStrength: number;
  root: Group;
  model: Object3D | undefined;
  creature: CreatureController | undefined;
  variantKey: string;
  variants: { node: Object3D; hints: Hints }[];
  /** Parts on a water surface: the node, its authored height and its lowest point below its joint, in metres. */
  floats: { node: Object3D; rest: number; base: number }[];
  canopy?: { material: Material; mesh: Mesh };
  occlusion?: { line?: FollowSightline; revision: number; matrix: Matrix4; blocksCanopy: boolean };
  lights: { light: PointLight; base: number }[];
  placementWarned: boolean;
  /** Stepping off a ladder: where it left the rungs, until it is on the floor beside it. */
  offLadder: Vec3 | undefined;
  plantParts?: { node: Object3D; roll: number; height: number }[];
  /** Held item slug and its visual, parented to the right paw. */
  held: { slug: string; obj: Object3D | undefined } | undefined;
  /** How a placed object draws with the see-through bubble; none for what was not built or placed. */
  seeThrough?: SeeThrough;
}

/** From the rig's `body` joint, at the hips, to the middle of the creature along its spine, in metres. */
const SPINE_METERS = 0.65;

/** Paw position in the arm_r joint frame (metres): just in front of the paw. */
const HAND_OFFSET: [number, number, number] = [0, -4 / 16, 1.2 / 16];

/**
 * Cosmetic foot placement, never authoritative: the top of the block support near an interpolated
 * pose, probed one block above it, so a creature halfway up a step meets the step and one under a
 * bridge or a cave roof stays on the ground below it. Without support within about one block (or
 * without a verified ground), the pose's own Y is kept.
 */
export function footY(ground: Ground | undefined, x: number, y: number, z: number): number {
  if (ground === undefined) return y;
  const bm = ground.store.volume.blockMeters;
  const top = ground.supportBelow(x, y + bm, z)?.topY;
  return top !== undefined && Math.abs(top - y) <= bm * 1.1 ? top : y;
}

export class EntityRegistry {
  readonly group = new Group();
  readonly #visuals = new Map<string, Visual>();
  readonly #lib: AssetLibrary;
  /** The verified block world's queries, for cosmetic foot placement; set by the scene. */
  ground: Ground | undefined;
  volume: BlockVolumeSpec;
  workshop: WorkshopRules | undefined;
  readonly #conditions = new Map<string, number>();
  shadowRevision = 0;
  readonly #surface = new Vector3();
  #bubble: SightBubble | undefined;
  readonly warnings: string[] = [];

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

  pickHit(ray: Raycaster, maxDistance = Infinity): { id: string; distance: number } | undefined {
    for (const hit of ray.intersectObject(this.group, true)) {
      if (hit.distance > maxDistance) break;
      const id = visibleEntityId(hit.object);
      if (id === undefined) continue;
      // A pick passes through what the bubble cuts or fades.
      if (this.#visuals.get(id)?.seeThrough?.passes(this.#bubble, hit.point)) continue;
      return { id, distance: hit.distance };
    }
    return undefined;
  }

  /** Draws the placed objects as the bubble needs them (see-through.ts), easing over `dt` seconds. */
  setBubble(s: SightBubble | undefined, dt: number): void {
    this.#bubble = s;
    for (const v of this.#visuals.values()) v.seeThrough?.update(s, dt);
  }

  /** The middle of an entity's body as it is drawn, which may lie on a bed away from its feet; over its feet until its model is there. */
  drawnBody(id: string, out: Vector3): Vector3 | undefined {
    const v = this.#visuals.get(id);
    if (v === undefined) return undefined;
    const body = v.model?.getObjectByName("body");
    if (body === undefined) return out.copy(v.root.position).setY(v.root.position.y + MIDDLE_METERS);
    body.updateWorldMatrix(true, false);
    return body.localToWorld(out.set(0, SPINE_METERS, 0));
  }

  creature(id: string): CreatureController | undefined {
    return this.#visuals.get(id)?.creature;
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

  /** After a seek or on a new stream: draw every creature in place, with no ease onto a bed, a seat or a ladder. */
  settle(): void {
    for (const v of this.#visuals.values()) v.creature?.settle();
  }

  sync(store: WorldStore, interp: PoseInterpolator, dt: number, lamplight: number): void {
    const seen = new Set<string>();
    const around: Surroundings = {
      volume: this.volume,
      entities: store.entities,
      objects: this.workshop?.objects ?? [],
      height: (assetId) => this.#lib.definition(assetId)?.boundsMeters.max.y,
      support: (x, y, z) => this.ground?.supportBelow(x, y + this.volume.blockMeters, z)?.topY,
    };
    for (const id of store.sortedIds()) {
      const e = store.entities.get(id)!;
      // The committed plant owns this pivot, including its picking and canopy fade.
      if (this.ground?.store.plant(id)) continue;
      seen.add(id);
      let v = this.#visuals.get(id);
      if (v && v.entity.assetId !== e.assetId) {
        this.#remove(v);
        v = undefined;
      }
      if (!v) v = this.#create(e);
      v.entity = e;
      v.pose = interp.visuals.get(id);
      v.lampStrength = lamplight;
      const { x, y, z } = v.root.position;
      const yaw = v.root.rotation.y;
      this.#place(v, e, around);
      if (e.kind !== "creature" && (x !== v.root.position.x || y !== v.root.position.y || z !== v.root.position.z || yaw !== v.root.rotation.y)) this.shadowRevision++;
      this.#float(v);
      this.#applyAppearance(v);
      if (v.creature) {
        if (v.pose) {
          const target = v.pose.activity && store.targetPosition(v.pose.activity, interp.visuals);
          v.creature.update(dt, e, v.pose, targetYaw(target, v.pose), perchFor(v.pose, e.creature?.asleep, around), target ? target.y - v.root.position.y : 0);
        }
        this.#applyHeld(v);
      }
    }
    for (const v of [...this.#visuals.values()]) if (!seen.has(v.id)) this.#remove(v);
  }

  #create(e: Entity): Visual {
    const root = new Group();
    root.name = `entity_${e.id}`;
    root.userData.entityId = e.id;
    const v: Visual = { id: e.id, entity: e, pose: undefined, lampStrength: 0, root, model: undefined, creature: undefined, variantKey: "", variants: [], floats: [], lights: [], placementWarned: false, offLadder: undefined, held: undefined };
    this.#visuals.set(e.id, v);
    this.group.add(root);
    void this.#lib.get(e.assetId).then((t) => this.#attach(v, t));
    return v;
  }

  #attach(v: Visual, t: AssetTemplate): void {
    if (this.#visuals.get(v.id) !== v) return; // removed meanwhile
    const model = AssetLibrary.instantiate(t);
    v.model = model;
    v.root.add(model);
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
      if (h.light) v.lights.push(addAuthoredLight(o, h.light));
    });
    if (v.entity.kind === "flora") {
      const stages = v.variants.filter(part => part.hints.variant?.growthStage).map(part => part.node);
      v.plantParts = (stages.length ? stages : [model]).map(node => ({ node, roll: node.rotation.z, height: node.scale.y }));
      this.#posePlant(v);
    }
    if (v.canopy) v.occlusion = { revision: -1, matrix: new Matrix4(), blocksCanopy: false };
    this.#float(v);
    if (t.def?.category === "creature" || t.clips.length) v.creature = new CreatureController(model, t.clips);
    this.#applyAppearance(v);
    if (v.creature) this.#applyHeld(v);
    if (v.entity.construction) v.seeThrough = new SeeThrough(model, v.entity.assetId);
  }

  #place(v: Visual, e: Entity, around: Surroundings): void {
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
      if (e.kind === "creature") {
        // On a ladder the rungs hold the creature, not the floor under them, and the step off one goes down to it.
        const floor = footY(this.ground, pose.x, pose.y, pose.z);
        if (ladderAt(pose, around)) v.offLadder = { x: pose.x, y, z: pose.z };
        else {
          const off = v.offLadder;
          if (!off || Math.abs(y - floor) < 0.01 || Math.hypot(pose.x - off.x, pose.z - off.z) > this.volume.blockMeters) {
            v.offLadder = undefined;
            y = floor;
          }
        }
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
      // Placed work lights burn steadily, even under a roof in daylight.
      // The item grants that effect, never the mesh alone.
      let strength = v.lampStrength;
      if (e.placedItemType) {
        const rule = this.workshop?.objects.find(obj => obj.itemType === e.placedItemType && obj.assetId === e.assetId);
        strength = e.construction?.state === "complete" && rule?.lightPermille ? 1 : 0;
      }
      for (const lamp of v.lights) setLampStrength(lamp, strength);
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

  /** Shows the held item (asset `item.<slug>`) in the right paw; nothing when the item has no asset. */
  #applyHeld(v: Visual): void {
    const slug = v.pose ? v.pose.heldItem : v.entity.creature?.heldItem;
    if ((v.held?.slug ?? undefined) === slug) return;
    if (v.held?.obj) {
      v.held.obj.removeFromParent();
      this.shadowRevision++;
    }
    v.held = slug ? { slug, obj: undefined } : undefined;
    if (!slug) return;
    const assetId = `item.${slug}`;
    if (!this.#lib.definition(assetId)) return;
    const held = v.held!;
    void this.#lib.get(assetId).then((t) => {
      if (this.#visuals.get(v.id) !== v || v.held !== held || t.placeholder) return;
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
      if (!grip) {
        o.position.x += HAND_OFFSET[0];
        o.position.y += HAND_OFFSET[1];
        o.position.z += HAND_OFFSET[2];
      }
      hand.add(o);
      held.obj = o;
      this.shadowRevision++;
    });
  }

  #remove(v: Visual): void {
    this.group.remove(v.root);
    if (v.model) this.shadowRevision++;
    v.canopy?.material.dispose();
    v.seeThrough?.dispose();
    v.creature?.mixer.stopAllAction();
    this.#visuals.delete(v.id);
  }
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

// Raycaster intersects hidden geometry too. A parent can hide even the entity root.
function visibleEntityId(hit: Object3D): string | undefined {
  let id: string | undefined;
  for (let node: Object3D | null = hit; node; node = node.parent) {
    if (!node.visible) return undefined;
    id ??= node.userData.entityId as string | undefined;
  }
  return id;
}
