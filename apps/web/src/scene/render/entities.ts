import type { Entity, GrowthStage } from "@symbios/contracts";
import { Group, type Object3D, PointLight } from "three";
import type { PoseInterpolator } from "../stream/interpolation.ts";
import type { WorldStore } from "../stream/world-store.ts";
import { heightAt, type RampDir, type TerrainData } from "../terrain/terrain-data.ts";
import { AssetLibrary, type AssetTemplate } from "./assets.ts";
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

interface Hints {
  cutaway?: string;
  variant?: { growthStage?: GrowthStage; fill?: "full" | "partial" | "empty" };
  light?: { color: string; intensity: number; distance: number };
}

interface Visual {
  id: string;
  assetId: string;
  root: Group;
  model: Object3D | undefined;
  creature: CreatureController | undefined;
  variantKey: string;
  variants: { node: Object3D; hints: Hints }[];
  cutaways: Object3D[];
  lights: { light: PointLight; base: number }[];
  placementWarned: boolean;
  /** Held item slug and its visual, parented to the right paw. */
  held: { slug: string; obj: Object3D | undefined } | undefined;
}

/** Paw position in the arm_r joint frame (metres): just in front of the paw. */
const HAND_OFFSET: [number, number, number] = [0, -4 / 16, 1.2 / 16];

export class EntityRegistry {
  readonly group = new Group();
  readonly #visuals = new Map<string, Visual>();
  readonly #lib: AssetLibrary;
  readonly #terrain: TerrainData;
  readonly #ramps: Map<number, RampDir>;
  #cutaway = false;
  readonly warnings: string[] = [];

  constructor(lib: AssetLibrary, terrain: TerrainData, ramps: Map<number, RampDir>) {
    this.#lib = lib;
    this.#terrain = terrain;
    this.#ramps = ramps;
    this.group.name = "entities";
  }

  get size(): number {
    return this.#visuals.size;
  }

  object(id: string): Object3D | undefined {
    return this.#visuals.get(id)?.root;
  }

  creature(id: string): CreatureController | undefined {
    return this.#visuals.get(id)?.creature;
  }

  /** Roof and upper-wall groups hidden (roof cutaway). */
  setCutaway(on: boolean): void {
    this.#cutaway = on;
    for (const v of this.#visuals.values()) for (const n of v.cutaways) n.visible = !on;
  }

  get cutaway(): boolean {
    return this.#cutaway;
  }

  sync(store: WorldStore, interp: PoseInterpolator, dt: number, night: number): void {
    const seen = new Set<string>();
    for (const id of store.sortedIds()) {
      const e = store.entities.get(id)!;
      seen.add(id);
      let v = this.#visuals.get(id);
      if (v && v.assetId !== e.assetId) {
        this.#remove(v);
        v = undefined;
      }
      if (!v) v = this.#create(e);
      this.#place(v, e, interp);
      this.#applyVariants(v, e);
      for (const l of v.lights) l.light.intensity = l.base * night;
      if (v.creature) {
        const pose = interp.visuals.get(id);
        if (pose) v.creature.update(dt, e, pose, this.#targetYaw(store, interp, e, pose.yaw));
        this.#applyHeld(v, e.creature?.heldItem);
      }
    }
    for (const v of [...this.#visuals.values()]) if (!seen.has(v.id)) this.#remove(v);
  }

  #create(e: Entity): Visual {
    const root = new Group();
    root.name = `entity_${e.id}`;
    root.userData.entityId = e.id;
    const v: Visual = { id: e.id, assetId: e.assetId, root, model: undefined, creature: undefined, variantKey: "", variants: [], cutaways: [], lights: [], placementWarned: false, held: undefined };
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
    model.traverse((o) => {
      const h = (o.userData as { symbios?: Hints }).symbios;
      if (!h) return;
      if (h.variant) v.variants.push({ node: o, hints: h });
      if (h.cutaway) {
        v.cutaways.push(o);
        o.visible = !this.#cutaway;
      }
      if (h.light) {
        const light = new PointLight(h.light.color, 0, h.light.distance, 1.6);
        light.castShadow = false;
        o.add(light);
        v.lights.push({ light, base: h.light.intensity });
      }
    });
    if (t.def?.category === "creature" || t.clips.length) v.creature = new CreatureController(model, t.clips);
    v.variantKey = "";
  }

  #place(v: Visual, e: Entity, interp: PoseInterpolator): void {
    const c = e.construction;
    if (c) {
      // Grid-placed: the integer anchor is authoritative (ADR 0003); the pivot is the footprint centre.
      const odd = c.rotation % 2 === 1;
      const w = odd ? c.footprint.depth : c.footprint.width;
      const d = odd ? c.footprint.width : c.footprint.depth;
      const cs = this.#terrain.cellSizeMeters;
      const x = this.#terrain.worldGrid.origin.x + (c.anchor.x + w / 2) * cs;
      const z = this.#terrain.worldGrid.origin.z + (c.anchor.z + d / 2) * cs;
      const p = e.transform.position;
      if (!v.placementWarned && (Math.abs(p.x - x) > 0.01 || Math.abs(p.z - z) > 0.01)) {
        v.placementWarned = true;
        this.warnings.push(`${e.id} ${e.assetId}: transform (${p.x}, ${p.z}) disagrees with construction footprint centre (${x}, ${z}); using the footprint`);
      }
      v.root.position.set(x, p.y, z);
      v.root.rotation.y = (c.rotation * Math.PI) / 2;
      return;
    }
    const pose = interp.visuals.get(e.id);
    if (pose) {
      let y = pose.y;
      if (e.kind === "creature") {
        // Cosmetic foot placement: follow the shared terrain (stairs) when close to it.
        const ground = heightAt(this.#terrain, pose.x, pose.z, this.#ramps);
        if (Math.abs(ground - pose.y) < 0.55) y = ground;
      }
      v.root.position.set(pose.x, y, pose.z);
      v.root.rotation.y = pose.yaw;
    } else {
      const p = e.transform.position;
      v.root.position.set(p.x, p.y, p.z);
      v.root.rotation.y = e.transform.yaw;
    }
  }

  #applyVariants(v: Visual, e: Entity): void {
    if (!v.variants.length) return;
    const stage = e.growth?.stage;
    const r = e.resource;
    const fill = r ? (r.quantity <= 0 ? "empty" : r.quantity / Math.max(1, r.maxQuantity) > 0.6 ? "full" : "partial") : undefined;
    const key = `${stage}|${fill}`;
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
      let vis = true;
      if (vg.growthStage) vis &&= vg.growthStage === pick;
      if (vg.fill) vis &&= fill === undefined ? vg.fill === "full" : vg.fill === fill || (vg.fill === "partial" && fill === "full");
      node.visible = vis;
    }
  }

  #targetYaw(store: WorldStore, interp: PoseInterpolator, e: Entity, yaw: number): number | undefined {
    const a = e.activity;
    if (!a) return undefined;
    const me = interp.visuals.get(e.id);
    if (!me) return undefined;
    let tx: number | undefined;
    let tz: number | undefined;
    if (a.targetEntityId) {
      const t = interp.visuals.get(a.targetEntityId) ?? store.entities.get(a.targetEntityId)?.transform.position;
      if (t) {
        tx = t.x;
        tz = t.z;
      }
    } else if (a.targetPosition) {
      tx = a.targetPosition.x;
      tz = a.targetPosition.z;
    }
    if (tx === undefined || tz === undefined) return undefined;
    if (Math.hypot(tx - me.x, tz - me.z) < 0.05) return undefined;
    return wrapAngle(Math.atan2(tx - me.x, tz - me.z) - yaw);
  }

  /** Shows the held item (asset `item.<slug>`) in the right paw; nothing when the item has no asset. */
  #applyHeld(v: Visual, slug: string | undefined): void {
    if ((v.held?.slug ?? undefined) === slug) return;
    v.held?.obj?.removeFromParent();
    v.held = slug ? { slug, obj: undefined } : undefined;
    if (!slug) return;
    const assetId = `item.${slug}`;
    if (!this.#lib.definition(assetId)) return;
    const held = v.held!;
    void this.#lib.get(assetId).then((t) => {
      if (v.held !== held || t.placeholder) return;
      const grip = v.model?.getObjectByName("grip_r");
      const hand = grip ?? v.model?.getObjectByName("arm_r");
      if (!hand) return;
      const o = AssetLibrary.instantiate(t);
      if (!grip) o.position.set(...HAND_OFFSET);
      hand.add(o);
      held.obj = o;
    });
  }

  #remove(v: Visual): void {
    this.group.remove(v.root);
    v.creature?.mixer.stopAllAction();
    this.#visuals.delete(v.id);
  }
}
