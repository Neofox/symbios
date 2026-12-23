# Block world plan 6 review · Buildings and nature

**Status · 23 December 2026. Merged, and every check has ended.** The creature has a
home made of blocks. It can climb ladders and pick up what it places. The
[home trip](../superpowers/evidence/2026-12-21-plan6/home.md) passes all
eight milestones, and the fourteen workshop chains still verify. The
three-year island runs pass on all five climates. Performance is within 20%
of the previous `main`. The full suite ended four hours after the merge: 176
of 177 rows passed, and the last is the control that must fail. The
[gate record](../superpowers/evidence/2026-12-21-plan6/gate.md) has the details.
The rules and versions are in
[ADR 0025](../adr/0025-buildings-ladders-pick-up.md).

**Start with an empty store.** Protocol 9.4.0, actions law 9, navigation
v3. Checkpoint 19 and block format 3 are unchanged.

## 1. What was built

- **The cottage** stands where the cabin was: 8 × 10 blocks, 15 tall, with
  a tiled stepped roof, log posts and wattle walls. The door, three
  windows, the bed, the table and the lantern are placed objects.
- **Ruins and rocks are blocks.** Six ruin walls, the watchtower, the arch,
  the altar, 28 boulders and 3 sea stacks can be dug for stone. The cabin
  and the six old models are deleted.
- **Ladders.** Two planks and a rope make four, by hand. The creature can
  stop at any height, work from there, and place the next ladder above
  itself.
- **`pick_up`** returns a placed object to the pack and frees the ground
  under it.
- **Building patterns.** Walls, roofs and floors draw in the study's
  colours, with their own tones at corners, eaves and ridges.
- **No cutaway.** A house hides the creature inside it, as you decided on
  22 December. The level slice and both versions of the round hole are
  deleted.
- **Animations.** The creature lies in its bed, sits on a stool, and has
  its own movements for climbing, digging, building, lifting, waking and
  being tired.
- **A door that opens, and smooth steps.** The door swings open for the
  creature and closes behind it. The body goes up and down a half-metre
  step on a slope, where it used to jump.
- **Carried fixes.** Lily pads follow the pond's level. Scenery IDs stay
  stable across exports. The island converter is split into phases, and
  its merge rules are tested.

## 2. Checks

| Check | Result |
| - | - |
| Template, pattern, ladder and `pick_up` tests (gates 1–3) | Passed at `5f922d1`; the web tests and most Go tests again at the merge `03d5b9c` |
| Home trip (gate 4) | `verify-home` exit 0 at `5f922d1`: 8 milestones, 11 windows, cursor 540. Again at the gate commit `9358007`, in the full suite: passed |
| Workshop trip | `verify-workshop` exit 0 at `5f922d1`: 14 chains, 68 windows, cursor 14,759, with the same 298 commands. Again in the full suite at `9358007`: passed, with the same closing state |
| Crops walk | Same ten commands and events, end 2,900 / cursor 43 |
| Trapped water | `worldlab traps`: 0 columns, 0 pools. The screen itself changed, see [section 4](#4-rulings-made-while-building) |
| Everything outside the stamps | Unchanged: 0 cells, 1,323 props, 1,181 plants, 37 bodies of water |
| Three years on five climates and a repeat, scarcity twice (gate 5) | All pass at `03d5b9c` |
| Full suite, 177 rows (gate 5) | Passed at `9358007`, exit 0: 176 rows passed, and the no-dig control failed, as it must. 4 h 54 min with seven workers |
| `make smoke`, `make race`, `make db-test` with Postgres required (gate 6) | Exit 0 at `41e2b8b`. Only the viewer and documents changed since |
| `make test` on the final commit (gate 6) | Exit 0 at `96fc296`, Postgres cases skipped there. The later code changes, up to `52adf53`, are in the viewer and one benchmark: all 866 web tests and typecheck pass there |
| Performance against `main` (gate 8) | Nothing more than 20% slower. The largest slowdown is the idle tick, +13%, about 1 µs. [Numbers](../superpowers/evidence/2026-12-21-plan6/perf-branch.md) |

**The final whole-branch review is done, and its findings are fixed.** It
found one test that would have failed in CI, two World Lab checks that
passed when they should not, and flaws in the cutaway, which is gone since.
It found nothing wrong in the kernel, the contracts or the island.

**Not proven, or not run:**

- `make test` as a whole did not run on the final commit on this machine.
  GitHub ran it on the merge, `9d84f5b`, with Postgres, smoke and race: all
  passed.
- The workshop viewer check (`check-workshop.ts`) was not run again,
  because it starts its own Chrome. The workshop film and stills are from
  19 December and show the old creature movements.
- `tired` appears in no recording. Its picture was made by setting the
  energy by hand.
- The home trip's shrubs give 3 reeds each, not 5. That is the species'
  rule: gathering leaves 2 of the 5, which only clearing the shrub gives.

## 3. Watch it

Record the home trip first. It takes a few minutes:

```sh
go run ./cmd/worldlab home -seed 20261207 \
  -commands docs/superpowers/evidence/2026-12-21-plan6/home-commands.jsonl -out <new dir>
```

Start the lab server:

```sh
go run ./cmd/worldlab view -case home -results <new dir>
```

In another terminal, start the viewer:

```sh
pnpm --filter @symbios/web dev --config src/scene/dev/lab.vite.ts --port 5174
```

Open `http://127.0.0.1:5174/?stream=lab&quality=balanced`. Press `3` to go
to the creature and follow it. `F` stops following and starts it again.

Drag with the right button to turn and use the wheel to zoom. Dragging with
the left button moves the view and ends the follow. Enter a tick under **Go
to tick**, set the speed to 1× (it starts at 1800×), then play. Ten ticks are
one second. Trees, the hillside or the house hide the creature from some
sides, so turn the view if you do not see it.

### The home trip

The ticks come from the recording's `actions.csv`.

| Go to tick | What to watch | Clip |
| - | - | - |
| 168 | Asleep in the bed, just after dawn. | `sleep` |
| 30,000 | The same by day. | `sleep` |
| 36,160 | It wakes at 36,167. The next command comes two ticks later, so only the start of the stretch shows. | `wake` |
| 36,180 | It walks out. The door swings open from 36,188, starts to close at 36,218 and is shut at 36,223. It steps down to the yard at 36,204. | `walk` |
| 36,707 | It digs a cut stone out of the ruin wall. | `dig_ahead` |
| 38,591 | Three ladders go up the plateau's east cliff, and it climbs them from 38,684. | `build`, `build_ahead`, `climb` |
| 38,752 | The first four tower ladders, placed from the ground. | `build`, `build_ahead` |
| 38,876 | The first tower climb. The next two climbs start at 38,987 and 39,094. | `climb` |
| 38,894 | It places the next ladders while standing on the rungs. | `ladder_work` |
| 39,201 | The last climb and the last ladder, then the step onto the tower's top at 39,246. | `climb`, `ladder_work` |
| 40,459 | Home again: it digs a wall block, and builds it back from 40,480. | `dig_ahead`, `build_ahead` |
| 40,536 | It lifts the table. | `pick_up` |
| 40,567 | It digs the floor under the table, builds it back from 40,588 and puts the table back from 40,609. | `dig`, `build` |
| 40,803 | It climbs the cottage's front ladder, places two more, and climbs again from 40,883. Between moves it holds still on the rungs. To see that, go to 40,892 and do not play. | `climb`, `ladder_work`, `cling` |
| 40,893 | It digs an eave tile from the ladder and replaces it from 40,924. | `ladder_work` |
| 40,955 | It climbs down. The trip ends at 40,987. | `climb` |

### Finding it indoors

The house hides the creature. The door is open only while it goes through,
and the panes are opaque.

1. Go to tick 30,000 and press `3`. The creature sleeps, and you see the
   back wall.
2. Turn to the door side and zoom all the way in. The camera passes the
   front wall and stands in the room, facing the bed.
3. Or zoom all the way in and tilt the view straight down. That shows the
   creature from nearly every side, anywhere in the house.
4. Go to 36,180 and play. It comes out by the door at about 36,204.

### The other clips

| Clip | Where |
| - | - |
| `wake`, in full | Run `pnpm --filter @symbios/web dev` and open `http://127.0.0.1:5173/?stream=day&view=creature&seek=35`. It wakes at 36 s. |
| `sit` | The workshop trip, on the stool. [Record it](../superpowers/evidence/2026-12-15-w6/trip.md#reproduce-and-verify), stop the first lab server, run `go run ./cmd/worldlab view -case workshop -results <its dir>` and reload the page. Play from tick 71,317: it sits for one second. Go to 71,321 without playing to hold it. |
| `tired` | No recording. See the [picture](../superpowers/evidence/2026-12-21-plan6/look.md#animations-task-13e-22-december-2026). |

## 4. Rulings made while building

Claude made these. Jérôme accepted 1, 3 and 7 on 23 December ("Accept all
three"). The others were not put to him one by one: he was told they are
listed here. Each has its cost if it is wrong.

**The gates and the evidence**

1. **The trap screen was changed after it failed.** It took the beam over
   the tower's doorway for a wall and reported 36 columns. The kernel was
   measured first, and rain does drain through the door. The screen now
   follows open cells. If wrong, a real trap under an overhang could pass.
2. **Every ruin and rock is protected from ore,** not only the rocks as the
   plan said. The old props were too. If wrong, ruin footprints stay
   without ore for nothing.
3. **The cover rule** leaves out blocks that would cover open ground beside
   a stamp, so ore stays where it was. It costs 56 blocks on 12 stamps. You
   saw the small boulders with the look, but not the rule itself.
4. **The tower milestone needs a full ladder line from the ground.** A short
   ladder and a walk along the broken walls no longer counts, nor do ladders
   that start on the tower's own walls.
5. **The freeze was lifted for the creature's asset** when you asked for
   better animations. The two short screens before the gates were not
   repeated. If wrong, the long gates show it instead.
6. **The captures were taken in Ardia,** not with the capture script, which
   starts Chrome through Playwright. The performance run's `soak.ts` does
   the same and has the same conflict with your browser rule.

**How the world behaves**

7. **`in_use` ignores the creature's own rest.** It can pick up the stool
   it sits on, and that ends the rest. One line changes this.
8. **A sideways step onto a ladder snaps in height,** like a step on
   ground. Nobody has looked at how it is drawn.
9. **A prop that returns to its exact old place gets its old ID back.** No
   other prop ever does.

**The look**

10. **The trim round the cottage's openings is a cool grey.** It is the only
    light study colour the pattern tests allow.
11. **The bed's blanket is a different blue from the study's.** The copied
    colours hold no close match, so it uses the strongest blue of the stone
    colours.
12. **The open door folds back against the wall.** At a right angle it
    would stand in the half of the doorway where the creature walks. A
    shoulder or an ear still brushes its edge there, as it does the door
    frame: the creature is wider than half a doorway. One that walks close
    along the wall and turns in shows its intent only at the door, so the
    door then opens twice as fast.
13. **The roof's direction** follows from reading the study's roof pattern
    as whole courses of three rows.

**Two things to know**

14. **The first version of the new furniture copied inner divisions from
    the study's reference models,** which the design forbids. The next
    commit, `f894ff6`, redrew the door, ladder and lantern. The first
    version, `a16476b`, is still in the branch's history. The final review
    compared the shipped voxels with the references and judged the shapes
    original: about 95% sure for the door, ladder, table and bed, and 90% for
    the lantern. Their tones follow the reference models' colours.
15. **A liquid benchmark fails on `main`,** and is fixed here:
    `BenchmarkIslandLiquidStep/rest` reported that the island moved at rest.
    After six hours of cold its pools freeze, as the ice law says. The
    benchmark now stays short of that point.

## 5. Sign-off for Jérôme

Already yours: the design and its amendments (21 December), the first look
and its improvements (22 December), the wish for more animations, and no
cutaway.

- [x] **The look now:** the bed pose and the eleven new clips (section 3). Approved on 22 December: "no thats great!".
- [x] **The watchtower.** Its plateau cannot be reached on foot, only with
      ladders. It stays: "watchtower is fine as is".
- [x] **Performance against `main`:** nothing to decide, it is within your 20% limit. The largest
      slowdown is the idle tick, +13%. One frame-time reading came out at
      +36% and did not hold up when every frame was recorded
      ([numbers](../superpowers/evidence/2026-12-21-plan6/perf-branch.md)).
- [x] **The rulings** 1, 3 and 7 in section 4. Accepted on 23 December: "Accept all
      three". The smaller ones stand until he says otherwise.
- [x] **The gates.** Nothing to decide: all eight have passed or, for performance,
      been measured. The merge was approved on that condition.
- [x] **ADR 0025,** accepted with the merge.
- [x] **The merge.** Approved in advance on 22 December ("yeah merge of
      course"). On 23 December: "Merge and push everything in main as you are
      doing them". `main` publishes the field guide, so the merge also puts
      the [home page](../wiki/home.md) online.
- [x] **Cleaning up.** Approved. This phase's recordings on the first
      computer are deleted. To watch the trips in section 3, record them
      again: the home trip as in section 6, the workshop trip as in
      [its own record](../superpowers/evidence/2026-12-15-w6/trip.md#reproduce-and-verify).

## 6. Reproduce

```sh
go build -o /tmp/worldlab ./cmd/worldlab
/tmp/worldlab home -seed 20261207 -commands docs/superpowers/evidence/2026-12-21-plan6/home-commands.jsonl -out <new dir>
/tmp/worldlab verify-home -out <dir>
/tmp/worldlab traps -world worlds/island
```

Only a zero exit counts. The
[gate record](../superpowers/evidence/2026-12-21-plan6/gate.md) has the
long runs.
