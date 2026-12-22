# Six ingredients in one walk

**Re-recorded on the island of block world plan 6, 22 December 2026.** The
walk of 19 December still holds: the same commands, owners, ticks and events.
Only the bundle, the opening fingerprint and the final state changed. A second
recording that day, after the creature's asset gained new clips, changed the
bundle and the final state again and nothing else. At tick
**2,831** the island creature held all six ingredients. The walk started
at spawn (0.5, 6.5, 2.5) with three berries and two carrot seeds. Both
stacks remained intact. This checks the opening harvest on seed
20261207. The [first walk](#pre-w22-record--15-december-2026), on the
island before the [redesign](../../../adr/0023-island-redesign.md), is
kept below.

A movement-only survey selected four plants north of home from the
creature's visible products. A fresh island then ran the
[ten frozen commands](walk.jsonl). The walk stops at exact standing spots.
Each harvest required another sighting of the same owner one tick before
submission. The flax and wheat plants survived seed gathering and
supplied a second product when cleared.

| Owner | Survey tick | Sighting → completion | Action | Final inventory gain | Mass / nutrients harvested |
| --- | ---: | ---: | --- | --- | ---: |
| `scn_001254` | 600 | 600 → 621 | Gather | 3 `material.herb` | 6 / 3 |
| `scn_001300` | 1,500 | 1,500 → 1,521 | Gather | 3 `material.mushroom` | 6 / 3 |
| `scn_001258` | 2,100 | 2,100 → 2,121 | Gather | 4 `seed.flax` | 8 / 4 |
| `scn_001258` | 2,100 | 2,200 → 2,231 | Clear | 3 `material.flax_fibre` | 6 / 3 |
| `scn_001257` | 2,700 | 2,700 → 2,721 | Gather | 4 `seed.wheat` | 8 / 4 |
| `scn_001257` | 2,700 | 2,800 → 2,831 | Clear | 3 `material.wheat` | 6 / 3 |

Each inventory credit matched one crop debit and one public edit for its
owner. The [audit](../../../../cmd/worldlab/crops.go) measured each
plant's loss in mass and nutrients, subtracting the increase in litter on
its support. Each clear left 36 mass and 12 nutrients in litter.

## Reproduce

Run from the repository root with the pinned tools.

```sh
go test ./cmd/worldlab -run '^TestCrop(IngredientWalk|Audit)$' -count=1
mkdir -p .data/pre-w6
go run ./cmd/worldlab geology -case crops -seed 20261207 2> .data/pre-w6/walk.log
grep '^{' .data/pre-w6/walk.log | cmp - docs/superpowers/evidence/2026-12-15-pre-w6/walk.jsonl
```

On 22 December the command lines of one run matched
[walk.jsonl](walk.jsonl) byte for byte, with protocol 9.4.0, actions law 9
and checkpoint 19. On 23 December it did again with protocol 9.5.0, actions
law 10 and checkpoint 20. Restoring during the first gather at tick 610 (cursor
6) reproduced the remaining events and the final state at tick 2,900
(cursor 43). Look for `resume=true checkpoint=610 cursor=6` and
`verified end=2900 cursor=43`.
[TestCropIngredientWalk](../../../../cmd/worldlab/crops_test.go) also
replays the decoded commands from tick zero and matches all events,
inventory and state.

| Record | Value |
| --- | --- |
| Bundle | `f5f28c152c2afaddd7429c9926c3d971850a64e208dba4e7d4135547ec16ac52` |
| Opening block fingerprint | `0a934a588af3a329` |
| Command log SHA-256 | `c4964effe50d4402294fa5b037c00f0e11f7441fc829ef8be62cc29753d389ff` |
| All events | `e21f30846b878278799ee3b1555dbce43a324acd5fab40ecde1ef7028c8c219d` |
| Events after checkpoint | `dc4d82ef4a1f0df77ce2a741afa0d5f17b4cab0b27146c5a3668714b3a8986be` |
| Final state | `de19ed22fb70e4cb89f465df159d9d4e4e722de9df3ee47436c0bb56a241dd74` |

## Pre-W2.2 record · 15 December 2026

This is the first walk, on the pre-W6 island of
[ADR 0018](../../../adr/0018-pre-w6.md). Its owners, ticks and hashes do
not hold on the current island, and its `walk.jsonl` was replaced. Reproduce
it from commit `bfc2694`.

At tick **2,031** the island creature held all six ingredients. The first season lasts 6,480,000 ticks. The walk started at spawn (0.5, 1, 2.5) with three berries and two carrot seeds. Both stacks remained intact. This checks the opening harvest on seed 20261207.

A movement-only survey selected [four plants along the south trail](viewer.md) from the creature’s visible products. A fresh island then ran the [ten frozen commands](walk.jsonl). Each harvest required another sighting of the same owner one tick before submission. The flax and wheat plants survived seed gathering and supplied a second product when cleared.

| Owner | Survey tick | Sighting → completion | Action | Final inventory gain | Mass / nutrients harvested |
| --- | ---: | ---: | --- | --- | ---: |
| `scn_001477` | 600 | 600 → 621 | Gather | 3 `material.mushroom` | 6 / 3 |
| `scn_001470` | 1,000 | 1,000 → 1,021 | Gather | 3 `material.herb` | 6 / 3 |
| `scn_001451` | 1,400 | 1,400 → 1,421 | Gather | 4 `seed.flax` | 8 / 4 |
| `scn_001451` | 1,400 | 1,500 → 1,531 | Clear | 3 `material.flax_fibre` | 6 / 3 |
| `scn_001462` | 1,900 | 1,900 → 1,921 | Gather | 4 `seed.wheat` | 8 / 4 |
| `scn_001462` | 1,900 | 2,000 → 2,031 | Clear | 3 `material.wheat` | 6 / 3 |

Each inventory credit matched one crop debit and one public edit for its owner. The [audit](../../../../cmd/worldlab/crops.go) measured each plant’s loss in mass and nutrients, subtracting the increase in litter on its support. Each clear left 36 mass and 12 nutrients in litter. The old island at `c2e5c7d` failed the same survey at the first stop. No mushroom was available within reach.

### Reproduce

Run from the repository root with the pinned tools.

```sh
rtk proxy go test ./cmd/worldlab -run '^TestCrop(IngredientWalk|Audit)$' -count=1
rtk proxy mkdir -p .data/pre-w6
rtk proxy go run ./cmd/worldlab geology -case crops -seed 20261207 2> .data/pre-w6/task-8-walk1.log
rtk proxy go run ./cmd/worldlab geology -case crops -seed 20261207 2> .data/pre-w6/task-8-walk2.log
rtk proxy cmp .data/pre-w6/task-8-walk1.log .data/pre-w6/task-8-walk2.log
rtk proxy grep '^{' .data/pre-w6/task-8-walk1.log | rtk proxy cmp - docs/superpowers/evidence/2026-12-15-pre-w6/walk.jsonl
rtk proxy shasum -a 256 .data/pre-w6/task-8-walk1.log .data/pre-w6/task-8-walk2.log docs/superpowers/evidence/2026-12-15-pre-w6/walk.jsonl
```

Both logs matched byte for byte on Go 1.27.4 darwin/arm64 with protocol 8.0.0, actions law 5 and checkpoint 14. Restoring during the first gather at tick 610 (cursor 6) reproduced the remaining events and the final state at tick 2,100 (cursor 43). [TestCropIngredientWalk](../../../../cmd/worldlab/crops_test.go) also replayed the decoded commands from tick zero and matched all events, inventory and state.

| Record | Value |
| --- | --- |
| Bundle | `21a39c6fcea2361288a2c22e6a2224ce10f43514bb921b22899ff677d2fdb89a` |
| Opening block fingerprint | `c69d8b939535e816` |
| Command log SHA-256 | `da66562a40fc89356898dc39fb81627ad91ce00510f048457519cfedbf2aeb5e` |
| Each CLI log SHA-256 | `5697bc96869ba33cbff9a973d188c508b08cea6dde8772a9ae44c8e89d48fe81` |
| All events | `95709c9410019f6c7ae241dddf310cc10b4724ee7d658b545654c891fb340c2e` |
| Events after checkpoint | `3f47ba543984ff429396ef5a359546641750b0759ec9b440da4bb71555540a82` |
| Final state | `008e70105c9ee43e2c7fdf7a83ad8b7c8026f23861f5abd686d6b0c01119aae7` |
