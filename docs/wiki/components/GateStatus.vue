<script setup>
// The W4 ecological gate in the five original test basins, as last measured.
// Counts from the 13 December 2026 transport and drainage review.
const checks = [
  { name: 'Diversity', test: 'At least two species each hold 5% of live biomass for 30 days in year three.', pass: 5 },
  { name: 'Establishment', test: 'At least two species have three established offspring on days 120 and 180, with overlapping generations.', pass: 4 },
  { name: 'Succession', test: 'In a cleared 64-face gap: a pioneer by day 30, a tree by day 90, a pioneer majority then a tree majority, and tree cover by day 150.', pass: 1 }
]
const runs = 5
</script>

<template>
  <figure class="stage gate">
    <figcaption><strong>W4 gate in the five test basins.</strong> Each dot is one weather seed. A filled dot passed. All three checks must pass in a basin.</figcaption>
    <ul>
      <li v-for="c in checks" :key="c.name">
        <span class="name">{{ c.name }}</span>
        <span class="dots" role="img" :aria-label="`${c.pass} of ${runs} basins passed`">
          <i v-for="k in runs" :key="k" :class="{ pass: k <= c.pass }" />
        </span>
        <span class="count">{{ c.pass }} / {{ runs }}</span>
        <small>{{ c.test }}</small>
      </li>
    </ul>
    <small class="source">Last full trial: 13 December 2026, before the current water laws. The counts are copied from the transport and drainage review below and will change at the next trial.</small>
  </figure>
</template>

<style scoped>
ul { list-style: none; padding: 0; margin: .8rem 0 }
li { display: grid; grid-template-columns: 8rem auto 3rem; gap: 2px 14px; align-items: center; margin: 0 0 12px }
li small { grid-column: 1 / -1; color: #50604e; font-size: .82rem }
.name { font-weight: 650 }
.dots { display: flex; gap: 6px }
.dots i { width: 16px; height: 16px; border-radius: 50%; border: 2px solid #b8662a; display: inline-block }
.dots i.pass { background: #2a8a5a; border-color: #2a8a5a }
.count { font-variant-numeric: tabular-nums; font-weight: 650 }
.source { color: #50604e; font-size: .78rem }
</style>
