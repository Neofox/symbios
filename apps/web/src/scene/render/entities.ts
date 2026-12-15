import type { BlockVolumeSpec, Entity, GrowthStage, LabPlant, WorkshopRules } from "@symbios/contracts";
import { Box3, Group, type Material, Matrix4, Mesh, type Object3D, type PointLight, type Raycaster, Vector3 } from "three";
import type { PoseInterpolator, VisualPose } from "../stream/interpolation.ts";
import type { WorldStore } from "../stream/world-store.ts";
import type { Ground } from "../blocks/ground.ts";
import { AssetLibrary, type AssetTemplate } from "./assets.ts";
import { approachCoverage, canopyMaterial, type FollowSightline, isCanopy } from "./follow-occlusion.ts";
import { addAuthoredLight, setLampStrength } from "./lamplight.ts";
import { CreatureController } from "./creature.ts";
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
  cutaway?: string;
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
  cutaways: Object3D[];
  cutawayMeshes: Mesh[];
  interior?: Box3;
  canopy?: { material: Material; mesh: Mesh };
  occlusion?: { line?: FollowSightline; revision: number; matrix: Matrix4; blocksCanopy: boolean; blocksCottage: boolean };
  lights: { light: PointLight; base: number }[];
  placementWarned: boolean;
  plantParts?: { node: Object3D; roll: number; height: number }[];
  /** Held item slug and its visual, parented to the right paw. */
  held: { slug: string; obj: Object3D | undefined } | undefined;
}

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
  #cutaway = false;
  shadowRevision = 0;
  readonly #localTarget = new Vector3();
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
      if (id !== undefined) return { id, distance: hit.distance };
    }
    return undefined;
  }

  creature(id: string): CreatureController | undefined {
    return this.#visuals.get(id)?.creature;
  }

  /** Roof and upper-wall groups hidden (roof cutaway). */
  setCutaway(on: boolean): void {
    this.#cutaway = on;
    for (const v of this.#visuals.values()) this.#showCutaway(v, on);
  }

  get cutaway(): boolean {
    return this.#cutaway;
  }

  updateOcclusion(sightline: FollowSightline | undefined, dt: number, autoCutaway: boolean): void {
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
        if (v.cutaways.length) {
          const inside = v.interior?.containsPoint(v.root.worldToLocal(this.#localTarget.copy(sightline.target)));
          state.blocksCottage = !!inside || v.cutawayMeshes.some((m) => {
            m.updateWorldMatrix(true, false);
            return sightline.hits(m.geometry, m.matrixWorld);
          });
        }
      }
      if (v.canopy) {
        const mat = v.canopy.material;
        mat.opacity = approachCoverage(mat.opacity, !!sightline && state.blocksCanopy, dt);
      }
      this.#showCutaway(v, this.#cutaway || (autoCutaway && !!sightline && state.blocksCottage));
    }
  }

  #showCutaway(v: Visual, cut: boolean): void {
    for (const node of v.cutaways) {
      if (node.visible === !cut) continue;
      node.visible = !cut;
      this.shadowRevision++;
    }
  }

  sync(store: WorldStore, interp: PoseInterpolator, dt: number, lamplight: number): void {
    const seen = new Set<string>();
    for (const id of store.sortedIds()) {
      const e = store.entities.get(id)!;
      // The committed plant owns this pivot, including its picking and cutaway.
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
      this.#place(v, e);
      if (e.kind !== "creature" && (x !== v.root.position.x || y !== v.root.position.y || z !== v.root.position.z || yaw !== v.root.rotation.y)) this.shadowRevision++;
      this.#applyAppearance(v);
      if (v.creature) {
        if (v.pose) v.creature.update(dt, e, v.pose, this.#targetYaw(store, interp, v.pose));
        this.#applyHeld(v);
      }
    }
    for (const v of [...this.#visuals.values()]) if (!seen.has(v.id)) this.#remove(v);
  }

  #create(e: Entity): Visual {
    const root = new Group();
    root.name = `entity_${e.id}`;
    root.userData.entityId = e.id;
    const v: Visual = { id: e.id, entity: e, pose: undefined, lampStrength: 0, root, model: undefined, creature: undefined, variantKey: "", variants: [], cutaways: [], cutawayMeshes: [], lights: [], placementWarned: false, held: undefined };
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
      if (h.cutaway) {
        v.cutaways.push(o);
        o.traverse((child) => {
          if (child instanceof Mesh) v.cutawayMeshes.push(child);
        });
        o.visible = !this.#cutaway;
      }
      if (h.light) v.lights.push(addAuthoredLight(o, h.light));
    });
    if (v.entity.kind === "flora") {
      const stages = v.variants.filter(part => part.hints.variant?.growthStage).map(part => part.node);
      v.plantParts = (stages.length ? stages : [model]).map(node => ({ node, roll: node.rotation.z, height: node.scale.y }));
      this.#posePlant(v);
    }
    if (v.cutaways.length || v.canopy) {
      v.occlusion = { revision: -1, matrix: new Matrix4(), blocksCanopy: false, blocksCottage: false };
    }
    if (v.cutaways.length && t.def) {
      const half = this.volume.blockMeters / 2;
      const x = t.def.footprint.width * half;
      const z = t.def.footprint.depth * half;
      v.interior = new Box3(new Vector3(-x, t.def.boundsMeters.min.y, -z), new Vector3(x, t.def.boundsMeters.max.y, z));
    }
    if (t.def?.category === "creature" || t.clips.length) v.creature = new CreatureController(model, t.clips);
    this.#applyAppearance(v);
    if (v.creature) this.#applyHeld(v);
  }

  #place(v: Visual, e: Entity): void {
    const c = e.construction;
    if (c) {
      // Grid-placed: the integer anchor is authoritative (ADR 0012); the pivot is the footprint centre.
      const odd = c.rotation % 2 === 1;
      const w = odd ? c.footprint.depth : c.footprint.width;
      const d = odd ? c.footprint.width : c.footprint.depth;
      const cs = this.volume.blockMeters;
      const x = this.volume.origin.x + (c.anchor.x + w / 2) * cs;
      const z = this.volume.origin.z + (c.anchor.z + d / 2) * cs;
      const y = this.volume.origin.y + c.anchor.y * cs;
      const p = e.transform.position;
      if (!v.placementWarned && (Math.abs(p.x - x) > 0.01 || Math.abs(p.y - y) > 0.01 || Math.abs(p.z - z) > 0.01)) {
        v.placementWarned = true;
        this.warnings.push(`${e.id} ${e.assetId}: transform (${p.x}, ${p.z}) disagrees with construction footprint centre (${x}, ${z}); using the footprint`);
      }
      v.root.position.set(x, y, z);
      v.root.rotation.y = (c.rotation * Math.PI) / 2;
      return;
    }
    const pose = v.pose;
    if (pose) {
      const y = e.kind === "creature" ? footY(this.ground, pose.x, pose.y, pose.z) : pose.y;
      v.root.position.set(pose.x, y, pose.z);
      v.root.rotation.y = pose.yaw;
    } else {
      const p = e.transform.position;
      v.root.position.set(p.x, p.y, p.z);
      v.root.rotation.y = e.transform.yaw;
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

  #targetYaw(store: WorldStore, interp: PoseInterpolator, me: VisualPose): number | undefined {
    if (!me.activity) return undefined;
    const target = store.targetPosition(me.activity, interp.visuals);
    if (!target) return undefined;
    const { x: tx, z: tz } = target;
    if (Math.hypot(tx - me.x, tz - me.z) < 0.05) return undefined;
    return wrapAngle(Math.atan2(tx - me.x, tz - me.z) - me.yaw);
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
    v.creature?.mixer.stopAllAction();
    this.#visuals.delete(v.id);
  }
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
