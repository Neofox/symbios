<script setup>
// What the installed island starts with, read from Go at build time.
import facts from '../.generated/facts.json'
import island from '../../../worlds/island/manifest.json'

const names = { round: 'round tree', shrub: 'shrub', pine: 'pine', birch: 'birch', maple: 'maple', apple: 'apple', oak: 'oak', berry: 'berry bush', carrot: 'carrot' }
const plants = Object.entries(facts.plants).map(([slug, n]) => ({ name: names[slug.replace('flora.', '')] ?? slug, n }))
  .sort((a, b) => b.n - a.n)
const peak = Math.max(...plants.map(p => p.n))
const total = plants.reduce((s, p) => s + p.n, 0)
const water = facts.waterBodies
const laws = facts.schedule.map(s => s.name + ' ' + s.version).join(' · ')
const n = v => v.toLocaleString('en-US')
</script>

<template>
  <div class="census">
    <section>
      <h3>{{ n(total) }} plants of {{ plants.length }} species</h3>
      <ul class="bars">
        <li v-for="p in plants" :key="p.name">
          <span class="name">{{ p.name }}</span>
          <span class="track"><span class="bar" :style="{ width: Math.max(1.5, p.n / peak * 100) + '%' }" /></span>
          <span class="n">{{ n(p.n) }}</span>
        </li>
      </ul>
    </section>
    <section class="side">
      <h3>Water and time</h3>
      <dl>
        <div><dt>Sea</dt><dd>{{ water.sea ?? 0 }}</dd></div>
        <div><dt>Springs</dt><dd>{{ water.spring ?? 0 }}</dd></div>
        <div><dt>Pools and lakes</dt><dd>{{ water.pool ?? 0 }}</dd></div>
        <div><dt>Day</dt><dd>{{ island.clock.dayLengthMillis / 3600000 }} h</dd></div>
        <div><dt>Year</dt><dd>{{ island.climate.yearLengthDays }} days</dd></div>
        <div><dt>Weather regions</dt><dd>{{ island.climate.regionLayout }}</dd></div>
      </dl>
      <p class="laws">Laws in force: {{ laws }}. Saves use checkpoint format {{ facts.checkpointFormat }} and protocol {{ island.protocolVersion }}.</p>
    </section>
  </div>
</template>

<style scoped>
.census { display: grid; grid-template-columns: 3fr 2fr; gap: 28px; margin: 1rem 0 }
h3 { font-size: 1.05rem; margin: 0 0 .6rem }
.bars { list-style: none; padding: 0; margin: 0; display: grid; gap: 5px }
.bars li { display: grid; grid-template-columns: 6.5rem 1fr 3rem; gap: 10px; align-items: center; margin: 0; font-size: .9rem }
.track { height: 12px }
.bar { display: block; height: 100%; background: #2a8a5a; border-radius: 0 4px 4px 0 }
.n { text-align: right; font-variant-numeric: tabular-nums; font-weight: 600 }
dl { display: grid; grid-template-columns: 1fr 1fr; gap: 10px 16px; margin: 0 }
dt { font-size: .78rem; color: #50604e } dd { margin: 0; font-size: 1.3rem; font-weight: 650; font-variant-numeric: tabular-nums }
.laws { font-size: .8rem; color: #50604e; margin-top: .9rem }
@media (max-width: 640px) { .census { grid-template-columns: 1fr } }
</style>
