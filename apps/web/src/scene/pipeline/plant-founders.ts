import {
  comparePlantKeys, type Entity, type PlantFounder, type PlantProduct, type PublicPlant,
  type SpeciesProfile, type StageProfile, type StaticProp, type WorldManifest,
} from "@symbios/contracts";

function project(f: PlantFounder, sp: SpeciesProfile, st: StageProfile, assetId: string, rotation: number): PublicPlant {
  const products = sp.yields.filter(y => y.mode !== "disperse" && y.stages.includes(f.stage)).map((y): PlantProduct => {
    const n = f.products.find(p => p.itemType === y.itemType)?.quantity ?? 0;
    return { itemType: y.itemType, fill: n === 0 ? "empty" : 5 * n > 3 * y.quantity ? "full" : "partial" };
  }).sort((a, b) => a.itemType < b.itemType ? -1 : a.itemType > b.itemType ? 1 : 0);
  return {
    ownerId: f.ownerId, species: f.species, support: f.support, assetId, stage: f.stage,
    condition: f.conditionPermille < 300 ? "wilted" : f.conditionPermille < 600 ? "drooping" : "healthy",
    width: st.width, depth: st.depth, height: st.height, rotation, products,
  };
}

/** Resolve scenery from unique stage defaults or explicit per-owner stock.
 * Pass the entity seed at export time to also seal the named plants. */
export function openingPlants(m: WorldManifest, props: readonly StaticProp[], entities?: readonly Entity[]): PublicPlant[] {
  const { origin, blockMeters } = m.blocks.volume;
  const species = new Map(m.vegetation.species.map(sp => [sp.slug, sp]));
  const founders = new Map(m.vegetation.founders.map(f => [f.ownerId, f]));
  if (founders.size !== m.vegetation.founders.length) throw new Error("duplicate founder");
  const kinds = new Map(m.scenery.flatMap(k => k.assetIds.map(a => [a, k] as const)));
  const plants: PublicPlant[] = [];
  const stems = new Set<string>();
  function add(id: string, slug: string, asset: string, rotation: number, pos: StaticProp | Entity["transform"]["position"]) {
    const support = {
      x: Math.floor((pos.x - origin.x) / blockMeters), y: (pos.y - origin.y) / blockMeters - 1,
      z: Math.floor((pos.z - origin.z) / blockMeters),
    };
    const sp = species.get(slug);
    const override = founders.get(id);
    const stages = sp?.stages.filter(st => st.assets.includes(asset) && (override ? override.stage === st.stage : st.opening));
    const st = stages?.[0];
    if (!sp || stages?.length !== 1 || !st || (override && override.species !== slug)) {
      throw new Error(`invalid opening for ${id} (${asset}, ${slug})`);
    }
    const f = override ?? { ...st.opening!, ownerId: id, species: slug, stage: st.stage, support };
    if (!Number.isInteger(support.y) || f.support.x !== support.x || f.support.y !== support.y || f.support.z !== support.z) {
      throw new Error(`wrong support for ${id}`);
    }
    const key = JSON.stringify(support);
    if (stems.has(key)) throw new Error(`duplicate stem at ${key}`);
    stems.add(key);
    founders.delete(id);
    plants.push(project(f, sp, st, asset, rotation));
  }
  for (const e of entities ?? []) {
    if (e.kind !== "flora") continue;
    const f = founders.get(e.id);
    if (!f) throw new Error(`unbound flora ${e.id}`);
    const turns = e.transform.yaw / (Math.PI / 2);
    add(e.id, f.species, e.assetId, (Math.sign(turns) * Math.round(Math.abs(turns)) % 4 + 4) % 4, e.transform.position);
  }
  for (const p of props) {
    const kind = kinds.get(p.assetId);
    if (!kind) throw new Error(`unbound prop ${p.id}`);
    if (kind.species) add(p.id, kind.species, p.assetId, p.rotation, p);
    else if (founders.has(p.id)) throw new Error(`unbound founder ${p.id}`);
  }
  for (const id of founders.keys()) {
    if (entities || id.startsWith("scn_")) throw new Error(`unbound founder ${id}`);
  }
  return plants.sort((a, b) => comparePlantKeys(a.ownerId, b.ownerId));
}
