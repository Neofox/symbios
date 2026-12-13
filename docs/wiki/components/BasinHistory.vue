<script setup>
import { computed, ref } from 'vue'
import current from '../../superpowers/evidence/2026-12-13-w41/annual.csv?raw'
import original from '../../superpowers/evidence/2026-12-13-resilience/annual.csv?raw'

function basinSeries(annual) {
  // The archived series has a case name followed by integer columns.
  const [header, ...lines] = annual.trim().split(/\r?\n/)
  const fields = header.split(',')
  const histories = new Map()
  for (const line of lines) {
    const cells = line.split(',')
    if (cells[0] !== 'forest-basins') continue
    const count = name => Number(cells[fields.indexOf(name)])
    const seed = count('seed')
    if (!histories.has(seed)) histories.set(seed, [])
    histories.get(seed)[count('year')] = {
      trees: count('birchAlive') + count('pineAlive'),
      seeds: count('birchSeeds') + count('pineSeeds'),
      shrubs: count('shrubAlive'),
      shrubSeeds: count('shrubSeeds')
    }
  }
  return Array.from(histories, ([seed, history]) => ({ seed, history }))
}

// A shared scale keeps the two trajectories comparable at every year.
const series = { 'W4.1': basinSeries(current), W4: basinSeries(original) }
const peak = Math.max(...Object.values(series).flatMap(runs =>
  runs.flatMap(({ history }) => history.map(point => point.trees))))
const version = ref('W4.1')
const year = ref(5)
const rows = computed(() => series[version.value].map(({ seed, history }) =>
  ({ seed, history, now: history[year.value] })))
</script>

<template>
  <figure id="basin-history" class="stage">
    <figcaption>Each pair shows <strong>living plants / viable seeds</strong>. Trees include birch and pine.</figcaption>
    <div class="models" role="group" aria-label="Nutrient model">
      <label v-for="name in Object.keys(series)" :key="name">
        <input v-model="version" type="radio" name="nutrient-model" :value="name" />
        {{ name }}
      </label>
    </div>
    <label>
      <span>Year {{ year }} of 20</span>
      <input v-model.number="year" type="range" min="0" max="20" aria-label="Simulated year" />
    </label>
    <table>
      <thead>
        <tr><th scope="col">Run seed</th><th scope="col" class="trend">Trees · years 0–20</th>
          <th scope="col">Trees</th><th scope="col">Shrubs</th></tr>
      </thead>
      <tbody>
        <tr v-for="row in rows" :key="row.seed">
          <th scope="row">{{ row.seed }}</th>
          <td class="trend">
            <div class="series" aria-hidden="true">
              <span v-for="(point, i) in row.history" :key="i" :class="{ selected: i === year }">
                <i v-if="point.trees" :style="{ height: point.trees / peak * 100 + '%' }" />
                <i v-else-if="point.seeds" class="dormant" />
              </span>
            </div>
          </td>
          <td>{{ row.now.trees }} / {{ row.now.seeds }}</td>
          <td>{{ row.now.shrubs }} / {{ row.now.shrubSeeds }}</td>
        </tr>
      </tbody>
    </table>
    <small class="trend">Bar height shows living trees on a shared scale. A dot means only seeds remain. The outline marks the selected year.</small>
  </figure>
</template>

<style scoped>
#basin-history { font-variant-numeric: tabular-nums; container-type: inline-size }
#basin-history label { display: flex; gap: 1rem; align-items: center }
.models { display: flex; gap: 1.5rem }
#basin-history .models label { gap: .4rem; cursor: pointer; min-height: 36px; font-weight: 600 }
input[type="radio"] { accent-color: var(--vp-c-brand-1) }
input[type="range"] { flex: 1; min-width: 0; height: 32px; accent-color: var(--vp-c-brand-1) }
figcaption { font-size: .9rem; margin-bottom: .5rem }
#basin-history table { display: table; width: 100%; margin: .75rem 0 }
#basin-history :is(th, td) { border: 0; padding: .5rem .25rem; white-space: nowrap; background: transparent }
#basin-history tr { border-color: #c8cfbb }
tr > :nth-last-child(-n+2) { text-align: right }
.series { display: flex; gap: 2px; height: 34px; align-items: end; border-bottom: 1px solid #a5ad98 }
.series span { display: flex; flex: 1; align-items: end; height: 100% }
.selected { outline: 2px solid #985523; outline-offset: 1px }
i { width: 100%; background: #38654c }
.dormant { height: 5px; width: 5px; margin: 0 auto; border-radius: 50%; background: #985523 }
@container (max-width: 415px) {
  .trend { display: none }
  #basin-history :is(th, td) { font-size: .82rem }
}
</style>
