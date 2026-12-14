<script setup>
// Surface routing before and after the December 14 optimization: median time per operation.
import raw from '../../superpowers/evidence/2026-12-14-routing/bench.csv?raw'
import { rows, groupBy, fmt } from './csv.js'

const median = list => { const s = [...list].sort((a, b) => a - b); return s[Math.floor(s.length / 2)] }
const labels = { RunoffWideFrontier: 'Explore a wide flat', RunoffWideBalance: 'Continue balancing' }
const label = c => labels[c] ?? c.replace('W3Catchment/width', 'Catchment, width ').replace('/storm', ', storm ')
const ops = [...groupBy(rows(raw), 'case')].map(([c, list]) => {
  const before = median(list.filter(r => r.build === 'old').map(r => r.nsPerOp))
  const after = median(list.filter(r => r.build !== 'old').map(r => r.nsPerOp))
  return { name: label(c), before, after, share: after / before * 100 }
}).sort((a, b) => a.share - b.share)
const time = ns => ns >= 1e6 ? fmt(ns / 1e6, 2) + ' ms' : fmt(ns / 1e3, 2) + ' µs'
</script>

<template>
  <figure class="stage bench">
    <figcaption><strong>Time per operation after the change, as a share of before.</strong> Median of five samples each.</figcaption>
    <div v-for="o in ops" :key="o.name" class="row" :title="`${o.name}: ${time(o.before)} → ${time(o.after)}`">
      <span class="name">{{ o.name }}</span>
      <span class="track"><span class="bar" :style="{ width: o.share + '%' }" /><span class="ref" /></span>
      <span class="value">{{ fmt(o.share) }}%</span>
      <small>{{ time(o.before) }} → {{ time(o.after) }}</small>
    </div>
    <small>The dashed line marks the old time (100%).</small>
  </figure>
</template>

<style scoped>
.bench { font-variant-numeric: tabular-nums }
.row { display: grid; grid-template-columns: minmax(9rem, 13rem) 1fr 3rem; gap: 2px 12px; align-items: center; margin: 10px 0 }
.row small { grid-column: 2 / 4; color: #50604e; font-size: .78rem }
.name { font-size: .88rem }
.track { position: relative; height: 16px; background: #e2e5d8; border-radius: 0 4px 4px 0 }
.bar { position: absolute; inset: 0 auto 0 0; background: #2f6fb5; border-radius: 0 4px 4px 0 }
.ref { position: absolute; right: 0; top: -3px; bottom: -3px; border-right: 1.5px dashed #50604e }
.value { font-weight: 650; text-align: right }
@media (max-width: 560px) { .row { grid-template-columns: 1fr 3rem } .name { grid-column: 1 / 3 } .row small { grid-column: 1 / 3 } }
</style>
