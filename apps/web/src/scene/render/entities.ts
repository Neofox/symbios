import type { BlockVolumeSpec, Entity, GrowthStage, LabPlant, Vec3, WorkshopRules } from "@symbios/contracts";
import { Box3, Group, type Material, Matrix4, Mesh, type Object3D, type PointLight, Ray, type Raycaster, Vector3 } from "three";
import type { PoseInterpolator, VisualPose } from "../stream/interpolation.ts";
import type { WorldStore } from "../stream/world-store.ts";
import type { Ground } from "../blocks/ground.ts";
import { AssetLibrary, type AssetTemplate } from "./assets.ts";
import { approachCoverage, canopyMaterial, type FollowSightline, isCanopy } from "./follow-occlusion.ts";
import { addAuthoredLight, setLampStrength } from "./lamplight.ts";
import { bubbledMaterial, bubbleUniform, inBubble, writeBubble, type SightBubble } from "./sight-bubble.ts";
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
  /** While the see-through bubble may cut this visual: each of its meshes and the material it drew with before. */
  cut: Map<Mesh, Material | Material[]> | undefined;
}

/** Furniture this close to the line from the camera to the body hides the creature. */
const IN_THE_WAY_METERS = 0.2;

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
  /** The see-through bubble (sight-bubble.ts) as the bubbled materials read it. */
  readonly #bubbleUniform = bubbleUniform();
  #bubble: SightBubble | undefined;
  readonly #axis = new Vector3();
  readonly #centre = new Vector3();
  readonly #body = new Vector3();
  readonly #sight = new Ray();
  /** Each view material a cut visual drew with, and its bubbled copy. */
  readonly #bubbledMaterials = new Map<Material, Material>();
  readonly #box = new Box3();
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
      // A pick passes through the part of a cut visual that the bubble does not draw.
      if (this.#bubble !== undefined && this.#visuals.get(id)?.cut !== undefined && inBubble(this.#bubble, hit.point)) continue;
      return { id, distance: hit.distance };
    }
    return undefined;
  }

  /** The bubble the entities are seen through, if any. */
  get bubble(): SightBubble | undefined {
    return this.#bubble;
  }

  /**
   * Cuts the entities as the terrain is cut (sight-bubble.ts): a visual the hole may reach draws its meshes
   * with bubbled copies of their materials, and its own materials again once the bubble closes or leaves
   * it. A creature is never cut, followed or not. The shadow pass draws every entity whole.
   */
  setBubble(s: SightBubble | undefined): void {
    this.#bubble = s;
    writeBubble(this.#bubbleUniform, s);
    for (const v of this.#visuals.values()) this.#applyBubble(v);
  }

  #applyBubble(v: Visual): void {
    const cut = this.#bubble !== undefined && this.#reaches(v, this.#bubble);
    if (cut === (v.cut !== undefined)) return;
    if (!cut) {
      for (const [mesh, material] of v.cut!) mesh.material = material;
      v.cut = undefined;
      return;
    }
    const was = new Map<Mesh, Material | Material[]>();
    v.model!.traverse((o) => {
      if (!(o instanceof Mesh)) return;
      const m = o.material as Material | Material[];
      was.set(o, m);
      o.material = Array.isArray(m) ? m.map((x) => this.#bubbled(x)) : this.#bubbled(m);
    });
    v.cut = was;
  }

  /**
   * Whether the visual may be cut: its bounding sphere meets the sight lines to the hole. Furniture standing
   * in the creature's room must be on the line to the body itself, so a table beside it is not cut in half,
   * nor a bed, which is lower than that line. The
   * shader then decides per fragment.
   */
  #reaches(v: Visual, s: SightBubble): boolean {
    if (v.model === undefined || v.creature !== undefined || v.entity.kind === "creature") return false;
    v.root.updateWorldMatrix(true, true);
    const b = this.#box.setFromObject(v.model);
    if (b.isEmpty()) return false;
    const { x, y, z, w } = s.view;
    const { min, max } = s.room;
    const axis = this.#axis.set(s.body.x * w - x, s.body.y * w - y, s.body.z * w - z).normalize();
    const centre = b.getCenter(this.#centre);
    const size = b.min.distanceTo(b.max) / 2;
    if (centre.x > min.x && centre.x < max.x && centre.z > min.z && centre.z < max.z && centre.y > min.y && centre.y < max.y) {
      const back = this.#sight.set(this.#body.set(s.body.x, s.body.y, s.body.z), axis.negate());
      return back.intersectsBox(b.expandByScalar(IN_THE_WAY_METERS));
    }
    centre.set(centre.x - s.body.x, centre.y - s.body.y, centre.z - s.body.z);
    const beyond = centre.dot(axis);
    // Nothing past the creature is in the way, and up to it the hole is at most its radius wide.
    return beyond < size && centre.addScaledVector(axis, -beyond).length() < size + s.radius;
  }

  #bubbled(m: Material): Material {
    let copy = this.#bubbledMaterials.get(m);
    if (copy === undefined) {
      copy = bubbledMaterial(m, this.#bubbleUniform);
      this.#bubbledMaterials.set(m, copy);
    }
    return copy;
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
        // A canopy the bubble cuts draws with its bubbled copy.
        const copy = this.#bubbledMaterials.get(mat);
        if (copy !== undefined) copy.opacity = mat.opacity;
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
    const v: Visual = { id: e.id, entity: e, pose: undefined, lampStrength: 0, root, model: undefined, creature: undefined, variantKey: "", variants: [], floats: [], lights: [], placementWarned: false, offLadder: undefined, held: undefined, cut: undefined };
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
    this.#applyBubble(v);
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
    if (v.canopy) {
      v.canopy.material.dispose();
      this.#bubbledMaterials.get(v.canopy.material)?.dispose();
      this.#bubbledMaterials.delete(v.canopy.material);
    }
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
