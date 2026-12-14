<script setup>
// How a nutrient unit moves between soil, plants, seeds and litter.
import { onMounted, ref } from 'vue'

const R = 118, C = [320, 160]
const nodes = [
  ['Soil', 'Each bed holds a nutrient stock. Roots in the same zone compete for it.'],
  ['Roots', 'Every soil step a plant asks for its daily rate and takes its share, if its reserve has room.'],
  ['Reserve', 'Free nutrients buffer a shortage. The same reading decides stress, growth and the next stage.'],
  ['Biomass and crop', 'Growth and products cost mass and nutrients. A creature can harvest the crop.'],
  ['Seeds', 'Each seed carries nutrients with it. It may land on a free bed, a flooded one, or beyond the map.'],
  ['Litter', 'Maintenance and death leave litter on the bed. Litter decays back into that soil.']
].map(([name, text], i) => {
  const a = -Math.PI / 2 + i * Math.PI * 2 / 6
  return { name, text, x: C[0] + R * 1.55 * Math.cos(a), y: C[1] + R * Math.sin(a) }
})
const ring = `M ${C[0]} ${C[1] - R} A ${R * 1.55} ${R} 0 1 1 ${C[0] - 0.1} ${C[1] - R} Z`
const pick = ref(0), motion = ref(false)
onMounted(() => { motion.value = !matchMedia('(prefers-reduced-motion: reduce)').matches })
</script>

<template>
  <figure class="stage nutrients">
    <svg viewBox="0 0 640 320" role="img" aria-label="Nutrient cycle: soil, roots, plant reserve, biomass and crop, seeds, litter, and back to soil. Seeds can also leave the map.">
      <defs>
        <marker id="nc-arrow" viewBox="0 0 10 10" refX="5" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse"><path d="M0 0L10 5L0 10z" fill="#8a9784" /></marker>
      </defs>
      <path id="nc-ring" :d="ring" fill="none" stroke="#cfd4c2" stroke-width="10" />
      <path :d="ring" fill="none" stroke="#8a9784" stroke-width="1.5" stroke-dasharray="2 8" />
      <g v-if="motion">
        <circle v-for="k in 6" :key="k" r="6" fill="#b8662a" stroke="#fbfaf4" stroke-width="2">
          <animateMotion :dur="'18s'" :begin="-(k * 3) + 's'" repeatCount="indefinite"><mpath href="#nc-ring" /></animateMotion>
        </circle>
      </g>
      <!-- seeds that leave -->
      <path :d="`M${nodes[4].x - 60} ${nodes[4].y + 10} q-60 20 -110 6`" stroke="#8a9784" stroke-width="2" fill="none" marker-end="url(#nc-arrow)" stroke-dasharray="5 5" />
      <text :x="nodes[4].x - 190" :y="nodes[4].y + 38" class="leak">Off the map or downhill</text>
      <path :d="`M${nodes[3].x + 66} ${nodes[3].y + 8} q50 10 92 0`" stroke="#8a9784" stroke-width="2" fill="none" marker-end="url(#nc-arrow)" stroke-dasharray="5 5" />
      <text :x="nodes[3].x + 76" :y="nodes[3].y + 32" class="leak">Harvested</text>
      <g v-for="(n, i) in nodes" :key="n.name" class="node" :class="{ on: pick === i }" tabindex="0" role="button" :aria-label="n.name + '. ' + n.text"
        @click="pick = i" @keydown.enter.space.prevent="pick = i" @mouseenter="pick = i" @focus="pick = i">
        <rect :x="n.x - 66" :y="n.y - 19" width="132" height="38" rx="19" />
        <text :x="n.x" :y="n.y + 5" text-anchor="middle">{{ n.name }}</text>
      </g>
    </svg>
    <p class="caption" aria-live="polite"><strong>{{ nodes[pick].name }}.</strong> {{ nodes[pick].text }}</p>
    <small>The cycle turns once per soil step. Water does not carry nutrients, so only seeds move them between beds.</small>
  </figure>
</template>

<style scoped>
svg { width: 100%; height: auto; display: block }
.node { cursor: pointer; outline: none }
.node rect { fill: #fbfaf4; stroke: #8a9784; stroke-width: 1.5; transition: fill .2s }
.node text { font-size: 13px; font-weight: 650; fill: #27382a; pointer-events: none }
.node.on rect, .node:focus-visible rect { fill: #31563d; stroke: #31563d }
.node.on text, .node:focus-visible text { fill: #fffbed }
.leak { font-size: 11px; fill: #50604e }
.caption { min-height: 3em; margin: .4rem 0 }
small { color: #50604e }
</style>
