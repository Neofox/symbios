# Architecture decision records

| ADR | Decision | Status |
| - | - | - |
| [0001](0001-topology-and-language-split.md) | Three processes: the Go runtime is the sole authority, the mind connects to it, the browser observes | Accepted (Wave 0A) · mind revised by 0028 |
| [0002](0002-contracts-and-codegen.md) | JSON Schema subset + in-repo generator for Go/TS bindings and typed fixtures | Accepted (Wave 0A) |
| [0003](0003-coordinates-units-time-ids.md) | Coordinate system, units, prefixed IDs, island grid, GLB pivot and footprint rotation | Accepted at the v1.0.0 freeze; partly superseded by 0012 (cell size and terrain parts) |
| [0004](0004-action-lifecycle-and-determinism.md) | Command lifecycle, idempotency, fixed step, seeded PCG, same-binary determinism | Accepted (Wave 0A) |
| [0005](0005-durable-events-vs-transient-deltas.md) | `epoch` / `revision` / `seq`: transient deltas vs durable events, commit ordering, resync | Accepted · [stream server implemented](../../internal/api/stream.go) |
| [0006](0006-cognition-boundary-openai-adapter.md) | When the mind asks a language model, what an answer is worth, and the one file that calls OpenAI | Accepted (Wave 0A) · rewritten with 0028 |
| [0007](0007-credit-aware-usage-ledger.md) | The ledger of what thoughts cost, kept by the mind; the month's limit is the provider's | Accepted (Wave 0A) · revised with 0028 |
| [0008](0008-persistence-and-migrations.md) | Postgres via pgx, embedded SQL migrations, single-writer advisory lock | Accepted · W1 retained hand-written pgx |
| [0009](0009-security-baseline.md) | Loopback default, bearer tokens, contract validation at every boundary, no secrets in repo | Accepted (Wave 0A) |
| [0010](0010-toolchain-and-versions.md) | mise-pinned Go/Node/pnpm, TS 7, json/v2, package versions | Accepted (Wave 0A) |
| [0011](0011-shared-island-terrain.md) | Island input for navigation, collision footprints, contact height, placement and restore | Partly superseded by 0012 |
| [0012](0012-block-world.md) | Block world: 0.5 m block volume, run encoding, fingerprints, integer water units, in-place contract changes | Accepted 2026-12-08 |
| [0013](0013-regional-weather-contract.md) | Regional climate, weather quantities and validation-only scalar conditions | Accepted for W2, optional climate superseded by 0014 |
| [0014](0014-complete-worlds.md) | Required climate and soil, field accounting for rain and recovery under protocol 5.0.0 | Accepted for W3.1 |
| [0015](0015-vegetation.md) | Vegetation density, ownership, publication, schedule and block format 2 | Accepted for W4, schedule amended 2026-12-14, format 2 superseded by 0022 |
| [0016](0016-w4-review-corrections.md) | Post-W4 review corrections: soil law 4, liquid law 8, checkpoint format 13 | Accepted 2026-12-14 |
| [0017](0017-geology.md) | W5 geology, resource renewal, action order and checkpoint 14 | W5 decision 2026-12-14 |
| [0018](0018-pre-w6.md) | Build sight, gather recovery and the pre-W6 island under protocol 8.0.0 and actions law 5 | Accepted 2026-12-15 |
| [0019](0019-checkpoint-15.md) | Compact binary checkpoints, file naming and recovery under format 15 | Accepted 2026-12-15 |
| [0020](0020-workshop.md) | W6 workshop schedule, station batches and checkpoint 16 | W6 decision 2026-12-16 |
| [0021](0021-post-w6-corrections.md) | Post-W6 corrections: actions law 7, vegetation law 3 and checkpoint 17 | Accepted 2026-12-16 |
| [0022](0022-four-seasons.md) | Four seasons: climate law 2, snow, frozen ground, ice, dormancy, block format 3 and checkpoint 18 | Accepted 2026-12-17; finite-water check amended 2026-12-19 by 0023 |
| [0023](0023-island-redesign.md) | Island redesign: the four-season island, baseflow (soil 6), transpiration (vegetation 5), land sheets (liquids 10), the island gate and checkpoint 19 | Accepted 2026-12-19 |
| [0024](0024-world-lab.md) | World Lab recordings, deterministic forks and private comparisons | Accepted 2026-12-21 |
| [0025](0025-buildings-ladders-pick-up.md) | A home of blocks: stamped templates, ladders, `pick_up`, no cutaway; protocol 9.4.0, actions law 9 and navigation v3 | Accepted 2026-12-23 |
| [0026](0026-light-and-sky.md) | Clouds from the world's weather as a pure function of time, and lamps with a fixed light budget that never shine through walls | Accepted 2026-12-23 |
| [0027](0027-animals.md) | Sheep and rabbits that live by the sun, change nothing but themselves and give wool; protocol 9.5.0, animals law 1, actions law 10 and checkpoint 20 | Accepted 2026-12-23 |
| [0028](0028-a-mind-outside-the-world.md) | The creature's mind is a program of its own that calls the world; a body dozes without it; protocol 9.6.0, minds law 1 and checkpoint 21 | Accepted 2026-12-23 |
| [0029](0029-works-and-letters.md) | Words, pictures, carvings and tunes as data on objects, height by blocks under its feet, and a letter box between the creature and its visitors; protocol 9.7.0, actions law 12 and checkpoint 22 | Built 2026-12-23 |
| [0030](0030-fishing-warmth-and-quiet-time.md) | Fishing in any water, warmth that walls, a bed and a campfire give, and times without a thought; protocol 9.8.0 and actions law 13 | Built 2026-12-23 |
| [0031](0031-the-creatures-own-computer.md) | A desk in the cottage, a virtual computer behind it that is connected to nothing, and a gatekeeper in between; protocol 9.9.0 | Built 2026-12-24 (the repository waits for its key) |
| [0032](0032-needs-and-one-weather.md) | Food, water and energy that fall and are filled, health gone, and one weather for the whole island; protocol 10.0.0, weather law 3, needs law 1 and actions law 14 | Built 2026-12-24 |
| [0033](0033-holes-in-the-ice.md) | Closed ice keeps one from the water, something hard breaks a hole, and a body feels whether rain reaches it; protocol 10.1.0 and actions law 15 | Built 2026-12-24 |
| [0034](0034-chests-finds-books-and-the-sky.md) | A chest, things that wash ashore, books, six colours, 50 recipes and what the sky shows; protocol 10.2.0, checkpoint 23 and actions law 16 | Built 2026-12-24 |
| [0035](0035-a-dog-and-a-stove.md) | A stray dog that can be won over, and a stove for a warm room; protocol 10.3.0, animals law 2 and actions law 17 | Built 2026-12-24 |
| [0036](0036-things-that-want-looking-after.md) | Tools wear out, food goes off, a lighthouse to build up again, maps, hens and eggs; protocol 10.4.0, animals law 3, needs law 2, finds law 2 and actions law 18 | Built 2026-12-24 |
| [0037](0037-a-boat-that-trades.md) | A little boat that wants things and gives rare ones for them; protocol 10.5.0, finds law 3 and actions law 19 | Built 2026-12-25 |

New ADRs: copy the structure of an existing one (Context, Decision, Consequences, Alternatives, Open). Number sequentially. Never rewrite an accepted decision; supersede it with a new ADR. Resolving one of an ADR's open items is the exception: append a dated `Decided` section to that ADR.
