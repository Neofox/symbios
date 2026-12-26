# Running Symbios

Run these commands from the repository root. For a first visit, follow the [quickstart](../README.md#quickstart).

[Setup](#setup) · [Storage](#storage) · [Scripts](#scripts) · [Workshop](#building-a-workshop) · [Home trip](#the-home-trip) · [World Lab](#private-world-lab) · [Tests](#tests-and-checks) · [Field guide](#field-guide) · [Code map](#project-layout)

## Setup

[mise](https://mise.jdx.dev/) provisions Go, Node and pnpm from `mise.toml`. The in-memory runtime and World Lab work without Docker. The bundled PostgreSQL service runs in Docker.

```sh
mise install
mise exec -- pnpm install --frozen-lockfile
mise exec -- go mod download
```

For a live observer, start the runtime and Vite in separate terminals. Open [the island](http://127.0.0.1:5173/). A fresh shell with no store or database settings starts a temporary world. The standalone mind service is optional.

```sh
mise exec -- go run ./cmd/runtime
```

```sh
mise exec -- pnpm --filter @symbios/web dev
```

| Service | Address |
| --- | --- |
| Go runtime | `127.0.0.1:8080` |
| Mind | `127.0.0.1:8090` |
| Web observer (Vite dev) | `127.0.0.1:5173` |
| PostgreSQL (Docker Compose) | `127.0.0.1:5432` |

Genesis Island (`worlds/island`) has 512 × 80 × 512 half-metre blocks and 66 materials. The smaller Field garden (`worlds/fieldlab`) supplies the seed data for controlled World Lab layouts. The seasons lab (`worlds/seasonlab`) is a small World Lab world with the same four seasons. Since the [island redesign](adr/0023-island-redesign.md) the installed island has them too, with winter on. The creature starts beside a [cottage built of blocks](wiki/home.md).

## Storage

**Use a fresh store** after a change to the bundle, schedule, protocol or checkpoint format. Keep old saves with their matching runtime and bundle. The current build uses [checkpoint 23](adr/0034-chests-finds-books-and-the-sky.md), block format 3 and protocol 10.5.0, with weather law 3, rain law 3, soil law 6, liquids law 10, vegetation law 5, animals law 3, minds law 1, needs law 2, finds law 3, actions law 19 and navigation rules v3. The checkpoint changed last with [chests, finds and the sky](adr/0034-chests-finds-books-and-the-sky.md), the animals and the needs with [things that want looking after](adr/0036-things-that-want-looking-after.md), the protocol, the finds and the actions with [a boat that trades](adr/0037-a-boat-that-trades.md). See the [compatibility policy](../contracts/README.md#compatibility-policy).

To use local PostgreSQL, copy `.env.example` to a new `.env` if needed, configure the local password and start the database with `docker compose -f infra/compose.yaml --env-file .env up -d`. Set `SYMBIOS_DATABASE_URL` in the runtime shell to a fresh database before launching Go. Each running world uses one dedicated PostgreSQL writer connection in addition to the read pool. Keep credentials out of Git.

For a durable file store, start with a fresh directory and leave `SYMBIOS_DATABASE_URL` unset. The checkpoint interval accepts 1–600 ticks. At 10 Hz the default of 10 saves once a second. A 600-tick interval saves once a minute and reduces serialized checkpoint traffic by a factor of 60 at equal snapshot size. A restart can then replay up to 599 ticks of journaled history. Quiet ticks after the last durable record can be lost on a crash. The file store retains the newest three `checkpoints/<tick>.ckpt` files under the world ID and keeps its `journal.jsonl`.

```sh
mkdir -p .data
store="$(mktemp -d .data/island-store.XXXXXX)"
echo "$store"
SYMBIOS_STORE=file SYMBIOS_STORE_DIR="$store" \
  SYMBIOS_CHECKPOINT_EVERY_TICKS=600 mise exec -- go run ./cmd/runtime
```

Reuse that directory on subsequent restarts. If startup finds a legacy `.json` checkpoint, even alongside `.ckpt` files, it stops before journal repair or cleanup. Preserve the directory and start with a new empty one. For a damaged journal, keep the entire store intact for investigation. [Checkpoint and restart measurements](superpowers/evidence/2026-12-15-checkpoint-15/stores.md)

## Living landmarks

[Living landmarks](adr/0038-living-landmarks.md) change the island bundle. Use a separate empty world store. Keep a running creature on the previous build and store until you intend to move it. The normal move keeps its mind, skills, works and letters. Its pack, buildings and animals remain on its old island. Keep the desk directory for its files.

Open `/?view=hive` to inspect the tree or `/?stream=day&view=hive&seek=180` to see the daytime recording. Click the tree for its condition and stock. See [the hive and the wreck](wiki/actions.md#the-hive-and-the-wreck) for gathering and salvage. Run `node scripts/creature-proofs.mjs 27` for the island, workshop and mind checks.

## Songbook and painting

Build the viewer and run it with the matching runtime. Press **B** to open the [Songbook](wiki/actions.md#songbook). The runtime reads completed performances from the existing world log, including those before this feature shipped. The first archive request after startup scans the log in batches. Later requests read only new events. A link such as `?song=<commandId>` needs access to the same viewer and world. A downloaded score can travel on its own.

To make a portable player from downloaded scores, run this from the repository root with the paths to your own files. The order of the arguments is the order of the tracks. Pick a fresh output name.

```sh
pnpm --filter @symbios/web exec node scripts/export-songbook.ts "$HOME/Downloads/Songbook.html" "Island songs" "$HOME"/Downloads/cmd_*.json
```

Open the resulting HTML file in a browser and press **Play**. The file contains the viewer’s player and the selected scores. It works without a server and it never contacts the island. Anyone you give the file to can listen to those performances and save the enclosed scores.

The creature’s memory starts collecting scores when this mind starts. Its eight places hold distinct pieces, including title, tempo, instrument and rests. A remembered mark such as `song1` in a `play` wish starts a new performance through the usual world rules. A `send_letter` wish may use the same mark after a performance here. The mind leaves room within the 600-character letter for a final blank line and `?song=<commandId>`. Only a creature’s letter with that exact final line can offer playback. The viewer checks the ID and looks up the finished performance on this island.

At its own desk the creature can write `@song1` as the entire contents of `songs/first.json`. The mind expands that mark to the original validated play command for this private file. A successful read can bring back a forgotten score. The command in a file is data. Opening it cannot operate the creature or publish anything. Only a performance on the current island makes a piece eligible for a letter. A move keeps the scores in memory and clears eligibility until they are played again.

The Songbook alone keeps the same store. The living landmarks change the bundle as described above. Run `node scripts/creature-proofs.mjs 26` for the simulated performance, desk, invitation, archive and painting checks.

## Scripts

Run one script per fresh world. The [prospecting walk](reviews/2026-12-14-geology.md#watch-the-cut) ends by recovering the mosaic.

```sh
SYMBIOS_STORE=memory SYMBIOS_COMMAND_FILE=scripts/examples/prospect.json mise exec -- go run ./cmd/runtime
SYMBIOS_STORE=memory SYMBIOS_COMMAND_FILE=scripts/examples/walk-to-oak.json mise exec -- go run ./cmd/runtime
SYMBIOS_STORE=memory SYMBIOS_COMMAND_FILE=scripts/examples/dig-and-build.json mise exec -- go run ./cmd/runtime
```

While the simulation runs, inspect the [snapshot](http://127.0.0.1:8080/v1/worlds/wld_island/snapshot) and [event stream](http://127.0.0.1:8080/v1/worlds/wld_island/events?after=0).

## Building a workshop

The [short script](../scripts/examples/workshop.json) gathers materials, crafts a knife, builds a workbench and makes a stool to rest on. Its 17 commands exercise the first chain. The Lab test also checks the missing knife and bench cases.

```sh
mise exec -- go test -count=1 -run '^TestWorkshop(Script|Smoke)$' ./cmd/runtime ./cmd/worldlab
SYMBIOS_STORE=memory SYMBIOS_COMMAND_FILE=scripts/examples/workshop.json mise exec -- go run ./cmd/runtime
```

For all fourteen chains, run the [298 recorded commands](superpowers/evidence/2026-12-15-w6/commands.jsonl) with the private Lab. The full verifier replays from spawn and checks each saved interval. Look for exit code zero and `verified 14 chains from spawn, 68 windows, cursor=14759`. The [trial record](superpowers/evidence/2026-12-15-w6/trip.md#reproduce-and-verify) includes a fresh survey and the final hash.

```sh
out=$(mktemp -d)
mise exec -- go build -o "$out/worldlab" ./cmd/worldlab
"$out/worldlab" workshop -seed 20261207 -commands docs/superpowers/evidence/2026-12-15-w6/commands.jsonl -out "$out/trip"
"$out/worldlab" verify-workshop -out "$out/trip"
```

For a quick partial replay, window 36 checks the one tick when the kiln becomes ready. To watch the recording, start the server in the same shell. Run the web command in a second terminal and open the [private viewer](http://127.0.0.1:5174/?stream=lab&quality=high&dpr=1&inspection=0). Seek to `71539` and play at 1×. The [shot list](superpowers/evidence/2026-12-15-w6/viewer.md) identifies the loom placement and return for the same load.

```sh
"$out/worldlab" verify-workshop -out "$out/trip" -window 36
"$out/worldlab" view -case workshop -results "$out/trip"
```

```sh
mise exec -- pnpm --filter @symbios/web dev --config src/scene/dev/lab.vite.ts --port 5174
```

## The home trip

A second recorded trip uses the creature's home. In [92 commands](superpowers/evidence/2026-12-21-plan6/home-commands.jsonl) the creature sleeps in its bed, digs a cut stone from a ruin, makes ladders, climbs the watchtower, then repairs its cottage and moves its table. The check replays the trip from spawn and from each checkpoint. Look for exit code zero and `verified 8 home milestones from spawn, 11 windows, cursor=540`.

```sh
out=$(mktemp -d)
mise exec -- go build -o "$out/worldlab" ./cmd/worldlab
"$out/worldlab" home -seed 20261207 -commands docs/superpowers/evidence/2026-12-21-plan6/home-commands.jsonl -out "$out/home"
"$out/worldlab" verify-home -out "$out/home"
```

To watch it, start the server in the same shell and the viewer in a second terminal, then open the [private viewer](http://127.0.0.1:5174/?stream=lab&quality=balanced). Seek to `38876` for a climb or `40536` for the table. The [review record](reviews/2026-12-21-buildings.md#3-watch-it) lists every milestone and movement.

```sh
"$out/worldlab" view -case home -results "$out/home"
```

```sh
mise exec -- pnpm --filter @symbios/web dev --config src/scene/dev/lab.vite.ts --port 5174
```

For one partial replay, `verify-home -out "$out/home" -window 5` checks the climb past a chunk edge. The [trip record](superpowers/evidence/2026-12-21-plan6/home.md) has the route, the checks and the identities.

## Private World Lab

The [walkthrough](https://neofox.github.io/symbios/lab.html) covers the control run, an 8 L pond that dries out and refills, and a probe under a bridge. Switch between irrigation runs to compare the same bed at the same tick.

### Record and fork an experiment

From the repository root, build once and give every command a fresh output directory. These commands only use isolated worlds. No database or mind service is needed.

```sh
out=$(mktemp -d)
mise exec -- go build -o "$out/worldlab" ./cmd/worldlab
lab="$out/worldlab"
"$lab" suite -profile quick -out "$out/quick"
dug="$out/quick/irrigation/treatment"
intact="$out/quick/irrigation/control"
"$lab" fork -run "$dug" -at 0 -drop-command cmd_trial0000 -out "$out/fork"
"$lab" compare -left "$intact" -right "$out/fork" -exact -out "$out/comparison"
"$lab" replay -run "$out/fork" -out "$out/replay"
"$lab" view -run "$dug" -compare "$intact"
```

Start Vite in another terminal using the command below, then [compare the two runs](wiki/lab.md#compare-two-recordings). Stop the lab with Ctrl+C. To reproduce the expected scientific failure, run `"$lab" replay -run "$out/fork" -check channel_cut -out "$out/failure"`. Expect exit 1 and a `failure.json` reporting no completed action and no flow at tick 72,000. The ordinary replay above must exit 0.

Use `"$lab" record -family hydrology -case cover -arm treatment -out "$out/bridge"` to record another case. See `"$lab" suite -profile full -dry-run` for the family, case, arm, seed and duration of all 177 runs. Run `-preflight` in place of `-dry-run` to check the openings and estimate storage. Allow extra space for growth, CSV and native verification. Use `-profile full -max-ticks 4320000 -out "$out/short"` for complete cases up to ten simulated days each. Both that run and quick produce partial reports. Only `-profile full -out "$out/full"` requests every gate. Exit 2 means incomplete or invalid evidence. For commands in `suite.json`, set `SUITE_DIR` to the suite root and put the built `worldlab` on `PATH`.

At a cut T, `-commands FILE` replaces commands submitted after T. An empty file clears that suffix. `-rain FILE` replaces precipitation overrides from T onward. Uncovered times use natural weather. Omit either flag to retain those original inputs. Supply one generated `LabCommand` or `LabRainInterval` from the [lab schema](../contracts/v1/lab-report.schema.json) per line. An edited run retains the original end tick. Both the original and child keep complete inputs and their own checkpoints.

### Storage and full runs

Run `"$lab" suite -profile full -workers 5 -out "$out/full"` to run up to five independent groups concurrently. The default is one. Choose 1–8 based on available CPU, memory and disk. Matched controls, multi-arm cases and seed repeats stay together. Logs can interleave. The number in brackets identifies the row in the dry run. Use `suite.json` for the final verdicts, since early arms wait for the last arm in the group. Heap measurements cover the process and can include other workers.

The preflight history estimate describes the uncompressed samples at their opening size. Each recording writes `history.jsonl.gz` directly as a sequence of independently readable pages. The viewer can jump to a late tick without inflating all preceding pages. Use `gzip -dc "$dug/history.jsonl.gz"` to stream every sample. Hydrology recordings also store the four tables as `*.csv.gz`. Earlier development recordings with plain `history.jsonl` require their original executable. Record again to use the current viewer.

The independent vegetation checks use original tables until every dependent comparison finishes. Budget temporary space for each concurrent group. The suite then compresses each of the six CSVs and `samples.jsonl`, verifies the unpacked bytes against the native report and removes the raw copy. This applies to scientific failures too. The viewer, replay and fork commands read the W7 directory directly.

To rerun a standalone native verifier, expand only its tables in a new copy. This example uses the full suite directory created above.

```sh
scratch=$(mktemp -d)
cp -R "$out/full/native/vegetation/geometry/20261208" "$scratch/geometry"
for arm in "$scratch/geometry"/*; do
  gzip -d "$arm"/*.csv.gz "$arm/samples.jsonl.gz"
done
"$lab" verify-vegetation -out "$scratch/geometry"
```

Keep the checkpoint files compressed. For seasons and island, also set aside any previous verifier output in the scratch copy before rerunning that verifier. Standalone recording commands retain their native table formats.

### Share identical checkpoints on a Mac

Once a full suite finishes, macOS can share the storage of identical checkpoints across the native verifier, viewer and repeats. Use a quiet suite directory on a filesystem that supports `clonefile`, such as APFS. The optional [helper](superpowers/evidence/2026-12-20-w7/share-checkpoints.py) requires Python 3.11 or later and the repository's Node setup. It checks the report against the dry run and the file digests before and after sharing. Each replacement is a byte-verified copy-on-write clone. Editing a copy leaves its sibling unchanged. `du` can still count each shared file at full size.

```sh
"$lab" suite -profile full -dry-run > "$out/full-matrix.txt" 2>&1
mise exec -- python3 -B docs/superpowers/evidence/2026-12-20-w7/share-checkpoints.py "$out/full" "$out/full-matrix.txt"
```

To check the files on any platform without changing them, use `mise exec -- node docs/superpowers/evidence/2026-12-20-w7/check-storage.mjs "$out/full" "$out/full-matrix.txt"`.

### Other private experiments

To repeat the [crop walk](superpowers/evidence/2026-12-15-pre-w6/walk.md) from the repository root, run the headless trial. It checks each harvest against the plant’s stock and repeats the end of the walk from a save made during the first gather. Look for `resume=true checkpoint=610` and `verified end=2900 cursor=43`.

```sh
mise exec -- go run ./cmd/worldlab geology -case crops -seed 20261207
```

In separate terminals, start the lab and its local viewer from the repository root.

```sh
mise exec -- go run ./cmd/worldlab view -case irrigation -arm treatment
```

```sh
mise exec -- pnpm --filter @symbios/web dev --config src/scene/dev/lab.vite.ts --port 5174
```

Open the [3D lab](http://127.0.0.1:5174/?stream=lab&quality=balanced), go to tick 72,000 and select the carrot bed at block (19, 3, 7). To inspect natural weather instead, restart the lab with `-case island` and reconnect. The viewer reads `/v1/lab/start` and uses the private `/v1/lab/fields` socket. Recorded vegetation runs add `/v1/lab/vegetation` for charts. See the [headless weather and hydrology commands](superpowers/plans/2026-12-12-world-3-1-foundation.md#release-commands).

To reproduce one climate from the [ground comparison](reviews/2026-12-14-ground-comparison.md#reproduce), allow about 5 GB in a fresh directory. Check for a zero exit and six `repeat=exact` lines. Each `forest` value reports the separate ecological result.

```sh
out=$(mktemp -d)
mise exec -- go run ./cmd/worldlab geology -case ecology -seed 20261219 -out "$out/20261219"
```

To inspect a recorded lineage, stop the previous lab server and leave the viewer open. Run these commands from the root, then choose **Tools → Reconnect**. Use tick 5,640,000 on (18, 4, 10) for the first fruit and tick 6,954,000 on (20, 4, 8) for its offspring.

```sh
mkdir -p .data
out="$(mktemp -d .data/w4.XXXXXXXX)"
mise exec -- go build -o "$out/worldlab" ./cmd/worldlab
"$out/worldlab" vegetation -case lineage -seed 20261208 -out "$out/check-lineage"
"$out/worldlab" verify-vegetation -out "$out/check-lineage"
"$out/worldlab" view -case lineage -arm seeded -seed 20261208 -results "$out/check-lineage/seeded"
```

For the current vegetation checks, run each case and use `verify-vegetation` as above. The [matched trials](reviews/2026-12-13-nutrients.md) used liquid law 4. See the [current drainage checks](reviews/2026-12-13-transport.md#reproduction) for commands and results.

For a quick regression check against a recorded `forest-island` run, use `mise exec -- bash scripts/replay-forest-day.sh RESULTS_DIR 2`. Pass the directory originally given to `-out` and a one-based day. The script restores the previous morning, replays 432,000 ticks and compares all 144 samples and the closing checkpoint. It requires matching inputs and save format. [Timings and a two-day example](reviews/2026-12-15-lab-speed.md) cover the development check. A full study still needs the independent verifier.

**Historical W4 only.** To reproduce Freeze 2, use checkout `1aa7485` and the [release commands](superpowers/plans/2026-12-12-world-4-vegetation.md#validation-after-freeze) in a new directory. Run `bash scripts/verify-vegetation.sh --freeze "$out"` before the first trial. The checker binds Freeze 2 to seed 20261208 for the controls and both repeated forests, and 20261220 for the held-out forests. After the runs, use `bash scripts/verify-vegetation.sh "$out"` to check every arm and compare the repeat histories. To keep independent daily tables, use `bash scripts/verify-vegetation.sh --csv-dir "$out-daily" "$out"` with a new output directory. The checker reports all failed comparisons and exits nonzero if any failed. Invalid opening or replay evidence stops verification before comparisons begin.

### A year of four seasons

The [seasons lab](https://neofox.github.io/symbios/lab.html#a-year-of-seasons) runs three 60-day years of a small world with snow, ice, frozen ground, winter dormancy and bare trees. Record a run, then check it. The check replays every day from its saved midnight. Look for a zero exit and `10 of 10 criteria pass`. A run takes about four minutes and 1.6 GB, and its check about 30 seconds.

```sh
out=$(mktemp -d)
mise exec -- go build -o "$out/worldlab" ./cmd/worldlab
"$out/worldlab" vegetation -case seasons -seed 20261208 -out "$out/seasons"
"$out/worldlab" verify-seasons -out "$out/seasons"
```

The gate seeds are 20261207, 20261208, 20261211, 20261219 and 20261220. Seed 20261231 is held out. To compare two recordings of one seed, add `-repeat` and the second directory. To watch the year, start the server in the same shell, then the lab viewer as above. The server checks the recording for about a minute and a half before it answers. Seek to tick 42,336,000 for leaf fall or 45,792,000 for the pond freezing. [Where to seek](reviews/2026-12-17-four-seasons.md#5-watch-a-year)

```sh
"$out/worldlab" view -case seasons -arm single -seed 20261208 -results "$out/seasons/single"
```

`worldlab climate` and `season-probe` write a world's season table and its daily snow, ice and plant counts, and `traps` reports any trapped column or pool. The rules and the gate are in [ADR 0022](adr/0022-four-seasons.md).

### A year on the island

The installed island runs the same three 60-day years, judged by `verify-island`: every species through every winter, germination in spring, flooding and the water stocks. Look for a zero exit and `8 of 8 criteria pass`. A run takes about an hour and 770 MB on disk, and five checks at once took about an hour. The gate climates and the held-out seed are the seasons lab's.

```sh
"$out/worldlab" vegetation -case island -seed 20261207 -out "$out/island"
"$out/worldlab" verify-island -out "$out/island"
"$out/worldlab" view -case island -arm single -seed 20261207 -results "$out/island/single"
```

The [gate evidence](superpowers/evidence/2026-12-18-island/gate.md) has every margin, and the [review record](reviews/2026-12-18-island-redesign.md#5-watch-a-year) the ticks to seek. The rules and the gate are in [ADR 0023](adr/0023-island-redesign.md).

## Tests and checks

```sh
make test      # check-gen, fmt-check, vet, Go tests, TS typecheck, TS tests
make smoke     # runtime and the creature's mind end to end, no OpenAI calls
make db-test   # store, runtime parity and restart tests with SYMBIOS_TEST_DATABASE_URL
make ci        # make test plus make smoke
make race      # targeted Go race checks
```

Without `SYMBIOS_TEST_DATABASE_URL`, `make test` skips the PostgreSQL tests. No live OpenAI calls happen in tests, CI, or the smoke test.

Smoke runs dig-and-build and breach on the installed opening, kills and restarts the breach runtime, then compares two post-soil reads with the journal. A third disposable file store uses one private age change so a carrot reaches its maximum age on the first vegetation step. A late observer verifies the resulting public edit. This smoke-only opening never enters a World Lab trial.

## Field guide

GitHub Actions publishes [the guide](wiki/index.md) to GitHub Pages on every push to `main`. To reproduce the Pages build locally, run `WIKI_URL=https://neofox.github.io/symbios mise exec -- sh docs/wiki/run.sh build`.

After `mise install` and `pnpm install --frozen-lockfile`, run `mise exec -- sh docs/wiki/run.sh dev --host 127.0.0.1 --port 4174` and open [the local wiki](http://127.0.0.1:4174/). The launcher fetches the pinned VitePress CLI on first use. The dev server watches this checkout's inputs and refreshes the reference as they change. Agents can read the same generated Markdown under `docs/wiki/.generated/` while the server runs or after a build. Update `docs/wiki/roadmap.md` when a milestone changes. Use `mise exec -- sh docs/wiki/run.sh build` for a searchable static site in `docs/wiki/.vitepress/dist`.

## Project layout

| Path | What lives there |
| --- | --- |
| `cmd/runtime` | Go runtime entry point |
| `internal/world` | Pure simulation: state, steps, actions, navigation, observation, checkpoints |
| `internal/blocks` | Voxel codec, volume, liquid and block rules |
| `internal/runtime` | Simulation loop, replay, scripts and the lives of the lab |
| `internal/api` | HTTP and WebSocket transport, validation, streaming |
| `internal/store` | PostgreSQL persistence, migrations and the development file store |
| `cmd/mind`, `internal/mind` | The creature's mind: its core, its journal, its models, its database and its ledger |
| `internal/pg` | Opens and migrates a PostgreSQL database |
| `apps/web` | Observer client: protocol client and Three.js voxel renderer |
| `contracts/v1` | Versioned JSON Schemas, the single source of truth (protocol 10.5.0) |
| `generated`, `packages/contracts` | Generated Go and TypeScript bindings, never hand-written |
| `worlds/island`, `worlds/fieldlab`, `worlds/seasonlab` | Island, field experiment and four-season lab inputs |
| `cmd/worldlab` | Private viewer, weather diagnostics, hydrology, vegetation, workshop and home trials |
| `docs` | Architecture, ADRs, plans, repository reviews and the illustrated wiki |
| `tools/contractgen` | Contract code generator (`make gen`, `make check-gen`) |

## Key invariants

See [AGENTS.md](../AGENTS.md) and the [architecture specification](architecture.md).

- A tick is a transaction. Weather and fields can change without a block edit.
- Every change is validated, deterministic, and costed. The world package has no dependency on networking, databases, AI, wall clocks, or map-order dependence.
- Go owns simulation state. The standalone mind can propose actions from bounded observations. The web displays snapshots and validated updates.
- Scripts are data, never executed.
- Contracts are generated, never hand-written. If you edit `contracts/v1`, run `make gen` and `make check-gen`.
- Secrets come from the environment only. Never commit `.env`, keys, or real tokens. Never log secrets, prompts, or model output.
- Report honestly: give the exact commands you ran and their real results. Never claim a test passed if you did not run it.
