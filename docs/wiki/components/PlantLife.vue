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
// A voxel sketch, not the model: size follows the stage, crown width the species' widest canopy.
const growth = { seed: 0, sprout: .18, young: .5, mature: 1, fruiting: 1, withered: .85 }
const blocks = computed(() => {
  const s = current.value, f = growth[s.stage] ?? 1
  const tall = sp.value.stages[0].height >= 6, unit = tall ? 7 : 12
  const h = Math.max(1, Math.round((tall ? 20 : 6) * f)), r = Math.max(...sp.value.stages.map(x => x.canopyRadius)) + 1
  if (s.stage === 'seed') return [{ x: -5, y: 0, w: 10, h: 7, c: '#9a7b4f' }]
  const dry = s.stage === 'withered', out = []
  const trunk = tall ? Math.max(1, Math.round(h * .4)) : 0
  for (let i = 0; i < trunk; i++) out.push({ x: -unit * .6, y: i * unit, w: unit * 1.2, h: unit, c: dry ? '#8a7a5e' : '#6d4c33' })
  const crown = h - trunk, width = Math.max(1, Math.round(r * f * (tall ? 1.6 : 1.2)))
  for (let j = 0; j < crown; j++) {
    const w = Math.max(1, width - Math.floor(Math.max(0, j - crown / 2) / 1.5)) * unit * 2
    out.push({ x: -w / 2, y: (trunk + j) * unit, w, h: unit, c: dry ? '#b0a07a' : s.stage === 'sprout' ? '#8fbf6a' : j % 2 ? '#4b7d52' : '#3f7148' })
  }
  if (s.stage === 'fruiting') for (const [dx, dy] of [[.3, .4], [-.35, .6], [.1, .8]]) out.push({ x: dx * width * unit * 2, y: (trunk + crown * dy) * unit, w: unit * .9, h: unit * .9, c: '#c0392b' })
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
      <svg viewBox="-110 0 220 172" class="plant" role="img" :aria-label="`A ${name(sp)} at the ${current.stage} stage`">
        <rect x="-110" y="160" width="220" height="12" fill="#8d7256" />
        <rect v-for="(b, i) in blocks" :key="i" :x="b.x" :y="160 - b.y - b.h" :width="b.w" :height="b.h" :fill="b.c" class="block" />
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
