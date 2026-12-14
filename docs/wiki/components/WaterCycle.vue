<script setup>
// Where a raindrop goes on the island. Thresholds come from the installed manifest.
import { onBeforeUnmount, onMounted, ref } from 'vue'
import island from '../../../worlds/island/manifest.json'

const water = island.blocks.materials.find(m => m.liquid)?.liquid
const flood = Math.min(...island.vegetation.species.map(s => s.floodDepthMm))
const ticksEvery = n => n * island.clock.stepMillis / 1000 + ' s'
const steps = [
  ['Rain', `Each weather region decides how hard it rains. Every ${ticksEvery(water.stepTicks)} the rain that fell enters the ground budget.`],
  ['Soak', 'Soil takes what its root zone can hold. Each material has its own capacity and infiltration rate.'],
  ['Run off', 'Water the soil cannot take becomes a thin surface film, then runs downhill toward the lowest reachable surface.'],
  ['Pool', `Water gathers in hollows. A pool needs ${water.minDepthMm} mm of depth to show. Plants count as flooded from ${flood} mm.`],
  ['Spill', `A pool pours over its lowest lip only once its surface stands ${water.spillHeadMm} mm above it. Below that, the water stays.`],
  ['Drain and drink', 'Soil drains into shallow groundwater when the table is low. Roots drink, and sun and wind evaporate the rest.']
]
const stage = ref(steps.length - 1), playing = ref(false)
let timer
const play = () => { clearInterval(timer); playing.value = true; stage.value = 0; timer = setInterval(() => { stage.value = (stage.value + 1) % steps.length }, 2600) }
const pause = () => { clearInterval(timer); playing.value = false }
const go = i => { pause(); stage.value = i }
onMounted(() => { if (!matchMedia('(prefers-reduced-motion: reduce)').matches) play() })
onBeforeUnmount(pause)
const on = k => stage.value >= k
</script>

<template>
  <figure class="stage cycle" :class="{ moving: playing }">
    <svg viewBox="0 0 640 300" role="img" aria-label="Cross-section of the island: rain soaks in, runs off into a pool, spills over a lip to the sea, and drains to groundwater.">
      <defs>
        <clipPath id="hollow"><path d="M300 170 Q345 214 392 170 Z" /></clipPath>
        <linearGradient id="sky" x1="0" x2="0" y1="0" y2="1"><stop offset="0" stop-color="#dfe9ec" /><stop offset="1" stop-color="#f3f1e6" /></linearGradient>
      </defs>
      <rect width="640" height="300" fill="url(#sky)" />
      <!-- sea -->
      <rect x="520" y="214" width="120" height="86" fill="#5b8fb4" />
      <!-- ground: hill, hollow, lip, slope to the sea -->
      <path d="M0 96 C80 92 150 120 220 150 L300 170 Q345 214 392 170 L420 166 L440 168 C470 186 500 210 528 216 L528 300 L0 300 Z" fill="#8d7256" />
      <path d="M0 96 C80 92 150 120 220 150 L300 170 Q345 214 392 170 L420 166 L440 168 C470 186 500 210 528 216" fill="none" stroke="#6b8f4e" stroke-width="7" />
      <!-- groundwater -->
      <rect x="0" :y="on(5) ? 252 : 268" width="528" height="60" fill="#4f7ea3" opacity=".45" class="ease" />
      <text x="12" y="288" class="label light">Groundwater</text>
      <!-- tree -->
      <g transform="translate(120 70)">
        <rect x="-3" y="20" width="6" height="34" fill="#6d4c33" />
        <circle cx="0" cy="12" r="20" fill="#3f7148" /><circle cx="-12" cy="22" r="12" fill="#4b7d52" /><circle cx="13" cy="21" r="12" fill="#4b7d52" />
        <path d="M0 54 l-14 26 M0 54 l2 32 M0 54 l16 24" stroke="#5a3d28" stroke-width="2" fill="none" />
        <path v-if="on(5)" d="M2 86 l0 -28" class="flow up" stroke="#2f6fb5" />
      </g>
      <!-- cloud and rain -->
      <g transform="translate(150 24)">
        <ellipse cx="0" cy="12" rx="54" ry="16" fill="#c9d2d6" /><ellipse cx="-24" cy="4" rx="26" ry="16" fill="#d5dcdf" /><ellipse cx="22" cy="2" rx="30" ry="20" fill="#dbe1e3" />
        <g class="rain" :class="{ hide: !on(0) }">
          <line v-for="i in 9" :key="i" :x1="-46 + i * 10" y1="30" :x2="-50 + i * 10" y2="42" :style="{ animationDelay: (i % 4) * 0.18 + 's' }" />
        </g>
      </g>
      <!-- soaking arrows -->
      <g :class="{ hide: !on(1) }" class="ease">
        <path v-for="x in [60, 150, 240]" :key="x" :d="`M${x} ${x < 100 ? 112 : x < 200 ? 135 : 168} v30`" class="flow down" stroke="#2f6fb5" />
      </g>
      <!-- film and runoff -->
      <path d="M150 128 C190 142 230 152 300 172" class="flow run" :class="{ hide: !on(2) }" stroke="#2f6fb5" />
      <!-- pool -->
      <g clip-path="url(#hollow)">
        <rect x="296" y="170" width="100" height="50" fill="#4f8fc0" class="pool" :class="{ full: on(4), filling: on(3) && !on(4) }" />
      </g>
      <line x1="392" y1="170" x2="420" y2="170" stroke="#27382a" stroke-dasharray="3 3" :class="{ hide: !on(3) }" />
      <text x="396" y="160" class="label" :class="{ hide: !on(3) }">Lip</text>
      <!-- spill to the sea -->
      <path d="M392 170 L440 168 C470 186 500 208 526 214" class="flow run" :class="{ hide: !on(4) }" stroke="#2f6fb5" />
      <!-- evaporation -->
      <g :class="{ hide: !on(5) }" class="ease">
        <path v-for="x in [330, 352]" :key="x" :d="`M${x} 160 c-6 -10 6 -16 0 -28`" class="flow up" stroke="#8aa9bf" />
      </g>
      <path d="M346 196 v44" class="flow down" :class="{ hide: !on(5) }" stroke="#2f6fb5" />
      <text x="560" y="240" class="label light">Sea</text>
      <text x="304" y="232" class="label light" :class="{ hide: !on(3) }">Pool</text>
    </svg>
    <ol class="steps">
      <li v-for="([title, text], i) in steps" :key="title" :class="{ active: stage === i, done: stage > i }">
        <button type="button" :aria-current="stage === i ? 'step' : undefined" @click="go(i)"><strong>{{ i + 1 }}. {{ title }}</strong></button>
        <span v-if="stage === i" class="text">{{ text }}</span>
      </li>
    </ol>
    <div class="controls"><button type="button" @click="playing ? pause() : play()">{{ playing ? 'Pause' : 'Play the cycle' }}</button>
      <small>Schematic, not to scale. Numbers come from the installed manifest.</small></div>
  </figure>
</template>

<style scoped>
svg { width: 100%; height: auto; display: block; border-radius: 4px }
.label { font-size: 12px; font-weight: 650; fill: #27382a } .light { fill: #f6f4ea }
.hide { opacity: 0 } .ease, .flow, .label, line { transition: opacity .6s }
.flow { fill: none; stroke-width: 3; stroke-linecap: round; stroke-dasharray: 6 7 }
.moving .flow { animation: dash 1.1s linear infinite }
.moving .flow.up { animation-direction: reverse }
@keyframes dash { to { stroke-dashoffset: -26 } }
.rain line { stroke: #4f7ea3; stroke-width: 2; stroke-linecap: round; transition: opacity .6s }
.moving .rain line { animation: fall .7s linear infinite }
@keyframes fall { from { transform: translateY(-6px); opacity: 0 } 40% { opacity: 1 } to { transform: translateY(14px); opacity: 0 } }
.pool { transform-box: fill-box; transform-origin: bottom; transform: scaleY(0); transition: transform 2.2s ease-in-out }
.pool.filling { transform: scaleY(.55) } .pool.full { transform: scaleY(1) }
.steps { list-style: none; padding: 0; margin: .8rem 0; display: grid; gap: 4px }
.steps li { margin: 0; display: grid; grid-template-columns: 11rem 1fr; gap: 10px; align-items: baseline }
.steps button { background: none; border: 0; padding: 2px 0; text-align: left; color: #50604e; cursor: pointer; font: inherit }
.steps .active button { color: #a6542b } .steps .done button { color: #27382a }
.text { font-size: .92rem }
.controls small { color: #50604e }
@media (max-width: 560px) { .steps li { grid-template-columns: 1fr } }
@media (prefers-reduced-motion: reduce) { .pool { transition: none } }
</style>
