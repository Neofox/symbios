<script setup>
import PlantLife from './components/PlantLife.vue'
import NutrientCycle from './components/NutrientCycle.vue'
import Clip from './components/Clip.vue'
</script>

# Soil and plants

<p class="lede">Every plant on the island is an individual with an age, a stage, a bed and a store of nutrients. It needs light, water, warmth and the right soil. It competes with its neighbours for all of them. Nobody plants or waters anything yet. Seeds fall, sprout or fail on their own.</p>

## A plant’s life

Each species moves through the same stages: seed, sprout, young, mature, fruiting and withered. Each stage sets how tall the plant is, how much shade it casts and what it needs. Pick a species to see its profile as installed.

<PlantLife />

A plant only advances when conditions suit it. Too little light, water or warmth, or too much flooding, makes it stressed. A stressed plant grows slowly, and one stressed for too long dies and becomes litter.

## A cleared grove grows back

<Clip src="/media/grove.mp4" poster="/media/grove.jpg" alt="A small plot beside two oaks, seen every few days over half a year. Seedlings appear in the clearing and grow.">

A clearing beside two oaks in World Lab (`-case grove -arm both -seed 20261208`). Seeds come from the soil bank and from the parents. One frame every three days for half a simulated year.

</Clip>

## Roots compete

Plants in the same root zone share its water and nutrients. Each soil step, every plant asks for what its stage needs and the zone divides what it has. A tall crown shades shorter plants and cuts the light they get. A seed can only sprout on a free bed with room for its footprint, so a crowded bed can hold a seed for a long time.

## The nutrient cycle

<NutrientCycle />

The cycle is local: a nutrient unit stays on its bed unless a seed carries it away. On sloping ground, more seeds fall downhill than uphill, and some leave the map. Over many years high ground loses nutrients. The [roadmap](/roadmap#why-the-gate-is-still-open) shows how much.

## Soils

What a surface can hold for roots, as installed. Rates are per simulated hour.

<!--@include: ./.generated/soils.md-->

Stone and other surfaces without capacity can carry surface water but feed no roots. Every species and the products it yields are listed under [world settings](/world#scenery-yields).

<!-- sources:internal/world/vegetation.go internal/world/allocation.go internal/world/soil.go docs/adr/0015-vegetation.md docs/superpowers/specs/2026-12-12-world-4-vegetation-design.md docs/superpowers/specs/2026-12-13-world-4-1-nutrients.md -->
