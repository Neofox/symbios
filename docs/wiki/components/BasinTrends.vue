<script setup>
// Twenty years in the five test basins under W4.1: trees and upland nutrients.
import raw from '../../superpowers/evidence/2026-12-13-w41/annual.csv?raw'
import LineChart from './LineChart.vue'
import { rows, groupBy, fmt } from './csv.js'

const basins = groupBy(rows(raw).filter(r => r.case === 'forest-basins'), 'seed')
const seeds = [...basins.keys()].sort()
const line = (key, color) => {
  const runs = seeds.map(seed => ({ name: 'Seed ' + seed, color, thin: true,
    points: basins.get(seed).sort((a, b) => a.year - b.year).map(r => [r.year, key(r)]) }))
  const years = runs[0].points.map(p => p[0])
  const mean = years.map(y => [y, runs.reduce((sum, r) => sum + (r.points.find(p => p[0] === y)?.[1] ?? 0), 0) / runs.length])
  return [...runs, { name: 'Mean of five', color, points: mean, label: 'Mean' }]
}
const trees = line(r => r.birchAlive + r.pineAlive, '#2a8a5a')
const upland = line(r => r.highStock, '#b8662a')
const ticks = [0, 5, 10, 15, 20]
const first = upland.at(-1).points[0][1], last = upland.at(-1).points.at(-1)[1]
</script>

<template>
  <div class="stage">
    <LineChart :series="trees" :x-ticks="ticks" x-label="Year" xName="Year" :digits="1" :height="200"
      y-label="Living trees per basin." caption="Birch and pine. Thin lines are the five weather seeds." />
    <LineChart :series="upland" :x-ticks="ticks" x-label="Year" xName="Year" :digits="0" :height="200"
      y-label="Nutrients on high ground (units)."
      :caption="`Soil, plants, seeds and litter above the valley floor. The mean fell from ${fmt(first)} to ${fmt(last)} units.`" />
  </div>
</template>
