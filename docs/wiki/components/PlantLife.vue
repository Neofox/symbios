<script setup>
// A plant's life stages, drawn from the installed species profiles.
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import island from '../../../worlds/island/manifest.json'
import facts from '../.generated/facts.json'

const dayMs = island.clock.dayLengthMillis
const species = island.vegetation.species
const name = s => s.slug.replace('flora.', '')
const selected = ref('flora.oak')
const sp = computed(() => species.find(s => s.slug === selected.value))
const total = computed(() => sp.value.stages.reduce((n, s) => n + s.durationMs, 0))
const days = ms => { const d = ms / dayMs; return (d < 10 ? +d.toFixed(2) : Math.round(d)) + (d === 1 ? ' day' : ' days') }
const stageColor = { seed: '#9a7b4f', sprout: '#8fbf6a', young: '#5f9e5a', mature: '#3f7148', fruiting: '#a6542b', withered: '#9a8f74' }
const t = ref(0), playing = ref(false)
let timer
const play = () => { clearInterval(timer); playing.value = true; timer = setInterval(() => { t.value = (t.value + 0.01) % 1 }, 80) }
const pause = () => { clearInterval(timer); playing.value = false }
onMounted(() => { if (!matchMedia('(prefers-reduced-motion: reduce)').matches) play(); else t.value = 0.55 })
onBeforeUnmount(pause)
watch(selected, () => { t.value = 0 })
const current = computed(() => {
  let at = t.value * total.value
  for (const s of sp.value.stages) { if (at < s.durationMs) return s; at -= s.durationMs }
  return sp.value.stages.at(-1)
})
const tallest = computed(() => Math.max(...sp.value.stages.map(s => s.height)))
const blocks = computed(() => {
  // A small voxel sketch: trunk height and crown width follow the stage's height and canopy.
  const s = current.value, h = Math.max(1, s.height), scale = 150 / Math.max(6, tallest.value)
  const out = []
  if (s.stage === 'seed') return [{ x: -4, y: 0, w: 8, h: 6, c: '#9a7b4f' }]
  const trunk = Math.max(1, Math.round(h * .45))
  for (let i = 0; i < trunk; i++) out.push({ x: -scale * .3, y: i * scale, w: scale * .6, h: scale, c: s.stage === 'withered' ? '#8a7a5e' : '#6d4c33' })
  const crown = Math.max(1, h - trunk), r = Math.max(1, s.canopyRadius + 1)
  for (let j = 0; j < crown; j++) {
    const w = Math.max(1, r - Math.floor(j / 2)) * scale
    out.push({ x: -w / 2 - scale * .2, y: (trunk + j) * scale, w: w + scale * .4, h: scale, c: s.stage === 'withered' ? '#b0a07a' : s.stage === 'sprout' ? '#8fbf6a' : '#3f7148' })
  }
  if (s.stage === 'fruiting') out.push({ x: scale * .4, y: (trunk + crown * .5) * scale, w: scale * .5, h: scale * .5, c: '#c0392b' }, { x: -scale * .9, y: (trunk + crown * .3) * scale, w: scale * .5, h: scale * .5, c: '#c0392b' })
  return out
})
const count = s => facts.plants[s.slug] ?? 0
</script>

<template>
  <figure class="stage life">
    <div class="controls">
      <label>Species <select v-model="selected">
        <option v-for="s in species" :key="s.slug" :value="s.slug">{{ name(s) }} · {{ count(s).toLocaleString('en-US') }} at the opening</option>
      </select></label>
      <button type="button" @click="playing ? pause() : play()">{{ playing ? 'Pause' : 'Play' }}</button>
    </div>
    <div class="scene">
      <svg viewBox="-110 -8 220 176" class="plant" role="img" :aria-label="`A ${name(sp)} at the ${current.stage} stage`">
        <rect x="-110" y="-8" width="220" height="10" fill="#8d7256" />
        <g transform="scale(1 -1) translate(0 -2)">
          <rect v-for="(b, i) in blocks" :key="i" :x="b.x" :y="b.y" :width="b.w" :height="b.h" :fill="b.c" class="block" />
        </g>
      </svg>
      <div class="facts">
        <p class="stage-name" aria-live="polite">{{ current.stage }}</p>
        <dl>
          <div><dt>Stage lasts</dt><dd>{{ days(current.durationMs) }}</dd></div>
          <div><dt>Water per day</dt><dd>{{ (current.waterMlPerDay / 1000).toLocaleString('en-US') }} L</dd></div>
          <div><dt>Nutrients per day</dt><dd>{{ current.nutrientsPerDay }}</dd></div>
          <div><dt>Needs light from</dt><dd>{{ current.minLightPermille / 10 }}%</dd></div>
        </dl>
      </div>
    </div>
    <div class="timeline" role="group" aria-label="Life stages">
      <button v-for="s in sp.stages" :key="s.stage" type="button" :style="{ flexGrow: s.durationMs, background: stageColor[s.stage] }"
        :class="{ on: s === current }" :title="`${s.stage}: ${days(s.durationMs)}`"
        @click="pause(); t = (sp.stages.slice(0, sp.stages.indexOf(s)).reduce((n, x) => n + x.durationMs, 0) + s.durationMs / 2) / total">
        <span>{{ s.stage }}</span>
      </button>
      <i class="needle" :style="{ left: t * 100 + '%' }" />
    </div>
    <figcaption>{{ sp.reproductiveMode === 'perennial' ? 'Perennial' : 'Annual' }}. Releases {{ sp.seedsPerRelease }} seeds that land within
      {{ sp.dispersalRadius }} blocks and stay viable for {{ days(sp.viabilityMs) }}. Lives at most {{ days(sp.maxAgeMs) }}.
      Drowns after {{ sp.floodGraceMs / 60000 }} minutes in {{ sp.floodDepthMm }} mm of water. One day is {{ dayMs / 3600000 }} hours.</figcaption>
  </figure>
</template>

<style scoped>
.scene { display: grid; grid-template-columns: minmax(0, 1fr) minmax(12rem, 1fr); gap: 16px; align-items: end; margin: .8rem 0 }
.plant { width: 100%; max-height: 220px; background: linear-gradient(#e6eee9, #f4f2e8); border-radius: 4px }
.block { transition: all .5s ease }
.stage-name { font-family: 'Baskervville', Georgia, serif; font-size: 2rem; text-transform: capitalize; margin: 0 0 .4rem }
dl { display: grid; grid-template-columns: 1fr 1fr; gap: 8px 14px; margin: 0 }
dt { font-size: .78rem; color: #50604e } dd { margin: 0; font-weight: 650; font-variant-numeric: tabular-nums }
.timeline { position: relative; display: flex; gap: 2px; height: 34px; margin: .4rem 0 .6rem }
.timeline button { border: 0; border-radius: 3px; min-width: 0; padding: 0 4px; color: #fffbed; font-size: .72rem; cursor: pointer; overflow: hidden; opacity: .75 }
.timeline button.on { opacity: 1; outline: 2px solid #27382a; outline-offset: 1px }
.timeline span { white-space: nowrap }
.needle { position: absolute; top: -5px; bottom: -5px; width: 2px; background: #27382a; transition: left .08s linear }
figcaption { font-size: .88rem; color: #3e4f3c }
@media (max-width: 560px) { .scene { grid-template-columns: 1fr } }
@media (prefers-reduced-motion: reduce) { .block, .needle { transition: none } }
</style>
