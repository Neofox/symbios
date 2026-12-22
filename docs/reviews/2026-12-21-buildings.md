# Block world plan 6 review · Buildings and nature

**Status · 22 December 2026. Built, not yet accepted.** The creature has a
home made of blocks. It can climb ladders and pick up what it places. The
[home trip](../superpowers/evidence/2026-12-21-plan6/home.md) passes all
eight milestones, and the fourteen workshop chains still verify. The
three-year island runs, the full suite, the last repository checks and the
performance comparison are not finished. The
[gate record](../superpowers/evidence/2026-12-21-plan6/gate.md) says which.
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
- **The bubble.** A round hole opens in the walls and roof round the
  creature while it is indoors.
- **Animations.** The creature lies in its bed, sits on a stool, and has
  its own movements for climbing, digging, building, lifting, waking and
  being tired.
- **Carried fixes.** Lily pads follow the pond's level. Scenery IDs stay
  stable across exports. The island converter is split into phases, and
  its merge rules are tested.

## 2. Checks

| Check | Result |
| - | - |
| Template, pattern, ladder and `pick_up` tests (gates 1–3) | Passed at `5f922d1`; the web tests and most Go tests again at the merge `03d5b9c` |
| Home trip (gate 4) | `verify-home` exit 0 at `5f922d1`: 8 milestones, 11 windows, cursor 540. Again at the gate commit, in the full suite: PENDING-GATE |
| Workshop trip | `verify-workshop` exit 0 at `5f922d1`: 14 chains, 68 windows, cursor 14,759, with the same 298 commands. Again in the full suite: PENDING-GATE |
| Crops walk | Same ten commands and events, end 2,900 / cursor 43 |
| Trapped water | `worldlab traps`: 0 columns, 0 pools. The screen itself changed, see [section 4](#4-rulings-you-have-not-seen) |
| Everything outside the stamps | Unchanged: 0 cells, 1,323 props, 1,181 plants, 37 bodies of water |
| Three years on five climates, scarcity, full suite (gate 5) | PENDING-GATE |
| `make test`, `make smoke`, `make race`, `make db-test` on the final commit (gate 6) | PENDING-GATE |
| Performance against `main` (gate 8) | PENDING-PERF |

**The final whole-branch review is done, and its findings are fixed.** It
found one test that would have failed in CI, a bubble that stayed shut in a
house without eaves, a `C` key that switched the automatic bubble off for
good, and two World Lab checks that passed when they should not. It found
nothing wrong in the kernel, the contracts or the island.

**Not proven, or not run:**

- Every test run so far **skipped** the Postgres tests. `make race` has not
  run in this plan.
- The workshop viewer check (`check-workshop.ts`) was not run again,
  because it starts its own Chrome. The workshop film and stills are from
  19 December and show the old creature movements.
- The clip pictures show the first bubble, with its dotted edge, and the
  second bubble's pictures show the old sleeping pose, on the floor. The
  [final captures](../superpowers/evidence/2026-12-21-plan6/look.md#final-captures-task-15-22-december-2026)
  show both together.
- `tired` appears in no recording. Its picture was made by setting the
  energy by hand.
- The home trip's shrubs give 3 reeds each, not 5. That is the species'
  rule: gathering leaves 2 of the 5, which only clearing the shrub gives.

## 3. Watch it

A current recording of the home trip is at
`~/symbios-lab/plan6/task13e/home-2`. To make a new one:

```sh
go run ./cmd/worldlab home -seed 20261207 \
  -commands docs/superpowers/evidence/2026-12-21-plan6/home-commands.jsonl -out <new dir>
```

Start the lab server:

```sh
go run ./cmd/worldlab view -case home -results ~/symbios-lab/plan6/task13e/home-2
```

In another terminal, start the viewer:

```sh
pnpm --filter @symbios/web dev --config src/scene/dev/lab.vite.ts --port 5174
```

Open `http://127.0.0.1:5174/?stream=lab&quality=balanced`. The lab viewer
opens beside the creature's starting place and has no follow key: `3` and `F`
work only in the ordinary viewer. To follow the creature, paste this in the
browser's console:

```js
symbios.scene.rig.follow = { id: "ent_000001", get: () => symbios.scene.entities.object("ent_000001")?.position.toArray() };
symbios.scene.rig.go({ ...symbios.scene.rig.goal, yaw: 2.6, pitch: 0.7, height: 4.2 });
```

Drag with the right button to turn and use the wheel to zoom. Dragging with
the left button moves the view and ends the follow, and so does reloading the
page; paste the lines again. Enter a
tick under **Go to tick**, set the speed to 1× (it starts at 1800×), then
play. Ten ticks are one second. Trees or the hillside hide the creature from
some sides, so turn the view if you do not see it.

### The home trip

The ticks come from the recording's `actions.csv`.

| Go to tick | What to watch | Clip |
| - | - | - |
| 168 | Asleep in the bed, just after dawn. The bubble is open. | `sleep` |
| 30,000 | The same by day. | `sleep` |
| 36,160 | It wakes at 36,167. The next command comes two ticks later, so only the start of the stretch shows. | `wake` |
| 36,707 | It digs a cut stone out of the ruin wall. | `dig_ahead` |
| 38,591 | Three ladders go up the plateau's east cliff, and it climbs them from 38,684. | `build`, `build_ahead`, `climb` |
| 38,752 | The first four tower ladders, placed from the ground. | `build`, `build_ahead` |
| 38,876 | The first tower climb. The next two climbs start at 38,987 and 39,094. | `climb` |
| 38,894 | It places the next ladders while standing on the rungs. | `ladder_work` |
| 39,201 | The last climb and the last ladder, then the step onto the tower's top at 39,246. | `climb`, `ladder_work` |
| 40,459 | Home again: it digs a wall block, and builds it back from 40,480. | `dig_ahead`, `build_ahead` |
| 40,536 | It lifts the table, with the bubble open. | `pick_up` |
| 40,567 | It digs the floor under the table, builds it back from 40,588 and puts the table back from 40,609. | `dig`, `build` |
| 40,803 | It climbs the cottage's front ladder, places two more, and climbs again from 40,883. Between moves it holds still on the rungs. To see that, go to 40,892 and do not play. | `climb`, `ladder_work`, `cling` |
| 40,893 | It digs an eave tile from the ladder and replaces it from 40,924. | `ladder_work` |
| 40,955 | It climbs down. The trip ends at 40,987. | `climb` |

### The bubble

1. Go to tick 30,000 with the follow lines above. The hole is open round the
   sleeper.
2. Drag to turn and move the view. The hole stays on the creature, not on
   the middle of the screen.
3. Look at the bed and the table: they are whole.
4. Press `C` to close the hole, and again to open it. After that it works
   by itself as before.
5. Go to 36,190, paste the lines again and play. The creature leaves by the
   door, and the hole stays until the house no longer hides it: about 36,206
   from the front or the side, and 36,277 or later from behind. **Known flaw:**
   from behind, at about 36,250, the creature steps down a block and the hole
   gets a straight edge that hides up to a third of it for up to 0.8 s
   ([picture](../superpowers/evidence/2026-12-21-plan6/captures/final/problem-hole-edge-outside.png)).

### The other clips

| Clip | Where |
| - | - |
| `wake`, in full | Run `pnpm --filter @symbios/web dev` and open `http://127.0.0.1:5173/?stream=day&view=creature&seek=35`. It wakes at 36 s. |
| `sit` | The workshop trip, on the stool. Stop the first lab server, run `go run ./cmd/worldlab view -case workshop -results ~/symbios-lab/plan6/task13e/trip-2` and reload the page. Play from tick 71,317: it sits for one second. Go to 71,321 without playing to hold it. |
| `tired` | No recording. See the [picture](../superpowers/evidence/2026-12-21-plan6/look.md#animations-task-13e-22-december-2026). |

## 4. Rulings you have not seen

Claude made these while building. As far as the records show, none was put
to you as a question. Each has its cost if it is wrong.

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
12. **The door is always drawn closed.** The creature walks through it.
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
15. **A liquid benchmark fails on `main`,** outside this plan:
    `BenchmarkIslandLiquidStep/rest` reports that the island moved at rest
    after 45,000 steps or more. The cause is unknown.

## 5. Sign-off for Jérôme

Already yours: the design and its amendments (21 December), the first look
and its improvements (22 December), the bubble, and the wish for more
animations.

- [ ] **The look now:** the second bubble, the bed pose and the eleven new
      clips (section 3).
- [ ] **The watchtower.** Its plateau cannot be reached on foot. Leave it as
      a job for ladders, or add steps? Steps change the island, so its
      gates would run again.
- [ ] **The bubble's cost:** about 21% more GPU time in the sleeping view,
      just over the 20% flag. Since then the terrain draws the plain
      material while no hole is open, which is not measured yet. The
      comparison with `main`: PENDING-PERF.
- [ ] **The rulings** in section 4, above all 1, 3 and 7.
- [ ] **The gates,** once they have finished: PENDING-GATE.
- [ ] **ADR 0025.**
- [ ] **The merge.** `main` publishes the field guide, so the merge also
      puts the [home page](../wiki/home.md) online.
- [ ] **Cleaning up.** The `plan6-bubble` worktree holds one uncommitted
      test: that the bubble opens from every cell of the cottage. The branch
      now has its own test of that, for the new rule. Some
      recordings are superseded. Nothing was deleted. May both go?
      - **Superseded,** in `~/symbios-lab/plan6/`: `home-2`, `home-3`,
        `home-w7`, `home-w7-3`, `task13e/home`, `task13e/survey`,
        `task13e/home-w7`, `task13e/home-w7-replay` and `task13e/trip`.
      - **Keep** the five that end in `-2` under
        `~/symbios-lab/plan6/task13e/`: `home-2`, `survey-2`, `home-w7-2`,
        `home-w7-replay-2` and `trip-2`. Section 3 uses two of them. Keep
        `gate/` too.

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
