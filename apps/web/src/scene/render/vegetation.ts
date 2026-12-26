import type { Entity, Environment, LabPlant, PlantKey, PublicPlant, StaticProp } from "@symbios/contracts";
import { Group, Matrix4, type Raycaster, type Vector3 } from "three";
import type { BlockStore } from "../blocks/store.ts";
import type { AssetLibrary, AssetPiece, AssetTemplate } from "./assets.ts";
import { HIVE, HiveFlight } from "./bees.ts";
import { surfaceCenter } from "./field-overlay.ts";
import { buildInstanceField, pickScenery, type PlacementPose, type PropField } from "./props.ts";

const GROWTH = "flora.growth";
/** A bare (leafless) plant draws as its asset's `.bare` variant: trunk and branches, no crown. */
const BARE = ".bare";
// Authored landmarks keep their own shape through every season, even under stress.
const landmarks = new Set([HIVE, "prop.flower_bank", "flora.giant_mushroom"]);
const families: Record<string, string> = {
  "flora.apple_tree": "orchard", "flora.plum": "orchard", "flora.oak_tree.large": "oak",
  "flora.pine.small": "pine", "flora.pine.tall": "pine", "flora.birch.small": "birch",
  "flora.birch": "birch", "flora.maple": "maple", "flora.tree.round_small": "round",
  "flora.tree.round": "round", "flora.berry_bush": "bush", "flora.shrub": "bush",
  "deco.flower_white": "herb", "deco.mushroom": "mushroom",
};

function appearance(p: PublicPlant, condition?: number) {
  const stock = (item: string) => p.products.find(x => x.itemType === item)?.fill ?? "empty";
  const fruit = stock(p.assetId === "flora.plum" ? "food.plum" : "food.apple");
  const berries = stock("food.berry"), twigs = stock("material.twig");
  const family = families[p.assetId];
  const small = family === "pine" || family === "round" || family === "birch";
  const seed = p.products.find(x => x.itemType.startsWith("seed."));
  // A harvested crop retains its committed stage but loses its seed heads.
  const stage = p.stage === "fruiting" && !family && !landmarks.has(p.assetId) && (!seed || seed.fill === "empty") ? "mature" : p.stage;
  const harvested = (family === "oak" && stock("food.nut") === "empty")
    || (family === "herb" && stock("material.herb") === "empty")
    || (family === "mushroom" && stock("material.mushroom") === "empty");
  const crop = stage === "fruiting" && family && family !== "orchard" && p.assetId !== "flora.berry_bush" && !harvested
    ? family + "_fruiting" : undefined;
  const variant = family && (stage === "seed" || stage === "sprout" || stage === "withered" || (stage === "young" && !small))
    ? family + "_" + stage : undefined;
  // Only soft shoots bend. The soil mound, woody trunks and fallen litter stay anchored.
  const soft = !landmarks.has(p.assetId) && (!family || family === "herb" || stage === "sprout");
  const stress = !soft || stage === "withered" || stage === "seed" ? 0
    : condition !== undefined ? 1 - condition / 1000 : p.condition === "healthy" ? 0 : p.condition === "drooping" ? 0.5 : 1;
  const bare = p.bare === true;
  const key = [p.assetId, stage, fruit, berries, twigs, crop, stress, bare ? "bare" : ""].join("/");
  return { key, variant, stage, fruit, berries, twigs, crop, stress, bare };
}

type Appearance = ReturnType<typeof appearance>;

function selectParts(tpl: AssetTemplate, extra: AssetTemplate, a: Appearance): AssetTemplate {
  const levels = new Map<number, AssetPiece[]>();
  const bend = new Matrix4().makeRotationZ(a.stress * 1.15).multiply(new Matrix4().makeScale(1, 1 - a.stress * 0.43, 1));
  const include = (part: string) => {
    if (part.startsWith("stage_")) return part === "stage_" + a.stage;
    if (part === "windfalls") return a.fruit === "full";
    if (a.bare && part === "branches") return true;
    for (const kind of ["berries", "twigs", "fruit"] as const) {
      if (part === kind + "_partial") return a[kind] !== "empty";
      if (part === kind + "_full") return a[kind] === "full";
    }
    return true;
  };
  for (const [level, pieces] of tpl.levels) {
    const selected = a.variant ? [] : pieces.filter(piece => include(piece.name.split("__")[0]!));
    for (const piece of extra.levels.get(level) ?? extra.levels.get(1)!) {
      const part = piece.name.split("__")[0];
      if (part === a.variant || part === a.crop) selected.push(piece);
    }
    if (selected.length) levels.set(level, selected.map(piece => a.stress && !piece.name.startsWith("mound__")
      ? { ...piece, matrix: bend.clone().multiply(piece.matrix) } : piece));
  }
  if (!levels.size) throw Error("Missing plant stage " + a.key);
  return { ...tpl, levels };
}

interface Batch {
  /** The asset the batch draws: the plant's own, or its leafless variant when the plant is bare and has one. */
  assetId: string;
  look: Appearance;
  members: Map<PlantKey, PlacementPose>;
  field?: PropField;
}

/** One instance per committed owner. Reuse the prop LOD, shadow and crown fade path. */
export class VegetationLayer {
  readonly group = new Group();
  readonly #templates = new Map<string, AssetTemplate>();
  readonly #batches = new Map<string, Batch>();
  readonly #owners = new Map<PlantKey, Batch>();
  readonly #flights = new Map<PlantKey, HiveFlight>();
  readonly #conditions = new Map<PlantKey, number>();
  #props: readonly StaticProp[] | undefined;
  #pivots = new Map<string, StaticProp>();
  #entities: ReadonlyMap<string, Entity> | undefined;
  shadowRevision = 0;

  static async load(lib: AssetLibrary, assets: readonly string[], entities?: ReadonlyMap<string, Entity>): Promise<VegetationLayer> {
    const layer = new VegetationLayer();
    layer.group.name = "vegetation";
    layer.#entities = entities;
    const ids = new Set(assets);
    if (ids.size) ids.add(GROWTH);
    // A broadleaf's leafless variant, where the catalog has one (conifers have none).
    const bare = [...ids].filter(id => lib.definition(id + BARE)).map(id => id + BARE);
    await Promise.all([...ids, ...bare].map(async id => {
      const template = await lib.get(id);
      if (template.placeholder) throw Error("Missing vegetation asset " + id);
      layer.#templates.set(id, template);
    }));
    return layer;
  }

  setConditions(store: BlockStore, plants: readonly LabPlant[]): void {
    const changed = new Set(this.#conditions.keys());
    for (const p of plants) {
      if (this.#conditions.get(p.ownerId) === p.conditionPermille) changed.delete(p.ownerId);
      else changed.add(p.ownerId);
    }
    this.#conditions.clear();
    for (const p of plants) this.#conditions.set(p.ownerId, p.conditionPermille);
    this.sync(store, [...changed]);
  }

  sync(store: BlockStore, changed: readonly PlantKey[]): void {
    if (!changed.length) return;
    if (this.#props !== store.props) {
      this.#props = store.props;
      this.#pivots = new Map(store.props.map(p => [p.id, p]));
    }
    const dirty = new Set<Batch>();
    for (const id of changed) {
      const old = this.#owners.get(id);
      const plant = store.plant(id);
      if (plant) {
        const look = appearance(plant, this.#conditions.get(id));
        const entity = this.#entities?.get(id)?.transform;
        if (id.startsWith("ent_") && !entity) throw Error("Missing named plant " + id);
        const pivot = entity?.position ?? this.#pivots.get(id);
        const [x, y, z] = pivot ? [pivot.x, pivot.y, pivot.z] : surfaceCenter(store.volume, plant.support);
        const pose = old?.members.get(id);
        if (old?.look.key === look.key && pose && pose.x === x && pose.y === y && pose.z === z &&
            pose.rotation === plant.rotation && pose.yaw === entity?.yaw) continue;
        const drawn = look.bare && this.#templates.has(plant.assetId + BARE) ? plant.assetId + BARE : plant.assetId;
        const batch = this.#batches.get(look.key) ?? { assetId: drawn, look, members: new Map<PlantKey, PlacementPose>() };
        this.#batches.set(look.key, batch);
        old?.members.delete(id);
        batch.members.set(id, { id, x, y, z, rotation: plant.rotation, ...(entity && { yaw: entity.yaw }) });
        this.#owners.set(id, batch);
        dirty.add(batch);
      } else {
        this.#owners.delete(id);
        old?.members.delete(id);
      }
      if (old) dirty.add(old);
      const flight = this.#flights.get(id);
      if (flight) {
        flight.dispose();
        this.#flights.delete(id);
      }
      if (plant?.assetId === HIVE && !plant.bare && (plant.stage === "mature" || plant.stage === "fruiting")) {
        const bees = new HiveFlight(this.#owners.get(id)!.members.get(id)!);
        this.#flights.set(id, bees);
        this.group.add(bees.mesh);
      }
    }
    for (const batch of dirty) {
      batch.field?.dispose();
      if (!batch.members.size) {
        this.#batches.delete(batch.look.key);
        continue;
      }
      const tpl = selectParts(this.#templates.get(batch.assetId)!, this.#templates.get(GROWTH)!, batch.look);
      batch.field = buildInstanceField([{ assetId: batch.assetId, tpl, list: [...batch.members.values()] }]);
      batch.field.group.name = batch.look.key;
      this.group.add(batch.field.group);
    }
    if (dirty.size) this.shadowRevision++;
  }

  update(...args: Parameters<PropField["update"]>): void {
    for (const batch of this.#batches.values()) batch.field!.update(...args);
  }

  flyBees(eye: Vector3, millis: number, env: Environment | undefined): void {
    for (const bees of this.#flights.values()) bees.update(eye, millis, env);
  }

  pick(ray: Raycaster, maxDistance = Infinity): PlantKey | undefined {
    return pickScenery(ray, [this.group], maxDistance);
  }

  dispose(): void {
    for (const bees of this.#flights.values()) bees.dispose();
    this.#flights.clear();
    for (const batch of this.#batches.values()) batch.field?.dispose();
    this.#batches.clear();
    this.#owners.clear();
    this.group.removeFromParent();
  }
}
