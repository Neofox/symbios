import { AnimationMixer, Box3, Color, DirectionalLight, GridHelper, HemisphereLight,
  PerspectiveCamera, Scene, Vector3, WebGLRenderer } from 'three'
import { OrbitControls } from 'three/addons/controls/OrbitControls.js'
import { AssetLibrary } from '../../../apps/web/src/scene/render/assets.ts'

export async function createModelStage(host, base) {
  const library = new AssetLibrary(base)
  await library.loadManifest()
  const renderer = new WebGLRenderer({ antialias: true })
  renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 2))
  host.replaceChildren(renderer.domElement)
  const scene = new Scene()
  scene.background = new Color(0xe2e8d9)
  const camera = new PerspectiveCamera(36, 1, .01, 250)
  const orbit = new OrbitControls(camera, renderer.domElement)
  orbit.enablePan = false
  orbit.maxPolarAngle = Math.PI * .49
  const lamp = new DirectionalLight(0xfff0ce, 2.2)
  lamp.position.set(3, 7, 5)
  scene.add(lamp, new HemisphereLight(0xfff7de, 0x80936b, 2))
  const grid = new GridHelper(60, 120, 0xa7b69b, 0xc0cdb6)
  grid.position.y = -.005
  scene.add(grid)

  let object, mixer, clips = [], radius = 1, playing = false, request = 0, disposed = false
  const center = new Vector3()
  const geometries = new Set()
  function reset() {
    orbit.target.copy(center)
    const distance = radius * 1.25 / Math.tan(Math.PI / 10) / Math.min(1,camera.aspect)
    camera.position.copy(center).addScaledVector(new Vector3(1,.65,1.55).normalize(), distance)
    orbit.minDistance = radius * .65
    orbit.maxDistance = distance * 4
    camera.near = Math.max(.005, radius / 100)
    camera.far = distance * 9 + 60
    camera.updateProjectionMatrix()
    orbit.update()
  }
  function resize() {
    const w = host.clientWidth, h = host.clientHeight
    renderer.setSize(w,h,false)
    camera.aspect = w / Math.max(1,h)
    reset()
  }
  const resizeObserver = new ResizeObserver(resize)
  resizeObserver.observe(host)
  resize()
  function setClip(name) {
    mixer?.stopAllAction()
    const clip = clips.find(c => c.name === name)
    if (clip) { mixer.clipAction(clip).play(); mixer.update(0) }
  }
  async function load(id) {
    const ticket = ++request
    const template = await library.get(id)
    for (const pieces of template.levels.values()) for (const piece of pieces) {
      if (disposed) piece.geometry.dispose()
      else geometries.add(piece.geometry)
    }
    if (disposed || ticket !== request) return
    if (template.placeholder) throw new Error('The compiled model could not be loaded.')
    if (object) { mixer.stopAllAction(); mixer.uncacheRoot(object); scene.remove(object) }
    object = AssetLibrary.instantiate(template)
    scene.add(object)
    mixer = new AnimationMixer(object)
    clips = template.clips
    const bounds = new Box3().setFromObject(object)
    bounds.getCenter(center)
    radius = Math.max(.12, bounds.getSize(new Vector3()).length() / 2)
    reset()
    return clips.map(c => c.name)
  }
  let last = performance.now()
  renderer.setAnimationLoop(now => {
    if (playing && mixer) mixer.update(Math.min(.08, (now-last)/1000))
    last = now
    renderer.render(scene,camera)
  })
  return {
    load, setClip, reset,
    setPlaying(value) { playing = value },
    turn(angle) {
      camera.position.sub(orbit.target).applyAxisAngle(new Vector3(0,1,0),angle).add(orbit.target)
      orbit.update()
    },
    dispose() {
      disposed = true
      renderer.setAnimationLoop(null)
      resizeObserver.disconnect()
      orbit.dispose()
      mixer?.stopAllAction()
      for (const geometry of geometries) geometry.dispose()
      grid.geometry.dispose()
      grid.material.dispose()
      renderer.dispose()
      renderer.domElement.remove()
    }
  }
}
