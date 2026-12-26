# ADR 0038 — Living landmarks and salvage

26 December 2026

## Decision

Every placed scenery asset on the installed island has a living owner or a way to recover materials and clear its footprint. Its entry in the manifest gives it a specific name. A regression check covers every kind, including kinds with no installed placement. Tiny ground scatter has no ID, collision or stock.

### Life on the island

The wild hive tree, two flower banks and six giant mushrooms join the [vegetation system](0015-vegetation.md). Each starts mature. The new species have no seed dispersal. A healthy plant replenishes its crop from growth, biomass and nutrients. Dormancy interrupts growth. These plants can wither and be lost, including the single hive tree.

Gathering takes honeycomb, herbs or mushrooms. Clearing takes the structural products and removes the owner. A comb is edible, can be combined with thread to make a candle or can be baked into a cake at a campfire. The knife requirement for sap and optional axe bonus for felling still depend on the workshop rules.

The viewer draws the tree bare in winter. Bees fly near its entrance in warm, dry, calm daylight. Their motion is a visual cue driven by simulation time and the weather. The hive has one stock in Go. Individual bees have no inventory or pollination rules.

### One-off finds

The wreck, cave mouth, crystal clusters, woodpile, crate stack and potting bench offer finite supplies. An empty site stays where it was until dismantled. A separate salvage yield pays for dismantling once. Dismantling first forfeits any remaining supplies. This also lets the creature clear an exhausted quarry, ore vein or clay mound.

The creature sees a gather product and coarse stock band only in reach, with a required tool if any. A full pack can prevent collection even when the product is visible. The mind can approach broad objects by their edges and distinguish salvage from timber. Inspecting an object in the viewer reads the latest block store and issues no command.

### Persistence

The bundle changes. Start an empty world store and retain previous worlds with their own build. All 1,323 static props keep their IDs and positions. Terrain and water stay unchanged.

The flower banks keep their original IDs, `scn_000001` and `scn_000002`. Each has a 2 × 2 living stem on level grass at the centre of its 6 × 4 artwork. Placement still reserves the full artwork. Moving the banks would allocate two new scenery IDs where an existing island can already have living trees. The last static prop remains `scn_001363`.

The wire protocol remains 10.5.0. Existing species, recipes, observation products, gather counts and clear events carry all the changes. There is no new scheduled system, checkpoint format or save conversion. A mind can move by the existing explicit move procedure. Its old buildings, animals and pack stay on the old island.
