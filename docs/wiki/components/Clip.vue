<script setup>
// A short muted loop recorded from a real Go run. Paused when the reader prefers less motion.
import { onMounted, ref } from 'vue'
import { withBase } from 'vitepress'

const props = defineProps({ src: String, poster: String, alt: String, wide: Boolean })
const video = ref(null), paused = ref(false)
onMounted(() => {
  const v = video.value
  v.muted = true // Vue sets the attribute too late for some autoplay policies.
  if (matchMedia('(prefers-reduced-motion: reduce)').matches) { v.pause(); paused.value = true }
  else v.play().catch(() => { paused.value = true })
})
const toggle = () => { const v = video.value; if (v.paused) { v.play(); paused.value = false } else { v.pause(); paused.value = true } }
</script>

<template>
  <figure class="clip" :class="{ wide }">
    <div class="frame">
      <video ref="video" :src="withBase(src)" :poster="withBase(poster)" autoplay loop muted playsinline preload="metadata" :aria-label="alt" />
      <button type="button" class="toggle" @click="toggle">{{ paused ? 'Play' : 'Pause' }}</button>
    </div>
    <figcaption><slot /></figcaption>
  </figure>
</template>

<style scoped>
.clip { margin: 1.4rem 0 }
.frame { position: relative; background: #243d37; border-radius: 4px; overflow: hidden; line-height: 0 }
video { width: 100%; height: auto; display: block; aspect-ratio: 16 / 9; object-fit: cover }
.toggle { position: absolute; right: 10px; bottom: 10px; line-height: 1.2; min-height: 28px; min-width: 56px; background: #fbfaf4e6; border: 1px solid #9da993; border-radius: 4px; padding: 4px 10px; font: inherit; font-size: .8rem; color: #243f30; cursor: pointer }
.toggle:focus-visible { outline: 3px solid #b56024; outline-offset: 2px }
figcaption { font-size: .88rem; color: #3e4f3c; margin-top: .45rem }
@media (min-width: 1200px) { .wide { margin-inline: -48px } }
</style>
