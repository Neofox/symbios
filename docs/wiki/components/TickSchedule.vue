<script setup>
// The installed kernel schedule, read from Go at build time, as two moving timelines.
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import facts from '../.generated/facts.json'
import island from '../../../worlds/island/manifest.json'

const step = island.clock.stepMillis
const systems = facts.schedule.map((s, order) => ({ ...s, order }))
const fast = systems.filter(s => s.cadence > 0 && s.cadence <= 20)
const slow = systems.filter(s => s.cadence > 20)
const slowCadence = Math.max(...slow.map(s => s.cadence))
const FAST_SPAN = 20, SLOW_SPAN = slowCadence * 3
const colors = { actions: '#a6542b', rain: '#2f6fb5', liquids: '#2f6fb5', weather: '#7a6a2e', soil: '#8a5a3a', vegetation: '#2a8a5a', animals: '#8f6f9e' }
const color = s => colors[s.name] ?? '#50604e'
const every = s => {
  const ms = s.cadence * step
  return ms < 1000 ? ms + ' ms' : ms < 60000 ? ms / 1000 + ' s' : ms / 60000 + ' min'
}
const due = (s, t) => s.cadence > 0 && (t - s.phase) % s.cadence === 0
const tick = ref(0)
// The slow lane is a different scale: its needle sweeps 150 ticks for each fast tick shown.
const SLOW_STEP = 150
const slowTick = computed(() => tick.value * SLOW_STEP % SLOW_SPAN)
const shownTick = computed(() => tick.value % FAST_SPAN)
const now = computed(() => systems.filter(s => s.cadence <= 20 ? due(s, shownTick.value) : slowTick.value % s.cadence < SLOW_STEP))
const playing = ref(false)
let timer
const play = () => { clearInterval(timer); playing.value = true; timer = setInterval(() => { tick.value++ }, 420) }
const pause = () => { clearInterval(timer); playing.value = false }
onMounted(() => { if (!matchMedia('(prefers-reduced-motion: reduce)').matches) play() })
onBeforeUnmount(pause)
const W = 640, L = 118, R = 16
const fx = t => L + t / FAST_SPAN * (W - L - R)
const sx = t => L + t / SLOW_SPAN * (W - L - R)
</script>

<template>
  <figure class="stage schedule">
    <svg :viewBox="`0 0 ${W} ${70 + fast.length * 32 + 60 + slow.length * 32}`" role="img"
      :aria-label="'Kernel schedule: ' + systems.map(s => s.name + ' every ' + s.cadence + ' ticks').join(', ')">
      <text x="0" y="16" class="lane">Fast lane · ticks 0–{{ FAST_SPAN - 1 }} · one tick is {{ step }} ms</text>
      <g v-for="t in FAST_SPAN" :key="'f' + t">
        <text :x="fx(t - 1) + 8" y="38" class="tick" text-anchor="middle">{{ t - 1 }}</text>
      </g>
      <rect :x="fx(shownTick)" y="26" :width="fx(1) - fx(0)" :height="18 + fast.length * 32" class="head" />
      <g v-for="(s, i) in fast" :key="s.name" :transform="`translate(0 ${48 + i * 32})`">
        <text x="0" y="14" class="name">{{ s.name }}</text>
        <text x="0" y="27" class="law">every {{ every(s) }}</text>
        <rect v-for="t in FAST_SPAN" v-show="due(s, t - 1)" :key="t" :x="fx(t - 1) + 2" y="3" :width="fx(1) - fx(0) - 4" height="16" rx="3"
          :fill="color(s)" :class="{ on: shownTick === t - 1 }" />
      </g>
      <g :transform="`translate(0 ${60 + fast.length * 32 + 14})`">
        <text x="0" y="0" class="lane">Slow lane · ticks 0–{{ (SLOW_SPAN).toLocaleString('en-US') }}</text>
        <text v-for="k in 4" :key="'s' + k" :x="sx((k - 1) * slowCadence)" y="22" class="tick" text-anchor="middle">{{ ((k - 1) * slowCadence).toLocaleString('en-US') }}</text>
        <line :x1="sx(slowTick)" :x2="sx(slowTick)" y1="28" :y2="34 + slow.length * 32" class="needle" />
        <g v-for="(s, i) in slow" :key="s.name" :transform="`translate(0 ${32 + i * 32})`">
          <text x="0" y="14" class="name">{{ s.name }}</text>
          <text x="0" y="27" class="law">every {{ every(s) }}</text>
          <line :x1="sx(0)" :x2="sx(SLOW_SPAN)" y1="11" y2="11" class="rail" />
          <circle v-for="k in 4" :key="k" :cx="sx((k - 1) * slowCadence)" cy="11" r="6" :fill="color(s)" />
        </g>
      </g>
    </svg>
    <p class="order" aria-live="off">
      <strong>Order inside a tick:</strong>
      <span v-for="s in systems" :key="s.name" :class="{ active: now.includes(s) }"><i :style="{ background: color(s) }" />{{ s.name }}</span>
    </p>
    <div class="controls">
      <button type="button" @click="playing ? pause() : play()">{{ playing ? 'Pause' : 'Play' }}</button>
      <button type="button" :disabled="playing" @click="tick++">Next tick</button>
      <small>Cadences read from the installed island at build time.</small>
    </div>
  </figure>
</template>

<style scoped>
svg { width: 100%; height: auto; display: block }
.lane { font-size: 12px; font-weight: 650; fill: #27382a }
.tick { font-size: 10px; fill: #5d6b5a; font-variant-numeric: tabular-nums }
.name { font-size: 12px; font-weight: 600; fill: #27382a }
.law { font-size: 9.5px; fill: #5d6b5a }
.head { fill: #a6542b; opacity: .1 }
rect.on { stroke: #27382a; stroke-width: 1.5 }
.rail { stroke: #cfd4c2; stroke-width: 2 }
.needle { stroke: #a6542b; stroke-width: 2; transition: transform .3s }
.order { display: flex; flex-wrap: wrap; gap: 6px 14px; align-items: center; font-size: .86rem; margin: .6rem 0 }
.order span { display: inline-flex; align-items: center; gap: 5px; opacity: .55; transition: opacity .2s }
.order span.active { opacity: 1; font-weight: 650 }
.order i { width: 9px; height: 9px; border-radius: 2px; display: inline-block }
.controls small { color: #50604e }
</style>
