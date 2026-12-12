<script setup lang="ts">
import { ref } from 'vue'
import control from '../images/irrigation-control.png'
import treatment from '../images/irrigation-treatment.png'

// Recorded in the private viewer at the same tick, support and camera position.
// The paired sites.csv rows give the readings for ent_channel.
const runs = [
  { name: 'Bank intact', image: control, condition: '46%', moisture: '0%', depth: '0 mm', uptake: '0 / 17 mL',
    description: 'A dry channel ends at the intact bank. Drought limits the selected carrot.' },
  { name: 'Channel open', image: treatment, condition: '68.7%', moisture: '47.6%', depth: '112 mm', uptake: '17 / 17 mL',
    description: 'Water reaches the highlighted carrot through the gap in the bank. The roots receive their full request.' }
]
const selected = ref(runs[1])
</script>

<template>
  <figure class="stage comparison">
    <div class="controls" role="group" aria-label="Irrigation run">
      <button v-for="run in runs" :key="run.name" type="button"
        :aria-pressed="selected.name === run.name" @click="selected = run">{{ run.name }}</button>
      <small>Tick 72,000</small>
    </div>
    <a :href="selected.image" target="_blank" rel="noopener" aria-label="Open the full-size capture in a new tab">
      <img :src="selected.image" :alt="selected.description" width="1200" height="750" />
    </a>
    <figcaption aria-live="polite" aria-atomic="true">
      <dl>
        <div><dt>Carrot condition</dt><dd>{{ selected.condition }}</dd></div>
        <div><dt>Soil moisture</dt><dd>{{ selected.moisture }}</dd></div>
        <div><dt>Water depth</dt><dd>{{ selected.depth }}</dd></div>
        <div><dt>Root uptake</dt><dd>{{ selected.uptake }}</dd></div>
      </dl>
      {{ selected.description }}
    </figcaption>
  </figure>
</template>

<style scoped>
.comparison { margin-inline: 0; }
.controls { align-items: center; }
.controls small { margin-left: auto; font-variant-numeric: tabular-nums; }
.comparison button[aria-pressed="true"] { background: #31563d; color: #fffbed; }
img { width: 100%; height: auto; margin: 1rem 0; }
figcaption { font-size: .94rem; line-height: 1.5; }
dl { display: grid; grid-template-columns: repeat(auto-fit,minmax(7.25rem,1fr)); gap: .75rem; margin: 0 0 1rem; }
dt { color: #475943; font-size: .82rem; }
dd { margin: 0; font-size: 1.2rem; font-weight: 600; font-variant-numeric: tabular-nums; }
</style>
