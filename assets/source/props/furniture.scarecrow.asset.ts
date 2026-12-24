// Straw in an old shirt, with its arms out, a sack for a head and a hat that is too big. It does not
// frighten the bird on its arm.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "furniture.scarecrow",
  version: 1,
  category: "furniture",
  footprint: { width: 2, depth: 1 },
  blocksNavigation: true,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-8, 0, -4], [7, 31, 3]);
    const straw = (x: number, y: number, z: number) => c((x * 5 + y * 3 + z * 7) % 4 ? "straw.mid" : "straw.dark");
    v.box(-1, 0, -1, 0, 9, 0, c("bark.mid")).box(-2, 0, -2, 1, 0, 1, c("dirt.deep"));
    // Straw hangs out under the shirt.
    v.box(-3, 7, -2, 2, 9, 1, (x, y, z) => (y === 7 && (x + z) % 2 ? 0 : straw(x, y, z)));
    v.box(-3, 9, -2, 2, 18, 1, c("cloth.blue")).box(-4, 9, -2, 3, 11, 1, c("cloth.blue")).box(-4, 9, -2, 3, 9, 1, c("study_stone_7")).box(-1, 10, 1, 0, 16, 1, c("cloth.blue_light"));
    v.box(-3, 11, 2, -2, 13, 2, c("scarf.sun")).box(2, 15, 2, 2, 16, 2, c("scarf.rust")).box(1, 12, 1, 1, 12, 1, c("brass.worn"));
    // The arms: a stick through both sleeves.
    v.box(-6, 15, -1, 5, 17, 0, c("cloth.blue")).box(-6, 15, -1, -6, 17, 0, c("study_stone_7")).box(5, 15, -1, 5, 17, 0, c("study_stone_7"));
    v.box(-8, 16, 0, 7, 16, 0, straw).box(-8, 15, -1, -7, 15, -1, straw).box(-7, 17, 0, -7, 17, 0, straw).box(6, 15, 0, 7, 15, 0, straw).set(6, 17, -1, straw);
    v.set(-7, 14, 0, c("straw.dark"));
    v.set(7, 14, 0, c("straw.dark"));
    // The scarf and the head, a little to one side.
    v.box(-3, 19, -2, 2, 19, 2, c("scarf.rust")).box(1, 16, 2, 2, 18, 2, c("scarf.rust"));
    v.box(-3, 20, -2, 3, 25, 2, c("sail.patch")).box(-2, 20, -2, 2, 20, 2, c("trim.cream")).box(-3, 23, -2, 3, 25, 2, c("trim.cream"));
    v.box(-2, 23, 2, -1, 24, 2, c("eye.dark")).box(2, 23, 2, 2, 24, 2, c("eye.dark"));
    v.box(-1, 21, 2, 1, 21, 2, c("hull.dark")).set(2, 22, 2, c("hull.dark"));
    v.box(0, 22, 3, 0, 22, 3, c("carrot.orange"));
    // The hat.
    v.box(-6, 26, -4, 6, 26, 3, straw).box(-6, 26, -4, -6, 26, -4, 0).box(6, 26, -4, 6, 26, -4, 0).box(-6, 26, 3, -6, 26, 3, 0).box(6, 26, 3, 6, 26, 3, 0);
    v.box(-3, 27, -2, 3, 27, 2, c("scarf.rust")).box(-3, 28, -2, 3, 29, 2, straw).box(-2, 30, -1, 2, 30, 1, straw).box(-1, 31, -1, 0, 31, 0, c("straw.dark"));
    // The bird.
    v.box(5, 18, -1, 6, 19, 1, c("rock.dark")).box(5, 20, 0, 6, 21, 1, c("rock.dark")).box(5, 18, -2, 6, 18, -2, c("rock.deep")).set(5, 20, 2, c("carrot.orange"));
    v.set(5, 21, 1, c("eye.shine"));
    return { parts: [v.part("scarecrow")] };
  },
} satisfies AssetSource;
