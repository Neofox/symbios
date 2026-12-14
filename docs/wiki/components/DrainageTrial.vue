<script setup>
// The transport study: upland nutrients in the original basins and with a lower outlet plus more land.
import raw from '../../superpowers/evidence/2026-12-13-transport/annual.csv?raw'
import LineChart from './LineChart.vue'
import { rows } from './csv.js'

const all = rows(raw)
const seeds = [...new Set(all.filter(r => r.layout === 'both').map(r => r.seed))]
const names = { same: 'Original basins', both: 'Lower outlet and more land' }
const colors = { same: '#b8662a', both: '#2f6fb5' }
const series = ['same', 'both'].flatMap(layout => seeds.map((seed, i) => ({
  name: names[layout] + ' · ' + seed, color: colors[layout], label: i === 0 ? names[layout] : undefined,
  points: all.filter(r => r.layout === layout && r.seed === seed).sort((a, b) => a.year - b.year).map(r => [r.year, r.high])
})))
</script>

<template>
  <div class="stage">
    <LineChart :series="series" :x-ticks="[0, 2, 4, 6, 8, 10]" x-label="Year" xName="Year" :height="210"
      y-label="Nutrients on high ground (units)." :caption="`Two weather seeds per landscape, ${seeds.join(' and ')}.`" />
  </div>
</template>
