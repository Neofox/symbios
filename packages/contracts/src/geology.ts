import type { BlockMaterialSlug, WorldManifest } from "./generated/types.ts";

/** Check material references and exclusions after parsing the manifest.
 * Go validates the full set of generation rules when loading the bundle. */
export function validateGeologySurfaces({ blocks, geology }: WorldManifest): void {
  if (geology === undefined) return;
  const ground = new Set(blocks.materials.filter(m => m.category === "ground").map(m => m.slug));
  const check = (rule: string, names: BlockMaterialSlug[], excluded: BlockMaterialSlug[]) => {
    for (const [i, name] of names.entries()) {
      if (!ground.has(name) || names.indexOf(name) !== i)
        throw new Error(`geology ${rule}: invalid or repeated ground "${name}"`);
      if (excluded.includes(name))
        throw new Error(`geology ${rule}: cannot use fixed surface "${name}"`);
    }
  };
  const { fixedSurfaces, outcropSurfaces, regions, deposits } = geology;
  check("fixedSurfaces", fixedSurfaces, []);
  check("outcropSurfaces", outcropSurfaces, fixedSurfaces);
  for (const region of regions) check(region.id, region.surfaces, fixedSurfaces);
  for (const deposit of deposits) check(deposit.id, deposit.hosts, fixedSurfaces);
}
