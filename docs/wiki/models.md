<script setup>
import ModelViewer from './components/ModelViewer.vue'
import comparison from '../../assets/captures/model-gallery/comparison.jpg'
</script>

# 3D model gallery

## Model viewer

<ModelViewer />

These are the compiled assets used by the observer. The creature’s eating, sleeping, and other animation clips can be previewed here independently of whether Go currently offers the matching [action](/actions).

::: details Compare the earlier and revised models
The same gallery lighting and camera angle show how the silhouettes and materials changed.

<img :src="comparison" alt="Earlier and revised Sprout, oak, pine, cabin, bench, lantern, woodpile and ore outcrop." />
:::

## Asset catalog

<!--@include: ./.generated/indexModels.md-->

<!-- sources:assets/runtime/manifest.json -->
