// Additional parts for plants whose main GLB is a mature silhouette. The
// renderer selects individual parts, retaining the pivot and the 1/16 m grid.
import type { AssetSource, PartDef } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "flora.growth",
  version: 1,
  category: "flora",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: false,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const { c } = ctx;
    const parts: PartDef[] = [];
    const volume = () => new Vol(ctx, [-12, 0, -12], [11, 31, 11]);
    for (const [family, leaf, light] of [
      ["oak", "oak.mid", "oak.sun"], ["round", "oak.light", "oak.sun"],
      ["maple", "maple.red", "maple.orange"], ["birch", "birch.leaf", "birch.leaf_light"],
      ["pine", "pine.mid", "pine.light"], ["orchard", "apple.leaf", "apple.leaf_light"],
      ["bush", "bush.mid", "bush.light"], ["herb", "carrot.leaf", "carrot.leaf_light"],
    ] as const) {
      const bud = volume();
      bud.box(-1, 0, 0, 0, 0, 0, c("bark.light")).set(0, 1, 0, c(light));
      parts.push(bud.part(family + "_seed"));
      const sprout = volume();
      sprout.box(0, 0, 0, 0, 3, 0, c(leaf));
      if (family === "pine") {
        for (let i = 0; i < 3; i++) sprout.box(i - 2, 2 + 2 * i, i - 2, 2 - i, 3 + 2 * i, 2 - i, c(i ? light : leaf));
      } else if (family === "herb") {
        sprout.box(-1, 1, 0, 1, 1, 0, c(light));
      } else {
        sprout.box(-3, 3, -1, -1, 3, 1, c(leaf)).box(-4, 4, -1, -2, 4, 0, c(light));
        sprout.box(1, 2, 0, 2, 3, 1, c(leaf)).box(2, 4, 0, 3, 4, 1, c(light));
        sprout.box(0, 4, -2, 1, 5, -1, c(light));
      }
      parts.push(sprout.part(family + "_sprout", { sway: { fromY: 0, ramp: 6 } }));

      const woody = family !== "herb" && family !== "bush";
      const bark = c(woody ? (family === "birch" ? "birch.bark" : "bark.mid") : leaf);
      const dead = volume();
      if (woody) {
        dead.cyl(0, 0, 3.5, 0, 6, bark).cyl(0, 0, 2.6, 7, 8, c("bark.light"));
        dead.box(-3, 7, 0, -2, 10, 1, bark).box(1, 6, -2, 2, 9, -1, bark);
      }
      for (let i = 0; i < 15; i++) {
        const radius = (woody ? 4 : 0) + i % 6;
        const x = Math.round(Math.cos(i * 2.4) * radius), z = Math.round(Math.sin(i * 2.4) * radius);
        dead.box(x, 0, z, x + 1, 0, z + i % 3, c(i % 3 ? "straw.dark" : "leaf.litter_red"));
      }
      parts.push(dead.part(family + "_withered"));

      // Pine, round and birch have dedicated small trees in the catalog.
      if (family === "pine" || family === "round" || family === "birch") continue;
      const young = volume();
      if (family === "herb") {
        young.box(0, 0, 0, 0, 3, 0, c(leaf)).box(-1, 2, 0, 1, 2, 0, c(light));
        young.set(0, 4, 0, c("flower.center"));
        parts.push(young.part("herb_young"));
        continue;
      }
      const h = woody ? 18 : 4;
      young.box(-1, 0, -1, 0, h, 0, bark);
      for (const side of [-1, 1]) {
        const y = h - (woody ? (side === 1 ? 4 : 8) : 2);
        young.line([0, y, 0], [side * 4, y + 2, side], 1, bark);
        young.box(side * 4 - 2, y + 2, side - 2, side * 4 + 2, y + 3, side + 2, c(leaf));
        young.box(side * 4 - 1, y + 4, side - 1, side * 4 + 1, y + 4, side + 1, c(light));
      }
      young.box(-2, h, -2, 2, h + 2, 2, c(leaf)).box(-1, h + 3, -1, 1, h + 3, 1, c(light));
      parts.push(young.part(family + "_young", { sway: { fromY: 2, ramp: h } }));
    }
    // Pin, button, flush and spent cap use the same colours as deco.mushroom.
    for (const name of ["seed", "sprout", "young", "fruiting", "withered"]) {
      const cap = volume();
      if (name === "withered") {
        cap.box(-1, 0, -1, 1, 0, 0, c("bark.light")).set(2, 0, 1, c("straw.dark"));
      } else if (name === "fruiting") {
        for (const x of [-4, 3]) {
          cap.box(x, 0, 1, x, 1, 1, c("mushroom.stem")).box(x - 1, 2, 0, x + 1, 2, 2, c("mushroom.cap"));
          cap.set(x, 3, 1, c("mushroom.spot"));
        }
      } else {
        cap.set(0, 0, 0, c("mushroom.stem"));
        if (name !== "seed") cap.set(0, 1, 0, c("mushroom.cap"));
        if (name === "young") cap.box(-1, 1, -1, 1, 1, 1, c("mushroom.cap")).set(0, 2, 0, c("mushroom.spot"));
      }
      parts.push(cap.part("mushroom_" + name));
    }
    for (const [family, h] of [["herb", 5], ["bush", 12]] as const) {
      const heads = volume();
      for (const [x, z] of [[-2, 1], [2, 0], [0, -2]] as const) {
        heads.box(x, 0, z, x, h, z, c("bush.mid"));
        heads.box(x, h + 1, z, x, h + 2, z, c("straw.mid")).set(x + 1, h, z, c("oak.autumn"));
      }
      parts.push(heads.part(family + "_fruiting", { sway: { fromY: 0, ramp: h } }));
    }
    // Cones, winged seeds and acorns at the foot of the tree. Leave space
    // for the oak's wide root knuckles and existing twig piles.
    for (const family of ["oak", "pine", "birch", "maple", "round"]) {
      const crop = new Vol(ctx, [-22, 0, -22], [21, 5, 21]);
      const radius = family === "oak" ? 18 : 11;
      for (let i = 0; i < 9; i++) {
        const x = Math.round(radius * Math.cos(i * 2.4)), z = Math.round(radius * Math.sin(i * 2.4));
        if (family === "pine") {
          crop.box(x, 0, z, x + 2, 1, z + 1, c("bark.light")).box(x + 1, 2, z, x + 2, 2, z + 1, c("bark.mid"));
        } else if (family === "maple" || family === "birch") {
          crop.box(x - 1, 0, z, x + 1, 0, z, c(family === "maple" ? "maple.orange" : "birch.leaf_light"));
          crop.set(x, 0, z + 1, c("bark.light"));
        } else crop.box(x, 0, z, x + 1, 1, z + 1, c("oak.autumn")).box(x, 2, z, x + 1, 2, z + 1, c("bark.mid"));
      }
      parts.push(crop.part(family + "_fruiting"));
    }
    return { parts };
  },
} satisfies AssetSource;
