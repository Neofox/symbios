<script setup>
// A small SVG line or area chart with a crosshair tooltip and a table view.
// series: [{ name, color, points: [[x, y]], area?, thin?, label? }]
import { computed, ref } from 'vue'
import { fmt } from './csv.js'

const props = defineProps({
  series: { type: Array, required: true },
  xLabel: { type: String, default: '' },
  yLabel: { type: String, default: '' },
  xTicks: { type: Array, default: () => [] },
  yMax: { type: Number, default: 0 },
  bands: { type: Array, default: () => [] },
  height: { type: Number, default: 220 },
  digits: { type: Number, default: 0 },
  xName: { type: String, default: 'Day' },
  caption: { type: String, default: '' },
  bars: { type: Boolean, default: false }
})
const W = 640, M = { l: 58, r: props.series.some(s => s.label) ? 150 : 20, t: 14, b: 34 }
const H = computed(() => props.height)
const xs = computed(() => [...new Set(props.series.flatMap(s => s.points.map(p => p[0])))].sort((a, b) => a - b))
const x0 = computed(() => Math.min(xs.value[0], ...props.bands.map(b => b.from)))
const x1 = computed(() => Math.max(xs.value.at(-1), ...props.bands.map(b => b.to)))
function nice(v) {
  const p = 10 ** Math.floor(Math.log10(v || 1)), f = v / p
  return (f <= 1 ? 1 : f <= 2 ? 2 : f <= 2.5 ? 2.5 : f <= 5 ? 5 : 10) * p
}
const yTop = computed(() => props.yMax || nice(Math.max(...props.series.flatMap(s => s.points.map(p => p[1])))))
const yTicks = computed(() => [0, .25, .5, .75, 1].map(f => f * yTop.value))
const X = x => M.l + (x - x0.value) / (x1.value - x0.value || 1) * (W - M.l - M.r)
const Y = y => H.value - M.b - y / yTop.value * (H.value - M.t - M.b)
const barW = computed(() => Math.max(1.5, Math.min(24, (W - M.l - M.r) / xs.value.length - 2)))
const path = pts => pts.map((p, i) => (i ? 'L' : 'M') + X(p[0]).toFixed(1) + ' ' + Y(p[1]).toFixed(1)).join('')
const area = pts => path(pts) + 'L' + X(pts.at(-1)[0]).toFixed(1) + ' ' + Y(0) + 'L' + X(pts[0][0]).toFixed(1) + ' ' + Y(0) + 'Z'
const short = v => v >= 1e6 ? fmt(v / 1e6, v % 1e6 ? 1 : 0) + 'M' : v >= 1e4 ? fmt(v / 1e3) + 'K' : fmt(v, v < 10 && v % 1 ? 1 : 0)
const ends = computed(() => {
  // Direct labels at line ends, nudged apart so they never overlap.
  const list = props.series.filter(s => s.label).map(s => ({ s, y: Y(s.points.at(-1)[1]) })).sort((a, b) => a.y - b.y)
  for (let i = 1; i < list.length; i++) list[i].y = Math.max(list[i].y, list[i - 1].y + 14)
  return list
})
const hover = ref(null)
function move(e) {
  const svg = e.currentTarget, r = svg.getBoundingClientRect()
  const px = (e.clientX - r.left) / r.width * W
  let best = xs.value[0]
  for (const x of xs.value) if (Math.abs(X(x) - px) < Math.abs(X(best) - px)) best = x
  hover.value = best
}
const at = (s, x) => s.points.find(p => p[0] === x)?.[1]
const tip = computed(() => hover.value == null ? null : {
  x: X(hover.value), rows: props.series.filter(s => !s.thin || props.series.length <= 6)
    .map(s => ({ name: s.name, color: s.color, v: at(s, hover.value) })).filter(r => r.v != null)
})
</script>

<template>
  <figure class="chart">
    <svg :viewBox="`0 0 ${W} ${H}`" role="img" :aria-label="caption || yLabel" @pointermove="move" @pointerleave="hover = null">
      <g v-for="b in bands" :key="b.label">
        <rect :x="X(b.from)" :y="M.t" :width="X(b.to) - X(b.from)" :height="H - M.t - M.b" class="band" />
        <text :x="X(b.from) + 6" :y="M.t + 13" class="band-label">{{ b.label }}</text>
      </g>
      <g class="grid">
        <g v-for="t in yTicks" :key="t">
          <line :x1="M.l" :x2="W - M.r" :y1="Y(t)" :y2="Y(t)" />
          <text :x="M.l - 8" :y="Y(t) + 4" text-anchor="end">{{ short(t) }}</text>
        </g>
        <text v-for="t in xTicks" :key="'x' + t" :x="X(t)" :y="H - M.b + 18" text-anchor="middle">{{ t }}</text>
        <text :x="M.l" :y="H - 4" class="axis-label">{{ xLabel }}</text>
      </g>
      <template v-for="s in series" :key="s.name">
        <template v-if="bars">
          <rect v-for="p in s.points" :key="p[0]" :x="X(p[0]) - barW / 2" :y="Y(p[1])" :width="barW"
            :height="Math.max(0, Y(0) - Y(p[1]))" :fill="s.color" rx="1" />
        </template>
        <template v-else>
          <path v-if="s.area" :d="area(s.points)" :fill="s.color" opacity=".12" />
          <path :d="path(s.points)" fill="none" :stroke="s.color" :stroke-width="s.thin ? 1.25 : 2"
            :opacity="s.thin ? .45 : 1" stroke-linejoin="round" stroke-linecap="round" />
        </template>
      </template>
      <g v-for="e in ends" :key="'e' + e.s.name">
        <circle :cx="X(e.s.points.at(-1)[0])" :cy="Y(e.s.points.at(-1)[1])" r="4" :fill="e.s.color" stroke="#fbfaf4" stroke-width="2" />
        <text :x="X(e.s.points.at(-1)[0]) + 9" :y="e.y + 4" class="end">{{ e.s.label }}</text>
      </g>
      <g v-if="tip" class="tip">
        <line :x1="tip.x" :x2="tip.x" :y1="M.t" :y2="H - M.b" />
        <circle v-for="r in tip.rows" :key="r.name" :cx="tip.x" :cy="Y(r.v)" r="4" :fill="r.color" stroke="#fbfaf4" stroke-width="2" />
      </g>
    </svg>
    <div v-if="tip" class="tooltip" :style="{ left: Math.min(tip.x / W * 100, 70) + '%' }" role="status">
      <strong>{{ xName }} {{ hover }}</strong>
      <span v-for="r in tip.rows" :key="r.name"><i :style="{ background: r.color }" />{{ r.name }} · {{ fmt(r.v, digits) }}</span>
    </div>
    <figcaption><span class="y-label">{{ yLabel }}</span> {{ caption }}</figcaption>
    <details class="table-view">
      <summary>Show the data as a table</summary>
      <div class="scroll"><table>
        <thead><tr><th scope="col">{{ xName }}</th><th v-for="s in series" :key="s.name" scope="col">{{ s.name }}</th></tr></thead>
        <tbody><tr v-for="x in xs" :key="x"><th scope="row">{{ x }}</th><td v-for="s in series" :key="s.name">{{ at(s, x) == null ? '—' : fmt(at(s, x), digits) }}</td></tr></tbody>
      </table></div>
    </details>
  </figure>
</template>

<style scoped>
.chart { position: relative; margin: 1.25rem 0; font-variant-numeric: tabular-nums }
svg { width: 100%; height: auto; display: block; touch-action: pan-y; overflow: visible }
.grid line { stroke: #dcdfd0; stroke-width: 1 }
.grid text, .band-label { fill: #5d6b5a; font-size: 11px }
.axis-label { fill: #5d6b5a; font-size: 11px }
.band { fill: #2f6fb5; opacity: .06 }
.band-label { font-weight: 600 }
.end { fill: #27382a; font-size: 12px; font-weight: 600 }
.tip line { stroke: #8a9784; stroke-width: 1 }
.tooltip { position: absolute; top: 8px; transform: translateX(12px); background: #fffef8; border: 1px solid #d3d8c5; border-radius: 6px;
  padding: 6px 10px; font-size: .78rem; line-height: 1.45; pointer-events: none; display: grid; box-shadow: 0 2px 8px #27382a1a; min-width: 9rem }
.tooltip i { display: inline-block; width: 8px; height: 8px; border-radius: 50%; margin-right: 6px }
figcaption { font-size: .84rem; color: #50604e; margin-top: .25rem }
.y-label { font-weight: 650; color: #27382a }
.table-view summary { font-size: .8rem; color: #50604e; cursor: pointer; margin-top: .3rem }
.scroll { max-height: 260px; overflow: auto }
.table-view table { font-size: .78rem; margin: .4rem 0 }
</style>
