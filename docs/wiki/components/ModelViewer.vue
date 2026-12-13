<script setup>
import { computed, onMounted, onBeforeUnmount, ref, watch } from 'vue'
import { withBase } from 'vitepress'
import catalog from '../../../assets/runtime/manifest.json'
import creaturePhoto from '../../../assets/captures/model-gallery/sprout.jpg'

const assets = catalog.assets.filter(a => a.runtime)
const categories = [...new Set(assets.map(a => a.category))]
const selected = ref(assets.find(a => a.category === 'creature')?.assetId ?? assets[0].assetId)
const model = computed(() => assets.find(a => a.assetId === selected.value))
const host = ref(null), clip = ref(''), clips = ref([]), playing = ref(false)
const status = ref('Loading the compiled model…'), failed = ref(false)
let stage, disposed = false
async function selectModel(id) {
  if (!stage) return
  status.value = 'Loading ' + id + '…'
  failed.value = false
  clips.value = []
  try {
    const list = await stage.load(id)
    if (!list || disposed || id !== selected.value) return
    clips.value = list
    clip.value = list.includes('idle') ? 'idle' : (list[0] ?? '')
    stage.setClip(clip.value)
    stage.setPlaying(playing.value)
    status.value = ''
  } catch (err) {
    if (id === selected.value && !disposed) { status.value = String(err.message ?? err); failed.value = true }
  }
}
watch(selected, async id => {
  const url = new URL(location.href)
  url.searchParams.set('asset',id)
  history.replaceState(history.state,'',url)
  await selectModel(id)
})
watch(clip, name => stage?.setClip(name))
watch(playing, value => stage?.setPlaying(value))
onMounted(async () => {
  const initial = new URLSearchParams(location.search).get('asset')
  if (assets.some(a => a.assetId === initial)) selected.value = initial
  playing.value = !matchMedia('(prefers-reduced-motion: reduce)').matches
  try {
    const { createModelStage } = await import('./model-stage.js')
    if (disposed) return
    const result = await createModelStage(host.value,withBase('/gallery/'))
    if (disposed) { result.dispose(); return }
    stage = result
    await selectModel(selected.value)
  } catch {
    if (!disposed) { status.value = 'Interactive 3D is unavailable. The asset metadata and exported GLB are available below.'; failed.value = true }
  }
})
onBeforeUnmount(() => { disposed = true; stage?.dispose() })
</script>

<template>
<div class="stage">
  <label>Model
    <select v-model="selected"><optgroup v-for="group in categories" :key="group" :label="group">
      <option v-for="asset in assets.filter(a => a.category === group)" :key="asset.assetId" :value="asset.assetId">{{ asset.assetId }}</option>
    </optgroup></select>
  </label>
  <div class="viewport" role="img" :aria-label="status || '3D preview of ' + selected">
    <div ref="host" class="canvas-host" :style="{ visibility: status ? 'hidden' : 'visible' }"></div>
    <img v-if="failed && model.category === 'creature'" :src="creaturePhoto" alt="Sprout in its leaf hood, linen coat and field boots" />
  </div>
  <p v-if="status" role="status">{{ status }}</p>
  <div class="controls">
    <label v-if="clips.length">Animation
      <select v-model="clip"><option v-for="c in clips" :key="c">{{ c }}</option></select>
    </label>
    <button v-if="clips.length" @click="playing = !playing">{{ playing ? 'Pause clip' : 'Play clip' }}</button>
    <button :disabled="!!status" @click="stage?.turn(-Math.PI/4)">Rotate left</button>
    <button :disabled="!!status" @click="stage?.turn(Math.PI/4)">Rotate right</button>
    <button :disabled="!!status" @click="stage?.reset()">Reset view</button>
  </div>
  <p class="small-info">{{ model.category }} · {{ model.runtime.triangles.toLocaleString('en-US') }} triangles · {{ model.dimensionsVoxels.x }} × {{ model.dimensionsVoxels.y }} × {{ model.dimensionsVoxels.z }} voxels · <a :href="withBase('/gallery/'+model.runtime.path.slice('assets/runtime/'.length))" download>Download GLB</a></p>
</div>
</template>
<style scoped>
.viewport {position:relative;margin:12px 0; background:#e8e4d9;height:clamp(260px,40vw,415px);overflow:hidden}
.canvas-host,.viewport img {width:100%;height:100%;position:absolute;inset:0}
.viewport img {object-fit:contain}.canvas-host :deep(canvas) {display:block;width:100%;height:100%;touch-action:none}
label>select {display:block;margin-top:3px}
</style>
