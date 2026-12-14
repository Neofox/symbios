<script setup>
import Clip from './components/Clip.vue'
import FloodYear from './components/FloodYear.vue'
import island from '../../worlds/island/manifest.json'
import { withBase } from 'vitepress'
const { clock, climate } = island
const hours = clock.dayLengthMillis / 3600000
const shots = [['dawn', 'Dawn'], ['noon', 'Noon'], ['dusk', 'Dusk'], ['night', 'Night']]
</script>

# Time and weather

<p class="lede">The island keeps its own time. One tick is {{ clock.stepMillis }} ms, a day lasts {{ hours }} hours, and a year has {{ climate.yearLengthDays }} days. The sun follows a latitude of {{ climate.latitudeDegrees }}° on a planet tilted {{ climate.axialTiltDegrees }}°, so days and temperatures change with the season.</p>

## A day on the island

<Clip wide src="/media/island-day.mp4" poster="/media/island-day.jpg" alt="Genesis Island from dawn to the next dawn, one frame every half hour of island time.">

One island day, recorded in World Lab (`-case island`) with a frame every 15 minutes of island time.

</Clip>

<div class="pair">
  <figure v-for="[file, label] in shots" :key="file"><img :src="withBase('/media/day-' + file + '.jpg')" :alt="'The island at ' + label.toLowerCase() + '.'" loading="lazy" /><figcaption>{{ label }}</figcaption></figure>
</div>

## Four weather regions

The island is split into quadrants: northwest, northeast, southwest and southeast. Each draws its own weather from its own seeded random stream, so it can rain on one side and stay dry on the other. A sample holds for five simulated minutes.

Each region tracks **temperature**, **humidity**, **cloud cover**, **wind** and **rain**. Temperature and humidity drift toward targets set by the sun and season, with a memory of about half a day. Clouds gather where the air is humid. Rain needs both humid air and cloud cover, and the weaker of the two limits how hard it rains. Clouds also dim the daylight that plants receive.

A creature only feels the weather of the region it stands in. World Lab’s probe shows the exact readings for any bed.

## The wet half of the year

Rain is not spread evenly. Over the first year most rain falls in the second half. This chart counts the rain reaching the ground each day across the whole island.

<FloodYear show="rain" />

What that rain does to the ground is on the [water page](/water#one-wet-season).

<!-- sources:worlds/island/manifest.json internal/world/weather.go internal/world/rain.go -->
