# Three years of daily restarts

**All 181 state hashes and event cursors matched.** We compared an uninterrupted format 14 run on the planted island with a format 15 run that restored every day. Both ended at tick 77,760,000 with cursor 403,637 and state hash `b34cee94fbd5def34059e2bbb23aaf28275a45e582a7ec09d57c4816a2ab9e32`.

Both runs used the same [forest experiment](../2026-12-15-pre-w6/persistence.md) and seed without a creature. The format 15 probe ran at `69973b6`, after the decoder review fixes. The later block decoding and gather timing corrections were verified separately. The probe exercises World Lab and the kernel. See [file-store measurements and recovery tests](stores.md) for disk writes.

## How a growing forest affects save size

Every daily save was smaller with format 15. Across 180 days the old saves used 16.26 times as many bytes in total. The largest new save was 2,501,482 bytes on day 166. The 150,000-byte test checks the early island through tick 12,000. The first full day alone takes 432,000 ticks, and the forest grows from 1,268 plants to 6,746 living plants by day 180.

| Day | Format 14 bytes | Format 15 bytes |
| ---: | ---: | ---: |
| 1 | 11,915,482 | 176,784 |
| 10 | 12,707,989 | 289,682 |
| 30 | 22,836,886 | 1,024,685 |
| 60 | 23,651,935 | 1,604,654 |
| 120 | 26,832,762 | 1,803,369 |
| 180 | 28,714,131 | 1,921,339 |

[Daily state hashes, event cursors and byte counts](days.csv) include the opening state. The first format 15 restart was on day 1, so its day 0 size is blank. The SHA-256 of the ordered `tick,hash,eventCursor` lines is `e01d6830627123dd829054c156c09e95ecfe4bb3b29077bd35deee1dbb2c1148` under both formats.

## Repeat the experiment

Use pinned Go and Node from the repository root. Generate the planted [unattended run](../2026-12-15-pre-w6/persistence.md) and run its verifier at `5308ca8`. Set `ARM` to the absolute path to that checkout's `.data/pre-w6/forest/single` directory. Keep its format 14 checkpoint files beside the report. Use this checkout for the following commands.

```sh
ev=docs/superpowers/evidence/2026-12-15-checkpoint-15
out="$(rtk proxy mktemp -d)"
GOMAXPROCS=1 rtk proxy go test -timeout 3h -count=1 -v -run '^TestForestResume$' \
  -overlay="$ev/testdata/replay.json" ./cmd/worldlab > "$out/resume.log"
rtk proxy node "$ev/testdata/compare.mjs" "$ARM" "$out/resume.log" > "$out/days.csv"
rtk proxy cmp "$ev/days.csv" "$out/days.csv"
```

The [overlay](testdata/worldlab/year_resume_test.go) uses the same `forest-island` arm and requests a kernel checkpoint at the end of each day. The next day starts in a new World Lab run from those bytes. The probe checks the hash after each restore, including the final day. It also [reads light](testdata/world/light.go) at the four initial mushroom supports at noon, even when unoccupied. We compared the [240 first-year readings](noon.csv) with a separate one-year run. All readings, daily hashes and cursors agreed.

The [comparison](testdata/compare.mjs) checks the input digest, every daily state and cursor and the digest of each archived file. It measures the length of the opaque state in the old Lab wrapper. The new runtime never opens a format 14 save. Identical byte sizes require the same build settings. A compressor change could affect the final CSV comparison even with matching state hashes.

For the short [kernel size and timing comparison](stores.md#encoding-the-kernel-state), copy the measurement inputs into the format 14 worktree. Set `REF` to the root of that checkout. The probe runs only in the test binary.

```sh
ev=docs/superpowers/evidence/2026-12-15-checkpoint-15
rtk proxy mkdir -p "$REF/$ev/testdata/world"
rtk proxy cp "$ev/testdata/world/measure_test.go" "$REF/$ev/testdata/world/"
rtk proxy cp "$ev/testdata/measure.json" "$REF/$ev/testdata/"
rtk proxy go test -count=1 -v -overlay="$ev/testdata/measure.json" -run '^TestCandidateCheckpoints$' ./internal/world
(cd "$REF" && rtk proxy go test -count=1 -v -overlay="$ev/testdata/measure.json" -run '^TestCandidateCheckpoints$' ./internal/world)
```
