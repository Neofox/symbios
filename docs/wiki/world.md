<script setup>
import homestead from '../../assets/captures/model-gallery/island-home.jpg'
</script>

# World settings

<img :src="homestead" alt="The clay-roofed cabin, pine grove and pond on Genesis Island." />

## Installed parameters

<!--@include: ./.generated/world.md-->

## Root zones

A material’s capacity describes the depth of water it can hold. The inspector reports the total water in a connected zone, which can span several blocks. The rates below are configured per simulated hour. [Compare two loam beds](/lab) under the same weather.

<!--@include: ./.generated/soils.md-->

Surfaces without a positive capacity, including stone, can carry surface water without supplying roots. An empty reserve and a missing root zone have different meanings.

## Scenery yields

Gathering uses one of a prop’s remaining uses. Clearing removes the prop.

<!--@include: ./.generated/scenery.md-->

<!-- sources:worlds/island/manifest.json -->
