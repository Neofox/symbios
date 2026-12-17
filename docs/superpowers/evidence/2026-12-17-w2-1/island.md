# The installed island under W2.1 · 17 December 2026

**The island behaves as it did before the four seasons.** Its one-year
weather CSV is byte for byte the CSV of `main` at `b5cb279`. The W6 trip
re-recorded with the same commands, the same ordered events and the same
fourteen chain results, and the full verifier exited zero. The pre-W6
crops walk gave the same inventory gains. What changed is only identity:
bundle, schedule, protocol, checkpoint and state hashes.

Branch `four-seasons` at `1cdf1e2`, Go 1.27.4 darwin/arm64. Protocol
9.1.0, block format 3, checkpoint 18. Island seed 20261207. Large
recordings stay out of the repository, under `~/symbios-lab/w21/island/`.

## Identity changes

| Record | W6 (`b5cb279`) | W2.1 |
| --- | --- | --- |
| Bundle | `00d2ac13ab6f1cdd75f2d83074f42f7fab7f5355f21dfc9ef18889c78e9d38ef` | `7e560b5b843785347bb54e528572268c213760c5a640449157fbc7b37be427c5` |
| Opening block fingerprint (crops walk) | `c69d8b939535e816` | `3550b2904bb06518` |
| Schedule | weather 1, rain 2, soil 4, liquids 8, vegetation 3, resources 1, workshop 1, actions 7 | weather 2, rain 3, soil 5, liquids 9, vegetation 4, resources 1, workshop 1, actions 8 |
| Protocol, block format, checkpoint | 9.0.0, 2, 17 | 9.1.0, 3, 18 |

The new bundle comes from the manifest gaining the law-1 temperature and
humidity curves and `winter.enabled: false`. The one-year summary shows
them. Every other summary field is equal except the final state hash.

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
columns, no new ones), so no column matching was needed.

| File | SHA-256 |
| --- | --- |
| `weather-main.csv` and `weather-branch.csv` (4,472,615 bytes) | `38249b69b006d739ca7023ec87b92f58c2df7dd5e8b48ba97c9041b04cebb9bf` |
| `weather-main.json` | `953404de0fb8bd32f5da71b8df20315a1218ebbbd9946c2a29a381a27a5110c0` |
| `weather-branch.json` | `070d4a1ccfaa25544a3ea1e974d6f6b89c663f363f2205e6aa82a0968673c432` |

Both runs finished 25,920,000 ticks with 96,879 events. Admitted rain
(77,110,298,000 mL), excluded rain, finite litres (814,875 to 6,629,129),
the water ledger and zero residuals match. The summaries differ only in
bundle, climate (the new curves), schedule versions and final hash
(`81479020…` to `2d78c441…`). The weather command does not exercise
the snow, ice or species code paths, but it does run all eight systems.

## The W6 trip, re-recorded

```sh
GOMAXPROCS=1 worldlab workshop -seed 20261207 \
  -commands docs/superpowers/evidence/2026-12-15-w6/commands.jsonl -out ~/symbios-lab/w21/island/trip
GOMAXPROCS=1 worldlab verify-workshop -out ~/symbios-lab/w21/island/trip
```

The recorder printed `recorded 297 commands through 5919305, 65 windows`.
The full verifier exited zero:
`verified 14 chains from spawn, 65 windows, cursor=11843 hash=2afd4dcc4699741b20f438791d885fed81be014a4af48f072f1c15f4c050f540`.
I did not run the two single-window passes the W6 note lists.

| Identity | W6 | W2.1 |
| --- | --- | --- |
| Commands SHA-256 | `0d0b4297…3032e21` | `0d0b4297…3032e21` (same) |
| Events JSONL SHA-256 | `c5fedfb1…c9cbd1f` | `c5fedfb1…c9cbd1f` (same) |
| Cursor at the end | 11,843 | 11,843 |
| Ordered event digest (from `trial.csv`) | `50596f16…b9faee` | `50596f16…b9faee` (same) |
| Windows CSV SHA-256 | `6362fbe7…512b2` | `a99d4232…bf509c43` (differs: it carries state hashes) |
| Run hash | `fb758f7e…613a4` | `620a8967b91a70dc8d7ac872fc78b4454da22539b1b3977dbdb03ccc95983e93` |
| Closing state hash | `02c52f3b…f280b` | `2afd4dcc4699741b20f438791d885fed81be014a4af48f072f1c15f4c050f540` |

Every event is the same, in order. Only hashes that embed the bundle,
schedule or checkpoint format changed. Trial files, SHA-256:

| File | SHA-256 |
| --- | --- |
| `actions.csv` | `bdc0ed9fc900ea7daea4869433715a82080c6c79720987f9d86362e32af98ff3` |
| `chains.csv` (trial summary, 14 rows) | `bfdfee31e60b8c8d387091c3d3f9bd25fee2d63e8b6d548b19a84f6ce9651502` |
| `trial.csv` | `740022ce201dfafefb73e9796bf7d1a49d2d7564f035cf4f49b35435dc135dbd` |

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
| Bundle | `21a39c6f…fb89a` | `7e560b5b…427c5` |
| Opening block fingerprint | `c69d8b939535e816` | `3550b2904bb06518` |
| Final state | `008e7010…aae7` | `0a428bbf90f05e787f663cb0b4b543e657c7fd9b918ed119f454c02b9fccbcfb` |
| Each CLI log SHA-256 | `5697bc96…fe81` | `b204aba3fbc3463b51aab875ad2fb26729c263abe978ae48a1eb20960e7f0a46` |

The older bundle and log hashes belong to the pre-W6 build, which also
predates W6 itself. Only the inventory gains and event hash are the claim
here.

## Pins and fixtures

Tasks 1 to 7 already regenerated every pin they changed, each in the
commit that changed its projection. This task found nothing stale:

- `rtk proxy make check-gen` and the contract fixtures under
  `contracts/v1/fixtures/streams` agree with the generator (inside
  `make test`).
- `pnpm run fixtures:check` (web day stream): 2,393 messages, 0 invalid;
  301 block summaries, 0 not naming the export `3550b2904bb06518`;
  1,617 positions, 0 off their block support.
- `pnpm run assets:check`: 85 runtime files match their sources. The
  opening export `assets/runtime/world/island.blocks.json.gz` is format 3.
- `go test -run '^TestIslandExportAgrees$' ./internal/blocks` passes. It is
  excluded from `make test` by the Makefile, so I ran it by name.

Pin changes made by this task: none. Pin changes that exist on the branch
and their causes:

| Pin | Cause |
| --- | --- |
| Island bundle `7e560b5b…` | manifest gains law-1 curves and `winter.enabled: false` (T1) |
| Opening fingerprint `3550b2904bb06518` | block format 2 to 3 and snow cover (T5) |
| Schedule versions | weather 2, rain 3, soil 5, liquids 9, vegetation 4, actions 8 (T2 to T7) |
| Protocol 9.1.0, checkpoint 18 | additive snow and winter contract fields (T1, T5) |
| Stream fixtures, `island.blocks.json.gz`, day stream | format 3 publication (T5) |

## Tests

`rtk proxy make test` exited zero: check-gen, fmt-check, vet,
`go test -skip '^TestIslandExportAgrees$' ./...` and the pnpm typecheck
and tests (contracts 568, web 627, mind 63 passed). Go packages
`cmd/runtime`, `cmd/worldlab`, `internal/api`, `internal/blocks`,
`internal/budget`, `internal/capabilities`, `internal/runtime`,
`internal/store`, `internal/store/filelog`, `internal/world`,
`tests/contracts` and `tools/contractgen` all reported `ok`.
The Postgres tests were **skipped** (no `SYMBIOS_TEST_DATABASE_URL`).
I ran no smoke or race target, and no seed 20261231.
