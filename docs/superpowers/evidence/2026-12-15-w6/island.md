# W6 starting conditions · 15 December 2026

**Pre-W2.2 record.** This survey describes the island before the [redesign](../../../adr/0023-island-redesign.md). The redesigned island keeps the same cast of places in new shapes. Its sources are the ones the re-scouted [trip](trip.md) uses, and its opening harvest is the re-recorded [crop walk](../2026-12-15-pre-w6/walk.md). The counts, places and ticks below are not re-measured.

**The opening harvest and the sap harvest occur at different times.** On seed 20261207 the [south trail](../2026-12-15-pre-w6/walk.md) supplied six ingredients by tick 2,031. The wild founders finished fruiting by tick 864,000. The old oak still had zero sap on day 13 of the [unattended study](../2026-12-15-pre-w6/persistence.md) and held two units on day 14. A creature can gather seeds early, work on its garden and revisit the oak. The combined trip remains unproved.

These are planning inputs for the [fourteen chains](../../plans/2026-12-10-world-first.md#4-combination-and-crafting-chains). The installed island at `83c534a` has opening block fingerprint `c69d8b939535e816`. Static counts include buried or obstructed stock. A successful W6 trip needs real commands, sight, travel, time, inventory space and recorded transfers.

## What is already on the island

| Chains | Evidence at opening | Consequence for a trip |
| --- | --- | --- |
| 1, 5, 6, 14 | Zero log blocks in terrain. Eight driftwood props yield one log each on clear. Some living trees also pay logs. | A script looking for a log to dig will miss the first planks. Preserve the old oak for sap. |
| 2–6 | Two quarries with 12 stone each, two clay mounds with eight clay each and three ore veins with six unsorted ore each. The volume includes 292 clay, 394,723 sand, 594 iron ore and 666 coal cells. | Count props separately from cells. Sort the existing ore. A kiln that needs fired brick to build would strand the first batch once hand firing is removed. |
| 7–10, 14 | The archived opening has 216 mature shrubs holding five reeds apiece. [Harvest](../../../../internal/world/harvest.go) reserves two for clear. | Gather at most three before clearing for two more. For thatch, the roof rope, bag rope and daub alone, using all reed rope costs 8 + 3 + 3 + 1 = 15 reeds. A mill requiring rope would add another three. Flax rope can substitute. |
| 8, 10 | 48 tilled supports at x 258–265, y 16–17, z 272–277. The garden already has a carrot. The finite pond starts at 6,750 L. | Survey (258,17,272) and (260,17,272) for two clear 2 × 2 footprints. Verify irrigation on each. A clear of wild wheat or flax can hide a failed sow, so trace each planted seed to the exact harvested recruit. |
| 11 | The initial 16-slot pack contains three berries and two carrot seeds. The named bush starts with seven berries. | The opening fruit can make one juice. Gathering more proves the supply path and lets the creature demonstrate eating too. |
| 12, 13 | The named oak starts with 20 twigs. A mushroom and an herb each yielded three units on the earlier walk. | Check the individual product. The oak's visible primary resource counts twigs even when sap is ready. |
| 14 | [Dig yield](../../../../internal/world/soiledit.go) requires an eligible exposed bed at exactly full water capacity. The [ground condition](../../../../internal/world/observe.go) calls a bed saturated from 95%. | A wet face or a saturated label cannot prove a mud harvest. Record the timed dig and its inventory delta. |

The opening map also contains 136 salt and 51 sulfur cells. Count every obtainable output in the downstream use audit, including bark, resin, saplings, food and seeds. Exclude dispersal-only seed entries from inventory sources. Test the bag against both the stack limit of 32 and the [saved capacity](../../../../internal/world/inventory.go).

## Timing evidence and limits

Each island day is 432,000 ticks. The following readings come from the plant record for `ent_000011` in the original format 14 forest archive, without a creature. Each digest covers the archived gzip file.

| Day | Tick | Stage | Sap | SHA-256 |
| ---: | ---: | --- | ---: | --- |
| 0 | 0 | mature | 0 | `401f8434a04cf979ca443394f9c1a06c5ff09f6fda6fad38379c7c89928efa0d` |
| 13 | 5,616,000 | mature | 0 | `098c41cdcfa1bcb5313e7de364bba7ca83541fa178e510ba60b01feb07b40c9f` |
| 14 | 6,048,000 | fruiting | 2 | `df98dfc59f65c52180b09761515e65ac9f16750586bdf5f14e42161426564bef` |

To reproduce the historical readings, use the [planted study](../2026-12-15-pre-w6/persistence.md#paired-study) at `5308ca8`, Lab bundle `5b4dc473ac7cf823bd88209102df49f423d9c569c6f2b8be1fded468ff6e3095`. In each `single/checkpoint-%012d.gz` for the ticks above, inspect the decoded State's plant records and sum only `material.sap` in that owner's products. Compare the decoded values if compression changes. Keep historical artifacts outside current runtime stores.

At this seed, established wild stands and soil seed banks of all four south trail crops disappeared by day 74. An opening harvest, a garden harvest and long-term succession answer different questions. W4 acceptance remains open.

## Rechecking the baseline

Count installed cells by summing the little-endian material/count pairs in each chunk of the [export](../../../../assets/runtime/world/island.blocks.json.gz) using the [codec](../../../../internal/blocks/codec.go). Resolve each prop through the [island manifest](../../../../worlds/island/manifest.json). Opening inventory is in [entities](../../../../worlds/island/entities.json).

The following targeted checks passed on `83c534a` with Go 1.27.4. They exercise the existing crop trip, crafting, inventory, a dig sight boundary and water observation.

```sh
GOPROXY=off rtk proxy go test -count=1 -run '^Test(Crop(IngredientWalk|Audit)|Craft.*|CheckpointRestoresInFlightCraft|InventoryIsCanonical|TransferIsAllOrNothing|W5Dig|ObserveWaterOnTheIsland)$' ./cmd/worldlab ./internal/world
```

For iteration use short command trips and replay a compatible checkpoint near the failure. The [one-day forest replay](../../../reviews/2026-12-15-lab-speed.md#replay-one-day) only checks a matching forest recording. After a bundle, schedule or checkpoint change, record new inputs and verify the full W6 route from spawn.

The existing two-day format 15 recording also passed the following day-two replay on the planning checkout. `$RECORDING` denotes the absolute path of the main checkout's `.data/forest-speed/two-days` directory.

```sh
GOPROXY=off GOMAXPROCS=1 rtk proxy bash scripts/replay-forest-day.sh "$RECORDING" 2
```

The measured window took 8.53 seconds for 432,000 steps, with 380,566 plant visits and 502,856 event bytes. The whole Go test took 11.07 seconds. The closing cursor was 1,767 and the state hash was `f61acec7c66a9195da5c6cfd647ae9758f18fc47275152ac96c1412f37563ccd`. This is a single baseline for an early forest day. A workshop trip will have a different workload.
