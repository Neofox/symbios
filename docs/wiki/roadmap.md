# Project roadmap

**Genesis milestone.** One creature can pursue a goal across several days, resume after an interruption, and leave a history a visitor can understand.

## Active checkouts

<!--@include: ./.generated/branches.md-->

## Where things stand

Status reviewed on **11 December 2026** against merged W1 and the tested W2 weather branch (protocol 4.1.0). Catalog pages are rebuilt from the checkout.

| Area | Current evidence | Next proof |
| --- | --- | --- |
| Island | Movement, digging, gathering, crafting, building and flowing water landed. Regional clouds change daylight and rain adds water to finite bodies. [Replay the lake breach](/simulation). | W3 soil and runoff, W4 vegetation, W5 geology and W6 crafting depth. |
| Persistence | W1 landed: one durable commit per tick to PostgreSQL or a dev file store, checkpoints every 10 ticks, and restart that restores the latest checkpoint and replays the tail to the same state hash, mid-breach included. | A recoverable seven-day run on the M2, with the host's PostgreSQL set to `wal_sync_method=fsync_writethrough`. |
| World Lab | The headless weather runner reproduced two 60-day years twice. All 69,124 regional samples and the final state hash matched. | W7 interactive pause and step, field overlays, and experiment forks. |
| Creature and cognition | Protocol 4.0.0 exposes a resource’s type and fill band and a plant’s growth stage. Solid walls still do not block creature sight. Standalone provider and rule fallback exist. Live actions are scripted. Mind implementation waits for world gates. | A self-chosen goal survives restart and guides another action. |
| Learning and discovery | Cognitive design describes beliefs, learned skills and experiments. | A learned skill improves outcomes on unfamiliar cases. |
| Observer and visitors | The island and creature render from the stream. The observer samples the southeast spawn quadrant. Each creature sees weather in its own quadrant. [Inspect the assets](/models). | Reconstruct what happened since a visit and inspect the creature’s intentions and journal. |
| Sensors and operations | Telemetry contracts and interfaces exist. | Demonstrate sensor input and stale fallback, then a recoverable seven-day Genesis run. |

## Longer horizon

The cognitive design explores original creations and voluntary visitor exchanges, discovery, invention, teaching between creatures, shared culture and optional external capabilities. The order beyond Genesis is provisional.

## Plans and evidence

<!--@include: ./.generated/references.md-->
