---
layout: page
title: Genesis Island
---
<script setup>
import island from '../../assets/captures/model-gallery/island-wide.jpg'
</script>

<div class="cover">
  <img class="landscape" :src="island" alt="The Genesis voxel island, with forest, waterways and buildings seen from above." />
  <div class="cover-title"><span>Symbios field guide</span><h1>Genesis Island</h1></div>
</div>

<div class="contents">

## A channel changes a garden

One dig lets water reach a carrot bed. After two simulated hours, the irrigated plant scores **68.7%** condition and the dry control scores **46%**. [Compare the two runs in World Lab](/lab).

**Where did the next carrot come from?** In a W4 trial, a carrot at (18, 4, 10) sent a seed to (20, 4, 8). The new plant grew, fruited and released seeds of its own. [Follow the family in 3D](/lab#follow-a-carrot-lineage) or [see why the basin trials failed](/lab#when-seeds-cannot-take-root).

## Explore the island

<!--@include: ./.generated/summary.md-->

[Inspect a 3D model](/models) · [Replay the lake breach](/simulation) · [Trace a world tick](/architecture)

## Inside the project

| Section | What you can look up |
| --- | --- |
| [World Lab](/lab) | Trace a seed, compare irrigation, watch a pond dry out and inspect growth charts. |
| [Roadmap](/roadmap) | Current milestones, open questions and the [post-W4 review and benchmarks](/roadmap#plans-and-evidence). |
| [Actions](/actions) | What Go offers the creature and which actions still need handlers. |
| [Materials](/materials) | What you can dig, what it yields, and where the yield is used. |
| [Recipes](/recipes) | Inputs, outputs, quantities and crafting times. |
| [World settings](/world) | Scale, timing, perception, inventory and scenery resources. |

</div>
