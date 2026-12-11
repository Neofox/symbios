import { AnimationMixer, Box3, Color, DirectionalLight, HemisphereLight, Mesh, PCFShadowMap, PlaneGeometry, ShadowMaterial,
  PerspectiveCamera, Scene, Vector3, WebGLRenderer } from 'three'
import { OrbitControls } from 'three/addons/controls/OrbitControls.js'
import { AssetLibrary } from '../../../apps/web/src/scene/render/assets.ts'

export async function createModelStage(host, base) {
  const library = new AssetLibrary(base)
  await library.loadManifest()
  const renderer = new WebGLRenderer({ antialias: true })
  renderer.shadowMap.enabled = true
  renderer.shadowMap.type = PCFShadowMap
  renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 2))
  host.replaceChildren(renderer.domElement)
  const scene = new Scene()
  scene.background = new Color(0xe8e4d9)
  const camera = new PerspectiveCamera(36, 1, .01, 250)
  const orbit = new OrbitControls(camera, renderer.domElement)
  orbit.enablePan = false
  orbit.maxPolarAngle = Math.PI * .49
  const lamp = new DirectionalLight(0xffeed5, 2.3)
  lamp.castShadow = true
  lamp.shadow.mapSize.set(1024, 1024)
  scene.add(lamp, lamp.target, new HemisphereLight(0xe0ebf6, 0xb6a488, 1.65))
  const floor = new Mesh(new PlaneGeometry(1, 1), new ShadowMaterial({ color: 0x453d38, opacity: .22 }))
  floor.rotation.x = -Math.PI / 2
  floor.receiveShadow = true
  scene.add(floor)

  let object, mixer, clips = [], radius = 1, playing = false, request = 0, disposed = false
  const center = new Vector3()
  const geometries = new Set()
  function reset() {
    orbit.target.copy(center)
    const distance = radius * 1.06 / Math.sin(camera.fov * Math.PI / 360) / Math.min(1, camera.aspect)
    camera.position.copy(center).addScaledVector(new Vector3(.95,.82,1.6).normalize(), distance)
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
    // The gallery shows a harvest-ready plant and a full resource.
    const variants = []
    object.traverse(node => {
      const variant = node.userData.symbios?.variant
      if (variant) variants.push({ node, variant })
    })
    const stage = ['fruiting', 'mature', 'young', 'sprout', 'seed', 'withered']
      .find(stage => variants.some(({ variant }) => variant.growthStage === stage))
    for (const { node, variant } of variants) {
      node.visible = (!variant.growthStage || variant.growthStage === stage) && variant.fill !== 'empty'
    }

    object.updateMatrixWorld(true)
    const bounds = new Box3()
    object.traverseVisible(node => {
      if (!node.isMesh) return
      // The baked corner shading models self-occlusion. The shadow map grounds the model.
      node.receiveShadow = false
      if (!node.geometry.boundingBox) node.geometry.computeBoundingBox()
      bounds.union(node.geometry.boundingBox.clone().applyMatrix4(node.matrixWorld))
    })
    bounds.getCenter(center)
    radius = Math.max(.12, bounds.getSize(new Vector3()).length() / 2)
    floor.position.set(center.x, bounds.min.y - .002, center.z)
    floor.scale.setScalar(radius * 20)
    lamp.target.position.copy(center)
    lamp.position.copy(center).addScaledVector(new Vector3(-2, 5, 3), radius)
    const shadow = lamp.shadow.camera
    Object.assign(shadow, { left: -radius * 2, right: radius * 2, top: radius * 2,
      bottom: -radius * 2, near: radius, far: radius * 12 })
    shadow.updateProjectionMatrix()
    lamp.shadow.normalBias = radius * .002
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
      floor.geometry.dispose()
      floor.material.dispose()
      lamp.shadow.dispose()
      renderer.dispose()
      renderer.domElement.remove()
    }
  }
}
