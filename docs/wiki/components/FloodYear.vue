<script setup>
// One island year from the shallow-pool study: daily rain and flooded ground.
import raw from '../../superpowers/evidence/2026-12-13-shallow/daily.csv?raw'
import island from '../../../worlds/island/manifest.json'
import LineChart from './LineChart.vue'
import { rows, latest } from './csv.js'

const props = defineProps({ show: { type: String, default: 'both' } })

const all = rows(raw)
const law = latest(all)
const days = all.filter(r => r.law === law).sort((a, b) => a.day - b.day)
const year = island.climate.yearLengthDays
const wet = [{ from: year / 2, to: year, label: 'Wet half of the year' }]
const rain = days.slice(1).map((r, i) => [r.day, (r.admittedMl - days[i].admittedMl) / 1e6])
// Each top soil face is 0.25 m² (a 0.5 m block).
const face = island.blocks.volume.blockMeters ** 2
const flooded = days.map(r => [r.day, r.flooded * face])
const ticks = Array.from({ length: year / 10 + 1 }, (_, i) => i * 10)
</script>

<template>
  <div class="stage">
    <LineChart v-if="props.show !== 'flood'" bars :series="[{ name: 'Rain reaching the ground', color: '#2f6fb5', points: rain }]" :bands="wet" :x-ticks="ticks"
      :height="150" x-label="Day of the year" y-label="Rain per day (m³)." xName="Day"
      caption="Total over the whole island." />
    <LineChart v-if="props.show !== 'rain'" :series="[{ name: 'Flooded soil', color: '#b8662a', points: flooded, area: true }]" :bands="wet" :x-ticks="ticks"
      x-label="Day of the year" y-label="Flooded soil (m²)." xName="Day"
      :caption="`Soil that started dry and now stands in enough water to stress roots. From the shallow-pool study, seed 20261208.`" />
  </div>
</template>
