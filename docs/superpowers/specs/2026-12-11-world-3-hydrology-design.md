# W3 · Soil, fields and hydrology coupling

**Proposed for Jérôme’s review · 11 December 2026**

Base `7960e1e` on local `main`, including the 3D lab · protocol 4.1.0 · checkpoint 9 · liquid law 2

## What W3 must deliver

Two plots can look dry after a flood and still differ in moisture, warmth and fertility. Those differences must change how a rooted plant fares. Digging through a bank can help one plot and flood the path to another. A hollow can stay marshy across seasons. A pond can vanish completely, and the next storm might fill a different hollow.

The [approved W3 scope](../plans/2026-12-10-world-first.md#w3--soil-fields-and-hydrology-coupling) requires all of the following. Jérôme chose B for the water model and wants both lasting wetlands and naturally disappearing ponds to be possible across different layouts and a growing map. The specific mechanisms below are proposals for review.

| W3 obligation | Evidence required before completion |
| --- | --- |
| Five coarse or sparse fields | Independently sample moisture, soil temperature, available nutrients, light and water depth. Show how history affects the first three and how physical cover and water geometry change the other two. |
| Coupled water cycle | Close the water budget through rain on dry and flooded land, runoff, absorption, release, evaporation from water and soil, plant use, pooling, flooding and recession. |
| Contact versus lingering moisture | Amend both governing documents first. Demonstrate a bank with no wet bit that still supports roots and looks damp in the lab. |
| Five usable materials | Obtain and use loam, peat, gravel, mud and compost through ordinary world rules. Check inventory and soil balances across edits. |
| Three creature choices | Show that a dug channel changes a plant, that local soil conditions matter when choosing a planting site, and that flood exposure changes the usability of a building site. |
| World Lab | Run a measured rain pulse and paired channel experiment headlessly. Inspect the same outcomes in 3D, with reproducible records and zero unexplained water. |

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

## First decision · Two meanings of wet ground

Before implementing fields, the spec owner and Foundation must record this amendment in [block-world §6](2026-12-08-block-world-design.md) and [ADR 0012](../../adr/0012-block-world.md). W3 completion requires both edits and the tests below.

> A wettable block is wet exactly while at least one face neighbour contains a wetting liquid. Recompute contact on each edit or flow. Root-zone moisture persists separately and changes only through accounted transfers. Roots and lingering ground colour use that field. The contact bit has no timer.

Validate the same contact bits and block fingerprints in Go and TypeScript. On a drained bank, the final contact clears immediately. Moisture, a root's next withdrawal and the visible damp bank can outlast it. Include a test material that is wettable but has no root-zone storage.

## World model

### Layout and expansion

- Read origin, extent, block scale, material properties and boundary kinds from the world data. Ask the weather system which region covers a location. The current quadrant rule stays in weather. A closed basin with no spring, sea, vegetation or initial liquid must be able to collect rain and form its first pond.
- Partition fields by spatial chunk coordinates and local patch coordinates. Keep identity independent of total map width, array stride, camera position and load order. Use checked coordinate arithmetic. Reuse the current codec’s indexing only at its boundary. Keep field state and pending work local so growing to the east or west does not require a new hydrology law.
- A chunk seam is an ordinary neighbour relation. A region seam changes the rain sample. Neither is a wall, a drain or a new water source. The current physical volume edge is closed under ADR 0012. Only actual sea cells act as sea. Distinguish an unavailable neighbour from a physical edge and retain pending transfers until they can settle once. Rendering a different set of chunks must leave the simulation identical.
- Update active catchments and affected neighbours. Use cached exposure counts and regional rain accumulation to avoid a full block scan at each pulse. Equilibrium patches may sleep only when accumulated inputs and wake-up rules reproduce uninterrupted stepping. Preserve water and work across budget boundaries. Publish how cost grows with active area and with total extent.
- **Expansion boundary.** W3 must handle different valid world sizes from startup. Online terrain generation, expanding a running save, changing the current climate partition and lifting wire limits need separate versioned work. The current [download schema](../../../contracts/v1/block-world.schema.json) permits at most 5,120 chunk entries and 256 water bodies. A valid larger extent alone does not guarantee a valid export. Expose pressure on those limits in the lab. Never discard water to satisfy a limit.

**When all body slots are occupied.** Water awaiting a pool stays on the actual terrain. It can still soak in, evaporate, flow into an existing body or overtop a saddle. Use its depth for roots and surface shading. Expose pending depth, volume and wait time separately in the lab. Only committed liquid cells change contact bits and movement. If a capacity delay leaves a walkable route where the water would block passage, flag the run as capacity-limited and fail its acceptance check. A normal seasonal run must pass without that discrepancy. If the cap prevents this, resolve the representation with Foundation before shipping W3. Test a deliberately full table, then free a slot and verify that only the remaining water enters the new pool once.

### Stores and terrain

Go owns all transfers. Keep the current liquid writer, finite bodies, boundary kinds, flow events, merge and split rules. Add sparse, independently writable **2 m × 2 m soil patches** as the initial resolution. Each covers 4 × 4 columns under today’s half-metre block rule. A patch stores root-zone water, shallow groundwater, temperature, available nutrients and fractional balances. A sparse list tracks unpooled surface water at actual receiving columns. Light and water depth come from the current weather, exposure and liquid geometry. Cache only what can be reconstructed exactly. Initialise moisture and groundwater from a versioned soil profile and count them in opening storage.

Patch boundaries must preserve region boundaries and terrain barriers. Cache exposed column heights, material contributions and downhill edges from the real blocks. Respect the face connectivity of trenches, banks and walls. A one-block-wide cut must work even within one patch. Keep separate drainage paths across a ridge in the same patch. Shared subsurface storage may transmit moisture slowly across a patch, never teleport a surface stream. Invalidate affected columns, neighbours and receiving paths on a dig, build, fill or drain. Recompute capacity when the exposed soil changes. Move excess to the same location’s surface balance. Never throw it away on an edit.

### Five fields at a location

Give roots, terrain laws and lab probes one read-only Go sampling path keyed by block column, supporting surface and tick. Keep fields separate from solid occupancy. Within a patch, split root zones at disconnected soil surfaces, impermeable barriers and climate boundaries. Group like soils where they share a connected bed. Use the containing zone's value without interpolation across zones. A root can only draw from soil touching its support. An area sample aggregates by contributing area and reports missing coverage. A missing soil layer differs from dry, nutrient-poor soil.

| Field | Authoritative value and update | What it changes |
| --- | --- | --- |
| Soil moisture | Stored water in mL and capacity per root zone. Expose the filled fraction. Update at soil exchange and reconcile capacity on edits. | Infiltration, runoff, drainage, root supply, mud and damp colour. |
| Soil temperature | Signed fixed-point °C per zone. Each soil step moves partway toward the regional air and absorbed-light target. Wetter soil changes temperature more slowly. | Evaporation and root activity. Equal air temperatures can leave different soils after a hot afternoon. |
| Available nutrients | Finite integer nutrient units per zone, with a versioned opening stock, compost inputs and measured root withdrawals at soil steps. | Nutrient shortage limits plant condition even with enough water. Depleted ground stays depleted across dry spells and saves. |
| Light | Effective daylight fraction at the supporting surface from celestial light, regional cloud and overhead cover. Read current forcing and invalidate cached exposure on edits. | Direct exposure, heating, evaporation and plant activity. A solid roof screens direct light immediately. |
| Water depth | Local mm above the sampled bed from committed liquid geometry, with sub-threshold surface storage reported separately. Refresh on edits and liquid commits. | Submergence, root stress and flood exposure. An elevated deck can be dry above a flooded bed. |

Store the first three and any pending balances. Reconstruct light and depth exactly from checkpointed state. A sparse sample of either derived field must agree before and after cache eviction. Wind remains regional weather input. A local wind field belongs to a later phase.

### Overlapping surfaces and structures

The following boundary choices are proposals. Rain lands once on the highest exposed block or water surface. Track surface paths by their supporting block and elevation wherever surfaces overlap. For example, rain on a plank bridge can run off its edge while water flows underneath. A solid overhead block removes direct rainfall and sunlight below it. The bed underneath retains its soil capacity, stored water and contact with the stream. Adding a roof alone must leave that storage intact. Sheltered soil can still dry and exchange water. There is only one shallow groundwater reserve per patch.

Only physical blocks intercept or divert water in W3. A structure entity alone, such as the present cabin, supplies no implicit roof, dam or drain. Test rain interception with physical roof blocks and verify under-deck flow on an independent bridge fixture.

## Soil as a resource

Use versioned material profiles for storage, infiltration, drainage, nutrient supply and mud eligibility. Resolve by material identity at bundle load. Reordering the palette must preserve behaviour. Include ordinary sand, clay, existing soils, impermeable rock and building materials. Sand drains readily, clay restricts infiltration and rock sheds rain. Provide reachable finite sources in a playable W3 bundle and use the same action paths in the lab. A map can lack a given resource.

| Material | How to obtain and use it | Required difference |
| --- | --- | --- |
| Loam | Dig dry loam for `block.loam` and place it with `build_block`. | A watered bed keeps more plant-available water than gravel. |
| Peat | Dig and place `block.peat`. | At equal depth a saturated bed retains more water than loam after free drainage. |
| Gravel | Dig and place `block.gravel`. | Replacing a retaining layer allows faster drainage and earlier recharge below. |
| Mud | Dig eligible saturated surface soil to take `material.mud` in place of its usual single yield. Check actual root-zone saturation, independent of the contact bit. | The wet and dry digs yield different inventory. Use one station-free `craft` recipe to pack one mud into one `block.dirt` and place it. Keeping the mud instead leaves an input for [chain 14](../plans/2026-12-10-world-first.md). |
| Compost | Gather a finite portion of decomposed litter from configured scenery as `block.compost`. Place it as enriched ground. Digging that ground yields ordinary dirt. | One placement adds a fixed, measured nutrient dose. A depleted bed benefits and digging it back up cannot mint another dose. |

Place compost in a legal empty cell beside a bed, leaving the plant's support intact. Divide the dose once among the receiving soil zones touching its faces, with equal shares per distinct zone and ties in coordinate order. With no eligible neighbour the dose stays in the compost's own soil. The finite litter supply limits applications. Test contact across a patch seam and separation by a wall.

Recheck the actual yield and inventory space on admission and completion. A failed action leaves terrain, inventory and fields untouched. Commit successful changes together. Material items carry no free water. Displaced water stays at the site. Reassign existing stores by overlapping soil area on splits and joins, carrying remainders in stable order. Profile defaults fund the opening world only. A newly placed ordinary block cannot reset fertility or moisture. Keep nutrients at the site when support remains, and record any removed with the last soil as an explicit loss. Reconcile opening nutrients plus compost against remaining soil, cumulative plant uptake and excavation losses. Check repeated dig and build cycles, failed transfers and restart between gathering and placement.

W3 supplies the material properties and finite examples. W4 supplies decomposition, W5 adds geological distribution and W6 uses mud in daub. None of those later systems is needed to demonstrate the W3 effects.

## Plant response and local choices

**Plants must visibly respond.** Give existing rooted flora entities a bounded condition driven by their environment. At each soil step sample their supporting zone, light, temperature and water depth. Compute water and nutrient demand, withdraw only what is available in ascending entity ID order and record requested and actual amounts. Count water taken up once as transpiration. Static scenery has no hidden root demand.

Let sustained shortage, cold, shade or prolonged submergence depress condition. Adequate moisture, warmth, light and nutrients allow recovery over multiple steps. Throttle demand in darkness and unsuitable temperatures. Record condition and limiting factors in the lab. Show a drooping or recovering plant in the viewer from the Go state. W3 does not advance lifecycle stages, regrow resources or kill plants. W4 can reuse the sampling and withdrawal path for species, growth and reproduction.

**Give creatures evidence for a choice.** Propose a bounded, additive ground description on visible, in-reach entries of `Observation.blocks.nearby`. Describe observable conditions such as dry, damp, saturated or standing water. Show the plant's visible condition only where it can be seen. Hide underground reserves, exact fertility, remote fields, the lab's causal diagnostics and future flood predictions. Changing hidden fields alone must leave the observation unchanged.

This perception change also takes up the [roadmap's sight-through-walls check](../plans/2026-12-10-world-first.md#12-architecture-follow-ups-from-the-december-11-review). Filter occluded entities, scenery and nearby and nearest material entries before truncation, and derive action targets from filtered candidates. Keep list bounds and deterministic order. A bush and distinctive material behind a solid wall must disappear entirely, including their cues and target references, then reappear through an open doorway.

Use matched, already rooted plants to compare prospective planting sites. A scripted actor can choose between patches with different local cues, cut a channel with `dig` or raise a site with `build_block`. Let actual water depth and existing movement and placement rules determine whether a site remains usable. Keep legal construction in water possible. No special irrigation action, perfect site score or blanket building ban. The roadmap assigns the full plant lifecycle to W4 and the missing `plant` and `water` handlers to W6. No changes to the mind or scheduler.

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
2. **Exchange with soil.** Absorb available surface water up to the infiltration rate and spare capacity. Let submerged permeable beds draw from finite bodies with the same limits. Update soil temperature, satisfy root demand, then evaporate from open water, films and exposed soil, with one evaporation demand per exposed surface. Evaporation responds to warmth, effective light, air dryness and exposure. Limit all withdrawals to available water. Preserve root-zone moisture in dry intervals until a transfer actually removes it.
3. **Recharge and release.** Drain excess soil water downward. Exchange groundwater slowly between neighbouring permeable patches according to differences in water-table elevation. Groundwater may return to dry soil or seep where the water table intersects low terrain. Use a read snapshot and bounded outgoing shares so traversal order cannot create water or move it arbitrarily far in a step.
4. **Route surface excess.** Follow downhill faces. Retain water in hollows, resolve flats deterministically and overflow at the lowest reachable saddle. Accumulate shallow films until there is enough to fund a real pool through the existing liquid writer. Remove the balance only on acceptance. The minimum spread depth is a threshold for adding a cell. An existing pool can fall below it. Drain the last cell only when the body has zero whole litres left. Any sub-litre remainder belongs to the local surface balance and can still evaporate. A dried pool may later be replaced by a new body with a different ID.
5. **Commit once.** On a coincident tick order weather, rain, field exchange, liquid commit and actions. The liquid system owns final debits, credits, geometry and the single flow event. Respect its body cap, write, chunk and split budgets. Retry blocked work fairly with retained volume, including when a recipient merges, splits or disappears. An action changing terrain affects the next applicable transfer. Field-only changes do not fabricate block edits.

## World Lab · What to run and what to see

Extend the existing isolated `worldlab` runner with reproducible rain pulse and irrigation experiments. Pin bundle, laws, seed, initial fields, sample sites, duration, weather forcing and action inputs. Feed measured rain and natural weather through the same W3 exposed-area accounting. Record any override as an explicit lab input and keep a separate unforced run from daylight and weather through to plant condition. Never inject a pool, set a plant result or write soil moisture during a trial.

Report the following at the start, at each sample and at the end. Keep cumulative counters so a short event between samples survives. Include the input record, checkpoints, final hash, first failed invariant and pass or fail in structured output.

- **CSV and JSON** with regional forcing, exposed area, admitted and excluded rain, each water store, internal transfers, evaporation by source, transpiration, external exchanges and independently computed residual. Include nutrient inputs, uptake, losses and residual. Define the unit and sign on every counter.
- **Site histories** with all five fields, material, contact, surface film, groundwater, inundated area and duration, plus root demand, uptake and plant condition where present. Follow a location through body splits, mergers and disappearance. Distinguish dry, unknown and outside the map.
- **3D lab** using the same experiment inputs, Go kernel and initial export. Choose a location on any layout. Show its current readings and tick in the compact HUD, shade moist ground after contact clears and show plant condition. Pause and step through filling, flooding, recession and recovery. Compare the HUD to headless samples at matching ticks, including a reconnect. Keep the general experiment catalog, charting, replay UI and full overlay suite in W7.

## Persistence, visibility and ownership

- Declare facets, cadence, law versions and dependencies in the kernel. Use stable column, patch, body and entity order. No browser clock, network, randomness from the host or map iteration may decide a transfer.
- Save and hash every quantity affecting the future, including queues, fractional balances, due phases and fairness cursors. Preserve clone isolation and failed-commit rollback. Propose checkpoint 10 with a fresh W3 store. Retain W2 saves with their compatible bundle and runtime. Reject incompatible state explicitly. No automatic migration.
- Use the same Go kernel in the CLI, interactive lab and runtime. Supply the chosen bundle and matching initial block export to each observer and verify their fingerprints. Never substitute the island export for another map. The existing viewer’s pond, lake, breach and southeast shortcuts are specific to its demo. W3 inspection uses the selected location, its actual region and any body present there. Camera bookmarks are optional presentation data.
- Normal water changes reach the viewer through existing verified block events. Keep precise fields on the private loopback lab path. Tie bounded lab samples and visible ground updates to their tick and bundle. Refresh stale samples on reconnect. A camera or probe must never change a simulation hash.
- Request Foundation review for material definitions, local perception and lab projections. Use generated contracts validated on receipt and before sending. Propose 4.2.0 for purely additive changes from 4.1.0 under the [contract rules](../../../contracts/README.md). A change to existing wire semantics requires a separate major-version decision. Save format and law versions advance independently. No client-side water simulation or live world controls.
- World engine owns field state, laws and terrain coupling. Runtime owns scheduler integration and durability. Agree their interfaces in writing before code. Foundation owns contract and ADR changes. The renderer owns visual interpretation. Keep arbitrary experiment inputs confined to isolated runs.

## What will prove it works

| Experiment | Required evidence |
| --- | --- |
| Layout independence | Run identical laws on an empty inland hollow, a sloped catchment crossing a chunk seam, an outlet to a coast and a multi-basin map with independent sources. Include a non-square map and a different origin. No fixture requires island IDs. |
| Larger extent | Repeat a bounded catchment in a wider map with the same local terrain, climate forcing and boundaries. Shift it by whole patches so a channel straddles a chunk seam. Compare translated physical samples and transfer totals, independent of body IDs. Then open a channel into adjoining land and show that each cross-seam transfer is accounted once. Report active work and memory for both sizes. |
| Rain pulse and evaporation | Use a dry permeable slope draining to a closed, impermeable hollow with no roots, leaks or outlet. Independently compute input from depth × exposed area. Measure positive soil gain, downhill flux and a new finite pool. Once runoff stops, the pool and any residual film must reach zero by evaporation alone, with loss equal to measured evaporation. Separately show evaporation depleting moist soil. |
| Flood and recession | Saturate a permeable hollow. Continued rain overtops the saddle and increases inundated area on previously dry land. After drainage, a bank loses contact immediately, still looks damp and supplies a root, then dries. Show subsequent release of stored water to a dry zone or seep. |
| Persistent wetland and disappearing pond | With the same forcing, compare a retaining, recharged basin with a freely draining one. The first stays saturated through a dry interval. The second loses its final water cell. Rewet the empty depression without relying on its old body ID. |
| Thermal memory | Preheat one bed, then give both the same air, light, moisture and material. Their temperatures and root response initially differ and converge under equal forcing. Repeat with wet and dry beds to demonstrate different thermal lag. |
| Nutrient memory and materials | Exercise all five acquisition and use paths above with real actions. Compare identically watered, nutrient-limited plots before and after a single compost dose against a matched ordinary fill. The amended plot supplies more nutrients and improves plant condition. Restore after uptake and prove depletion persists without duplicating the dose. |
| Light and depth | Build and remove a physical roof, then repeat over a flowing channel. Measure the change in light, rain interception and root activity. Verify the shaded bed keeps its water on placement, flow continues below the deck, and depth follows filling and drainage independently on each surface. |
| Irrigation | Compare identical seed, weather, plant, initial stores and elapsed ticks. Only one actor completes a legal one-block channel cut. Record the action, cross-section flow, downstream infiltration, increased soil moisture, greater plant uptake and improved condition over the uncut control. The intact ridge must block surface flow. |
| Choosing ground for planting | Compare identical rooted plants on dry, damp and persistently flooded plots with equal fertility and light. Have a scripted actor choose using only local observations. The damp plot supports better condition. Repeat with positions swapped and with the wall and doorway check. Beyond reach the actor loses the detailed ground cues. |
| Building on flood-prone land | Build comparable low and raised approaches using legal placements. Both are initially accessible. Shallow water at the feet remains passable. In the same storm, water fills the next cell above the feet on the low approach and blocks the route while the raised approach stays usable. Keep the actor clear of the flooded cells and recheck access after recession. |
| End to end | In an unforced seeded run, trace changing daylight, weather, rain, soil response and a plant's condition by tick. Check headless and 3D samples agree and private measurements never enter creature observations. |
| Long-run regression | Repeat the installed W2 seed for 51,840,000 ticks as one comparison. Record day 47, wet-season peaks, dry-season changes and inundated area. Run the seasonal comparison on an unrelated layout too. Explain gains and persistent wetlands from the budget. Test complete drying in the controlled draining fixture, without prescribing the outcome on either map. |
| Accounting and recovery | Zero unexplained volume across rain boundaries, material edits, capacity deferrals, drying, merges and splits. Compare identical seeds, different sampling periods and a mid-storm checkpoint restart for matching future state and events. Exercise production rollback and replay. |
| Performance | Measure active patches, route visits, waiting work, peak memory, checkpoint bytes, tick cost and lab throughput against W2 on the same machine. Sustain the installed 10 Hz runtime. Confirm that a quiet liquid tick does no island-wide field scan. |

## Decisions left to the builder

Choose coefficients, initial saturation, exact fixed-point scales, cache layout, terrain routing algorithm and work budgets with small measured fixtures. Pin thresholds and comparison windows before running the acceptance experiments. Record them in the execution plan or its calibration results, pin behaviour with deterministic tests and report any change to the W2 weather distribution separately.

The execution plan must map every obligation above to an owner, a test-first task and recorded evidence. Include the two wetness amendments, generated contract checks, whole-branch review, `make test`, `make smoke` and `make db-test` when the store changes. Jérôme reviews that plan before execution.
