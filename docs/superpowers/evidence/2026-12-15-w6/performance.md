# Workshop cost · 16 December 2026

**Pre-W2.2 record.** These costs were measured on the island before the [redesign](../../../adr/0023-island-redesign.md), on the first trip. Its ticks (72,648, 73,247, 73,248, 5,919,305), its 11,843 events and its 65 intervals belong to that trip. The re-recorded [trip](trip.md) has 14,759 events and 68 intervals. The timings were not re-measured.

On this Apple M2 Pro, four paired one-day recordings took an average
of **9.465 s before W6 and 9.658 s with W6**. The difference was
0.193 s (2.0%). An idle workshop allocated zero bytes and issued zero
events. The whole-day difference was small enough that one pair reversed
sign. The sample does not establish its cause.

## Early forest, including setup

Go 1.27.4, darwin/arm64, one logical Go processor. Each clean checkout
provided its own installed data and executable. The baseline was
`83c534a`. The candidate was `a06ebf6`, immediately after the
[verified trip](trip.md) and before these viewer and measurement changes.
The elapsed column includes startup, data loading, the complete
432,000-tick recording and writing its evidence. Compilation was separate.

| Order | Pair | Build | Elapsed s | User s | System s |
| ---: | ---: | --- | ---: | ---: | ---: |
| 1 | 1 | Base | 10.08 | 9.51 | 0.12 |
| 2 | 1 | W6 | 10.41 | 9.87 | 0.11 |
| 3 | 2 | W6 | 9.50 | 9.33 | 0.11 |
| 4 | 2 | Base | 9.20 | 9.08 | 0.08 |
| 5 | 3 | W6 | 9.24 | 9.18 | 0.07 |
| 6 | 3 | Base | 9.08 | 9.01 | 0.06 |
| 7 | 4 | Base | 9.50 | 9.39 | 0.06 |
| 8 | 4 | W6 | 9.48 | 9.41 | 0.06 |

The first two pairs cost an extra 0.33 and 0.30 seconds. Reversing
order again gave +0.16 and −0.02 seconds. Separate CPU profiles of
the same command used a Go build overlay to start and stop
`runtime/pprof` around `main`. Baseline and W6 sampled 5.31 and
5.57 s in the kernel, including 2.79 and 2.83 s in liquids and 2.41 and
2.57 s in soil. No sample landed in `WorkshopSystem.Step` on W6.
The profiles lack the resolution to measure an individual deadline
check. They give no evidence of a material cost there.

Run this pair from the two respective checkout roots, using a distinct
binary and new output directory for each build. Repeat in reverse order.

```sh
rtk proxy go build -o "$bin" ./cmd/worldlab
rtk proxy env GOMAXPROCS=1 /usr/bin/time -p "$bin" vegetation -case forest-island -seed 20261207 -ticks 432000 -sample-every 3000 -out "$recording"
```

All eight recordings made 365,184 plant visits, wrote 1,148,110 event
bytes and reached event 1,074. All shared event digest
`dd48b1b1e997dead5d6b198c7dad5b6ef1620bbef7a417d16812ef4cfa9ac6e3`.
Raw state in the first and last checkpoints measured 36,327 and 176,784
bytes on the baseline and 36,261 and 183,174 on W6. The two revisions
use different bundles and checkpoint formats. This short comparison
cannot settle a multi-year ecology question.

## Replay of candidate day one

```sh
rtk proxy bash scripts/replay-forest-day.sh "$run_dir/candidate-1" 1
```

The fresh W6 recording passed in **7.402 s inside the replay window**
(9.65 s for the test). It checked 365,184 visits and 1,147,930 event
bytes after the opening checkpoint through event 1,074. The replay
suffix excludes the opening event. Its digest was
`500b57fe89b3a6953d1842e6434612607bcd8fdbab31072369e84e94c9912273`.
All four candidate recordings ended at the same state as the replay,
`c8ade56a0577ff12dd5fae0649a6975434086ec51762e5a2d42ad6539f417d76`.

The [earlier 8.53 s](island.md#rechecking-the-baseline) measured the
second day of a format 15 recording inside the replay window, with
380,566 visits. That figure excludes setup and comes from another day.

## What a station costs

```sh
rtk proxy go test -count=1 -run '^TestW6(Idle|WorkshopView)$' ./internal/world ./cmd/worldlab
rtk proxy go test -run '^$' -bench '^BenchmarkW6Workshop$' -benchmem -count=5 ./internal/world
```

The [benchmark](../../../../internal/world/workshop_cost_test.go) uses a
32³ test world and one kiln. Each row gives the median of five samples.
Bytes and allocations are per operation. Saves are the length of
`MarshalCheckpoint` before timing. The due row saves one tick before the
deadline. The pickup row saves a ready batch.

| Case | Median ns | Range ns | Bytes | Allocations | Event drafts | Save bytes |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Idle | 2.674 | 2.645–2.679 | 0 | 0 | 0 | 1,738 |
| Processing | 2.682 | 2.671–2.700 | 0 | 0 | 0 | 1,925 |
| Due | 93.72 | 92.71–99.91 | 272 | 4 | 1 | 1,927 |
| Pickup | 2,402 | 2,375–2,423 | 3,360 | 29 | 2 | 1,928 |

All rows time the workshop step with loop and reset overhead. Due includes
one readiness draft. Pickup also runs the final offer check and completion,
including inventory credit and the station draft. The benchmark excludes
the action timer, action status events, world staging and store IO. A
separate scheduled test compared the encoded station and all output
events on every quiet tick before loading, throughout processing and
after readiness.

On the actual trip, 11,843 events included exactly twelve loads, twelve
readiness transitions and twelve collections. There were no station
progress events. The raw checkpoint at 72,648 held 138,696 bytes, at
73,247 it held 139,462 and at 73,248 it held 139,436. The final state took
323,540 bytes. These lengths exclude the private audit ledger and gzip
wrapper. See the [viewer measurements](viewer.md) for rendering costs.

## After the cleanup · 16 December 2026

The executable built from `5791d9c` verified the [original trial](trip.md)
through tick 5,919,305. The verification log matched byte for byte,
including 14 verdicts, 65 intervals, cursor 11,843 and closing hash
`02c52f3bde4142a48589575af85faca3d17af96701ba0f36d94741d6a37f280b`.
Running the guide’s recording command with the checked-in commands and
a new directory also produced byte-identical files, including observations,
events, balances and checkpoints. Window 36 checked the readiness step
from 73,247 to 73,248 on its own.

Repeating the five-sample station benchmark above on the same machine,
with other comparisons stopped, gave the following timings. Allocations,
event counts and checkpoint sizes were unchanged.

| Case | Median ns | Range ns |
| --- | ---: | ---: |
| Idle | 2.660 | 2.648–2.661 |
| Processing | 2.661 | 2.656–2.668 |
| Due | 95.98 | 94.50–97.35 |
| Pickup | 2,412 | 2,390–2,464 |

An earlier repeat overlapped the full verification and Go tests. Its
medians were 2.749, 2.754, 107.0 and 2,568 ns respectively. Neither
repeat changes the original paired forest measurements. The cleanup
changed command checks and observation, leaving the idle step intact.
