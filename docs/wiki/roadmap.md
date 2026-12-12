# Project roadmap

**Genesis milestone.** One creature can pursue a goal across several days, resume after an interruption, and leave a history a visitor can understand.

## Where things stand

**W4 vegetation remains open.** [Follow a carrot and its offspring](/lab#follow-a-carrot-lineage) from a recorded experiment. The second validation passed all 130 controlled trials and all three island runs. Each landscape must also sustain at least two species with established offspring through years two and three. Only shrub met that standard in the three new basin runs.

The [follow-up basin comparisons](/lab#can-either-group-stay-ahead) kept the same strict criteria. Eight of 25 runs passed. No starting stand passed all five climates.

The [first validation](/lab#can-trees-return-too-quickly) failed on the island. In the second validation both island histories finished with seven living species. The repeated runs matched across 193 files on each landscape. [The basin openings](/lab#when-seeds-cannot-take-root) show how flooding and nearby plants can block local recovery.

| Phase | What you can verify |
| --- | --- |
| W0 · Water | [Replay the lake breach](/simulation) one event at a time. |
| W1 · Persistence | [Follow a tick](/architecture) through the kernel, checkpoint and recovery. |
| W2 · Weather | The island has a 60-day year and four regional weather histories. |
| W3 · Hydrology | [Compare the same plant](/lab) with a dry bank and a working channel. |
| W3.1 · Complete worlds | All 96 CSVs and 24 event digests matched W3. Water and nutrients balanced in 28,517 samples. |
| W4 · Vegetation | Competing roots share limited water and nutrients. A seed can establish on a vacant support and later shade a neighbor. |

The W3.1 checks covered ten controlled cases, two full simulated years in the alternate basins and a 60,000-tick sample of Genesis Island. The original W3 release also ran two years on the island.

## What comes next

As of **13 December 2026**, protocol 6.0.0 requires climate, soil and a vegetation definition in every world. A barren opening uses empty lists. Start with empty storage and keep older saves with their original runtime and bundle. Catalog pages are rebuilt from the checkout.

| Area | Current evidence | Next proof |
| --- | --- | --- |
| Island | Movement, digging, gathering, crafting, building and flowing water landed. Clouds change daylight. Rain soaks into soils, runs downhill and can form pools. Digging a channel can improve a crop’s condition. [Replay the lake breach](/simulation). | Complete the W4 release gate before W5 geology and W6 crafting depth. |
| Persistence | W1 landed: one durable commit per tick to PostgreSQL or a dev file store, checkpoints every 10 ticks, and restart that restores the latest checkpoint and replays the tail to the same state hash, mid-breach included. | A recoverable seven-day run on the M2, with the host's PostgreSQL set to `wal_sync_method=fsync_writethrough`. |
| World Lab | The [private 3D viewer](/lab) supports probes, pause, step, acceleration and replay. Recorded vegetation runs add lineage and charts of mass, abundance, richness and biomass share. | Extend W7 to other field charts and arbitrary experiment forks. |
| Creature and cognition | A creature can see resource type and fill bands, growth stage and local ground and plant condition bands. Standalone provider and rule fallback exist. Live actions are scripted. Mind implementation waits for world gates. | A self-chosen goal survives restart and guides another action. |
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
