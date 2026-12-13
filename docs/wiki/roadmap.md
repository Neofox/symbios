# Project roadmap

**Genesis milestone.** One creature can pursue a goal across several days, resume after an interruption, and leave a history a visitor can understand.

## Where things stand

**W4 vegetation is on `main`. The ecological release gate remains open.** In Freeze 2, **133 of 136 runs passed**. All 130 controls and three island runs met the criteria. Only shrub sustained enough established offspring in the three basin runs. The [first basin run and its repeat](/lab#when-seeds-cannot-take-root) also missed the transition from pioneers to trees. The held climate passed that local test.

The [25 follow-up comparisons](/lab#can-either-group-stay-ahead) varied the starting stand across five known climates. Eight passed. No stand passed all five climates. The [repository review and benchmarks](#plans-and-evidence) identify which failures overlap and where to investigate next.

**W4.1 fixes nutrient stress and growth. W5 is on hold.** The [twenty-year comparison](/lab#what-survives-twenty-years) found trees in all five basins and living oaks in both ten-year groves. All 130 controls passed. All five basins sustained enough established offspring, but only one passed the three-year clearing test. Nutrients continued to move away from high ground. The island matched the first 15 days of the earlier study under liquid law 4. The [study and data](#plans-and-evidence) document the remaining questions.

The [drainage investigation](/lab#where-do-the-nutrients-go) corrected water spread and settlement. Under liquid law 5, trees still missed the clearing test in four of five original basins. One also fell short of the established offspring requirement. Lowering the outlet helped trees grow below the ridge. The comparison plots remain separate from the release cases.

On [Genesis Island](/lab#where-did-the-glade-water-go), the raised mushroom glade opens onto the eastern shelf. Mean daily flooding fell 9.1% in a ten-year comparison under liquid law 5. The terrain changes the island bundle. Use a fresh store and keep earlier saves with their matching export.

The [water balance study](/lab#why-do-the-flats-stay-wet) found that a full pit could divert runoff from a lower outlet. Liquid law 6 corrects that choice. The first 15 days on the island had less flooding. Small coastal plots still flooded during the wet season. The [shallow pool experiments](/lab#will-another-outlet-drain-a-shallow-pool) show when a channel moves flooding downhill.

In the [first validation](/lab#can-trees-return-too-quickly), trees had dominated too early on the island. Both Freeze 2 island histories finished with seven living species. The first run on each landscape matched its repeat across 193 files, excluding report throughput. [Follow a carrot and its offspring](/lab#follow-a-carrot-lineage) to inspect a recorded trial.

| Phase | What you can verify |
| --- | --- |
| W0 · Water | [Replay the lake breach](/simulation) one event at a time. |
| W1 · Persistence | [Follow a tick](/architecture) through the kernel, checkpoint and recovery. |
| W2 · Weather | The island has a 60-day year and four regional weather histories. |
| W3 · Hydrology | [Compare the same plant](/lab) with a dry bank and a working channel. |
| W3.1 · Complete worlds | All 96 CSVs and 24 event digests matched W3. Water and nutrients balanced in 28,517 samples. |
| W4 · Vegetation | Competing roots share limited water and nutrients. A seed can establish on a vacant support and later shade a neighbor. |
| W4.1 · Nutrient reserves | Free reserves buffer a shortage. Litter returns nutrients through local decay. |
| Drainage correction | Liquid law 7 shares capacity across falls and dry outlets, including after pools merge. Start with an empty store. |

The W3.1 checks covered ten controlled cases, two full simulated years in the alternate basins and a 60,000-tick sample of Genesis Island. The original W3 release also ran two years on the island.

## What comes next

As of **13 December 2026**, protocol 6.0.0 requires climate, soil and a vegetation definition in every world. A barren opening uses empty lists. Start with empty storage and keep older saves with their original runtime and bundle. Catalog pages are rebuilt from the checkout.

| Area | Current evidence | Next proof |
| --- | --- | --- |
| Island | Movement, digging, gathering, crafting, building and flowing water landed. Clouds change daylight. Rain soaks into soils, runs downhill and can form pools. Digging a channel can improve a crop’s condition. [Replay the lake breach](/simulation). | Complete the W4 release gate before W5 geology and W6 crafting depth. |
| Persistence | PostgreSQL and the development file store save events, command records and due checkpoints together. The default interval is 10 ticks. [Recovery](/architecture#what-survives-a-restart) reproduces the state hash even mid-breach. | A recoverable seven-day run on the M2, with the host's PostgreSQL set to `wal_sync_method=fsync_writethrough`. |
| World Lab | The [private 3D viewer](/lab) supports probes, pause, step, acceleration and replay. Recorded vegetation runs add lineage and charts of mass, abundance, richness and biomass share. | Extend W7 to other field charts and arbitrary experiment forks. |
| Creature and cognition | A creature can see resource type and fill bands, growth stage and local ground and plant condition bands. The standalone Mind can propose actions. Live actions are scripted. Scheduling decisions in the runtime is still planned. | A self-chosen goal survives restart and guides another action. |
| Learning and discovery | Cognitive design describes beliefs, learned skills and experiments. | A learned skill improves outcomes on unfamiliar cases. |
| Observer and visitors | The island and creature render from the stream. The observer samples the southeast spawn quadrant. Each creature sees weather in its own quadrant. [Inspect the assets](/models). | Reconstruct what happened since a visit and inspect the creature’s intentions and journal. |
| Sensors and operations | Telemetry contracts and interfaces exist. | Demonstrate sensor input and stale fallback, then a recoverable seven-day Genesis run. |

## Longer horizon

The cognitive design explores original creations and voluntary visitor exchanges, discovery, invention, teaching between creatures, shared culture and optional external capabilities. The order beyond Genesis is provisional.

## Plans and evidence

<!--@include: ./.generated/references.md-->

## Local checkout activity

::: details Show branches and their latest commits
<!--@include: ./.generated/branches.md-->
:::
