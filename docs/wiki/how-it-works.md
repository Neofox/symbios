<script setup>
import TickSchedule from './components/TickSchedule.vue'
</script>

# How a tick runs

<p class="lede">Genesis Island runs on one clock. Each tick, Go runs every system that is due, in a fixed order. Nothing depends on the wall clock, the network or chance outside the world’s own seeded random source. The same inputs always give the same world.</p>

## The schedule

Fast systems run often and do little work each time. Slow systems run rarely and look at the whole island. The diagram below is the schedule Go reports for the installed island.

<TickSchedule />

Every tick ends in the same order, **resources → workshop → animals → actions**.

- **Resources** renew eligible stocks. A renewable node can fill in time for a gather on that tick. It earns nothing while full. Plants grow their own products during the vegetation step.
- **Workshop** marks due batches ready in station ID order. A [kiln or still](/recipes) can finish while its owner sleeps or works elsewhere.
- **Animals** each live one tick in ID order. [Sheep and rabbits](/animals) go before the creature, so it always finds a sheep where it sees one.
- **Actions** run in creature ID order. Go moves the creature and resolves its actions, checking reach, inventory and targets each time.
- **Rain** and **liquids** run on the short cadence. Rain that fell since the last step enters the ground. Water then soaks in, runs off, pools and spills. See [Water](/water).
- **Weather**, **soil** and **vegetation** run on the long cadence. Each weather region draws new conditions. Roots share water and nutrients. Plants grow, seed, age and decay. See [Time and weather](/weather) and [Soil and plants](/plants).

## Why the order matters

The [recorded kiln](/lab#replay-the-workshop) took its log and fuel at tick 71,560. On tick 72,160 the workshop made the charcoal ready before the creature’s action ran. A restart one tick earlier produces that event exactly once.

Water that settles in one step changes what plants feel in the next soil step. A dig can open a path after the liquid step has run, so the next liquid step fills it and reports the flow as a separate event. Because every system reads the state left by the one before it, replaying the same commands gives the same events, byte for byte.

## Where it runs

The live runtime, crash recovery and [World Lab](/lab) all drive this same kernel. The live island steps at real time. World Lab steps as fast as the machine allows, so a simulated year takes minutes. [Architecture](/architecture) shows how the runtime, store, observer and lab fit together.

<!-- sources:internal/world/kernel.go internal/world/step.go internal/world/workshop.go internal/runtime/runtime.go -->
