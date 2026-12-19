# W2.2 review · The island redesign

**Status · 19 December 2026. W2.2 is complete.** On the `island-redesign` branch,
candidate 3 (`82f0cff`) recorded three 60-day years of the installed
island on each gate climate, and `worldlab verify-island` exited zero on
all five. A second recording of 20261207 matched all 181 checkpoints. All
14 species lived through every year, the annuals and the mushroom came
back from seed each spring, no perennial died of cold, and flooding never
covered more than 2 of 157,512 counted beds. The held-out climate,
20261231, run once from the same binary, also passes 8 of 8.

On 19 December Jérôme approved the look of a year on the island, the
gate as recorded and the merge (section 6). The final whole-branch review
approved the branch with no critical finding, and its fix wave is
`f575f42`. The rules, the gate as encoded and every ruling with its cost
if wrong are in [ADR 0023](../adr/0023-island-redesign.md).

**Start with an empty store.** Protocol 9.2.0, block format 3 and
checkpoint 19 with 17 sections. All phases are zero at 100 ms per tick.
In order, the laws and periods in ticks are weather 2/3000, rain 3/5,
soil 6/3000, liquids 10/5, vegetation 5/3000, resources 1/1, workshop
1/1 and actions 8/1.

## 1. What changed

- **A new island.** Same places, new shapes. No column or pool is
  trapped, every slope steps down to the sea or a channel, and annuals
  and mushrooms grow on terraces that dry in spring. The island has the
  seasons lab's climate with winter on, the seasons lab's species values,
  the plum as species 14 and a spill head of 125 mm. The home is a
  drained yard at 6.5 m with a tilled bed on the kitchen knoll.
- **Baseflow** (soil law 6). Groundwater drains through side faces into
  channels, lakes and the sea.
- **The runoff router** (soil law 6). A full column at a riser's foot
  drains on its own walk instead of becoming a pool.
- **Transpiration** (vegetation law 5). Canopies draw water beyond growth
  demand, with warmth and light, and never below the zone's stop.
- **Land sheets** (liquids law 10). A one-layer body on ground that was
  dry at the opening pours with no spill head.
- **The W2.1 check** judges finite water on year means.
- **`verify-island`**, the island's gate, and the `island` vegetation
  case.
- **Re-recorded:** every island pin, the stream fixtures, the example
  scripts, the W6 trip, the crops walk and the smoke test.

## 2. Five climates and a held-out one

| Climate | Record | `verify-island` | Final hash |
| --- | --- | --- | --- |
| 20261207 | 0, 3,357 s | 0, 8/8, with `-repeat`: 181/181 checkpoints equal | `696db277…dd7589` |
| 20261208 | 0, 3,359 s | 0, 8/8 | `19038bdc…5c14c0` |
| 20261211 | 0, 3,359 s | 0, 8/8 | `32713b6b…d0c572` |
| 20261219 | 0, 3,329 s | 0, 8/8 | `971fd1dc…b2e7f4` |
| 20261220 | 0, 3,339 s | 0, 8/8 | `024a2f45…7b4913` |
| 20261231, held out | 0, 3,036 s | 0, 8/8, run once | `048c0166…c6c357` |

The five gate recordings and the repeat ran at once from a pinned
`git archive` of `82f0cff`, each at most 576 MB resident and 755–783 MB
on disk. The held-out recording ran later from the same binary. Every check replayed
all 180 days from their midnight checkpoints and matched. The
[gate evidence](../superpowers/evidence/2026-12-18-island/gate.md) has the
commands, the binary's hash and every margin. Since `82f0cff` the branch
has changed only Go comments, the viewer's falls, the workshop viewer
check's pinned ticks and cameras, and docs and media.

Over the five climates, years 2 and 3:

- **Seasons,** per region. Mean air 11.3–11.4 °C in spring, 24.8–24.9 °C
  in summer, 10.1–10.3 °C in autumn and −3.4 to −3.2 °C in winter. Summer
  afternoons 29.0–29.6 °C. Each winter had 14–15 days below 0 °C.
- **Precipitation,** per region, years 2 and 3 pooled. Summer took
  5.3–11.6% of the year, autumn 41.3–53.0%, and winter's was 91.4–98.5%
  snow. A year brought 842–1,049 mm on average.
- **Species.** Every species kept plants or seeds on every daily sample.
  The fewest living perennials at a year's end were 11 oaks, at the end
  of day 59 on 20261219. Each annual and the mushroom germinated 23–85
  times in each spring of years 2 and 3, spread at least 94 m apart, and
  every species fruited in years 2 and 3.
- **Winter.** No perennial died of cold, starved while dormant or starved
  on a winter day.
- **Thriving.** Berry bushes are the lowest species on every climate,
  keeping 0.73–0.89 of their day-119 adults at day 179, against 0.5.
- **Flooding.** At most 2 of 157,512 counted beds flooded at any of the
  four samples a day. The longest run was 4 samples, a day at most.
- **Stocks.** Soil water per region moved +9.0% at most (northwest,
  20261208) and −7.8% at least (southwest, 20261219), against ±10%.
  Groundwater moved −3.6% to +5.1%, nutrients under 1%, and the pond, lake
  and sea year means 0 mm.

**Thin margins.** Soil water per region is the closest gated measure. The
berry ratio on 20261208 is 0.73 against 0.5.

**The held-out climate.** 20261231 ran once, after the five gate
climates passed, from the same binary, and was never tuned against. It
passes 8 of 8. Its thinnest margins are soil water −6.4% in the southeast
and berry adults 0.87. Flooding peaked at 2 beds, and the longest run was
2 samples, at four samples a day. Summer drying fails as on the gate
climates (6.1–14.6% by region), and 385 awake perennial sprouts starved
outside winter in year 3, above the gate climates' 270–324
([gate](../superpowers/evidence/2026-12-18-island/gate.md#held-out-climate-20261231)).

**Reported, not gated.**
- **Summer drying fails** in every region of every gate climate: 6.4–19.4%
  of open bed-days below 200‰ at noon, against W2.1's under 5%, and
  14.9–19.4% in each climate's driest region. At least
  78.3% of bed-days sit in 200–900‰, against 60%. More than half the dry
  bed-noons are the upper beds of stepped patches, a known limit of soil
  law 6 ([where the island dries](../superpowers/evidence/2026-12-18-island/gate.md#where-the-island-dries-in-summer)).
  Jérôme ruled on 19 December that item 2 gates temperature and
  precipitation only.
- Snow, ice and frozen ground pass on all five climates.
- Annuals die in the cold by design, 15–117 a year, and mushrooms 2–29.
- Awake perennial sprouts starve outside winter, 270–324 per climate in
  year 3, nearly all under shade. Candidate 1 also lost sprouts to flood;
  candidate 3 lost none.
- Transpiration took 1.1–1.5% of the rain and snow in year 2 and
  1.9–2.2% in year 3. Baseflow carried 224–263 m³ a year into pools.

## 3. The re-recorded island

- **The W6 trip.** All fourteen chains verify on the re-scouted route:
  298 commands from spawn, 68 saved intervals, `verify-workshop` exit 0
  with cursor 14,575 and hash `715b8fd2…f74f46f`. A fresh survey built at
  `863558d` regenerated the committed `commands.jsonl` byte for byte. The
  trip now ends on day 16.7, in summer: the sown crops mature on day 14.1
  and the oak's sap comes on day 15.2–16.2
  ([trip](../superpowers/evidence/2026-12-15-w6/trip.md)).
- **The crops walk** gathers the same six ingredients, all held by tick
  2,831, north of home
  ([walk](../superpowers/evidence/2026-12-15-pre-w6/walk.md)).
- **The example scripts** (oak walk, dig and build, breach, prospect,
  workshop) were re-scouted, and `make smoke` runs the workshop and the
  breach.
- **The W2.1 seasons gate** passes on its five seeds under the new laws
  and the year-mean finite-water check, 10 of 10 each
  ([calibration](../superpowers/evidence/2026-12-18-island/calibration.md#the-w21-gate-under-the-year-mean-check-19-dec)).
  Its held-out seed was spent in that batch; it is the seasons lab's, not
  the island's.

## 4. Release checks

These ran with the `mise.toml` toolchain on darwin/arm64 and no OpenAI key.
Each names the commit it ran at.

At `f575f42`, the final review's fix wave (later commits change docs
only):

- **`make test`** exited zero in 264 s: 573 contract, 63 Mind and 639 web
  tests, and the Go tests. The Postgres tests were **skipped**: no
  database URL was set.
- **`make smoke`** passed its 51 checks in 84 s, using the rule-based mind:
  the breach, a kill -9 mid-drain and restart, the workshop and the
  vegetation stages.
- **`make race`** exited zero in 189 s: the store packages and the
  targeted runtime, API, world and World Lab tests. The Postgres store
  tests were **skipped**.
- **The workshop viewer check** (`check-workshop.ts`) exited zero in 117 s
  against the re-scouted trial. The final review found it recomputed the
  drawn world's fingerprint without snow, so at the kiln's ready tick it
  could not compare the clients' store fingerprints. It now hashes the
  snow and asserts that both clients agree on `1c05eda011d3a44d`
  ([record](../superpowers/evidence/2026-12-15-w6/viewer.md)). The
  restored client opened tick 72,160 from a full download, and a store
  refuses a download whose recomputed world fingerprint, snow included,
  differs from the one the kernel sent, so both clients agree with the
  kernel too.

Earlier, on the same Go behaviour:

- `make test`, `make smoke` and `make race` also exited zero at
  `1a8c965`, the docs head before the fix wave.
- The workshop viewer check's first run on the re-scouted trip exited zero
  in 155 s. The wiki's workshop film and three stills come from that run.
- **`verify-workshop`** exited zero on the re-scouted trip, and the
  survey regenerated `commands.jsonl` byte for byte at `863558d`.
- **`sh docs/wiki/run.sh build`** exited zero.

Since `82f0cff`, where the island gate ran, the changes under
`internal/world` and `cmd/worldlab` are comments only.

**The plan's review focus, as covered on this branch:**

- **A dig breaches the new terrain:** covered for pool banks (the breach
  pins in `cmd/runtime` and `make smoke`). No test digs a pit on open
  ground and checks that it never floods a flat.
- **The spring start:** covered by the re-scouted W6 trip and its
  `verify-workshop` run.
- **A restart mid-winter on the island:** covered by `verify-island`'s day
  replays from mid-winter checkpoints and the repeat recording.
- **A creature on a frozen pond at the thaw:** covered by the W2.1
  cleanup's A2 tests.
- **Viewer load:** covered for the opening export only
  (`internal/blocks/island_test.go`: 383,294 bytes gzipped, decode and
  validate in about 80 ms). Nothing measures loading or meshing with a
  year of snow.

**With Postgres**, at `01debae` (docs only after `f575f42`), on a local
PostgreSQL 18.7 with `SYMBIOS_TEST_DATABASE_REQUIRED=1`, so no Postgres
test could skip:

- **`make ci`** exited zero in 339 s: `make test` (573 contract, 63 Mind
  and 639 web tests, the Go tests with the Postgres ones, and the island
  export timing test on its own) and `make smoke` (PASS).
- **`make db-test`** exited zero in 92 s: `internal/store`,
  `internal/store/filelog`, `internal/runtime` and `cmd/runtime`.
- **`make race`** exited zero in 197 s at `41b653b`, with the Postgres
  store tests run, not skipped.

**The viewer, opened by Claude** at `2ea1371` on the candidate 3
recording of 20261207, with the commands of section 5: it loaded with no
console errors or warnings, and each seek settled in about 2 s. At
27,972,000 (day 65) 10,197 patches carried snow; at 41,364,000 (day 96)
none; at 45,684,000 (day 106) no pool was frozen and at 46,116,000 all 33
were, as the table in section 5 says. From the island bookmark at the
noon of day 107, open ground is white, the pines green beside bare
broadleaf crowns, and the pond and the lake iced. The viewer opens on a
close-up of the southeast path, where snowy ground reads blue-grey. This
is a load check only; the look is yours to judge.

## 5. Watch a year

The candidate 3 recording of 20261207 is at
`~/symbios-lab/island/c3-20261207`. To make a new one (about an hour and
770 MB):

```sh
go run ./cmd/worldlab vegetation -case island -seed 20261207 -out <new dir>
```

Start the lab server. It checks the recording before it answers; with a
build of `0217740` it answered in under 40 seconds:

```sh
go run ./cmd/worldlab view -case island -arm single -seed 20261207 -results ~/symbios-lab/island/c3-20261207/single
```

In another terminal, start the viewer:

```sh
pnpm --filter @symbios/web dev --config src/scene/dev/lab.vite.ts --port 5174
```

Open `http://127.0.0.1:5174/?stream=lab&quality=balanced`. Enter a tick
under **Go to tick**, then play. A day is 12 hours at 1×, so at **600×** it
takes 72 seconds and at **7200×** about six, if the server keeps up.

The island's clock opens at 06:00, so **day d starts at tick
d × 432,000 − 108,000** and its noon is at d × 432,000 + 108,000. These
seeks are in year 2. The counts come from the recording's own midnights
(`island-verify/repeat.csv`) and rain from its water budget
(`single/budgets.csv`):

| Go to tick | Day | What to watch | Source |
| --- | --- | --- | --- |
| 27,972,000 | 65, spring day 5 | The snow melts. Every counted bed is white at this midnight, half by the next and none a day later. | `repeat.csv`: open snow beds 157,512 → 79,196 → 0 |
| 28,404,000 | 66, spring day 6 | The trees leaf out. 5,072 plants are dormant at this midnight, 2,552 at the next and none by day 68. | `repeat.csv`: dormant plants |
| 36,396,000 | 84, summer day 9, noon | The summer dry. After ten days of 16–180 m³ of rain a day, the soil holds its least water, 1,766 m³ at the end of this day, against 3,833 m³ in early spring. | `budgets.csv`: rain, `water_soilMl` |
| 41,364,000 | 96, autumn day 6 | Autumn rain: 2,949 m³ in this day, one of ten days of 1,704–3,080 m³ (days 93–102). At most 2 counted beds flood at any sample of those days. | `budgets.csv`; `island-verify/flooding.csv` |
| 42,228,000 | 98, autumn day 8 | The broadleaf trees go bare. None is dormant at this midnight and 7,919 plants are by the next. The pines stay green. | `repeat.csv`: dormant plants |
| 44,388,000 | 103, autumn day 13 | The first snow. 442 m³ falls as snow this day; 117,060 counted beds are white by the next midnight and all 157,512 a day later. | `budgets.csv`; `repeat.csv` |
| 45,684,000 | 106, winter day 1 | The ice. No pool is frozen at this midnight; all 33 are by the next, and they stay frozen until spring. | `repeat.csv`: frozen pools |

Look for snow on open ground, ice on the pond and the lake, bare
broadleaf crowns beside green pines, and the annual terraces greening in
spring with no standing water.

## 6. Sign-off for Jérôme

**Approved on 19 December 2026:** the look, the gate and the merge ("Yup
do that pls"), after the hand-off listed below and the release checks of
section 4.

**The look.** Watch a year (section 5). Two look follow-ups are known:
the two short straight rills to the south beach, and the camera bookmarks,
which were moved to the new places but not reviewed in a browser. The
wiki's island media (places, the day and year films, the flats) still
show the old island and are labelled so. The workshop film and stills
and a new top-down map show the redesigned island.

**The gate.** The criteria are Claude's proposal, with your rulings of
18–19 December applied. Approve or change:
- the criteria as encoded, and the narrowing rulings in
  [ADR 0023](../adr/0023-island-redesign.md#the-gate);
- summer drying reported, not gated, as a known limit of soil law 6;
- the held-out result: 20261231 passes 8 of 8 (section 2).

**The rulings and limits** in ADR 0023, in particular:
- the W6 trip now ends on day 16.7, in summer, with sap from day 15.2–16.2
  against the design's "about day 14", and the tilled bed's west cell as
  the drought canary;
- the iron stop 122.7 m from spawn against an aim of about 100 m;
- the viewer guesses land sheets from body IDs instead of a contract flag;
- the constants kept at their starting values, with transpiration near 2%
  of rain and snow.

**The merge.** The final whole-branch review approved the branch with no
critical finding; its fixes are in `f575f42`. `make ci` with Postgres,
`make db-test`, `make race` and `make smoke` pass (section 4). W2.1, four
seasons, is already on `origin/main` (`373090f`), and `main` has nothing
the branch lacks, so the merge is a fast-forward of the island's commits.
`main` publishes the field guide to GitHub Pages, so the merge also puts
the island's wiki pages live, with the old island's media labelled as
such.

## 7. Reproduce

The [gate evidence](../superpowers/evidence/2026-12-18-island/gate.md#what-ran)
has the exact commands. In short:

```sh
go build -o /tmp/worldlab ./cmd/worldlab
/tmp/worldlab vegetation -case island -seed 20261208 -out <new dir>
/tmp/worldlab verify-island -out <dir>
```

Only a zero exit counts. A second recording of the same seed can be
compared with `verify-island -out <dir> -repeat <second dir>`. A check
replays the days in parallel. Five checks at once took about an hour.
