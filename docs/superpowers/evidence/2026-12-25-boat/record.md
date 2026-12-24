# Four jars of jam for a parasol

25 December 2026. These checks cover [the lighthouse and the hens](../2026-12-25-beacon/record.md)
and [the trading boat](../../../adr/0037-a-boat-that-trades.md) together on protocol 10.5.0.

![The little boat on the beach. Its board asks for four jars of jam and offers a striped parasol.](first-order.png)

## A visit and a restart

On a fresh file store the runtime ran with `SYMBIOS_TIME_SCALE=1000` and
`SYMBIOS_CHECKPOINT_EVERY_TICKS=600`. The creature dozed. There was no command script.
The first snapshot in which we saw the boat was tick 74,813. It stood at (51.25, 0.5, 105).
After stopping and starting at normal speed the runtime restored the boat from the last
checkpoint. At tick 74,402 its ID, order, outstanding goods and reward matched the first sighting.

The picture is from the production viewer after the restart. Select **The little boat**
in the camera menu during a visit. The card shows what is still due. This run checked a
landing and the restored board. Deliveries and payment were exercised separately in tests.

## What can go wrong

- All thirteen orders can be supplied without first getting goods from the boat.
  The catalogue check also removes a prerequisite to catch circular dependencies.
- A partial delivery survives a change of order. After three visits with no progress, the boat
  picks another open order if it can. The old balance is due when that order comes round again.
- If the pack cannot hold the reward, the last delivery leaves the pack and the board unchanged.
  A restart with an impossible balance or a board that disagrees with the saved order is refused.
- Beach finds and visiting boats both appear and disappear. The six-day count of beach finds
  used to assume every arrival other than a dog was an item. The test now counts them separately.
- The away badge in the mind panel inherited the width of the whole absence card and covered
  the heading. In the same viewer its width went from 340 to 52 pixels after the CSS fix.

## Checks on the combined build

The local Go checks used `GOFLAGS=-count=1`, a disposable PostgreSQL 17.4 database
in `SYMBIOS_TEST_DATABASE_URL` and `SYMBIOS_TEST_DATABASE_REQUIRED=1`. No model key was
available to the checks.

```sh
mise exec -- make gen check-gen
mise exec -- make check-gen fmt-check
mise exec -- go test -count=1 ./tests/contracts
mise exec -- go test -count=1 -run 'Boat|Trade|TestW6IslandCatalog|TestKernelSchedule' ./internal/world ./internal/mind
mise exec -- go test -count=1 -run 'Boat|Trade|TestItKnowsHowBigThingsAre' ./internal/mind ./internal/world
mise exec -- go test -count=1 -run 'Boat|Trade|TestW6IslandCatalog' ./internal/world
mise exec -- make typecheck test-ts
mise exec -- pnpm --filter @symbios/web assets:check
mise exec -- pnpm --filter @symbios/web fixtures:check
mise exec -- pnpm --filter @symbios/web build
mise exec -- sh docs/wiki/run.sh build
```

The focused tests passed after the catalogue test separated the island's own supply from
goods that can arrive by boat. All 420 contracts matched generation. The TypeScript suites
passed 610 contract tests and 1,299 viewer tests. All 168 assets matched, with existing
warnings about boulder coverage. All 2,451 messages in the day recording validated. Both
the viewer and the field guide built.

```sh
pkgs=$(mise exec -- go list ./... | grep -v -e '/cmd/worldlab$' -e '/internal/mind$' | tr '\n' ' ')
mise exec -- make test GO_TEST_PKGS="$pkgs"
mise exec -- make test GO_TEST_PKGS=./internal/world
mise exec -- make test-lab
mise exec -- go test -count=1 -run '^TestW5GroundComparison' ./cmd/worldlab
mise exec -- go test -c -o ../boat-checks/lab.test ./cmd/worldlab
```

The first Go run reached the beach-find mistake above. The other packages in that run
passed, including the PostgreSQL tests. The initial World Lab run failed two W5 tests
on the pinned input digest. In all six manifests, changing only protocol 10.5.0 back
to 10.4.0, finds 3 to 2 and actions 19 to 18 reproduced the previous digest exactly.
The new pin covers the same experiment under the current schedule. Both targeted W5
tests passed. This checks the experiment inputs. It does not repeat the long ecological
release trials.

The complete world package passed on rerun, along with generation, formatting, vet,
typechecking and both TypeScript suites. For World Lab we listed the compiled tests with
`-test.list '.*'` from `cmd/worldlab` and split the names round-robin over three processes
using anchored `-test.run` expressions, `-test.timeout 25m -test.parallel 2 -test.v`.
All three exited zero. The 221 top-level passes matched the list exactly, with no skips.

```sh
mise exec -- make test-mind SHARD=1/4
mise exec -- make test-mind SHARD=2/4
mise exec -- make test-mind SHARD=3/4
mise exec -- make test-mind SHARD=4/4
mise exec -- make race
```

All four mind shards and the targeted race checks passed. The optional `MIND_HOURS`
studies and the real Lima breakout suite were skipped. The gatekeeper was unchanged.

```sh
mise exec -- make smoke
mise exec -- node scripts/creature-proofs.mjs 21
mise exec -- node scripts/creature-proofs.mjs
```

The end-to-end smoke test passed, including the lake breach, crash and restart, two
observers, vegetation, the workshop and a connected mind. Proof 21 passed all 13 tests
after the beach-find fix. A new run of all 25 proofs passed in 290 seconds, including
15 tests for proof 24 and nine for proof 25. This count excludes the optional long trips.
