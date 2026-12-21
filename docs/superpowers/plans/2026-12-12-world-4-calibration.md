# W4 vegetation calibration and validation commitments

> **21 December 2026.** Jérôme closed W4 with the gate narrowed to the installed island. The basin commitments below were never met and no longer count. [World-first record](2026-12-10-world-first.md#w4--vegetation-lifecycle-one-species-first).

This record accompanies [Task 21 and the validation procedure](2026-12-12-world-4-vegetation.md). The pilot used **20261211 only**. The validation design uses **20261207** for each short case and for two fresh, independent runs on each reference layout, then **20261219** once on each layout. Only opening data for the validation seeds was constructed. No validation clock advanced during calibration.

**Candidate** — profiles and measured build `0f559c3`, browser proof `09aff0a` and `353a974`, observations and case definitions `bb8a3d2`, generated fixture `9d23aa9`, independent verifier `c19a8e0`, `ba482b2` and review corrections `4c7b824`, `2c658ed`, `2f43b40`, basin opening `32fb34f` and external grove stands `e935e90`. The plan ledger names the commit containing this document. Validation may start only after the independent freeze review and both records agree.

## Gates fixed before validation

One day lasts 43,200,000 simulated ms or 432,000 ticks at 100 ms. Each year is 60 days. Three years run to tick **77,760,000**, including **25,921** regular samples every 3,000 ticks from zero. The grove runs through **77,760,181**. Every tick runs, including all rain, drought, cold and flood intervals. The observation calendar adds action, trace and comparison ticks. A short diagnostic never qualifies.

The schedule is weather 1 / 3,000, rain 2 / 5, soil 2 / 3,000, liquids 4 / 5, vegetation 1 / 3,000 and actions 3 / 1, each at phase zero. These are law versions and tick periods. Protocol 6.0.0, checkpoint 11 and block format 2 apply throughout.

| Scope | Requirement |
| --- | --- |
| Every arm | Match the opening bundle, roster, command history, forcing, schedule, comparison ticks, input and run digests. Require complete canonical rows including zeros, all checkpoints, generated-contract validation, correct terminal status and inventory, unique owners, full support height and every transfer. Zero water residual in mL and µL, zero soil, total nutrient and biomass residuals at each check. Any technical saturation, unobserved transfer, missing transition, forced respawn, failed restore, truncation or replay drift fails. Ecological obstruction and loss still count. |
| Lineage | One known carrot seed, every stage, fertile traced descendant off the parent bed, failed seed and litter return within 60 days. Identical state, semantic events and canonical ecology series with tracing off. No birth without seeds. The dry comparison must show drought. |
| Competition and geometry | Ten days. Verify grant shortfalls in paired scarce water and nutrient plots and their ID reversals, isolated shade and denied growth. Require identical first establishment time and closing vegetation budget for the translated and rotated trial. One survivor of two competing seeds at first establishment, a later lower-bed recruit under the removed deck, two excavated seeds in burial, off-map loss at the edge, no spontaneous birth in the bare plot. |
| Products | All 21 products across eligible, immature, depleted, inventory-full and untouched arms. One real matching inventory credit and reserve debit per yield. Reject incorrect action histories and selectors. Taking the seed crop must remove the matched later release. |
| Grove `both` and each forest | First fresh pioneer in the fixed gap by day 30 and fresh tree ID by day 90. The living tree crown **union** must cover ≥16 of 64 eligible faces for ten consecutive daily samples ending by day 150. Each qualifying day requires a contribution from a tree newly rooted inside the gap. Also measure that subset’s union separately. No credit just for opening overhang. |
| Dominance | A pioneer group over half the nonzero live gap biomass for five consecutive daily samples, followed by the tree group over half for five consecutive days. A tie or empty day breaks a streak. Count whole plants by their support, include prepaid crop, exclude dormant seeds, litter and withered owners. Shrub and berry are pioneers. Oak, pine, birch, maple, round, apple and plum are trees. Other species remain in the denominator. |
| Grove controls | All arms start the recovery clock after successful clearance at tick 181. In `both`, the first gap pioneer must germinate strictly before the first gap tree. A tie fails even when later biomass majorities occur in order. The bank and parents arms must each recruit a fresh tree in the gap. Neither source means zero births everywhere. Require fewer gap recruits under flood or ≥10 additional flooded days versus `both`. A flooded day has at least 32 gap faces at ≥125 mm depth. |
| Global forest diversity | At least two species must each have a living established child observed together with its parent and ≥3 independently established offspring at both year 2 and year 3 ends. Established means a traced post-opening recruit at young, mature or fruiting stage with its own occupied support. At least two species must each hold ≥5% of global live mass on ≥30 of days 121–180. Keep all extinctions, immigration and temporary reversals visible. |
| Repetition | Compare independent runs of 20261207 byte-for-byte for canonical series, ordered semantic event digest, comparison checkpoints and final state hashes. Each repeat and each held-out run must independently pass its gates. No averaging away failures. A failed freeze requires a new record and an unused validation seed before any recalibration. |
| Work and performance | Equal active work under unchanged local conditions on 1× and 4× area, no quiet-tick growth scans, no per-tick history retained in the kernel and no new roots for landmarks. On the same host require island headless throughput ≥50% of W3.1 and peak RSS and checkpoint bytes each ≤2× W3.1. Require warm balanced 1440 × 900 p95 frame interval ≤33.3 ms. |

`worldlab verify-vegetation -out DIR -csv NEW_FILE` independently checks a complete arm matrix and optionally emits daily CSV. A successful exit is essential, since a diagnostic failure may leave a partial CSV. The verifier checks the opening checkpoint and the full comparison index before reading samples. It streams the sampled budgets and receipts, reconstructs seed ordinals through merge and remap, checks the next unused scenery ID against opening props, and matches restored owners, crop, soil and surface observations. Gap area comes from radius disks, positive shade, living crown height and exposed solid soil. A solid roof blocks coverage. Water above the highest soil face does not itself erase a crown. The verifier rechecks local occupancy against each selected support. Every viable release must drop from fruit height through an open column onto the first solid support, inside the volume, with a soil material allowed by the species. A nonzero seed trajectory can hit a cliff immediately. The verifier accepts a return to the launch column only at the original support with an adjacent solid in reach at the restored launch height. Open air, the map boundary and a different support height never certify such a return. The verifier separately counts every arrival against 64 seeds and 16 live cohorts per support and 1,024 seeds per W3 patch. Patches are four columns square in signed absolute block coordinates, including all support heights. Cohorts group by support, species and release tick, and opening lots additionally by age. Removing the last member frees the cohort slot. A merge or ordinal remap cannot add another cohort. Daily samples use exact whole-day ticks, offset by 181 in the grove.

In the daily CSV, `living` and `mass` are per species. Divide by `totalMass` only when positive. `richness` is the number of species with live stems. `births`, `immigrants` and `extinctions` are cumulative. An immigrant germinates locally from a parent rooted outside the region. A loss to zero is counted at the first compared tick after positive occupancy, even when recolonization occurs before the next daily row. The grove clearance itself therefore appears in local losses. `establishedGlobal`, `overlapGlobal` and `globalShareDays` belong to that species worldwide. Gap mass, face counts and consecutive-day counters repeat on each species row for the same arm and day. `treeDays` starts only after the qualifying pioneer streak. The daily reader retains full zero rows. File digests detect accidental replacement. Authenticating a run to a third party would also require a trusted external copy of those digests.

## Calibration history

All changes were opening data or shared catalog parameters under the approved bounds. No natural reference weather was pinned. Neither reference received commands, an actor, a seeded gap, selective help or terrain editing. The island keeps its installed geometry and original founders. All controls use the same ecological laws. Diagnostic roots below are under `.data/`. Their receipts remain separate from the final matrix. In `w4.nLnCGksJ`, `w4.W9mctMUy`, `w4.de9riCuC` and the superseded `w4.NZwidNOc/pilot-grove`, superseded non-island CSV and JSONL files over 1 MiB now have a `.gz` suffix and the original file hashes are in `compressed.sha256`. The calibration scripts used 432,000-tick diagnostic samples where indicated, with budget and transfer recording at every vegetation interval.

| Pilot observations | Decision and retained evidence |
| --- | --- |
| Starting point `0d2c37a` | In `w4.ZdGApbYx` the basin stand lost all live plants by day 38 and ended without seed or litter. The sealed flat grove accumulated 4,626 mm of water by day 180. Its brief early trees could not support sustained recovery. The initial island recorded 4,912 waterlogging deaths. Its 1,236 living plants across nine species at opening fell to 45 at year one, then 15 shrubs at year two and six shrubs at year three, with final biomass 129. In `w4/task-19-checks/lineage-steady` four hours/day of 1 mm/h rain left the annual unable to complete the required fertile succession. |
| First adjustment | `w4.WjBKLY1x` used the perennial suitability, stage durations and stress tolerance below, with production 30 for pioneers and 24 for trees, half nutrient demand including oak. The carrot retained 45-day seed viability. Five hours/day of 1 mm/h rain produced a fertile child but left two dormant seeds with no observed expiry. The grove’s external oak moved from x=20 to x=22 to separate adjacent crowns. The sealed plot still lost its stand. The southern basin stand at z=29 failed opening validation and moved to z=28. `w4.KS9vIe82` retained 10 pines, 13 birches and 12 shrubs and observed 222 births, but the selected lower gap did not recruit a tree. |
| Second adjustment | `w4.gNg9MFdt` halved carrot viability to 22.5 days, raised tree production to 32, reduced pioneer production to 24 and restored oak demand to 4 units/day. The tracked carrot child fruited on a new bed and seven seeds expired. The grove had only four consecutive pioneer days. Relocating the western stand to a floodplain removed the eligible basin window. A western margin at z=10 in `w4.4enQeG9E` had tree dominance without sustained pioneers. |
| Third adjustment | `w4.yyOHDuw6` used final pioneer production 27. The grove first held pioneer dominance for six days, with trees ahead from day seven, but still submerged later. The western basin shrub at z=8 left no eligible window. `w4.t8K20XhK` used z=9 and birch z=13, yielding pioneers alone in the gap. `w4.5fsUUvqO` used birch z=10 and pine z=13, which doubled shade on nearby trees. `w4.OJHhXBbK` moved pine to z=15 and tested birch opening progress 500‰. Trees dominated too early. `w4.1ZInRiVh` used 100‰ for that birch stand, and observed both sustained majorities and repeated local loss. |
| Common downstream boundary | The grove has the same downstream sea receiver at x=31 in every arm. The flood arm adds a basin rim, initial pool and full groundwater. A shrub initially overlapped the stone rim at x=18, so the external shrubs moved to x=19 across all source arms. `w4.ZWagiLqz` verified startup. `w4.1ZInRiVh` observed recovery without late universal submergence in the open control. |
| Opening reference rule | The old count-only ranking in `w4.W9mctMUy` selected island (192,27,144), with a single distant pine and three shrub sources. Its early releases missed the gap. Before the final pilot, `w4.RNw7w44m` compared opening geometry only. The same source and tie-break rule below now applies on both layouts. |
| Scale control | The 32×32 and 64×64 plots straddled different climate seams, changing owner, population and transfer history. The final 64×64 and 128×128 plots use the same side of each seam. The 24×24 soil core stays fixed. `w4.nLnCGksJ/pilot-scale` is the failed match. `w4.nLnCGksJ/matched-scale` is the corrected pilot. |
| Seed bank limit | At tick 30,975,000 in `w4.W9mctMUy`, a shrub seed from `scn_010465` reached (346,52,68). That bed already held 20 seeds across 16 cohorts. The limit is technical, so the island failed. The full run recorded 1,132 refusals. The revised gap in `w4.nLnCGksJ` did not change the laws or the seed bank. At diagnosis, counts of live cohorts per species at one support reached 16 for shrub, five for apple, four for birch, pine and round, three for maple, two for oak and one for berry. Counting only the past 37.5 days brought the observed shrub peak to 13. This is a retrospective estimate. |
| Pioneer viability and release | `0324fce` shortened seed viability from 75 to 37.5 days and restored the original three-day fruiting period for shrub and berry across every layout. No capacity changed. The full rerun in `w4.de9riCuC` gave its first basin gap tree at 5,610,000 and shrub at 7,002,000. Trees led throughout occupancy. The independent verifier rejected this arm despite 155 days of canopy and two species above 5% biomass throughout year three. |
| Basin opening | In `w4.Wg1KOuqG` the two shrubs on the western terrace began halfway through fruiting, taking them back to an approximately 18-hour opening delay. They had begun at 950‰ of the preceding mature stage. This changed the timing of the first seed crop on that terrace. Days 3–19 had pioneer majorities followed by trees. The final basin pilot uses this opening. |
| Second refusal | The three-day fruiting profile in `w4.de9riCuC` reached 16 shrub cohorts again at tick 37,755,000 on (356,52,64). The next technical refusal there was a shrub seed from `scn_007982` at tick 41,133,000. The full run had eight refusals. Tree biomass dominated the selected gap throughout days 13–180. The adjusted basin had passed independently, but this disqualified the candidate. |
| Intermediate duration | The island-only diagnostic `w4.5zqQ6K5V/diag` used a common fruiting period of 27 hours (2.25 days) for shrub and berry, keeping the same fixed gap. A tree germinated in the gap at 5,190,000 and a shrub at 7,392,000. Trees led every day from 13 to 180. Even 156 days of canopy did not compensate for the missing pioneer interval. The run reached 16 concurrent shrub cohorts on one support at 65,052,000 but refused none. Its first verifier stopped at 1,944,000 on a cliff-clipped seed return. The corrected verifier `ba482b2` restored the full history and failed this trial on dominance. |
| Full mature interval and smaller pioneer crops | `w4.NZwidNOc` retained three days of pioneer fruiting. It restored the authored 96-hour mature tree interval before fruiting to delay first tree dispersal. It also reduced shrub and berry crops from five to three seeds after the measured cohort pressure. Each seed still requires two mass and one nutrient unit. Either harvest or dispersal consumes the same prepaid stock. The combined trial measures the two changes together. It does not isolate the effect of either change. |
| Grove parent obstruction | `w4.NZwidNOc/pilot-grove` failed the parent-only gate. Two external oaks at 800‰ mature first released on tick 2,994,000. Their stand and descendants released 58 seeds but only one reached the gap, on (13,4,16) at 11,253,000. It expired at 63,093,000. Across 240 restored observations while that lot was present, 236 had accumulated enough suitable time. At all 240 a neighboring shrub intersected the oak sprout footprint. Empty support alone did not mean room to grow. |
| Earlier and denser parent stands | `w4.NZwidNOc/earlier` tried a 900‰ mature opening to restore the shorter pre-fruiting wait. First oak release at 2,166,000, two landings, no recruits. `w4.NZwidNOc/north` restored 800‰ and mirrored the east oak pair to the north. Thirteen reached the gap, none before tick 27,600,000. None established. |
| Disturbance beside fruiting parents | In `w4.NZwidNOc/fruiting` all four external oak parents began 500‰ through fruiting. Their first release at tick 648,000 came well after both clearances. The stand and descendants released 148 oak seeds, with 17 gap landings and one germination. The same starting conditions apply to every arm with parents. The bank-only and neither-source openings remained byte-identical. |

### Final shared profiles

These changes are relative to the starting data at `0d2c37a`. Moisture, light and thermal bands apply to every stage of the family. The same approved ±100‰ suitability and ±4 °C bounds apply at all stages. All rate and duration adjustments lie within ½–2×. No branch in the laws recognizes any species, date, layout or population for this calibration.

| Family | Moisture ‰, temperature °C, minimum light ‰ | Seed / sprout / young / mature / fruiting duration in simulated hours | Production, active nutrients per day | Stress at zero condition |
| --- | --- | --- | --- | --- |
| Shrub and berry | 80–1000, 2–36, 200 | 3 / 12 / 18 / 18 / 36 | 27, 3 | 48 h |
| All trees | 50–1000, 0–34, 80 | 12 / 18 / 54 / 96 / 36 | 32, 2 except oak 4 | 48 h |

Carrot viability alone changed among annual and fungal profiles, from 1,944,000,000 to 972,000,000 ms. Shrub and berry viability changed from 3,240,000,000 to 1,620,000,000 ms. Tree seed viability and tree seed count, water demand, geometry, release radius, nutrient and mass costs, maintenance, canopy shade and maximum ages remained as authored. The complete profiles, stage costs and founder lists are the manifest bytes identified below.

- `worlds/fieldlab/manifest.json` SHA-256 `e5d9118b284a006808551e967538cdad34eaf0c21c1c27ad64febf85000eb960`.
- `worlds/island/manifest.json` and its generated-contract source fixture SHA-256 `75a11c6a02177d2774800d5e402860e6e1909a6ee90eab65103c2633e7dd6366`.

## Fixed support lists and trial inputs

The executable trial definitions are `cmd/worldlab/vegetation_cases.go` and `cmd/worldlab/harvest.go` in the candidate. The grove actor stays west of the gap at (9,5,13). It clears mature oaks on (11,4,11) and (11,4,15). Bank sources are shrub on (11,4,11) and (15,4,11) and oak on (11,4,15) and (15,4,15). Parent sources are fruiting oak on (22,4,10), (22,4,15), (10,4,5), (15,4,5) at 500‰ and mature shrub on (19,4,12), (19,4,17) at 900‰. The oak stands are five blocks outside the opening within a ten-block release radius. The shrub row is two blocks beyond the east edge with six-block reach. No other stand supplies the opening.

The independent catchment retains its original two valleys, springs and existing flora. Its new upper stands have base (x,z) at (1,28), (25,1) and (25,28), y=7. Each has mature birch at x, pine at x+4 and shrub at x+7, progress 700, 500 and 900‰ respectively. The western lower terrace has mature birch at z=10 and pine at z=15 with x=1,3,5,7 and y=4, progress 100 and 700‰. Two fruiting shrubs at (9,5,9) and (11,5,9) start at 500‰. Each of these founders has age 216,000,000 ms, condition 900‰, mass 64, nutrient reserve 24 and its stage’s declared products. No forest seeds were inserted in the gaps.

Enumerate eight-by-eight windows in ascending z then x. Require all 64 faces exposed and unoccupied with viable shrub and birch sprout footprints. Check west, east, north, south adjacent stands, each with 64 rain-receiving soil faces. Require mature or fruiting pioneers and trees with actual unobstructed seed trajectories in range. Rank by the number of reachable tree parents because of their longer release cycle, then the combined number of tree and pioneer parents, then the smallest sum of their squared distances to the nearest gap edge. Keep the first tie. No simulated landings, later soil states or held-out results enter selection.

For each row below, the entire ordered bed list is `(x0+i, y[j], z0+j)`, j=0…7 outermost and i=0…7 innermost. A single height repeats on every row. The digest is SHA-256 of the compact ordered region object including the label and every coordinate. Each case stores gap then reference.

| Case | Region | x0, z0 | y by row | SHA-256 |
| --- | --- | --- | --- | --- |
| grove | gap | 10, 10 | 4 | `b39bc53daa4b8a8b5aae7201ea7633b33b37ed1945aada489ad27a69abe5d84c` |
| grove | reference | 18, 10 | 4 | `5e94fa986e63ee74ab00c88902298409777315fe470cc7668eaa15c1860f980d` |
| forest-basins | gap | 2, 0 | 8 7 7 7 6 6 6 5 | `84a6ac0c1e8b25d6e95757e72557eb764170feee231fd9fa5c4245b2e5decbed` |
| forest-basins | reference | 2, 8 | 5 5 4 4 4 4 4 4 | `50c480ded9453d12069814387681b22625c18c39d28f6f2c2e3e37a4ed3cb2d2` |
| forest-island | gap | 128, 352 | 22 | `44002b7abff5c81fd226c66dc2bd32778708eddb341a6209f6eecd1572491e6b` |
| forest-island | reference | 120, 352 | 22 | `4b9fe0fd90d31b34de2f7480dfb0e0912be4e5479a20f35d1c4f368392b012f2` |

Full region-array SHA-256 values are `38ec246f1b708c58b6a2eed38c32f6c875a3a70dc8676d0223c9d8b1a4223974` for grove, `b60d51121f951f8a35834045690b0abc10190d873f8e8058c7305b469e2409ff` for basins and `af9eaeab9bcdc0a9d2567cf1e78b524638f7131a0fcf0e65b7d765c990b4a585` for island. The flood rim covers some reference faces east of the gap. Its gap retains the same 64 soil supports.

### Precomputed commitments

Input hashes cover exact generated `inputs.json` bytes. The run digest additionally binds protocol, checkpoint format and actual opening entities with inventory and pose. It contains no outcome or wall-clock values. One commitment per seed covers every arm prescribed for that seed. The following roots are SHA-256 of ASCII rows sorted by case and arm. Rows contain the slash-separated case/arm, then the input, run and region-array hashes, separated by single spaces and terminated with LF. The short cases include lineage, competition, grove, geometry and all products. Scale is a pilot-only resource window.

| Seed | Arms | Root |
| --- | ---: | --- |
| 20261211 | 135 | `e2a6c5861c9fcedbcc143828334aec534955bf1bcb659e31380a875a67b40536` |
| 20261207 | 132 | `25b85b60e11b6c88c8b93bf703cd824b89e6ff393c48ed6bb9ec001d52490d3b` |
| 20261219 | 2 | `3eac2196d6fba4b955c0ac5b78df2887f0b5309ad365026b29752515b7b0e6ba` |

| Seed | Forest | Input SHA-256 | Run SHA-256 |
| --- | --- | --- | --- |
| 20261211 | basins | `9ba1937309de687f8b895185acef85f5da2793d11a3804b63a7d87affbe85ff2` | `394fb4605de5e9eba5e0a0981bdd8d7b02945b4423527203b771940b901bec5b` |
| 20261211 | island | `c6d2e68af900edceafdcb6d0792c4e6cbfa85ed14cd58d307df0e8c1ca6958d2` | `07071a231fa32794d21858b95f97787079f8a7ef154737cbad5938d1ecc32d80` |
| 20261207 | basins | `033dd61bc994efb7d16dd68ac3e9fa91495f5999032203fd6831f5139730793e` | `1817574c7d66c6cb52cf7d965c3db1233fbc96ebf31434738198a71bf2b5438d` |
| 20261207 | island | `e106232604356812a230de321aa152976f490c2eaf177bd177e11bc1891c0bae` | `3450948cfaef34c9c62c5fa5ef4aea52a3a2f486a9d92ada46e14f5a81e84e37` |
| 20261219 | basins | `1e5b1ee378cae87d9396af07741b20b62263dc85a7bcbe5fde0f9a4a2cd32dea` | `983ba2f9af9b49e756b410163a1abee9dcd421300d55422dd5b2aeed0c5009e2` |
| 20261219 | island | `608673b5a4c6dbd12a695de2bf3bcae28776efbfad53f2f3c5896900c3855eb6` | `5c2fe06d2bfb5c34300b56bc01aeb0c773db20223e81716a46e0b08ffaad6111` |

Regenerate every commitment with the pinned tools from the repository root. The only command involving a validation seed here is `vegetation -inputs-only`, which initializes tick zero and writes no simulation report. It is safe to repeat in a fresh directory before validation.

```sh
set -eu
unset OPENAI_API_KEY SYMBIOS_DATABASE_URL SYMBIOS_TEST_DATABASE_URL SYMBIOS_STORE_DIR
mkdir -p .data
out=$(mktemp -d .data/w4.XXXXXXXX)
go build -o "$out/worldlab" ./cmd/worldlab
python3 - "$out" <<'PY'
import hashlib, json, pathlib, subprocess, sys
out = pathlib.Path(sys.argv[1])
sha = lambda data: hashlib.sha256(data).hexdigest()
forests = ["forest-basins", "forest-island"]
short = ["lineage", "competition", "grove", "geometry", "products"]
for seed, cases in [("20261211", short + forests + ["scale"]),
                    ("20261207", short + forests), ("20261219", forests)]:
    rows = []
    for case in cases:
        dst = out / (seed + "-" + case)
        result = subprocess.run([out / "worldlab", "vegetation", "-case", case,
            "-seed", seed, "-inputs-only", "-out", dst],
            check=True, text=True, capture_output=True)
        for line in result.stderr.splitlines():
            name, ih, rh = line.split()
            arm = name.split("/")[1]
            raw = (dst / arm / "inputs.json").read_bytes()
            assert ih == "input=" + sha(raw)
            region = json.dumps(json.loads(raw)["regions"], separators=(",", ":")).encode()
            rows.append((name, sha(raw), rh.removeprefix("run="), sha(region)))
    data = "".join(" ".join(row) + "\n" for row in sorted(rows)).encode()
    print(seed, len(rows), sha(data))
    with (out / (seed + ".sha256")).open("xb") as f:
        f.write(data)
PY
```

## Pilot observations, separate from release limits

The local evidence root is `.data/w4.NZwidNOc`. Use its `fruiting` subdirectory for the final grove, browser and input commitments. Each `pilot-CASE/ARM` holds the report, canonical series, comparison checkpoints, weather and plant budgets, opening data, commands, seed causes and digest. Exact input bytes were checked against the opening-only plan. The rerun below reproduced the commitments without advancing a validation seed. The daily measurements from `ba482b2` are `checked-CASE.csv` in the evidence root. The earlier `cert-pilot-CASE.csv` files preserve the original verifier results.

### Independent review corrections

The freeze stayed closed while the reviewer’s three counterexamples were addressed. The original verifier could accept a tree before the first pioneer in the disturbed grove, a seed on a fictional support or undeclared bank overflow. It also crashed when a rehashed archive omitted the opening checkpoint. New regression tests reject each case before any validation runs. In an independent copy of the basin arm, changing (11,5,8) to (11,9999,8) in the release and expiry records and recomputing the digest passed `ba482b2`. The revised check rejected the first altered release at tick 648,000.

The `2f43b40` verifier then checked the original 135 pilot arms, with all eight commands exiting 0. The new `.data/w4.sNou6REk/checked-CASE.csv` files matched the previous independent measurements byte for byte, including all 65,283 data rows. The corresponding `checked-CASE.log` files record resource use. The island check took 197.94 s, the basin 34.27 s and the grove 179.29 s during concurrent checks. No pilot data or input commitment changed.

### Reproduce the pilot and compare its inputs

```sh
for name in lineage competition grove geometry products scale forest-island forest-basins
do
  "$out/worldlab" vegetation -case "$name" -seed 20261211 -out "$out/pilot-$name"
  "$out/worldlab" verify-vegetation -out "$out/pilot-$name" -csv "$out/daily-$name.csv"
done
python3 - "$out/20261211.sha256" "$out/pilot-" <<'PY'
import hashlib, json, pathlib, sys
sha = lambda b: hashlib.sha256(b).hexdigest()
for line in pathlib.Path(sys.argv[1]).read_text().splitlines():
    name, ih, rh, gh = line.split()
    arm = pathlib.Path(sys.argv[2] + name)
    raw = (arm / "inputs.json").read_bytes()
    report = json.loads((arm / "report.json").read_bytes())
    v = report["vegetation"]
    assert report["passed"] and v["complete"]
    assert sha(raw) == v["inputDigest"] == ih and v["runDigest"] == rh
    regions = json.dumps(json.loads(raw)["regions"], separators=(",", ":")).encode()
    assert sha(regions) == gh
PY
```

The last check takes a commitment file and output prefix. Repeat it with the corresponding commitments for each validation run, after review.

The pilot matrix ran independent cases concurrently. The island ran from an isolated archive with production Go sources and manifest bytes identical to `0f559c3`. The subsequent grove-only revision changed exactly the three external-source arms in the two applicable input plans. Its comparison settings matched the other pilots. Verification reads their original files, never edits a report and never substitutes a shortened run. The verification changes through `2f43b40` only read restored terrain and exported evidence. The raw pilot measurements did not change. The rollup below separates outside immigration from within-region germination and a temporary local majority from survival at the end.

### Controlled cases

- **Carrot.** The tracked lot at (18,4,10), ordinal 0, germinated at 489,000, advanced at 1,695,000 and 3,546,000, fruited at 5,583,000 and withered at 6,447,000. Its first child `scn_000004` germinated at (16,4,12) at 6,873,000, fruited at 11,775,000 and released seed at 12,639,000. The next tracked child emerged at 13,407,000 and died of cold at 16,119,000. Fourteen births, seven expiries and 2,325 nutrient units returned across the trial. No living carrot or viable lot remained on day 60. Without rain the single sprout died of drought at 4,137,000. Empty soil had zero births. Traced and untracked runs matched on final state `7a156f29a4debbdd48c57891ee310ce78b1c1455739300d9179f2b8d9da71cd2` and events `619dfe7f0f8b6b47a27db0e077a26f1e083404ec1393cb199ced0fd8c4413ce6`. Their extra trace checkpoints differ by design.
- **Competition.** At tick 9,000 the single root received 7 of 17 mL. Each shared root received 0 of 17 mL and saw rival demand 17 mL. At tick 27,000 the solitary root received 1 of 1 nutrient unit and each shared root received 0 of 1 with rival demand 1. Reversing IDs reproduced both splits. At tick 9,000 the birch saw 515‰ incident and 515‰ effective light in the open versus 515‰ and 236‰ under the pine. The obstructed young birch recorded 656 expansion denials. The open birch advanced with none.
- **Geometry.** Base, shifted and rotated ground each had one germination at 483,000, one dormant seed at closing and the same vegetation budget. On the deck, removing the upper support exported its seed at 72,021. Lower ground admitted one recruit at 810,000. Burial followed by excavation exported both seeds and new ground remained bare. The edge plant lost two seeds off-map and two failed placements. The bare control gained nothing.
- **Products.** All 105 arms passed, spanning 21 actual yield credits, 21 unpicked controls and 63 rejections. The latter comprised 32 depleted, ten not-clearable and 21 inventory-full responses. The six named seed crop controls released seed only when unpicked. Harvested oak seed, for example, credited four items at tick 21 against eight mass and four nutrient units. Its untouched match released four seeds at 3,000. The revised berry seed crop credited three at tick 21 against six mass and three nutrient units.
- **Grove.** The actor stayed outside the gap and completed both legal clearances at ticks 81 and 181. The earliest release was at 648,000. Bank, parents and both observed fresh gap oaks 899,819, 1,670,819 and 899,819 ticks after clearance. Fresh canopy reached the threshold on days 16–94 for bank and 18–89 for parents. The neither-source arm had zero births. The flood arm had 20 births outside the gap, none inside, and 180 flooded post-clearance days against zero in `both`. No flood-plot plants remained at closing.
- **Grove with both sources.** The first gap shrubs germinated at tick 108,000 and the first oaks at 900,000, respectively 107,819 and 899,819 ticks after clearance. Pioneers led days 1–6, then trees on days 7–134, then pioneers again to day 180. Total and fresh tree crowns both covered exactly 50 faces throughout days 16–25. Both reached ≥16 through day 148. The last local oak was gone by day 149, leaving eight faces of overhang. Ten gap shrubs remained with mass 1,294. One of three oak and 13 of 19 shrub recruits were immigrants. Globally six oaks and 141 shrubs remained with 2,366 and 15,530 biomass. The return to shrubs is part of the result.

### Independent basin forest

The first gap shrub `scn_000020` germinated at tick 915,000, followed by birch `scn_000045` at 8,664,000 and pine `scn_000060` at 13,044,000. Pioneers led days 3–42 and trees days 43–112. The opening stand overhung 11 faces. The total and newly rooted crown unions each had a minimum of 42 faces on days 36–45. New trees rooted inside the gap covered ≥42 faces from days 36–112. Living plants disappeared locally on days 113–129. Trees then led again from day 130 to 180. Fresh canopy returned on day 142 and reached 42 faces on day 180, with 47 covered in total. One gap birch held 441 mass at closing. All four birch and both pine recruits arrived from outside, as did six of eight shrubs. Shrub disappeared locally three times. Birch and pine each disappeared once. The whole forest registered 107 births and 206 seed expiries. Both opening carrots disappeared. Global richness went from four species to three.

| Species | Year 2 living / established | Year 3 living / established | Final live biomass / share | Days ≥5% in year 3 |
| --- | --- | --- | --- | ---: |
| Birch | 11 / 7 | 9 / 9 | 3,904 / 56.09% | 60 |
| Pine | 4 / 3 | 7 / 7 | 1,773 / 25.47% | 60 |
| Shrub | 8 / 7 | 10 / 8 | 1,283 / 18.43% | 60 |

All three showed direct parent–child overlap and met the minimum established population across years 2 and 3. Closing state `75be0b222239cb65eb3c2b954414a4e67f15cad170d058512e1098d467af93f6`, semantic events `53ce984a2542e63e7a9ce3a2f667ae6c7a640bf1a6924ccb7e7c998c9b1c02c3`.

### Installed island forest

The gap was empty through day 6. Shrub `scn_001841` germinated at tick 2,664,000, birch `scn_003133` at 7,902,000 and maple `scn_012724` at 45,858,000. Pioneers held a majority on days 7–70 and trees on days 71–180, 64 and 110 consecutive days respectively. Opening tree overhang covered 31 of 64 faces. On days 57–66 the full union covered 55 and the two new mature birches covered 44, every day. The fresh union stayed at or above 16 for 124 days, through day 180. At closing the total and fresh unions covered 64 and 63 faces.

Of eleven gap recruits, four of five birches, three of five shrubs and the one maple were immigrants. The local shrub population reached zero by day 100 and did not return. Three birches and a maple held 3,514 and 393 mass at closing. The global living population went from 1,236 across nine species at opening to 7,684 across seven at day 120 and 7,510 across seven at day 180. The run recorded 16,876 births and 79,799 expired seeds. The last global carrot loss was recorded by day 32 after three losses to zero. Berry disappeared by day 35.

| Species | Year 2 living / established | Year 3 living / established | Final live biomass / share | Days ≥5% in year 3 |
| --- | --- | --- | --- | ---: |
| Apple | 199 / 176 | 217 / 194 | 262,471 / 5.00% | 19 |
| Berry | 0 / 0 | 0 / 0 | 0 / 0.00% | 0 |
| Birch | 376 / 270 | 373 / 279 | 414,254 / 7.89% | 60 |
| Carrot | 0 / 0 | 0 / 0 | 0 / 0.00% | 0 |
| Maple | 233 / 192 | 250 / 216 | 242,188 / 4.61% | 0 |
| Oak | 7 / 6 | 10 / 9 | 10,082 / 0.19% | 0 |
| Pine | 2,616 / 1,761 | 3,096 / 2,320 | 2,923,874 / 55.71% | 60 |
| Round | 905 / 707 | 1,198 / 1,054 | 996,344 / 18.98% | 60 |
| Shrub | 3,348 / 2,807 | 2,366 / 1,997 | 399,278 / 7.61% | 60 |

All seven surviving species had direct parent–child overlap and enough established offspring at both year ends. Four exceeded the 5% threshold throughout year three. Apple’s closing share rounded to 5.00% but it qualified for only 19 days. The closing live mass was 5,248,491. Live seed cohorts on a support peaked at 14 of 16 at tick 40,248,000, all shrub, on (357,52,64). No technical denial occurred. That leaves limited headroom under different weather. No numerical limit changed.

The simulation took 6,576.97 s with peak RSS 724,680,704 bytes while exporting the full series. The `ba482b2` verifier checked all 181 checkpoints and 25,921 regular samples in 183.19 s. Closing state `31fcb753d5ea81f57bd6f90ee9803741bb3381314a4b13a2b066390c3139bf1b`, semantic events `36585b4720e1e33687f2b63f6e2e8e20fb3c3049c550daffd821895b0d28290e`. The verifier distributed with the original pilot binary had stopped at 2,301,000 on the same immediate wall collision diagnosed above. Both its failed log and the independent result remain available.

### Resources and presentation

Apple M2 Pro, Darwin 27.0.0 arm64, Go 1.27.4, Node 26.14.0, pnpm 12.27.0. Clean archives of `36a9729` and `0f559c3` used the same 100,000-tick weather invocation, 3,000-tick samples and checkpoint harness. Throughput below is the value in the full weather summary. Maximum resident size comes from `/usr/bin/time -l` on that process. Checkpoint length is the uncompressed state at tick 100,000, and latency is one timed resume at that tick. Parallel trials shared host resources.

An earlier pair on `0324fce` failed the throughput criterion. W3.1 ran at 25,381.59 ticks/s with RSS 238,190,592 bytes. W4 ran at 12,643.23 ticks/s with RSS 243,712,000 bytes. Its 49.81% throughput coincided with the start of `make test` on W4 alone. Wall and user times were 4.59 and 4.25 s for W3.1 versus 8.87 and 4.93 s for W4. To remove this asymmetric load, the controller fixed a second procedure before resampling. Between suite runs, six pairs ran in the order ABBA × 3 with A for W3.1 and B for W4. Each independent process had to match its own version's original weather samples byte for byte. The earlier repeat produced median throughput and peak RSS ratios of 1.027 and 1.038. The full observations are in `.data/w4/{pair-t4-36a9729,pair-t4-0324fce,abba-t4}.log`.

The final build used both procedures. Its initial pair and all six repeated pairs passed. The live observer shared the host during the first half of the repeated measurements. The reported medians cover all six pairs. Checkpoint and resume figures come from the original matched harness.

| Measure | W3.1 | W4 | W4 / W3.1 |
| --- | ---: | ---: | ---: |
| Initial ticks/s | 27,053.63 | 27,190.31 | 1.005 |
| Initial peak RSS, bytes | 228,130,816 | 237,043,712 | 1.039 |
| Median ticks/s | 23,718.57 | 22,985.67 | 0.969 |
| Median peak RSS, bytes | 238,936,064 | 243,089,408 | 1.017 |
| Checkpoint, bytes | 10,612,683 | 11,536,118 | 1.087 |
| Resume, ns | 455,115,250 | 486,742,541 | 1.069 |

| Pair and order | W3.1 ticks/s | W4 ticks/s | W3.1 peak RSS in bytes | W4 peak RSS in bytes |
| --- | ---: | ---: | ---: | ---: |
| 1 AB | 21,065.40 | 23,016.22 | 223,608,832 | 235,257,856 |
| 2 BA | 23,540.05 | 22,755.96 | 240,746,496 | 246,628,352 |
| 3 AB | 21,468.22 | 22,297.88 | 237,125,632 | 247,250,944 |
| 4 BA | 23,908.92 | 22,955.12 | 248,872,960 | 243,679,232 |
| 5 AB | 25,632.47 | 24,643.14 | 226,181,120 | 242,499,584 |
| 6 BA | 23,897.10 | 24,810.76 | 249,151,488 | 231,866,368 |

The scale plots span 100,000 ticks, with 33 due intervals and identical 24×24 soil cores. Mature shrub stride 8 gives nine plants. Stride 2 gives 144. Root demand plus growth visited 18 records on both first and last sparse intervals, 594 overall. Both dense windows recorded 288 first, 288 last and 9,504 total. There were no visits on quiet ticks. Owner, population, occupancy, causes and transfer series matched byte for byte between 64×64 and 128×128. Throughput was 721,515.69, 680,172.82 and 629,815.13 ticks/s respectively. The compressed dense and expanded comparison checkpoints were 7,936 and 12,025 bytes. Separate timed runs of each arm had maximum RSS 33,423,360, 34,275,328 and 38,141,952 bytes. Run `/usr/bin/time -l "$out/worldlab" vegetation -case scale -arm "$arm" -seed 20261211 -out "$out/timed-$arm"` with `arm` set to `sparse`, `dense` and `expanded`. All files except the timing-bearing report matched the corresponding matrix files byte for byte. The cold seed-only local-work test also doubles each dimension. The counters increment in the actual active root, growth, seed and litter loops and reset each tick. The kernel stores one counter and no time series. At opening, scenery without a bound species must have no root. Recruits start strictly above the highest existing prop ID.

The event measurement counts every canonical event including its LF after clearing wall time. It includes non-plant events. The part count is the maximum number of segments in a vegetation batch at a tick. The following are observed pilot sizes, independent of the cold baseline.

| Arm | Ticks/s | Event bytes total / simulated day | Max parts | Final compressed checkpoint / sample series bytes |
| --- | ---: | --- | ---: | --- |
| Lineage seeded | 704,686 | 23,951 / 399 | 1 | 5,609 / 92,516,154 |
| Grove both | 971,295 | 2,229,099 / 12,384 | 1 | 35,077 / 435,825,566 |
| Forest basins | 377,402 | 30,499,118 / 169,440 | 1 | 43,571 / 447,655,068 |
| Forest island | 11,827 | 5,251,533,285 / 29,175,185 | 18 | 3,441,958 / 323,323,544 |

The controller’s separate W3 hydrology regression in the `0f559c3` archive ran 51,840,000 ticks, two complete years, at 14,715 ticks/s. Its own W3 default weather seed applies unchanged. It had 145,466,807,000 mL of admitted rain and a peak finite volume of 6,974,750,000 mL. Water and nutrient residuals were both zero, the maximum wait was 34 ticks and no capacity limit fired. The command took 3,523.39 s with peak RSS 470,581,248 bytes. The summary in `.data/w4/hydro-t6.log` records exit 0. This comparison does not generate W4 vegetation validation outputs.

Chrome 158.0.8127.108 with the Metal M2 Pro renderer, balanced 1440 × 900 and DPR 1, observed the live production build from tick 694 through 3,008 at time scale 10. Following five warm-up seconds, 1,644 frames had p50 16.7 ms, p95 16.8 ms and p99 16.8 ms. JS heap was 75.19 MiB. No long frame, browser error or context loss appeared. The Vite proxy logged a connection reset on teardown. Logs are in `.data/w4/{pair-t6-36a9729,pair-t6-0f559c3,abba-t6,frames-t6}.log`. `.data/w4/ref-0f559c3.3b3Y1feT` holds `frame-times.json`, `balanced.png` and the hydrology comparison. `.data/w4/ref-36a9729.bXD6oVnI` holds the older comparison.

The real private viewer and installed Chrome verified five arms, each with desktop and 390 × 844 mobile captures, chart values, seeking, disconnection, reconnect, four concurrent sessions and rejection of a fifth. The live runtime rejected the private route with 404. Late join at tick 2,790 showed the public island without private stock. Keep the authored density. At opening the shore, paths and stands are distinct. The sprout at (11,4,11) was visible after the oak disappeared. At 4,752,000 the fruiting shrub was visible on mobile. At 6,912,000 a neighboring crown obscured the now mature shrub from the initial angle. The reverse view also suffered partial obstruction. The west view shows the same owner between the trees and the actor, with light 85.3% → 39.2%. The full-stand view at 77,760,181 shows dense shrubs and surviving oaks. A new young shrub occupies the selected bed and the global history reads 147 plants with 17,896 biomass. This is an engineering inspection of the recorded look. Captures and `proof.json` are under `fruiting/final-{lineage,dry,deck,shade,grove}`. The grove directory includes `shade-west.png`, `shade-east.png`, `shade-reverse.png` and `final-stand.png`.

## Reproducing the performance comparison and look inspection

From a prepared worktree use the pinned shell described in the plan, with operator environment variables unset. Use fresh paths. These commands reproduce the archive measurements without any dependency on old trial files. `ref` below points to the last archive, the W4 build.

```sh
set -eu
unset OPENAI_API_KEY SYMBIOS_DATABASE_URL SYMBIOS_TEST_DATABASE_URL SYMBIOS_STORE_DIR
mkdir -p .data
work=$(mktemp -d "$PWD/.data/w4.XXXXXXXX")
cat > "$work/size.go" <<'GO'
package main

import (
	"fmt"
	"slices"
	"symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
	"time"
)

func main() {
	const tick contracts.Tick = 100000
	data, err := runtime.LoadWorld("worlds/island", "assets/runtime")
	if err != nil {
		panic(err)
	}
	data.Entities = slices.DeleteFunc(data.Entities, func(e contracts.Entity) bool { return e.Kind == contracts.EntityKindCreature })
	cp := new(runtime.LabCheckpoint)
	inputs := runtime.LabInputs{Checkpoints: map[contracts.Tick]*runtime.LabCheckpoint{tick: cp}}
	now := func() time.Time { return time.Unix(0, 0) }
	visit := func(*world.State, []contracts.WorldEvent) error { return nil }
	if _, err := runtime.RunLabWithInputs(data, tick, now, inputs, visit); err != nil {
		panic(err)
	}
	if len(cp.State) == 0 {
		panic("no checkpoint")
	}
	start := time.Now()
	if _, err := runtime.RunLabWithInputs(data, tick, now, runtime.LabInputs{Resume: cp}, visit); err != nil {
		panic(err)
	}
	fmt.Printf("tick=%d bytes=%d digest=%x restore_ns=%d\n", tick, len(cp.State), cp.Digest, time.Since(start).Nanoseconds())
}
GO
for rev in 36a9729 0f559c3
do
  ref="$work/ref-$rev"
  mkdir "$ref"
  git archive "$rev" | tar -x -C "$ref"
  cp "$work/size.go" "$ref/size.go"
  (
    cd "$ref"
    go version
    uname -msr
    sysctl -n machdep.cpu.brand_string
    go build -o worldlab ./cmd/worldlab
    go build -o size ./size.go
    /usr/bin/time -l ./worldlab weather -ticks 100000 -sample-every 3000 -csv samples.csv -summary summary.json 2> timing.log
    grep -E "maximum resident|peak memory|elapsed" timing.log
    ./size | tee checkpoint.log
    python3 -c 'import json; r=json.load(open("summary.json")); print(r["ticksPerSecond"],r["schedule"])'
  )
done
python3 - "$work" <<'PY'
import json, pathlib, re, statistics, subprocess, sys
work = pathlib.Path(sys.argv[1])
data = {"A": [], "B": []}
for n, k in enumerate("ABBA"*3, 1):
    dst = work / f"{n:02d}-{k}"
    dst.mkdir()
    src = work / ("ref-36a9729" if k == "A" else "ref-0f559c3")
    with (dst / "timing.log").open("xb") as f:
        subprocess.run(["/usr/bin/time", "-l", "./worldlab", "weather", "-ticks", "100000",
            "-sample-every", "3000", "-csv", dst / "samples.csv", "-summary", dst / "summary.json"],
            cwd=src, stdout=f, stderr=subprocess.STDOUT, check=True)
    assert (dst / "samples.csv").read_bytes() == (src / "samples.csv").read_bytes()
    hz = json.loads((dst / "summary.json").read_bytes())["ticksPerSecond"]
    rss = int(re.search(r"(\d+)\s+maximum resident", (dst / "timing.log").read_text())[1])
    data[k].append((hz, rss))
    print(dst.name, hz, rss)
for k, rows in data.items():
    print(k, list(map(statistics.median, zip(*rows))))
PY
(cd "$ref" && /usr/bin/time -l ./worldlab hydrology -case island -out hydrology-island)
```

Production observer harness, using the same shell and W4 archive. The temporary module is two levels below the repository root so it can import the pinned Playwright and Vite installations.

```sh
cat > "$work/frames.mjs" <<'JS'
import { chromium } from '../../apps/web/node_modules/playwright-core/index.mjs'
import { preview } from '../../apps/web/node_modules/vite/dist/node/index.js'
import { resolve } from 'node:path'
import { writeFile } from 'node:fs/promises'
import assert from 'node:assert/strict'
const base = resolve(process.argv[2])
const target = process.env.SYMBIOS_RUNTIME_URL
assert(new URL(target).hostname === '127.0.0.1')
const srv = await preview({ root:resolve(base,'apps/web'),configFile:false,preview:{host:'127.0.0.1',port:5189,strictPort:true,proxy:{'/v1':{target,ws:true,changeOrigin:false}}} })
let browser
try {
  browser=await chromium.launch({channel:'chrome',headless:true,args:['--enable-precise-memory-info','--disable-background-timer-throttling','--disable-renderer-backgrounding','--disable-backgrounding-occluded-windows']})
  const page=await browser.newPage({viewport:{width:1440,height:900},deviceScaleFactor:1})
  const errors=[]
  page.on('pageerror',e=>errors.push(e.message))
  page.on('console',m=>{if(m.type()==='error') errors.push(m.text())})
  page.on('response',r=>{if(r.status()>=400)errors.push(r.url()+' '+r.status())})
  await page.goto('http://127.0.0.1:5189/?quality=balanced&view=island&dpr=1')
  await page.waitForFunction(()=>window.symbios?.ready && window.symbios.mode==='live' && window.symbios.driver.store.tick>0,null,{timeout:60000})
  await page.waitForTimeout(5000)
  const start=await page.evaluate(()=>{const {scene,driver}=window.symbios; scene.metrics.reset();return driver.store.tick})
  await page.waitForFunction(()=>{const {scene,driver}=window.symbios;return scene.metrics.snapshot(scene.renderer).frames>=1200&&driver.store.tick>=3000},null,{polling:250,timeout:120000})
  const data=await page.evaluate(()=>{const {scene,driver}=window.symbios;return {...scene.metrics.snapshot(scene.renderer),tick:driver.store.tick,phase:driver.info.phase,mode:window.symbios.mode,contextLost:scene.renderer.getContext().isContextLost(),warnings:[...scene.lib.warnings,...scene.entities.warnings]}})
  const proof={...data,start,errors,browser:browser.version(),quality:'balanced',warmupMS:5000}
  console.log(JSON.stringify(proof))
  await writeFile(resolve(base,'frame-times.json'),JSON.stringify(proof,null,2)+'\n',{flag:'wx'})
  await page.screenshot({path:resolve(base,'balanced.png')})
  assert(data.tick>start&&data.width===1440&&data.height===900&&!data.contextLost)
  assert.deepEqual(errors,[]);assert.deepEqual(data.warnings,[])
  assert(data.intervalP95<=33.3)
} finally {await browser?.close();await new Promise(resolve=>srv.httpServer.close(resolve))}
JS
(
  cd "$ref"
  pnpm install --frozen-lockfile
  pnpm --filter @symbios/web build
  go build -o runtime ./cmd/runtime
  export SYMBIOS_RUNTIME_URL=http://127.0.0.1:18375
  SYMBIOS_ADDR=127.0.0.1:18375 SYMBIOS_TIME_SCALE=10 SYMBIOS_STORE=memory ./runtime > frames-runtime.log 2>&1 &
  pid=$!
  trap 'kill "$pid" 2>/dev/null || true; wait "$pid" || true' EXIT
  until curl -fsS "$SYMBIOS_RUNTIME_URL/readyz" >/dev/null 2>&1
  do
    kill -0 "$pid"
    sleep .25
  done
  node "$work/frames.mjs" "$ref"
)
```

For the private proof, retain `out` from the pilot reproduction section. Run `SYMBIOS_STORE=memory SYMBIOS_ADDR=127.0.0.1:8080 go run ./cmd/runtime` and `pnpm --filter @symbios/web dev --config src/scene/dev/lab.vite.ts --port 5174 --strictPort` in separate pinned shells. Use fresh capture directories. Stop both servers when finished.

```sh
check_arm() {
  name=$1
  arm=$2
  target=$3
  shift 3
  "$out/worldlab" view -case "$name" -arm "$arm" -seed 20261211 -results "$out/pilot-$name/$arm" &
  pid=$!
  trap 'kill "$pid" 2>/dev/null || true' EXIT
  until curl -sf http://127.0.0.1:8091/v1/lab/start >/dev/null
  do
    kill -0 "$pid"
    sleep .3
  done
  node apps/web/src/scene/tools/check-vegetation.ts --url 'http://127.0.0.1:5174/?stream=lab&quality=balanced' --results "$out/pilot-$name/$arm" --out "$out/$target" "$@"
  kill "$pid"
  wait "$pid" || true
  trap - EXIT
}
check_arm lineage seeded final-lineage --runtime http://127.0.0.1:8080
check_arm lineage dry final-dry
check_arm geometry deck final-deck
check_arm competition shade final-shade
check_arm grove both final-grove
```

## Freeze 1 validation

The record above is the pre-validation pilot and gate definition at `36b7a60`, SHA-256 `ea88f79faffa9473603307e44d986f8efffb0a7e5de41f5db4e544a9ec99a7d8` through its original final newline. The independent review approved the commitments at `96096de` and recorded that approval in `7d9cd84`. All results below use that same build of the laws, profiles, openings and verifier. The [release procedure](2026-12-12-world-4-vegetation.md#validation-after-freeze) uses a new output directory each time.

The local evidence directory is `.data/w4.WCauMXg3`. Each trial has its own command, timing log, status and independent daily CSV. Reconstruct the opening manifests with `bash scripts/verify-vegetation.sh --freeze "$out"` before starting new runs. The release record used the precomputed commitment procedure above and confirmed both outputs byte for byte with this command in a fresh directory. The 132 rows for 20261207 and two for 20261219 match the frozen roots. Both 20261207 forests also require an independent second execution. The complete validation matrix therefore has 136 arm executions.

Run `bash scripts/verify-vegetation.sh "$out"` from the checkout root with Go, Bash, Python 3 and `cmp`. It builds a fresh verifier, checks the manifests, exact case and arm membership, per-arm input bytes, run and region hashes, and compares the entire repeat to the first run. The report comparison omits only throughput. An identical copy including timing, linked file, missing digest or extra file fails. Local copies provide reproducibility checks. They cannot authenticate independent execution against deliberate rewriting of both data and metadata.

### Matched controls

All five matrices at 20261207 passed the independent verifier, including 130 arm executions.

- **Lineage.** The seed at (18, 4, 10) sprouted at 480,000, fruited at 5,595,000 and released seeds at 6,459,000. Its tracked child sprouted at (19, 4, 10) at 7,758,000, fruited at 12,603,000 and released seeds at 13,467,000. The tracked grandchild died of cold at 16,128,000. The plot recorded ten germinations, seven seed expiries and 1,676 nutrients returned. By day 60 both the live population and viable bank were empty. The dry plant died of drought at 4,329,000. Empty soil had zero recruits. With and without tracing, the final state was `6931d60ebfdc197cbfc384ef7f2feb4f71a005ede4041e06686285a021a5090b` and ordered events were `1b6a6ac672f7f524b0f535494a446e6fa07f4ed4199c7427ba8012126289512f`.
- **Competition.** At 9,000 a single carrot received 7 of 17 mL. Each shared root received 0 of 17 and saw 17 mL of competing demand. At 27,000 the solitary root received its one nutrient unit, while neither shared root received one. Reversed IDs gave the same results. At 9,000 the open birch received 397‰ light and the sheltered one 182‰ under 397‰ incident light. Obstruction denied expansion 656 times.
- **Geometry.** The original, shifted and rotated beds each recorded first establishment at 486,000 and matched closing vegetation budgets. Removing the upper support at 72,021 exported one seed. A new plant on the lower bed was visible at 807,000. Burial, edge and bare controls passed.
- **Products.** All 105 arms passed across 21 products, including the 21 inventory credits, matched untouched crops and 63 rejection controls. The checks account for paid crop, finite reserve and subsequent release.

All grove times below are absolute ticks. The day counter starts after clearance at tick 181.

| Grove arm | First gap oak | Gap births | Living in gap on day 180 | Result |
| --- | ---: | ---: | ---: | --- |
| Bank | 891,000 | 29 | 10 | Two oaks recruited, both later disappeared. |
| Parents | 1,665,000 | 24 | 10 | Two immigrant oaks recruited. One remained. |
| Both | 891,000 | 26 | 12 | First shrub at 393,000, then oak. All remaining stems were shrubs. |
| Neither | — | 0 | 0 | Zero births anywhere. |
| Flood | — | 0 | 0 | All 180 recovery days flooded versus zero in both. Seventeen births occurred outside the gap. |

With both sources, pioneers led on days 1–5, the groups tied on day 6 and trees led on days 7–91. Fresh oak crowns covered 50 of 64 faces throughout days 17–26. The gap was empty on days 92–97. Trees again led from day 99 through 114, followed by shrubs through day 180. The last sample had zero tree cover, 12 shrubs and 1,391 live mass in the gap. Across the full grove there were 12 oaks and 124 shrubs with 19,253 mass. Of 23 shrub births inside the gap, 15 came from outside parents. All three gap oak recruits came from the local bank or local parents.

### Basin release runs

Both independent 20261207 runs and the held-out 20261219 run passed. Each included 25,921 samples, 181 checkpoints, zero capacity denials and zero residuals. The repeated pair matched on 193 files, the remaining report fields after excluding throughput, and the independent daily CSV.

| Seed | First shrub / first tree | First five-day majorities | Total / fresh minimum faces over days 36–45 | Day 180 total / fresh |
| --- | --- | --- | --- | --- |
| 20261207 | 5,172,000 / 8,679,000 | Pioneer d12–16, tree d26–30 | 59 / 57 | 21 / 17 |
| 20261219 | 918,000 / 8,682,000 | Pioneer d3–7, tree d44–48 | 50 / 40 | 38 / 0 |

The first gap had 12 births and finished with two birches, one pine and two shrubs. Two of five birches, the pine and three of six shrubs were immigrants. Shrub briefly disappeared from the gap once. In the held-out gap, three of four birches and three of five shrubs were immigrants. Shrubs twice fell to zero and birch once. Trees led through day 155, the gap emptied on days 156–178 and one shrub remained at closing. All 38 covered faces at closing came from outside crowns. Both runs lost carrot globally and preserved three other species with overlapping generations. The held-out pine had only one established offspring at the second year end and did not qualify for the two-year minimum. Birch and shrub did.

| Seed / species | Year 2 live / established | Year 3 live / established | Closing mass / share | Year 3 days ≥5% |
| --- | ---: | ---: | ---: | ---: |
| 20261207 birch | 9 / 6 | 6 / 6 | 1,601 / 28.01% | 60 |
| 20261207 pine | 5 / 3 | 5 / 5 | 1,035 / 18.11% | 60 |
| 20261207 shrub | 24 / 22 | 23 / 22 | 3,079 / 53.88% | 60 |
| 20261219 birch | 12 / 8 | 8 / 8 | 3,135 / 50.61% | 60 |
| 20261219 pine | 3 / 1 | 3 / 3 | 977 / 15.77% | 59 |
| 20261219 shrub | 12 / 10 | 18 / 12 | 2,083 / 33.62% | 60 |

- 20261207, both runs. State `1b9901e34136e0e0556bed8d16174de39f2b11b11148b5ded3c9aa313bca7f5b`, events `0cb6f0f8fe1ccbb25dbdd8c03e45040ae89ea3c0dd384e91a4610e1d1b32a2c8`.
- 20261219. State `38e02382aa40ecb397e4cdff99307c605571304e45f0f58f2ca7fe9275bf4467`, events `825b49d6c793c8f1820123ffe71360d92701841ac36c3af6290158bd0a5f429b`.

### Hydrology and the observer

The ten W3 cases ran again under both W4 and a fresh archive of `36a9729`. This comparison has 23 arms, excluding the separate W3.1 two-year basins case. Both versions passed every case. All 11,235 W4 budget samples had zero whole and fractional water and nutrient residuals and no capacity flag. Every first-event tick and finite-water peak in the measurements matched. Of 92 CSVs, 61 matched byte for byte. W4 adds `nutrient_returned` to all 23 budgets, the only budget difference in 21 arms. The flood and building cases also changed numerical balances. Site readings changed for flood, both heat arms and both materials arms. Flood and building regional readings changed, as did the building water-body history. Eleven of 23 event digests matched. Diagnostic exports from the two builds reproduced the affected digests and showed the first difference in all twelve histories at tick 33,000, a new `vegetation` event.

| Comparison | W3.1 | W4 |
| --- | --- | --- |
| Irrigation, dry / dug, tick 72,000 | 46% / 68.7% condition | Same. Last grant 0 / 17 mL. Dug bed had 112 mm depth and 47,616 mL in soil. |
| Wetland, empty groundwater | Pond gone at 15,000, 632 mm at 219,000 | Same. Wetland site files matched. |
| Flood, cumulative root uptake | 10,076 mL and 451 nutrients | 9,197 mL and 185 nutrients |
| Building, cumulative root uptake / closing finite water | 54,308 mL / 2,527 L | 13,236 mL / 2,538 L |

The W4 species profile measures carrot shade below 180‰ light and waterlogging above 900‰ fill. Earlier roots used 100‰ and at least 950‰. The first measured change in flood was shade at 117,000, in both heat arms shade at 798,000 and in both materials arms waterlogging at 93,000. The new growth law also accounts for withering, reduced demand and nutrient return. These measurements compare complete versions and do not isolate a single parameter.

The five-arm Chrome procedure above ran with seed 20261207, `check-CASE` directories and fresh captures under `final-{lineage,dry,deck,shade,grove}`. All passed at 1440 × 900 and 390 × 844, including reverse seeking, reconnect, disconnected state, four sessions and fifth-session refusal. The public runtime returned 404 for the private chart route. The live view at tick 241 exposed no private plant stores. Keep the authored density. The paths and shore remain distinct. Nearby crowns can obscure a selected shrub. The west view at 7,344,000 shows the fruiting replacement `scn_000009` beside the actor at (11, 4, 11) with 72.2% light reduced to 33.2%. The mobile view at 4,752,000 shows its crop. The final wide view and chart agree on 136 live plants.

`make ci`, the dedicated PostgreSQL suite with no skips, the focused race checks, 62 runtime asset comparisons, 2,393 fixture messages and the web build passed. The breach restart reached revision 1,704 after soil exchange. Both observers and the durable journal gave 365 mm at that revision. The third smoke world changed only the starting age of its carrot to one millisecond before the limit. It withered at tick 3,000. The first attempt incorrectly assumed liquid flow paused between requests. The final check replayed each request through its own cursor, including a late download at cursor 9. This disposable opening never entered the release trials.

### Island release runs

**Freeze 1 failed.** The held-out island both exhausted a seed storage limit and missed the required change in dominant group. All six forest simulations ran through 77,760,000 ticks. None was truncated or skipped. The accepted histories and the failed one remain separate.

The two 20261207 island runs matched byte for byte on 193 files including every checkpoint and the ordered event digest. Their reports agree on all fields except throughput. Both had 25,921 samples and 181 daily checkpoints, zero capacity denials and zero residuals. The gap was empty through day 6. Shrub `scn_001913` sprouted at 2,718,000, maple `scn_002287` at 6,243,000 and birch `scn_002754` at 7,833,000. Pioneers led on days 7–20, trees on days 21–180. During days 28–37 total tree cover reached at least 50 faces, at least 37 from new trees in the gap. The closing totals were 64 and 59. All eight recruits arrived from outside parents. Shrubs fell to zero twice. Two birches and two maples remained in the gap with 4,194 live mass. Globally 16,885 births, 77,666 expired seeds and 7,600 closing live plants across seven species yielded 5,283,532 live mass.

For **20261219**, the simulation recorded one refusal at tick **68,745,000**. The shrub `scn_011326` at (201, 52, 99) sent seed ordinal 2 to (198, 52, 96), outside the fixed gap. That bed already contained 20 viable seeds across 16 shrub cohorts, from ticks 54,921,000 through 68,418,000. The attempted new cohort exceeded the 16-cohort limit. The generation command and independent verifier each exited 1. The verifier refuses failed arms at entry, so its daily CSV has only a header. The raw files include 25,921 samples, 181 checkpoints and zero residuals in the recorded budgets. All 193 file digests matched the failed report. Accurate accounting does not excuse saturation.

The remaining held-out numbers are **diagnostics from the raw tables**. The test gap was empty through day 14. Maple `scn_002332` sprouted at 6,237,000 and birch `scn_002821` at 7,839,000. Shrub `scn_004715` arrived at 10,557,000. By day 25 trees held 250 mass against two from the shrub. Pioneers peaked at 53 of 485 mass (10.93%) on day 32. Trees led every day from day 15 through day 180. The required five consecutive pioneer days never began. Days 28–37 had at least 54 total and 42 fresh covered faces. The last sample had 64 and 64. Both shrubs, both birches and two of the three maples arrived from outside parents. The two shrubs disappeared from the gap by tick 17,049,000. Three maples and a birch held 4,331 live mass at closing. Globally there were 17,010 births, 74,553 expired seeds and 7,530 closing live plants across seven species, with live mass 5,280,713.

Each island began with nine living species. Carrot fell to zero twice globally and berry once in both seeds. All seven species below had direct parent and offspring overlap, with at least three established offspring at both year ends. Four species held at least 5% of biomass for all 60 days in the last year. Both independent runs of 20261207 share the same rows.

| Seed / species | Year 2 live / established | Year 3 live / established | Closing mass / share | Year 3 days ≥5% |
| --- | ---: | ---: | ---: | ---: |
| 20261207 apple | 204 / 178 | 226 / 203 | 262,762 / 4.97% | 13 |
| 20261207 birch | 382 / 285 | 404 / 309 | 433,935 / 8.21% | 60 |
| 20261207 maple | 223 / 185 | 238 / 203 | 227,463 / 4.31% | 0 |
| 20261207 oak | 9 / 8 | 13 / 12 | 10,816 / 0.20% | 0 |
| 20261207 pine | 2,600 / 1,735 | 2,988 / 2,242 | 2,918,800 / 55.24% | 60 |
| 20261207 round | 911 / 743 | 1,160 / 1,009 | 973,946 / 18.43% | 60 |
| 20261207 shrub | 3,261 / 2,708 | 2,571 / 2,256 | 455,810 / 8.63% | 60 |
| 20261219 apple | 207 / 184 | 220 / 196 | 269,058 / 5.10% | 27 |
| 20261219 birch | 371 / 267 | 397 / 303 | 433,706 / 8.21% | 60 |
| 20261219 maple | 213 / 179 | 230 / 195 | 226,763 / 4.29% | 0 |
| 20261219 oak | 10 / 8 | 14 / 13 | 12,317 / 0.23% | 0 |
| 20261219 pine | 2,641 / 1,822 | 3,081 / 2,307 | 2,958,419 / 56.02% | 60 |
| 20261219 round | 894 / 710 | 1,166 / 934 | 961,564 / 18.21% | 60 |
| 20261219 shrub | 3,259 / 2,726 | 2,422 / 2,113 | 418,886 / 7.93% | 60 |

- 20261207, both runs. State `e686f2bba7c29142b5dbc75995331d09afeb05b2478c60004ba10655a6d5cf21`, events `32602a652ddbb2fe2183176b4a29a809f174c97b1d5e3b15f1cbd8173b09d12d`.
- 20261219, failed. State `c207b4be1c933be1b9b079f9ec6a5b7a5a5f48f5d57f4492c787e28ad05f0323`, events `16660196d6488c1c5a3371f0fb1219fb3dde19bf3103e0a5a6bf8340d03ab7b5`.

The failed export can be inspected without modifying the report or the verifier. This checks the two failure signals directly.

```sh
python3 - "$out/forest-island-held/single" <<'PY'
import csv, pathlib, sys
d = pathlib.Path(sys.argv[1])
with (d / "causes.csv").open() as f:
    for row in csv.DictReader(f):
        if row["cause"] == "capacity":
            print(row)
gap = {}
with (d / "occupancy.csv").open() as f:
    for row in csv.DictReader(f):
        if row["region"] != "gap":
            continue
        day = int(row["tick"]) // 432000
        mass = gap.setdefault(day, [0, 0, 0])
        mass[0] += 1
        if row["stage"] != "withered":
            mass[1] += int(row["biomass"])
            if row["species"] in {"flora.shrub", "flora.berry"}:
                mass[2] += int(row["biomass"])
assert set(gap) == set(range(181)) and all(n == 64 for n, _, _ in gap.values())
print(max((p / total, day, p, total) for day, (_, total, p) in gap.items() if total))
PY
```

### Forest cost and disposition

These are elapsed costs on the pilot host with independent jobs running concurrently. Use the matched pilot measurements above for the performance gate.

| Layout / label | Seconds | Peak RSS, bytes | Event bytes | Most parts per tick |
| --- | ---: | ---: | ---: | ---: |
| Basins first | 134.13 | 38,846,464 | 31,002,001 | 1 |
| Basins repeat | 112.05 | 40,697,856 | 31,002,001 | 1 |
| Basins held | 156.10 | 43,909,120 | 30,643,436 | 1 |
| Island first | 6,439.87 | 727,793,664 | 5,291,991,862 | 13 |
| Island repeat | 6,426.53 | 712,196,096 | 5,291,991,862 | 13 |
| Island held | 6,377.92 | 717,160,448 | 5,117,669,202 | 14 |

Both 20261207 islands passed the independent verifier. Their separate 4,888-line daily CSVs matched byte for byte. The release checker rejected a missing repeat, linked directory, direct copy including timing, hardlinked event digest, extra AppleDouble file and changed digest in six separate checks on disposable copies.

The final `bash scripts/verify-vegetation.sh "$out"` exited **1** after 697.19 s. It matched both commitments and both replay pairs and verified the first ten directories. The last directory, `forest-island-held`, failed. Of 136 arm executions, 135 passed, one failed and none was skipped or truncated. W4 stays open. Preserve this freeze, including the failed export. Any recalibration needs a new freeze and an unused validation seed.

## Freeze 2 calibration · 13 December 2026

Freeze 1 remains a failed release. The record through `dea46ee` is unchanged, with SHA-256 `0f633e6b30c70b759e0562cc4656c3efe5ce8c08a958034bf87d926e7014e192`. Its code, checker and original commitments remain reproducible at that commit. The [reopening amendment](2026-12-12-world-4-vegetation.md#t21-reopened--calibration-amendment-before-freeze-2) at `450693c` limits this round to the original pilot seed **20261211** and reserves **20261208** for the short cases and both repeats, then **20261220** for the two additional forest histories. The failed 20261219 island is available only as a historical regression. No new validation seed was advanced in calibration.

### Fixed scope and second candidate

The prior [gates](#gates-fixed-before-validation) apply in full, including strict pioneer-before-tree germination in `grove/both`, five consecutive days in each majority group in order, ten consecutive qualifying canopy days by day 150 and zero technical denials. Both natural landscapes keep the [same ordered beds](#fixed-support-lists-and-trial-inputs), parent stands, starting stock and weather rules. The grove keeps the controlled disturbance and all source arms. The manifest changes in `c53fb2d` are shared by both worlds.

| Quantity | Freeze 1 | Freeze 2 | Basis |
| --- | ---: | ---: | --- |
| Viability of every shrub and berry seed | 1,620,000,000 ms, 37.5 days | 810,000,000 ms, 18.75 days | The refused arrival found 16 shrub cohorts from a 32-day span. A dormant lot now returns to litter sooner. This may reduce survival across long dry periods. The amendment permits one quarter of the original 75 days. |
| Productive time for a mature tree to fruit | 345,600,000 ms, 96 hours | 518,400,000 ms, 144 hours | The reference island has one nearby mature pioneer and seven mature trees. A longer mature interval gives pioneers more opportunities to disperse first. It also delays repeat tree crops, so long-term offspring counts matter. |

All other rates, yields, crop costs and thresholds were retained. The combined result cannot attribute each outcome to one change in isolation. `TestW4SpeciesSuccessionIntervals` checks both catalogs and advances two occupied seed beds through the new expiry boundary. Both retain their lots just before expiry. Six seeds then return exactly 12 mass and six nutrients to litter. No simulation law, capacity, experiment definition or independent verifier changed. The island manifest and its contract fixture have SHA-256 `69425f3dc28423a3aea1c0d48994ae5a39af6d24fdb1f7c822ecd2081fc40e1d`. The fieldlab manifest has SHA-256 `9d09a365a2017e5400f168f248649b0168879d7509ab45440c7f534310e88085`.

### Second input commitments

The sorted case/arm, input, run and region commitment format is unchanged. The gap and reference lists, region digests and cardinalities above still apply. The evidence directory is `.data/w4.2ZM0jy4w`. The full lists are `SEED.sha256` with initializations under `input-plan/SEED-CASE/ARM/inputs.json`. The pilot histories are `pilot-CASE/ARM` with independent daily summaries `cert-pilot-CASE.csv` and verifier logs `cert-pilot-CASE.log`. All 135 pilot commitments were matched against the actual initializations and reports.

| Seed | Arms | SHA-256 commitment |
| --- | ---: | --- |
| 20261211 | 135 | `94db4db416b7cb45952379fa69cfe31686a3f67326e0f9a9b0d95a77cf06e68b` |
| 20261208 | 132 | `aa3ba91a5067354d3666a6e5a9179cc69ac24e4397047894556e0d79c52a874f` |
| 20261220 | 2 | `9f30b5ba709c7e2709bcda56ea5a1f3ecad56260afbb007dc8435b61d4f8fece` |

| Seed | Forest | Input SHA-256 | Run SHA-256 |
| --- | --- | --- | --- |
| 20261211 | basins | `f8748e5be50fc87fa7774389fffe842ebe3c49d0cc1b5b30b131304a4a987d3e` | `075da056db1fdbb3d9219b08733a11d6b4be19ff915eca51547d424f1f316a39` |
| 20261211 | island | `5cfae1fed0aac5100a5458a23b106432d3f1f12a5dd393ef83757a1b66426e8b` | `9ff013f634daea5f2dbf85eeac16caa71c54d295103f3feb8e4b423c0850aeed` |
| 20261208 | basins | `2d80526f9bb887d7c0b4bd99a1cb71dd946b49dd1a899ee46ff46cd7aef3d6a6` | `883dd9ffba1288fb97d1a4d6db9e67c22d8791c7f2a7205dfd48c68e802906ac` |
| 20261208 | island | `da3c46dc5d8304cb84d58026d74a3ef5018c6a504415a54c44e3b1ff462edc54` | `3a7781a910a7c05d4f9795ba45de98e8bdc3b341bef483a2dd932222c53f057b` |
| 20261220 | basins | `1dc7a8176b8a4cf5639c432c09ebf197336aa2599a7eb657f1815b21ad195c4d` | `7f30e4ccaf42c4b5516ea26584c4a39f600fcf3c96b958d4b34b37d2ff61a108` |
| 20261220 | island | `462bcf7a8df84028d8e073a6b4d032f0703bafa834daa84ddab6ff1b4184a904` | `5abb61c68f262bdb7141586396c43483788295440d337c67fbf31cccc0d2c4c1` |

To reconstruct the three plans on `c53fb2d`, run the [commitment block](#precomputed-commitments) above with exactly two seed substitutions, 20261208 for 20261207 and 20261220 for 20261219. All dry runs must use `-inputs-only`. Compare the printed digests with this section before using any trial output. Repeat the [pilot commands](#reproduce-the-pilot-and-compare-its-inputs) unchanged with 20261211. The release checker from Freeze 1 must remain tied to its own archives. Opening commitments alone do not authorize validation.

### Control and succession results

Lineage, competition, geometry, products and scale together cover 128 pilot arms. Their cause, owner and population tables matched the corresponding Freeze 1 pilots byte for byte. Their semantic event digests and closing vegetation budgets also matched. In particular the seed-to-fertile-child timeline, 21 inventory credits and reserve debits, unpicked controls and absence of births in the seedless case held. The seeded lineage closed at `2bbb5d8aa0adf1484bb47b079a5d063cd071be1d65333b74b42e48b4d71c2858`. Its ordered semantic event digest was `619dfe7f0f8b6b47a27db0e077a26f1e083404ec1393cb199ced0fd8c4413ce6`.

After the grove clearances at 81 and 181, the first external oak release was at 648,000. The bank-only gap recruited an oak at 900,000. Its canopy qualified on days 16–154. The parents-only gap recruited an oak at 1,671,000. Ten of 83 viable oak releases reached the gap and just one germinated there. Its fresh coverage lasted days 18–123. Both single-source arms thus met their tree gates. The separated plot had no births, and the flooded arm had no births in the gap versus 15 in `both`. The flooded gap crossed the flood threshold on all 180 post-clearance days against zero in `both`. All 20 outside recruits in the flooded control were gone by closing.

In `both` the first gap shrubs appeared at 108,000 and the first oaks at 900,000. Pioneers led days 1–6, then trees days 7–142, then shrubs again days 143–180. The total and fresh canopy unions were exactly 50 faces each on days 16–25. Fresh coverage stayed ≥16 through day 180 and ended at 31. One of three oak and nine of 12 shrub recruits were immigrants. One local oak held 881 mass and six shrubs held 1,098. Globally seven oaks and 123 shrubs held 4,631 and 16,547 mass respectively. The closing state was `91298c68daa5bb1dd66583c1df06804197bdf552b009d2b4bc01bbca2eba437d` with ordered events `493506d32e55e84f3b176e0ed2e159fd839a0978b7cf4610ede96535fb92fcc3`.

#### Basin pilot

Initial parents in horizontal seed range were two fruiting shrubs, four mature pines and four mature birches. The shrubs released at 648,000, followed by pines at 4,794,000 and birches starting at 12,087,000. The first pine release missed the gap. Shrub `scn_000020` germinated at 915,000 and birch `scn_000064` at 13,005,000. Shrubs led on days 3–122 and trees on days 123–180. The site reached the flood threshold on day 44 and days 46–180, 136 days in all. Fresh canopy of 42–47 faces on days 60–63 disappeared with the first birches on day 64. The qualifying ten days were 123–132 with 40 total and 28 fresh faces per day. From day 165 both measures held at 28 through day 180. The first short-lived cover receives no credit for that streak.

Of 21 gap recruits, all five birches and seven of 16 shrubs were immigrants. Shrubs fell to zero twice and birch once. One birch held all 707 mass at closing. Globally, 124 plants germinated and 373 seeds expired. Carrots fell to zero by day 7, and pine fell to zero by day 131 before returning. Three species remained with 23 live plants and 3,853 mass. Birch and shrub had both the qualifying established offspring and sustained mass share. Pine's presence at closing did not meet those requirements.

| Species | Year 2 living / established | Year 3 living / established | Final mass / share | Days ≥5% in year 3 |
| --- | ---: | ---: | ---: | ---: |
| Birch | 11 / 8 | 7 / 4 | 1,986 / 51.54% | 60 |
| Pine | 2 / 0 | 2 / 2 | 419 / 10.87% | 28 |
| Shrub | 15 / 15 | 14 / 12 | 1,448 / 37.58% | 60 |

Basin closing state `9d5f8c1140d82d57a7253518bbdad9336adb8df56363625ba04cb44a83fb3d85`. Ordered semantic events `916ad2e357bd020ca0856c22d9a6d7bbf05cfbd08fee8975a29b076e4ebf0047`.

#### Installed island pilot

Within horizontal dispersal range at opening there was one mature shrub, `scn_001264` on (126,22,353), against three mature maples, four mature birches and three young birches. Horizontal range sets an upper bound on sources. Terrain, random trajectories and seed loss still determine actual arrivals. In the first pilot the first shrub, maple and mature birch releases occurred at ticks 2,316,000, 5,634,000 and 7,038,000. In the second they occurred at 2,316,000, 7,464,000 and 9,666,000. The shrub had two release opportunities before the first maple. One seed reached the gap from the first of these crops and none from the second. Shrub `scn_001841` germinated at 2,664,000, followed by maple `scn_003043` at 8,277,000.

The first gap birch, `scn_006540`, appeared at 19,962,000. Pioneers led days 7–41 and trees days 42–180. Opening overhang covered 31 faces. The first qualifying ten days were 34–43, with 55 total faces and 35 from new trees. Fresh coverage met the 16-face threshold on all 147 remaining days from day 34 and reached 64 at closing. All three birches, the one maple and two of nine shrubs were immigrants. Shrubs disappeared locally by day 100. At closing the three birches held 2,321 mass and the maple held 1,441.

The island began with 1,236 plants across nine species, reached 7,120 plants across seven species by day 120 and closed with 7,106 across seven, holding 4,601,032 mass. Every surviving species had direct parent–child overlap and at least three established children at both year ends. Four held ≥5% mass for every day of year three. Berry disappeared by day 35 and carrot dropped to zero three times, last by day 32. Globally 16,408 plants germinated and 109,645 seeds expired. The earlier pilot had 16,876 births and 79,799 expiries.

| Species | Year 2 living / established | Year 3 living / established | Final mass / share | Days ≥5% in year 3 |
| --- | ---: | ---: | ---: | ---: |
| Apple | 161 / 139 | 186 / 164 | 226,577 / 4.92% | 0 |
| Berry | 0 / 0 | 0 / 0 | 0 / 0.00% | 0 |
| Birch | 322 / 212 | 376 / 280 | 367,896 / 8.00% | 60 |
| Carrot | 0 / 0 | 0 / 0 | 0 / 0.00% | 0 |
| Maple | 170 / 135 | 208 / 179 | 186,121 / 4.05% | 0 |
| Oak | 8 / 7 | 11 / 10 | 10,827 / 0.24% | 0 |
| Pine | 2,271 / 1,416 | 2,734 / 1,970 | 2,525,733 / 54.89% | 60 |
| Round | 701 / 534 | 942 / 792 | 780,126 / 16.96% | 60 |
| Shrub | 3,487 / 3,200 | 2,649 / 2,476 | 503,752 / 10.95% | 60 |

The maximum live cohorts on a support fell from 14 to nine of 16. The new peak occurred at tick 41,133,000 on (428,19,194), all shrub. The largest seed stock on any support was 13 of 64 and the largest patch total was 46 of 1,024. No technical denial occurred. These maxima come from adding each viable release and removing each germination, expiry and excavation in `causes.csv` order. The island closed at `ffbb40539b58f61748119e577c4c4d9f1626bc1e83369bcdb0f303e72d3b7416` with ordered events `c0904e17ca1b2d12af2f69bd655f451f50dc732497fabc5fdf896120e2576d70`. It took 7,441.36 s with peak RSS 673,153,024 bytes. The independent verifier checked the full 25,921 samples and 181 checkpoints in 189.47 s. All 135 pilot arms passed verification, yielding 65,283 daily data rows across eight summaries.


### Second performance and presentation checks

Apple M2 Pro, Darwin 27.0.0 arm64, Go 1.27.4, Node 26.14.0 and pnpm 12.27.0. Use the [archive and production measurement commands](#reproducing-the-performance-comparison-and-look-inspection) above with `c53fb2d` replacing `0f559c3`. The cold comparison used 100,000 ticks and samples every 3,000. The original W3.1 archive is `.data/w4/ref-36a9729.diYcAYnG` and the second W4 archive is `.data/w4/ref-c53fb2d.v4rgbpuA`. Measurements are in `.data/w4/{pair-f2-36a9729,pair-f2-c53fb2d,abba-f2,frames-f2}.log`. Both procedures passed the original ceilings. Host load varied during the alternating six-pair comparison with the observer, hydrology, pilot and historical replay running concurrently. The higher W4 median under this load is insufficient evidence for a speedup.

| Measure | W3.1 | W4 | W4 / W3.1 |
| --- | ---: | ---: | ---: |
| Initial ticks/s | 26,682.48 | 26,569.62 | 0.996 |
| Initial maximum RSS, bytes | 235,257,856 | 235,814,912 | 1.002 |
| Median ticks/s | 17,145.06 | 22,731.68 | 1.326 |
| Median maximum RSS, bytes | 231,997,440 | 233,054,208 | 1.005 |
| Checkpoint, bytes | 10,612,683 | 11,536,135 | 1.087 |
| Resume, ns | 447,804,500 | 521,607,417 | 1.165 |

| Pair and order | W3.1 ticks/s | W4 ticks/s | W3.1 peak RSS in bytes | W4 peak RSS in bytes |
| --- | ---: | ---: | ---: | ---: |
| 1 AB | 13,757.90 | 14,832.63 | 229,949,440 | 231,981,056 |
| 2 BA | 23,310.96 | 24,661.75 | 236,306,432 | 243,089,408 |
| 3 AB | 16,062.62 | 20,801.60 | 226,836,480 | 228,294,656 |
| 4 BA | 15,733.31 | 18,289.80 | 219,578,368 | 219,037,696 |
| 5 AB | 18,227.49 | 26,416.27 | 237,158,400 | 242,597,888 |
| 6 BA | 26,084.63 | 26,118.05 | 234,045,440 | 234,127,360 |

The separate sparse, dense and expanded repeats saw 35,225,600, 35,749,888 and 39,600,128 bytes maximum RSS respectively. Every file except the timing-bearing report matched its original scale arm exactly. In the pilot matrix, the nine-plant plot recorded 18 visits on the first and last due interval and 594 overall. Both 144-plant plots recorded 288 on the first and last due intervals and 9,504 each overall. All three had 179 event bytes and zero vegetation parts. The 4× surrounding area left the dense core work unchanged. The cold seed-only, quiet interval and landmark tests also passed.

| Arm | Ticks/s | Event bytes total / simulated day | Max parts | Final compressed checkpoint / samples bytes |
| --- | ---: | --- | ---: | --- |
| Lineage seeded | 711,458 | 23,951 / 399 | 1 | 5,607 / 92,516,154 |
| Grove both | 726,592 | 2,081,261 / 11,563 | 1 | 28,931 / 432,892,496 |
| Forest basins | 378,118 | 30,737,332 / 170,763 | 1 | 42,194 / 440,907,809 |
| Forest island | 10,453 | 5,280,947,562 / 29,338,598 | 24 | 2,977,395 / 318,491,978 |

The separate W3 island hydrology regression on `c53fb2d` completed 51,840,000 ticks, two full years, in 4,211.79 s at 460,472,320 bytes maximum RSS. The original W3 forcing admitted 145,466,807,000 mL of rain. Peak finite volume was 6,974,750,000 mL. Water and nutrient residuals were zero. See `.data/w4/hydro-f2.log` and `.data/w4/ref-c53fb2d.v4rgbpuA/hydrology-island`.

Balanced Chrome at 1440 × 900, DPR 1, time scale 10 and five warm-up seconds recorded 1,658 live production frames over ticks 719–3,009. Intervals were 16.7 ms p50, 16.8 ms p95 and 16.8 ms p99, JS heap 77.38 MiB. There were no long frames or browser errors. Vite logged a proxy reset on teardown. The archive holds `frame-times.json` and `balanced.png`.

All five installed-Chrome viewer checks passed. Use the [private viewer commands](#reproducing-the-performance-comparison-and-look-inspection) with the new pilot root. The `final-{lineage,dry,deck,shade,grove}` directories hold the five `proof.json` files and 49 PNG captures. The public late join at tick 689 showed a dim dawn island with paths and shoreline visible. The private route remained unavailable on that runtime. The 390 × 844 mobile views show a fruiting carrot at 5,583,000, a sprout in the dry trial at 489,000, a lower sprout at 810,000 after deck removal, birch light falling from 46.9% to 21.5% at 3,000 and a fruiting shrub at 4,752,000. The west angle exposes `scn_000009` at (11,4,11) at tick 6,912,000 with light 85.3% → 39.2%. The closing grove view at 77,760,181 shows that bed empty, 130 living plants and 21,178 mass. The editable jump target retains the previous manually typed tick after a chart seek. The chart, inspector and history agree on the active tick. Keep the authored density.

### Historical failure replay · no validation credit

The controller separately reran the previously failed 20261219 island on `c53fb2d`. This checks whether the known failure still occurs. It contributes no new validation evidence. In the W4 archive above, run `./worldlab vegetation -case forest-island -seed 20261219 -ticks 77760000 -out regression` then `./worldlab verify-vegetation -out regression -csv historical.csv` in a fresh archive. Both exited 0. The simulation required 7,421.40 s and peak RSS 658,800,640 bytes. It produced 5,123,751,604 event bytes and at most 18 parts per tick. Verification took 189.73 s. `.data/w4/regression-f2.log` records both commands and the archive retains `regression/single` and `historical.csv`.

The busiest support held ten simultaneous cohorts. The largest seed stock at one support was 15 and the largest patch held 43. At the previous failure tick 68,745,000, (198,52,96) now held just two shrub seeds from two cohorts. No refusal occurred. The first gap shrub germinated at 7,980,000, the first maple at 8,319,000. Pioneers led days 19–27, trees days 28–180. The first ten qualifying canopy days were 34–43 with 37 total and 21 fresh faces. The final unions covered 64 total and 61 fresh faces. All four birches, all four maples and five of six shrubs immigrated into the gap. Shrubs disappeared there once. Two birches and a maple remained with 3,438 live mass.

Across the landscape 16,651 plants germinated and 106,432 seeds expired. The closing population held 7,128 live plants from seven species and 4,597,877 mass. All seven had parent–child overlap and the required established counts. Birch, pine, round and shrub exceeded the share threshold throughout the final year. The closing state was `8db4460ad7874e15a5b1d042700238c546296db5fda3e3f742e61f0b1d1b5880` and the ordered semantic events were `648c8ebbe58d683261e75f3a234542a65197e8758b8b031b11ccd6d19311297a`.

### Disposition before independent review

The full second pilot and the separate historical check passed. The single successful parent-only oak, the basin's late sustained closure and the island's reliance on one nearby pioneer remain risks. The prior historical result stays failed. An independent freeze review and the matching execution-plan entry must precede validation. The new seeds remain unused for simulation.

## Freeze 2 validation · 13 December 2026

The record above is the complete [second calibration](#fixed-scope-and-second-candidate) from `3a4b095`, SHA-256 `631aae621b3f6813506f40ece9a7f80ec33307e60421f30a87f83f1b278b7982`. The first release at `dea46ee` remains failed. The second review at `5fa1460`, recorded at `0604f13`, approved the new opening lists and kept the original gates. Results below use the shared profiles at `c53fb2d`.

Use the [validation commands](2026-12-12-world-4-vegetation.md#validation-after-freeze) in a fresh directory. The evidence here is in `.data/w4.qoaHfaou`. Before the first trial, `bash scripts/verify-vegetation.sh --freeze "$out"` reproduced both approved lists byte for byte, 132 arms at 20261208 and two at 20261220. Each repeat ran from a fresh initialization. Independent verifiers also wrote daily CSVs with `-csv "$dir.csv"` beside each result directory. A verifier failure can leave full diagnostic rows. Only its exit status certifies an arm.

### Freeze 2 controls

- **Lineage.** At tick 495,000 a carrot sprouted at (18, 4, 10). It fruited at 5,640,000 and released seeds at 6,504,000. The tracked seed at (20, 4, 8) sprouted at 6,954,000, fruited at 12,090,000 and released seeds at 12,954,000. The next tracked seed at (21, 4, 7) expired at 22,674,000. The plot had nine germinations, four annual deaths, five cold deaths, eight seed expiries and 1,501 nutrient units returned. No live carrots or viable seeds remained. The dry comparison died at 4,284,000. Empty ground had zero births. With and without the trace, state `4c66c41faeb02e0bb96e8aecc2d9db52335a3d0f715df92beecabfbf19129657` and ordered events `875cdf7574d7690a4f19cf34dae6fba06f86dab0576cf03abb010cb4eea56165` matched.
- **Competition.** At 9,000 a solitary carrot got 3 of 17 mL. Neither shared root received water and each saw 17 mL rival demand. At 27,000 the solitary carrot received its one nutrient unit and neither shared root did. Both comparisons matched under reversed IDs. At 9,000 the shaded birch received 193‰ effective light and the open birch 421‰ at 421‰ incident light. The obstacle denied expansion 691 times.
- **Geometry.** The original, shifted and rotated trials each germinated at 480,000. The upper bed at (9, 8, 9) exported one seed at 72,021. The lower bed at (9, 4, 9) gained a new plant at 552,000. The buried, edge and bare controls passed.
- **Products.** All 105 arms passed. The 21 product credits have matched unharvested controls and 63 total rejection checks.

The five grove arms each ran 180 days after the final clearance at tick 181. Times are absolute ticks.

| Arm | First gap oak | Gap births | Closing gap population | Outcome |
| --- | ---: | ---: | ---: | --- |
| Bank | 894,000 | 24 | 7 | Two fresh oaks from the local bank. |
| Parents | 1,659,000 | 26 | 8 | One immigrant oak. |
| Both | 894,000 | 18 | 8 | First shrub at 108,000. Two fresh oaks. |
| Neither | — | 0 | 0 | No germination anywhere. |
| Flood | — | 0 | 0 | All 180 days flooded in the gap. Seventeen recruits outside. |

With both sources, pioneers led on days 1–5, the two groups tied on day 6 and trees led on days 7–129. Fresh trees covered at least 50 of 64 faces on days 16–25. Nine of the 16 shrub recruits were immigrants. The gap lost all its oaks before closing. By day 180 shrubs held all 1,665 local live mass, and crowns from outside covered 12 gap faces. Across the whole grove 10 oaks and 94 shrubs held 17,658 mass. All five controls and their matched comparisons passed, for 130 arm executions.

### Freeze 2 basins

**All three basin histories failed independent verification.** Each simulation finished 77,760,000 ticks with 25,921 regular samples, 181 checkpoints, no recorded residual and no technical denial. Both 20261208 histories matched on all 193 canonical files, the report except throughput and 7,603 lines of daily summaries. The simulation commands exited 0. Each verifier exited 1.

#### Repeated seed 20261208

The first gap shrub germinated at 3,885,000. Shrubs led on days 9–180. No tree germinated in the opening. The first five-day pioneer window ended on day 13. No sustained fresh canopy or tree majority followed. Both verifiers stopped at succession. The daily counts below also show insufficient established species. Only shrub reached three established offspring and overlap at both year ends.

All four nearby birches at z=10 died from flooding at ticks 6,660,000–7,032,000 without dispersing. The nearby pines at z=15 released 16 seeds at 4,785,000. Four went off the map and 12 landed outside the gap. Those pines died from flooding at 13,155,000. At least half the gap flooded each day from 44 through 180. No tree seeds arrived there before that period. The gap received 91 shrub seeds and one birch seed across all three years.

The birch seed came from `scn_000037` at (16, 7, 2) and reached (8, 7, 2) at 32,469,000. A separate diagnostic build logged the existing eligibility and space checks at that bed and reproduced all 193 canonical files and every report field except throughput. The bed had suitable soil and no stem directly on it for all 15,097 updates. Exposure ranged from 0 to 4 mm. Conditions qualified on 5,959 updates. The seed accumulated the required 43,200,000 suitable ms at 33,288,000. None of the 5,816 subsequent or simultaneous sprout attempts had space. On 5,815 attempts a neighboring shrub intersected the 2 × 2 footprint. The remaining attempt was at 63,078,000, when a new shrub on (7, 7, 2) reserved overlapping space before x=8. The seed remained in the bank at closing. Early flooding affected parent survival, while lack of space blocked this later arrival.

All 16 gap births were shrubs, six from outside parents. Four survived with 535 mass and no tree cover. Globally 109 plants germinated and 275 seeds expired. Carrot disappeared. The closing population had 29 living stems from three species with 5,663 mass. State `4214813045d526b22f442b40d5c8f4c51b6ffc8aa5de976124401d03e0d4a0d9`, events `8f0d5f757ee00166335b7304b65d4ded15380775e7d318c9841b273f7c8a51d0`.

#### Held-out seed 20261220

The first shrub sprouted at 3,969,000 and the first birch at 12,531,000. Pioneers led days 10–75, trees days 76–82 and 85–90, pioneers again through the end. On days 59–68 new tree crowns covered at least 26 of the 64 faces. The majority and cover gates passed. At least half the opening flooded on every day from 45 through 180.

One pine and two birch seeds arrived before that flood interval. Both birches germinated, at 12,531,000 and 61,755,000. The first disappeared at 39,267,000 after nutrient stress. The second had enough suitable time by day 30, with adjacent shrubs through day 142. The pine seed at (5, 5, 7) accumulated enough suitable time by day 34 beside a shrub on (4, 5, 7). Its bed was flooded on every daily reading from day 37 on. It expired at 56,649,000. A later birch seed at (4, 6, 6) accumulated zero suitable time before closing. Of 16 shrub births, nine came from outside parents. One birch and three shrubs held 461 gap mass on day 180. All 18 faces under tree crowns then had cover from outside the gap.

The verifier failed on established species. Only shrub met the required count across both year ends. Globally all seven early pine recruits died in floods by 20,730,000. The eighth died for lack of nutrients at 45,642,000. The two remaining founder pines died of nutrient stress at 55,620,000 and 56,889,000. Carrot also disappeared. There were 114 births, 423 expiries and 25 living stems from two species with 3,498 closing mass. State `0a71ea455558f3aad4d892d4d811f30154282a817ced30809fef031ef9d234a4`, events `da6d45cb3036a7b35113a6e095988a2f735b9acb24afff2604bbad8faed3197a`.

| Seed / species | Year 2 live / established | Year 3 live / established | Closing mass / share | Year 3 days ≥5% |
| --- | ---: | ---: | ---: | ---: |
| 20261208 birch | 5 / 2 | 5 / 5 | 2,126 / 37.54% | 60 |
| 20261208 pine | 5 / 1 | 2 / 2 | 1,218 / 21.51% | 60 |
| 20261208 shrub | 14 / 13 | 22 / 21 | 2,319 / 40.95% | 60 |
| 20261220 birch | 4 / 1 | 5 / 4 | 1,233 / 35.25% | 60 |
| 20261220 pine | 2 / 0 | 0 / 0 | 0 / 0% | 11 |
| 20261220 shrub | 19 / 17 | 20 / 18 | 2,265 / 64.75% | 60 |

### Freeze 2 hydrology and observer

The same ten hydrology cases ran against a fresh `36a9729` archive and Freeze 2. All 23 arms passed under each version. The [W3.1 comparison](#hydrology-and-the-observer) above reproduced the same differences across the two versions, including the irrigation, wetland, flood and building values. Of 92 CSVs, 61 matched byte for byte. Eleven of 23 event digests matched. In the other 12 histories a diagnostic export confirmed the first difference at tick 33,000, a new vegetation event. All 11,235 W4 budget rows had zero water and nutrient residuals, including fractional water. No liquid capacity flag occurred.

The [five-arm Chrome procedure](#reproducing-the-performance-comparison-and-look-inspection) passed on the fresh `check-CASE` exports at seed 20261208. The 1440 × 900 and 390 × 844 captures include lineage, drought, deck removal, shade and replacement in the cleared grove. The live runtime lacked the private chart route. The live island at tick 237 retained visible paths, woodland and water. Keep the authored density. Some crowns still obscure the selected bed at close range.

The mobile view shows the replacement shrub at (11, 4, 11) bearing a full reed crop at 4,752,000. At 6,912,000 the west view and chart show `scn_000009`, 76.6% incident light and 35.2% effective light. The final chart shows 104 living plants with 17,658 mass, matching the export. The chart and scene display tick 77,760,181. The manual Go input retains the previous typed value.

### Freeze 2 islands

**All three island runs passed.** Each ran 77,760,000 ticks and the independent verifier checked 25,921 regular samples and 181 checkpoints. No residual or technical denial occurred. The two 20261208 runs matched on all 193 canonical files, all report fields except throughput and the 4,888-line daily CSV. Both seeds showed direct parent and established offspring overlap for all seven surviving species, with at least three established offspring each at both year ends. In both seeds carrot fell to zero twice and berry once. Neither returned by day 180.

| Seed | First shrub / tree in gap | Pioneer / tree majority days | First qualifying ten days | Minimum total / fresh faces | Closing total / fresh faces |
| --- | --- | --- | --- | --- | --- |
| 20261208 | 2,634,000 / 10,821,000 (birch) | 7–79 / 81–180 | 65–74 | 57 / 37 | 64 / 59 |
| 20261220 | 2,634,000 / 8,268,000 (maple) | 7–41 / 42–180 | 34–43 | 44 / 21 | 64 / 60 |

In the repeated gap the groups tied on day 80. Four of five birches and three of five shrubs came from outside the gap. Four birches remained with 3,167 mass. In the held-out gap all four birches, one maple and two of six shrubs came from outside parents. Two birches and a maple remained with 3,133 mass. Both gaps lost shrubs once. Fresh cover reached at least 16 faces on 116 and 147 days respectively.

Across the installed island 20261208 had 16,465 births, 109,959 seed expiries and 7,102 live stems with 4,570,032 mass at closing. The highest number of simultaneous cohorts was ten at tick 36,864,000 on (78, 29, 262). The busiest support held 16 seeds and the busiest patch held 44. The held-out run recorded 16,394 births, 105,616 expiries and 7,158 live stems with 4,607,322 mass at closing. It peaked at nine cohorts at 34,734,000 on (230, 28, 126), 11 seeds on a support and 41 in a patch.

| Seed / species | Year 2 live / established | Year 3 live / established | Closing mass / share | Year 3 days ≥5% |
| --- | ---: | ---: | ---: | ---: |
| 20261208 apple | 168 / 145 | 194 / 170 | 231,261 / 5.06% | 17 |
| 20261208 birch | 315 / 209 | 360 / 264 | 366,397 / 8.02% | 60 |
| 20261208 maple | 177 / 141 | 219 / 185 | 189,796 / 4.15% | 0 |
| 20261208 oak | 10 / 9 | 12 / 11 | 11,818 / 0.26% | 0 |
| 20261208 pine | 2,272 / 1,362 | 2,709 / 1,953 | 2,498,379 / 54.67% | 60 |
| 20261208 round | 705 / 547 | 958 / 729 | 771,694 / 16.89% | 60 |
| 20261208 shrub | 3,435 / 3,195 | 2,650 / 2,488 | 500,687 / 10.96% | 60 |
| 20261220 apple | 184 / 161 | 206 / 182 | 251,289 / 5.45% | 36 |
| 20261220 birch | 322 / 184 | 353 / 241 | 359,537 / 7.80% | 60 |
| 20261220 maple | 196 / 149 | 239 / 207 | 199,175 / 4.32% | 0 |
| 20261220 oak | 5 / 4 | 7 / 6 | 6,646 / 0.14% | 0 |
| 20261220 pine | 2,260 / 1,389 | 2,705 / 1,945 | 2,511,180 / 54.50% | 60 |
| 20261220 round | 719 / 575 | 972 / 780 | 773,825 / 16.80% | 60 |
| 20261220 shrub | 3,378 / 3,064 | 2,676 / 2,510 | 505,670 / 10.98% | 60 |

- 20261208, both runs. State `76f7f3797558d6e3b52c2bc616605d2604799dcf83717f72957b6062bd1f0a10`, events `6f46913845c0fec4430852c2aa27d28e7e2196e13e79a2036a90edc0c6b88012`.
- 20261220. State `b02fed03fd967bdd51ac816c4cee0dcb6f34042507294a2c848fcb112ad8936c`, events `67e6f9f9175906c42ba0e72dfe0153add301947ee040ef7f413eb78bf1e45924`.

### Freeze 2 forest costs

Measurements include competing jobs on the same host. The [matched performance comparisons](#second-performance-and-presentation-checks) remain the basis for the performance gate.

| Layout / label | Seconds | Peak RSS, bytes | Event bytes | Most parts per tick |
| --- | ---: | ---: | ---: | ---: |
| Basins first | 223.19 | 59,310,080 | 30,365,940 | 1 |
| Basins repeat | 206.24 | 46,694,400 | 30,365,940 | 1 |
| Basins held | 176.41 | 48,857,088 | 30,950,190 | 1 |
| Island first | 7,909.51 | 657,047,552 | 5,342,214,195 | 16 |
| Island repeat | 7,899.05 | 668,614,656 | 5,342,214,195 | 16 |
| Island held | 7,858.64 | 652,443,648 | 5,211,288,235 | 15 |

### Freeze 2 disposition

The private PostgreSQL tests passed without skips. The 62 asset checks, 2,393 fixture messages and production web build passed. During the overlapping runs, two Vitest cases exceeded five seconds. A second CI attempt exceeded the 150 ms Go export check at 256.896 ms. Under the race detector the stream test reached its context deadline and the lab package reached the ten-minute limit. The original failures remain recorded.

Once the long jobs finished, unchanged `make ci` passed, including the export check at 73.196 ms. Both restart observers and the log reported 365 mm after soil exchange at revision 1,704. The separate smoke-only carrot reached its age limit at tick 3,000. A fresh observer matched replay at cursor 7. The full race command passed in 358 s. The final wiki built in 5.32 s. The release checker also rejected missing data, a changed commitment, linked or duplicated repeats, an extra AppleDouble file and a changed event digest in disposable copies.

**Release blocked.** The final `bash scripts/verify-vegetation.sh "$out"` exited 1 in 270.71 s. It matched both input lists, inspected every opening, compared both pairs and verified the five controlled matrices. It stopped at the first basin's failed succession check. The separate verification commands covered every arm, including the remaining basins and all three islands. Of **136 arm executions, 133 passed and three failed**. No simulation was skipped or truncated. Preserve both failed freezes. Any further calibration requires a new freeze and unused validation seeds.

## Post-Freeze 2 diagnostics · 13 December 2026

### Two failed comparisons on the original valley stand

The second release failed three basin trials. For the first diagnostic, only the phase within maturity changed. Keep the opening from `4ee8b62`, including all stocks and the original measured gap at x 2–9, z 0–7 and reference at x 2–9, z 8–15. Number the trees in founder order, starting at zero within each stand. Apply `950 − 50 × ordinal` permille to the six upper and eight lower trees. Repeat the same five climates with a later first crop at `825 − 25 × ordinal` permille. All ten histories reached tick 77,760,000. The test used the pilot and **every** previously measured climate. These are regressions and earn no validation credit.

Each interval below gives inclusive days of strict gap biomass majority. P denotes pioneers and T denotes trees. A blank part of a season had no majority. The birch and pine columns count established offspring on days 120 and 180. The independent verifier requires at least three of a species on both dates along with overlapping generations. At least two species must qualify.

| Phase start | Climate | Majority intervals | Birch | Pine | Result |
| --- | --- | --- | --- | --- | --- |
| 950 | 20261211 | P 3–25, T 26–49, P 50–180 | 2/2 | 1/2 | Failed diversity |
| 950 | 20261207 | T 10–136, P 137–180 | 2/2 | 1/5 | Failed succession |
| 950 | 20261219 | P 3–31, T 32–49, P 50–180 | 1/2 | 4/5 | Passed |
| 950 | 20261208 | T 7–49, P 50–180 | 0/3 | 1/1 | Failed succession |
| 950 | 20261220 | T 10–143 and 152–180 | 3/5 | 2/1 | Failed succession |
| 825 | 20261211 | P 3–39, T 40–48, P 49–180 | 1/2 | 3/5 | Passed |
| 825 | 20261207 | T 12–138 and 152–180 | 2/2 | 2/4 | Failed succession |
| 825 | 20261219 | P 3–48, T 49, P 50–180 | 0/0 | 1/2 | Failed succession |
| 825 | 20261208 | T 11–48, P 49–180 | 0/2 | 2/7 | Failed succession |
| 825 | 20261220 | T 15–19, P 20–180 | 2/3 | 1/4 | Failed succession |

Every lower tree released seed before flooding killed all eight lower trees in all ten histories. Each treatment passed just once. The later schedule supplied no shrub seed to the gap through day 10 in 20261207 or 20261208. Birch supplied two and three seeds respectively. All six upper trees eventually died from nutrient stress in four later-schedule histories. In 20261219 one died from shade, five from nutrient stress. Flooding killed all six new birches and eight of twelve new pines globally in that history. One birch seed and 88 shrub seeds landed in the gap. Trees led there for only one day. In 20261220 one pine seed and 99 shrub seeds landed there. Staggering the initial crops alone did not establish reliable succession and replacement.

Raw evidence under `.data/w4.qW55Xfnw` preserves both source patches, independent CSV summaries, complete exports and failed exit logs. The first comparison used `pilot-forest-basins` and `prior-<seed>`. The second used the same names under `phase825/`. Each comparison used `vegetation -case forest-basins -seed "$seed" -out "$trial"` and `verify-vegetation -out "$trial" -csv "$daily"`. The new reference stand below changes the initial population. **The sparse valley comparison remains unsuccessful.**

### Upland strips failed all five climates

Under `bbe6f02` and `dec2bbd` the next comparison kept the exact landforms and named carrots. It used all suitable level 2 × 2 footprints on a regular lattice in the upper half of the exposed grass elevations, including the midpoint. The forest arose solely from opening geometry and available space. A tree stem is two blocks wide. The mature crown radius is four blocks. Place strips every six radii along x, starting the first tree row one radius inside the strip. Put the second row one radius farther along x. Start at z = 1 and recur every four blocks. The two shrub margins lie one stem width outside the two tree rows. Ignore occupied, uneven and non-grass beds. The selector runs afterwards.

The exposed heights ranged from 4 to 8. For each of `start = 4, 28` in order, use the following row order. Each pair below gives (z, y) of the supports.

| (z, y) | x = start | x = start + 4 | Shrub supports |
| --- | --- | --- | --- |
| (1, 7) | Birch 825 | Pine 800 | start − 2, start + 6 |
| (5, 6) | Pine 775 | Birch 750 | start − 2, start + 6 except x 34 at spring |
| (25, 6) | Birch 725 | Pine 700 | start − 2, start + 6 |
| (29, 7) | Pine 675 | Birch 650 | start − 2, start + 6 |

Each line placed the two mature trees and then the two fruiting shrubs at 500‰ where eligible. Each had age 216,000,000 ms, condition 900‰, base biomass 64, reserve 24 and the usual opening products of its species and stage. There were 16 trees and 15 shrubs. The unchanged selector measured x 1–8, z 8–15 against x 1–8, z 0–7. Pilot input `9581cc72859be33b646307bbe8c5234b74e40550fc359ee7233dc5b678e1ba18`, run `08916b03a864e39528f23eed3f55eb281ed782bedd8249309520188b24a36f48`. Full histories and evidence remain in `.data/w4.qW55Xfnw/uplands`.

| Climate | Gap majority | First day flooded on ≥32 faces through day 180 | Longest consecutive days with ≥16 tree faces including fresh cover | Pine established 120/180 |
| --- | --- | ---: | ---: | --- |
| 20261211 | T 12–27, P 28–29 and 31–35 | 27 | 0 | 2/6 |
| 20261207 | T 12–30, P 32–42 | 27 | 6 | 7/7 |
| 20261219 | T 11–32, P 33–43 | 29 | 9 | 5/7 |
| 20261208 | P 3–42 | 22 | 0 | 5/6 |
| 20261220 | T 12–33 | 28 | 9 | 3/6 |

All five histories reached day 180, then failed independent succession verification. The gap was empty from day 44 onward in all five. The opening placed each birch under two taller pine crowns. Every birch measured zero effective light at opening and died of shade. There were zero birch births and zero established birch offspring in every run. Four pine founders flooded and four exhausted nutrients in every run. This distinguishes two failures. The dense grid excluded birch from the replacement population. The unassisted observation patch lay in a persistently flooded valley.

### Forest edge comparison failed two of five climates

Amendments `1098082`, `1aeccae` and `3a56bac` used one final spacing correction before running the trial. The southern eight rows in each catchment have elevations 5, 6, 6, 6, 7, 7, 7, 8. On rows 24, 27 and 30 the next row rises into the two-block sprout footprint. Row 31 has no space beyond the edge. That rules out an uninterrupted 8 × 8 southern gap even without any planting. On a descending slope, the normal clearance test can accept a footprint rooted on the higher edge. The last comparison used exactly that test.

Orient the belts along the long axis. Reserve one crown diameter of legal sprout supports plus one block for the far edge of the last sprout. The pitch in both directions is the first block outside a mature tree crown, five blocks. Start the along-belt positions at half the pitch rounded down. Test the shrub position two blocks beyond each tree slot. Filter each slot separately for exposed grass strictly above the lowest grass and normal sprout clearance against the pre-existing occupants. Apply the rule before assigning the experiment seed. All age, nutrient, condition, product and biomass conventions match the preceding comparison. No seed lots, weather inputs or commands were added. The geometry, growth, allocation, selection, accounting and success criteria remained unchanged.

| Support row (z, y) | Accepted tree x in order | Accepted shrub x in order |
| --- | --- | --- |
| (9, 5) | 2, 7, 12, 17, 27, 32, 37, 42 | 4, 9, 14, 19, 29, 34, 39, 44 |
| (29, 7) | 2, 7, 12, 17, 22, 27, 32, 37, 42 | 4, 9, 14, 19, 29, 34, 39, 44 |

Use the two rows in that order. Visit each tree slot, then the corresponding shrub slot. Alternate mature birch and pine by successful tree ordinal starting with birch on each belt. Repeat 825, 800, 775, 750, 725, 700, 675, 650‰ within each belt. All shrubs started fruiting at 500‰. The opening selector returned the original measured gap x 2–9, z 0–7, median height 6.5. Its reference x 2–9, z 8–15 had median height 4. The named plants and 33 founders had 2,686 mass units and 1,016 live nutrient units including products. The pilot input was `8371a68500fc972f40f67d6dd122951ae7696a089ad1174f7642f72da8d22e50`, run `065789a5de530acefa6eafa739450589d0eee9273b7c6baa5df15a5227e89393`.

All 17 trees saw the full incident light at opening. Only three shrubs received positive light, 230, 223 and 241‰ in the pilot. Before running the five histories, the pilot opening established that the two shrubs in the reference square were fully shaded. The third shrub in dispersal range was also fully shaded. These plants had fruit already, so the test measured whether their first crops actually arrived and established.

| Climate | Gap majority | Fresh canopy intervals¹ | Birch 120/180 | Pine 120/180 | Shrub 120/180 | Verdict |
| --- | --- | --- | --- | --- | --- | --- |
| 20261211 | P 3–31, T 32–41, P 42–49, T 51–54, P 56–57, T 58, P 59–180 | 24–63 | 6/12 | 2/4 | 6/9 | Passed |
| 20261207 | T 10–180 | 22–174 | 5/4 | 7/5 | 2/5 | Failed succession |
| 20261219 | P 3–14, T 15–146 | 22–109 and 127–146 | 2/4 | 6/6 | 0/0 | Failed diversity |
| 20261208 | P 3–70, T 71–81, P 82–180 | 67–83 | 2/3 | 5/7 | 4/12 | Passed |
| 20261220 | P 3–48, T 49–60, P 61–180 | 24–60 | 3/7 | 3/2 | 11/16 | Passed |

¹ At least 16 unique tree-covered faces with positive new in-gap tree contribution each day. Across the first ten qualifying days, minimum total and fresh faces respectively were 48/40, 53/37, 61/42, 35/35 and 46/28. Initial overhang never earned credit. The pilot produced 21 shrub and two pine births in the gap. Five shrubs and both pines immigrated. At day 180 only five shrubs remained inside the gap. Birch, pine and shrub accounted for 48.94%, 33.18% and 17.89% of global live mass respectively. The total global closing mass was 6,161. The pilot recorded 285 expiries, 187 off-map seeds, zero capacity denials, zero denied expansions and zero mass, nutrient and water residuals.

**The shade problem came from the opening arrangement.** An independent all-pairs calculation, without the kernel's spatial index, exactly reproduced all 550 opening light readings across the 20 histories. A taller birch or pine contributes 540‰ shade within four blocks, excluding itself. Two such crowns at distances two and three saturate the 1,000‰ cap. Thirteen belt shrubs were under two crowns. The other three each saw 46% of the available light before integer rounding. The observation area itself had 46 unshaded supports at shrub sprout height, 15 with one tree crown and three with two. The failure is consistent with the specified bounded additive law.

The three nearby shrubs released nine seeds at tick 648,000 and all died in shade at tick 3,528,000 before a second release. In table order they supplied 2, 0, 1, 3 and 2 gap landings. In 20261207 four tree seeds arrived by day 10. The lone new shrub arrived at tick 18,171,000 after 42 days, too late for the 30-day deadline. In 20261219 the shrub population went extinct across the whole plot. Of 40 shrub recruits, 25 flooded, nine died from shade, four starved and two exhausted nutrients. Pine alone had three or more established offspring at both dates. This is a second, distinct reason for rejecting the comparison.

The five belt histories took 139.14, 139.32, 136.14, 139.74 and 139.61 seconds respectively. Peak RSS ranged from 45,219,840 through 60,620,800 bytes. All produced at most one event part per tick. The pilot produced 30,612,696 event bytes and verified in 41.81 s. The pilot closing hash was `0ff99706e2c5b1dc24ca8d71875fafab78231c428ada682c05400d98b5f2a92f` and the ordered event digest was `6e09336eefb3a9bd4f78d6b7d49cac8459c2277934d3452bd92ddbbb19d453e1`. See `.data/w4.qW55Xfnw/belts` for all five archives.

### Prospective light test failed on opposite outcomes

Under `7fa6cf7` the same candidate slots were processed in two passes, first all eligible shrub positions and then all eligible tree positions in the original spatial order. Check the entire prospective stand against each founder's own stage minimum under an unobstructed 1,000‰ sky. Reject any addition that would prevent one of those plants from meeting its minimum. Use accepted tree ordinal within each belt to determine species and phase. There is no intervention after opening.

Both belts retained all eight shrubs each, at the exact supports and phases in the previous table. At z 9, y 5 the admitted positions were x 2, 12, 27, 37 in order. At z 29, y 7 they were x 2, 12, 22, 27, 37. The sequences were birch 825, pine 800, birch 775, pine 750 with the longer belt adding birch 725. All nine trees had full potential light. Thirteen shrubs retained 460‰ and three retained 1,000‰. On the pilot's actual opening the shrub readings ranged from 210 to 526‰, above the 200‰ shrub minimum. Independent all-pairs checks matched all 135 opening readings across the five climates. The rotated irregular terrace test compared the predicted light to the simulation there too. There was no change to the selector or measured region. At sprout height 55 gap supports were unshaded and nine lay beneath one tree crown each.

| Climate | Gap majority | Fresh canopy intervals | Birch 120/180 | Pine 120/180 | Shrub 120/180 | Verdict |
| --- | --- | --- | --- | --- | --- | --- |
| 20261211 | P 3–86, T 87, P 88–99, T 100–116, P 117–141, T 142–180 | 68–87 and 123–180 | 3/4 | 7/8 | 11/8 | Passed |
| 20261207 | T 10–180 | 22–180 | 5/4 | 3/4 | 11/8 | Failed succession |
| 20261219 | P 3–18, T 19–108 | 22–108 | 6/7 | 0/2 | 4/6 | Passed |
| 20261208 | P 3–180 | None | 0/2 | 5/3 | 22/24 | Failed succession |
| 20261220 | P 3–14, T 15–21, P 22–31, T 32–145 | 22–145 | 4/4 | 4/3 | 11/10 | Passed |

Prospective admission relieved the shortage of lasting sources. The same three nearby shrubs released 36, 36, 33, 33 and 33 seeds, with 6, 3, 4, 8 and 4 arrivals inside the gap in table order. This still did not ensure the order of succession.

- In 20261207 two birch seeds and no shrub seeds landed in the gap through day 10. Birch recruited at tick 4,266,000. The first shrub landing came at 4,830,000 and the first shrub recruited at 5,172,000. There were six shrub births in the gap, but trees led every day from day 10 through 180.
- In 20261208 the gap received 116 shrub seeds across all generations and only two tree seeds. Both pines landed at tick 3,582,000. One at (6, 6, 5) expired at 55,422,000. The other at (8, 7, 3) germinated at 32,325,000. Owner `scn_000140` measured full incident light and water grants on its daily sprout samples. Nutrients were the recorded limit from tick 33,264,000 and the loss cause at tick 34,920,000. It never made a crown. Shrubs led every day from day 3 through 180.

The pilot's first ten qualifying canopy days started on day 68 with a minimum 21 covered faces, all 21 supplied by new gap trees. The gap held one birch and one shrub on day 180. The input and run hashes were `b2d0d91e53431c032db9e89f23bbdf3eb4a5237a74de10d59247f81474d87d17` and `0a854b480b178a7a96162aea572242a4c26d8c5364202c7250814773a674cd00`. Final state `8cedff7ba2dd7011c15a32a2b8cf650dc93800849e61044f6defa87c00a5ece7`, ordered events `cd0693e9f52da856905f7b15a761b4ed04be7b02d48d1b6b84bdacdb94241fdc`. All five histories reached tick 77,760,000 and took 134.32, 134.22, 132.65, 135.64 and 134.91 s. Peak RSS was at most 54,771,712 bytes and every run used at most one event part per tick. The pilot produced 30,826,907 event bytes and verified in 44.09 s. See `.data/w4.qW55Xfnw/opening-light`.

### Diagnostic provenance and unaffected controls

All 25 comparisons above ran for three complete years. Across those histories the mass, nutrient and water residuals, capacity denials and denied expansions were all zero. Only eight histories passed their ecological tests. No treatment passed the five-climate requirement. These comparisons used the pilot and previously observed climates exclusively.

The original Go sources are still available at `65ffc74`. For each diagnostic, apply the indicated patch from `.data/w4.qW55Xfnw` to a clean copy of that revision. Each patch contains only the basin setup and its tests. All ten source file versions across five archived pairs were reconstructed with `patch -p1` and verified against the recorded SHA-256 lists. The simulation binaries were hash checked separately. The shared sources are unchanged. Retain the archived trial logs, input and run hashes, closing state and ordered event digests in `check-archives.log` and `opening-light/check-archives.log`.

| Trial patch | SHA-256 |
| --- | --- |
| `candidate-1.patch` | `3e12e760e96897b33262dcb58c9d5384ee30bd04895947fe5e20a45e2e9e0789` |
| `phase825/candidate.patch` | `37a582c84c0dce0a8e9724bb479e52b075936d625b618b00053b5c5a89732ff0` |
| `uplands/candidate.patch` | `d7917c0848558b631a83de2facd631abe83d914eb9904f2d1bc637c8564de031` |
| `belts/candidate.patch` | `1cb26d7dd0daf429b58e480d667acc78104b46403d7166c246b27afc4d0b859f` |
| `opening-light/candidate.patch` | `1ae302f36ad6ca9273ec3ae6e871e2de8ee10090f5ac413717a138eceafaa76d` |

From the archive root, `shasum -a 256 -c basin-histories.sha256` checked 3,948 files and `shasum -a 256 -c admission-histories.sha256` checked 987 more. List digests were `2e8cef283a1ae36735bf45b52dcc41b1512e73533220927f76d9ff3d3903c65d` and `f9587ba79927f7683f528eccd45ddc566ea70c038e99b4a265255f3a6b15cef2`. The independent summaries contain 7,602 rows plus one header per basin trial, even for ecological failures. Reproduce with one clean directory per patch and the following commands. Keep the failed verifier exits.

```sh
go build -o "$scratch/worldlab" ./cmd/worldlab
for seed in 20261211 20261207 20261219 20261208 20261220
do
  "$scratch/worldlab" vegetation -case forest-basins -seed "$seed" -out "$scratch/$seed" || exit 1
  "$scratch/worldlab" verify-vegetation -out "$scratch/$seed" -csv "$scratch/$seed.csv" ||
    printf 'Ecological or verification failure on %s\n' "$seed"
done
```

The control repeats used the first archived binary, which differed from the baseline only in the basin experiment and its tests. The restored baseline binary then independently verified their exports and reproduced the exact daily summaries. The paired W3.1/W4 costs, W3-only two-year hydrology and balanced production frame timings in Freeze 2 remain applicable. `git diff --name-only c53fb2d..7fa6cf7 -- internal/world internal/runtime cmd/runtime cmd/worldlab worlds assets/runtime apps/web ':!*.md'` is empty. The observer, world, profiles, hydrology, reference cases, installed island and runtime inputs are identical. On the same M2 Pro these existing measurements include 26,569.62 W4 ticks/s against 26,682.48 on W3.1, zero two-year hydrology residuals and live p95 16.8 ms at 1440 × 900.

| Repeated case | Arms | Generation time, s | Maximum RSS, bytes | Files checked apart from reports and daily summaries |
| --- | ---: | ---: | ---: | ---: |
| Lineage | 4 | 81.63 | 35,864,576 | 547 |
| Competition | 9 | 21.39 | 35,586,048 | 207 |
| Grove | 5 | 591.36 | 60,604,416 | 1,885 |
| Geometry | 7 | 17.78 | 36,847,616 | 171 |
| Products | 105 | 5.42 | 46,153,728 | 2,205 |
| Scale | 3 | 0.59 | 40,239,104 | 42 |

All 133 control arms passed. Compared with the second pilot, all 5,057 files matched byte for byte, including actual inputs. The 133 reports agreed after excluding only measured throughput. The six independent summaries agreed on all 52,794 daily rows. A second timed scale run measured 1,126,409.42, 817,465.42 and 840,153.45 ticks/s for sparse, dense and expanded. Local visits were 594, 9,504 and 9,504. All 42 files outside the three reports matched the first run again.

Fresh Chrome checks at the same balanced settings passed seeded and dry lineage, elevated deck, shade competition and both-source grove. All five proof files matched the recorded run digests. The 49 images include five mobile inspections, a live runtime check, a close view of the shaded shrub at tick 6,912,000 with incident light 85.3% and effective light 39.2%, and the wide closing stand at tick 77,760,181 with 130 plants and 21,178 mass. See `.data/w4.qW55Xfnw/final-{lineage,dry,deck,shade,grove}` and `browser.log`. The test suites and production web build passed. This calibration used no database URL, so the PostgreSQL tests were skipped.

### Independent island repeat and disposition

The unchanged 20261211 island reached tick 77,760,000 in 6,683.95 s at 658,587,648 bytes peak RSS. Independent verification took 184.46 s at 623,689,728 bytes peak RSS. Both exited zero. Every one of 193 canonical files, the report apart from throughput and all 4,887 daily summary rows matched the earlier pilot at `c53fb2d`. See `.data/w4.qW55Xfnw/{forest-island.log,cert-pilot-forest-island.csv,comp-3.log}`. Input `5cfae1fed0aac5100a5458a23b106432d3f1f12a5dd393ef83757a1b66426e8b`, run `9ff013f634daea5f2dbf85eeac16caa71c54d295103f3feb8e4b423c0850aeed`, closing hash `ffbb40539b58f61748119e577c4c4d9f1626bc1e83369bcdb0f303e72d3b7416` and ordered events `c0904e17ca1b2d12af2f69bd655f451f50dc732497fabc5fdf896120e2576d70`.

Pioneers led on days 7–41 and trees on days 42–180. Each of the first ten qualifying canopy days, 34–43, had 55 covered and 35 fresh faces. The gap had 64 fresh faces on day 180. The island closed with 7,106 live plants in seven species, 16,408 births, 109,645 expiries, 3,188 denied expansions and zero capacity denials. Mass, nutrients and water all closed with zero residuals. The run emitted 5,280,947,562 event bytes with a peak of 24 parts.

**The W4 gate remains open.** The [25 measured basin trials](../evidence/2026-12-13-w4-basins.csv) did not establish one opening that passed in all five known climates. None of these diagnostic patches was adopted. There is no third freeze or new validation. The unchanged simulations and independent checks here used the implementation at `65ffc74` with the recorded basin experiments. These historical results make no claim about subsequent changes to validation code.

## How the verifier reads the fixed gates · 14 December 2026

This note records interpretation choices in the independent verifier. It changes no code, threshold or verdict. The checks quoted below entered the verifier in `c19a8e0`, and the parentless opening-lot seeds in `2f43b40`, both part of the Freeze 1 candidate. Those lines are unchanged at `0bcb76d`. The gate text in [Gates fixed before validation](#gates-fixed-before-validation) stays as preregistered. A future freeze should either adopt these readings in its gate text or change the verifier before validation, not after.

- **Geometry, "first establishment".** The gate requires identical first establishment time for the translated and rotated trials. `armProof.firstBirth` in [the gate checks](../../../cmd/worldlab/vegetation_verify_gates.go) is the tick of the first germination receipt, set when the recruit is created in `vegetation_verify_receipts.go`. The verifier does not wait for the young stage. The deck control likewise compares first germination ticks.
- **Geometry, "one survivor of two competing seeds".** The verifier requires exactly one `germination` cause in each of the base, shifted and turned arms. It does not check that the germinated plant survives to establishment.
- **Canopy day.** The gate requires a contribution from a tree newly rooted inside the gap. The verifier counts a day when the tree crown union covers at least 16 faces and at least one of them comes from such a tree (`g.fresh > 0`). One fresh face is enough.
- **Parent–child overlap.** A species gains its overlap flag the first time a census sample shows an established child while its parent is alive. Forest cases take the census daily. The flag is never cleared, so a parent that dies later still counts for year 2 and year 3.
- **Established offspring.** The census in `vegetation_verify_population.go` counts a plant as established when it has a traced parent and a stage past sprout and not withered. Recruits from opening seed lots have no parent, so they never count as established offspring, whatever their stage.
