// A rough stone on a plinth, to carve. The viewer puts the carved shape in the place of the stone.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "furniture.carving",
  version: 1,
  category: "furniture",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: true,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-8, 0, -8], [7, 2, 7]);
    v.box(-8, 0, -8, 7, 1, 7, c("rock.dark")).box(-7, 2, -7, 6, 2, 6, c("rock.mid"));
    const rough = new Vol(ctx, [-7, 3, -7], [6, 16, 6]);
    rough.box(-6, 3, -6, 5, 13, 5, (x, y, z) => c((x * 7 + y * 5 + z * 3) % 11 === 0 ? "rock.light" : "rock.mid"));
    rough.box(-5, 14, -4, 3, 15, 4, c("rock.mid")).box(-7, 3, -4, -7, 8, 3, c("rock.mid")).box(6, 3, -3, 6, 10, 4, c("rock.mid"));
    return { parts: [v.part("plinth"), rough.part("rough")], attachments: [{ name: "top", at: [0, 3, 0], yaw: 0 }] };
  },
} satisfies AssetSource;
