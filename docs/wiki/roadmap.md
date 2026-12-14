# Project roadmap

**Genesis milestone.** One creature can pursue a goal across several days, resume after an interruption, and leave a history a visitor can understand.

## Where things stand

**W4 vegetation is on `main`. The ecological release gate remains open. W5 is on hold.** Plants germinate, grow, seed, die and decay without help. The island keeps a mix of species. In the test basins, trees survive, but they rarely take over a cleared gap in time, and the basins flood. The [nutrient, transport and water studies](#plans-and-evidence) record what was tried.

| Phase | What you can verify |
| --- | --- |
| W0 · Water | [Replay the lake breach](/simulation) one event at a time. |
| W1 · Persistence | [Follow a tick](/architecture) through the kernel, checkpoint and recovery. |
| W2 · Weather | The island has a 60-day year and four regional weather histories. |
| W3 · Hydrology | [Compare the same plant](/lab) with a dry bank and a working channel. |
| W3.1 · Complete worlds | Every world has climate, soil and vegetation. |
| W4 · Vegetation | Competing roots share limited water and nutrients. A seed can establish on a vacant support and later shade a neighbor. |
| W4.1 · Nutrient reserves | Free reserves buffer a shortage. Litter returns nutrients through local decay. |

## What comes next

| Area | Current evidence | Next proof |
| --- | --- | --- |
| Island | Movement, digging, gathering, crafting, building and flowing water landed. Clouds change daylight. Rain soaks into soils, runs downhill and can form pools. | Complete the W4 release gate before W5 geology and W6 crafting depth. |
| Persistence | PostgreSQL and the development file store save events, command records and due checkpoints together. | A recoverable seven-day run on the M2. |
| World Lab | The [private 3D viewer](/lab) supports probes, pause, step, acceleration and replay, with population charts for recorded runs. | Extend W7 to other field charts and arbitrary experiment forks. |
| Creature and cognition | A creature can see local cues. The standalone Mind can propose actions. Live actions are scripted. | A self-chosen goal survives restart and guides another action. |
| Observer and visitors | The island and creature render from the stream. [Inspect the assets](/models). | Reconstruct what happened since a visit and inspect the creature’s intentions and journal. |
| Sensors and operations | Telemetry contracts and interfaces exist. | Demonstrate sensor input and stale fallback. |

## Plans and evidence

<!--@include: ./.generated/references.md-->
