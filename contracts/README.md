# Symbios contracts (v1)

`contracts/v1/` is the single source of truth for every message that crosses a process or language boundary. Nobody writes DTOs by hand. Go and TypeScript bindings, schema copies and typed fixtures are generated from these files by `tools/contractgen`. CI fails when generated output drifts (`make check-gen`).

The wire protocol is **9.2.0**. Every world manifest requires `climate`, `soil`, [`vegetation`](../docs/adr/0015-vegetation.md) and [`workshop`](v1/workshop.schema.json), including the manifest inside a private `LabStart` ([ADR 0014](../docs/adr/0014-complete-worlds.md)). Creature observations expose each visible resource’s type and apparent fill (empty, partial or full) and each plant’s visible growth stage. The private plant population retains exact reserves, age, progress and seed cohorts. Named plants also project through their entity. Snapshots and heartbeats carry the current block fingerprint and its event revision under [ADR 0012](../docs/adr/0012-block-world.md).

`soil` defines one shallow groundwater reserve per patch and up to 256 material profiles. An explicit empty `profiles` array and zero groundwater capacity are valid. Resolve profiles by unique material slug at bundle load. Capacity is a water depth in mm, rates use mm per simulated hour, and opening fills use 0–1000 permille. Root-zone moisture persists independently of the six-face contact bit. A nearby visible block within reach can carry `groundCondition` and a visible plant can carry `plantCondition`. Both are optional bands. Groundwater, exact soil values and causes of plant stress stay private.

A bundle requires a fluid material named `water` and may include additional fluids. A solid with no profile or zero capacity has no root zone. See the [installed profiles](../docs/superpowers/plans/2026-12-11-world-3-calibration.md#installed-materials).

The [installed schedule](../docs/adr/0022-four-seasons.md#versions) at 100 ms runs weather law 2 every 3,000 ticks, rain law 3 every 5, soil law 6 every 3,000, liquid law 10 every 5, vegetation law 5 every 3,000, then resources law 1, workshop law 1 and actions law 8 every tick, all with phase zero in that order. The manifest sets the simulation step and liquid cadence. Runtime, replay and World Lab all advance through `Kernel.Step`. Rain enters the fields once. Field-only changes leave block revisions untouched.

`SetLiquidInputs` accepts up to 64 external sources with distinct IDs. Each rate must be nonnegative and its offer over the entire rectangle must fit the per-material `inputIn` limit of 9,007,199,254,740 L. Multiply the rate in mm by the column count, divide by four and round half up to whole litres. Invalid replacements leave the previous list intact. Before spill, the liquid system processes sources by ID and finite bodies by ID. Each body receives an offer over its surface columns inside the rectangle. Only litres that fit the remaining ledger capacity and the body's 32,000 mm and 2⁴⁰ L limits enter the world.

The island's `climate` configures its 60-day year, 25° axial tilt, 40° north latitude and quadrant layout. Each day lasts 43,200,000 simulated milliseconds at the existing 100 ms tick. The bundle ID covers the complete manifest bytes. World snapshots and deltas sample the southeast quadrant containing the installed spawn. Observations sample the creature's quadrant. A regional Environment can identify its `region` and rolling `seasonalCondition`. Weather measurements use the existing `variables` array and provenance fields. See [ADR 0013](../docs/adr/0013-regional-weather-contract.md) for the block boundaries, units and domains.

The generator can also load a schema namespace that is not part of the wire protocol (`loadModel` takes additional sources). No additional namespace is installed. The Go runtime and the viewer load the block world.

The block codec's shared Go/TypeScript test vectors are [`tests/contracts/testdata/block-vectors.json`](../tests/contracts/testdata/block-vectors.json), written by [`make-block-vectors.mjs`](../tests/contracts/testdata/make-block-vectors.mjs) from the byte layouts in ADR 0012. The same generator writes `fixtures/valid/BlockWorld/tiny.json` and the invalid BlockWorld fixtures, and `make check-gen` runs it with `--check`.

## Layout

| Path | Content |
| - | - |
| `v1/VERSION` | Protocol version (`ProtocolVersion` in Go/TS, carried in snapshots, manifests, requests). |
| `v1/*.schema.json` | JSON Schema 2020-12, restricted subset (below). `$id` base `https://symbios.invalid/contracts/v1/`. This host is deliberately unresolvable, so schemas are never fetched over the network. |
| `v1/openapi/*.openapi.json` | OpenAPI 3.1 for the runtime observer API and the mind API. Bodies `$ref` the schemas above. |
| `v1/fixtures/valid/<Type>/*.json` | Instances that must validate in Go and TS. In Go they must also round-trip: strict decode → encode → deep-equal with the original. |
| `v1/fixtures/invalid/<Type>/*.json` | `{ "description", "expectPath"?, "data" }`. `data` must be rejected, and the error must point at `expectPath`. |
| `v1/fixtures/streams/*.jsonl` | Recorded StreamMessage sequences with `expectations.json`, replayed by the TS `StreamTracker` tests and the Go producer-continuity tests. |

Go and the mind tests share [dig-and-build.json](v1/fixtures/valid/Observation/dig-and-build.json). The runtime test compares it against the staged island observation, including exposed cliff faces.

Generated output goes to:

- `generated/go/contracts/`: Go types, enums, unions, registry, `Validate`, `Decode[T]`, `Encode`, and embedded schemas.
- `packages/contracts/src/generated/`: TS types, registry, schema documents, and typed fixtures (`@symbios/contracts/fixtures`).

## Subset rules (enforced by `contractgen` lint)

These rules keep the bindings simple, the validators equivalent across languages, and every message bounded.

1. Every object sets `additionalProperties: false`. Unknown fields are rejected everywhere (Go decodes with `RejectUnknownMembers`; Ajv runs strict).
2. Objects, enums and unions are named `$defs` entries whose key equals their `title`. A file's root type is named by its `title`. No inline objects or inline enums.
3. Unions are `oneOf` of bare `$ref`s whose variants share a `const` discriminator property (`kind`, `type`, `op`, `outcome`, `status`). An object-level `oneOf` is allowed only to express "exactly one of these fields" (`required`-only branches).
4. Every number has a finite `minimum` and `maximum`. Integers stay within ±(2^53−1), so JS numbers are exact.
5. Every string has `maxLength` or an anchored (`^…$`) `pattern`. Every array has `maxItems`.
6. Enum values are `lower_snake_case`.
7. No maps (`additionalProperties: <schema>`), `patternProperties`, or `format`. Canonical objects may use `allOf` solely for validation-only scalar conditions. Each `if` selects one constant from a required enum field. Its `then` constrains required fields to enum members or bounded numbers. See [ADR 0013](../docs/adr/0013-regional-weather-contract.md).
8. References target a file root or `/$defs/<Name>`. Every `$ref` must resolve.

## Nullability and optionality

- **Canonical contracts use omission, never `null`.** An optional field is absent from `required`, is a pointer or slice with `omitzero` in Go, and is `field?: T` in TS. `null` is invalid.
- **Strict-output schemas are the exception.** Today that is only `decision-draft.schema.json`, the schema sent to OpenAI Structured Outputs. Strict mode requires every property to be present, so optional values are `["T", "null"]` or `anyOf [{$ref}, {type: null}]`. These files must also be self-contained: no external `$ref`, no `oneOf`, no length keywords. The mind maps a draft to the canonical `DecisionProposal`, and nulls disappear at that step. The [strict draft](v1/decision-draft.schema.json) restricts scenery IDs to six digits, so a valid [canonical](v1/common.schema.json) ID such as `scn_1000000` cannot pass through this provider path. Workshop commands also extend beyond the current provider mapping. Preserve full IDs and numeric ordering.
- Required arrays are always present. They may be empty, but they are never `null`.

## Conventions shared by every contract

See ADR 0003 for the rationale.

- **Units:** distance in meters; angles in radians; time in integer milliseconds (`UnixMillis`, `SimMillis`, `DurationMillis`); money in integer microdollars. Water levels and volumes are the exception: integer millimetres and litres ([ADR 0012](../docs/adr/0012-block-world.md)).
- **IDs** are prefixed lowercase strings: `wld_ ent_ cmd_ req_ rsv_ gol_ mem_ jrn_ dev_ cap_ ep_ wb_ scn_`. Sensor IDs are unprefixed keys that are unique within one device. Scenery IDs begin with `scn_` and use six digits through 999999, then 7–15 digits without leading zeros. Compare suffixes numerically. IDs are never reused. Item, recipe and asset types are dotted slugs (`food.berry`). Items are keyed by slug, never by palette index; a block item is `block.<material slug>`.
- **Block edits** travel as one durable `blocks_changed` event per committed terrain or scenery edit (including gathers that change public plant bands or prop uses) and per liquid step that changed something (flow): changed cells with explicit wet bits, the touched chunks' fingerprints, the touched scenery's state, and water body replacements and removals. The event's seq becomes the revision of each listed chunk and of the block summary, which therefore also moves when only scenery changed ([ADR 0012](../docs/adr/0012-block-world.md#edits)). `/blocks` gives a prop `cleared` only when it is true and `gathersLeft` only after its first gather. Format 3 includes mutable prop overlays, sorted public plants with each plant's bare flag, each body's frozen flag and the snow cover in the world fingerprint, under the domain `symbios.w5`. See [ADR 0015](../docs/adr/0015-vegetation.md#format-2-fingerprint) and [ADR 0022](../docs/adr/0022-four-seasons.md#versions). **Flow.** A `flow` change that makes a cell liquid carries `body`, the id of the body whose liquid the cell holds: its owner after the step's merges (a same-tick split relabels after the write, and the viewer floods each fresh body from its anchor). `body` is absent on every other change. A `WaterBody` may carry `pending`, at most 64 split seeds, ascending by volume cell index and unique, absent when empty (never `[]`); its region is the anchor and every seed flooded as one body. Flow-born bodies take ids `wb_f` plus six digits (`wb_f000001`). A fluid material carries `liquid` (`minDepthMm`, `spillHeadMm`, `lipLitersPerTick`, `stepTicks`, `wets`) exactly when its category is `fluid`. `Observation.water` is required, at most 8 bodies in sight, nearest first. Water cells are `not_diggable`. Both codecs now validate the flow rules ([ADR 0012](../docs/adr/0012-block-world.md#decoding)): at least one fluid, each with `liquid`, `spillHeadMm` in `[minDepthMm, 500]` and 0.5 m blocks; regions per liquid, flooded from the anchor and the pending seeds, with any region cell as the anchor; a pool's `levelMm` derives from its `volumeLiters` (`levelOf`, `litersAt`); a fall targets a body of its own liquid; and contact wetness, wet exactly when wettable beside a liquid that wets. The terrain digest hashes each body’s pending seeds after its falls. **Ice.** Liquids law 9 sends one `blocks_changed` with cause `ice` after the flow event of a liquid step in which pools froze or thawed: no cells and no chunks, and the full record of each such pool, `frozen: true` when it froze and absent when it thawed. A viewer replaces those bodies and rebuilds `/blocks`. Creatures walk over the ice under actions law 8. **Land sheets.** Under liquids law 10 a land sheet has no spill head: a finite body whose cells all lie in one layer, every one of them air at the opening, spills everything above its lowest counted lip's layer bottom. Every other body keeps its liquid's `spillHeadMm`, so a viewer that draws a fall only once a body stands a spill head above its lip must treat a land sheet's head as zero.
- **Coordinates:** right-handed, +Y up, +X east, −Z north. Yaw 0 faces +Z.

## Workshop

[WorkshopRules](v1/workshop.schema.json) contains four required arrays keyed by `itemType`. A world can supply empty lists. The limits are 256 items, 16 tools, 32 station types and 64 placeable objects. Each tool lists its uses by action and target slug. A command selects at most one retained tool. A station selects hands-on or unattended processing. The placed item identifies its capabilities even when two objects share an asset.

Inventory capacity and creature carry capacity count slots after bonuses from the final contents, up to 64. Each carried type contributes its bonus once. A stack holds up to the smaller of `inventory.maxStack` and the item's optional `stackLimit`. Total carried units cannot exceed 10,000.

Each of up to 128 [recipes](v1/world-manifest.schema.json) lists 1–8 input stacks and 1–8 output stacks. Actor time is 1–120,000 ms. Processing time, when present, is a separate 1–43,200,000 ms. Fuel names an input stack. A [load](v1/fixtures/valid/ActionCommand/load.json) commits a job to one station. [Collection](v1/fixtures/valid/ActionCommand/collect.json) must name that station, recipe and original load command through `collectLoadId`. The three `station_job_changed` transitions are `loaded`, `ready` and `collected`.

Omit `stationEntityId` for a hand recipe. Otherwise select an unreserved, visible station within 2 m of its rotated box. Use `toolItemType` for a required tool. The workbench, mill and loom occupy the actor throughout. A kiln or still takes 2 s to load, then processes one paid batch independently. On the [recorded trip](../docs/superpowers/evidence/2026-12-15-w6/trip.md), `cmd_trial0100` loaded the kiln at tick 72,648. The workshop made it ready at 73,248. At 73,417 the creature issued `cmd_trial0114` with the following `action`.

```json
{
  "kind": "craft",
  "recipeId": "recipe.charcoal_twig",
  "stationEntityId": "ent_000005",
  "collectLoadId": "cmd_trial0100"
}
```

The 1 s pickup checks the original load even if another batch uses the same recipe. It credits the entire output and clears the job together. A full pack blocks collection but leaves the pickup visible. A retry of the same command ID returns its existing outcome. A new attempt needs a new ID.

A creature's optional [workshop view](v1/fixtures/valid/WorkshopView/local.json) shows work light, local recipe offers, ready pickups, tools and objects. Each offer lists up to 32 eligible station IDs in distance order with ID tie-breaking. Inspection returns the observed entity, including apparent station state. Exact job times stay out of observations.

The installed island limits sight to 18 m, 32 visible entities, 16 scenery props, 64 nearby blocks, 32 nearest materials and eight visible water bodies. Recipe offers require the carried inputs, any selected tool, enough work light, room for the transfer and an available station where required. The full [recipe reference](../docs/wiki/recipes.md) is for readers. A three-second `place` checks reach (2 m) and sight over the whole rotated box before checking support and occupancy. Use `build_block` for a wall or roof. A world allows 64 placed stations and 4,096 entities.

A water `source` pairs `bodyId` with the exact visible top `cell` of a finite pool in the bounded view. A two-second `gather` draws one litre at up to 2.5 m. Omit `toolItemType` and use only `material.water` and quantity 1 if specifying `itemType` and `maxQuantity`. A direct drink takes two seconds at up to 1.5 m. A marker pins the chosen surface at admission. Sea, spring, unsettled credits and litres reserved for absorption or evaporation cannot supply a draw.

Drinking chooses a water entity, source or carried item. Each `plant` or `water` takes two seconds at up to 1.5 m. Watering chooses an entity or the solid supporting the bed. Planting names the air cell above it. A `water_transferred` event records a draw, direct drink or irrigation in mL. Water budgets count opening and current carried water, draws, consumption and irrigation. Vegetation budgets include mass and nutrients added at sowing.

## Geology and gathering

The [W5 design](../docs/superpowers/specs/2026-12-14-world-5-geology-design.md) adds two optional manifest fields. Hand-built worlds can omit both.

- [`geology`](v1/geology.schema.json) describes the opening volume at build time. Its seed is independent of weather. The first matching region selects layers by surface material and inclusive block Y range. Supply 1–64 regions with 1–16 surfaces and 1–16 layers each. Thickness is measured in whole blocks. A zero minimum lets a buried layer disappear locally. Only an eligible deposit at depth zero can replace the surface cap. Up to 256 inclusive block boxes protect authored cells.
  - Every `GeologyConfig` requires `fixedSurfaces` and `outcropSurfaces`. Each list accepts zero to 64 unique ground material slugs. A fixed top protects its column. Only a matching outcrop surface permits a depth-zero deposit. Bundle validation rejects a fixed material in the outcrop list, any region’s surfaces or any deposit’s hosts.
  - Include up to 32 ordered deposit rules, each with 1–16 host materials. Depth counts blocks below the local surface. Vein count, exposed vein count, depth, layer thickness and vein size are capped at 1,024. The attempt budget is 1–4,096 per vein. The remaining mineral stock lives in the blocks.
- [`resourceSupplies`](v1/world-manifest.schema.json) lists up to 64 non-plant resource types. Each record gives the `itemType`, `durationMillis` (1–60,000 per gather) and `renewable` flag. Only the entity holds quantity, capacity and `regenPerHour`.

[`GatherParams`](v1/action-command.schema.json) requires exactly one of `targetEntityId`, `sceneryId` and `source`. Clear still targets scenery alone. [`ObservedEntity`](v1/observation.schema.json) may include `gatherable` and up to eight `products` with item type and apparent fill. Exact stocks and renewal rates stay outside creature observations. Non-plant resource nodes require a matching supply. Positive hourly rates must be expressible in whole thousandths and belong to renewable supplies. Plant projections cannot regenerate externally. The bundle rejects a renewable supply for any item obtainable by digging ground, including mud from saturated soil. The rule uses the material table and soil profiles even without geology.

At admission, start and completion, `dig` and `build_block` check bounds and reach, then sight before any material or occupancy refusal. An in-range hidden cell returns `unknown_target`. See [ADR 0018](../docs/adr/0018-pre-w6.md#decision).

An entity-only transfer leaves block revisions unchanged. A resource node emits `resource_changed` for a credit or debit. Harvesting a named plant’s primary product changes the entity’s exact quantity even within one fill band. Use the authoritative entity upsert or a fresh snapshot after a gap. Inventory credits report the actual amount taken. A change to a public plant band also uses the plant edit path.

## Vegetation

`BlockWorld.plants` is required on full and partial downloads. Compare entity keys first, then numeric scenery IDs. A public product exposes only `itemType` and `fill`. For species with multiple gather products the command must select an item even if only one is currently visible.

After schema validation, call Go `blocks.ValidatePlantEdits` or TS `validatePlantEdits` for the part number, combined 1–64 owner limit, ordering and disjointness. Check continuity, staged and active counts across all parts before publishing. A vegetation step can span up to 1,024 parts. Use epoch, tick and first sequence to identify the batch. Only the final part advances the summary revision. An action can have its own later edit on that tick. See [publication rules](../docs/adr/0015-vegetation.md#publication).

## Seasons

W2.1 ([ADR 0022](../docs/adr/0022-four-seasons.md)) added these fields in protocol 9.1.0. `ClimateRules` requires `temperature` and `humidity` curves and `winter` rules: a curve is a mean, a seasonal and a daylight coefficient and up to two yearly harmonics, and `winter.enabled: false` makes the other winter values inert. Every `SpeciesProfile` requires `dormancy`, `deciduous`, `bareShadePermille` and `lightIndependent`, with zeros and `false` for "off". `WaterBody.frozen`, `PublicPlant.bare` and `ObservedWater.frozen` are `const: true` flags that are absent when false. `BlockWorld.snow` lists the snowy 4 by 4 column patches (`SnowColumn`, level 1 or 2), and `snow_cover_changed` carries `SnowPatch` levels 0 to 2. The schema subset cannot express unique harmonic cycles, a per-variable range for a curve's mean, patch order or multiples of 4, so the world bundle check and the block codec must enforce those.

The island redesign (W2.2) adds two `LabWaterBudget` flows in protocol 9.2.0. `groundwaterToBodyMl` is baseflow from groundwater into finite pools (soil law 6), an internal transfer beside the external `groundwaterToSeaMl`. `transpirationMl` is water that canopies draw from root zones beyond growth uptake (vegetation law 5). It leaves the world, as `uptakeMl` does.

**Winter rules.** With `winter.enabled` false, as on the installed island and `fieldlab`, every winter rule is inert, and the bundle check refuses any species with a dormancy, `deciduous` or `bareShadePermille` trait, which could never act. With it true, the bundle check also cross-checks the traits: only a perennial has dormancy, its `frostLimitDeciC` lies below its `wakeAtOrAboveDeciC`, only a dormant species is `deciduous`, and only a deciduous one has `bareShadePermille`. It requires `coverDeepMm` ≥ `coverDustingMm`, `iceThawAboveDeciC` ≥ `iceFreezeAtOrBelowDeciC` and a volume origin whose block x and z are multiples of 4. Precipitation in a region at or below `snowAtOrBelowDeciC` falls as snow: a per-bed snowpack on land, a credit to a finite pool, excluded on the sea and springs. Snow melts only above 0 °C, by degree and sunlight. A zone at or below 0 °C is frozen and takes in no water. Finite pools freeze and thaw on the anchor region's air after the set times. `LabWaterBudget` counts `admittedSnowMl`, `excludedSnowMl`, `meltMl` and `snowMl`, and the field identities close with them.

**Snow cover.** Cover is published per 4 × 4 column patch, whose corner x and z are multiples of 4 inside the volume. A patch is level 2 when the mean snow over its top beds reaches `coverDeepMm` and level 1 when it reaches `coverDustingMm`; a frozen pool's ice counts as a top bed. `BlockWorld.snow` lists levels 1 and 2 sorted by z then x, and is absent when empty. The soil step ends with one `snow_cover_changed` per 4,096 changed patches, in the same order, with levels 0 to 2. A dig that removes a covered patch's last support sends that patch at level 0 in its own step. Apply each event's patches to the download's list. The world fingerprint hashes the cover, so each `snow_cover_changed` seq becomes the block summary's revision, as a `blocks_changed` seq does. It moves no chunk revision. A creature's `ObservedBlock.snowCover` is `dusting` or `deep` on the exposed top bed of a covered patch, and `ObservedWater.frozen` marks visible ice.

## Isolated World Lab

The [World Lab walkthrough](../docs/wiki/lab.md) shows how to inspect a traced lineage and paired irrigation trials in 3D.

The `worldlab weather` command checks both finite liquid and combined water balances at every CSV sample, including the final tick. Its JSON summary reports `admittedRainMl`, `excludedRainMl` and residuals in mL and µL. Add `fieldIn` and subtract `fieldOut` in the finite ledger, both in whole litres. The CSV's `inputIn` counts ordinary external inputs.

Read `GET /v1/lab/start` on the loopback lab server. Open the `/v1/lab/fields` WebSocket with the advertised `bundleId`, `caseId` and `arm` as query parameters. The lab contracts are private to isolated experiments.

- `LabStart` names the experiment and its bundle and carries the matching manifest, asset catalogue and initial block export. Validate the protocol and verify the block fingerprints before displaying the run.
- `LabRequest` asks for an absolute target tick and optionally selects a supporting solid by `BlockPos`. The optional `checkpointTick` selects an authenticated checkpoint from the pinned run. The server checks the advance against its current tick.
- `LabFrame` accompanies a snapshot. Match the bundle, epoch, tick and event cursor before using the probe, up to 256 surface tiles and up to 64 plants. The probe's `status` is `ok` with the local sample and regional weather, `unknown` for an unavailable support or `outside` beyond the layout. A dry bed has a known depth of zero. Omitted `soil` means no root zone. Field readings use integer mL, mm, tenths of a degree Celsius, permille and nutrient units.
- `LabReport` identifies the run, ordered laws and inputs, sample sites, checkpoint references, budgets, first violation if any, final hash, throughput and verdict. Keep time series and checkpoint bytes in separate files. Rain intervals cover `[startTick, endTick)`. Volumes are in mL, including conversions from the whole-litre liquid ledger. Positive `fieldInMl` enters finite bodies and `fieldOutMl` leaves them. Spring release is signed. Pending water is already in surface storage. See the [W3 water budget](../docs/superpowers/specs/2026-12-11-world-3-hydrology-design.md#one-water-budget).

For vegetation runs, `LabStart` advertises the run and input digests and checkpoint references. `LabFrame` uses plant owner keys and carries the selected support, cohorts and litter. An absent owner on the selected bed means no stem. The selected plant comes first. `LabTraceSelection` identifies a cohort and a zero-based seed ordinal. Keep the trace separate from world state. Each viewer retains the latest 256 lineage transitions. The recorded `lineage.jsonl` preserves the full trace.

`LabReport.vegetation` records immutable inputs, ordered comparison regions, file digests, authenticated checkpoint index, completion status, event digest and transfer totals. The loopback-only `/v1/lab/vegetation` endpoint serves recorded samples. Each `LabVegetationPage` carries a run digest, zero-based sample cursor and at most 256 ordered samples. The current server emits pages of up to 64 samples. Follow the returned cursor. Omit the next cursor at the end. Derive abundance, richness and biomass shares from the live stages, retaining explicit zero counts. Reject another run, out-of-order samples or a mismatched cursor.

A completed vegetation run with `LabReport.passed` can still fail the ecological comparisons. Use `worldlab verify-vegetation` on the full case directory for that verdict. The [W4 release checker](../scripts/verify-vegetation.sh) binds the original Freeze 2 inputs and repeat histories. Use checkout `1aa7485` for that archive. W4.1 has a different law schedule.

## Compatibility policy

- **Exact version match.** Deploy the runtime, mind and observer together. They reject a mismatched `ProtocolVersion` with `incompatible_version`. The observer checks both the stream handshake and every HTTP or stream snapshot. Reload open viewers after deployment.
- **Pre-release changes.** Edit the closed schemas in place in `contracts/v1` and bump the protocol version for every change to accepted instances. Additions, including required fields for new features, take a minor bump. Removals, renames and tighter constraints take a major bump. See [ADR 0012](../docs/adr/0012-block-world.md#change-policy).

### Recovery

**Start with an empty store after any protocol, bundle, schedule or checkpoint change.** The island redesign (W2.2) uses protocol 9.2.0, block format 3 and checkpoint 19 with 17 sections. [W2.1](../docs/adr/0022-four-seasons.md#versions) used protocol 9.1.0 and checkpoint 18. The fields section codes cell lists as volume-index deltas and bed films as columns, and binds the saved field directory to the restored volume with a digest ([ADR 0021](../docs/adr/0021-post-w6-corrections.md)). Checkpoint 19 adds the field ledger's cumulative baseflow into finite pools (`groundwaterToBodyMl`, after `groundwaterToSeaMl`) and its cumulative transpiration (`transpirationMl`, after `uptakeMl`). Each patch's coastal rate fraction becomes its baseflow fraction, shared by every receiving body. Each plant gains its last interval's transpiration reading and its fractional transpiration carry. Checkpoint 18 adds each region's cumulative snow depth, each patch's applied snow depth and cover level, and each bed's snow with its melt remainder to the fields section, the field water's `ice` list to the liquids section, and each plant's dormant flag and warm time to the plant section. The entity section saves placed item identity and optional station jobs. Rebuild deadlines in tick and station ID order. Validate the accepted targets, tool and timing on each pending action, the sleeping flag, the pack’s capacity and the water accounts. Keep [format 15 saves](../docs/adr/0019-checkpoint-15.md) and format 16, 17 and 18 saves with their original runtime and bundle. Intermediate builds also require fresh stores. There is no migration.

The file store writes `<worldId>/checkpoints/<tick>.ckpt` and refuses old JSON checkpoints before journal recovery. PostgreSQL stores the same bytes in `checkpoints.state` (`bytea`). Restore checks the latest row's `format_version` before decoding. World Lab resume digests bind the exact saved bytes. Compare the state hash and ordered event digest when checking one run across formats.

- Recovery requires the original bundle, intact weather and field records and the exact kernel schedule. Bind the kernel before saving. Record the name, law version, cadence and phase of every system in kernel order, including zero values. An empty schedule matches only an empty kernel.
- Validate a pending gather’s total duration against its owner and item, independent of current stock or growth stage. A vanished owner leaves only the positive duration and maximum to check. Restore a valid stale gather and let the action fail normally without a transfer.
- Save the admitted material on each pending dig and verify the duration against it. Require an ordered `resourceCarries` list with one entry per positive-rate node, empty when none qualify. A full node has zero carry. See [ADR 0017](../docs/adr/0017-geology.md#recovery).
- Recovery requires explicit `seed`, `tick`, `nextEntity` and `eventCursor` values and non-null `entities`, `commands` and `liquids` lists. The simulated time must fit the exact integer range. The stored tick and cursor must agree with the payload. The cursor is the last event sequence whose effects the checkpoint includes. The state hash excludes `schedule`, `protocol` and `eventCursor`. Compare state hashes within the same protocol and bundle.
- The checkpoint stores edited chunks and their revisions, bodies, command records, one action cursor per pending command, and the scenery overlay with cleared props and remaining gathers. Use an explicit empty array (`[]`) for untouched scenery. Each fluid material, in ascending material ID, saves its dirty and waiting cells, scheduled layer scans, body lips, and open split searches. Each search saves the group queues, their visited cells as sorted half-open ranges, and the next group to visit. The per-material ledger saves net spring outflow (`springOut`), cumulative `seaIn`, `seaOut` and `inputIn`, and whole litres transferred into and out of finite bodies (`fieldIn`, `fieldOut`). Only explicit liquid inputs credit `inputIn`. The checkpoint saves active liquid inputs and the next `wb_f` number, which must exceed every saved formed-body number. The field water's entry adds `ice`, absent when empty: per pool, ascending by body, its `coldMs`, `warmMs` and `deferredMs` counts and `frozen` flag. The flag must match the body's `frozen` member. Ice cells are derived and never saved.
- Save the nutrients held at each covered soil bed in bed order ([ADR 0016](../docs/adr/0016-w4-review-corrections.md)). Each record must sit on soil under another solid.
- A checkpoint must include `inputs`, with `[]` for no external sources. Every entry requires `id`, `material`, `mmPerStep` and an `area` with `x0`, `z0`, `x1` and `z1`. Explicit zero rates and coordinates are valid. Missing or null values fail recovery.
- Save each plant's fractional turnover remainder. Keep it across live stages and validate it against the species production rate. The transient supply fraction is recomputed during the next soil pass. The checkpoint retains the weather sample tick and each region's measurements, rolling temperature and humidity, independent RNG state, previous rain rate and fractional rain remainder. The liquid system retains each material's denied body IDs in oldest-denial order for the next eligible water step. The writer remembers shallow cells at startup and rechecks them after a volume gain even when rounded depth is unchanged. A receding pool can yield a shared cell to another claimant. A queued surface already in contact with the same body can settle whole litres of change outside an active routing walk. The state hash covers weather, rain, the ordered liquid work and ledger alongside the block, scenery and action state.
- The private checkpoint and state hash include sparse root zones, shallow groundwater, plant demand and condition, fractional carries, rain credits, surface films, pending requests, routing work, fairness cursors and cumulative balances. Save the plant population, seed and litter cohorts, random stream, high-water mark for new owners and outstanding stock transfers. Restore rebuilds the derived terrain, population and exposure indices. See the [water budget](../docs/superpowers/specs/2026-12-11-world-3-hydrology-design.md#one-water-budget) for the combined and finite identities.

## Change process

1. Open a change that edits `contracts/v1/*.schema.json` together with valid and invalid fixtures that exercise the change.
2. Run `make gen`, then `make test`. Commit the generated output in the same change.
3. The foundation/architecture owner reviews. The 3D lead also reviews any change to spatial, asset or stream contracts.
4. Record the decision in an ADR when the change affects semantics: units, lifecycle, ordering, security or budget.

Who may edit `contracts/` is set in `AGENTS.md`. The block world plans edit it in place under [ADR 0012](../docs/adr/0012-block-world.md).

The 2.0.0 asset catalog measures footprints in blocks. Action cells and construction anchors carry three block coordinates, including the base layer. The world manifest supplies the block origin and size, fine voxel size and inclusive placement box. See [ADR 0012](../docs/adr/0012-block-world.md#grid).
