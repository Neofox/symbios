<script setup>
import ArchitectureFlow from './components/ArchitectureFlow.vue'
</script>

# Architecture

<p class="lede">Go owns the world. Everything else reads from it or asks it to act. Closing the observer leaves the island running, and a crash loses at most the quiet ticks since the last save.</p>

Pick a path to follow it through the system.

<ArchitectureFlow />

## The Go runtime

The runtime loads the installed world and bundle, then advances the [scheduled kernel](/how-it-works) one tick at a time. It accepts commands, validates them against the world and serves the observer API. Live play, recovery and World Lab share this kernel. A small experimental layout can have very different drainage from the island. Compare the inputs when interpreting a result.

## What an observer sees

Each connection starts with one `hello` before any world data, then a snapshot, then events in order. The 3D viewer downloads the block world and checks it against the snapshot’s fingerprint, which covers chunks, water, mutable props and visible plants. If the handshake or the snapshot stalls, it reconnects. A late snapshot from the same epoch cannot roll the view back. When a growth step changes many plants, the viewer publishes them together once the batch is complete.

Some of the picture is the viewer’s own. It lays the creature on its bed, sits it on a stool or holds it against a ladder, while the server’s position stays beside the bed or in the ladder’s cell. It picks each movement from the state it receives. None of this goes back to Go.

The [wild hive](/actions#the-hive-and-the-wreck) has one living owner in Go. The viewer draws bees near the hive from weather and simulation time. It reads plant stocks, finite gather counts and cleared footprints from the same block store it draws. The creature learns about those stocks through its own local observations.

A [kiln](/recipes) changing from firing to ready produces a durable station event and a full entity update. Placed stations sit outside the block fingerprint. After a reconnect the viewer reads the current job from the new snapshot.

A creature gets a much smaller [observation](/actions): what it can see from where it stands, the weather and visible condition bands. Exact soil and plant readings stay inside World Lab.

A creature cannot probe the far side of a wall by trying to build there. Go checks reach, then [sight](/source/docs/adr/0018-pre-w6.md.txt) before it checks occupancy. Hidden air and hidden stone give the same answer, `unknown_target`. The creature can see through water. Go checks again when work starts and when it finishes.

## Where the mind fits

A creature can have a mind of its own, a separate program that connects to the world with the creature's key. It sees what the creature sees, remembers, learns and asks to act, and the world checks each request. With a database, a key and confirmed prices, a language model leads it: about once a minute it has a thought, says something aloud now and then, and decides what it wants, from tasting a berry to building a house, painting a picture or writing you a letter. What it paints, carves or builds it works out in a longer thought when it begins. Its hands carry that out by plain rules. What the model says of the world stays a guess until the creature has tried it. When no thought comes it lives by its own rules and what it has learned, and without a mind it dozes. In the viewer you can read its thoughts over its head. World Lab's trips still come from command files.

The [private lab](/lab#compare-two-recordings) can replay two worlds at the same tick. Each recording freezes its inputs and keeps checkpoints, event digests and measured field histories. The viewer reads compressed pages of up to 256 samples, so seeking to winter skips earlier pages. The Go kernel also supplies the map layers. A browser can inspect each branch without changing the live island.

## What survives a restart

The island uses [checkpoint 23](/source/docs/adr/0034-chests-finds-books-and-the-sky.md.txt), protocol 10.5.0 and block format 3. Weather runs law 3, rain law 3, soil law 6, liquids law 10 and vegetation law 5. Each tick ends with resources law 1, workshop law 1, animals law 3, minds law 1, needs law 2, finds law 3 and actions law 19. Navigation rules are version 3, which adds [ladders](/source/docs/adr/0025-buildings-ladders-pick-up.md.txt). Checkpoint 19 keeps snow, ice and each plant’s dormancy, as checkpoint 18 did, and adds the baseflow and transpiration totals and each plant’s transpiration carry. Checkpoint 20 adds what each [animal](/animals) keeps to itself, and checkpoint 21 whether each creature’s mind is connected. Start a fresh store after a change to the format, protocol, bundle or system schedule. Earlier saves and intermediate builds need their original runtime and data.

The 19 checkpoint sections include the station’s batch, its load ID and its due tick. Go rebuilds the list of deadlines after a restart. A ready batch stays put. No processing time passes while the runtime is stopped.

Go saves the material of a dig in progress and any credit toward a node’s next item. Loading a save never generates fresh deposits. Go also checks a pending gather’s duration against the plant and product when the owner is known. A crop can wither while work is under way. The world can still restart, and the gather fails without adding anything to inventory.

Choose a store:

- **Memory**, the default without a database URL. History ends with the process.
- **File**, with `SYMBIOS_STORE=file` and `SYMBIOS_STORE_DIR`. It keeps three `.ckpt` files and a journal. If it finds an old `.json` checkpoint it stops before repairing a torn write or deleting any files.
- **PostgreSQL**, with `SYMBIOS_DATABASE_URL`. Each row holds the same binary format as a file checkpoint. Writes use the connection that holds the world’s writer lock.

Go commits a tick’s events, command records and any due checkpoint together. On restart it loads the latest checkpoint, replays the logged tail, checks that the regenerated events match, then starts a new epoch. `SYMBIOS_CHECKPOINT_EVERY_TICKS` trades replay time against data written.

## Keeping water fast

Surface routing is the most expensive part of a liquid step. Runoff searches bed by bed for the lowest surface it can reach, and the search reuses its buffers, so a visit allocates almost nothing. On a wide flat the search can be long, so each liquid step does a capped amount of work and the next step resumes where it stopped. The search state is part of the checkpoint, so a restart continues the same search. The routing review in the sources below has the measurements.

<!-- sources:internal/runtime/runtime.go internal/world/kernel.go cmd/runtime/main.go internal/runtime/restore.go internal/store/worldlog.go internal/store/filelog/filelog.go internal/mind/mind.go internal/mind/decide.go internal/mind/think.go internal/mind/models/models.go internal/mind/budget/ledger.go apps/web/src/observer.ts apps/web/src/scene/stream/ws.ts packages/contracts/src/stream.ts docs/reviews/2026-12-14-routing.md -->
