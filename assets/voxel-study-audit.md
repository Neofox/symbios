# How the island uses voxel-study

This audit compares the Symbios art at `a0e2dfb` with the sibling project's `BRIEF.md`, `analysis/style-guide.md`, proportion and palette tables, lighting data, and `analysis/genesis-tuning.md`. The brief defines the deliverables. The Genesis tuning notes propose experiments for a particular renderer. The study's viewer and reference models are authoring aids.

## December 11 model revision

The [gallery comparison](captures/model-gallery/comparison.jpg) pairs the models at `409a5ee` with the revised exports, using the same camera angle and lighting. The new sprout has a 14-row head, larger mittens and separate boots. Its drinking clip pitches forward 87.5° to bring the longer muzzle to the water. The broadleaf adds a flared root collar, the pine opens gaps between its three boughs, and the ore outcrop exposes its copper seam in three broad steps. All meshes are built from the procedural Symbios sources.

## Deliverables at the audited revision

| Requested | What the island has | Remaining difference |
| --- | --- | --- |
| Character and two colour variants | The chosen character is the sprout. Its head occupies 11 of 26 rows (42.3%), matching the study's 14 of 33. Its seedling adds four rows. Its scarf provides the asymmetry. The 35-row doorway is 1.35 times its bare height, close to the reference's 1.36. | One colourway. Named colours are baked into each GLB. The island uses eight fine voxels per landscape block, the study uses ten. The sprout has its own face, limbs and silhouette. |
| Broadleaf and pine | Primary trees rise 16 and 20 landscape blocks above ground. The broadleaf has three offset canopy lobes and uses five colours. The tiered pine uses four. | The broadleaf's central trunk spans two blocks against a three-block target. The resource oak uses seven colours. The wider island's biome trees vary in construction. |
| Separate door, window and lantern | A freestanding lantern post is its own asset. The cottage has recessed windows, framed openings and an authored porch lamp. | The door, window and wall lamp are built into the cottage. They cannot be placed as independent fixtures. |
| Bench, table, chair, bed, log, stone and crop | Potting bench, cottage table and bed, stump seats, split logs, boulders and carrots. | No standalone backed chair. The potting bench measures 26 × 15 × 12 fine voxels. The study's measured workbench is 18 × 10 × 18. |
| Modular cottage kit | Timber posts, inset wall panels, a stone base, an overhang of about one landscape block and three stepped roof courses per slope. Roof and upper walls support a cutaway. | One authored shell. There is no reusable wall-panel and nine-grid roof kit. A second cottage assembled from such a kit is a suggested validation in the study. |
| Palette with original names | 180 named colours. The main grass is the proposed sage, `#8BB270`. The primary trees and seven-colour bench stay within their budgets. | Six props exceed the brief's ten-colour limit. Of 45 optional Genesis grade entries, ten match exactly. The original ochre roof is a deliberate departure from the terracotta grade. |
| Day and dusk island captures | Both island bookmarks are recorded in [the capture directory](captures/voxel-study/). | The optional controlled series changing one setting at a time has no corresponding set of captures. |

The six over-budget prop palettes, counted before baked shading, are `prop.beehive_tree` (12), `prop.cave_mouth` (13), `prop.ore_vein` (13), `prop.sea_stack` (15), `prop.shipwreck` (14) and `prop.watchtower_ruin` (12). The sprout uses 15 roles across its body, clothing and features. The composite cottage uses 36 across its exterior, furniture and lights.

Plan 6 (December 2026) changed three findings above. It deleted `prop.sea_stack`, `prop.watchtower_ruin` and the composite cottage (`structure.cabin.small`): the sea stacks and the tower are block templates now, and the cottage is a template of ordinary blocks whose door, windows, bed, table and lantern are separate placed objects. Four over-budget prop palettes remain.

## Rendering and terrain

- **Surface scale.** The island separates detailed furniture and characters from half-metre landscape steps. Turf has broad colour blocks. Furrows and stairs retain quarter-metre treads. The grass lip is two fine voxels high. Stone courses vary and some surfaces retain hashed flecks. The brief specifies a one-voxel grass lip, three-voxel stone bands and flat block tops. The existing distance LOD also serves a different purpose from the tuning note's optional one-metre terrain comparison.
- **Lighting.** A warm directional key, cool hemisphere, shadowless bounce, soft PCF shadows and baked three-neighbour corner shading give the island the study's light structure. The sky has a gradient with horizon-coloured haze. The island uses linear tone mapping, MSAA and emissive materials. The reference renderer also explores emissive bloom, SMAA and cascaded shadows. Those techniques and the study's precise sky and moon colours were not carried over.
- **Framing.** Perspective uses a 32° lens. The cottage bookmark pitches down about 38°, inside the brief's 30–40° range. The whole-island bookmark is steeper at about 46° and frames the 256 m island from farther away. The Genesis tuning note's proposed overview height was for a smaller island.
- **Originality and naming.** The shipped meshes are generated from Symbios sources. Comparing SHA-256 hashes of its 56 generated assets against the 18 study GLBs found zero identical files. At the audited revision, five source files still mentioned the reference franchise in comments, an outstanding item under the brief's naming rule.

The [asset guide](README.md) describes the island's own physical units, source format and runtime pipeline. In the companion project, the underlying measurements live in `analysis/proportions.csv`, `analysis/palette.json`, `analysis/palette-grade.csv` and `analysis/lighting.json`. Its `NOTICE.md` describes the reference material.
