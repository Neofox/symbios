# W5 · Ground, finite deposits and gathering

**Design approved for implementation · 14 December 2026**

Starting point `033e07e` · [World-first roadmap](../plans/2026-12-10-world-first.md) · [Architecture](../../architecture.md) · [Block world](../../adr/0012-block-world.md) · [Plants](../../adr/0015-vegetation.md) · [Covered soil](../../adr/0016-w4-review-corrections.md)

Jérôme chose to build W5 first and assess its ecological effects afterwards. The [five original basins](../../reviews/2026-12-14-basins.md) still miss succession. Their criteria and evidence stand. The mechanics, materials and measurements below define W5.

## A trip worth making

A creature sees pale stone in a bank. Walking closer reveals a seam of coal on the cut face. Removing a block exposes the next one and leaves a real hole. Returning next season, even after restarting the world, it finds the same empty cut. Another ridge offers iron. It can bring the iron home and make a patterned stone block. On the way it can gather berries from the named bush and twigs from the old oak. Those plants can produce again when their growing conditions allow.

The choices should come from the landscape, the inventory and time. No prospecting action, revealed vein map, scripted replenishment, new mind behaviour or survival requirement. A command script must demonstrate the trip using exactly the actions available to a creature.

## Approaches

| Route | Benefit | Cost |
| --- | --- | --- |
| Finish basin calibration first | Keeps a single ground model during tuning. | Repeats the work if changes to the ground alter drainage or recruitment. |
| Experiment with soil profiles in World Lab first | Isolates one possible ecological effect quickly. | Leaves digging, travel, supply and depletion untested. |
| **Build the full W5 system first** | Measures the world the creature can actually change. | W4 acceptance stays open during construction. |

For that third route, generate the geology once when building a world. Runtime generation would make the installed asset an incomplete description of the opening world. Hand-authoring each vein would keep artists in control of every cell but make new seeds and other worlds hard to test. Instead, author the geology rules and use one deterministic Go generator for both the island and private experiments.

## What is in the ground

[The island converter](../../../apps/web/src/scene/pipeline/island-blocks.ts) already fills real cells. Most columns have three blocks of a fixed subsoil over a base extending to bedrock. W5 varies the depth, rock and deposits by region. All material changes preserve solid geometry.

| Region or host | What a cut reveals | Effect on exposed ground |
| --- | --- | --- |
| Meadow and woodland | Loam over a variable gravel layer, then sedimentary rock | Loam retains water. Gravel drains faster than sand. |
| Low, damp margins | Peat lenses over grey clay | Peat holds the most water. Grey clay admits it slowly. |
| Dry banks and sandy slopes | Red clay and sandstone, with local salt pockets | Fine clay holds more than sand. Salt and rock offer no root zone. |
| Rocky uplands | Granite with iron ore, sparse sulfur and the rarest gemstone pockets | Hard quarry rock. No root zone. |
| Sedimentary shelves | Limestone and sandstone with coal seams | A light, visible host rock gives a reason to investigate. |

- Append `loam`, `gravel`, `peat`, `grey_clay`, `red_clay`, `limestone`, `granite`, `sandstone`, `salt`, `sulfur`, `coal`, `iron_ore`, `gemstone` and the crafted `iron_mosaic` to the material table. Preserve every existing index, including `ore` at 15. Give each a distinctive look and define its wet response, support, digging time, yield and field profile. Test actual cut faces in the 3D viewer.
- Give soft ground, gravel and quarry stone one matching placeable block per dig. Each mineral yields one matching item. Raw minerals cannot be placed except decorative gemstone, which has no recipe, effect or bonus. Re-digging a placed block returns at most that block. Use the existing inventory, stack and reach limits.
- Keep existing soil profiles fixed. Author profiles for each new material. Use the current dirt family for loam and peat eligibility, clay for both clay variants and sand for gravel. Derive only these additional allowed soils from each species' existing list. Keep existing species thresholds, production, costs and weather unchanged. Rock, minerals and masonry have zero root capacity.
- Preserve living cover. A few outcrops can reach the surface on bare dirt, sand, clay or rock. Keep water and its bed, shore protection, paths, bridges, tilled land, all founder supports and footprints, structures, props, spawn points and the scripted examples intact. No terrain height changes, new outlets or regrading. Document and test the protected cells in world data, with no checks for particular island coordinates in the generator.

### Build once, deplete in place

1. Add a bounded geology section to the generated `WorldManifest`. Give it its own seed, ordered regions with surface and elevation predicates, ordered layers with integer thickness ranges and materials, and ordered deposit rules with allowed hosts, depth windows below local ground, count, size, exposure and attempt bounds. Include explicit protected areas. Validate references, legal categories, depths, duplicate definitions, overlapping exclusions and total work before generating. An absent section preserves hand-built worlds.
2. Use a separate `world.Rand` stream keyed by geology seed and stable rule identity. Vary layer thickness coherently across neighbouring columns using integer interpolation on a coarse grid. Use world coordinates across chunk boundaries. Resolve region matches by declared priority, fill from the top down and retain the old column wherever no rule applies. Never change bedrock, water, air or construction.
3. Place sparse connected deposits inside their host. Start from eligible rock, grow through six face neighbours with stable candidate ordering and bounded seeded choices, and commit an entire connected vein at once. Earlier deposits win. Separate veins of the same type by at least one non-vein cell. Designate some starts at visible faces, others entirely buried. Fail the build with the rule and shortfall if the requested count, minimum size or exposures cannot fit. No silent truncation or infinite retries.
4. Run the pure Go transform offline after the TypeScript converter and before [asset export](../../../apps/web/src/scene/pipeline/build-assets.ts). The Node build passes a validated revision-zero `BlockWorld` to a Go tool with the matching manifest and entities. Validate the generated contract on input and output on both sides. Recompute six-face wet contacts, canonical chunk runs and the format 2 terrain and plant fingerprints. Leave water volumes, plants and props intact. Compare a clean rebuild with the checked-in export.
5. The runtime, browser and island lab consume that exact export. A generated lab case runs the transform once on its own template. A new climate seed alone leaves the ground fixed. Checkpoints hold ordinary edits against the original bundle. Never reroll on load, replay, fork, inspection, chunk download or a change of season. The mineral stock is the set of remaining cells. No parallel deposit counter.

### Exposure, water and nutrients

Only exposed supporting beds enter the existing soil and water calculations. Buried strata have no hidden water supply. An untouched top keeps its existing profile. An outcrop uses its new profile from opening. Excavation changes capacity, infiltration, drainage, rooting eligibility and contact with pooled water through the normal field edit path. Actual flooding can limit standing room and access.

Opening soil fill and nutrients apply once at world creation. Preserve [ADR 0016](../../adr/0016-w4-review-corrections.md) cover, transfer, held stock, uncover and export rules. Placing, re-digging or uncovering a bed cannot mint nutrients, water or compost. Report water and nutrient balances through repeated edits, including a flooded cut, a buried fertile bed and a newly exposed impermeable floor.

## Finding and using materials

A ridge can be visible while the ground immediately behind it stays unknown.

- Extend [nearest material search](../../../internal/world/observe.go) to visible exposed sides and fresh cuts as well as walkable floors. Index exposed candidates by chunk. Update edited cells and their six neighbours, including across chunk borders. Keep the index derived, rebuildable on restore and isolated across forks. Resolve occlusion against the current world and plants.
- Within vision, take the nearest visible cell per diggable material using squared distance from the feet and then volume index. If more than 32 qualify, take the closest 32 by those keys before sorting by slug for publication. Preserve the 64 nearby block cap and the existing top-face rule for ground conditions. No buried ore, exact seam sizes or hidden routes in an observation, hint or refusal. The observer's full block download remains separate.
- [Dig](../../../internal/world/edit.go) currently accepts a buried cell within reach. Require a visible exposed face using the same [sight rays](../../../internal/world/sight.go) before checking material-specific rules. Reject obscured targets uniformly. Check at admission, start and completion, pinning the accepted material so a replacement cannot be mined at a cheaper duration. Preserve support, capacity, wetness, inventory, route invalidation and ordinary block events. Test a view through water, an occluded face, a newly opened face and a changed target. Preserve the breach and construction demonstrations with legal actions.
- Keep finite quarry, clay mound and ore scenery stock as separate authored surface finds. The current island has three ore props with six uses each. Each use yields one item. Never seed a second claim on those props or regenerate them. Preserve zero uses through restore. Reject ambiguous plant and static yields on the same source.
- Resolve the roadmap's two names for iron. Keep legacy `block.ore` and use `block.iron_ore` for new deposits. A stationless sorting recipe consumes one legacy ore to make one iron ore. Another consumes one iron ore and one `block.cut_stone` to make one placeable `block.iron_mosaic`. Re-digging returns only the mosaic. Both recipes are manifest data. W6 can consume the distinct iron ore for smelting. W5 adds no kiln, fuel law, tools or ingots.

## Gathering from entities

The existing [gather command](../../../contracts/v1/action-command.schema.json) selects exactly one entity or scenery ID. Add `entity_or_scenery` to the target kinds and use it for gather. Keep clear limited to scenery. Share source resolution and validation across the action lifecycle.

| Source | Authoritative quantity | Replenishment |
| --- | --- | --- |
| Named berry bush `ent_000010`, old oak `ent_000011` and scenery plants | Existing W4 product stock for that owner, after structural reserves | Paid plant growth only. Require zero `regenPerHour` on flora. |
| Static quarry, clay and ore props | Remaining uses of that prop | None |
| Non-plant `resource_node` | Its resource component, bounded by `maxQuantity` | Only a configured external supply with a positive hourly rate |

**One transfer.** Require the gather affordance for entities, a live matching target, sight, reach, available product, eligible stage and space for the entire offered stack. Require `itemType` on multi-product species even if only one product is currently available. An explicit wrong product fails. Default to one and cap by the request and current available stock. Each static gather consumes one use and delivers its authored single unit. Use the existing species or prop duration per operation and an authored duration per non-plant resource type. Reject inconsistent rules at bundle load.

Recheck at start and completion in ascending actor order. A contested final unit can go to only one creature. A rejected, cancelled or interrupted operation leaves stock, plant accounts and inventory untouched. On success debit and credit once, project named plants immediately and preserve W4 mass and nutrient accounting. Extend the existing harvest operation to take a plant owner key. A named entity's resource component mirrors its primary product. Never charge both.

**What is visible.** Keep resource type and apparent fill bands. Expose obtainable products on visible named plants with the existing bounded plant product shape and show when gather applies. Do not disclose exact plant reserves, seed cohorts or rates. Keep exact non-plant counts on authoritative entities and report the actual quantity taken through inventory changes. Use the existing `resource_changed` event for non-plant stock changes and the normal correlated inventory event for a transfer. Preserve W4 plant batches for public plant differences, including correctly updating the entity when its exact stock moves inside one fill band. Never increment terrain revision just for an entity.

**Renewal.** Configure a private lab driftwood node yielding `block.log` from an explicitly external supply at 0.5 units per simulated hour, with capacity two. Prove it through a real gather script. No infinite wood source on the island. Permit positive rates only for declared renewable non-plant supplies. Reject renewable minerals and double ownership. Zero rate means finite stock.

Advance eligible nodes in ascending entity order after vegetation and before actions each tick. Use elapsed simulation milliseconds from the fixed step, independent of the wall clock and day length. Convert authored rates to integer thousandths of an item per hour at validation, rejecting excess precision. Add `rateMilli × stepMillis` to a checked integer carry. Each 3,600,000,000 units credits one item. Retain the remainder only while below capacity. Discard all credit while full, including overshoot on the filling tick. No pre-harvest credit, catch-up on restart or fractional events. Work scales with renewable nodes, with no entity scan on idle ticks.

## Compatibility and limits

Use [generated contracts](../../../contracts/README.md) in place, `make gen`, positive and negative fixtures and both readers. Propose **protocol 7.0.0** because the gather target changes and accepted resource definitions tighten. Retain **block format 2**. Use **checkpoint 14**, **resources law 1** and **actions law 4**. Leave the other laws in [ADR 0016](../../adr/0016-w4-review-corrections.md) unchanged. Record the schedule and version decision in an ADR. Start a fresh store. Preserve old stores and evidence.

Persist the in-flight dig material and exact regeneration carries. Validate their bounds and owner identities, hash them, copy on fork and test restore both mid-action and partway to a whole item. Bind the exported world and rules into bundle and lab identity. Verify exact replay in production and World Lab. No handwritten transport types, second terrain simulation, live model calls or changes to `apps/mind`.

Defer erosion and deposition. Moving a single bed entails support, occupants, liquid displacement, water and nutrient transfers, route invalidation and durable edits. A cheap visual approximation would disagree with digging. Lava and reactions with water are optional follow-ups. Neither is needed for the trip.

## What demonstrates W5

1. **Generation.** Compare two builds byte for byte before compression and check the installed fingerprints independently in Go and TypeScript. Change only the geology seed and show different deposits with the same protected geometry. Audit connected sizes, host, depth, rarity, exposure, unsuccessful placement, chunk seams and protected sites. The island has all five mineral types, at least two separated veins each of iron and coal, and fewer gemstone cells than any other mineral.
2. **Prospecting.** Record a reproducible walk on the installed island to visible coal and iron in distinct places. Log the walk in World Lab using the installed island bundle. Record the first sighting before targeting each material. Observations and legal moves and digs must suffice. Empty one connected seam, resume from a checkpoint midway, revisit after a season and compare the exact surviving cells with an uninterrupted run. Verify depletion independently from opening and closing volumes, commands and events. Include sorting, crafting, building and recovery of the mosaic. Count material in terrain, surface stock, inventory and finished goods without double counting.
3. **Gathering.** Harvest a berry and twigs, craft the existing twig stool, exhaust a surface source, and exercise a renewable and a zero-rate node in the lab. Cover fractional carry, capacity, inventory overflow, ambiguity, cancellation, contention, visibility, a dead owner, same-band updates, duplicate commands, restore, fork and replay. Compare hashes and ordered events. Validate reconnect and incremental rendering against a fresh download.
4. **Multi-year scarcity.** Cover [roadmap §6.4](../plans/2026-12-10-world-first.md#64-resource-scarcity) in a two-year World Lab run on a small map with island rules, a finite seam, a second reachable source and naturally growing harvestable plants. Empty the first seam in year one. Attempt plant harvests at fixed intervals in both years and log every attempt, including refusals. Show a period without available stock at a previously productive source, a successful harvest of newly grown product in year two, and a successful trip to the second mineral source with the first still depleted. Verify plant production against the harvest ledger and rule out complete plant extinction. No restocking, driftwood subsidy or survival mechanics. Failure stays visible in the W5 record and cannot change W4 criteria.
5. **Engineering.** Keep the island export within the existing 2 MiB gzip and 150 ms Go decode gates and browser budgets. Measure build, observer search, edited chunks, idle ticks and checkpoints against the baseline. Verify examples, generated assets, tests, smoke, isolated PostgreSQL recovery and whole-branch review. Each new system needs a deterministic test and each private counter a corruption test.
6. **Ecology after W5.** Compare original and layered ground in private worlds with no creature. Match opening populations and initial plant RNG state and verify identical weather inputs. Keep the existing vegetation law. Different populations can consume different draws after they diverge. Check exact replay within each arm. On each of two contrasting soils also compare a scripted excavation with an undisturbed control using identical starting conditions and the same creature. Hold the cut geometry and downstream valley fixed across soil types. Measure infiltration, drainage, pooled area and duration, downstream moisture, nutrient exports, establishment and succession. Separate untouched sites from outcrops and cuts. Show the previous ground as a control on the same engine. Report a null effect if the buried ground stays buried. Preserve the five known basin seeds and unaltered W4 criteria. Record evidence before proposing any tuning. W5 success cannot close W4.

The builder selects precise layer thicknesses, deposit counts within these limits, profile values, palette, timings, index representation and routes. Freeze and record the geology settings before measuring ecological effects. Use a separate reviewed execution plan with ordered tasks and a verification ledger.
