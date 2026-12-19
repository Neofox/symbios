# The installed island under W2.1 · 17 December 2026

**The island behaves as it did before the four seasons.** Its one-year
weather CSV is byte for byte the CSV of `main` at `b5cb279`. The W6 trip
re-recorded with the same commands, the same ordered events and the same
fourteen chain results, and the full verifier exited zero. The pre-W6
crops walk gave the same inventory gains. What changed is only identity:
bundle, schedule, protocol, checkpoint and state hashes.

Branch `four-seasons`, Go 1.27.4 darwin/arm64. Protocol 9.1.0, block
format 3, checkpoint 18. Island seed 20261207. Everything here was first
run at `1cdf1e2` and run again at `dde3d67`, after the final-review
fixes. Format 3 then began to hash each plant's bare flag, which moved the
island's opening fingerprint and bundle and every state hash. No event,
inventory or CSV figure changed. The tables give the `dde3d67` values. Large
recordings stay out of the repository, under `~/symbios-lab/w21/fix/`
(first run: `~/symbios-lab/w21/island/`).

*Note, 19 December 2026:* those recordings were deleted on 19 December
to free disk space; some logs remain. The commands below regenerate them
from a checkout of `e994245`. The [island redesign](../../../adr/0023-island-redesign.md)
replaced the island and its laws since, so a newer checkout records
different runs.

## Checked again after the cleanup (`e994245`)

The cleanup passes after the final review (`b7d1fb5` to `e994245`)
changed winter code only, so the island, which has winter switched off,
should not move. It did not. One binary built at a clean `e994245`
(`~/symbios-lab/w21/rel/worldlab-e994245`) ran every check, with outputs
under `~/symbios-lab/w21/rel/island/`.

- **No inputs changed.** `git diff 7b204d6..e994245` and
  `git diff dde3d67..e994245` are empty for `worlds/`, `assets/` and
  `contracts/v1/fixtures`. `TestIslandExportAgrees` passed by name, with
  the export and Go both at fingerprint `7151226c4d8ae6a6`.
  `pnpm --filter @symbios/web run fixtures:check` reported 2,393 messages
  with 0 invalid, 301 block summaries all naming `7151226c4d8ae6a6` and
  1,617 positions, 0 off their support. `assets:check` reported 85 runtime
  files matching their sources.
- **Weather.** `weather -world worlds/island -ticks 25920000 -sample-every
  3000` exited zero in 698 s. Its CSV is byte-identical to `main`'s
  (`cmp` silent, SHA-256 `38249b69…cebb9bf`). Its summary differs from the
  `dde3d67` summary only in `elapsedSeconds` and `ticksPerSecond`, so the
  bundle and final hash are the same.
- **Crops walk.** Run twice, both exit zero. Both logs are byte-identical
  to the `dde3d67` log (SHA-256 `2fa94d5e…a8e590e840`): bundle
  `05574026…71d698`, opening `7151226c4d8ae6a6`, all-events hash
  `95709c94…40c2e`, the restore at tick 610 and final state
  `f138adae…12bf3`.
- **W6 trip.** `GOMAXPROCS=1 workshop` recorded 297 commands through tick
  5,919,305 in 65 windows (exit zero, 143 s), with run hash
  `d06110b4…548f38`. `verify-workshop` exited zero in 320 s:
  `verified 14 chains from spawn, 65 windows, cursor=11843 hash=cbad944d…b9184f63`.
  All 80 files of the trip, `trial.csv` and `windows.csv` included, are
  byte-identical to the `dde3d67` trip.

The figures below, from `dde3d67`, therefore still hold.

## Identity changes

| Record | W6 (`b5cb279`) | W2.1 |
| --- | --- | --- |
| Bundle | `00d2ac13ab6f1cdd75f2d83074f42f7fab7f5355f21dfc9ef18889c78e9d38ef` | `05574026f4412adcf1ba709f3036f5163096a5393c788c4fd048c89ec971d698` (`7e560b5b…427c5` at `1cdf1e2`) |
| Opening block fingerprint (crops walk) | `c69d8b939535e816` | `7151226c4d8ae6a6` (`3550b2904bb06518` at `1cdf1e2`) |
| Schedule | weather 1, rain 2, soil 4, liquids 8, vegetation 3, resources 1, workshop 1, actions 7 | weather 2, rain 3, soil 5, liquids 9, vegetation 4, resources 1, workshop 1, actions 8 |
| Protocol, block format, checkpoint | 9.0.0, 2, 17 | 9.1.0, 3, 18 |

The new bundle comes from the manifest gaining the law-1 temperature and
humidity curves and `winter.enabled: false`, and from the opening export's
new fingerprint, since the bundle hashes the export. The one-year summary
shows the curves. Every other summary field is equal except the final state hash.

## One year of weather, against `main`

I built `main` in a detached worktree at `b5cb279`. Its `weather` command
has no `-world` flag and always runs the installed island, so I ran it
without the flag. The branch used `-world worlds/island`.

```sh
wl-main   weather -ticks 25920000 -sample-every 3000 -csv weather-main.csv   -summary weather-main.json
wl-branch weather -world worlds/island -ticks 25920000 -sample-every 3000 -csv weather-branch.csv -summary weather-branch.json
cmp weather-main.csv weather-branch.csv
```

`cmp` printed nothing and exited zero. The headers are identical (17
columns, no new ones), so no column matching was needed. At `dde3d67` the
branch run exited zero in 703 s, and its CSV has the same SHA-256.

| File | SHA-256 |
| --- | --- |
| `weather-main.csv` and `weather-branch.csv` (4,472,615 bytes) | `38249b69b006d739ca7023ec87b92f58c2df7dd5e8b48ba97c9041b04cebb9bf` |
| `weather-main.json` | `953404de0fb8bd32f5da71b8df20315a1218ebbbd9946c2a29a381a27a5110c0` |
| `weather-branch.json` | `8f7ed706f27bc97cf36f1652732b0950ff188e9c4a73aa0145f46df66c16da8b` (`070d4a1c…3c432` at `1cdf1e2`) |

Both runs finished 25,920,000 ticks with 96,879 events. Admitted rain
(77,110,298,000 mL), excluded rain, finite litres (814,875 to 6,629,129),
the water ledger and zero residuals match. The summaries differ only in
bundle, climate (the new curves), schedule versions and final hash
(`81479020…` to `4aeba3fd…`, which was `2d78c441…` at `1cdf1e2`). The
`dde3d67` summary differs from the `1cdf1e2` one only in bundle, final
hash and timing. The weather command does not exercise
the snow, ice or species code paths, but it does run all eight systems.

## The W6 trip, re-recorded

```sh
GOMAXPROCS=1 worldlab workshop -seed 20261207 \
  -commands docs/superpowers/evidence/2026-12-15-w6/commands.jsonl -out ~/symbios-lab/w21/fix/trip
GOMAXPROCS=1 worldlab verify-workshop -out ~/symbios-lab/w21/fix/trip
```

At `dde3d67` the recorder exited zero in 149 s and printed
`recorded 297 commands through 5919305, 65 windows`. The full verifier
exited zero in 321 s:
`verified 14 chains from spawn, 65 windows, cursor=11843 hash=cbad944d6e41f5bb575bd847d62515f15e66e844039f55719a38806fb9184f63`.
Every trip file except `trial.csv` and `windows.csv`, which carry the
bundle and state hashes, is byte-identical to the `1cdf1e2` recording.
I did not run the two single-window passes the W6 note lists.

| Identity | W6 | W2.1 |
| --- | --- | --- |
| Commands SHA-256 | `0d0b4297…3032e21` | `0d0b4297…3032e21` (same) |
| Events JSONL SHA-256 | `c5fedfb1…c9cbd1f` | `c5fedfb1…c9cbd1f` (same) |
| Cursor at the end | 11,843 | 11,843 |
| Ordered event digest (from `trial.csv`) | `50596f16…b9faee` | `50596f16…b9faee` (same) |
| Windows CSV SHA-256 | `6362fbe7…512b2` | `3608260e…6b59a` (differs: it carries state hashes) |
| Run hash | `fb758f7e…613a4` | `d06110b4f87e62d1d1ef70b1a841995aabfe7e2f9f9364b2d643834014548f38` |
| Closing state hash | `02c52f3b…f280b` | `cbad944d6e41f5bb575bd847d62515f15e66e844039f55719a38806fb9184f63` |

Every event is the same, in order. Only hashes that embed the bundle,
schedule or checkpoint format changed. Trial files, SHA-256:

| File | SHA-256 |
| --- | --- |
| `actions.csv` | `bdc0ed9fc900ea7daea4869433715a82080c6c79720987f9d86362e32af98ff3` |
| `chains.csv` (trial summary, 14 rows) | `bfdfee31e60b8c8d387091c3d3f9bd25fee2d63e8b6d548b19a84f6ce9651502` |
| `trial.csv` | `2dc4363ab263ab180c1265cc55dd01701f6ca315b8e1f54a3f424838a4ecc395` |

## The committed action index, against the new trial

The committed [`chains.csv`](../2026-12-15-w6/chains.csv) is the 297-row
action index. It is a join of `actions.csv`, `sources.csv` and
`lineage.csv`. I joined the new trial's `actions.csv` on the command and
compared these columns: submitted, completed, seqFirst, seqLast, slots,
capacity, kind, recipe, station, load, created, owner, lightPermille and
daylight, plus the delta (after dropping the Go map brackets).
Result: **297 rows, zero differences.** The paid-by text matched from
`sources.csv` for all rows except one in formatting only: an empty source
prints as `opening` in the index and as blank in my join (`cmd_trial0023`).
The index has no hash columns, so none were excluded. All 14 rows of the
trial's own `chains.csv` read `observed=true`.

## The crops walk

```sh
go run ./cmd/worldlab geology -case crops -seed 20261207 2> crops1.log   # exit 0, run twice
```

The two logs matched byte for byte (SHA-256 in the table below). The
command log lines equal the committed
[`walk.jsonl`](../2026-12-15-pre-w6/walk.jsonl) (`grep '^{' | cmp` clean,
SHA-256 `da66562a…eb5e`). The inventory gains equal the
[pre-W6 walk](../2026-12-15-pre-w6/walk.md): 3 mushroom at tick 621,
3 herb at 1,021, 4 flax seed at 1,421, 3 flax fibre at 1,531, 4 wheat
seed at 1,921 and 3 wheat at 2,031. The per-plant debits and litter
(`{36 12}` after each clear) are the same. The all-events hash is the same,
`95709c9410019f6c7ae241dddf310cc10b4724ee7d658b545654c891fb340c2e`. The
checkpoint restore at tick 610 (cursor 6) reached cursor 43 at tick 2,100
and the same suffix hash
`3f47ba543984ff429396ef5a359546641750b0759ec9b440da4bb71555540a82`.
Only the bundle and final state changed:

| Record | Pre-W6 | W2.1 |
| --- | --- | --- |
| Bundle | `21a39c6f…fb89a` | `05574026…71d698` |
| Opening block fingerprint | `c69d8b939535e816` | `7151226c4d8ae6a6` |
| Final state | `008e7010…aae7` | `f138adae2cf2c8018c2754fdc82248ff3641ab409900e70f5f35a00d85c12bf3` |
| Each CLI log SHA-256 | `5697bc96…fe81` | `2fa94d5ebcdd3e7258759a5da2224fc9fe41ba54e31e147f756346a8e590e840` |

The older bundle and log hashes belong to the pre-W6 build, which also
predates W6 itself. Only the inventory gains and event hash are the claim
here.

## Pins and fixtures

Tasks 1 to 7 regenerated every pin they changed, each in the commit that
changed its projection, and Task 12 found nothing stale. The final-review
fix `dde3d67` regenerated the island pins again, in the same commit, when
format 3 began to hash the bare flag. The checks at `dde3d67`:

- `rtk proxy make check-gen` and the contract fixtures under
  `contracts/v1/fixtures/streams` agree with the generator (inside
  `make test`).
- `pnpm run fixtures:check` (web day stream): 2,393 messages, 0 invalid;
  301 block summaries, 0 not naming the export `7151226c4d8ae6a6`;
  1,617 positions, 0 off their block support.
- `pnpm run assets:check`: 85 runtime files match their sources. The
  opening export `assets/runtime/world/island.blocks.json.gz` is format 3.
- `go test -run '^TestIslandExportAgrees$' ./internal/blocks` passes. It is
  excluded from `make test` by the Makefile, so I ran it by name.

Pin changes that exist on the branch and their causes:

| Pin | Cause |
| --- | --- |
| Island bundle `05574026…` | manifest gains law-1 curves and `winter.enabled: false` (T1), and the export's new fingerprint (`dde3d67`) |
| Opening fingerprint `7151226c4d8ae6a6` | block format 2 to 3 and snow cover (T5, `3550b2904bb06518`), then each plant's bare flag (`dde3d67`) |
| Schedule versions | weather 2, rain 3, soil 5, liquids 9, vegetation 4, actions 8 (T2 to T7) |
| Protocol 9.1.0, checkpoint 18 | additive snow and winter contract fields (T1, T5) |
| Stream fixtures, `island.blocks.json.gz`, day stream | format 3 publication (T5), then the bare flag (`dde3d67`) |
| Island checkpoint hashes in `TestCheckpoint18Island`, the ground design digest | the bare flag (`dde3d67`): `State.Hash` includes the fingerprint |

## Tests

`rtk proxy make test` exited zero at `1cdf1e2` and again at `dde3d67`:
check-gen, fmt-check, vet, `go test -skip '^TestIslandExportAgrees$' ./...`
and the pnpm typecheck and tests (contracts 573, web 630, mind 63 passed
at `dde3d67`; 568, 627 and 63 at `1cdf1e2`). Go packages
`cmd/runtime`, `cmd/worldlab`, `internal/api`, `internal/blocks`,
`internal/budget`, `internal/capabilities`, `internal/runtime`,
`internal/store`, `internal/store/filelog`, `internal/world`,
`tests/contracts` and `tools/contractgen` all reported `ok`.
The Postgres tests were **skipped** (no `SYMBIOS_TEST_DATABASE_URL`).
I ran no smoke or race target here. `TestIslandExportAgrees` also passed
by name at `dde3d67`.
