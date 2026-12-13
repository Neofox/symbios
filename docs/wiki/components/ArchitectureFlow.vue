<script setup>
import { computed, onBeforeUnmount, ref } from 'vue'

const routes = {
  'Scripted world': [
    ['Command file','The runtime reads the next scripted action for this creature.'],
    ['Go world','Go checks the target, reach and inventory, then advances the action on fixed ticks.'],
    ['Event stream','After the tick commits, observers receive durable events and transient updates such as poses.'],
    ['3D observer','The browser checks the handshake and snapshot, then applies complete batches and interpolates poses.']
  ],
  'Rain to roots': [
    ['Weather and rain','Every five ticks the elapsed rain enters the field budget at the rate for that interval. Fractions carry forward.'],
    ['Soil','Every 3,000 ticks roots compete for water and nutrients using the soil and canopy at the start of the step.'],
    ['Liquids','Water settles and flows. Changes to standing water affect plants at their next sample.'],
    ['Vegetation','Each plant uses its share of water and nutrients. Light, available space and local conditions shape growth and germination.']
  ],
  'Planned cognition': [
    ['Perception','Go limits the observation to what the creature can perceive. The observation projection already exists.'],
    ['Mind worker','The standalone worker can propose a plan using rules or a budgeted model request.'],
    ['Go world','The planned scheduler would submit the proposal for validation. Go retains authority over every outcome.'],
    ['Memory & journal','The design calls for accepted changes to become durable memories, goals and journal entries.']
  ]
}
const route = ref('Scripted world'), index = ref(0), playing = ref(false)
const steps = computed(() => routes[route.value])
let timer
function stop() { clearInterval(timer); playing.value = false }
function go(n) { stop(); index.value = n }
function choose(value) { route.value = value; go(0) }
function play() {
  if (playing.value) return stop()
  if (index.value === steps.value.length - 1) index.value = 0
  playing.value = true
  timer = setInterval(() => {
    index.value++
    if (index.value === steps.value.length - 1) stop()
  }, 1900)
}
onBeforeUnmount(stop)
</script>
<template>
<div class="stage">
  <div class="controls"><button v-for="key in Object.keys(routes)" :key="key" :aria-pressed="route === key" @click="choose(key)">{{ key }}</button></div>
  <ol class="flow">
    <li v-for="([title],i) in steps" :key="route+i" :class="{ active:index === i, passed:index > i }">
      <button :aria-current="index === i ? 'step' : undefined" @click="go(i)"><span class="dot"></span>{{ title }}</button>
    </li>
  </ol>
  <p class="caption" aria-live="polite"><strong>{{ steps[index][0] }}.</strong> {{ steps[index][1] }}</p>
  <div class="controls"><button @click="play()">{{ playing ? 'Pause flow' : 'Play flow' }}</button><button :disabled="index===0" @click="go(index-1)">Previous step</button><button :disabled="index===steps.length-1" @click="go(index+1)">Next step</button></div>
</div>
</template>
<style scoped>
.stage [aria-pressed=true] {background:#31563d;color:#fffbed}
.flow {display:grid;grid-template-columns:repeat(4,1fr);list-style:none;padding:0;margin:32px 0}
.flow li {position:relative;margin:0;padding:0}
.flow li:not(:last-child)::before {content:'';position:absolute;top:14px;left:50%;width:100%;border-top:2px solid #9aa994}
.flow li.passed::before {border-color:#367450}
.flow button {position:relative;width:100%;background:transparent;border:none;display:grid;justify-items:center;gap:10px;padding:5px;font-weight:600;font-size:.9rem;line-height:1.25}
.dot {width:19px;height:19px;border-radius:50%;background:#f7f7ed;border:2px solid #8a9984}
.active .dot {background:#a6542b;border-color:#a6542b;animation:arrive .4s ease-out}.passed .dot {background:#4d7551}
.caption {min-height:4.3em}
@keyframes arrive {from {transform:scale(.6)} to {transform:scale(1)}}
@media(max-width:550px){.flow{grid-template-columns:1fr;gap:6px;margin:18px 0}.flow button{display:flex;justify-content:start;gap:12px}.flow li:not(:last-child)::before{top:17px;left:14px;width:0;height:100%;border-top:0;border-left:2px solid #9aa994}.caption{min-height:6.5em}}
</style>
