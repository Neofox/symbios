# Project roadmap

**Genesis milestone.** One creature can pursue a goal across several days, resume after an interruption, and leave a history a visitor can understand.

## Active checkouts

<!--@include: ./.generated/branches.md-->

## Where things stand

Updated **12 December 2026** for W3.1. Protocol 5.0.0 requires regional climate and soil in every world. Start with empty storage and keep older saves with their original runtime and bundle. Catalog pages are rebuilt from the checkout.

| Area | Current evidence | Next proof |
| --- | --- | --- |
| Island | Movement, digging, gathering, crafting, building and flowing water landed. Clouds change daylight. Rain soaks into soils, runs downhill and can form pools. Digging a channel can improve a crop’s condition. [Replay the lake breach](/simulation). | W4 vegetation, W5 geology and W6 crafting depth. |
| Persistence | W1 landed: one durable commit per tick to PostgreSQL or a dev file store, checkpoints every 10 ticks, and restart that restores the latest checkpoint and replays the tail to the same state hash, mid-breach included. | A recoverable seven-day run on the M2, with the host's PostgreSQL set to `wal_sync_method=fsync_writethrough`. |
| World Lab | W2 reproduced 69,124 regional samples and its final hash across two runs. W3.1 matched W3 in ten controlled trials and two simulated years in the basins. The private viewer can pause, step and inspect the ground. | W7 charts and experiment forks. |
| Creature and cognition | A creature can see resource type and fill bands, growth stage and local ground and plant condition bands. Standalone provider and rule fallback exist. Live actions are scripted. Mind implementation waits for world gates. | A self-chosen goal survives restart and guides another action. |
| Learning and discovery | Cognitive design describes beliefs, learned skills and experiments. | A learned skill improves outcomes on unfamiliar cases. |
| Observer and visitors | The island and creature render from the stream. The observer samples the southeast spawn quadrant. Each creature sees weather in its own quadrant. [Inspect the assets](/models). | Reconstruct what happened since a visit and inspect the creature’s intentions and journal. |
| Sensors and operations | Telemetry contracts and interfaces exist. | Demonstrate sensor input and stale fallback, then a recoverable seven-day Genesis run. |

## Longer horizon

The cognitive design explores original creations and voluntary visitor exchanges, discovery, invention, teaching between creatures, shared culture and optional external capabilities. The order beyond Genesis is provisional.

## Plans and evidence

<!--@include: ./.generated/references.md-->
