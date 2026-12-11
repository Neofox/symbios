# W3 · Soil, surface water and shallow groundwater

**Proposed for Jérôme’s review · 11 December 2026**

Base `7960e1e` on local `main`, including the 3D lab · protocol 4.1.0 · checkpoint 9 · liquid law 2

## What a season can change

A flood can leave damp ground after the water retreats. A hollow can stay marshy across seasons. A pond can vanish completely, and the next storm might fill a different hollow. A ditch works because its floor changes the path of water.

Jérôme chose coupled hydrology with shallow groundwater and explicitly wants both lasting wetlands and naturally disappearing ponds to be possible. The present island is one layout. Other maps may have different shapes, extents and water sources, and the world will grow. The same physical rules must work across them. The details below are design recommendations for review.

**No map-specific tuning.** Terrain, materials, climate, initial stores and configured boundary sources determine the outcome. No law may depend on a landmark, body ID, absolute location, named region, original shoreline, seed, target water level or scripted recovery date. A wetland that persists for years is a valid outcome if its water budget explains it.

### Why now

In the W2 lab on seed `20261207`, the pond went from 6,750 L at elevation 0.375 m to 846,515 L at 1.257 m by year 1, day 47, tick 19,883,743. The lake still held 750,375 L. The independent two-year [weather run](../plans/2026-12-11-world-2-weather.md#two-year-weather-gate) and local samples show what the old conservation test missed. Total finite surface water reached 2,015,250 L near the end of day 48 and stayed there at every subsequent sample, even through a warm ten-day interval with only about 36 mm of southeast rain.

W2 credits rainfall to existing finite water surfaces. Flooding enlarges the area that catches the next storm. Dry land contributes no runoff, and evaporation and root uptake remove nothing. W3 must account for the routes water takes and let the consequences persist.

## Approaches

| Approach | What it makes possible | Cost and decision |
| --- | --- | --- |
| A · Surface water and soil | Runoff, puddles, drying banks and saturation | Cheapest. A shallow soil store alone gives little scope for delayed discharge from uphill. |
| **B · Coupled surface, soil and shallow groundwater** | The same effects plus delayed recharge, seasonal seeps and persistent wetlands | **Chosen.** One shallow reserve per patch keeps vertical structure simple while the real block surface determines channels. |
| C · Groundwater at multiple depths | A shaft can reach a lower aquifer, an intact clay layer can hold a separate pool above it, and tunnelling can drain it into a cave | Requires depth-dependent permeability, underground connectivity, pressure, edit invalidation and much more state to save and test. Reconsider when excavation depth itself needs to decide access to water. |

## World model

### Layout and expansion

- Read origin, extent, block scale, material properties and boundary kinds from the world data. Ask the weather system which region covers a location. The current quadrant rule stays in weather. A closed basin with no spring, sea, vegetation or initial liquid must be able to collect rain and form its first pond.
- Partition fields by spatial chunk coordinates and local patch coordinates. Keep identity independent of total map width, array stride, camera position and load order. Use checked coordinate arithmetic. Reuse the current codec’s indexing only at its boundary. Keep field state and pending work local so growing to the east or west does not require a new hydrology law.
- A chunk seam is an ordinary neighbour relation. A region seam changes the rain sample. Neither is a wall, a drain or a new water source. The current physical volume edge is closed under ADR 0012. Only actual sea cells act as sea. Distinguish an unavailable neighbour from a physical edge and retain pending transfers until they can settle once. Rendering a different set of chunks must leave the simulation identical.
- Update active catchments and affected neighbours. Use cached exposure counts and regional rain accumulation to avoid a full block scan at each pulse. Equilibrium patches may sleep only when accumulated inputs and wake-up rules reproduce uninterrupted stepping. Preserve water and work across budget boundaries. Publish how cost grows with active area and with total extent.
- **Expansion boundary.** W3 must handle different valid world sizes from startup. Online terrain generation, expanding a running save, changing the current climate partition and lifting wire limits need separate versioned work. The current [download schema](../../../contracts/v1/block-world.schema.json) permits at most 5,120 chunk entries and 256 water bodies. A valid larger extent alone does not guarantee a valid export. Expose pressure on those limits in the lab. Never discard water to satisfy a limit.

### Stores and terrain

Go owns all transfers. Keep the current liquid writer, finite bodies, boundary kinds, flow events, merge and split rules. Add sparse, independently writable **2 m × 2 m soil patches** as the initial resolution. Each covers 4 × 4 columns under today’s half-metre block rule. A patch stores root-zone water, shallow groundwater, temperature, available nutrients and fractional balances. A sparse list tracks unpooled surface water at actual receiving columns. Light and water depth come from the current weather, exposure and liquid geometry. Cache only what can be reconstructed exactly. Initialise moisture and groundwater from a versioned soil profile and count them in opening storage.

Patch boundaries must preserve region boundaries and terrain barriers. Cache exposed column heights, material contributions and downhill edges from the real blocks. Respect the face connectivity of trenches, banks and walls. A one-block-wide cut must work even within one patch. Keep separate drainage paths across a ridge in the same patch. Shared subsurface storage may transmit moisture slowly across a patch, never teleport a surface stream. Invalidate affected columns, neighbours and receiving paths on a dig, build, fill or drain. Recompute capacity when the exposed soil changes. Move excess to the same location’s surface balance. Never throw it away on an edit.

Keep the [contact wet bit](../../adr/0012-block-world.md) exact. A wettable cell loses it as soon as the last wetting neighbour leaves. Soil moisture can remain high for days. Use that separate quantity for roots and any lingering dark bank. Amend the [block-world design](2026-12-08-block-world-design.md) and ADR 0012 through their owners.

### Overlapping surfaces and structures

The following boundary choices are proposals. Rain lands once on the highest exposed block or water surface. Track surface paths by their supporting block and elevation wherever surfaces overlap. For example, rain on a plank bridge can run off its edge while water flows underneath. A solid overhead block removes direct rainfall and sunlight below it. The bed underneath retains its soil capacity, stored water and contact with the stream. Adding a roof alone must leave that storage intact. Sheltered soil can still dry and exchange water. There is only one shallow groundwater reserve per patch.

Only physical blocks intercept or divert water in W3. A structure entity alone, such as the present cabin, supplies no implicit roof, dam or drain. Test rain interception with physical roof blocks and verify under-deck flow on an independent bridge fixture.

### Material and plant response

Use versioned soil profiles with a small table of storage, infiltration, drainage and nutrient properties. Match material definitions to profiles once when loading the bundle. Reordering the material palette must preserve behavior. Sand and gravel drain readily, clay restricts infiltration, loam retains plant-available water, peat holds more, and solid rock sheds rain. Treat mud as a saturation-dependent soil condition and compost as a nutrient-bearing soil amendment. Exercise the new profiles in controlled lab terrain. W5 owns geological deposits and W6 owns production recipes.

Soil temperature follows regional air temperature and surface light with a delay that depends on moisture. Hold a bounded nutrient reserve from the profile and any explicit amendment. Keep it available for W4 without simulating a full nutrient cycle. Sample water depth at the actual column and surface elevation. Never interpolate across a wall or between a deck and the stream below it.

Existing rooted flora can draw a bounded amount from accessible soil according to light, temperature and available moisture. Record unmet demand. Use stable entity order for competing roots, count uptake as water leaving the model through transpiration, and stop charging the soil when the store is empty. Static scenery has no invisible water demand. Expose the sample and withdrawal operations for W4, which owns growth, death, reproduction and decomposition. W3 creates no new species or lifecycle rules.

## One water budget

Use integer volumes with sub-litre accounting. One millimetre on a 0.25 m² column contributes exactly 250 mL. Keep existing liquid bodies in whole litres. Carry fractions at the owning location through dry spells, topology changes and saves. Never round each patch independently and silently discard the difference.

```text
stored = finite bodies + surface balances + root-zone water
       + shallow groundwater + water in transit + credited fractions

change in stored = rain admitted + other external inputs
                 + net spring release + sea outflow − sea inflow
                 − evaporation − root uptake
```

Count each amount once. A pending request still owned by its source is outside the transit term. Seepage, pooling, infiltration and drainage between stores are internal transfers. Keep the existing liquid ledger auditable by recording the exchange with fields in both directions. Verify the combined identity from independently summed stores at each experimental checkpoint and in small tests after every exchange. Preserve the signed spring convention. The atmosphere is an external boundary.

**Two kinds of spring.** A configured fixed spring stays an external boundary with the level and inflow defined by its world. A layout can contain zero or many. A natural seep draws from a finite shallow reserve into a low exposed column. Its supply varies with recharge and can stop. A seep never gets the infinite spring kind. No source is added to sustain any particular river.

**Coast and river head.** I propose one-way groundwater drainage through permeable ground bordering actual sea cells, limited by conductivity, available water and positive head above sea level. Count this export separately from liquid-to-sea transfers and include both exactly once in total sea inflow. Neither fixed boundary can recharge an underground store directly. Groundwater has no direct exchange with the installed spring. Surface water still follows [the existing boundary rules](../../adr/0012-block-world.md), including absorption by a fixed body. Finite river reaches can wet their beds. Test high and low water tables against a coast, an impermeable bank and the spring.

### Transfer order

Use the existing fixed-step kernel. Keep W2 weather sampling, its seeded streams and regional sub-millimetre remainders. Use the configured water cadence. Start soil exchange at the weather interval. On the W2 clock these are five ticks for water and 3,000 ticks for soil, giving 144 soil steps per day. Apply rates to elapsed simulation time, independent of playback speed and the 24-hour clock display.

1. **Collect rain once.** On a regional pulse, partition the exposed columns at that tick between finite water, land and fixed boundaries. Credit open finite water through the liquid path. Retain land rain at its catchment until the next soil step. Exclude rain over fixed sea and spring surfaces from admitted rain and report it separately. A covered column catches rain on the highest modeled surface. Water cannot fall through a solid roof into soil below. Replace the old overlapping counting path wherever W3 takes over.
2. **Exchange with soil.** Absorb available surface water up to the infiltration rate and spare capacity. Let submerged permeable beds draw from finite bodies with the same limits. Root demand and evaporation compete for what remains in a fixed order. Evaporation responds to warmth, effective light, air dryness and exposure. Limit all withdrawals to available water. Preserve root-zone moisture in dry intervals until a transfer actually removes it.
3. **Recharge and release.** Drain excess soil water downward. Exchange groundwater slowly between neighbouring permeable patches according to differences in water-table elevation. Groundwater may return to dry soil or seep where the water table intersects low terrain. Use a read snapshot and bounded outgoing shares so traversal order cannot create water or move it arbitrarily far in a step.
4. **Route surface excess.** Follow downhill faces. Retain water in hollows, resolve flats deterministically and overflow at the lowest reachable saddle. Accumulate shallow films below the liquid minimum depth. When sufficient water collects, fund a real pool through the existing liquid writer. Remove the balance only on acceptance. A dried pool may later be replaced by a new body with a different ID.
5. **Commit once.** On a coincident tick order weather, rain, field exchange, liquid commit and actions. The liquid system owns final debits, credits, geometry and the single flow event. Respect its body cap, write, chunk and split budgets. Retry blocked work fairly with retained volume, including when a recipient merges, splits or disappears. An action changing terrain affects the next applicable transfer. Field-only changes do not fabricate block edits.

## Persistence, visibility and ownership

- Declare facets, cadence, law versions and dependencies in the kernel. Use stable column, patch, body and entity order. No browser clock, network, randomness from the host or map iteration may decide a transfer.
- Save and hash every quantity affecting the future, including queues, fractional balances, due phases and fairness cursors. Preserve clone isolation and failed-commit rollback. Propose checkpoint 10 with a fresh W3 store. Retain W2 saves with their compatible bundle and runtime. Reject incompatible state explicitly. No automatic migration.
- Use the same Go kernel in the CLI, interactive lab and runtime. Supply the chosen bundle and matching initial block export to each observer and verify their fingerprints. Never substitute the island export for another map. The existing viewer’s pond, lake, breach and southeast shortcuts are specific to its demo. W3 inspection uses the selected location, its actual region and any body present there. Camera bookmarks are optional presentation data.
- The lab records regional weather, evaporation, uptake, surface extent, soil storage, groundwater, runoff, boundary exchanges and balance error in CSV and JSON. Experiments can define sample areas, including an initially dry site. Follow the area through splits, mergers and disappearance. A landmark entity cannot supply water or establish that the site is wet. Distinguish dry, unknown and outside the map.
- Normal water changes reach the viewer through existing verified block events. Keep full fields private to the lab. Any new wire projection or manifest schema goes to Foundation for generated contracts, validation and version review. No checkpoint-only protocol bump. No client-side water simulation, live world controls or hidden global knowledge for creatures.
- World engine owns field state, laws and terrain coupling. Runtime owns scheduler integration and durability. Agree their interfaces in writing before code. Foundation owns contract and ADR changes. The renderer owns visual interpretation. Keep arbitrary experiment inputs confined to isolated runs.

## What will prove it works

| Experiment | Required evidence |
| --- | --- |
| Layout independence | Run identical laws on an empty inland hollow, a sloped catchment crossing a chunk seam, an outlet to a coast and a multi-basin map with independent sources. Include a non-square map and a different origin. No fixture requires island IDs. |
| Larger extent | Repeat a bounded catchment in a wider map with the same local terrain, climate forcing and boundaries. Shift it by whole patches so a channel straddles a chunk seam. Compare translated physical samples and transfer totals, independent of body IDs. Then open a channel into adjoining land and show that each cross-seam transfer is accounted once. Report active work and memory for both sizes. |
| Rain pulse | A measured pulse on dry land raises moisture, sends runoff downhill and forms a finite pool in a hollow. A dry interval removes the pool by accounted losses. Contact wetness ends before the bank dries. |
| Persistent wetland and disappearing pond | With the same forcing, compare a retaining, recharged basin with a freely draining one. The first stays saturated through a dry interval. The second loses its final water cell. Rewet the empty depression without relying on its old body ID. |
| Irrigation | Compare identical seeded terrain with and without a legal one-block channel dig. The downstream soil gains measurable moisture in the cut case. A blocking ridge in the control prevents surface leakage. |
| Long-run regression | Repeat the installed W2 seed for 51,840,000 ticks as one comparison. Record day 47, wet-season peaks, dry-season changes and inundated area. Run the seasonal comparison on an unrelated layout too. Explain gains and persistent wetlands from the budget. Test complete drying in the controlled draining fixture, without prescribing the outcome on either map. |
| Accounting and recovery | Zero unexplained volume across rain boundaries, material edits, capacity deferrals, drying, merges and splits. Compare identical seeds, different sampling periods and a mid-storm checkpoint restart for matching future state and events. Exercise production rollback and replay. |
| Performance | Measure active patches, route visits, waiting work, peak memory, checkpoint bytes, tick cost and lab throughput against W2 on the same machine. Sustain the installed 10 Hz runtime. Confirm that a quiet liquid tick does no island-wide field scan. |

## Decisions left to the builder

Choose coefficients, initial saturation, exact fixed-point scales, cache layout, terrain routing algorithm and work budgets with small measured fixtures. Record them in the execution plan or its calibration results, pin behavior with deterministic tests, and report any change to the W2 weather distribution separately. The implementation plan must cover the [W3 roadmap](../plans/2026-12-10-world-first.md#w3--soil-fields-and-hydrology-coupling), ownership, test-first tasks, review and release checks. A separate review precedes execution.
