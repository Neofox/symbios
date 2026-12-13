<script setup>
import homestead from '../../assets/captures/model-gallery/island-home.jpg'
</script>

# World settings

<img :src="homestead" alt="The clay-roofed cabin, pine grove and pond on Genesis Island." />

## Installed parameters

<!--@include: ./.generated/world.md-->

## Root zones

A material’s capacity describes the depth of water it can hold. The inspector reports the total water in a connected zone, which can span several blocks. The rates below are configured per simulated hour. [Compare the same loam bed](/lab) with and without an irrigation channel.

<!--@include: ./.generated/soils.md-->

Surfaces without a positive capacity, including stone, can carry surface water without supplying roots. An empty reserve and a missing root zone have different meanings.

## Scenery yields

### Living plants

Each stem owns one supporting face at a specific height. A tree can also need room on adjoining faces. An adopted tree keeps its original prop ID. Its living footprint replaces the static obstacle so clearing the tree frees the space. A new seedling gets a new ID even if it grows on a previously occupied face. The opening island has 1,233 adopted plants and three named plants. Its six giant mushrooms are landmarks.

The table lists the installed species profiles and the stages at which a product can be taken. A target must still be reachable scenery with available stock. The named garden carrot demonstrates a profile, while generic entity gathering remains future work. Planting and watering are also planned.

Gathering uses finite crop stock. Clearing removes the plant and divides its reserves between products and litter. A shrub can reserve two reeds for clearing even after the three gatherable reeds are gone. Independent seeds remain in the soil. Other props use the fixed yields and counts in the second table.

<!--@include: ./.generated/scenery.md-->

<!-- sources:worlds/island/manifest.json docs/adr/0015-vegetation.md -->
