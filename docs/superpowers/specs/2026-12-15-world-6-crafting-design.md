# W6 · Building and using a workshop

**Approved for planning · 15 December 2026** · [Execution plan and ledger](../plans/2026-12-15-world-6-crafting.md)
Base `83c534a` · [World-first scope and fourteen chains](../plans/2026-12-10-world-first.md#4-combination-and-crafting-chains) · [Island survey](../evidence/2026-12-15-w6/island.md) · [Architecture](../../architecture.md)

## What the creature can do

Gather seeds on the south trail while the plants are still in fruit. Make a knife, cut a workbench from planks and use the bench to assemble a stool. Set a batch of bricks firing, walk to the garden, sow flax and water the bed. Return to collect the bricks. The flax takes days to grow. Weave its fibre into a bag that makes the next trip to the quarry easier. Use a window for daytime work and a torch when the sun goes down. Leave behind a workshop that survives a restart.

The goal is to give one creature meaningful choices about materials, time and location. The proof is a reproducible trip through the installed island with ordinary world commands. There is no prescribed career, quest, universal recipe list or hidden help for the demonstration.

## Approaches

| Workshop model | What it gives the creature | Cost |
| --- | --- | --- |
| Stay at every station except the fermenting still | A single routine for most crafts | Standing at the kiln consumes time that could go to travel or farming. |
| **Hands-on bench, loom and mill. One unattended batch per kiln or still.** | A reason to plan a return trip and do something else between loading and collection | Each processing station needs a persistent job and safe collection. |
| Queues at every station | Long production runs with few visits | Introduces scheduling and storage rules and removes much of the hands-on work. |

**Jérôme chose the middle model.** Each kiln and each still can run independently. A ready batch occupies the station until collected. The rest of this document proposes concrete rules for that choice, including the numbers below.

## The first tools and stations

The [opening pack](../../../worlds/island/entities.json) has three berries and two carrot seeds. Keep it that way. Gather a stone at a quarry and a twig from the old oak. Clear driftwood for a log. The first four planks go into the workbench. A second log and two more twigs supply a stool. The smoke script must prove the knife was required, the same knife survived and the newly placed bench was the one used.

| Made by | Product | Cost per unit |
| --- | --- | --- |
| Hand | `tool.knife` | 1 stone + 1 twig |
| Hand with knife | `station.workbench` | 4 planks |
| Bench | `station.kiln` | 2 stones + 2 raw clay |
| Bench | `station.loom` | 4 planks + 2 twigs |
| Bench | `station.mill` | 2 stones + 2 planks + 1 rope |
| Bench | `station.still` | 2 clay + 2 planks |
| Bench | `tool.spade` | 1 stone + 1 plank |
| Bench | `tool.axe` or `tool.pick` | 1 iron ingot + 1 plank per tool |

Allow at most one retained tool per action, selected explicitly by item type. An absent tool means bare hands. The knife opens sap tapping and the bench recipe. It halves the duration of gathering reeds. The spade halves soft-ground digging, the pick halves rock and ore digging and the axe halves clearing woody plants. The installed garden already has tilled supports. Keep existing ordinary digs, quarry gathering, wood clearing and ore sorting possible by hand. Reject a missing or inapplicable selected tool. No wear, equipping system or per-item serial numbers.

Use authored target groups and integer speed factors. Round up to whole milliseconds, then to at least one simulation tick. Stationless recipes keep working. The direct clay-to-brick recipe is replaced by wetting and firing. A raw kiln shell, driftwood fuel and hand sorting avoid circular prerequisites.

## Fourteen demonstrations

The numbers below specify the installed recipes. An unnumbered ingredient or result means one. Names abbreviate the [roadmap's item slugs](../plans/2026-12-10-world-first.md#4-combination-and-crafting-chains). The [manifest](../../../worlds/island/manifest.json) owns the recipes and effects. Go interprets properties and preconditions. Adding another equivalent recipe under another ID must work without a Go edit.

| # | Production route | Observable result |
| ---: | --- | --- |
| 1 | Hand log → 4 planks. Bench 4 planks + 2 twigs → stool. Keep the six-twig hand recipe. | Place the stool and rest at it. |
| 2 | Hand clay + water → wet clay. Kiln wet clay + low heat → brick. Hand 4 bricks + mortar → brick wall. | Build the wall. Account for four bricks. |
| 3 | Hand sand + clay + water → mortar. | Make separate portions for 2 and 4. |
| 4 | Hand stone → cobble. Hand 2 cobble + mortar → stone wall. | Build and re-dig. Recover only the wall. |
| 5 | Kiln sand + charcoal → glass. Bench glass + plank → window. | Place the window and measure daylight indoors. |
| 6 | Kiln log + kindling under restricted air → charcoal. Hand sort ore → iron ore. Kiln iron ore + charcoal → ingot. Bench ingot + plank → axe or pick. | Demonstrate both tools, faster work, direct ore and the W5 coal alternative. |
| 7 | Hand 2 reeds → thatch. Hand 4 thatch + rope → thatch roof. | Build over an air gap. Under rain the roof intercepts direct rainfall. |
| 8 | Sow flax, water, grow and clear. Loom fibre → thread and thread → cloth. Loom 2 cloth + rope → bag. | A seventeenth stack fits. A second bag adds no slots. |
| 9 | Hand 3 flax fibres **or** 3 reeds → rope. | Show both sources. Bind the roof, bag and mill with independent portions. |
| 10 | Sow wheat, water, grow and clear. Mill grain → flour. Kiln flour + water + low heat → bread. | Eat the bread. Keep nutrition data and needs separate. |
| 11 | Hand 3 berries + water → juice. Still juice + time → fermented drink. | Collect after a simulated day, show the storage benefit and drink one. |
| 12 | Tap paid sap with the knife using `gather`. Hand sap + fibre → torch. Kiln sap + low heat → glue. | Place a torch for night work. Bench 4 planks + glue → stool, or hand 2 cobble + glue → stone wall. |
| 13 | Hand mushroom + herb → 2 dye. One dye per cloth or plank at the bench. | Display dyed cloth as a placed hanging and build a coloured plank. Same physical properties as the plain versions. |
| 14 | Hand mud + reed → daub. Hand daub + plank → wattle wall. | A cheaper wall takes less time to break than either masonry wall. |

**Heat and time.** Author separate recipes with exact fuel inputs. Two twigs or one plank supply one unit of low heat for 60,000 ms of processing. Offer both versions for each low-heat recipe. Give twigs 1 fuel point each, planks 2, charcoal and coal 4 each. Each heat unit costs 2 points. One charcoal or coal supplies two units for 120,000 ms of high heat. Give the kiln capacity two. Restricted air is an explicit kiln mode for charring a log with its separate low-heat fuel. Use low heat for brick, bread and glue and high heat for glass and smelting. Fuel is spent with the load. No residual heat, fuel refund, ambient fire or fuel substitution by the kernel. The still consumes no fuel and takes 43,200,000 ms. Each juice stack holds four servings. Each fermented stack holds 32. Demonstrate five servings occupying two slots versus one in a separate storage test. No spoilage timers.

**Other materials.** Bench bark + water → paper and paper + dye → a placeable print. Bench resin + thread → a placeable candle. Hand sapling → 2 twigs. Salt + nut → an edible salted nut. Sulfur + clay tile → a decorative yellow tile. Apples, berries and nuts are edible. Every harvestable seed has an eligible sowing route. Keep cut stone, tile and iron mosaic useful and gemstone explicitly decorative. Retain every existing hand recipe except direct brick. Document decorative endpoints and why they exist.

**Bounds.** Use at most 256 item definitions, 128 recipes with 1–8 distinct positive input and output stacks per side, 16 tool definitions, 32 station types and 64 placeable object definitions. Give materials integer nutrition, fuel, heat and hardness on a 0–1,000 scale, buoyancy in signed permille and explicit edibility. Nutrition and buoyancy are data for later systems. Validate stack limits, fuel sufficiency, station capabilities, duration, references, uniqueness and arithmetic at bundle load. Include all inputs and outputs, placement, seed, tool and fuel references in the catalog. Keep block and item identities distinct.

The old oak starts with 20 twigs. A knife, stool and loom take five total. Four firings for bricks, three for charcoal, one for bread and one for glue would cost another 18 twigs. Substitute two planks for four of those twigs to stay within 19. Coal for one ingot also saves a charring operation. Verify the real transfers on the trip.

Check the recipe graph with tool and station prerequisites, including alternative recipes. Reject cycles of manufactured inputs and paths deeper than 12 craft steps. Raw sources and ordinary sinks such as eating, digging and sowing sit outside that graph. A reusable tool is a requirement, never an output credited on each craft. Independently check the installed island from actual starting sources, including finite yields, season-dependent production and physically obtainable seeds. For each material require a path to a usable end product or a specific decorative purpose. Structural reachability alone cannot prove quantities, timings or travel.

## Who owns a batch

Use the [existing craft command](../../../contracts/v1/action-command.schema.json) with its recipe and optional station ID. Match the station definition referenced by `stationAssetId`, complete construction, current sight and 2 m reach to its rotated box. For a hand recipe omit the station. The command can select a retained tool. To collect, it must also name the original load command in a new optional `collectLoadId` field. There is no automatic collection on repeat craft.

| State | Transition | Owner of materials |
| --- | --- | --- |
| Available | Admit a craft and reserve that station for the active action. | The creature keeps its items. |
| Working by hand | Complete at the bench, mill, loom or by hand. | Swap inputs for outputs atomically. Failure or interruption releases the reservation without cost. |
| Loading | Complete a 2,000 ms loading action. | Debit all inputs, including fuel, and commit one running job on the station. Finish the actor's action. |
| Processing | At the due tick, mark the job ready exactly once. | The station holds the batch, even across sleep, absence, pause and restart. |
| Ready | Complete a new 1,000 ms collection action at this station. | Transfer all outputs and clear the job together. An interrupted, stale or over-capacity pickup leaves the entire batch intact. |

Only a station with no job and no active reservation accepts a new load. Derive reservations from accepted and running cursors, including collection. Ignore the caller's own reservation on recheck. For competing claims respect the existing serialized submission order and ascending creature ID during execution. Never let two users occupy one bench. Once loaded, a job cannot be cancelled, queued over, removed or refunded. W6 has no dismantling action.

An optional generated job on the station entity holds recipe ID, load command ID, load completion tick, due tick and running or ready state. Derive the promised outputs from the pinned recipe. Compute the due tick once using ceiling division of `processMillis` by the step. Enforce positive process time up to 43,200,000 ms for unattended recipes only. Keep the actor's recipe duration within the 120,000 ms craft limit. The job survives command-book pruning. Never require a retained outcome to validate a job.

Use an ordered index of due jobs derived from entities, sorted by tick then entity ID. The idle step checks only the next due tick. Emit a typed `station_job_changed` world event on load, readiness and collection. The autonomous event refers to the station and original load without reopening its outcome. A collection has its own command ID. [Action lifecycle](../../adr/0004-action-lifecycle-and-determinism.md) and durable idempotency apply separately to each command. Test a stale pickup against a newer batch of exactly the same recipe.

## A place in the world

**Placement.** Use `place` for objects and `build_block` for walls, roofing and other solid materials. Define item → asset, entity kind, affordances and physical effects in the bundle. Persist the placed item type on the entity. Resolve capabilities through that type and its declared station definition. The expected model must agree, and a decorative object sharing its mesh grants no capability. The new assets are original editable voxel models with exported bounds, pivots, navigation flags and rotated footprints. Validate every orientation. Keep a station small enough to see and place from a legal standing position.

The anchor is the minimum x and z of the rotated base. Derive the centred transform, quarter-turn yaw and full height from the catalog. First check volume and placement bounds, then 2 m reach and [sight](../../adr/0018-pre-w6.md#decision) for the entire target box, using `dist2` and `State.seesCell`. Finish this pass before testing *any* occupancy or support. Concealed targets always give the same refusal. Require clear air, solid support beneath each base cell, no collision with bodies, constructions, blocking scenery or plants and room within 4,096 entities. Cap placed stations at 64. Allocate the ID and spend one item only on successful commit. Reuse complete `Construction`, entity insertion, path invalidation, support protection and `entity_created`. Furniture alone leaves terrain revisions unchanged. Verify that later edits cannot undermine a placed station and that navigation routes around it.

**Practical consequences.**

- A carried bag adds eight slots once, for 24 total on the island. A bag takes a slot itself. Compute canonical stacks with the item's stack limit capped by the manifest maximum, then derive capacity from the resulting contents. Apply this to all transfers, creation, cloning and restore. Reject overfill atomically. Keep inventory capacity, creature carry capacity and observable placement choices consistent. Bound slots at 64 and total units at 10,000.
- Give wattle, brick and stone walls hardness 2, 5 and 6 respectively, with 1,000 ms of hand digging per point. Match their manifest dig costs. Preserve existing materials' costs. Use the actual top solid rain receiver for roofs. Compare a sheltered bed with an uncovered one under the same pulse, including runoff and the combined balance.
- Use a local **work light** measurement for recipes requiring fine work, initially weaving cloth and cutting glass into a window. Require 100 per mille at the actor's working position. Under open sky sample regional daylight. Under a solid roof, an unobstructed placed window within 3 m transmits half the daylight from an open-to-sky column immediately outside its oriented pane. Check the work point is on the inside and the segment crosses no intervening solid or opaque stem. A placed torch supplies 300 within 3 m and a candle 150 within 1.5 m on a clear ray. Take the strongest contribution. These are steady lights in W6. A wall in the same opening blocks the path. Compare day, night, occlusion and restored outcomes. Leave vision radius, plant light and weather untouched.
- A dyed plank retains its colour after building, digging and rebuilding. A hanging, print, tile and coloured plank give visual expression only. Provide recognisable idle, firing or fermenting, and ready appearances. The observer uses generated snapshots and entity upserts, including after reconnect. Only Go decides the outcome.

## Water, food and the garden

**One unit of `material.water` is one litre.** Use a visible top water cell as a `gather` target, naming the body and cell together. Each draw takes 2 s and one unit at the existing 2.5 m gather reach. Use one structured `source` field for the body and cell so the target remains exclusive with other choices. A drink can consume a carried drink, a visible finite surface directly or the named pond affordance resolved to a reachable visible cell of its bound body. Validate actual liquid depth and current ownership each time. Exclude seas, springs, pending credits, exposed dry markers and any litres promised to soil or evaporation. Filter hidden cells *before* nearest-cell selection, counting and ranking in [water observation](../../../internal/world/water_observe.go). An entity marker alone cannot supply water. Never make a resource node for a finite yield.

Commit the withdrawal through the existing liquid index and relevel path in the action step. Check pending claims, field receivers, inventory and counter headroom before mutation. Adjust the finite volume, invalidate affected falls and publish a correlated body replacement even when the rounded level is unchanged. The next ordinary liquid step handles drainage. Do not advance flows twice or credit carried stock against an unsettled request.

Watering consumes one unit at a visible bed or the support of an eligible named plant. Require available soil capacity after fractional credits and pending absorption. Put as much as fits in the zone and route surplus to the same local surface store used by runoff. Test a nearly full zone and a subsequent saturated mud dig before drying. Water can reach a bed before a shoot exists. A recipe input or drinking exports the litre from the hydrological model once. Finished products hold no recoverable water. Account for opening and carried water in stored stock, track draws as internal transfers and consumed water as an explicit sink. Extend [water balances](../../../internal/world/waterbudget.go), independent Lab measurements and both persistence paths. Require zero residuals including sub-mL credits.

**Planting.** For `plant`, select a carried seed and the base air cell. The cell below is its support. For cell-targeted `water`, name that support directly. Use 1.5 m reach for each, then sight, allowed soil and current physical checks. Flax and wheat sowing requires tilled soil. Keep wild dispersal unchanged. Other gatherable seeds use their species' eligible beds. Spend one seed and transfer its exact mass and nutrient costs into the existing seed pool as imported stock. Record the corresponding additions to plant balances. Preserve ordered cohorts, 64 seeds and 16 cohorts per face, 1,024 seeds per patch. Prevent a second zero-age cohort of the same species and bed, including a natural arrival earlier on that tick. Use a uniform unavailable result for private bank constraints.

A sowing creates no visible plant. Rain, soil, light, competition and W4 growth determine the outcome. The Lab tracks support, species, release tick and ordinal through [seed transfers](../../../internal/world/seedtrace.go), remaps, germination, the new scenery ID and eventual mature or fruiting clear. Require a real irrigation debit after sowing and before harvest for both crops. Keep wild grain and fibre out of the relevant inventories at harvest, or explicitly reconcile them before counting any planted yield. A lost crop is evidence to investigate. Never guarantee germination, speed up growth rules or inject a replacement.

## Actions and perception

Use the [existing fifteen kinds](../../../contracts/v1/action-definition.schema.json). In addition to the six working kinds, implement the following nine. Fixed durations below are proposed island data. Use the command's requested interval where supplied.

| Action | Successful result |
| --- | --- |
| `inspect` · 1 s | At 2 m describe a visible inspectable entity using its current public affordances, condition and apparent products or station state. No private stock or new memory. |
| `place` · 3 s | Place one complete object by the rules above. |
| `plant` · 2 s | Commit one sowing and its inventory debit. |
| `water` · 2 s | Irrigate the selected support with a carried litre. |
| `eat` · 2 s | At 1.5 m take one edible unit from an eligible visible entity through its paid harvest path, or consume one carried edible item. |
| `drink` · 2 s | At 1.5 m draw and consume one litre, or consume one held water, juice or fermented serving. |
| `rest` · 1–3,600 s | Rest in place or at an eligible visible object within 2 m. |
| `sleep` · 60–43,200 s | Sleep in place or at a visible shelter within 2 m. Default to 3,600 s. Set asleep when running, wake on every terminal path. |
| `wait` · 0.1–600 s | Let the requested time elapse while all systems continue. |

Keep the creature's four needs constant. Revalidate at admission, start and completion, including timed craft. Bind accepted tools, duration, material, station, job and other relevant target identities to the action. A change that would change the price or target fails without mutation. A sleeping actor can advance its own sleep or accept a valid explicit supersession of that sleep. Preserve normal busy checks for unrelated commands. Interrupted loads keep their inputs. Emit ordinary lifecycle events, typed inspection and transfer results, and public plant or water edits only where appropriate. Preserve edit batching and revision continuity in Go and TypeScript.

**What is discoverable.** Present only locally possible recipes using carried ingredients, required tools, light and visible in-reach available stations. Present ready pickups separately with the station ID, recipe and load ID, without requiring the original inputs again. Never expose the recipe of an unseen job. Use the same bounded predicate in observation and admission. Missing, hidden and undiscovered recipes give indistinguishable rejections including timing. No hidden product, station or fuel information via an affordance, error or guessed ID. A valid known transfer can still fail for capacity. Show the currently usable object placements and tool choices from carried items. Keep block placement options bounded by 64 so that an expanded pack cannot silently lose its last eight choices.

Keep the island's 18 m vision, 8 water bodies, 32 visible entities, 16 scenery entries, 64 nearby blocks and 32 nearest materials. Keep known places and recent events empty with island limits 32 and 16. Group eligible stations by recipe, bound at 128 recipes and 32 station IDs per recipe, sort recipes by ID and stations by unrounded distance then ID. Use the same capped visible set for pickup. Keep action kinds in enum order. Advertise only defined and implemented actions, with usable targets. In particular the dry quarry observation must still omit `drink`. Exercise a positive waterside case as well. Keep stationless crafting and its existing command shape.

**Scope boundary.** Leave `apps/mind`, the decision envelopes and strict draft unchanged. The world commands and scripts can exercise capabilities beyond the current provider's mapping. Defer cognition, memory, paid scheduling, metabolism, skill acquisition, animals, general automation, wear, freeform assembly and fluid containers. The [W4 ecological gate](../../reviews/2026-12-14-ground-comparison.md) stays open. Seasonal clay access, erosion, deposition and lava remain separate questions.

## Contracts, recovery and cost

- Move the wire protocol from 8.0.0 to **9.0.0**, private saves from 15 to **16**, keep block format **2**. Update generated contracts, fixtures and peers together using [the contract rules](../../../contracts/README.md). A new or incompatible bundle, law, schedule or format needs a fresh store. No upgrade reader. Preserve archived studies on their own revisions.
- On the installed 100 ms clock keep weather 1 every 3,000 ticks, rain 2 every 5, soil 4 every 3,000, liquids 8 every 5, vegetation 2 every 3,000 and resources 1 every tick. Add **workshop 1** every tick after resources and before **actions 6**, phase zero. Put new active interventions in the action law. If implementing an interaction changes an existing scheduled law, bump that law too and record why before freezing evidence. Use the same production systems for Lab and replay.
- Keep the [compact envelope](../../adr/0019-checkpoint-15.md) and 17 sections. Store jobs with entities, accepted details with action cursors and water counters with field and liquid accounts. Bound nested data on both write and read. Include all authoritative state in hash and clone, with no mutable aliases. Validate jobs, exact due times, readiness, reservations, asleep state, stack limits, placement geometry and accounts on restore. Rebuild derived indexes. A valid pending action whose target later moved should fail normally on execution.
- Keep steady-state cost proportional to due work. No idle scan of the island, stations, recipes or creatures for the new system. No per-tick job progress events. Keep field and plant measurements private. Check delta and event bounds under simultaneous completions and reconnect via a fresh snapshot if a delta cannot fit.
- Record the resulting schedule and recovery boundary in a new ADR. Update the architecture, generated action reference, materials and Lab guides, roadmap and plan ledger when changes land. Preserve old evidence and distinguish current behaviour from intended design.

## What counts as passing

1. **Quick checks.** Test each recipe and refusal in small deterministic worlds. Run a fresh-island tool → station → stool smoke path under both the runtime script and World Lab. Prove the knife and bench gates with negative controls outside the successful script. Keep the earlier walk, construction, breach, gathering, prospecting and crop examples working. Test the world without a model.
2. **One continuous island trip.** On seed 20261207 start at spawn on the unmodified installed opening state. Record up to 4,096 ordered [Lab commands](../../../internal/runtime/lab.go) with unique IDs and sightings. Collect wild ingredients before tick 864,000. Plant early, work while firing and fermenting, record harvest identities, and revisit the oak when it actually offers sap. Day 14 is a survey lead. If supplies fail, report the first missing resource, location, time, slots and route. A legitimate island layout edit is allowed after measuring a specific obstacle. Regenerate the export, recheck affected routes, visibility, hydrology and ecology and start the proof over. No free stock, invisible actions, arbitrary clock jumps or forced growth.
3. **Fourteen independent verdicts on that trip.** Audit actual inputs, fuel, retained tools, jobs, collection, exact debits and outputs, placed results and final inventory. Reconcile water, seed, biomass and nutrient accounting. Require all numbered chains in the same run. Use additional short runs for alternatives, full inventories, comparisons and adverse timing. Explicitly witness the creature finishing other work while a batch runs. Show that the last two sap units can fund one torch and one glue, never two uses of the same glue.
4. **Recovery and replay.** Freeze the command log, bundle, schedule, seed, input digest, event digest, cursors and final state. Replay from tick zero and resume across loading, due minus one, ready, blocked pickup, sowing, irrigation, sleep and harvest. Replay short intervals for routine regressions. Compare uninterrupted and resumed Lab state and ordered events. Verify runtime file and PostgreSQL recovery separately, allowing only the documented restart event and sequence shifts. Check duplicate loads and collections after command pruning. Reject corrupted and incompatible saves.
5. **Visible evidence.** Inspect the actual workshop in the viewer by day and night, during rain, with active and ready jobs and after reconnect. Confirm placement, picking, route changes, tool use, crop stages, coloured objects and shelter in both the world and observer. Retain captures and performance measurements. Preserve [the visual direction](../../architecture.md) and use original assets.
6. **Performance and release.** Time matched 432,000-tick early forest runs before and after W6, with the same machine, seed, toolchain, samples and `GOMAXPROCS=1`. Alternate build order twice. Measure idle versus busy workshop steps, allocations, save sizes, replay, events and viewer frame times. Profile any repeatable idle regression before sign-off. Use current-input window replay for debugging. Never use an old recording as proof of new laws. Reserve multi-year runs for ecological claims and affected baseline comparisons. Run generation checks, asset checks, the wiki build, `make ci` with required disposable PostgreSQL and `make race`. Record each result and any skip. Require independent whole-branch review.

## Decisions left to the builder

Choose exact routes, test fixture geometry, additional hand-work durations within manifest limits, names for new assets and the internal data structures for derived indexes. Measure against the [starting conditions](../evidence/2026-12-15-w6/island.md). Keep timings and prices in the manifest, publish the measured route and document any revised assumptions. An implementation plan will assign files, task order, checks, reviews and ledger entries after design approval.
