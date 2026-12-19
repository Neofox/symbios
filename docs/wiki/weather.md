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

One island day, recorded in World Lab (`-case island`) with a frame every 15 minutes of island time. The film and the stills below show the island before its redesign; they have not been re-shot.

</Clip>

<div class="pair">
  <figure v-for="[file, label] in shots" :key="file"><img :src="withBase('/media/day-' + file + '.jpg')" :alt="'The island at ' + label.toLowerCase() + '.'" loading="lazy" /><figcaption>{{ label }}</figcaption></figure>
</div>

## Four weather regions

The island is split into quadrants: northwest, northeast, southwest and southeast. Each draws its own weather from its own seeded random stream, so it can rain on one side and stay dry on the other. A sample holds for five simulated minutes.

Each region tracks **temperature**, **humidity**, **cloud cover**, **wind** and **rain**. Temperature and humidity drift toward targets set by the sun and season, with a memory of about half a day. Clouds gather where the air is humid. Rain needs both humid air and cloud cover, and the weaker of the two limits how hard it rains. Clouds also dim the daylight that plants receive.

A creature only feels the weather of the region it stands in. World Lab’s probe shows the exact readings for any bed.

## The wet half of the year, before the redesign

On the island before its [redesign](/source/docs/adr/0023-island-redesign.md.txt), rain was not spread evenly: over the first year most of it fell in the second half. This chart counts the rain reaching the ground each day across that island.

<FloodYear show="rain" />

What that rain did to the ground is on the [water page](/water#one-wet-season-before-the-redesign).

## Four seasons

The island's temperature and humidity follow curves set in its manifest. Since the redesign the island uses the curves of a private lab world, `worlds/seasonlab`, which make four seasons of 15 days each:

| Season | Days | Mean air | Share of the year’s rain and snow |
| --- | --- | --- | --- |
| Spring | 0–14 | about 11 °C, rising from about 2 to 20 °C | about a fifth |
| Summer | 15–29 | about 25 °C, afternoons near 29 °C | under 12% |
| Autumn | 30–44 | about 10 °C, falling from about 19 to 1 °C | over 40%, the wettest |
| Winter | 45–59 | about −3 °C, below freezing on 14–15 days | a fifth to a quarter, more than 90% of it snow |

The means and shares are the lab’s years 2 and 3 on five weather seeds. On the same five seeds the island’s own gate measured the same season means, to the nearest 0.1 °C. The first and last days come from `worldlab climate` on one of them. Where the air is at or below 0 °C, precipitation falls as snow. When a region’s rolling temperature, which remembers about half a day, drops below 0 °C, its weather condition reads `freezing`. Plants never see a season’s name: they respond to the temperature, the light, the moisture and the length of the day. The [water](/water#snow-and-ice) and [plant](/plants#winter) pages show what the cold does. The lab’s [independent check](/lab#a-year-of-seasons) tests all of this over three years, and the island’s gate does the same on the island.

<!-- sources:worlds/island/manifest.json internal/world/weather.go internal/world/rain.go worlds/seasonlab/manifest.json docs/adr/0022-four-seasons.md docs/adr/0023-island-redesign.md -->
