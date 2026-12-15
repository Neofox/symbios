# Checkpoint 15 on the pre-W6 island

15 December 2026 · Apple M2 Pro, Go 1.27.4, darwin/arm64.
Compare the format 14 reference at `5308ca8` with format 15 at `5d88b2e`.
Both use seed 20261207, protocol 8.0.0, actions law 5 and the
[seven installed systems](../../../adr/0018-pre-w6.md#versions-and-recovery).
The bundle is `21a39c6fcea2361288a2c22e6a2224ce10f43514bb921b22899ff677d2fdb89a`.

## Six minutes with the file store

At the default cadence the file store wrote **16.2 MB** of periodic
checkpoint data, down from **3.33 GB**. The time for a tick that saved
the world fell by 67% on average.

| Format | Interval in ticks | Periodic saves | Total bytes | Mean bytes per save | Last save in bytes | Mean tick with a save | Reopen and restore |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 14 | 10 | 360 | 3,329,821,477 | 9,249,504.1 | 11,345,846 | 47.327882 ms | 428.79 ms |
| 15 | 10 | 360 | 16,151,347 | 44,864.9 | 80,319 | 15.594962 ms | 314.80 ms |
| 14 | 600 | 6 | 58,068,981 | 9,678,163.5 | 11,345,846 | 42.500466 ms | 424.11 ms |
| 15 | 600 | 6 | 320,085 | 53,347.5 | 80,319 | 18.233472 ms | 308.32 ms |

The [benchmark](../../../../internal/runtime/fieldcost_test.go) runs
3,600 ticks with the creature present. It includes the first soil and
vegetation step at tick 3,000. Each case writes one more checkpoint
at cold start. The table excludes that save from periodic counts,
byte totals and tick means. Bytes measure serialized checkpoint
payloads only. The mean tick includes simulation, encoding and durable
file writes. Each case kept three files, reopened its own store and
recovered its final state hash. Both intervals end on a checkpoint.
These are single local runs with only six periodic saves at the longer
interval. A long replay tail and the production host remain unmeasured
by this comparison.

Run from each revision with the pinned tools.

```sh
rtk proxy go test -run '^$' -bench '^(BenchmarkW3CatchmentStagedDefault|BenchmarkW4CatchmentStaged600)$' -benchtime=3600x -count=1 ./internal/runtime
```

## Encoding the kernel state

A separate run advances the kernel directly and stamps each event
before saving. The [island test](../../../../internal/world/checkpoint_test.go)
pins all three state hashes from format 14 and compares the fields and
plants before and after restore. Raw size includes framing and the
uncompressed sections. Times are medians of five calls to
`MarshalCheckpoint` at each tick.

| Tick | Format 14 bytes | Format 15 raw bytes | Format 15 stored bytes | Format 14 median | Format 15 median |
| ---: | ---: | ---: | ---: | ---: | ---: |
| 0 | 8,814,205 | 612,397 | 36,441 | 25.24 ms | 4.26 ms |
| 3,001 | 11,466,272 | 799,385 | 93,965 | 26.05 ms | 5.70 ms |
| 12,000 | 12,163,303 | 879,974 | 138,709 | 29.63 ms | 6.52 ms |

On format 15, run the size and timing check alone on the target Mac.

```sh
SYMBIOS_CHECKPOINT_TIMING=1 rtk proxy go test -count=1 -v -run '^TestCheckpoint15Island$' ./internal/world
```

## Restarting mid-action

The [crop walk](../2026-12-15-pre-w6/walk.md) resumes during a mushroom
harvest. The [prospecting walk](../../../reviews/2026-12-14-geology.md#prospect-on-the-crop-island--15-december-2026)
resumes while digging iron. Each CLI compares its uninterrupted and
resumed results, including inventory, final state and ordered events
after the checkpoint. The table gives tick / event cursor and SHA-256
digests. These results matched the format 14 run on the crop island.

| Walk | Resume | Finish | Final state | Event suffix |
| --- | --- | --- | --- | --- |
| Crops | 610 / 6 | 2,100 / 43 | `008e70105c9ee43e2c7fdf7a83ad8b7c8026f23861f5abd686d6b0c01119aae7` | `3f47ba543984ff429396ef5a359546641750b0759ec9b440da4bb71555540a82` |
| Prospect | 3,740 / 28 | 6,491,000 / 11,030 | `e40673c9763239fe329c9d10ceb14e92e33cc1ffc0c3171b69d091b130b0e01c` | `326297d620224f20e5669db798c50a1e9de82d6da25a7ec77323bc7cb9c798e9` |

Both crop logs matched one another and the earlier log byte for byte
(`5697bc96869ba33cbff9a973d188c508b08cea6dde8772a9ae44c8e89d48fe81`).
The ten commands also matched [walk.jsonl](../2026-12-15-pre-w6/walk.jsonl).
The prospect log matched the earlier one
(`ffce3768d56cea5072941930f6a70038a336f127dcff44f6dfc02f8797219ae3`).
The return visit found five empty cuts, 1,449 surviving mineral cells
and fingerprint `57f3a3ca22770a69`.

### Format-specific digests

The [test overlay](testdata/resume_test.go) decodes every command from
each log, advances to the save point and resumes there with the same
inputs. The state hash at that tick matched both before and after restore
in each revision. The crop state was `9ce2cf4d8d76e4806c10af5f3feb348c95e138c169cee4735a87583e1389d93c`
and the prospect state was `68950dd89ab68e6ff0cdda52e038633ac123181c54800a00f6ca52f0f77ed8dc`.
The [Lab digest](../../../../internal/runtime/lab.go) covers the
experiment identity and saved bytes. It changes with the encoding.

| Walk | Format | Bytes | Checkpoint SHA-256 | World Lab resume digest |
| --- | ---: | ---: | --- | --- |
| Crops | 14 | 8,815,521 | `a2d44499cf699237daa47b0461a122999bd00079b14dfa7c527b182aca63469d` | `f74765db8b88beceecd413f553a8a579c85bf4bae4d684d076b8953b1d6e74e2` |
| Crops | 15 | 36,917 | `689c75159fb17e13d76821746d1e0f8e3ad682849df31b9d770085dcb95c562f` | `b7310d584b93de6b154704ae15d5256bea46572f8f1863b53b6d876559e40ca7` |
| Prospect | 14 | 11,356,442 | `fb1ed0d9911998de1d7230683bf7419c7493a70711b7b61620d727007e81a763` | `4af156439bdbfab82e35c60cc6a629088a17c0312bb90b198ca244351ce3e16d` |
| Prospect | 15 | 82,948 | `d5d488ddbaff461724a761fe3424d11c3c3258a940a02fff2137e9792b2a6505` | `68aad870b5dac0bcda4031670b1b11ade084b2b0a8a346ec0c8f6776a6675509` |

### Reproduce

From the format 15 checkout, set `probe` to the absolute path below.
Keep that path for the comparison in a separate checkout of `5308ca8`.
Use the pinned tools in each checkout and a fresh log directory for each run.

```sh
probe="$PWD/docs/superpowers/evidence/2026-12-15-checkpoint-15/testdata/resume_test.go"
export WALK_LOGS="$(mktemp -d)"
rtk proxy go run ./cmd/worldlab geology -case prospect -seed 20261207 > "$WALK_LOGS/prospect.log" 2>&1
rtk proxy go run ./cmd/worldlab geology -case crops -seed 20261207 > "$WALK_LOGS/crops.log" 2>&1
rtk proxy go run ./cmd/worldlab geology -case crops -seed 20261207 > "$WALK_LOGS/repeat.log" 2>&1
rtk proxy cmp "$WALK_LOGS/crops.log" "$WALK_LOGS/repeat.log"
rtk proxy grep '^{' "$WALK_LOGS/crops.log" | rtk proxy cmp - docs/superpowers/evidence/2026-12-15-pre-w6/walk.jsonl
rtk proxy shasum -a 256 "$WALK_LOGS"/*.log
printf '{"Replace":{"%s/cmd/worldlab/resume_digests_test.go":"%s"}}\n' "$PWD" "$probe" > "$WALK_LOGS/overlay.json"
rtk proxy go test -count=1 -v -overlay="$WALK_LOGS/overlay.json" -run '^TestWalkResumeDigests$' ./cmd/worldlab
```

## Later in the simulation

The short timing and byte checks cover the opening world. See [three years of daily restarts](replay.md) for the growing forest, including the largest observed save and a comparison of every daily state.
