# One workshop from spawn · re-recorded 24 December 2026

**Scouted again under [one weather](../../../adr/0032-needs-and-one-weather.md).** The survey
found the same 298 commands at the same ticks, with one difference: fewer plants had sprouted
elsewhere before the three crops did, so **0178–0180** clear `scn_001428`, `scn_001429` and
`scn_001430` instead of `scn_001512`, `scn_001513` and `scn_001514`. The old list stopped there,
at tick 6,126,736. The 894 action events, the inventory and every payment are as before. The
trip closes at cursor 11,151 instead of 14,759: it is all water, 9,177 `flow` updates instead
of 12,745, because it now rains on all of the island at once. The body's needs change during
the trip, and the verifier works them out by itself after every command.

**All fourteen chains pass on the island of block world plan 6.** That plan
rebuilt the buildings and moved the protocol to 9.4.0, yet the route needed
no re-scout. The 298 commands of 19 December, their ticks and their 68
intervals all hold, and a fresh survey wrote the same command list. Only the
event numbers and the hashes changed. In the [action index](chains.csv) the
event numbers first differ during the sleep **0081** (ticks 9,098–71,098),
and the trip closes at cursor 14,759 instead of 14,575.

It was recorded and verified once more the same day, after the creature's
asset gained new clips. The commands, the ticks, the events and the action
index came out byte for byte the same. The bundle names the asset catalog, so
the bundle, the inputs, the run, the windows and the closing state have new
hashes, given [below](#reproduce-and-verify).

**The 184 extra events are all water flow.** The same commands recorded from
`main` (`571a476`) close at 14,575. The two trips have the same 894 action
events and the same 37 flowing or pooled bodies at the same anchors, with none
added. Only the number of `flow` updates differs, 12,745 against 12,561, most
of it in `wb_brook_05` (+95), `wb_rim_18` (+51) and `wb_creek_07` (+34). The
likely cause is that the buildings, ruins and rocks are now blocks that shed
rain onto the ground beside them; this was not tested on its own.

The route itself dates from 19 December. The [island
redesign](../../../adr/0023-island-redesign.md) (W2.2) moved every source,
so the route was re-scouted and the trip recorded again from spawn. The
full verifier replayed the frozen list and checked all 68 intervals from
their saved checkpoints. The closing hash, cursor, ordered events and
transfer accounting matched. The record of the first trip, on the
pre-W2.2 island, is kept [below](#pre-w22-record--16-december-2026). This
short trip makes no claim about the
[W4 succession gate](../../plans/2026-12-10-world-first.md).

On seed 20261207 the creature began with three berries, two carrot seeds
and 16 slots, as before. It returned to its own kiln by torchlight and
built the last wall at tick 7,215,621. The [298 commands](commands.jsonl)
cover 16.70 island days, including the final walk and 1,000 ms wait. The
trip now runs into summer: the sown crops matured 14.1 days after the
opening, and the old oak offered no sap at 15.2 days and full sap at 16.2. The
[action index](chains.csv) joins each command to its ticks, inclusive
event range, inventory change, payment sources, placed or harvested IDs,
slot count and light reading. All measurements below come from one fresh
installed island.

## Fourteen results

Numbers such as **0099** abbreviate `cmd_trial0099`. In the index, the
chain number groups an action with its principal demonstration. Follow
`paidBy` across rows for shared ingredients, and `load` from a collection
to its prepaid batch. A collection credits the output only once. The
`observed` column gives the recorder's finding for that chain. The light
column is the reading the command was issued on.

| # | Evidence on this trip | Result at completion |
| --- | --- | --- |
| 1 | **0044** made the knife. **0082–0087** supplied the workbench and placed it as `ent_000002`. **0088** used that bench and **0089** placed the stool as `ent_000003`. | **0090** rested there at 71,327. The knife remained in the pack. |
| 2 | **0132–0135** made wet clay. **0141, 0144, 0147, 0150** fired four separate batches. **0153** used all four collected bricks and the second mortar. | **0155** built the brick wall at 78,307. |
| 3 | **0117** and **0118** each spent one sand, one clay and one litre. | The two portions went to **0121** at 72,496 and **0153** at 78,180. |
| 4 | **0119–0121** made two cobbles and a mortar-bound wall. **0123** built it. | **0124** recovered only the wall at 72,686. **0125** rebuilt it at 72,747. |
| 5 | **0131 → 0137** supplied charcoal for **0138 → 0140**. **0157** used that glass at the bench. | **0159** placed window `ent_000008` at 78,495. The later covered reading was 337‰. |
| 6 | **0108** sorted the quarry ore. **0114 → 0129** used it with charcoal for pick **0130**. The pick dug coal **0206** and iron ore **0208** in 28 and 42 ticks, half the time by hand. **0210 → 0212** used both for axe **0213**. | **0215** cleared pine `scn_000836` in 40 ticks, half the time by hand, yielding four logs and bark at 6,132,520. |
| 7 | **0189, 0197–0199** made four thatch. **0200** bound them with rope. | **0278** placed the roof at (245,33,266) at 6,134,302. |
| 8 | **0178–0179** harvested the two sown flax plants. **0182–0187** wove three cloth. **0188** spent two and one rope on a bag. | **0190** filled slot 17 at 6,127,128. Capacity rose to 24. |
| 9 | The wild flax rope **0005** went to mill **0103**. Reed ropes **0106** and **0107** went to bag **0188** and roof **0200**. | All three portions were spent by 6,127,450. |
| 10 | **0180** harvested the sown wheat. **0195** milled one grain. **0196 → 0203** baked the flour with water and two twigs. | **0204** ate the bread at 6,128,044. |
| 11 | **0023** made juice from the opening fruit and one litre. **0094** loaded the still at 71,439. It became ready at 503,439 during sleep. | **0162** collected at 510,583. **0163** drank the serving at 510,604. |
| 12 | **0285** tapped two sap. **0287–0288** used one for torch `ent_000012`. **0290 → 0292** used the other for glue under 300‰ torch light. **0293** bound the cobbles from **0190** and **0201**. | **0295** built the second stone wall at 7,215,621 in zero daylight. |
| 13 | **0001** and **0009** supplied one mushroom and one herb for the two dyes in **0010**. **0116** and **0191** each spent one. | **0126** built the coloured plank at 72,768. **0193** hung the cloth as `ent_000009` at 6,127,248. |
| 14 | **0243–0244** raised a dirt bed. **0245–0269** watered it. **0270** dug one mud. **0271–0272** mixed daub and made the wall. | **0274** built the wattle wall at 6,134,234. |

## What determined the route

The new island has the same cast of places in new shapes. Each source
moved to its nearest equivalent; the window pier, cloth, glued wall and
shelter bed moved to the flat yard west of the spawn pad. The last wild
ingredient here was a herb at tick 1,323. The creature left the wild
wheat standing. It took the flax seed before clearing that founder, then
spent its three fibres entirely on rope. The next fibre or grain entered
the pack from these paid recruits, sown on the tilled bed of the kitchen
knoll.

| Sown support | Sow tick | Irrigation tick | Germinated owner | Harvest tick | Credit |
| --- | ---: | ---: | --- | ---: | --- |
| (262,26,278) | 1,824 | 1,845 | `scn_001428` | 6,126,767 | 3 fibre |
| (264,26,278) | 1,866 | 1,887 | `scn_001429` | 6,126,798 | 3 fibre |
| (266,26,278) | 1,908 | 1,929 | `scn_001430` | 6,126,829 | 3 wheat |

All three seeds germinated at tick 3,117,000, reached young at 4,062,000
and matured at 6,087,000, 14.1 days after the opening. The harvest loop checks all three
crops once a day and allows 24 checks. The west cell, (262,26,278), is
the bed's driest: see [Known limits](../../../adr/0023-island-redesign.md#known-limits).

The still and kiln ran together. At 71,560 the kiln held a driftwood log
and two twigs under restricted air. While it fired, the creature went to
the bench, made the loom and mill, and installed them as `ent_000006` and
`ent_000007` by 71,752. It finished sorting ore and splitting logs,
returned to the ready kiln and collected at 72,339.

At the old oak the observation at 6,566,585 still offered only twigs. At
6,998,586 the oak was fruiting with full sap. Knife gather **0285**
credited two units at 6,998,607. The creature placed the torch, slept
half a day, and loaded the last batch at 7,214,842. The glue was ready at
7,215,442.

## Stock, shelter and water

- **Wood and fuel.** Two young pines on the north-west ridge, two
  driftwood props on the east beach and a third young pine south of home
  supplied the logs before the axe. The trip gained 12 logs and spent 9.
  Of 28 planks it spent 25 and kept 3. All 15 oak twigs were spent. The second ingot used dug coal.
- **Masonry.** Nine stone, ten clay and three sand were gathered and
  spent. 15 reeds went to rope, thatch and daub.
- **Water.** All 36 litres came from `wb_pond`, drawn from the standing
  spot (13.75, 3, 5.25) at cell (284,21,266). Recipes consumed 8 litres.
  Three went to the garden and 25 to the isolated bed at (249,29,268).
  That bed reached 25,000 of 25,000 mL at 6,134,124. The mud dig followed
  21 ticks later, before the next soil step. No water remained in the
  pack.
- **Shelter.** The roof is in the southwest weather region. At tick
  6,134,308 work light under the thatch measured 337‰ with regional
  daylight 0.674044. A scratch probe of the
  19 December recording, not committed and not repeated, found rain first reaching the
  thatch at tick 6,213,750, in a half-day with 1 mm in the southwest.
- **Closing balance.** The 11 occupied slots held 3 logs, 3 planks, the
  bag, 1 bark, 2 flax fibre, 3 saplings, 2 wheat, 2 carrot seeds and the
  axe, knife and pick. The peak before the bag was 16. Across the 69
  measured boundaries the water residuals in mL and µL and the nutrient
  residual stayed zero. Cumulative biological harvest was 146 mass and
  63 nutrients. The closing seed bank contained 969 seeds.

## Reproduce and verify

From this branch, use a fresh directory for each study. The scout steps
the production systems and actions in process. Every submission follows
a bounded observation by one tick. Long gaps use ordinary sleep or wait
commands. The recorder loads the complete list from disk and fixes all
measurement ticks before the first step. Neither pass modifies an
operator world.

```sh
set -eu
mkdir -p .data
run_dir="$(mktemp -d "$PWD/.data/w6-XXXXXXXX")"
go build -o "$run_dir/worldlab" ./cmd/worldlab
env GOMAXPROCS=1 "$run_dir/worldlab" workshop -survey -seed 20261207 -out "$run_dir/scout"
cmp "$run_dir/scout/commands.jsonl" docs/superpowers/evidence/2026-12-15-w6/commands.jsonl
env GOMAXPROCS=1 "$run_dir/worldlab" workshop -seed 20261207 -commands "$run_dir/scout/commands.jsonl" -out "$run_dir/trip"
tail -n +2 "$run_dir/trip/windows.csv" | cut -d, -f1 > "$run_dir/boundaries.txt"
cmp "$run_dir/scout/boundaries.txt" "$run_dir/boundaries.txt"
env GOMAXPROCS=1 "$run_dir/worldlab" verify-workshop -out "$run_dir/trip"
```

Look for `surveyed 298 commands, 68 windows`, then
`recorded 298 commands through 7215708, 68 windows`, then
`verified 14 chains from spawn, 68 windows, cursor=11151` and a zero exit.
On 19 December the survey took about 3 minutes, the recording about 3.5
and the verification about 7.5, each on one core. `-window N` replays one
interval; window 36 is the tick the kiln becomes ready.

**Survey regeneration.** On 22 December a survey built at `4d3cae5`, on the
plan 6 island, wrote a `commands.jsonl` identical byte for byte to the
committed one, and the same 69 boundaries.

The scout and frozen trial agreed on these boundaries. Interval 1 spans
(0,1814] and interval 68 spans (7215454,7215708]. In addition to daily
cuts they include sowing, watering, the stool craft, kiln and still
loading, due−1, ready, the window, harvest, the axe clear, the roof, the
torch and night work.

```text
0 1814 1824 1835 1845 1856 1866 1877 1887 1898 1908 1919 1929 3587
3646 3677 3736 5060 5089 5543 5572 5686 5715 5805 5834 5892 5921 7073
7132 9099 71275 71429 71439 71550 71560 72159 72160 78495 432000
503438 503439 864000 1296000 1728000 2160000 2592000 3024000 3456000
3888000 4320000 4752000 5184000 5616000 6048000 6126738 6126767
6126769 6126798 6126800 6126829 6132481 6132520 6134287 6480000
6912000 6998820 7214821 7215454 7215708
```

The committed index has one row per command. Every column but the first
comes from the trial: `actions.csv`, `sources.csv`, `lineage.csv` and its
own 14-row `chains.csv`. The first column, the chain an action principally
demonstrates, is editorial. [`make_index.py`](make_index.py) carries it
over from the pre-W2.2 index by aligning the two routes on each command's
action signature. To rebuild the index, with the pre-W2.2 files from
commit `6c1f8d9`:

```sh
git show 6c1f8d9:docs/superpowers/evidence/2026-12-15-w6/chains.csv > "$run_dir/old-chains.csv"
git show 6c1f8d9:docs/superpowers/evidence/2026-12-15-w6/commands.jsonl > "$run_dir/old-commands.jsonl"
python3 -I docs/superpowers/evidence/2026-12-15-w6/make_index.py "$run_dir/trip" "$run_dir/trip/commands.jsonl" \
  "$run_dir/old-chains.csv" "$run_dir/old-commands.jsonl" > "$run_dir/chains.csv"
cmp "$run_dir/chains.csv" docs/superpowers/evidence/2026-12-15-w6/chains.csv
```

The committed index is this output for the trial of 24 December. Against the
index of 22 December only the event ranges (`seqFirst`, `seqLast`), the light readings and
the three crops' numbers differ.

Protocol 10.0.0, block format 3, checkpoint 22. Island seed 20261207, opening
block fingerprint `0a934a588af3a329`. The step is 100 ms. In order, the law versions and periods in ticks were
weather 3/3000, rain 3/5, soil 6/3000, liquids 10/5, vegetation 5/3000,
resources 1/1, workshop 1/1, animals 1/1, minds 1/1, needs 1/600 and actions 14/1. All phases were zero. The
recording used Go 1.27.4 on darwin/arm64 with `GOMAXPROCS=1`.

On 23 December the trip was recorded and verified again on
[plan 7](../2026-12-23-plan7/look.md)'s window and lantern models, again
with the [14 new recipes](../../../wiki/recipes.md), and again with
[sheep and rabbits](../2026-12-23-animals/record.md) on the island. The events
file was byte-identical each time. The identities below are those of 24 December.

| Identity | Value |
| --- | --- |
| Bundle | `73d141da4c3cb1b59f7f9908fa6963a4ea9433a1fec33be1c400471969102dd1` |
| Commands SHA-256 | `d83e8d736adf22a21d19a102481da713c01302e145c952d93a70e358b8fd2375` |
| Inputs and boundaries | `cad23ef6bc1189ca052555604f8af0aab1748ffca809fb3857ceb4ee7424de53` |
| Run including opening entities | `769dd30ae5db4fe8d398e0d47fbfd10f58e75d99e21a00f23c80b23c16708ef4` |
| Ordered event digest | `87b23af6a98e25ab08a0a31f49bec253b8a9cff7e14ecd4bc3d12a1e23f9fe6a` |
| Events JSONL SHA-256 | `f8d91f8913f0ac6ebbb2065d12ab8f4bb4dcb464d9714356dd04b988e5828317` |
| Windows CSV SHA-256 | `360b1f28ea64e3c96ef3dfab133c3f56cb32c87f5b535cf16f659ac23155d7bb` |
| Closing state at tick 7,215,708, cursor 11,151 | `f33b6a572c07cbc253173e85f6e0f1a5aafb918ed3395a7ecf734e27d2590311` |

## Pre-W2.2 record · 16 December 2026

This is the first trip, recorded on the island of
[ADR 0020](../../../adr/0020-workshop.md) before the redesign. Its ticks,
command numbers, places and hashes do not hold on the current island.
Reproduce it from commit `6c1f8d9`.

**All fourteen chains passed on the same opening.** The full verifier
replayed the frozen list from spawn and checked all 65 intervals from
their saved checkpoints. The closing hash, cursor, ordered events and
transfer accounting matched. This short trip makes no claim about the
[W4 succession gate](../../plans/2026-12-10-world-first.md).

On seed 20261207 the creature began with three berries, two carrot seeds
and 16 slots. It returned to its own kiln by torchlight and built the
last wall at tick 5,919,268. The [297 commands](commands.jsonl) cover
13.70 island days, including the final walk and 1,000 ms wait.
The [action index](chains.csv) joins each command to its ticks, inclusive
event range, inventory change, payment sources, placed or harvested IDs,
slot count and light reading. All measurements below come from one fresh
installed island, except the labelled controls and failed scouts.

### Fourteen results

Numbers such as **0100** abbreviate `cmd_trial0100`. In the index, the
chain number groups an action with its principal demonstration. Follow
`paidBy` across rows for shared ingredients, and `load` from a collection
to its prepaid batch. Identical units enter and leave the accounting
queue oldest first. A collection credits the output only once. The
`observed` column gives the recorder's finding for that chain.

| # | Evidence on this trip | Result at completion |
| --- | --- | --- |
| 1 | **0045** made the knife. **0083–0088** supplied the workbench and placed it as `ent_000002`. **0089** used that bench and **0090** placed the stool as `ent_000003`. | **0091** rested there at 72,415. The knife remained in the pack. |
| 2 | **0133–0136** made wet clay. **0142, 0145, 0148, 0151** fired four separate batches. **0154** used all four collected bricks and the second mortar. | **0156** built the brick wall at 79,253. |
| 3 | **0118** and **0119** each spent one sand, one clay and one litre. | The two portions went to **0122** at 73,584 and **0154** at 79,176. |
| 4 | **0120–0122** made two cobbles and a mortar-bound wall. **0124** built it. | **0125** recovered only the wall at 73,732. **0126** rebuilt it at 73,793. |
| 5 | **0132 → 0138** supplied charcoal for **0139 → 0141**. **0158** used that glass at the bench. | **0160** placed window `ent_000008` at 79,357. The later covered reading was 393‰. |
| 6 | **0109** sorted the quarry ore. **0115 → 0130** used it with charcoal for pick **0131**. The pick dug coal **0203** and iron ore **0205** in 28 and 42 ticks, against 55 and 84 by hand. **0207 → 0209** used both for axe **0210**. | **0212** cleared pine `scn_000003` in 40 ticks against 80 by hand, yielding four logs and bark at 3,972,658. |
| 7 | **0186, 0194–0196** made four thatch. **0197** bound them with rope. | **0275** placed the roof at (257,22,266) at 3,974,147. Four air cells separate it from the soil. |
| 8 | **0174–0175** harvested the two sown flax plants. **0179–0184** wove three cloth. **0185** spent two and one rope on a bag. | **0187** filled slot 17 at 3,967,861. Capacity rose to 24. |
| 9 | The wild flax rope **0008** went to mill **0104**. Reed ropes **0107** and **0108** went to bag **0185** and roof **0197**. | All three portions were spent by 3,968,091. |
| 10 | **0177** harvested the sown wheat. **0192** milled one grain. **0193 → 0200** baked the flour with water and two twigs. | **0201** ate the bread at 3,968,685. |
| 11 | **0023** made juice from the opening fruit and one litre. **0095** loaded the still at 72,527. It became ready at 504,527 during sleep. | **0163** collected at 511,395. **0164** drank the serving at 511,416. |
| 12 | **0284** tapped two sap. **0286–0287** used one for `ent_000012`. **0289 → 0291** used the other for glue. **0292** bound the cobbles from **0187** and **0198**. | **0294** built the second stone wall at 5,919,268 with 300‰ work light and zero daylight. |
| 13 | **0001** and **0003** supplied one mushroom and one herb for the two dyes in **0004**. **0117** and **0188** each spent one. | **0127** built the coloured plank at 73,814. **0190** hung the cloth as `ent_000009` at 3,967,939. |
| 14 | **0240–0241** raised a dirt bed. **0242–0266** watered it. **0267** dug one mud. **0268–0269** mixed daub and made the wall. | **0271** built the wattle wall at 3,974,079. |

### What determined the route

The [opening survey](island.md) identified an early fruiting window and
a much later sap harvest. The last wild ingredient here was wheat seed
at tick 795. The creature left the wild wheat standing. It took the flax
seed before clearing that founder, then spent its three fibres entirely
on rope. The next fibre or grain entered the pack from these paid recruits.

| Sown support | Sow tick | Irrigation tick | Germinated owner | Harvest tick | Credit |
| --- | ---: | ---: | --- | ---: | --- |
| (258,17,272) | 1,514 | 1,535 | `scn_001479` | 3,967,511 | 3 fibre |
| (260,17,272) | 1,556 | 1,577 | `scn_001480` | 3,967,542 | 3 fibre |
| (258,17,274) | 1,629 | 1,650 | `scn_001481` | 3,967,604 | 3 wheat |

Each sowing transferred 2 mass and 1 nutrient. All three ordinal-zero
seeds germinated at tick 507,000, reached young at 1,491,000 and matured
at 3,585,000. The scout waited outside their footprints and selected
visible, clearable plants at the sowing sites. The independent trace
followed the exact seed transfers into the owners above.

The still and kiln ran together. At 72,648 the kiln held the first
driftwood log and two twigs under restricted air. While it fired, the
creature went to the bench, made the loom and mill, and installed them
as `ent_000006` and `ent_000007` by 72,840. It finished sorting ore and
splitting logs, returned to the ready kiln and collected at 73,427.

At the old oak the observation at 5,270,332 still offered only twigs.
At 5,702,333 it showed full sap. Knife gather **0284** paid 4 mass and
2 nutrients at `ent_000011`, crediting two units at 5,702,354. The
creature placed the torch, slept half a day, and loaded the last batch
at 5,918,539. The glue was ready at 5,919,139.

### Stock, shelter and water

- **Wood and fuel.** Three young pines and two driftwood props supplied
  eight logs before the axe. Six logs yielded 24 planks and two became
  charcoal for glass and the first ingot. One of the later pine logs
  supplied four more planks. Of 28 planks, 16 went into the bench, stool,
  still, loom and mill, two into tools, four into the window, dyed plank,
  wattle and roof support, and three into the last two bricks and glue.
  Three remained. All 15 oak twigs went into the knife, stool, loom and
  five low-heat loads. The second ingot used dug coal.
- **Masonry.** Nine stone covered the knife, kiln, mill and four cobbles.
  Eight mound gathers and two clay digs supplied the kiln and still
  with four clay, leaving six for the two mortars and four bricks.
  Three sand supplied both mortars and the glass. Knife gathers and
  clears of three shrubs yielded 15 reeds, six for rope, eight for
  thatch and one for daub.
- **Water.** All 36 litres came from the observed `wb_pond` surface at
  (270,16,271). Juice, mortar, wet clay and bread consumed 1 + 2 + 4 + 1
  litres. Three litres went to the garden and 25 to the isolated bed at
  (261,18,268). That bed reached 25,000 of 25,000 mL at 3,973,969. The dig
  followed 21 ticks later, before the next soil step. No water remained
  in the pack.
- **Shelter.** At tick 3,974,153 work light under the thatch measured
  393‰ with regional daylight 0.786101 and the window facing south.
  In a separate probe of the same recorded history at tick 5,205,000
  the southeast region received 27 mm/h. The thatch and adjacent
  (257,17,265) ground were direct rain receivers. The covered
  (257,17,266) bed was sheltered.
- **Closing balance.** The 11 occupied slots held 3 logs, 3 planks, the
  bag, 1 bark, 2 flax fibre, 3 saplings, 2 wheat, 2 carrot seeds and the
  axe, knife and pick. The peak before the bag was 16. Across the 66
  measured boundaries the water residuals in mL and µL and the nutrient
  residual stayed zero. Cumulative biological harvest was 146 mass and
  63 nutrients. The closing seed bank contained 523 seeds.

### Separate scouts and controls

The first garden scout could not see a support at (262,17,272) at
tick 1,591, feet (262,17,270), six slots occupied. It saw tilled soil
one block lower. In a separate planting there the wheat wilted by
2,809,646 after saturation, then withered by 4,537,654. Moving that
sowing to (258,17,274) preserved the island. In an early construction
attempt the still was out of range at tick 10,450, feet (257,18,261),
16 slots occupied. Moving two cells north resolved it. Later, reaching
the top of the pier and the last stone wall required approaching from
the visible side. Every retry used the same installed bundle and seed.

[The blocked pickup test](../../../../cmd/worldlab/workshop_route_test.go)
forks immediately before **0114**. Making thatch and cobble filled the
pack. The pickup at 73,459 failed with `inventory_full`, leaving
**0100** ready. Splitting the last carried log freed one slot. The retry
completed at 73,491. Restoring the tick 73,458 checkpoint gave the same
ordered events, cursor 806 and closing hash
`4bf0a38a7de69ddda98fe8eeb6271ca05803cb19c7daf68567297bfeefeb462a`.

An alternative six-command scout began from the matching tick 5,919,151
checkpoint after glue collection. It split one more log, made
`recipe.glued_stool` at the bench, walked to (0.25,1,2.25), placed the
stool at (256,18,259) with rotation 0, rested on `ent_000013` for 1 s and
waited 1 s. It ended at 5,919,256 with both cobbles and no glue.
Only the wall branch counts toward the continuous trip. The
[packing controls](../../../../internal/world/inventory_test.go) cover
the second bag and five servings of juice in two slots compared with
one slot for five fermented servings.

### Reproduce and verify

From the W6 execution checkout, use a fresh directory for each study.
The scout steps the production systems and actions in process. Every
submission follows a bounded observation by one tick. Long gaps use
ordinary sleep or wait commands. The recorder loads the complete list
from disk and fixes all measurement ticks before the first step.
Neither pass modifies an operator world.

```sh
set -eu
rtk proxy mkdir -p .data
run_dir="$(rtk proxy mktemp -d "$PWD/.data/w6-XXXXXXXX")"
rtk proxy go build -o "$run_dir/worldlab" ./cmd/worldlab
rtk proxy env GOMAXPROCS=1 "$run_dir/worldlab" workshop -survey -seed 20261207 -out "$run_dir/scout"
rtk proxy cmp "$run_dir/scout/commands.jsonl" docs/superpowers/evidence/2026-12-15-w6/commands.jsonl
rtk proxy env GOMAXPROCS=1 "$run_dir/worldlab" workshop -seed 20261207 -commands "$run_dir/scout/commands.jsonl" -out "$run_dir/trip"
rtk proxy tail -n +2 "$run_dir/trip/windows.csv" | rtk proxy cut -d, -f1 > "$run_dir/boundaries.txt"
rtk proxy cmp "$run_dir/scout/boundaries.txt" "$run_dir/boundaries.txt"
rtk proxy env GOMAXPROCS=1 "$run_dir/worldlab" verify-workshop -out "$run_dir/trip" -window 1
rtk proxy env GOMAXPROCS=1 "$run_dir/worldlab" verify-workshop -out "$run_dir/trip" -window 65
rtk proxy env GOMAXPROCS=1 "$run_dir/worldlab" verify-workshop -out "$run_dir/trip"
```

The scout and frozen trial agreed on these boundaries. Interval 1 spans
(0,1504] and interval 65 spans (5919151,5919305]. In addition to daily
cuts they include sowing, watering, sleep, the stool craft, kiln and
still loading, due−1, ready, harvest, shelter and night work.

```text
0 1504 1514 1525 1535 1546 1556 1567 1577 1619 1629 1640 1650
3553 3612 3659 3718 6072 6101 6571 6600 6714 6743 6833 6862 6920
6949 7789 7848 10187 72363 72517 72527 72638 72648 73247 73248
79357 432000 504526 504527 864000 1296000 1728000 2160000 2592000
3024000 3456000 3888000 3967482 3967511 3967513 3967542 3967575
3967604 3972619 3972658 3974132 4320000 4752000 5184000 5616000
5702517 5918518 5919151 5919305
```

The committed index includes one row per command. Its deltas and payments
come from the trial's `actions.csv` and `sources.csv`. The three recruit
origins come from the matching owner and harvest tick in `lineage.csv`.
The private recording also retains all observations, complete post-action
inventories, budgets, station transitions, water levels, transfers, events
and authenticated checkpoint bytes. The trial's own `chains.csv` is its
14-row summary.

Protocol 9.0.0, block format 2, checkpoint 16. Island seed 20261207.
[ADR 0020](../../../adr/0020-workshop.md) specifies the 100 ms schedule.
In order, the law versions and periods in ticks were weather 1/3000,
rain 2/5, soil 4/3000, liquids 8/5, vegetation 2/3000, resources 1/1,
workshop 1/1 and actions 6/1. All phases were zero. The recording used
Go 1.27.4 on darwin/arm64 with `GOMAXPROCS=1`.

| Identity | Value |
| --- | --- |
| Bundle | `00d2ac13ab6f1cdd75f2d83074f42f7fab7f5355f21dfc9ef18889c78e9d38ef` |
| Commands SHA-256 | `0d0b4297859d802c41c19e9c6ff645125f2c3975d1de593ab6b8dc1fd3032e21` |
| Inputs and boundaries | `bcebc9eaa7bab47632d065be144b36f125d200f4550a54633593f7c0afa04415` |
| Run including opening entities | `fb758f7e3354eabebaef11300164fa0f12c985ede1da6ed364081b73b21613a4` |
| Ordered event digest | `50596f16e4b1aadbd79df0148e9014d7e44a324c976378b647ec8b65e9b9faee` |
| Events JSONL SHA-256 | `c5fedfb1370f4bba310af6dcbaffc884644b6d5b43d58ded7bc6762d7c9cbd1f` |
| Windows CSV SHA-256 | `6362fbe75f28119112223e4a0aacffbbceac50e7399e63ceb4c0995108f512b2` |
| Closing state at tick 5,919,305, cursor 11,843 | `02c52f3bde4142a48589575af85faca3d17af96701ba0f36d94741d6a37f280b` |

Changing the final wait to 1,100 ms in a copy failed evidence integrity.
Incrementing only the final command's expiry in memory invalidated even
the tick-zero checkpoint. Restoring the original expiry reproduced the
first window's event digest. The [fast route tests](../../../../cmd/worldlab/workshop_route_test.go)
also reject a missing chain and a wild clear substituted for a recruit.
