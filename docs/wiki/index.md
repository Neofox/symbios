---
layout: page
title: Genesis Island
---
<script setup>
import { onMounted } from 'vue'
import { withBase } from 'vitepress'
onMounted(() => {
  const v = document.querySelector('.cover video')
  v.muted = true
  if (matchMedia('(prefers-reduced-motion: reduce)').matches) v.pause(); else v.play().catch(() => {})
})
import OpeningCensus from './components/OpeningCensus.vue'
import island from '../../worlds/island/manifest.json'
const c = island.climate
const cards = [
  ['How a tick runs', '/how-it-works', 'media/cards/tick.jpg', 'One clock drives actions, water, weather, soil and plants.'],
  ['Time and weather', '/weather', 'media/cards/weather.jpg', `A ${island.clock.dayLengthMillis / 3600000}-hour day, a ${c.yearLengthDays}-day year and weather by ${c.regionLayout}.`],
  ['Water', '/water', 'media/cards/water.jpg', 'Rain soaks in, runs off, pools and spills to the sea.'],
  ['Soil and plants', '/plants', 'media/cards/plants.jpg', `${island.vegetation.species.length} species grow, seed, compete and decay.`],
  ['Sheep, rabbits and a dog', '/animals', 'media/cards/animals.jpg', 'They follow the sun, notice the creature and give wool. One of them can become a friend.'],
  ['World Lab', '/lab', 'media/cards/lab.jpg', 'Private experiments on the same Go systems.'],
  ['Roadmap', '/roadmap', 'media/cards/roadmap.jpg', 'How the world phases closed, and what comes next.']
]
const places = [['birch', 'Autumn maples in the west'], ['glade', 'The mushroom glade'], ['lake', 'The lake'],
  ['falls', 'The lake’s outlet falls'], ['headland', 'Sea stacks off the headland'], ['cove', 'The wreck in the cove'],
  ['home', 'The homestead'], ['pond', 'The garden pond']]
</script>

<div class="cover">
  <video class="landscape" :src="withBase('/media/island-day.mp4')" :poster="withBase('/media/island-day.jpg')" autoplay loop muted playsinline preload="metadata" aria-label="One day on Genesis Island, from dawn through night, recorded in the World Lab viewer."></video>
  <div class="cover-title"><span>Symbios field guide</span><h1>Genesis Island</h1><p>A small voxel island that lives on its own. Go runs the sun, rain, water, soil and plants. A creature will live here once the world is ready.</p></div>
</div>

<div class="contents">

## What lives on the island today

The installed island at its first tick, read from Go when this guide was built.

<OpeningCensus />

## How the world works

<div class="cards">
  <a v-for="[title, link, image, text] in cards" :key="link" class="card" :href="withBase(link)">
    <img :src="withBase('/' + image)" alt="" loading="lazy" width="480" height="270" />
    <strong>{{ title }}</strong>
    <span>{{ text }}</span>
  </a>
</div>

## Places on the island

<div class="gallery">
  <figure v-for="[file, label] in places" :key="file"><img :src="withBase('/media/places/' + file + '.jpg')" :alt="label" loading="lazy" width="960" height="540" /><figcaption>{{ label }}</figcaption></figure>
</div>

Recorded on day 10 in World Lab with the observer’s renderer, on the island before its redesign. The same places have new shapes now; see the [map of the redesigned island](/roadmap#where-things-stand).

## Where things stand

Plants now live, seed and die without help, and the island keeps its mix of species. Since its [redesign](/roadmap) the island has four seasons, and all 14 species come back every year with very little flooding. **W4 closed on 21 December, on the island**: trees retake a cleared gap there, while the test basins no longer count. The creature has a [cottage of blocks](/home) and can climb ladders. It can mine a finite iron seam and turn ore into a mosaic. In [paired basin trials](/lab#what-changed-after-one-dig), a single dig extended local ponding by 19–29 days over three years. [Read the roadmap](/roadmap).

## Look things up

<!--@include: ./.generated/summary.md-->

[3D models](/models) · [Actions](/actions) · [Materials](/materials) · [Recipes](/recipes) · [World settings](/world) · [Architecture](/architecture)

</div>
