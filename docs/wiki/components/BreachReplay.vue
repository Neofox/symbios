<script setup>
import { computed, onBeforeUnmount, ref } from 'vue'
import stream from '../../../contracts/v1/fixtures/streams/breach-the-lake.jsonl?raw'

const events = stream.trim().split('\n').map(line => JSON.parse(line)).filter(m => m.type === 'event').map(m => m.event)
const dig = events.find(e => e.payload.cause === 'dig').payload.changes[0]
const target = dig.b
let material = dig.from, lakeLevel, floorWet = false
const frames = events.map(event => {
  const p = event.payload
  let caption
  if (p.type === 'action_status_changed') caption = 'Dig command ' + p.status + '.'
  if (p.type === 'inventory_changed') caption = 'The creature receives ' + p.delta + ' × ' + p.itemType + '.'
  if (p.type === 'blocks_changed') {
    const old = material
    for (const change of p.changes) {
      const sameColumn = change.b.x === target.x && change.b.z === target.z
      if (sameColumn && change.b.y === target.y) material = change.to
      if (sameColumn && change.b.y === target.y - 1) floorWet = change.wet
    }
    const lake = p.water?.bodies.find(b => b.id === 'wb_lake')
    if (lake) lakeLevel = lake.levelMm
    caption = p.cause === 'dig' ? 'The dig opens one cell in the lake bed.' :
      old !== material ? 'Water enters the opening and wets the block below.' : 'The lake reports a new water level.'
  }
  return { event, material, floorWet, lakeLevel, caption: caption ?? p.type }
})
const index = ref(0), playing = ref(false), frame = computed(() => frames[index.value])
let timer
function stop() { clearInterval(timer); playing.value = false }
function go(n) { stop(); index.value = n }
function play() {
  if (playing.value) return stop()
  if (index.value === frames.length-1) index.value = 0
  playing.value = true
  timer = setInterval(() => {
    index.value++
    if (index.value === frames.length - 1) stop()
  }, 1100)
}
onBeforeUnmount(stop)
</script>
<template>
<div class="stage">
  <figure>
    <svg viewBox="0 0 540 205" role="img" :aria-label="'Illustrated lake cross-section. The edited cell contains '+frame.material">
      <rect width="540" height="205" fill="#e1e8d8"/>
      <path d="M0 60H225V106H315V118H540V205H0Z" fill="#b79a70"/>
      <path d="M0 120H225V160H315V157H540V205H0Z" fill="#8d7256"/>
      <path d="M0 32H225V105H0Z" fill="#709c9a"/>
      <path d="M0 30H225" stroke="#c6e2d2" stroke-width="4"/>
      <rect x="225" y="62" width="68" height="43" :fill="frame.material==='air'?'#e1e8d8':frame.material==='water'?'#709c9a':'#a38762'"/>
      <rect x="225" y="105" width="68" height="19" :fill="frame.floorWet?'#705f4e':'#a38762'"/>
      <g v-if="frame.material==='water'" class="fall">
        <path d="M289 65h10v73h-10z" fill="#83b1ab"/><path d="M293 77v46" stroke="#d5eee3" stroke-width="2" stroke-dasharray="5 5"/>
      </g>
      <rect x="225" y="62" width="68" height="43" fill="none" stroke="#394c3b" stroke-dasharray="4 3"/>
      <g fill="#243c34" font-family="sans-serif" font-size="12">
        <text x="14" y="20">Lake</text><text x="316" y="36">Edited cell</text>
        <path d="M309 38l-46 21" stroke="#435947" fill="none"/>
      </g>
    </svg>
    <figcaption>Cross-section at block ({{ target.x }}, {{ target.y }}, {{ target.z }}) · schematic</figcaption>
  </figure>
  <p class="readout">Event {{ frame.event.seq }} · Tick {{ frame.event.tick }}<br/>Cell <strong>{{ frame.material }}</strong> · Lake level <strong>{{ frame.lakeLevel != null ? frame.lakeLevel.toLocaleString('en-US') + ' mm' : 'awaiting first level report' }}</strong></p>
  <p aria-live="polite">{{ frame.caption }}</p>
  <label>Event {{ index + 1 }} of {{ frames.length }}
    <input type="range" :value="index" min="0" :max="frames.length-1" @input="go(Number($event.target.value))"/>
  </label>
  <div class="controls"><button @click="play()">{{ playing ? 'Pause replay' : 'Play replay' }}</button><button :disabled="index===0" @click="go(index-1)">Previous event</button><button :disabled="index===frames.length-1" @click="go(index+1)">Next event</button></div>
</div>
</template>
<style scoped>
svg {width:100%;height:auto;display:block}figcaption {font-size:.8rem;color:#50604e;margin:.4rem 0}
.readout {font-variant-numeric:tabular-nums}.stage input {display:block;accent-color:#436a4a;width:100%;margin:.6rem 0 1rem}
.fall {transform-origin:295px 65px;animation:spill .45s ease-out}
@keyframes spill {from {transform:scaleY(.1)}to {transform:scaleY(1)}}
</style>
