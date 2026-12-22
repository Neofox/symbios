# The home trip · 21 December 2026, re-recorded 22 December

**All eight milestones pass, in order, and the cottage closes as it
opened.** This is gate 4 of block world plan 6. One scripted creature
starts at spawn on the installed island, seed 20261207. It sleeps in its
bed, salvages a cut stone from a ruin wall, and makes rope, planks and
ladders. It climbs the watchtower to its top on ladders it placed there.
Back home it repairs a cottage wall, lifts its table and puts it back, and
replaces an eave from a ladder.

The [92 commands](home-commands.jsonl) run 40,977 ticks from dawn, about
68 minutes of island time, including a one-hour sleep. The run ends ten
ticks after the last command, at tick 40,987. The independent audit
(`verify-home`) replays the frozen commands cold from spawn and checks
every milestone from the recorded events and state. It then checks each of
the eleven windows from its saved checkpoint. Only a zero exit counts, and
it exited zero.

## The trip

The home trip is a second case of the W7 `workshop` family: case `home`,
arm `single`, seed 20261207. It reuses the workshop trip's recorder,
checkpoints, payment ledger and verifier
([W6 trip](../2026-12-15-w6/trip.md)), with its own scout
(`cmd/worldlab/home_route.go`) and audit (`cmd/worldlab/home_audit.go`).

The scout steps the production kernel. Every command was offered in the
observation it was issued on and completed. **0047** abbreviates
`cmd_trial0047`. "Cell (x, y, z)" is a block cell; a creature standing on
cell y has its feet at that cell's floor.

| # | Milestone | Commands | Completed at tick | What the audit checks |
| - | - | - | - | - |
| 1 | Sleep in the bed | **0000** walks to the floor cell (236, 30, 279) beside the bed. **0001** sleeps on bed `ent_000036` for one hour (3,600,000 ms, the action's default length). | 36,167 | The sleep targets the opening bed, still at its opening place. The feet are within 2 m of the bed's footprint. The creature is asleep on every tick the sleep runs. |
| 2 | Salvage cut stone from a ruin wall | **0002** walks to the ruin wall north of home (x 224–229, z 158). **0003** digs the top block of its east post, (229, 33, 158). | 36,757 | The dug block was `cut_stone` in a masonry mass one block thick: a ruin wall, not the tower. The dig credits exactly one `block.cut_stone`. |
| 3 | Gather reeds, make rope, cut a log and make planks | **0005** fells pine `scn_000480` beside the wall: four logs and a bark. **0006–0009** make 16 planks. **0011–0033** take 18 reeds, three from each of six shrubs. **0034–0039** make six ropes. | 37,656 (the first rope) | The milestone needs four steps: a reed gathered, a rope made after it, a log from a clear, and a plank made after the log. Payments and yields go through the workshop ledger. |
| 4 | Craft ladders | **0040–0045** make 24 ladders, each from 2 planks and 1 rope. | 37,802 (the first batch) | A completed `recipe.ladder`. |
| 5 | Place and climb ladders on the watchtower to its top | **0047–0049** place three ladders up the plateau cliff. **0051–0068** place fourteen ladders on the tower, climbing three rungs at a time (**0055, 0059, 0063, 0067**). **0069** steps onto the top. | 39,255 | The ladders' backs rest on the tower's masonry mass, whose footprint spans at least six blocks both ways. On each tick the feet stand up a line of these ladders that runs unbroken down to natural ground, the audit keeps the highest rung. A walk then completes with the feet on the tower's highest course, and the kept rung must be level with that course: the trip's own ladder line reaches from the ground to the top. |
| 6 | Dig and rebuild a cottage wall block | **0071** walks home to (238, 29, 270), outside the front wall. **0072** digs the wattle panel (238, 31, 272). **0073** builds `block.wattle_wall` back. | 40,500 | The dug cell is a cottage wall cell. The rebuild fills the same cell with the material it opened with. |
| 7 | Pick up the table, dig and rebuild its floor block, and place the table | **0074** stands at (236, 30, 276). **0075** picks up table `ent_000037`. **0076** digs the plank (234, 29, 276) under its middle. **0077** builds the plank back. **0078** places the table at (233, 30, 275), rotation 0. | 40,639 | The pick-up removes the opening table and credits one `furniture.table`. The floor cell lies under the table's footprint and is rebuilt in its own material. The new table, `ent_000039`, has the opening anchor, rotation and transform. |
| 8 | Climb a cottage ladder and replace an eave block | **0080–0086** place six ladders on the front wall at x 233, z 271, half turn, rungs y 29–34. **0084** and **0087** climb them. **0088** digs the eave tile (233, 38, 271) from the top rung. **0089** builds `block.clay_tile` back. | 40,954 | The eave is a clay tile on the roof's lowest course. Both the dig and the rebuild are made with the feet up a line of the trip's cottage ladders. |

After the eave, **0090** climbs down and **0091** waits one second.

**The closing state at tick 40,987 equals the opening cottage plus the
trip's ladders.** The audit compares all 1,800 cells of the cottage's
bounding box with the opening, and every one matches. The door, three
windows, bed and lantern (`ent_000032`–`ent_000036`, `ent_000038`) keep
their anchors, rotations and transforms. The table `ent_000039` stands
where `ent_000037` stood. All 23 placed ladders still stand: 3 on the
cliff, 14 on the tower and 6 on the cottage. Nothing else that the trip
placed is left anywhere. The creature closes with one
spare ladder, four planks, the salvaged cut stone, the bark and its
opening berries and seeds. No entity ID was reused: the first object
placed, a cliff ladder, is `ent_000002`.

### The watchtower route

The scout took the **full ground-to-top ladder line**, not the shorter
route onto the lowest broken stub. Fourteen ladders stand at x 150, z 114,
from y 44 to y 57, a half turn, against the north wall's outer face at
(150, y, 115). The creature placed the first four from the ground, then
climbed to rungs 47, 50, 53 and 56 to place the next ones. From the top
rung (150, 57, 114) it stepped onto the top course at (150, 58, 115). That
course is local layer 14 of the tower, whose highest blocks are at y 57.
The climb from rung 47 to rung 50 crosses the chunk boundary at y 48, and
a checkpoint falls in the middle of it (tick 38,992).

**The tower's plateau cannot be reached on foot.** The tower stands on
ground at y 43. Around it, the plateau's edges are cliffs of three or more
blocks, and a walk climbs at most one. During the survey a probe asked the
kernel's route finder, which searches every cell a walk can reach, for a
route from the ruin wall to each plateau column in x 140–175, z 104–126.
It found none. The footpath south of the tower (x 150–151, z 126, ground
y 36) ends at a seven-block cliff. To reach the plateau, the creature placed three more
ladders (**0047–0049**) at x 160, z 116, a quarter turn, against its east
face, from the terrace at ground y 40. These count as terrain ladders, not
tower ladders. Task 6 assumed the tower's base could be reached on foot,
so the plateau's access is reported here for the world owner.

## Negative controls

Each control edits the frozen commands, runs the kernel and the audit
cold, and must fail with a judgment that names its milestone
(`TestHomeAuditRejects`).

| Control | Edit | The audit's finding |
| - | - | - |
| Sleep removed | Delete **0001**. | `cmd_trial0003: milestone 1 (sleep in the bed) not done before a step of milestone 2 (salvage cut stone from a ruin wall) at tick 36757` |
| Wall rebuilt in another material | **0073** builds `block.plank` instead. | `cmd_trial0073: milestone 6 (dig and rebuild a cottage wall block): {238 31 272} rebuilt in plank, not wattle_wall` |
| Table not put back | Delete **0078**. | `cmd_trial0088: milestone 7 (pick up the table, dig and rebuild its floor block and place the table) not done before a step of milestone 8 (climb a cottage ladder and replace an eave block) at tick 40923` |
| Climb stops below the tower top | **0069** stops on the top rung (150, 57, 114) instead of stepping onto the top. | `cmd_trial0072: milestone 5 (place and climb ladders on the watchtower to its top) not done before a step of milestone 6 (dig and rebuild a cottage wall block) at tick 40479; the trip's tower ladder line was climbed from the ground to y 57` |
| Short tower ladders, top reached on the walls | The scout takes another tower leg, which the kernel accepts. Two ladders at (155, 45–46, 123) climb from the rubble onto the broken south wall, and a walk up the stepped wall tops reaches the top course at (149, 58, 115). The two ladders stop eleven rungs below it, and they stand on the tower's rubble, not on the ground. | `cmd_trial0056: milestone 5 (place and climb ladders on the watchtower to its top) not done before a step of milestone 6 (dig and rebuild a cottage wall block) at tick 40101; no line of the trip's tower ladders was climbed from the ground` |
| Two ladders in a notch under the top | The same walk along the wall tops, to (152, 56, 115). The creature digs the tower block (151, 56, 115), places two ladders there, climbs them to y 57 and steps onto the top. The first form of the check accepted this trip with all eight milestones. The two ladders stand on the tower's own masonry, twelve blocks up. | `cmd_trial0061: milestone 5 (place and climb ladders on the watchtower to its top) not done before a step of milestone 6 (dig and rebuild a cottage wall block) at tick 40230; no line of the trip's tower ladders was climbed from the ground` |

Two more tests cover the audit itself. `TestHomeClosingRejectsStrays` carries
the lantern into the yard: all eight milestones pass, and the closing check
names the missing lantern and the stray one.
`TestAuditNoticesRemovalWithoutCommand` turns one of the kernel's own events
into a removal that no command ordered, and the audit stops there.

## Identities

The trip was recorded again on 22 December 2026, first after the altar in
the stone circle became a stepped one (Task 13b), then after the creature's
asset gained its new clips (Task 13e, [look](look.md#animations-task-13e-22-december-2026)).
Both times the survey wrote the same 92 commands and the ordered events were
the same. On 23 December it was recorded once more, on
[plan 7](../2026-12-23-plan7/look.md)'s window and lantern, and again with the
[14 new recipes](../../../wiki/recipes.md), then with
[sheep and rabbits](../2026-12-23-animals/record.md) on the island: commands,
actions and all 540 events are byte-identical. The bundle names the asset catalog, so it changed, and with it the
trial input, the run digests and the state hashes.

| | |
| - | - |
| Protocol, checkpoint format | 9.5.0, 20 |
| Bundle | `5e14a5bed400ccea5c10da9b8a607585349c07ec3baa72b613aff17ad1caf905` |
| Frozen commands (SHA-256) | `441a4d543f8e5473b61263af41f56ced120e4c1591d942846a7448ae04ad70d6` |
| Trial input | `b0dc60b7d960418770b31b71a68a8b88702828615050b31080dd4d94f792a831` |
| Native run digest | `b1d38687b99070e506a999e48ce421fd766ccd989576c15d1e260c283fa77456` |
| Closing cursor, state hash | 540, `3dd7e51f0b3dbfbbea658d4261e6598f445b04bb3d845bc8f76302a2f4c53ec2` |
| Ordered events | `5d8057f3a50f5b5c1729764c90f5c6c02cc2335f5ff7473b8dd8708394b93023` |
| Checkpoints (ticks) | 0, 168 (asleep), 38,689, 38,881, 38,992 (mid-climb past y 48), 39,099, 39,206, 39,251, 40,567 (table lifted), 40,808, 40,888, 40,987 |
| W7 run digest (`record -family workshop -case home`) | `adbafddab9a491e7e2225bb9e53fd1a0fa8ec4cad3d069435c5b7df2056fc906` |

The trial input also binds the case, so `verify-workshop` refuses this
home trial (`workshop checkpoint identity mismatch`, exit 1).

## Reproduce and verify

```sh
# Scout the route again: it writes the same 92 commands, byte for byte.
go run ./cmd/worldlab home -survey -seed 20261207 -out <new dir>

# Record the frozen trip and verify it cold. Only a zero exit counts.
go run ./cmd/worldlab home -seed 20261207 \
  -commands docs/superpowers/evidence/2026-12-21-plan6/home-commands.jsonl -out <new dir>
go run ./cmd/worldlab verify-home -out <dir>
# One window from its checkpoint, for example the climb past y 48:
go run ./cmd/worldlab verify-home -out <dir> -window 5

# The same trip as a W7 run, and its cold and checkpoint replay.
go run ./cmd/worldlab record -family workshop -case home -seed 20261207 -out <new dir>
go run ./cmd/worldlab replay -run <recording> -out <new dir>

# The tests: the committed log, the six controls, the closing check and a mid-climb resume.
go test -count=1 -run 'TestHome|TestAudit|TestW7' ./cmd/worldlab
```

`verify-home` printed `verified 8 home milestones from spawn, 11 windows,
cursor=540 hash=13d063dd…1951`, and the replay printed `Verified cold and
checkpoint replay`. In the full suite the trip is row 177, `workshop/home`
in directory `home`, run for 40,987 ticks and checked by `verify-home`.

## Watch it

```sh
go run ./cmd/worldlab view -case home -results <trial dir>
# or the W7 recording:
go run ./cmd/worldlab view -run <recording>
pnpm --filter @symbios/web dev --config src/scene/dev/lab.vite.ts --port 5174
```

Open `http://127.0.0.1:5174/?stream=lab&quality=balanced`. To see the
creature asleep, seek to 168. Seek to 39,251 for the top rung, just before
the creature steps onto the tower, and to 40,567 for the floor with the
table lifted. Seek to 40,987 for the closing state, with the ladders on
the tower and the cottage.
