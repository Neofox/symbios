<script setup>
// The processes around the Go world and the paths data takes between them.
import { computed, onMounted, ref } from 'vue'

const nodes = {
  script: { x: 20, y: 30, w: 130, label: 'Command file', sub: 'scripted actions' },
  mind: { x: 20, y: 200, w: 130, label: 'Creature’s mind', sub: 'a program of its own' },
  runtime: { x: 245, y: 100, w: 150, h: 110, label: 'Go runtime', sub: 'kernel · systems · API' },
  store: { x: 245, y: 290, w: 150, label: 'Store', sub: 'PostgreSQL or file' },
  observer: { x: 490, y: 40, w: 130, label: '3D observer', sub: 'browser' },
  lab: { x: 490, y: 220, w: 130, label: 'World Lab', sub: 'private viewer and CLI' }
}
const edges = {
  command: ['script', 'runtime', 'Commands'],
  propose: ['mind', 'runtime', 'Request to act'],
  observe: ['runtime', 'mind', 'What it sees'],
  commit: ['runtime', 'store', 'Events and checkpoints', -8, 4, 'end'],
  restore: ['store', 'runtime', 'Restore and replay', 8, 4, 'start'],
  stream: ['runtime', 'observer', 'Stream and blocks', 0, -4],
  lab: ['runtime', 'lab', 'Same kernel, own world', 14, 22, 'start']
}
const routes = {
  'A scripted day': [['command', 'The runtime reads the next scripted action for the creature.'],
    ['commit', 'Go validates it, advances the world on fixed ticks and commits events, command records and due checkpoints together.'],
    ['stream', 'Observers receive a hello, a snapshot, then events. The viewer checks its block download against the snapshot and interpolates poses.']],
  'A restart': [['restore', 'Go loads the latest checkpoint, replays the logged tail and compares the regenerated events before it starts a new epoch.'],
    ['stream', 'A reconnecting observer resumes from its cursor or downloads a fresh snapshot. It never rolls back to an older view.']],
  'An experiment': [['lab', 'World Lab runs the same scheduled systems in an isolated world on loopback. It never touches the live store.']],
  'A mind of its own': [['observe', 'Go shows the creature’s mind only what the creature can perceive.'],
    ['propose', 'The mind asks to act, by its own rules, by what it has learned or on a hunch. Go checks every request. Without a mind the creature dozes.']]
}
const route = ref('A scripted day'), step = ref(0)
const active = computed(() => routes[route.value][step.value][0])
const lit = computed(() => new Set(routes[route.value].map(([e]) => e)))
const choose = r => { route.value = r; step.value = 0 }
const h = n => n.h ?? 56
const mid = n => [n.x + n.w / 2, n.y + h(n) / 2]
function edgePath([a, b, , dx = 0, dy = 0, anchor = 'middle']) {
  // Straight connectors between box edges, offset so paired edges do not overlap.
  const A = nodes[a], B = nodes[b]
  let [x1, y1] = mid(A), [x2, y2] = mid(B)
  const pair = (a === 'store' || b === 'store') ? 22 : (a === 'mind' || b === 'mind') ? 14 : 0
  const back = a === 'store' || a === 'runtime' && b === 'mind'
  if (Math.abs(x1 - x2) > Math.abs(y1 - y2)) {
    x1 += Math.sign(x2 - x1) * A.w / 2; x2 -= Math.sign(x2 - x1) * B.w / 2
    y1 += back ? pair : -pair; y2 += back ? pair : -pair
  } else {
    y1 += Math.sign(y2 - y1) * h(A) / 2; y2 -= Math.sign(y2 - y1) * h(B) / 2
    x1 += back ? pair : -pair; x2 += back ? pair : -pair
  }
  return { d: `M${x1} ${y1} L${x2} ${y2}`, lx: (x1 + x2) / 2 + dx, ly: (y1 + y2) / 2 + dy, anchor }
}
const motion = ref(false)
onMounted(() => { motion.value = !matchMedia('(prefers-reduced-motion: reduce)').matches })
</script>

<template>
  <figure class="stage system">
    <div class="controls" role="group" aria-label="Choose a path">
      <button v-for="r in Object.keys(routes)" :key="r" type="button" :aria-pressed="route === r" @click="choose(r)">{{ r }}</button>
    </div>
    <svg viewBox="0 0 640 360" role="img" aria-label="The Go runtime at the centre, with the command file, the creature’s mind, store, 3D observer and World Lab around it.">
      <defs>
        <marker id="af-arrow" viewBox="0 0 10 10" refX="8" refY="5" markerWidth="7" markerHeight="7" orient="auto"><path d="M0 0L10 5L0 10z" fill="context-stroke" /></marker>
      </defs>
      <g v-for="(e, k) in edges" :key="k" class="edge" :class="{ lit: lit.has(k), active: active === k, moving: motion && active === k, planned: k === 'propose' || k === 'observe' }">
        <path :d="edgePath(e).d" marker-end="url(#af-arrow)" />
        <text :x="edgePath(e).lx" :y="edgePath(e).ly - 7" :text-anchor="edgePath(e).anchor">{{ e[2] }}</text>
      </g>
      <g v-for="(n, k) in nodes" :key="k" class="node" :class="{ core: k === 'runtime' }">
        <rect :x="n.x" :y="n.y" :width="n.w" :height="h(n)" rx="8" />
        <text :x="n.x + n.w / 2" :y="n.y + h(n) / 2 - 3" text-anchor="middle" class="label">{{ n.label }}</text>
        <text :x="n.x + n.w / 2" :y="n.y + h(n) / 2 + 14" text-anchor="middle" class="sub">{{ n.sub }}</text>
      </g>
    </svg>
    <ol class="steps">
      <li v-for="([e, text], i) in routes[route]" :key="route + i" :class="{ on: step === i }">
        <button type="button" @click="step = i"><strong>{{ edges[e][2] }}.</strong> {{ text }}</button>
      </li>
    </ol>
  </figure>
</template>

<style scoped>
.system [aria-pressed=true] { background: #31563d; color: #fffbed }
svg { width: 100%; height: auto; display: block; margin: 12px 0 }
.node rect { fill: #fbfaf4; stroke: #8a9784; stroke-width: 1.5 }
.node.core rect { fill: #31563d; stroke: #31563d }
.label { font-size: 13px; font-weight: 700; fill: #27382a } .sub { font-size: 10.5px; fill: #50604e }
.core .label, .core .sub { fill: #fffbed }
.edge path { fill: none; stroke: #c5cbb8; stroke-width: 2 }
.edge text { font-size: 10.5px; fill: #8a9784 }
.edge.planned path { stroke-dasharray: 3 4 }
.edge.lit path { stroke: #6f8a6c } .edge.lit text { fill: #50604e }
.edge.active path { stroke: #a6542b; stroke-width: 3 } .edge.active text { fill: #a6542b; font-weight: 700 }
.edge.moving path { stroke-dasharray: 8 6; animation: flow .8s linear infinite }
@keyframes flow { to { stroke-dashoffset: -14 } }
.steps { list-style: none; padding: 0; margin: 0; display: grid; gap: 4px }
.steps li { margin: 0 }
.steps button { background: none; border: 0; text-align: left; padding: 4px 6px; font: inherit; color: #50604e; cursor: pointer; border-left: 3px solid transparent }
.steps .on button { color: #27382a; border-left-color: #a6542b; background: #f4f3ea }
</style>
